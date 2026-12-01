// Package browse builds the offline browse views from the curated seed list: organisms by group,
// organisms by curated list (with list version and citation), and the lineage tree.
// All counts are counts of seed entries, and the views say so: they are not counts of every
// species in a group.
package browse

import (
	"fmt"
	"sort"
	"strings"

	"github.com/reeper316099/pathogenexplorer/internal/model"
	"github.com/reeper316099/pathogenexplorer/internal/seed"
)

// Item is one organism in a browse list.
type Item struct {
	TaxonID model.TaxonID `json:"taxonId"`
	Name    string        `json:"name"`
	Rank    string        `json:"rank"`
	Group   model.Group   `json:"group"`
	Lists   int           `json:"lists"`
}

// GroupView lists the seed organisms of one group.
type GroupView struct {
	Group model.Group `json:"group"`
	Count int         `json:"count"`
	Items []Item      `json:"items"`
}

// ListMember is one organism as a curated list names it.
type ListMember struct {
	Item
	Tier       string `json:"tier"`
	ListedAs   string `json:"listedAs"`
	ViaMapping string `json:"viaMapping"` // evidence URL when the list names a disease, not the organism
}

// ListView is one curated list with its citation and members.
type ListView struct {
	ID        string       `json:"id"`
	Title     string       `json:"title"`
	Publisher string       `json:"publisher"`
	Year      int          `json:"year"`
	URL       string       `json:"url"`
	Citation  string       `json:"citation"`
	Count     int          `json:"count"`
	Members   []ListMember `json:"members"`
}

// Overview is everything the browse view needs.
type Overview struct {
	Basis  string      `json:"basis"`
	Total  int         `json:"total"`
	Groups []GroupView `json:"groups"`
	Lists  []ListView  `json:"lists"`
}

// itemOf converts a seed entry. The ID was validated when the seed loaded.
func itemOf(e seed.Entry) (Item, error) {
	id, err := model.NewTaxonID(e.TaxID)
	if err != nil {
		return Item{}, err
	}
	return Item{TaxonID: id, Name: e.ScientificName, Rank: e.Rank, Group: e.Group, Lists: len(e.Lists)}, nil
}

// byName sorts items alphabetically, case-insensitively, with taxon ID as the tie-breaker.
func byName(a, b Item) bool {
	la, lb := strings.ToLower(a.Name), strings.ToLower(b.Name)
	if la != lb {
		return la < lb
	}
	return a.TaxonID < b.TaxonID
}

// Build computes the overview from the seed.
func Build(s *seed.Seed) (Overview, error) {
	ov := Overview{Total: len(s.File.Entries), Groups: []GroupView{}, Lists: []ListView{}}
	ov.Basis = fmt.Sprintf("Counts are organisms in the bundled curated list (%d entries, generated %s from %d public lists), not every species in a group.",
		len(s.File.Entries), s.File.GeneratedAt, len(s.File.Lists))
	groups := map[model.Group][]Item{}
	members := map[string][]ListMember{}
	for _, e := range s.File.Entries {
		it, err := itemOf(e)
		if err != nil {
			return Overview{}, err
		}
		groups[e.Group] = append(groups[e.Group], it)
		for _, m := range e.Lists {
			lm := ListMember{Item: it, Tier: m.Tier, ListedAs: m.ListedAs}
			if m.MappingEvidence != nil {
				lm.ViaMapping = m.MappingEvidence.URL
			}
			members[m.ListID] = append(members[m.ListID], lm)
		}
	}
	for _, g := range model.Groups {
		items := groups[g]
		sort.Slice(items, func(i, j int) bool { return byName(items[i], items[j]) })
		if items == nil {
			items = []Item{}
		}
		ov.Groups = append(ov.Groups, GroupView{Group: g, Count: len(items), Items: items})
	}
	ids := make([]string, 0, len(s.File.Lists))
	for id := range s.File.Lists {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		l := s.File.Lists[id]
		ms := members[id]
		sort.SliceStable(ms, func(i, j int) bool {
			if ms[i].Tier != ms[j].Tier {
				return tierRank(ms[i].Tier) < tierRank(ms[j].Tier)
			}
			return byName(ms[i].Item, ms[j].Item)
		})
		if ms == nil {
			ms = []ListMember{}
		}
		ov.Lists = append(ov.Lists, ListView{ID: id, Title: l.Title, Publisher: l.Publisher, Year: l.Year, URL: l.URL, Citation: l.Citation, Count: len(ms), Members: ms})
	}
	return ov, nil
}

// tierRank orders tiers as the lists present them (critical first).
func tierRank(t string) int {
	order := map[string]int{"critical": 0, "urgent": 1, "high": 2, "serious": 3, "medium": 4, "concerning": 5, "watch": 6, "listed": 7}
	if r, ok := order[t]; ok {
		return r
	}
	return 8
}

// Node is one node of the lineage tree. The root has TaxonID 0 (a virtual "All organisms"
// node that is not an NCBI taxon).
type Node struct {
	TaxonID  model.TaxonID `json:"taxonId"`
	Name     string        `json:"name"`
	Rank     string        `json:"rank"`
	InSeed   bool          `json:"inSeed"` // an organism from the curated list (has a profile shortcut)
	Group    model.Group   `json:"group"`
	Lists    int           `json:"lists"`
	Count    int           `json:"count"` // seed organisms at or below this node
	Children []*Node       `json:"children"`
}

// Tree builds the lineage tree from the seed entries' stored NCBI lineages: each lineage is a
// path from the root, and paths that share a prefix share nodes (a trie keyed by taxon ID).
func Tree(s *seed.Seed) *Node {
	root := &Node{Name: "Curated list", Rank: "root", Children: []*Node{}}
	index := map[model.TaxonID]*Node{}
	for _, e := range s.File.Entries {
		parent := root
		parent.Count++
		for _, ln := range e.Lineage {
			n, ok := index[ln.TaxonID]
			if !ok {
				n = &Node{TaxonID: ln.TaxonID, Name: ln.Name, Rank: ln.Rank, Children: []*Node{}}
				index[ln.TaxonID] = n
				parent.Children = append(parent.Children, n)
			}
			n.Count++
			parent = n
		}
		parent.InSeed, parent.Group, parent.Lists = true, e.Group, len(e.Lists)
	}
	var sortRec func(n *Node)
	sortRec = func(n *Node) {
		sort.Slice(n.Children, func(i, j int) bool {
			a, b := n.Children[i], n.Children[j]
			if !strings.EqualFold(a.Name, b.Name) {
				return strings.ToLower(a.Name) < strings.ToLower(b.Name)
			}
			return a.TaxonID < b.TaxonID
		})
		for _, c := range n.Children {
			sortRec(c)
		}
	}
	sortRec(root)
	return root
}
