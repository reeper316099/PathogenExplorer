// Package resolve turns what the user typed into NCBI taxon candidates. It never picks silently:
//
//   - Digits only → an NCBI taxon ID. Found → one candidate. Merged → one candidate plus a note
//     ("469598 was merged into 562"). Missing → no candidate and a message saying NCBI has no
//     current record (it may have been deleted or never assigned; NCBI's API does not say which).
//   - Text → candidates from three places, kept apart: the curated seed list (local fuzzy search),
//     NCBI's exact scientific-name/synonym lookup (catches renamed organisms), and NCBI's prefix
//     suggestions (any organism, shown in a separate group).
//   - The result is "unique" only when exactly one distinct taxon matched exactly (by scientific
//     name, synonym, abbreviation, or NCBI exact lookup) and nothing else matched exactly.
//     Otherwise it is "ambiguous" and the UI shows the disambiguation list.
package resolve

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/reeper316099/pathogenexplorer/internal/model"
	"github.com/reeper316099/pathogenexplorer/internal/search"
	"github.com/reeper316099/pathogenexplorer/internal/seed"
	"github.com/reeper316099/pathogenexplorer/internal/sources"
	"github.com/reeper316099/pathogenexplorer/internal/sources/ncbitax"
)

// Kind is the overall outcome.
type Kind string

// Outcomes.
const (
	KindUnique    Kind = "unique"
	KindAmbiguous Kind = "ambiguous"
	KindNone      Kind = "none"
)

// Origin says where a candidate came from (shown as a group heading).
type Origin string

// Candidate origins.
const (
	OriginCurated Origin = "curatedList" // the bundled seed list
	OriginNCBI    Origin = "ncbiName"    // NCBI exact name or ID lookup
	OriginSuggest Origin = "ncbiSuggest" // NCBI prefix suggestion, any organism
)

// Candidate is one possible organism.
type Candidate struct {
	TaxonID model.TaxonID `json:"taxonId"`
	Name    string        `json:"name"`
	Rank    string        `json:"rank"`
	Group   model.Group   `json:"group"` // "" when unknown (suggestions)
	Lists   int           `json:"lists"`
	Origin  Origin        `json:"origin"`
	Exact   bool          `json:"exact"`
	Why     string        `json:"why"`
	Note    string        `json:"note"` // e.g. "“Candida auris” is a former name"
}

// Result is the resolution outcome.
type Result struct {
	Query      string      `json:"query"`
	Kind       Kind        `json:"kind"`
	Candidates []Candidate `json:"candidates"`
	Message    string      `json:"message"`
}

// Taxonomy is the part of ncbitax.Client the resolver needs (tests substitute fixtures).
type Taxonomy interface {
	ByID(ctx context.Context, id model.TaxonID) (ncbitax.LookupResult, error)
	ByName(ctx context.Context, name string) ([]ncbitax.Taxon, sources.Meta, error)
	Suggest(ctx context.Context, prefix string) ([]ncbitax.Suggestion, sources.Meta, error)
}

// Resolver combines the seed index and NCBI.
type Resolver struct {
	tax  Taxonomy
	seed *seed.Seed
	// builtIn reports whether an organism's data ships with the app (nil = none).
	builtIn func(model.TaxonID) bool
}

// Offline makes searches for built-in organisms work without any network request: an exact match
// on one (by ID, name, synonym or common name) is answered from the curated list alone.
func (r *Resolver) Offline(builtIn func(model.TaxonID) bool) *Resolver {
	r.builtIn = builtIn
	return r
}

// has reports whether id is built in.
func (r *Resolver) has(id model.TaxonID) bool { return r.builtIn != nil && r.builtIn(id) }

// New creates a resolver.
func New(tax Taxonomy, s *seed.Seed) *Resolver { return &Resolver{tax: tax, seed: s} }

// Limits on how many candidates each origin contributes.
const (
	maxCurated = 15
	maxSuggest = 10
)

// Resolve runs the rules in the package comment. group filters curated results ("" = all).
func (r *Resolver) Resolve(ctx context.Context, query string, group model.Group) (Result, error) {
	q, err := ncbitax.CleanQuery(query)
	if err != nil {
		return Result{Query: query, Kind: KindNone, Candidates: []Candidate{}, Message: "Type a name or an NCBI taxon ID."}, nil
	}
	if id, perr := model.ParseTaxonID(q); perr == nil {
		return r.byID(ctx, q, id)
	}
	res := Result{Query: q, Candidates: []Candidate{}}
	seen := map[model.TaxonID]int{} // taxon → index in Candidates

	for _, h := range r.seed.Index.Search(q, group, maxCurated) {
		exact := h.Tier == search.TierExactScientific || h.Tier == search.TierExactOther
		c := Candidate{TaxonID: h.TaxonID, Name: h.Name, Rank: h.Rank, Group: h.Group, Lists: h.Lists, Origin: OriginCurated, Exact: exact, Why: h.Why}
		if h.Kind == search.KindSynonym && exact {
			c.Note = fmt.Sprintf("“%s” is a synonym or former name; NCBI's current name is %s.", h.Matched, h.Name)
		}
		seen[h.TaxonID] = len(res.Candidates)
		res.Candidates = append(res.Candidates, c)
	}

	for _, c := range res.Candidates {
		if c.Exact && r.has(c.TaxonID) {
			return finish(res, q), nil // the user named a built-in organism: nothing to ask NCBI
		}
	}

	// NCBI exact lookup catches names not in the seed (and renamed organisms).
	taxa, _, err := r.tax.ByName(ctx, q)
	if err != nil {
		if len(res.Candidates) > 0 && ctx.Err() == nil {
			return unreachable(res, q), nil
		}
		return Result{}, fmt.Errorf("resolve: NCBI name lookup: %w", err)
	}
	for _, t := range taxa {
		g := ncbitax.GroupOf(t)
		if group != "" && g != group {
			continue
		}
		note := ""
		if search.Normalize(t.Name) != search.Normalize(q) {
			note = fmt.Sprintf("NCBI matched “%s” to the current name %s (a synonym or former name).", q, t.Name)
		}
		if i, ok := seen[t.ID]; ok {
			res.Candidates[i].Exact = true
			if res.Candidates[i].Note == "" {
				res.Candidates[i].Note = note
			}
			continue
		}
		seen[t.ID] = len(res.Candidates)
		res.Candidates = append(res.Candidates, Candidate{TaxonID: t.ID, Name: t.Name, Rank: t.Rank, Group: g,
			Origin: OriginNCBI, Exact: true, Why: "NCBI Taxonomy recognizes this exact name", Note: note})
	}

	// Prefix suggestions from all of NCBI, kept in their own group and never exact.
	sugg, _, err := r.tax.Suggest(ctx, q)
	if err != nil {
		if len(res.Candidates) > 0 && ctx.Err() == nil {
			return unreachable(res, q), nil
		}
		return Result{}, fmt.Errorf("resolve: NCBI suggest: %w", err)
	}
	added := 0
	for _, s := range sugg {
		if _, ok := seen[s.ID]; ok || added == maxSuggest {
			continue
		}
		seen[s.ID] = len(res.Candidates)
		why := "NCBI suggestion"
		if s.MatchedTerm != "" && !strings.EqualFold(s.MatchedTerm, s.Name) {
			why = fmt.Sprintf("NCBI suggestion (matched “%s”)", s.MatchedTerm)
		}
		res.Candidates = append(res.Candidates, Candidate{TaxonID: s.ID, Name: s.Name, Rank: s.Rank, Origin: OriginSuggest, Why: why})
		added++
	}

	return finish(res, q), nil
}

// unreachable returns what the curated list alone found, saying that NCBI was not asked.
func unreachable(res Result, q string) Result {
	res = finish(res, q)
	res.Message = "NCBI could not be reached, so only organisms on the built-in list are shown."
	return res
}

// finish decides whether the candidates are unique, ambiguous or none.
func finish(res Result, q string) Result {
	exact := 0
	for _, c := range res.Candidates {
		if c.Exact {
			exact++
		}
	}
	switch {
	case exact == 1:
		res.Kind = KindUnique
		// Keep the others visible: the UI opens the unique match but can show "other matches".
	case len(res.Candidates) > 0:
		res.Kind = KindAmbiguous
	default:
		res.Kind = KindNone
		res.Message = fmt.Sprintf("No organism found for “%s”. Try a scientific name, a common name, or an NCBI taxon ID.", q)
	}
	return res
}

// byID handles numeric queries, reporting merges and missing IDs explicitly.
func (r *Resolver) byID(ctx context.Context, q string, id model.TaxonID) (Result, error) {
	if e, ok := r.seed.ByID(id); ok && r.has(id) {
		return Result{Query: q, Kind: KindUnique, Candidates: []Candidate{{TaxonID: id, Name: e.ScientificName, Rank: e.Rank, Group: e.Group,
			Lists: len(e.Lists), Origin: OriginCurated, Exact: true, Why: "NCBI taxon ID"}}}, nil
	}
	lr, err := r.tax.ByID(ctx, id)
	if err != nil {
		return Result{}, fmt.Errorf("resolve: NCBI ID lookup: %w", err)
	}
	res := Result{Query: q, Candidates: []Candidate{}}
	switch lr.Status {
	case ncbitax.StatusNotFound:
		res.Kind = KindNone
		res.Message = fmt.Sprintf("NCBI Taxonomy has no current record for ID %s. It may have been deleted, or it was never assigned — NCBI's API does not distinguish these.", id)
		return res, nil
	case ncbitax.StatusFound, ncbitax.StatusMerged:
		t := lr.Taxon
		if t == nil {
			return Result{}, errors.New("resolve: lookup found no taxon record")
		}
		c := Candidate{TaxonID: t.ID, Name: t.Name, Rank: t.Rank, Group: ncbitax.GroupOf(*t), Origin: OriginNCBI, Exact: true, Why: "NCBI taxon ID"}
		if e, ok := r.seed.ByID(t.ID); ok {
			c.Lists = len(e.Lists)
		}
		if lr.Status == ncbitax.StatusMerged {
			c.Note = fmt.Sprintf("Taxon ID %s was merged into %s (%s).", id, t.ID, t.Name)
		}
		res.Kind = KindUnique
		res.Candidates = append(res.Candidates, c)
		return res, nil
	}
	return Result{}, fmt.Errorf("resolve: unexpected status %q", lr.Status)
}
