package profile_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/reeper316099/pathogenexplorer/internal/diag"
	"github.com/reeper316099/pathogenexplorer/internal/model"
	"github.com/reeper316099/pathogenexplorer/internal/profile"
	"github.com/reeper316099/pathogenexplorer/internal/resolve"
	"github.com/reeper316099/pathogenexplorer/internal/safety"
	"github.com/reeper316099/pathogenexplorer/internal/seed"
	"github.com/reeper316099/pathogenexplorer/internal/testfix"
)

// These tests replay recorded fixtures (no network). See testdata/fixtures/api.

// setup builds a builder and resolver over the replayed fixtures and the committed seed.
func setup(t *testing.T) (*profile.Builder, *resolve.Resolver, *testfix.Replayer) {
	t.Helper()
	fs, err := testfix.Load(testfix.Dir())
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join("..", "..", "data", "seed-pathogens.json"))
	if err != nil {
		t.Fatal(err)
	}
	sd, err := seed.Load(data)
	if err != nil {
		t.Fatal(err)
	}
	rp := testfix.NewReplayer(fs)
	b := profile.NewBuilder(rp, diag.New(""), sd)
	return b, resolve.New(b.Tax, sd), rp
}

// build loads one test-set profile.
func build(t *testing.T, b *profile.Builder, id string) model.PathogenProfile {
	t.Helper()
	tid, err := model.ParseTaxonID(id)
	if err != nil {
		t.Fatal(err)
	}
	p, err := b.Build(context.Background(), tid)
	if err != nil {
		t.Fatalf("build %s: %v", id, err)
	}
	return p
}

func TestWholeTestSetBuildsFromFixtures(t *testing.T) {
	b, _, rp := setup(t)
	for _, tc := range testfix.TestSet {
		t.Run(tc.Label, func(t *testing.T) {
			tid, err := model.ParseTaxonID(tc.ID)
			if err != nil {
				t.Fatal(err)
			}
			p, err := b.Build(context.Background(), tid)
			if tc.ExpectNoRecord {
				if !errors.Is(err, profile.ErrNoRecord) {
					t.Fatalf("want ErrNoRecord, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if p.ScientificName.Value != tc.Name || string(p.Group) != tc.Group {
				t.Fatalf("got %q (%s), want %q (%s)", p.ScientificName.Value, p.Group, tc.Name, tc.Group)
			}
			if len(p.Errors) != 0 {
				t.Fatalf("section errors with complete fixtures: %+v", p.Errors)
			}
			assertProvenance(t, p)
			assertTreatmentSafe(t, p)
		})
	}
	if len(rp.Miss) > 0 {
		t.Fatalf("requests without fixtures (re-record?): %v", rp.Miss)
	}
}

// assertProvenance checks that every displayed value carries a source, URL and fetch time.
func assertProvenance(t *testing.T, p model.PathogenProfile) {
	t.Helper()
	check := func(where string, pr model.Provenance) {
		if pr.Source == "" || pr.URL == "" || pr.FetchedAt == "" || pr.Kind == "" || pr.License == "" {
			t.Errorf("%s: incomplete provenance %+v", where, pr)
		}
	}
	check("name", p.ScientificName.Prov)
	for _, l := range [][]model.Sourced[string]{p.Hosts, p.Transmission, p.Tissues, p.Physical.GramStain, p.Physical.CellShape, p.Physical.Motility, p.Physical.Size, p.Prevention.Vaccines, p.Names.Common} {
		for _, v := range l {
			check(v.Value, v.Prov)
		}
	}
	for _, a := range p.Genome.Assemblies {
		check(a.Value.Accession, a.Prov)
	}
	for _, d := range p.Diseases {
		check(d.Name, d.Prov)
	}
	if p.Summary != nil {
		check("summary", p.Summary.Prov)
	}
}

// assertTreatmentSafe re-checks the treatment contract on real data.
func assertTreatmentSafe(t *testing.T, p model.PathogenProfile) {
	t.Helper()
	if !p.Treatment.BannerRequired {
		t.Error("treatment banner flag missing")
	}
	for _, s := range p.Treatment.Summaries {
		if !safety.TreatmentSentenceOK(s.Value.Text) || s.Prov.Source == "" || s.Prov.FetchedAt == "" {
			t.Errorf("unsafe or unattributed treatment summary: %+v", s)
		}
	}
	for _, d := range p.Diseases {
		for _, pi := range d.PatientInfo {
			for _, para := range strings.Split(pi.Value.Overview, "\n\n") {
				if !safety.ParagraphOK(para) {
					t.Errorf("unsafe overview paragraph shown: %q", para)
				}
			}
		}
	}
}

func TestSpecificFacts(t *testing.T) {
	b, _, _ := setup(t)
	ecoli := build(t, b, "562")
	if len(ecoli.Genome.Assemblies) != 2 || ecoli.Genome.Basis == "" {
		t.Errorf("E. coli should show both reference genomes with the rule: %+v", ecoli.Genome)
	}
	if len(ecoli.PathogenLists) == 0 {
		t.Error("E. coli should appear on curated lists (directly or via Enterobacterales)")
	}
	frag := build(t, b, "43352")
	if len(frag.Genome.Assemblies) != 0 {
		t.Error("D. fragilis has no assembly; genome must be not available")
	}
	sars := build(t, b, "2697049")
	if sars.Rank != "no rank" || len(sars.Notes) == 0 || sars.Notes[0].Kind != "noRank" {
		t.Errorf("SARS-CoV-2 should carry a no-rank note: rank %q notes %+v", sars.Rank, sars.Notes)
	}
	viaSarbeco := false
	for _, l := range sars.PathogenLists {
		if l.Via != nil && l.Via.Name == "Sarbecovirus" {
			viaSarbeco = true
		}
	}
	if !viaSarbeco {
		t.Errorf("SARS-CoV-2 should be listed via the subgenus Sarbecovirus: %+v", sars.PathogenLists)
	}
	if sars.Genome.MolType == nil || sars.Genome.MolType.Value != "ssRNA(+)" {
		t.Errorf("SARS-CoV-2 genome type: %+v", sars.Genome.MolType)
	}
	merged := build(t, b, "469598")
	if merged.TaxonID != 562 || len(merged.Notes) == 0 || merged.Notes[0].Kind != "merged" {
		t.Errorf("469598 should resolve to 562 with a merged note: %d %+v", merged.TaxonID, merged.Notes)
	}
	toxLists := build(t, b, "5811")
	for _, l := range toxLists.PathogenLists {
		if l.Via == nil {
			t.Errorf("T. gondii is on no list directly, got %+v", l)
		}
	}
	tox := build(t, b, "5811")
	if len(tox.Genome.Assemblies) == 0 || tox.Genome.Assemblies[0].Value.Organelles != 1 {
		t.Errorf("T. gondii assembly should report 1 organelle (apicoplast) so the UI can label the size")
	}
	hiv := build(t, b, "11676")
	if len(hiv.Diseases) != 0 {
		t.Log("HIV-1 now has Wikidata diseases attached; update the Phase 1 report")
	}
}

func TestResolver(t *testing.T) {
	_, r, _ := setup(t)
	ctx := context.Background()
	res := func(q string) resolve.Result {
		out, err := r.Resolve(ctx, q, "")
		if err != nil {
			t.Fatalf("%q: %v", q, err)
		}
		return out
	}
	auris := res("Candida auris")
	if auris.Kind != resolve.KindUnique || auris.Candidates[0].TaxonID != 498019 || auris.Candidates[0].Note == "" {
		t.Errorf("renamed organism should resolve uniquely with a note: %+v", auris)
	}
	cdiff := res("Clostridium difficile")
	if cdiff.Kind != resolve.KindUnique || cdiff.Candidates[0].TaxonID != 1496 {
		t.Errorf("former name should resolve to 1496: %+v", cdiff)
	}
	for _, q := range []string{"yeast", "strep"} {
		got := res(q)
		if got.Kind != resolve.KindAmbiguous || len(got.Candidates) < 2 {
			t.Errorf("%q must be ambiguous with several candidates, got %s/%d", q, got.Kind, len(got.Candidates))
		}
	}
	ecoli := res("e. coli")
	if len(ecoli.Candidates) == 0 || ecoli.Candidates[0].TaxonID != 562 {
		t.Errorf("abbreviation should rank E. coli first: %+v", ecoli.Candidates)
	}
	merged := res("469598")
	if merged.Kind != resolve.KindUnique || merged.Candidates[0].TaxonID != 562 || !strings.Contains(merged.Candidates[0].Note, "merged") {
		t.Errorf("merged ID: %+v", merged)
	}
	deleted := res("3")
	if deleted.Kind != resolve.KindNone || !strings.Contains(deleted.Message, "deleted") {
		t.Errorf("deleted ID: %+v", deleted)
	}
	typo := res("staphylococus aureus")
	if len(typo.Candidates) == 0 || typo.Candidates[0].TaxonID != 1280 {
		t.Errorf("typo should still find S. aureus first: %+v", typo.Candidates)
	}
}
