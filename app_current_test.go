package main

import (
	"bytes"
	"context"
	"testing"

	"github.com/reeper316099/pathogenexplorer/internal/builtin"
	"github.com/reeper316099/pathogenexplorer/internal/livecheck"
	"github.com/reeper316099/pathogenexplorer/internal/model"
	"github.com/reeper316099/pathogenexplorer/internal/resolve"
)

// builtInService is a test service where E. coli ships with the app (built from the fixtures).
func builtInService(t *testing.T, mutate func(*model.PathogenProfile)) (*AppService, *replayDoer) {
	t.Helper()
	svc, doer := newTestService(t)
	id, err := model.NewTaxonID(562)
	if err != nil {
		t.Fatal(err)
	}
	p, err := svc.builder.Build(context.Background(), id)
	if err != nil || len(p.Errors) != 0 {
		t.Fatalf("build: %v %v", err, p.Errors)
	}
	if mutate != nil {
		mutate(&p)
	}
	var buf bytes.Buffer
	if err := builtin.Encode(&buf, builtin.File{Version: 1, GatheredAt: "2026-12-03T00:00:00Z", Profiles: []model.PathogenProfile{p}}); err != nil {
		t.Fatal(err)
	}
	pack, err := builtin.Load(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.ClearCache(); err != nil {
		t.Fatal(err)
	}
	svc.pack, svc.checks = pack, livecheck.NewStore(t.TempDir())
	svc.resolver = resolve.New(svc.builder.Tax, svc.seed).Offline(pack.Has)
	return svc, doer
}

func TestBuiltInOrganismOpensAndSearchesWithNoNetwork(t *testing.T) {
	svc, _ := builtInService(t, nil)
	svc.SetOfflineMode(true) // any request would fail: the cache is empty
	ctx := context.Background()
	p, err := svc.GetProfile(ctx, 562)
	if err != nil || p.BuiltIn == nil || p.ScientificName.Value != "Escherichia coli" || len(p.Errors) != 0 {
		t.Fatalf("built-in profile: %v %+v", err, p.BuiltIn)
	}
	for _, q := range []string{"562", "Escherichia coli", "e. coli"} {
		r, err := svc.Search(ctx, q, "")
		if err != nil || len(r.Candidates) == 0 || r.Candidates[0].TaxonID != 562 {
			t.Errorf("offline search %q: %v %+v", q, err, r)
		}
	}
	// A partial name cannot be exact: NCBI is unreachable, so the built-in matches are listed.
	r, err := svc.Search(ctx, "escheri", "")
	if err != nil || len(r.Candidates) == 0 || r.Message == "" {
		t.Errorf("offline partial search: %v %+v", err, r)
	}
	if svc.cache.Stats().Entries != 0 {
		t.Fatal("nothing should have been fetched")
	}
	d := svc.GetDashboard()
	if len(d.Items) != 1 || !d.Items[0].BuiltIn || d.Items[0].OutOfDate {
		t.Fatalf("dashboard: %+v", d.Items)
	}
	if _, err := svc.RefreshOrganism(ctx, 562); apiKind(err) != "invalid_argument" {
		t.Fatalf("built-in data must not be refreshable: %v", err)
	}
}

func TestCurrentDataChecksCompareButNeverChangeBuiltIn(t *testing.T) {
	svc, _ := builtInService(t, func(p *model.PathogenProfile) {
		p.Rank = "subspecies" // pretend NCBI said something else when the data was gathered
	})
	ctx := context.Background()
	cur, err := svc.GetCurrentData(562)
	if err != nil || !cur.BuiltIn || len(cur.Cards) != len(livecheck.Sources) {
		t.Fatalf("cards: %v %+v", err, cur)
	}
	if svc.cache.Stats().Entries != 0 {
		t.Fatal("showing the tab must not fetch anything")
	}
	for _, c := range cur.Cards {
		if !c.Applicable {
			continue // BacDive: the pretend rank is not "species"
		}
		res, err := svc.CheckSource(ctx, 562, c.Source.Key)
		if err != nil {
			t.Fatal(err)
		}
		want := livecheck.StatusSame
		if c.Source.Key == "ncbiTaxonomy" {
			want = livecheck.StatusDiffers
		}
		if res.Status != want {
			t.Errorf("%s: status %s (%s), want %s: %+v", c.Source.Key, res.Status, res.Message, want, res.Fields)
		}
	}
	p, err := svc.GetProfile(ctx, 562)
	if err != nil || p.Rank != "subspecies" {
		t.Fatalf("a check must never change the built-in data: rank %q %v", p.Rank, err)
	}
	cur, _ = svc.GetCurrentData(562)
	if cur.Cards[0].Last == nil || cur.Cards[0].Last.Status != livecheck.StatusDiffers {
		t.Fatalf("the last result should be remembered: %+v", cur.Cards[0])
	}

	// Offline: the check fails, says so, and keeps the earlier successful result.
	svc.SetOfflineMode(true)
	res, err := svc.CheckSource(ctx, 562, "ncbiTaxonomy")
	if err != nil || res.Status != livecheck.StatusFailed || res.Message == "" || len(res.Fields) != 0 {
		t.Fatalf("offline check: %v %+v", err, res)
	}
	cur, _ = svc.GetCurrentData(562)
	if cur.Cards[0].Last.Status != livecheck.StatusDiffers {
		t.Fatal("a failed check must not replace the last successful one")
	}
}

func TestCurrentDataRejectsBadRequests(t *testing.T) {
	svc, _ := builtInService(t, nil)
	ctx := context.Background()
	for name, call := range map[string]func() error{
		"bad id":         func() error { _, err := svc.CheckSource(ctx, -1, "wikidata"); return err },
		"unknown source": func() error { _, err := svc.CheckSource(ctx, 562, "evil.example"); return err },
		"not built in":   func() error { _, err := svc.CheckSource(ctx, 1280, "wikidata"); return err },
		"bad tab id":     func() error { _, err := svc.GetCurrentData(0); return err },
	} {
		if err := call(); apiKind(err) != "invalid_argument" {
			t.Errorf("%s: %v", name, err)
		}
	}
	cur, err := svc.GetCurrentData(1280)
	if err != nil || cur.BuiltIn || len(cur.Cards) != 0 {
		t.Fatalf("not built in: %v %+v", err, cur)
	}
}
