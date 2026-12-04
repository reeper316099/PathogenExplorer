package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/reeper316099/pathogenexplorer/internal/cache"
	"github.com/reeper316099/pathogenexplorer/internal/diag"
	"github.com/reeper316099/pathogenexplorer/internal/fetch"
	"github.com/reeper316099/pathogenexplorer/internal/library"
	"github.com/reeper316099/pathogenexplorer/internal/netlayer"
	"github.com/reeper316099/pathogenexplorer/internal/opener"
	"github.com/reeper316099/pathogenexplorer/internal/profile"
	"github.com/reeper316099/pathogenexplorer/internal/resolve"
	"github.com/reeper316099/pathogenexplorer/internal/seed"
	"github.com/reeper316099/pathogenexplorer/internal/settings"
	"github.com/reeper316099/pathogenexplorer/internal/testfix"
)

// replayDoer serves recorded fixtures as if they were network responses, so the real fetch
// layer (cache + offline logic) runs on top of them.
type replayDoer struct {
	rp    *testfix.Replayer
	calls atomic.Int64 // the builder calls Do from several goroutines
}

// Do answers from fixtures through the Replayer.
func (d *replayDoer) Do(ctx context.Context, req netlayer.Request) (netlayer.Response, error) {
	d.calls.Add(1)
	r, err := d.rp.Get(ctx, "", req)
	if err != nil {
		return netlayer.Response{}, err
	}
	return netlayer.Response{Status: 200, Body: r.Body, FetchedAt: r.FetchedAt}, nil
}

// newTestService builds an AppService over fixtures with temp-dir cache, settings and library.
func newTestService(t *testing.T) (*AppService, *replayDoer) {
	t.Helper()
	fs, err := testfix.Load(testfix.Dir())
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	c, err := cache.Open(filepath.Join(dir, "cache"), 50<<20, nil)
	if err != nil {
		t.Fatal(err)
	}
	st, _, err := settings.Open(filepath.Join(dir, "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	lib, _, err := library.Open(filepath.Join(dir, "library.json"), nil)
	if err != nil {
		t.Fatal(err)
	}
	sd, err := seed.Load(seedJSON)
	if err != nil {
		t.Fatal(err)
	}
	doer := &replayDoer{rp: testfix.NewReplayer(fs)}
	f := fetch.New(doer, c)
	b := profile.NewBuilder(f, diag.New(""), sd)
	var opened []string
	o := opener.New(func(u string) error { opened = append(opened, u); return nil })
	save := func(name, _, _ string) (string, error) { return filepath.Join(dir, name), nil }
	svc, err := newAppService(f, c, st, lib, o, b, sd, save, func() error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	return svc, doer
}

// apiKind extracts the APIError kind.
func apiKind(err error) string {
	var ae *APIError
	if errors.As(err, &ae) {
		return ae.Kind
	}
	return ""
}

func TestBoundMethodsAreExactlyTheDocumentedOnes(t *testing.T) {
	want := []string{"AppInfo", "Browse", "CheckSource", "ClearCache", "Compare", "EditLibrary", "ExportComparisonCSV", "ExportProfileJSON",
		"GetCitation", "GetCurrentData", "GetDashboard", "GetLibrary", "GetProfile", "GetSettings", "GetTree", "NetStatus", "OpenExternal",
		"PrintProfile", "RefreshOrganism", "Search", "SetOfflineMode", "SetTheme", "ToggleFavorite"}
	typ := reflect.TypeFor[*AppService]()
	var got []string
	for i := range typ.NumMethod() {
		got = append(got, typ.Method(i).Name)
	}
	sort.Strings(got)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("exported (bound) methods changed:\n got %v\nwant %v\nUpdate the AppService doc comment and this list together.", got, want)
	}
}

func TestArgumentValidation(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	if _, err := svc.GetProfile(ctx, -1); apiKind(err) != "invalid_argument" {
		t.Errorf("negative ID: %v", err)
	}
	if _, err := svc.GetProfile(ctx, 1<<40); apiKind(err) != "invalid_argument" {
		t.Errorf("huge ID: %v", err)
	}
	if _, err := svc.Search(ctx, "coli", "plants"); apiKind(err) != "invalid_argument" {
		t.Errorf("bad group: %v", err)
	}
	if _, err := svc.Search(ctx, strings.Repeat("a", 500), ""); apiKind(err) != "invalid_argument" {
		t.Errorf("long query: %v", err)
	}
	if err := svc.OpenExternal("https://evil.example/"); apiKind(err) != "invalid_argument" {
		t.Errorf("non-allowlisted link: %v", err)
	}
	if err := svc.SetTheme("neon"); apiKind(err) != "invalid_argument" {
		t.Errorf("bad theme: %v", err)
	}
	if _, err := svc.ToggleFavorite(562); apiKind(err) != "invalid_argument" {
		t.Errorf("favorite before viewing must fail: %v", err)
	}
	if _, err := svc.GetProfile(ctx, 3); apiKind(err) != "no_record" {
		t.Errorf("deleted ID: %v", err)
	}
}

func TestProfileRecentsFavoritesAndSearch(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	p, err := svc.GetProfile(ctx, 562)
	if err != nil || p.ScientificName.Value != "Escherichia coli" {
		t.Fatalf("profile: %v %v", p.ScientificName.Value, err)
	}
	if lib := svc.GetLibrary(); len(lib.Recents) != 1 || lib.Recents[0].TaxonID != 562 {
		t.Fatalf("recents: %+v", lib.Recents)
	}
	if on, err := svc.ToggleFavorite(562); err != nil || !on {
		t.Fatalf("favorite: %v %v", on, err)
	}
	res, err := svc.Search(ctx, "yeast", "")
	if err != nil || res.Kind != resolve.KindAmbiguous {
		t.Fatalf("search yeast: %+v %v", res.Kind, err)
	}
	if info := svc.AppInfo(); info.SeedCount < 100 || len(info.APIHosts) != 5 {
		t.Fatalf("app info: %+v", info)
	}
}

// TestPreviouslyViewedProfileWorksOffline: load once online (fills the cache), switch to offline
// mode, load again: everything must come from the cache with no network calls.
func TestPreviouslyViewedProfileWorksOffline(t *testing.T) {
	svc, doer := newTestService(t)
	ctx := context.Background()
	online, err := svc.GetProfile(ctx, 5833)
	if err != nil {
		t.Fatal(err)
	}
	svc.SetOfflineMode(true)
	before := doer.calls.Load()
	offline, err := svc.GetProfile(ctx, 5833)
	if err != nil {
		t.Fatalf("offline load of a viewed organism failed: %v", err)
	}
	if n := doer.calls.Load(); n != before {
		t.Fatalf("offline mode made %d network calls", n-before)
	}
	if !offline.ScientificName.Prov.FromCache || len(offline.Diseases) != len(online.Diseases) || len(offline.Errors) != 0 {
		t.Fatalf("offline profile differs: fromCache=%v diseases %d vs %d errors %+v",
			offline.ScientificName.Prov.FromCache, len(offline.Diseases), len(online.Diseases), offline.Errors)
	}
	if _, err := svc.GetProfile(ctx, 5811); apiKind(err) != string(netlayer.KindNetworkDown) {
		t.Fatalf("never-viewed organism offline should report network_down, got %v", err)
	}
	if !svc.NetStatus().ForcedOffline {
		t.Fatal("status should report forced offline")
	}
}

func TestCompareAndExportCSV(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	c, err := svc.Compare(ctx, 562, 2697049)
	if err != nil {
		t.Fatal(err)
	}
	if c.A.Name != "Escherichia coli" || len(c.Rows) == 0 || len(c.Warnings) < 2 {
		t.Fatalf("comparison: %+v", c)
	}
	path, err := svc.ExportComparisonCSV(ctx, 562, 1280)
	if err != nil || !strings.HasSuffix(path, ".csv") {
		t.Fatalf("export: %q %v", path, err)
	}
	data, err := os.ReadFile(path)
	if err != nil || !strings.HasPrefix(string(data), "PathogenExplorer ") {
		t.Fatalf("csv content: %v %.80s", err, data)
	}
	if _, err := svc.Compare(ctx, 0, 562); apiKind(err) != "invalid_argument" {
		t.Fatalf("bad ID: %v", err)
	}
	svc.saveFile = func(string, string, string) (string, error) { return "", nil }
	if p, err := svc.ExportComparisonCSV(ctx, 562, 1280); p != "" || err != nil {
		t.Fatalf("canceled dialog must write nothing: %q %v", p, err)
	}
	svc.saveFile = func(string, string, string) (string, error) { return filepath.Join(t.TempDir(), "noext"), nil }
	if p, err := svc.ExportComparisonCSV(ctx, 562, 1280); err != nil || filepath.Ext(p) != ".csv" {
		t.Fatalf("missing extension must become .csv: %q %v", p, err)
	}
}

func TestBrowseTreeCitationAndJSONExport(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	ov := svc.Browse()
	if ov.Total < 100 || len(ov.Groups) != 6 || len(ov.Lists) != 6 || !strings.Contains(ov.Basis, "not every species") {
		t.Fatalf("browse overview: total %d groups %d lists %d basis %q", ov.Total, len(ov.Groups), len(ov.Lists), ov.Basis)
	}
	if root := svc.GetTree(); root.Count != ov.Total || len(root.Children) == 0 {
		t.Fatalf("tree root count %d vs %d", root.Count, ov.Total)
	}
	cite, err := svc.GetCitation(ctx, 562)
	if err != nil || !strings.Contains(cite, "Escherichia coli (NCBI Taxonomy ID 562)") || !strings.Contains(cite, "CC BY-SA 4.0") {
		t.Fatalf("citation: %q %v", cite, err)
	}
	path, err := svc.ExportProfileJSON(ctx, 562)
	if err != nil || filepath.Ext(path) != ".json" {
		t.Fatalf("json export: %q %v", path, err)
	}
	data, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), `"notice": "Educational reference only.`) {
		t.Fatalf("json content: %v", err)
	}
	if _, err := svc.ExportProfileJSON(ctx, -4); apiKind(err) != "invalid_argument" {
		t.Fatalf("bad id: %v", err)
	}
	if err := svc.PrintProfile(); err != nil {
		t.Fatal(err)
	}
}
