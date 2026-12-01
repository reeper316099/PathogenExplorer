package merge

import (
	"strings"
	"testing"
	"time"

	"github.com/reeper316099/pathogenexplorer/internal/model"
	"github.com/reeper316099/pathogenexplorer/internal/sources"
	"github.com/reeper316099/pathogenexplorer/internal/sources/bacdive"
	"github.com/reeper316099/pathogenexplorer/internal/sources/medlineplus"
	"github.com/reeper316099/pathogenexplorer/internal/sources/ncbigenome"
	"github.com/reeper316099/pathogenexplorer/internal/sources/ncbitax"
	"github.com/reeper316099/pathogenexplorer/internal/sources/wikidata"
)

var meta = sources.Meta{URL: "https://example.test", FetchedAt: time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)}

// id builds a validated TaxonID for test data.
func id(t *testing.T, n int64) model.TaxonID {
	t.Helper()
	v, err := model.NewTaxonID(n)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// bacterium is a hand-built species with a genus, for merge tests.
func bacterium(t *testing.T) ncbitax.Taxon {
	genus := model.LineageNode{Rank: "genus", Name: "Testella", TaxonID: id(t, 100)}
	self := model.LineageNode{Rank: "species", Name: "Testella exampli", TaxonID: id(t, 101)}
	dom := model.LineageNode{Rank: "domain", Name: "Bacteria", TaxonID: id(t, 2)}
	return ncbitax.Taxon{ID: self.TaxonID, Rank: "species", Name: self.Name,
		Lineage:        []model.LineageNode{dom, genus, self},
		Classification: map[string]model.LineageNode{"domain": dom, "genus": genus, "species": self}}
}

func TestGramConflictKeepsBothValues(t *testing.T) {
	tx := bacterium(t)
	in := Inputs{
		Lookup:    ncbitax.LookupResult{Requested: tx.ID, Status: ncbitax.StatusFound, Taxon: &tx, Meta: meta},
		Organisms: &wikidata.OrganismResult{Meta: meta, ByTaxon: map[model.TaxonID]*wikidata.Organism{tx.ID: {TaxonID: tx.ID, QID: "Q1", Gram: []wikidata.Value{{QID: "Q2", Label: "Gram-positive bacteria"}}}}},
		BacDive:   &bacdive.Morphology{BacDiveID: 7, GramStain: []string{"negative"}, Meta: meta},
	}
	p, err := Profile(in)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Physical.GramStain) != 2 {
		t.Fatalf("both values must be kept, got %v", p.Physical.GramStain)
	}
	if len(p.Conflicts) != 1 || p.Conflicts[0].Field != "gramStain" || len(p.Conflicts[0].Values) != 2 {
		t.Fatalf("expected one gramStain conflict with both values, got %+v", p.Conflicts)
	}
	kinds := map[model.SourceKind]bool{}
	for _, v := range p.Physical.GramStain {
		kinds[v.Prov.Kind] = true
	}
	if !kinds[model.KindCurated] || !kinds[model.KindCrowdsourced] {
		t.Fatal("each value must keep its own source kind")
	}
}

func TestAgreeingSourcesAreNotAConflict(t *testing.T) {
	tx := bacterium(t)
	in := Inputs{
		Lookup:    ncbitax.LookupResult{Requested: tx.ID, Status: ncbitax.StatusFound, Taxon: &tx, Meta: meta},
		Organisms: &wikidata.OrganismResult{Meta: meta, ByTaxon: map[model.TaxonID]*wikidata.Organism{tx.ID: {TaxonID: tx.ID, QID: "Q1", Gram: []wikidata.Value{{Label: "Gram-negative bacteria"}}}}},
		BacDive:   &bacdive.Morphology{GramStain: []string{"negative"}, Meta: meta},
	}
	p, err := Profile(in)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Conflicts) != 0 {
		t.Fatalf("agreeing values are not a conflict: %+v", p.Conflicts)
	}
}

func TestGenusLevelDataIsLabeledAndOnlyUsedWhenSpeciesHasNone(t *testing.T) {
	tx := bacterium(t)
	genus := id(t, 100)
	in := Inputs{
		Lookup: ncbitax.LookupResult{Requested: tx.ID, Status: ncbitax.StatusFound, Taxon: &tx, Meta: meta},
		Organisms: &wikidata.OrganismResult{Meta: meta, ByTaxon: map[model.TaxonID]*wikidata.Organism{
			tx.ID: {TaxonID: tx.ID, QID: "Q1", Hosts: []wikidata.Value{{Label: "human"}}},
			genus: {TaxonID: genus, QID: "Q100", Hosts: []wikidata.Value{{Label: "dog"}}, Routes: []wikidata.Value{{Label: "airborne"}}},
		}},
		Diseases: &wikidata.DiseaseResult{Meta: meta, Diseases: []wikidata.Disease{{CausedBy: genus, QID: "Q900", Label: "testellosis"}}},
	}
	p, err := Profile(in)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Hosts) != 1 || p.Hosts[0].Value != "human" || p.Hosts[0].Prov.AtRank != nil {
		t.Fatalf("species-level hosts must win and not be mixed with genus hosts: %+v", p.Hosts)
	}
	if len(p.Transmission) != 1 || p.Transmission[0].Prov.AtRank == nil || p.Transmission[0].Prov.AtRank.Rank != "genus" {
		t.Fatalf("genus-only routes must be labeled with the genus rank: %+v", p.Transmission)
	}
	if len(p.Diseases) != 1 || p.Diseases[0].Prov.AtRank == nil || p.Diseases[0].Prov.AtRank.Name != "Testella" {
		t.Fatalf("genus-level disease must be labeled: %+v", p.Diseases)
	}
	for _, f := range p.Coverage.PerField {
		if f.Field == "diseases" && !f.AtOtherRank {
			t.Fatal("coverage must flag diseases as known only at another rank")
		}
	}
}

func TestCoverageMatchesHandCounts(t *testing.T) {
	// Bacterium with only taxonomy: applicable = 20 fields minus molType (virus-only) = 19.
	// Filled = scientificName + lineage = 2.
	tx := bacterium(t)
	p, err := Profile(Inputs{Lookup: ncbitax.LookupResult{Requested: tx.ID, Status: ncbitax.StatusFound, Taxon: &tx, Meta: meta}})
	if err != nil {
		t.Fatal(err)
	}
	if p.Coverage.Applicable != 19 || p.Coverage.Filled != 2 {
		t.Fatalf("bacterium coverage = %d/%d, want 2/19", p.Coverage.Filled, p.Coverage.Applicable)
	}
	// Virus: Gram stain, cell shape and motility do not apply; molType does: 20 - 3 = 17.
	v := ncbitax.Taxon{ID: id(t, 11676), Rank: "no rank", Name: "Test virus", MolType: "ssRNA-RT",
		Classification: map[string]model.LineageNode{"acellular_root": {Rank: "acellular root", Name: "Viruses", TaxonID: id(t, 10239)}}}
	v.Lineage = []model.LineageNode{v.Classification["acellular_root"]}
	pv, err := Profile(Inputs{Lookup: ncbitax.LookupResult{Requested: v.ID, Status: ncbitax.StatusFound, Taxon: &v, Meta: meta}})
	if err != nil {
		t.Fatal(err)
	}
	if pv.Group != model.GroupVirus || pv.Coverage.Applicable != 17 || pv.Coverage.Filled != 3 {
		t.Fatalf("virus coverage = %d/%d (group %s), want 3/17", pv.Coverage.Filled, pv.Coverage.Applicable, pv.Group)
	}
	for _, f := range pv.Coverage.PerField {
		if f.Field == "gramStain" && f.Status != "notApplicable" {
			t.Fatal("Gram stain must be not applicable to viruses")
		}
		if f.Field == "regions" && f.Status != "notAvailable" {
			t.Fatal("regions have no verified source in v1 and must show not available")
		}
	}
	// Helminth and protozoan share the cellular field list minus bacteria-only fields: 20-1-3 = 16.
	h := bacterium(t)
	h.Classification = map[string]model.LineageNode{"domain": {Name: "Eukaryota", TaxonID: id(t, 2759)}, "kingdom": {Name: "Metazoa", TaxonID: id(t, 33208)}, "phylum": {Name: "Nematoda", TaxonID: id(t, 6231)}}
	ph, err := Profile(Inputs{Lookup: ncbitax.LookupResult{Requested: h.ID, Status: ncbitax.StatusFound, Taxon: &h, Meta: meta}})
	if err != nil {
		t.Fatal(err)
	}
	if ph.Group != model.GroupHelminth || ph.Coverage.Applicable != 16 {
		t.Fatalf("helminth applicable = %d (group %s), want 16", ph.Coverage.Applicable, ph.Group)
	}
}

func TestMergedIDProducesNote(t *testing.T) {
	tx := bacterium(t)
	p, err := Profile(Inputs{Lookup: ncbitax.LookupResult{Requested: id(t, 469598), Status: ncbitax.StatusMerged, Taxon: &tx, Meta: meta}})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Notes) == 0 || p.Notes[0].Kind != "merged" || !strings.Contains(p.Notes[0].Text, "469598") {
		t.Fatalf("merged note missing: %+v", p.Notes)
	}
}

// TestTreatmentIsAlwaysAttributedAndBannered is the treatment-safety contract: every treatment
// summary names its source and date, passed the safety filter, and the banner flag is always set.
func TestTreatmentIsAlwaysAttributedAndBannered(t *testing.T) {
	tx := bacterium(t)
	in := Inputs{
		Lookup:   ncbitax.LookupResult{Requested: tx.ID, Status: ncbitax.StatusFound, Taxon: &tx, Meta: meta},
		Diseases: &wikidata.DiseaseResult{Meta: meta, Diseases: []wikidata.Disease{{CausedBy: tx.ID, QID: "Q9", Label: "testellosis", ICD10CM: []string{"A00.0"}}}},
		Topics: []medlineplus.Topic{
			{Code: "A00.0", Title: "Testellosis", URL: "https://medlineplus.gov/testellosis.html", TreatmentLead: "The treatment is antibiotics.", Meta: meta},
			{Code: "A00.0", Title: "Bacterial Infections", URL: "https://medlineplus.gov/bacterialinfections.html", IsGeneral: true, TreatmentLead: "General text.", Meta: meta},
		},
	}
	p, err := Profile(in)
	if err != nil {
		t.Fatal(err)
	}
	if !p.Treatment.BannerRequired {
		t.Fatal("banner flag must always be true")
	}
	if len(p.Treatment.Summaries) != 1 {
		t.Fatalf("general topics must not supply treatment summaries: %+v", p.Treatment.Summaries)
	}
	for _, s := range p.Treatment.Summaries {
		if s.Prov.Source == "" || s.Prov.FetchedAt == "" || s.Prov.URL == "" || s.Prov.Note == "" {
			t.Fatalf("treatment summary without full attribution: %+v", s.Prov)
		}
	}
	if len(p.Treatment.LinkOuts) < 2 {
		t.Fatal("treatment must always offer link-outs")
	}
	// An organism with no sources at all still gets the banner and link-outs, never generic text.
	empty, err := Profile(Inputs{Lookup: in.Lookup})
	if err != nil {
		t.Fatal(err)
	}
	if !empty.Treatment.BannerRequired || len(empty.Treatment.Summaries) != 0 || len(empty.Treatment.LinkOuts) == 0 {
		t.Fatalf("empty treatment must be banner + link-outs only: %+v", empty.Treatment)
	}
}

func TestGenomeKeepsAllAssembliesAndBasis(t *testing.T) {
	tx := bacterium(t)
	gc := 50.79
	rep := &ncbigenome.Report{Total: 2, Meta: meta, Assemblies: []model.Assembly{
		{Accession: "GCF_1", SizeBp: 4641652, GCPercent: &gc}, {Accession: "GCF_2", SizeBp: 5594605},
	}}
	p, err := Profile(Inputs{Lookup: ncbitax.LookupResult{Requested: tx.ID, Status: ncbitax.StatusFound, Taxon: &tx, Meta: meta},
		Genome: rep, GenomeRule: ncbigenome.RuleReference})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Genome.Assemblies) != 2 || p.Genome.Basis != string(ncbigenome.RuleReference) {
		t.Fatalf("both reference assemblies must be shown with the rule: %+v", p.Genome)
	}
	if p.Genome.Assemblies[1].Value.GCPercent != nil {
		t.Fatal("missing GC must stay nil, never 0")
	}
}

func TestNoTaxonomyIsAnError(t *testing.T) {
	if _, err := Profile(Inputs{}); err == nil {
		t.Fatal("a profile without a taxonomy record must fail")
	}
}
