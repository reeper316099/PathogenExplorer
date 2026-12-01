package testfix_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/reeper316099/pathogenexplorer/internal/diag"
	"github.com/reeper316099/pathogenexplorer/internal/model"
	"github.com/reeper316099/pathogenexplorer/internal/sources"
	"github.com/reeper316099/pathogenexplorer/internal/sources/bacdive"
	"github.com/reeper316099/pathogenexplorer/internal/sources/medlineplus"
	"github.com/reeper316099/pathogenexplorer/internal/sources/ncbigenome"
	"github.com/reeper316099/pathogenexplorer/internal/sources/ncbitax"
	"github.com/reeper316099/pathogenexplorer/internal/sources/wikidata"
	"github.com/reeper316099/pathogenexplorer/internal/sources/wikipedia"
	"github.com/reeper316099/pathogenexplorer/internal/testfix"
)

// parse dispatches a fixture body to the parser its URL belongs to.
func parse(f testfix.Fixture, body []byte) (string, error) {
	log := diag.New("")
	u := f.URL
	switch {
	case strings.Contains(u, "/taxonomy/taxon_suggest/"):
		_, err := ncbitax.ParseSuggest(log, u, body)
		return "ncbi suggest", err
	case strings.Contains(u, "/name_report"):
		_, err := ncbitax.ParseNameReport(log, u, body)
		return "ncbi names", err
	case strings.Contains(u, "/taxonomy/taxon/"):
		_, _, err := ncbitax.ParseDatasetReport(log, u, body)
		return "ncbi taxonomy", err
	case strings.Contains(u, "returned_content=ASSM_ACC"):
		var w struct {
			Total *int64 `json:"total_count"`
		}
		return "ncbi level count", sources.Decode(log, "ncbi", u, body, &w)
	case strings.Contains(u, "/genome/taxon/"):
		_, err := ncbigenome.ParseReport(log, u, body)
		return "ncbi genome", err
	case strings.HasPrefix(u, wikidata.Endpoint):
		if strings.Contains(f.RequestBody, "P828") {
			_, err := wikidata.ParseDiseases(log, u, body)
			return "wikidata diseases", err
		}
		_, err := wikidata.ParseOrganisms(log, u, body)
		return "wikidata organisms", err
	case strings.Contains(u, "en.wikipedia.org"):
		_, err := wikipedia.Parse(log, u, body)
		return "wikipedia", err
	case strings.Contains(u, "connect.medlineplus.gov"):
		_, err := medlineplus.Parse(log, u, body)
		return "medlineplus", err
	case strings.Contains(u, "/culturecollectionno/"):
		_, err := bacdive.ParseIDList(log, u, body)
		return "bacdive ids", err
	case strings.Contains(u, "api.bacdive.dsmz.de/v2/fetch/"):
		one, err := model.NewTaxonID(1)
		if err != nil {
			return "", err
		}
		_, err = bacdive.ParseRecord(log, u, body, one)
		return "bacdive record", err
	}
	return "", errors.New("no parser for " + u)
}

// load reads the recorded fixtures or fails.
func load(t *testing.T) []testfix.Fixture {
	t.Helper()
	fs, err := testfix.Load(testfix.Dir())
	if err != nil {
		t.Fatal(err)
	}
	if len(fs) < 100 {
		t.Fatalf("expected the recorded fixture set, found %d files", len(fs))
	}
	return fs
}

// TestEveryFixtureParses is the contract test: each recorded real response decodes into our
// structs and passes the required-field checks.
func TestEveryFixtureParses(t *testing.T) {
	counts := map[string]int{}
	for _, f := range load(t) {
		if f.ErrorKind != "" {
			continue // recorded failures (e.g. 404) have no body to parse
		}
		kind, err := parse(f, f.BodyBytes())
		if err != nil {
			t.Errorf("%s: %v", f.Describe(), err)
		}
		counts[kind]++
	}
	t.Logf("parsed fixtures by kind: %v", counts)
}

// mutateJSON decodes, applies f, re-encodes.
func mutateJSON(t *testing.T, body []byte, f func(map[string]any)) []byte {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatal(err)
	}
	f(m)
	out, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// firstFixture finds a successful fixture whose URL contains all parts.
func firstFixture(t *testing.T, fs []testfix.Fixture, parts ...string) testfix.Fixture {
	t.Helper()
outer:
	for _, f := range fs {
		if f.ErrorKind != "" {
			continue
		}
		for _, p := range parts {
			if !strings.Contains(f.URL, p) {
				continue outer
			}
		}
		return f
	}
	t.Fatalf("no fixture matching %v", parts)
	return testfix.Fixture{}
}

// TestCorruptedFixturesBehaveAsDesigned: missing required fields and wrong types are rejected as
// schema drift; extra unknown fields are ignored.
func TestCorruptedFixturesBehaveAsDesigned(t *testing.T) {
	fs := load(t)
	tax := firstFixture(t, fs, "/taxonomy/taxon/562/dataset_report")
	report := func(m map[string]any) map[string]any {
		r, ok := m["reports"].([]any)
		if !ok || len(r) == 0 {
			t.Fatal("unexpected fixture shape")
		}
		rm, ok := r[0].(map[string]any)
		if !ok {
			t.Fatal("unexpected report shape")
		}
		tx, ok := rm["taxonomy"].(map[string]any)
		if !ok {
			t.Fatal("unexpected taxonomy shape")
		}
		return tx
	}
	cases := []struct {
		name    string
		mutate  func(map[string]any)
		wantErr bool
	}{
		{"missing tax_id", func(m map[string]any) { delete(report(m), "tax_id") }, true},
		{"name wrong type", func(m map[string]any) { report(m)["current_scientific_name"] = 42 }, true},
		{"missing name", func(m map[string]any) { report(m)["current_scientific_name"] = map[string]any{} }, true},
		{"extra unknown field", func(m map[string]any) { report(m)["brand_new_field"] = "ok" }, false},
		{"rank missing (allowed: viruses lack it)", func(m map[string]any) { delete(report(m), "rank") }, false},
	}
	for _, c := range cases {
		_, err := parse(tax, mutateJSON(t, tax.BodyBytes(), c.mutate))
		if c.wantErr && !errors.Is(err, sources.ErrSchema) {
			t.Errorf("%s: want ErrSchema, got %v", c.name, err)
		}
		if !c.wantErr && err != nil {
			t.Errorf("%s: should parse, got %v", c.name, err)
		}
	}
	gen := firstFixture(t, fs, "/genome/taxon/562/dataset_report?filters.reference_only")
	_, err := parse(gen, mutateJSON(t, gen.BodyBytes(), func(m map[string]any) {
		r, ok := m["reports"].([]any)
		if !ok {
			t.Fatal("shape")
		}
		a, ok := r[0].(map[string]any)
		if !ok {
			t.Fatal("shape")
		}
		delete(a, "accession")
	}))
	if !errors.Is(err, sources.ErrSchema) {
		t.Errorf("genome without accession: want ErrSchema, got %v", err)
	}
	if _, err := parse(tax, []byte(`not json`)); !errors.Is(err, sources.ErrSchema) {
		t.Errorf("garbage body: want ErrSchema, got %v", err)
	}
}

// TestFixtureAgeReport logs how old the fixtures are and checks they are labeled live and dated.
func TestFixtureAgeReport(t *testing.T) {
	fs := load(t)
	oldest, newest := time.Now(), time.Time{}
	bySource := map[string]int{}
	for _, f := range fs {
		if f.RecordedAt.IsZero() || !f.Live || f.URL == "" || f.Method == "" {
			t.Errorf("fixture missing metadata: %s", f.Describe())
		}
		if f.RecordedAt.Before(oldest) {
			oldest = f.RecordedAt
		}
		if f.RecordedAt.After(newest) {
			newest = f.RecordedAt
		}
		bySource[f.Source]++
	}
	age := time.Since(oldest).Round(time.Hour)
	t.Logf("%d fixtures, recorded %s to %s (oldest is %s old); per source: %v", len(fs),
		oldest.Format(time.RFC3339), newest.Format(time.RFC3339), age, bySource)
	if age > 365*24*time.Hour {
		t.Log("WARNING: fixtures are over a year old; re-record with `wails3 task fixtures`")
	}
}
