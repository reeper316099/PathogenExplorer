package search

import (
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/reeper316099/pathogenexplorer/internal/model"
)

// fixedSet is a small hand-made name set with known correct orderings.
var fixedSet = []Entry{
	{TaxonID: 562, Name: "Escherichia coli", Group: model.GroupBacteria, Rank: "species", Lists: 1,
		Aliases: []Alias{{"Bacterium coli", KindSynonym}, {"E. coli", KindCommon}}},
	{TaxonID: 1280, Name: "Staphylococcus aureus", Group: model.GroupBacteria, Rank: "species", Lists: 3},
	{TaxonID: 1282, Name: "Staphylococcus epidermidis", Group: model.GroupBacteria, Rank: "species"},
	{TaxonID: 1496, Name: "Clostridioides difficile", Group: model.GroupBacteria, Rank: "species", Lists: 1,
		Aliases: []Alias{{"Clostridium difficile", KindSynonym}}},
	{TaxonID: 498019, Name: "Candidozyma auris", Group: model.GroupFungus, Rank: "species", Lists: 3,
		Aliases: []Alias{{"Candida auris", KindSynonym}}},
	{TaxonID: 5476, Name: "Candida albicans", Group: model.GroupFungus, Rank: "species", Lists: 1},
	{TaxonID: 4932, Name: "Saccharomyces cerevisiae", Group: model.GroupFungus, Rank: "species",
		Aliases: []Alias{{"baker's yeast", KindCommon}}},
	{TaxonID: 5811, Name: "Toxoplasma gondii", Group: model.GroupProtozoan, Rank: "species"},
	{TaxonID: 2697049, Name: "Severe acute respiratory syndrome coronavirus 2", Group: model.GroupVirus, Rank: "no rank",
		Aliases: []Alias{{"SARS-CoV-2", KindCommon}}},
	{TaxonID: 99001, Name: "Pseudomonas aeruginosa", Group: model.GroupBacteria, Rank: "species", Lists: 2},
	{TaxonID: 99002, Name: "Café virus", Group: model.GroupVirus, Rank: "species"},
}

// names returns the hit names in order, for compact assertions.
func names(hits []Hit) []string {
	out := make([]string, len(hits))
	for i, h := range hits {
		out[i] = h.Name
	}
	return out
}

func TestNormalize(t *testing.T) {
	cases := map[string]string{
		"  Escherichia   COLI ": "escherichia coli",
		"E. coli":               "e coli",
		"baker's yeast":         "bakers yeast",
		"Café":                  "cafe",
		"Café":                 "cafe", // decomposed accent
		"SARS-CoV-2":            "sars cov 2",
		`"Bacterium coli"`:      "bacterium coli",
		"Straße":                "strasse",
		"...":                   "",
	}
	for in, want := range cases {
		if got := Normalize(in); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDistance(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"", "", 0}, {"abc", "abc", 0}, {"abc", "", 3}, {"kitten", "sitting", 3},
		{"staphylococus", "staphylococcus", 1}, // insertion
		{"eschreichia", "escherichia", 1},      // transposition counts as one edit
		{"ca", "ac", 1}, {"abcdef", "abcfed", 2},
	}
	for _, c := range cases {
		if got := Distance(c.a, c.b, -1); got != c.want {
			t.Errorf("Distance(%q,%q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
	if got := Distance("abcdefgh", "zzzzzzzz", 2); got != 3 {
		t.Errorf("cutoff should return cutoff+1, got %d", got)
	}
}

func TestRankingOrder(t *testing.T) {
	ix := NewIndex(fixedSet)
	cases := []struct {
		q    string
		want []string
	}{
		// Exact scientific name first, even though another entry has more lists.
		{"Escherichia coli", []string{"Escherichia coli"}},
		// Abbreviation and common name both reach E. coli.
		{"e. coli", []string{"Escherichia coli"}},
		// A former name finds the renamed organism.
		{"Candida auris", []string{"Candidozyma auris"}},
		// Prefix: both staph species; more curated lists breaks the tie.
		{"staph", []string{"Staphylococcus aureus", "Staphylococcus epidermidis"}},
		// Typo tolerance (one missing letter).
		{"staphylococus aureus", []string{"Staphylococcus aureus"}},
		// A word inside a name.
		{"aureus", []string{"Staphylococcus aureus"}},
		// Common name with an apostrophe.
		{"bakers yeast", []string{"Saccharomyces cerevisiae"}},
		// Diacritics folded.
		{"cafe", []string{"Café virus"}},
	}
	for _, c := range cases {
		got := names(ix.Search(c.q, "", 5))
		if len(got) < len(c.want) || strings.Join(got[:len(c.want)], "|") != strings.Join(c.want, "|") {
			t.Errorf("Search(%q) = %v, want prefix %v", c.q, got, c.want)
		}
	}
}

func TestCandidaPrefixListsBothAndExplains(t *testing.T) {
	hits := NewIndex(fixedSet).Search("candida", "", 10)
	if len(hits) < 2 {
		t.Fatalf("want both Candida entries, got %v", names(hits))
	}
	// Candida albicans matches by scientific-name prefix (tier 2); Candidozyma auris only via its
	// synonym (tier 3), so albicans must come first despite auris being on more lists.
	if hits[0].Name != "Candida albicans" || hits[1].Name != "Candidozyma auris" {
		t.Fatalf("order = %v", names(hits))
	}
	if !strings.Contains(hits[1].Why, "Synonym") {
		t.Fatalf("explanation should mention the synonym: %q", hits[1].Why)
	}
}

func TestGroupFilterAndShortQueries(t *testing.T) {
	ix := NewIndex(fixedSet)
	for _, h := range ix.Search("c", model.GroupFungus, 10) {
		if h.Group != model.GroupFungus {
			t.Fatalf("filter leaked %v", h)
		}
	}
	// Three letters get no typo tolerance: "tox" must not fuzzy-match unrelated names.
	for _, h := range ix.Search("tex", "", 10) {
		if h.Tier == TierFuzzy {
			t.Fatalf("short query matched fuzzily: %v", h)
		}
	}
	if len(ix.Search("   ", "", 10)) != 0 {
		t.Fatal("blank query should return nothing")
	}
}

// ---- property tests ----

func TestNormalizeIsIdempotent(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		s := rapid.String().Draw(rt, "s")
		once := Normalize(s)
		if twice := Normalize(once); twice != once {
			rt.Fatalf("Normalize not idempotent: %q -> %q -> %q", s, once, twice)
		}
	})
}

func TestDistanceProperties(t *testing.T) {
	alpha := rapid.StringOfN(rapid.RuneFrom([]rune("acgt")), 0, 12, -1)
	rapid.Check(t, func(rt *rapid.T) {
		a, b := alpha.Draw(rt, "a"), alpha.Draw(rt, "b")
		d := Distance(a, b, -1)
		if d != Distance(b, a, -1) {
			rt.Fatal("distance must be symmetric")
		}
		if (d == 0) != (a == b) {
			rt.Fatal("distance is zero exactly for equal strings")
		}
		if d > max(len(a), len(b)) {
			rt.Fatal("distance cannot exceed the longer length")
		}
		for cut := 0; cut <= 3; cut++ {
			got := Distance(a, b, cut)
			if (d <= cut && got != d) || (d > cut && got != cut+1) {
				rt.Fatalf("cutoff %d: got %d, exact %d", cut, got, d)
			}
		}
	})
}

func TestExactMatchAlwaysRanksFirst(t *testing.T) {
	ix := NewIndex(fixedSet)
	rapid.Check(t, func(rt *rapid.T) {
		e := rapid.SampledFrom(fixedSet).Draw(rt, "entry")
		hits := ix.Search(e.Name, "", 20)
		if len(hits) == 0 || hits[0].TaxonID != e.TaxonID || hits[0].Tier != TierExactScientific {
			rt.Fatalf("exact name %q not first: %v", e.Name, names(hits))
		}
	})
}

func TestRankingIsStableAndDeterministic(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		perm := rapid.Permutation(fixedSet).Draw(rt, "order")
		q := rapid.SampledFrom([]string{"staph", "candida", "coli", "c", "virus", "a"}).Draw(rt, "q")
		a := names(NewIndex(fixedSet).Search(q, "", 20))
		b := names(NewIndex(perm).Search(q, "", 20))
		if strings.Join(a, "|") != strings.Join(b, "|") {
			rt.Fatalf("order depends on input order: %v vs %v", a, b)
		}
	})
}
