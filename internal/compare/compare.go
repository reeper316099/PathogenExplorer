// Package compare lines two profiles up field by field. It never decides which organism is
// "right": each row only says whether the sourced values are the same, different, missing on
// one side, or not comparable (the field does not apply to one organism's group).
//
// Values are compared as sets of normalized strings (trimmed, lower-case). Gram stain is compared
// by class (positive / negative / variable) so "negative" and "Gram-negative bacteria" match.
package compare

import (
	"fmt"
	"sort"
	"strings"

	"github.com/reeper316099/pathogenexplorer/internal/model"
)

// Status of one row.
type Status string

// Row statuses.
const (
	StatusSame          Status = "same"
	StatusDifferent     Status = "different"
	StatusMissingA      Status = "missingA"
	StatusMissingB      Status = "missingB"
	StatusMissingBoth   Status = "missingBoth"
	StatusNotComparable Status = "notComparable"
)

// Side is one organism's values for a row, with the names of the sources behind them.
type Side struct {
	Values      []string `json:"values"`
	Sources     []string `json:"sources"`
	AtOtherRank bool     `json:"atOtherRank"`
}

// Row is one compared field.
type Row struct {
	Field  string `json:"field"`
	Label  string `json:"label"`
	Tab    string `json:"tab"`
	Status Status `json:"status"`
	Note   string `json:"note"`
	A      Side   `json:"a"`
	B      Side   `json:"b"`
}

// Organism identifies one side of the comparison.
type Organism struct {
	TaxonID model.TaxonID `json:"taxonId"`
	Name    string        `json:"name"`
	Rank    string        `json:"rank"`
	Group   model.Group   `json:"group"`
}

// Comparison is the whole table plus warnings shown above it.
type Comparison struct {
	A        Organism `json:"a"`
	B        Organism `json:"b"`
	Warnings []string `json:"warnings"`
	Rows     []Row    `json:"rows"`
}

// field describes how to read one row's values from a profile.
type field struct {
	key, label, tab string
	coverageKey     string // "" when the row is not a coverage field (applies to all groups)
	read            func(p model.PathogenProfile) ([]string, []model.Provenance)
}

// sourced reads display values and provenance from a sourced-string list.
func sourced(vals []model.Sourced[string]) ([]string, []model.Provenance) {
	out := make([]string, 0, len(vals))
	prov := make([]model.Provenance, 0, len(vals))
	for _, v := range vals {
		out = append(out, v.Value)
		prov = append(prov, v.Prov)
	}
	return out, prov
}

// lineageAt returns the lineage name at a rank, if any.
func lineageAt(rank string) func(p model.PathogenProfile) ([]string, []model.Provenance) {
	return func(p model.PathogenProfile) ([]string, []model.Provenance) {
		for _, n := range p.Lineage {
			if n.Rank == rank {
				return []string{n.Name}, []model.Provenance{p.LineageProv}
			}
		}
		return nil, nil
	}
}

// fields is the ordered row list.
var fields = []field{
	{key: "rank", label: "NCBI rank", tab: "overview", read: func(p model.PathogenProfile) ([]string, []model.Provenance) {
		return []string{p.Rank}, []model.Provenance{p.ScientificName.Prov}
	}},
	{key: "group", label: "Group", tab: "overview", read: func(p model.PathogenProfile) ([]string, []model.Provenance) {
		return []string{string(p.Group)}, []model.Provenance{p.LineageProv}
	}},
	{key: "domain", label: "Domain / root", tab: "overview", read: func(p model.PathogenProfile) ([]string, []model.Provenance) {
		if v, pr := lineageAt("domain")(p); len(v) > 0 {
			return v, pr
		}
		return lineageAt("acellular root")(p)
	}},
	{key: "family", label: "Family", tab: "overview", read: lineageAt("family")},
	{key: "genus", label: "Genus", tab: "overview", read: lineageAt("genus")},
	{key: "commonNames", label: "Common names", tab: "overview", coverageKey: "commonNames", read: func(p model.PathogenProfile) ([]string, []model.Provenance) {
		return sourced(p.Names.Common)
	}},
	{key: "lists", label: "Curated pathogen lists (direct)", tab: "overview", read: func(p model.PathogenProfile) ([]string, []model.Provenance) {
		var out []string
		for _, l := range p.PathogenLists {
			if l.Via == nil {
				out = append(out, l.Title)
			}
		}
		return out, nil
	}},
	{key: "genomeSize", label: "Genome size", tab: "genome", coverageKey: "genomeAssembly", read: func(p model.PathogenProfile) ([]string, []model.Provenance) {
		var out []string
		var prov []model.Provenance
		for _, a := range p.Genome.Assemblies {
			out = append(out, fmt.Sprintf("%d bp (%s)", a.Value.SizeBp, a.Value.Accession))
			prov = append(prov, a.Prov)
		}
		return out, prov
	}},
	{key: "gc", label: "GC content (derived)", tab: "genome", coverageKey: "genomeAssembly", read: func(p model.PathogenProfile) ([]string, []model.Provenance) {
		var out []string
		var prov []model.Provenance
		for _, a := range p.Genome.Assemblies {
			if a.Value.GCPercent != nil {
				out = append(out, fmt.Sprintf("%.2f%% (%s)", *a.Value.GCPercent, a.Value.Accession))
				prov = append(prov, a.Prov)
			}
		}
		return out, prov
	}},
	{key: "molType", label: "Genome type", tab: "genome", coverageKey: "molType", read: func(p model.PathogenProfile) ([]string, []model.Provenance) {
		if p.Genome.MolType == nil {
			return nil, nil
		}
		return []string{p.Genome.MolType.Value}, []model.Provenance{p.Genome.MolType.Prov}
	}},
	{key: "gramStain", label: "Gram stain", tab: "biology", coverageKey: "gramStain", read: func(p model.PathogenProfile) ([]string, []model.Provenance) {
		return sourced(p.Physical.GramStain)
	}},
	{key: "cellShape", label: "Cell shape", tab: "biology", coverageKey: "cellShape", read: func(p model.PathogenProfile) ([]string, []model.Provenance) {
		return sourced(p.Physical.CellShape)
	}},
	{key: "motility", label: "Motility", tab: "biology", coverageKey: "motility", read: func(p model.PathogenProfile) ([]string, []model.Provenance) {
		return sourced(p.Physical.Motility)
	}},
	{key: "size", label: "Physical size", tab: "biology", coverageKey: "size", read: func(p model.PathogenProfile) ([]string, []model.Provenance) {
		return sourced(p.Physical.Size)
	}},
	{key: "diseases", label: "Diseases caused", tab: "disease", coverageKey: "diseases", read: func(p model.PathogenProfile) ([]string, []model.Provenance) {
		var out []string
		var prov []model.Provenance
		for _, d := range p.Diseases {
			out = append(out, d.Name)
			prov = append(prov, d.Prov)
		}
		return out, prov
	}},
	{key: "hosts", label: "Hosts", tab: "disease", coverageKey: "hosts", read: func(p model.PathogenProfile) ([]string, []model.Provenance) { return sourced(p.Hosts) }},
	{key: "transmission", label: "Transmission routes", tab: "disease", coverageKey: "transmission", read: func(p model.PathogenProfile) ([]string, []model.Provenance) {
		return sourced(p.Transmission)
	}},
	{key: "tissues", label: "Body sites affected", tab: "disease", coverageKey: "tissues", read: func(p model.PathogenProfile) ([]string, []model.Provenance) {
		return sourced(p.Tissues)
	}},
	{key: "regions", label: "Geographic regions", tab: "disease", coverageKey: "regions", read: func(model.PathogenProfile) ([]string, []model.Provenance) {
		return nil, nil // no verified open source in v1
	}},
	{key: "vaccines", label: "Vaccines (crowd-sourced)", tab: "treatment", coverageKey: "vaccines", read: func(p model.PathogenProfile) ([]string, []model.Provenance) {
		return sourced(p.Prevention.Vaccines)
	}},
	{key: "treatmentSummary", label: "Treatment summary available", tab: "treatment", coverageKey: "treatmentSummary", read: func(p model.PathogenProfile) ([]string, []model.Provenance) {
		var out []string
		var prov []model.Provenance
		for _, s := range p.Treatment.Summaries {
			out = append(out, s.Value.Text)
			prov = append(prov, s.Prov)
		}
		return out, prov
	}},
}

// applies reports whether a coverage field applies to a group ("" coverageKey = always).
func applies(coverageKey string, g model.Group) bool {
	if coverageKey == "" {
		return true
	}
	for _, f := range model.CoverageFields {
		if f.Key == coverageKey {
			return f.Applies(g)
		}
	}
	return true
}

// Compare builds the comparison table.
func Compare(a, b model.PathogenProfile) Comparison {
	c := Comparison{
		A:        Organism{TaxonID: a.TaxonID, Name: a.ScientificName.Value, Rank: a.Rank, Group: a.Group},
		B:        Organism{TaxonID: b.TaxonID, Name: b.ScientificName.Value, Rank: b.Rank, Group: b.Group},
		Warnings: []string{"Differences may reflect real biology, taxonomic rank, or gaps in the sources."},
		Rows:     []Row{},
	}
	if a.TaxonID == b.TaxonID {
		c.Warnings = append(c.Warnings, "Both sides are the same organism.")
	}
	if a.Rank != b.Rank {
		c.Warnings = append(c.Warnings, fmt.Sprintf("The records are at different ranks (%s vs %s): a %s-level record covers more organisms, so its values are broader.", a.Rank, b.Rank, broader(a.Rank, b.Rank)))
	}
	if a.Group != b.Group {
		c.Warnings = append(c.Warnings, fmt.Sprintf("Different groups (%s vs %s): fields that apply to only one group are marked not comparable.", a.Group, b.Group))
	}
	for _, f := range fields {
		inA, inB := applies(f.coverageKey, a.Group), applies(f.coverageKey, b.Group)
		if !inA && !inB {
			continue
		}
		av, ap := f.read(a)
		bv, bp := f.read(b)
		row := Row{Field: f.key, Label: f.label, Tab: f.tab, A: side(av, ap), B: side(bv, bp)}
		switch {
		case inA != inB:
			row.Status = StatusNotComparable
			only := a.Group
			if inB {
				only = b.Group
			}
			row.Note = fmt.Sprintf("Applies only to %s", only)
		case len(av) == 0 && len(bv) == 0:
			row.Status = StatusMissingBoth
		case len(av) == 0:
			row.Status = StatusMissingA
		case len(bv) == 0:
			row.Status = StatusMissingB
		case sameSet(normalize(f.key, av), normalize(f.key, bv)):
			row.Status = StatusSame
		default:
			row.Status = StatusDifferent
		}
		if row.A.AtOtherRank || row.B.AtOtherRank {
			row.Note = strings.TrimSpace(row.Note + " Some values are known only at a higher rank.")
		}
		c.Rows = append(c.Rows, row)
	}
	return c
}

// broader names the higher rank of two, using a fixed order (unknown ranks are treated as equal).
func broader(a, b string) string {
	order := map[string]int{"strain": 0, "no rank": 1, "serotype": 1, "subspecies": 2, "species": 3, "subgenus": 4, "genus": 5, "family": 6, "order": 7}
	if order[a] >= order[b] {
		return a
	}
	return b
}

// side builds a Side from values and provenance (unique source names, any-other-rank flag).
func side(vals []string, prov []model.Provenance) Side {
	s := Side{Values: append([]string{}, vals...), Sources: []string{}}
	seen := map[string]bool{}
	for _, p := range prov {
		if p.Source != "" && !seen[p.Source] {
			seen[p.Source] = true
			s.Sources = append(s.Sources, p.Source)
		}
		if p.AtRank != nil {
			s.AtOtherRank = true
		}
	}
	sort.Strings(s.Sources)
	return s
}

// normalize prepares values for set comparison.
func normalize(key string, vals []string) []string {
	out := make([]string, 0, len(vals))
	for _, v := range vals {
		v = strings.ToLower(strings.TrimSpace(v))
		if key == "gramStain" {
			switch {
			case strings.Contains(v, "variable"):
				v = "variable"
			case strings.Contains(v, "negative"):
				v = "negative"
			case strings.Contains(v, "positive"):
				v = "positive"
			}
		}
		out = append(out, v)
	}
	return out
}

// sameSet compares two string lists as sets.
func sameSet(a, b []string) bool {
	set := func(x []string) map[string]bool {
		m := map[string]bool{}
		for _, v := range x {
			m[v] = true
		}
		return m
	}
	sa, sb := set(a), set(b)
	if len(sa) != len(sb) {
		return false
	}
	for k := range sa {
		if !sb[k] {
			return false
		}
	}
	return true
}
