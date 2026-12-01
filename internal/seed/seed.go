// Package seed loads and validates the bundled list of well-known pathogens
// (data/seed-pathogens.json). It holds only names, NCBI taxon IDs, NCBI's group/rank, and which
// curated public lists name each organism. It is used for browsing and autocomplete; profiles
// always come from the live sources.
package seed

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/reeper316099/pathogenexplorer/internal/model"
	"github.com/reeper316099/pathogenexplorer/internal/search"
)

// SchemaVersion is the only file version this code accepts.
const SchemaVersion = 3

// List describes one curated source list.
type List struct {
	Title     string `json:"title"`
	Publisher string `json:"publisher"`
	Year      int    `json:"year"`
	URL       string `json:"url"`
	Citation  string `json:"citation"`
}

// Evidence is the official page that justified mapping a listed disease to an organism.
type Evidence struct {
	URL  string `json:"url"`
	Term string `json:"term"`
}

// Correction records a spelling fixed relative to the list's text.
type Correction struct {
	Listed    string `json:"listed"`
	Corrected string `json:"corrected"`
}

// Membership is one list naming the organism.
type Membership struct {
	ListID             string      `json:"listId"`
	Tier               string      `json:"tier"`
	ListedAs           string      `json:"listedAs"`
	MappingEvidence    *Evidence   `json:"mappingEvidence,omitempty"`
	SpellingCorrection *Correction `json:"spellingCorrection,omitempty"`
}

// Entry is one organism.
type Entry struct {
	TaxID          int64        `json:"taxId"`
	ScientificName string       `json:"scientificName"`
	Rank           string       `json:"rank"`
	Group          model.Group  `json:"group"`
	Synonyms       []string     `json:"synonyms"`
	CommonNames    []string     `json:"commonNames"`
	Lists          []Membership `json:"lists"`
	// Lineage is NCBI's major-rank classification from the root down, stored so the browse tree
	// can be drawn offline from verified data (no extra requests at runtime).
	Lineage []model.LineageNode `json:"lineage"`
}

// File is the whole JSON document.
type File struct {
	SchemaVersion int             `json:"schemaVersion"`
	GeneratedAt   string          `json:"generatedAt"`
	Generator     string          `json:"generator"`
	Lists         map[string]List `json:"lists"`
	Entries       []Entry         `json:"entries"`
}

// Seed is the validated, indexed seed list.
type Seed struct {
	File  File
	byID  map[model.TaxonID]*Entry
	Index *search.Index
}

// Load parses and validates the seed file. Unknown fields are rejected here (unlike API
// responses) because we write this file ourselves: a typo should fail loudly in tests.
func Load(data []byte) (*Seed, error) {
	var f File
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("seed: decode: %w", err)
	}
	if err := Validate(f); err != nil {
		return nil, err
	}
	s := &Seed{File: f, byID: map[model.TaxonID]*Entry{}}
	entries := make([]search.Entry, 0, len(f.Entries))
	for i := range f.Entries {
		e := &f.Entries[i]
		id, err := model.NewTaxonID(e.TaxID)
		if err != nil {
			return nil, fmt.Errorf("seed: %w", err)
		}
		s.byID[id] = e
		se := search.Entry{TaxonID: id, Name: e.ScientificName, Group: e.Group, Rank: e.Rank, Lists: len(e.Lists)}
		for _, n := range e.Synonyms {
			se.Aliases = append(se.Aliases, search.Alias{Text: n, Kind: search.KindSynonym})
		}
		for _, n := range e.CommonNames {
			se.Aliases = append(se.Aliases, search.Alias{Text: n, Kind: search.KindCommon})
		}
		entries = append(entries, se)
	}
	s.Index = search.NewIndex(entries)
	return s, nil
}

// Validate checks the rules the seed must satisfy: known schema version, every entry has a valid
// taxon ID, a name, a known group, at least one list membership pointing to a defined list, no
// duplicate IDs, and every disease→organism mapping has its evidence URL.
func Validate(f File) error {
	var errs []error
	if f.SchemaVersion != SchemaVersion {
		errs = append(errs, fmt.Errorf("schemaVersion %d, want %d", f.SchemaVersion, SchemaVersion))
	}
	for id, l := range f.Lists {
		if l.Title == "" || l.Citation == "" || !strings.HasPrefix(l.URL, "https://") {
			errs = append(errs, fmt.Errorf("list %s: title, citation and https URL are required", id))
		}
	}
	validGroup := map[model.Group]bool{}
	for _, g := range model.Groups {
		validGroup[g] = true
	}
	seen := map[int64]bool{}
	for _, e := range f.Entries {
		if _, err := model.NewTaxonID(e.TaxID); err != nil {
			errs = append(errs, fmt.Errorf("entry %q: %w", e.ScientificName, err))
		}
		if seen[e.TaxID] {
			errs = append(errs, fmt.Errorf("duplicate taxId %d", e.TaxID))
		}
		seen[e.TaxID] = true
		if strings.TrimSpace(e.ScientificName) == "" || e.Rank == "" {
			errs = append(errs, fmt.Errorf("entry %d: name and rank required", e.TaxID))
		}
		if !validGroup[e.Group] {
			errs = append(errs, fmt.Errorf("entry %d: unknown group %q", e.TaxID, e.Group))
		}
		if len(e.Lineage) == 0 {
			errs = append(errs, fmt.Errorf("entry %d: lineage required", e.TaxID))
		}
		for _, n := range e.Lineage {
			if _, err := model.NewTaxonID(int64(n.TaxonID)); err != nil || n.Name == "" || n.Rank == "" {
				errs = append(errs, fmt.Errorf("entry %d: bad lineage node %+v", e.TaxID, n))
			}
		}
		if len(e.Lists) == 0 {
			errs = append(errs, fmt.Errorf("entry %d: must cite at least one list", e.TaxID))
		}
		for _, m := range e.Lists {
			if _, ok := f.Lists[m.ListID]; !ok {
				errs = append(errs, fmt.Errorf("entry %d: unknown list %q", e.TaxID, m.ListID))
			}
			if m.ListedAs == "" || m.Tier == "" {
				errs = append(errs, fmt.Errorf("entry %d: listedAs and tier required", e.TaxID))
			}
			if m.MappingEvidence != nil && !strings.HasPrefix(m.MappingEvidence.URL, "https://") {
				errs = append(errs, fmt.Errorf("entry %d: evidence URL must be https", e.TaxID))
			}
		}
	}
	return errors.Join(errs...)
}

// ByID returns the entry for a taxon, if present.
func (s *Seed) ByID(id model.TaxonID) (*Entry, bool) {
	e, ok := s.byID[id]
	return e, ok
}

// Memberships returns list memberships for id as profile-ready values (empty if not listed).
func (s *Seed) Memberships(id model.TaxonID) []model.ListMembership {
	e, ok := s.byID[id]
	if !ok {
		return nil
	}
	out := make([]model.ListMembership, 0, len(e.Lists))
	for _, m := range e.Lists {
		l := s.File.Lists[m.ListID]
		out = append(out, model.ListMembership{ListID: m.ListID, Title: l.Title, Version: fmt.Sprint(l.Year),
			Tier: m.Tier, ListedAs: m.ListedAs, Citation: l.Citation, URL: l.URL})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ListID < out[j].ListID })
	return out
}

// AncestorMemberships returns memberships of the taxon's ancestors (e.g. "Enterobacterales" for
// E. coli, or the subgenus Sarbecovirus for SARS-CoV-2), labeled with Via so the UI can say
// "listed at order level". ancestors is NCBI's full parent chain, which includes ranks such as
// subgenus that the major-rank lineage leaves out; names and ranks come from the seed entry.
func (s *Seed) AncestorMemberships(ancestors []model.TaxonID, self model.TaxonID) []model.ListMembership {
	var out []model.ListMembership
	seen := map[model.TaxonID]bool{self: true}
	for _, id := range ancestors {
		if seen[id] {
			continue
		}
		seen[id] = true
		e, ok := s.byID[id]
		if !ok {
			continue
		}
		for _, m := range s.Memberships(id) {
			via := model.RankLevel{TaxonID: id, Name: e.ScientificName, Rank: e.Rank}
			m.Via = &via
			out = append(out, m)
		}
	}
	return out
}
