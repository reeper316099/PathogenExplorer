package compare

import (
	"bytes"
	"encoding/csv"
	"strings"
	"testing"
	"time"

	"github.com/reeper316099/pathogenexplorer/internal/model"
)

// prof builds a minimal profile for tests.
func prof(t *testing.T, id int64, name, rank string, g model.Group) model.PathogenProfile {
	t.Helper()
	tid, err := model.NewTaxonID(id)
	if err != nil {
		t.Fatal(err)
	}
	pr := model.Provenance{Source: "NCBI Taxonomy"}
	return model.PathogenProfile{TaxonID: tid, Rank: rank, Group: g, ScientificName: model.Of(name, pr), LineageProv: pr}
}

// rowByKey finds a row.
func rowByKey(t *testing.T, c Comparison, key string) Row {
	t.Helper()
	for _, r := range c.Rows {
		if r.Field == key {
			return r
		}
	}
	t.Fatalf("row %s missing", key)
	return Row{}
}

func TestStatuses(t *testing.T) {
	a := prof(t, 1, "A", "species", model.GroupBacteria)
	b := prof(t, 2, "B", "species", model.GroupBacteria)
	bd := model.Provenance{Source: "BacDive (DSMZ)"}
	wd := model.Provenance{Source: "Wikidata", AtRank: &model.RankLevel{Rank: "genus"}}
	a.Physical.GramStain = []model.Sourced[string]{model.Of("Gram-negative", bd)}
	b.Physical.GramStain = []model.Sourced[string]{model.Of("Gram-negative bacteria", wd)}
	a.Hosts = []model.Sourced[string]{model.Of("human", wd)}
	b.Hosts = []model.Sourced[string]{model.Of("dog", wd)}
	a.Physical.CellShape = []model.Sourced[string]{model.Of("rod-shaped", bd)}
	c := Compare(a, b)
	if r := rowByKey(t, c, "gramStain"); r.Status != StatusSame || !r.B.AtOtherRank || !strings.Contains(r.Note, "higher rank") {
		t.Errorf("gram: %+v", r)
	}
	if r := rowByKey(t, c, "hosts"); r.Status != StatusDifferent {
		t.Errorf("hosts: %+v", r)
	}
	if r := rowByKey(t, c, "cellShape"); r.Status != StatusMissingB {
		t.Errorf("cellShape: %+v", r)
	}
	if r := rowByKey(t, c, "motility"); r.Status != StatusMissingBoth {
		t.Errorf("motility: %+v", r)
	}
	if r := rowByKey(t, c, "regions"); r.Status != StatusMissingBoth {
		t.Errorf("regions must never be filled in v1: %+v", r)
	}
	if len(c.Warnings) != 1 {
		t.Errorf("same rank and group should only carry the honesty banner: %v", c.Warnings)
	}
}

func TestCrossGroupAndRankWarnings(t *testing.T) {
	a := prof(t, 562, "Escherichia coli", "species", model.GroupBacteria)
	v := prof(t, 142786, "Norovirus", "genus", model.GroupVirus)
	c := Compare(a, v)
	if r := rowByKey(t, c, "gramStain"); r.Status != StatusNotComparable || !strings.Contains(r.Note, "bacteria") {
		t.Errorf("gram vs virus: %+v", r)
	}
	if r := rowByKey(t, c, "molType"); r.Status != StatusNotComparable {
		t.Errorf("molType vs bacterium: %+v", r)
	}
	text := strings.Join(c.Warnings, " ")
	if !strings.Contains(text, "different ranks") || !strings.Contains(text, "genus-level") || !strings.Contains(text, "Different groups") {
		t.Errorf("warnings: %v", c.Warnings)
	}
}

func TestCSVHasMetadataHeaderAndDefusesFormulas(t *testing.T) {
	a := prof(t, 1, "=HYPERLINK(\"http://evil\")", "species", model.GroupBacteria)
	b := prof(t, 2, "B", "species", model.GroupBacteria)
	a.Hosts = []model.Sourced[string]{model.Of("@SUM(1+1)", model.Provenance{Source: "Wikidata"})}
	data, err := CSV(Compare(a, b), "0.1.0", time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	r := csv.NewReader(bytes.NewReader(data))
	r.FieldsPerRecord = -1
	rows, err := r.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	meta := rows[0]
	if meta[0] != "PathogenExplorer 0.1.0" || !strings.HasPrefix(meta[1], "exported 2026-12-01") || !strings.Contains(meta[4], "sources: ") {
		t.Fatalf("metadata row: %v", meta)
	}
	if rows[1][0] != "field" {
		t.Fatalf("header row: %v", rows[1])
	}
	for _, row := range rows {
		for _, cell := range row {
			if cell != "" && strings.ContainsRune("=+-@", rune(cell[0])) {
				t.Fatalf("unsafe cell %q", cell)
			}
		}
	}
}
