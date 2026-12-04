// Package profile orchestrates one profile load: it fetches each section from its source
// (concurrently where independent), records per-section failures instead of failing the whole
// page, then hands everything to merge.Profile.
//
// Dependency order:
//
//	taxonomy (required) ─┬─ names ── BacDive (needs type strain keys; bacteria only)
//	                     ├─ genome assemblies + 4 level counts
//	                     ├─ Wikidata organism facts ── Wikipedia summary (needs sitelink)
//	                     └─ Wikidata diseases ── MedlinePlus (needs ICD-10-CM codes)
package profile

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/reeper316099/pathogenexplorer/internal/diag"
	"github.com/reeper316099/pathogenexplorer/internal/merge"
	"github.com/reeper316099/pathogenexplorer/internal/model"
	"github.com/reeper316099/pathogenexplorer/internal/netlayer"
	"github.com/reeper316099/pathogenexplorer/internal/seed"
	"github.com/reeper316099/pathogenexplorer/internal/sources"
	"github.com/reeper316099/pathogenexplorer/internal/sources/bacdive"
	"github.com/reeper316099/pathogenexplorer/internal/sources/medlineplus"
	"github.com/reeper316099/pathogenexplorer/internal/sources/ncbigenome"
	"github.com/reeper316099/pathogenexplorer/internal/sources/ncbitax"
	"github.com/reeper316099/pathogenexplorer/internal/sources/wikidata"
	"github.com/reeper316099/pathogenexplorer/internal/sources/wikipedia"
)

// maxICDLookups caps MedlinePlus requests per profile (SARS-CoV-2 links many diseases).
const maxICDLookups = 8

// ErrNoRecord means the taxon ID has no current NCBI record.
var ErrNoRecord = errors.New("no current NCBI Taxonomy record")

// Builder holds one client per source.
type Builder struct {
	Tax    *ncbitax.Client
	Genome *ncbigenome.Client
	WD     *wikidata.Client
	WP     *wikipedia.Client
	MP     *medlineplus.Client
	BD     *bacdive.Client
	Seed   *seed.Seed
}

// NewBuilder wires every client to the same Getter and diagnostics log.
func NewBuilder(g sources.Getter, log *diag.Logger, s *seed.Seed) *Builder {
	return &Builder{Tax: ncbitax.New(g, log), Genome: ncbigenome.New(g, log), WD: wikidata.New(g, log),
		WP: wikipedia.New(g, log), MP: medlineplus.New(g, log), BD: bacdive.New(g, log), Seed: s}
}

// Parts says which sources a build asks. NCBI's taxonomy record is always asked, because it is
// what tells the others which organism (and which related taxa) to look up.
type Parts struct {
	Names, BacDive, Genome, Organisms, Summary, Diseases, PatientInfo bool
}

// AllParts is a full profile.
var AllParts = Parts{Names: true, BacDive: true, Genome: true, Organisms: true, Summary: true, Diseases: true, PatientInfo: true}

// Build loads every section for id and merges them. Only a missing taxonomy record (or a failure
// to load it) is an error; any other failing section is reported in profile.Errors.
func (b *Builder) Build(ctx context.Context, id model.TaxonID) (model.PathogenProfile, error) {
	return b.BuildParts(ctx, id, AllParts)
}

// BuildParts is Build restricted to the chosen sources. Sections that were not asked for come
// out empty, so a partial profile must only be read for the sources it asked. BacDive needs
// Names (the type strain numbers), the Wikipedia summary needs Organisms (the article title) and
// patient information needs Diseases (the ICD-10-CM codes); callers set both.
func (b *Builder) BuildParts(ctx context.Context, id model.TaxonID, want Parts) (model.PathogenProfile, error) {
	lr, err := b.Tax.ByID(ctx, id)
	if err != nil {
		return model.PathogenProfile{}, err
	}
	if lr.Status == ncbitax.StatusNotFound || lr.Taxon == nil {
		return model.PathogenProfile{}, fmt.Errorf("%w: %s", ErrNoRecord, id)
	}
	t := *lr.Taxon
	group := ncbitax.GroupOf(t)
	in := merge.Inputs{Lookup: lr, GenomeRule: ncbigenome.RuleFor(group)}
	var mu sync.Mutex
	fail := func(section string, err error) {
		mu.Lock()
		defer mu.Unlock()
		kind := string(netlayer.KindOf(err))
		if kind == "" {
			kind = "bad_response"
		}
		in.Errors = append(in.Errors, model.SectionError{Section: section, Kind: kind, Message: err.Error()})
	}
	var wg sync.WaitGroup
	run := func(f func()) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			f()
		}()
	}

	run(func() { // names, then BacDive for bacteria
		if !want.Names {
			return
		}
		nr, err := b.Tax.Names(ctx, t.ID)
		if err != nil {
			fail("names", err)
			return
		}
		mu.Lock()
		in.Names = &nr
		mu.Unlock()
		if !want.BacDive || group != model.GroupBacteria || t.Rank != "species" || len(nr.TypeStrainKeys) == 0 {
			return
		}
		m, err := b.BD.ForSpecies(ctx, t.ID, nr.TypeStrainKeys)
		if err != nil {
			fail("biology", err)
			return
		}
		mu.Lock()
		in.BacDive = m
		mu.Unlock()
	})
	run(func() { // genome assemblies and level counts
		if !want.Genome {
			return
		}
		rep, err := b.Genome.Assemblies(ctx, t.ID, in.GenomeRule)
		if err != nil {
			fail("genome", err)
			return
		}
		var counts []merge.LevelCount
		for _, lvl := range ncbigenome.Levels {
			n, meta, err := b.Genome.LevelCount(ctx, t.ID, lvl)
			if err != nil {
				fail("genome", err)
				return
			}
			counts = append(counts, merge.LevelCount{Level: lvl, Count: n, Meta: meta})
		}
		mu.Lock()
		in.Genome, in.LevelCounts = &rep, counts
		mu.Unlock()
	})
	ids := WikidataTaxa(t)
	run(func() { // Wikidata organism facts, then Wikipedia via the sitelink
		if !want.Organisms {
			return
		}
		org, err := b.WD.Organisms(ctx, ids)
		if err != nil {
			fail("wikidata", err)
			return
		}
		mu.Lock()
		in.Organisms = &org
		mu.Unlock()
		o := org.ByTaxon[t.ID]
		if !want.Summary || o == nil || o.EnwikiTitle == "" {
			return
		}
		s, err := b.WP.ForItem(ctx, o.EnwikiTitle, o.QID)
		if err != nil && !errors.Is(err, wikipedia.ErrMismatch) {
			fail("summary", err)
			return
		}
		mu.Lock()
		in.Summary = s
		mu.Unlock()
	})
	run(func() { // Wikidata diseases, then MedlinePlus by ICD-10-CM code
		if !want.Diseases {
			return
		}
		dr, err := b.WD.Diseases(ctx, ids)
		if err != nil {
			fail("wikidata", err)
			return
		}
		mu.Lock()
		in.Diseases = &dr
		mu.Unlock()
		if !want.PatientInfo {
			return
		}
		var topics []medlineplus.Topic
		seen := map[string]bool{}
		for _, d := range dr.Diseases {
			for _, code := range d.ICD10CM {
				if seen[code] || len(seen) == maxICDLookups {
					continue
				}
				seen[code] = true
				ts, err := b.MP.ByICD10CM(ctx, code)
				if err != nil {
					fail("patientInfo", err)
					continue
				}
				topics = append(topics, ts...)
			}
		}
		mu.Lock()
		in.Topics = topics
		mu.Unlock()
	})
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return model.PathogenProfile{}, err
	}
	if b.Seed != nil {
		in.Lists = append(b.Seed.Memberships(t.ID), b.Seed.AncestorMemberships(t.ParentIDs, t.ID)...)
	}
	return merge.Profile(in)
}

// WikidataTaxa lists the taxa whose Wikidata facts may be used for t: t itself, the species it
// belongs to (for no-rank viruses and strains), and its genus. Higher ranks are not used: a
// family-level fact is too broad to show on an organism page.
func WikidataTaxa(t ncbitax.Taxon) []model.TaxonID {
	ids := []model.TaxonID{t.ID}
	for _, key := range []string{"species", "genus"} {
		if n, ok := t.Classification[key]; ok && n.TaxonID != t.ID {
			ids = append(ids, n.TaxonID)
		}
	}
	return ids
}
