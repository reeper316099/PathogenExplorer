package builtin_test

import (
	"bytes"
	"os"
	"testing"

	"github.com/reeper316099/pathogenexplorer/internal/builtin"
	"github.com/reeper316099/pathogenexplorer/internal/safety"
	"github.com/reeper316099/pathogenexplorer/internal/seed"
)

// TestShippedData checks the file that is embedded in the app.
func TestShippedData(t *testing.T) {
	data, err := os.ReadFile("../../data/builtin.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	if len(data) > 8<<20 {
		t.Fatalf("built-in data is %d bytes; the budget is 8 MB", len(data))
	}
	p, err := builtin.Load(data)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("../../data/seed-pathogens.json")
	if err != nil {
		t.Fatal(err)
	}
	sd, err := seed.Load(raw)
	if err != nil {
		t.Fatal(err)
	}
	if p.Len() < len(sd.File.Entries)*9/10 {
		t.Fatalf("only %d of %d curated organisms are built in", p.Len(), len(sd.File.Entries))
	}
	for _, id := range p.IDs() {
		pr, ok := p.Profile(id)
		if !ok {
			t.Fatalf("%s: missing", id)
		}
		if _, curated := sd.ByID(id); !curated {
			t.Errorf("%s: not on the curated list", id)
		}
		if !pr.Treatment.BannerRequired {
			t.Errorf("%s: treatment banner flag missing", id)
		}
		for _, s := range pr.Treatment.Summaries {
			if !safety.TreatmentSentenceOK(s.Value.Text) {
				t.Errorf("%s: unsafe treatment sentence %q", id, s.Value.Text)
			}
		}
		for _, src := range pr.Sources {
			if src.Source == "" || src.URL == "" || src.FetchedAt == "" {
				t.Errorf("%s: source without provenance: %+v", id, src)
			}
		}
		if pr.ScientificName.Prov.FromCache || pr.BuiltIn != nil {
			t.Errorf("%s: packed data should be a fresh live build", id)
		}
	}
}

func TestLoadRejectsBadFiles(t *testing.T) {
	if _, err := builtin.Load([]byte("not gzip")); err == nil {
		t.Error("garbage accepted")
	}
	var buf bytes.Buffer
	if err := builtin.Encode(&buf, builtin.File{Version: 99, GatheredAt: "2026-12-03T00:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	if _, err := builtin.Load(buf.Bytes()); err == nil {
		t.Error("wrong version accepted")
	}
	if builtin.Empty().Len() != 0 {
		t.Error("empty pack should be empty")
	}
}
