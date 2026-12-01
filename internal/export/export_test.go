package export

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/reeper316099/pathogenexplorer/internal/model"
)

func TestCitationAndJSON(t *testing.T) {
	id, err := model.NewTaxonID(562)
	if err != nil {
		t.Fatal(err)
	}
	ncbi := model.Provenance{Source: "NCBI Taxonomy", License: "public", FetchedAt: "2026-12-01T01:50:00Z"}
	wiki := model.Provenance{Source: "Wikipedia (English)", License: "CC BY-SA 4.0", FetchedAt: "2026-11-30T10:00:00Z"}
	p := model.PathogenProfile{TaxonID: id, ScientificName: model.Of("Escherichia coli", ncbi), Sources: []model.Provenance{ncbi, wiki, wiki}}
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	c := Citation(p, "0.1.0", now)
	want := "Escherichia coli (NCBI Taxonomy ID 562). PathogenExplorer 0.1.0 profile, generated 2026-12-01. Sources: NCBI Taxonomy (public; accessed 2026-12-01); Wikipedia (English) (CC BY-SA 4.0; accessed 2026-11-30)."
	if c != want {
		t.Fatalf("citation:\n got %s\nwant %s", c, want)
	}
	data, err := JSON(p, "0.1.0", now)
	if err != nil {
		t.Fatal(err)
	}
	var doc Document
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Meta.Citation != want || !strings.HasPrefix(doc.Meta.Notice, "Educational reference only.") || doc.Profile.TaxonID != id {
		t.Fatalf("json meta: %+v", doc.Meta)
	}
}
