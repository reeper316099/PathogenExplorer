package search

import (
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/reeper316099/pathogenexplorer/internal/model"
)

// AliasKind says what kind of name an alias is.
type AliasKind string

// Alias kinds.
const (
	KindScientific   AliasKind = "scientific name"
	KindSynonym      AliasKind = "synonym"
	KindCommon       AliasKind = "common name"
	KindAbbreviation AliasKind = "abbreviation"
)

// Alias is one searchable name of an entry.
type Alias struct {
	Text string
	Kind AliasKind
}

// Entry is one searchable organism.
type Entry struct {
	TaxonID model.TaxonID
	Name    string // current scientific name, for display
	Group   model.Group
	Rank    string
	Lists   int // number of curated lists naming it (shown as a badge)
	Aliases []Alias
}

// Tier is the match quality, best first. The ranking rule is: exact scientific name, then exact
// synonym/common name/abbreviation, then prefix of the scientific name, then prefix of another
// name, then a word inside a name starting with the query, then close spelling.
type Tier int

// Tiers in rank order.
const (
	TierExactScientific Tier = iota
	TierExactOther
	TierPrefixScientific
	TierPrefixOther
	TierWordPrefix
	TierFuzzy
)

// Hit is one ranked result.
type Hit struct {
	TaxonID  model.TaxonID `json:"taxonId"`
	Name     string        `json:"name"`
	Group    model.Group   `json:"group"`
	Rank     string        `json:"rank"`
	Lists    int           `json:"lists"`
	Matched  string        `json:"matched"` // the alias that matched, as stored
	Kind     AliasKind     `json:"kind"`    // what kind of name matched
	Tier     Tier          `json:"tier"`
	Distance int           `json:"distance"` // edits for fuzzy matches, else 0
	Why      string        `json:"why"`      // tooltip text explaining the position
}

type indexedAlias struct {
	norm  string
	words []string
	alias Alias
}

type indexedEntry struct {
	e       Entry
	aliases []indexedAlias
}

// Index is an immutable, searchable set of entries.
type Index struct {
	entries []indexedEntry
}

// NewIndex normalizes every alias once, adds the "e coli" style abbreviation for two-word
// scientific names and synonyms, and drops duplicate aliases.
func NewIndex(entries []Entry) *Index {
	ix := &Index{}
	for _, e := range entries {
		ie := indexedEntry{e: e}
		seen := map[string]bool{}
		add := func(a Alias, norm string) {
			if norm == "" || seen[norm] {
				return
			}
			seen[norm] = true
			ie.aliases = append(ie.aliases, indexedAlias{norm: norm, words: strings.Fields(norm), alias: a})
		}
		all := append([]Alias{{Text: e.Name, Kind: KindScientific}}, e.Aliases...)
		for _, a := range all {
			add(a, Normalize(a.Text))
		}
		for _, a := range all {
			if a.Kind == KindScientific || a.Kind == KindSynonym {
				if ab := Abbreviate(Normalize(a.Text)); ab != "" {
					add(Alias{Text: ab, Kind: KindAbbreviation}, ab)
				}
			}
		}
		ix.entries = append(ix.entries, ie)
	}
	return ix
}

// Search returns up to limit hits for query, optionally restricted to one group ("" = all).
// The order is fully deterministic: tier, then edit distance, then more curated lists first,
// then shorter matched name, then scientific name, then taxon ID.
func (ix *Index) Search(query string, group model.Group, limit int) []Hit {
	q := Normalize(query)
	if q == "" || limit <= 0 {
		return nil
	}
	maxEd := MaxEdits(utf8.RuneCountInString(q))
	var hits []Hit
	for _, ie := range ix.entries {
		if group != "" && ie.e.Group != group {
			continue
		}
		best, ok := bestMatch(ie, q, maxEd)
		if ok {
			hits = append(hits, best)
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return less(hits[i], hits[j]) })
	if len(hits) > limit {
		hits = hits[:limit]
	}
	return hits
}

// less is the documented tie-breaking order.
func less(a, b Hit) bool {
	if a.Tier != b.Tier {
		return a.Tier < b.Tier
	}
	if a.Distance != b.Distance {
		return a.Distance < b.Distance
	}
	if a.Lists != b.Lists {
		return a.Lists > b.Lists
	}
	la, lb := utf8.RuneCountInString(a.Matched), utf8.RuneCountInString(b.Matched)
	if la != lb {
		return la < lb
	}
	if a.Name != b.Name {
		return a.Name < b.Name
	}
	return a.TaxonID < b.TaxonID
}

// bestMatch finds the best tier (and smallest distance) over all of an entry's aliases.
func bestMatch(ie indexedEntry, q string, maxEd int) (Hit, bool) {
	found := false
	var best Hit
	consider := func(h Hit) {
		if !found || h.Tier < best.Tier || (h.Tier == best.Tier && h.Distance < best.Distance) {
			best, found = h, true
		}
	}
	for _, a := range ie.aliases {
		sci := a.alias.Kind == KindScientific
		switch {
		case a.norm == q && sci:
			consider(newHit(ie.e, a, TierExactScientific, 0, q))
		case a.norm == q:
			consider(newHit(ie.e, a, TierExactOther, 0, q))
		case strings.HasPrefix(a.norm, q) && sci:
			consider(newHit(ie.e, a, TierPrefixScientific, 0, q))
		case strings.HasPrefix(a.norm, q):
			consider(newHit(ie.e, a, TierPrefixOther, 0, q))
		case wordPrefix(a.words, q):
			consider(newHit(ie.e, a, TierWordPrefix, 0, q))
		case maxEd > 0:
			if d := fuzzy(a, q, maxEd); d <= maxEd {
				consider(newHit(ie.e, a, TierFuzzy, d, q))
			}
		}
	}
	return best, found
}

// wordPrefix reports whether any word after the first starts with q ("aureus" in
// "staphylococcus aureus"); first-word prefixes are already a plain prefix match.
func wordPrefix(words []string, q string) bool {
	for i, w := range words {
		if i > 0 && strings.HasPrefix(w, q) {
			return true
		}
	}
	return false
}

// fuzzy compares q to the whole alias, to the alias cut to q's length (a misspelled prefix such
// as "staphylococus" while typing "staphylococus aur…"), and to each word; returns the smallest.
func fuzzy(a indexedAlias, q string, maxEd int) int {
	d := Distance(q, a.norm, maxEd)
	qr := []rune(q)
	ar := []rune(a.norm)
	if len(ar) > len(qr) {
		d = min(d, Distance(q, string(ar[:len(qr)]), maxEd))
	}
	for _, w := range a.words {
		d = min(d, Distance(q, w, maxEd))
	}
	return d
}

// newHit fills a Hit and writes the explanation shown in the "Why this order?" tooltip.
func newHit(e Entry, a indexedAlias, t Tier, dist int, q string) Hit {
	var why string
	switch t {
	case TierExactScientific:
		why = "Exact match on the scientific name"
	case TierExactOther:
		why = fmt.Sprintf("Exact match on %s “%s”", a.alias.Kind, a.alias.Text)
	case TierPrefixScientific:
		why = fmt.Sprintf("Scientific name starts with “%s”", q)
	case TierPrefixOther:
		why = fmt.Sprintf("%s “%s” starts with “%s”", capitalize(string(a.alias.Kind)), a.alias.Text, q)
	case TierWordPrefix:
		why = fmt.Sprintf("A word in “%s” starts with “%s”", a.alias.Text, q)
	case TierFuzzy:
		why = fmt.Sprintf("Close spelling: %d letter%s different from “%s”", dist, plural(dist), a.alias.Text)
	}
	if e.Lists > 0 {
		why += fmt.Sprintf("; on %d curated list%s", e.Lists, plural(e.Lists))
	}
	return Hit{TaxonID: e.TaxonID, Name: e.Name, Group: e.Group, Rank: e.Rank, Lists: e.Lists,
		Matched: a.alias.Text, Kind: a.alias.Kind, Tier: t, Distance: dist, Why: why}
}

// plural returns "s" unless n is 1.
func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// capitalize upper-cases the first letter.
func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
