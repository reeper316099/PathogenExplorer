// Package merge combines what each source returned into one PathogenProfile. It is a pure
// function (no network), so every rule is unit-tested with hand-built inputs. The rules
// (also in ALGORITHMS.md):
//
//  1. Identity: the NCBI taxon ID is the key. Other sources are attached only through verified
//     cross-references (Wikidata P685 = taxon ID; Wikipedia via that item's sitelink and a
//     matching wikibase_item; BacDive via NCBI's type strain plus BacDive's own NCBI ID; MedlinePlus
//     via ICD-10-CM codes on the Wikidata disease item). Never by matching name strings.
//  2. Provenance: every value carries its source, record ID, URL, fetch time, kind and licence.
//  3. No silent winners: when two sources give different values for the same field (e.g. Gram
//     stain from BacDive and from Wikidata), both are kept and a Conflict is recorded.
//  4. Rank: Wikidata facts attached to an ancestor (species above a no-rank virus, or the genus)
//     are used only when the organism itself has none for that field, and are labeled AtRank.
//  5. Coverage: filled ÷ applicable over model.CoverageFields for the organism's group.
package merge

import (
	"fmt"
	"net/url"
	"sort"
	"strings"

	"github.com/reeper316099/pathogenexplorer/internal/model"
	"github.com/reeper316099/pathogenexplorer/internal/sources"
	"github.com/reeper316099/pathogenexplorer/internal/sources/bacdive"
	"github.com/reeper316099/pathogenexplorer/internal/sources/medlineplus"
	"github.com/reeper316099/pathogenexplorer/internal/sources/ncbigenome"
	"github.com/reeper316099/pathogenexplorer/internal/sources/ncbitax"
	"github.com/reeper316099/pathogenexplorer/internal/sources/wikidata"
	"github.com/reeper316099/pathogenexplorer/internal/sources/wikipedia"
)

// LevelCount is one assembly-level count with its fetch metadata.
type LevelCount struct {
	Level string
	Count int64
	Meta  sources.Meta
}

// Inputs is everything the profile builder fetched. Any pointer may be nil (not fetched or
// failed); failures are listed in Errors and the affected fields become "not available".
type Inputs struct {
	Lookup      ncbitax.LookupResult // must have Status found or merged
	Names       *ncbitax.NameReport
	Genome      *ncbigenome.Report
	GenomeRule  ncbigenome.Rule
	LevelCounts []LevelCount
	Organisms   *wikidata.OrganismResult
	Diseases    *wikidata.DiseaseResult
	Summary     *wikipedia.Summary
	Topics      []medlineplus.Topic
	BacDive     *bacdive.Morphology
	Lists       []model.ListMembership // from the seed, including ancestor memberships
	Errors      []model.SectionError
}

// Profile builds the profile. It returns an error only if the taxonomy record is missing,
// because without it there is no identity to attach anything to.
func Profile(in Inputs) (model.PathogenProfile, error) {
	t := in.Lookup.Taxon
	if t == nil {
		return model.PathogenProfile{}, fmt.Errorf("merge: no taxonomy record")
	}
	taxProv := in.Lookup.Meta.Prov(ncbitax.SourceName, t.ID.String(), ncbitax.PageURL(t.ID), model.KindCurated, ncbitax.License)
	group := ncbitax.GroupOf(*t)
	p := model.PathogenProfile{
		TaxonID: t.ID, Rank: t.Rank, ScientificName: model.Of(t.Name, taxProv), Authority: t.Authority,
		Group: group, LineageProv: taxProv,
		Names: model.Names{Common: []model.Sourced[string]{}, Synonyms: []model.Sourced[model.Synonym]{}},
		Notes: []model.TaxonNote{}, PathogenLists: nonNil(in.Lists),
		Hosts: []model.Sourced[string]{}, Transmission: []model.Sourced[string]{}, Tissues: []model.Sourced[string]{},
		Diseases: []model.Disease{}, Conflicts: []model.Conflict{}, Errors: nonNil(in.Errors),
		Physical: model.Physical{GramStain: []model.Sourced[string]{}, CellShape: []model.Sourced[string]{},
			Motility: []model.Sourced[string]{}, Size: []model.Sourced[string]{}},
		Treatment:  model.Treatment{BannerRequired: true, Summaries: []model.Sourced[model.TreatmentSummary]{}, LinkOuts: []model.LinkOut{}},
		Prevention: model.Prevention{Vaccines: []model.Sourced[string]{}, LinkOuts: []model.LinkOut{}},
	}
	p.Lineage = lineage(*t)
	p.Notes = notes(in.Lookup, *t)
	addNames(&p, in.Names)
	addGenome(&p, in, *t, taxProv)
	addWikidata(&p, in, *t)
	addSummary(&p, in.Summary)
	addBacDive(&p, in.BacDive)
	addPatientInfo(&p, in.Topics)
	addLinkOuts(&p)
	p.Conflicts = append(p.Conflicts, gramConflicts(p.Physical.GramStain)...)
	p.Coverage = Coverage(p)
	p.Sources = collectSources(p)
	return p, nil
}

// nonNil turns a nil slice into an empty one so JSON always has [] (never null).
func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// lineage returns the classification, adding the taxon itself when it has no major rank.
func lineage(t ncbitax.Taxon) []model.LineageNode {
	out := append([]model.LineageNode{}, t.Lineage...)
	if len(out) == 0 || out[len(out)-1].TaxonID != t.ID {
		out = append(out, model.LineageNode{Rank: t.Rank, Name: t.Name, TaxonID: t.ID})
	}
	return out
}

// notes explains merges, rank caveats and virus naming.
func notes(l ncbitax.LookupResult, t ncbitax.Taxon) []model.TaxonNote {
	n := []model.TaxonNote{}
	if l.Status == ncbitax.StatusMerged {
		n = append(n, model.TaxonNote{Kind: "merged", Text: fmt.Sprintf(
			"Taxon ID %s was merged into %s (%s). NCBI now uses %s.", l.Requested, t.ID, t.Name, t.ID)})
	}
	switch {
	case t.Rank == "no rank":
		text := "NCBI gives this record no rank."
		if sp, ok := t.Classification["species"]; ok && sp.TaxonID != t.ID {
			text += fmt.Sprintf(" It sits below the species %s; information for that species may not hold for this record, and vice versa.", sp.Name)
		}
		n = append(n, model.TaxonNote{Kind: "noRank", Text: text})
	case t.Rank != "species" && t.Rank != "subspecies" && t.Rank != "strain" && t.Rank != "serotype":
		n = append(n, model.TaxonNote{Kind: "aboveSpecies", Text: fmt.Sprintf(
			"This is a %s-level record that covers several species; facts here may not apply to every member.", t.Rank)})
	}
	return n
}

// addNames copies NCBI common names and synonyms with NCBI provenance.
func addNames(p *model.PathogenProfile, nr *ncbitax.NameReport) {
	if nr == nil {
		return
	}
	prov := nr.Meta.Prov(ncbitax.SourceName, nr.ID.String(), ncbitax.PageURL(nr.ID), model.KindCurated, ncbitax.License)
	for _, c := range nr.CommonNames {
		p.Names.Common = append(p.Names.Common, model.Of(c, prov))
	}
	for _, s := range nr.Synonyms {
		p.Names.Synonyms = append(p.Names.Synonyms, model.Of(s, prov))
	}
}

// addGenome fills the Genome tab from NCBI. Several assemblies are shown side by side.
func addGenome(p *model.PathogenProfile, in Inputs, t ncbitax.Taxon, taxProv model.Provenance) {
	g := model.Genome{Basis: string(in.GenomeRule), Assemblies: []model.Sourced[model.Assembly]{}, LevelCounts: []model.Sourced[model.LevelCount]{}}
	if in.Genome != nil {
		for _, a := range in.Genome.Assemblies {
			prov := in.Genome.Meta.Prov(ncbigenome.SourceName, a.Accession, ncbigenome.AssemblyPageURL(a.Accession), model.KindCurated, ncbigenome.License)
			prov.Note = "GC% derived by this app from NCBI's gc_count ÷ atgc_count; NCBI's own rounded value shown alongside"
			g.Assemblies = append(g.Assemblies, model.Of(a, prov))
		}
		g.Shown, g.Total = len(in.Genome.Assemblies), in.Genome.Total
	}
	if t.MolType != "" && p.Group == model.GroupVirus {
		mt := model.Of(t.MolType, taxProv)
		g.MolType = &mt
	}
	if t.AssemblyCount != nil {
		c := model.Of(*t.AssemblyCount, taxProv)
		g.AllCount = &c
	}
	for _, lc := range in.LevelCounts {
		prov := lc.Meta.Prov(ncbigenome.SourceName, t.ID.String(), ncbigenome.PageURL(t.ID), model.KindCurated, ncbigenome.License)
		g.LevelCounts = append(g.LevelCounts, model.Of(model.LevelCount{Level: lc.Level, Count: lc.Count}, prov))
	}
	p.Genome = g
}

// rankLevel returns the AtRank label for values from an ancestor, or nil for the taxon itself.
func rankLevel(lin []model.LineageNode, self, from model.TaxonID) *model.RankLevel {
	if from == self {
		return nil
	}
	for _, n := range lin {
		if n.TaxonID == from {
			return &model.RankLevel{TaxonID: n.TaxonID, Name: n.Name, Rank: n.Rank}
		}
	}
	return &model.RankLevel{TaxonID: from, Rank: "ancestor"}
}

// candidateOrder lists the taxa whose Wikidata facts may be used: the organism first, then
// ancestors from nearest to farthest (as they appear reversed in the lineage).
func candidateOrder(lin []model.LineageNode, self model.TaxonID, have map[model.TaxonID]bool) []model.TaxonID {
	order := []model.TaxonID{self}
	for i := len(lin) - 1; i >= 0; i-- {
		if id := lin[i].TaxonID; id != self && have[id] {
			order = append(order, id)
		}
	}
	return order
}

// addWikidata adds hosts, routes, Gram stain, sizes and diseases, using the nearest taxon that has
// any value for each field (rule 4).
func addWikidata(p *model.PathogenProfile, in Inputs, t ncbitax.Taxon) {
	if in.Organisms != nil {
		have := map[model.TaxonID]bool{}
		for id := range in.Organisms.ByTaxon {
			have[id] = true
		}
		order := candidateOrder(p.Lineage, t.ID, have)
		pick := func(get func(*wikidata.Organism) []wikidata.Value) ([]wikidata.Value, *wikidata.Organism) {
			for _, id := range order {
				if o := in.Organisms.ByTaxon[id]; o != nil && len(get(o)) > 0 {
					return get(o), o
				}
			}
			return nil, nil
		}
		mk := func(vals []wikidata.Value, o *wikidata.Organism) []model.Sourced[string] {
			out := []model.Sourced[string]{}
			for _, v := range vals {
				prov := in.Organisms.Meta.Prov(wikidata.SourceName, o.QID, wikidata.ItemURL(o.QID), model.KindCrowdsourced, wikidata.License)
				prov.AtRank = rankLevel(p.Lineage, t.ID, o.TaxonID)
				out = append(out, model.Of(v.Label, prov))
			}
			return out
		}
		if v, o := pick(func(o *wikidata.Organism) []wikidata.Value { return o.Hosts }); o != nil {
			p.Hosts = mk(v, o)
		}
		if v, o := pick(func(o *wikidata.Organism) []wikidata.Value { return o.Routes }); o != nil {
			p.Transmission = mk(v, o)
		}
		if p.Group == model.GroupBacteria {
			if v, o := pick(func(o *wikidata.Organism) []wikidata.Value { return o.Gram }); o != nil {
				p.Physical.GramStain = append(p.Physical.GramStain, mk(v, o)...)
			}
		}
		for _, id := range order {
			o := in.Organisms.ByTaxon[id]
			if o == nil || len(o.Sizes) == 0 {
				continue
			}
			for _, s := range o.Sizes {
				prov := in.Organisms.Meta.Prov(wikidata.SourceName, o.QID, wikidata.ItemURL(o.QID), model.KindCrowdsourced, wikidata.License)
				prov.AtRank = rankLevel(p.Lineage, t.ID, o.TaxonID)
				p.Physical.Size = append(p.Physical.Size, model.Of(fmt.Sprintf("%g %s (%s)", s.Amount, s.Unit, s.Measure), prov))
			}
			break
		}
	}
	if in.Diseases == nil {
		return
	}
	byTaxon := map[model.TaxonID][]wikidata.Disease{}
	have := map[model.TaxonID]bool{}
	for _, d := range in.Diseases.Diseases {
		byTaxon[d.CausedBy] = append(byTaxon[d.CausedBy], d)
		have[d.CausedBy] = true
	}
	for _, id := range candidateOrder(p.Lineage, t.ID, have) {
		ds := byTaxon[id]
		if len(ds) == 0 {
			continue
		}
		for _, d := range ds {
			prov := in.Diseases.Meta.Prov(wikidata.SourceName, d.QID, wikidata.ItemURL(d.QID), model.KindCrowdsourced, wikidata.License)
			prov.AtRank = rankLevel(p.Lineage, t.ID, id)
			md := model.Disease{Name: d.Label, WikidataID: d.QID, ICD10CM: nonNil(d.ICD10CM), Prov: prov,
				Routes: []model.Sourced[string]{}, Sites: []model.Sourced[string]{}, PatientInfo: []model.Sourced[model.PatientInfo]{}}
			for _, r := range d.Routes {
				md.Routes = append(md.Routes, model.Of(r.Label, prov))
			}
			for _, s := range d.Sites {
				md.Sites = append(md.Sites, model.Of(s.Label, prov))
				p.Tissues = appendLabel(p.Tissues, model.Of(s.Label, prov))
			}
			for _, v := range d.Vaccines {
				vp := in.Diseases.Meta.Prov(wikidata.SourceName, v.QID, wikidata.ItemURL(v.QID), model.KindCrowdsourced, wikidata.License)
				vp.AtRank = prov.AtRank
				p.Prevention.Vaccines = appendLabel(p.Prevention.Vaccines, model.Of(v.Label, vp))
			}
			if len(p.Transmission) == 0 || allFromDiseases(p.Transmission) {
				for _, r := range d.Routes {
					rp := prov
					rp.Note = "route recorded on the disease " + d.Label
					p.Transmission = appendLabel(p.Transmission, model.Of(r.Label, rp))
				}
			}
			p.Diseases = append(p.Diseases, md)
		}
		break // nearest taxon with diseases wins; farther ancestors are not mixed in
	}
}

// allFromDiseases reports whether every transmission value came from a disease (not the organism).
func allFromDiseases(vals []model.Sourced[string]) bool {
	for _, v := range vals {
		if !strings.HasPrefix(v.Prov.Note, "route recorded on the disease") {
			return false
		}
	}
	return true
}

// appendLabel adds v unless a value with the same label (case-insensitive) is present.
func appendLabel(list []model.Sourced[string], v model.Sourced[string]) []model.Sourced[string] {
	for _, x := range list {
		if strings.EqualFold(x.Value, v.Value) {
			return list
		}
	}
	return append(list, v)
}

// addSummary attaches the Wikipedia extract with CC BY-SA attribution.
func addSummary(p *model.PathogenProfile, s *wikipedia.Summary) {
	if s == nil {
		return
	}
	prov := s.Meta.Prov(wikipedia.SourceName, s.Revision, s.PageURL, model.KindCrowdsourced, wikipedia.License)
	prov.Note = "Text shown unmodified. Licence: " + wikipedia.LicenseURL
	v := model.Of(model.TextSummary{Title: s.Title, Extract: s.Extract}, prov)
	p.Summary = &v
}

// addBacDive adds curated morphology (bacteria only).
func addBacDive(p *model.PathogenProfile, m *bacdive.Morphology) {
	if m == nil || p.Group != model.GroupBacteria {
		return
	}
	prov := m.Meta.Prov(bacdive.SourceName, fmt.Sprint(m.BacDiveID), bacdive.PageURL(m.BacDiveID), model.KindCurated, bacdive.License)
	prov.Note = "Type strain of the species (BacDive record verified to match this NCBI taxon)"
	for _, g := range m.GramStain {
		p.Physical.GramStain = append(p.Physical.GramStain, model.Of("Gram-"+g, prov))
	}
	for _, s := range m.CellShape {
		p.Physical.CellShape = append(p.Physical.CellShape, model.Of(s, prov))
	}
	for _, s := range m.Motility {
		p.Physical.Motility = append(p.Physical.Motility, model.Of(motilityText(s), prov))
	}
	for _, s := range m.CellSize {
		p.Physical.Size = append(p.Physical.Size, model.Of(s, prov))
	}
}

// motilityText turns BacDive's yes/no into words.
func motilityText(s string) string {
	switch strings.ToLower(s) {
	case "yes":
		return "motile"
	case "no":
		return "non-motile"
	}
	return s
}

// gramClass reduces a Gram stain description to positive/negative/variable for comparison only.
func gramClass(s string) string {
	l := strings.ToLower(s)
	switch {
	case strings.Contains(l, "variable"):
		return "variable"
	case strings.Contains(l, "negative"):
		return "negative"
	case strings.Contains(l, "positive"):
		return "positive"
	}
	return l
}

// gramConflicts records a conflict when sources disagree about Gram stain (rule 3).
func gramConflicts(vals []model.Sourced[string]) []model.Conflict {
	classes := map[string]bool{}
	for _, v := range vals {
		classes[gramClass(v.Value)] = true
	}
	if len(classes) <= 1 {
		return nil
	}
	return []model.Conflict{{Field: "gramStain", Values: append([]model.Sourced[string]{}, vals...)}}
}

// addPatientInfo attaches MedlinePlus topics to diseases by ICD-10-CM code and collects safe
// treatment lead sentences.
func addPatientInfo(p *model.PathogenProfile, topics []medlineplus.Topic) {
	for _, tp := range topics {
		prov := tp.Meta.Prov(medlineplus.SourceName, "ICD-10-CM "+tp.Code, tp.URL, model.KindCurated, medlineplus.License)
		prov.Note = medlineplus.Attribution
		info := model.Of(model.PatientInfo{Title: tp.Title, URL: tp.URL, Overview: strings.Join(tp.Overview, "\n\n"), IsGeneral: tp.IsGeneral}, prov)
		for i := range p.Diseases {
			d := &p.Diseases[i]
			if containsStr(d.ICD10CM, tp.Code) && !hasInfoURL(d.PatientInfo, tp.URL) {
				d.PatientInfo = append(d.PatientInfo, info)
				if tp.TreatmentLead != "" && !tp.IsGeneral {
					p.Treatment.Summaries = append(p.Treatment.Summaries,
						model.Of(model.TreatmentSummary{Text: tp.TreatmentLead, Disease: d.Name}, prov))
				}
			}
		}
		if !hasLink(p.Treatment.LinkOuts, tp.URL) {
			p.Treatment.LinkOuts = append(p.Treatment.LinkOuts, model.LinkOut{Label: "MedlinePlus: " + tp.Title, URL: tp.URL, Publisher: "U.S. National Library of Medicine"})
		}
	}
}

// addLinkOuts adds the CDC search link used for treatment, prevention and regions (CDC content is
// link-out only under its syndication terms).
func addLinkOuts(p *model.PathogenProfile) {
	term := p.ScientificName.Value
	if len(p.Diseases) > 0 {
		term = p.Diseases[0].Name
	}
	cdc := model.LinkOut{Label: "Search CDC for “" + term + "”", URL: "https://search.cdc.gov/search/?query=" + url.QueryEscape(term), Publisher: "U.S. Centers for Disease Control and Prevention"}
	p.Treatment.LinkOuts = append(p.Treatment.LinkOuts, cdc)
	p.Prevention.LinkOuts = append(p.Prevention.LinkOuts, p.Treatment.LinkOuts...)
	p.RegionLinkOuts = []model.LinkOut{cdc}
}

// Coverage computes filled / applicable using model.CoverageFields.
func Coverage(p model.PathogenProfile) model.Coverage {
	filled := map[string]bool{
		"scientificName":   p.ScientificName.Value != "",
		"lineage":          len(p.Lineage) > 0,
		"commonNames":      len(p.Names.Common) > 0,
		"synonyms":         len(p.Names.Synonyms) > 0,
		"summary":          p.Summary != nil,
		"genomeAssembly":   len(p.Genome.Assemblies) > 0,
		"assemblyCounts":   len(p.Genome.LevelCounts) > 0,
		"molType":          p.Genome.MolType != nil,
		"gramStain":        len(p.Physical.GramStain) > 0,
		"cellShape":        len(p.Physical.CellShape) > 0,
		"motility":         len(p.Physical.Motility) > 0,
		"size":             len(p.Physical.Size) > 0,
		"diseases":         len(p.Diseases) > 0,
		"hosts":            len(p.Hosts) > 0,
		"transmission":     len(p.Transmission) > 0,
		"tissues":          len(p.Tissues) > 0,
		"regions":          false, // no verified open source in v1 (see DATA-SOURCES.md)
		"patientInfo":      anyPatientInfo(p.Diseases),
		"treatmentSummary": len(p.Treatment.Summaries) > 0,
		"vaccines":         len(p.Prevention.Vaccines) > 0,
	}
	otherRank := map[string]bool{
		"hosts": allAtRank(p.Hosts), "transmission": allAtRank(p.Transmission), "tissues": allAtRank(p.Tissues),
		"gramStain": allAtRank(p.Physical.GramStain), "size": allAtRank(p.Physical.Size),
		"vaccines": allAtRank(p.Prevention.Vaccines), "diseases": len(p.Diseases) > 0 && p.Diseases[0].Prov.AtRank != nil,
	}
	c := model.Coverage{PerField: []model.FieldStatus{}}
	for _, f := range model.CoverageFields {
		fs := model.FieldStatus{Field: f.Key, Label: f.Label, Tab: f.Tab}
		switch {
		case !f.Applies(p.Group):
			fs.Status = "notApplicable"
		case filled[f.Key]:
			fs.Status = "filled"
			fs.AtOtherRank = otherRank[f.Key]
			c.Filled++
			c.Applicable++
		default:
			fs.Status = "notAvailable"
			c.Applicable++
		}
		c.PerField = append(c.PerField, fs)
	}
	return c
}

// allAtRank is true when there are values and every one comes from another rank.
func allAtRank(vals []model.Sourced[string]) bool {
	if len(vals) == 0 {
		return false
	}
	for _, v := range vals {
		if v.Prov.AtRank == nil {
			return false
		}
	}
	return true
}

// anyPatientInfo reports whether any disease has a patient-information page.
func anyPatientInfo(ds []model.Disease) bool {
	for _, d := range ds {
		if len(d.PatientInfo) > 0 {
			return true
		}
	}
	return false
}

// collectSources gathers unique provenance records for the sources drawer.
func collectSources(p model.PathogenProfile) []model.Provenance {
	seen := map[string]bool{}
	out := []model.Provenance{}
	add := func(pr model.Provenance) {
		key := pr.Source + "|" + pr.URL
		if pr.Source == "" || seen[key] {
			return
		}
		seen[key] = true
		out = append(out, pr)
	}
	add(p.ScientificName.Prov)
	for _, v := range p.Names.Common {
		add(v.Prov)
	}
	for _, v := range p.Names.Synonyms {
		add(v.Prov)
	}
	if p.Summary != nil {
		add(p.Summary.Prov)
	}
	for _, a := range p.Genome.Assemblies {
		add(a.Prov)
	}
	for _, l := range [][]model.Sourced[string]{p.Hosts, p.Transmission, p.Tissues, p.Physical.GramStain, p.Physical.CellShape, p.Physical.Motility, p.Physical.Size, p.Prevention.Vaccines} {
		for _, v := range l {
			add(v.Prov)
		}
	}
	for _, d := range p.Diseases {
		add(d.Prov)
		for _, pi := range d.PatientInfo {
			add(pi.Prov)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Source < out[j].Source })
	return out
}

// containsStr reports whether s is in list.
func containsStr(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// hasInfoURL reports whether a patient-info list already has url.
func hasInfoURL(list []model.Sourced[model.PatientInfo], u string) bool {
	for _, x := range list {
		if x.Value.URL == u {
			return true
		}
	}
	return false
}

// hasLink reports whether a link-out list already has url.
func hasLink(list []model.LinkOut, u string) bool {
	for _, x := range list {
		if x.URL == u {
			return true
		}
	}
	return false
}
