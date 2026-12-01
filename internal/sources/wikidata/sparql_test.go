package wikidata

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"github.com/reeper316099/pathogenexplorer/internal/model"
)

// valuesRE matches the only variable part of a query: a VALUES block of quoted digit strings.
var valuesRE = regexp.MustCompile(`VALUES \?tid \{ ("[0-9]+"( "[0-9]+")*) \}`)

func TestHostileInputCannotReachQueries(t *testing.T) {
	hostile := []string{
		`562" } . ?x ?y ?z . FILTER("1`, `562 } UNION { ?s ?p ?o }`, `562#`, `-1`, `562; DROP`,
		"562\n} LIMIT 1", `"`, `１２３`, `0x232`, `1e3`, `562 562`, ``,
	}
	for _, h := range hostile {
		if _, err := model.ParseTaxonID(h); err == nil {
			t.Errorf("ParseTaxonID accepted hostile input %q", h)
		}
	}
}

func TestQueriesAreFixedTemplates(t *testing.T) {
	ids := []model.TaxonID{mustID(t, "562"), mustID(t, "561"), mustID(t, "562")}
	for name, build := range map[string]func([]model.TaxonID) (string, error){"organism": OrganismQuery, "disease": DiseaseQuery} {
		q, err := build(ids)
		if err != nil {
			t.Fatal(err)
		}
		m := valuesRE.FindStringSubmatch(q)
		if m == nil || m[1] != `"561" "562"` {
			t.Fatalf("%s: VALUES block wrong (sorted, deduplicated digits expected): %v", name, m)
		}
		// Replacing the VALUES content must give back exactly the template.
		tmpl := organismTemplate
		limit := OrganismLimit
		if name == "disease" {
			tmpl, limit = diseaseTemplate, DiseaseLimit
		}
		if q != strings.Replace(strings.Replace(tmpl, "%s", m[1], 1), "%d", strconv.Itoa(limit), 1) {
			t.Fatalf("%s: query differs from its template beyond the IDs", name)
		}
		if strings.Contains(q, "P2176") {
			t.Fatal("drug-for-treatment property must never be queried")
		}
	}
}

func TestQueryBuilderRevalidatesIDs(t *testing.T) {
	bad := []model.TaxonID{0}
	if _, err := OrganismQuery(bad); err == nil {
		t.Fatal("zero ID must be rejected even if constructed unsafely")
	}
	if _, err := OrganismQuery(nil); err == nil {
		t.Fatal("empty ID list must be rejected")
	}
}

// TestAnyValidIDYieldsOnlyDigitsInQuery: for random valid IDs the variable part is digits only.
func TestAnyValidIDYieldsOnlyDigitsInQuery(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		n := rapid.Int64Range(1, 1_000_000_000).Draw(rt, "n")
		id, err := model.NewTaxonID(n)
		if err != nil {
			rt.Fatal(err)
		}
		q, err := DiseaseQuery([]model.TaxonID{id})
		if err != nil {
			rt.Fatal(err)
		}
		if !valuesRE.MatchString(q) {
			rt.Fatalf("unexpected VALUES block in %q", q[:80])
		}
	})
}

// mustID parses or fails the test.
func mustID(t *testing.T, s string) model.TaxonID {
	t.Helper()
	id, err := model.ParseTaxonID(s)
	if err != nil {
		t.Fatal(err)
	}
	return id
}
