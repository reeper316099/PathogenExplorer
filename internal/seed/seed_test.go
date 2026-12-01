package seed

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/reeper316099/pathogenexplorer/internal/model"
)

// loadReal loads the committed seed file.
func loadReal(t *testing.T) *Seed {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "data", "seed-pathogens.json"))
	if err != nil {
		t.Fatal(err)
	}
	s, err := Load(data)
	if err != nil {
		t.Fatalf("committed seed file is invalid: %v", err)
	}
	return s
}

func TestCommittedSeedIsValid(t *testing.T) {
	s := loadReal(t)
	if n := len(s.File.Entries); n < 100 || n > 400 {
		t.Fatalf("seed should hold a few hundred entries at most, has %d", n)
	}
	groups := map[model.Group]int{}
	for _, e := range s.File.Entries {
		groups[e.Group]++
		for _, m := range e.Lists {
			if m.MappingEvidence == nil && (m.ListID == "who-ntd") {
				t.Errorf("%s: WHO NTD entries name diseases, so they need mapping evidence", e.ScientificName)
			}
		}
	}
	for _, g := range []model.Group{model.GroupBacteria, model.GroupVirus, model.GroupFungus, model.GroupProtozoan, model.GroupHelminth} {
		if groups[g] == 0 {
			t.Errorf("no %s entries in the seed", g)
		}
	}
}

func TestKnownEntries(t *testing.T) {
	s := loadReal(t)
	ecoli, ok := s.ByID(562)
	if !ok || ecoli.ScientificName != "Escherichia coli" {
		t.Fatal("E. coli 562 missing")
	}
	auris, ok := s.ByID(498019)
	if !ok || auris.ScientificName != "Candidozyma auris" || !contains(auris.Synonyms, "Candida auris") {
		t.Fatalf("renamed C. auris must keep its former name as a synonym: %+v", auris)
	}
	if _, ok := s.ByID(5811); ok {
		t.Fatal("Toxoplasma gondii is on none of the lists and must not be in the seed")
	}
	// Ancestor membership: E. coli is listed via the order Enterobacterales.
	via := s.AncestorMemberships([]model.TaxonID{1, 2, 1224, 91347, 543, 561}, 562)
	if len(via) == 0 || via[0].Via == nil || via[0].Via.Name != "Enterobacterales" {
		t.Fatalf("expected Enterobacterales membership via ancestor: %+v", via)
	}
}

func TestValidateRejectsBadFiles(t *testing.T) {
	good := File{SchemaVersion: SchemaVersion, Lists: map[string]List{"l": {Title: "T", Citation: "C", URL: "https://x"}},
		Entries: []Entry{{TaxID: 1, ScientificName: "A", Rank: "species", Group: model.GroupBacteria, Lists: []Membership{{ListID: "l", Tier: "t", ListedAs: "A"}},
			Lineage: []model.LineageNode{{Rank: "domain", Name: "Bacteria", TaxonID: 2}}}}}
	if err := Validate(good); err != nil {
		t.Fatalf("good file rejected: %v", err)
	}
	mutations := map[string]func(*File){
		"duplicate id":  func(f *File) { f.Entries = append(f.Entries, f.Entries[0]) },
		"no list":       func(f *File) { f.Entries[0].Lists = nil },
		"unknown list":  func(f *File) { f.Entries[0].Lists[0].ListID = "nope" },
		"bad group":     func(f *File) { f.Entries[0].Group = "plant" },
		"bad id":        func(f *File) { f.Entries[0].TaxID = 0 },
		"wrong version": func(f *File) { f.SchemaVersion = 1 },
		"no lineage":    func(f *File) { f.Entries[0].Lineage = nil },
		"http evidence": func(f *File) { f.Entries[0].Lists[0].MappingEvidence = &Evidence{URL: "http://x", Term: "t"} },
	}
	for name, mutate := range mutations {
		f := good
		f.Entries = append([]Entry{}, good.Entries...)
		f.Entries[0].Lists = append([]Membership{}, good.Entries[0].Lists...)
		mutate(&f)
		if err := Validate(f); err == nil {
			t.Errorf("%s: should be rejected", name)
		}
	}
	if _, err := Load([]byte(`{"schemaVersion":3,"surprise":true}`)); err == nil || !strings.Contains(err.Error(), "unknown field") {
		t.Errorf("unknown fields in our own file must be rejected, got %v", err)
	}
}

// contains reports whether s is in list.
func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
