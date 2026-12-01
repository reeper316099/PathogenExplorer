package browse

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/reeper316099/pathogenexplorer/internal/seed"
)

// loadSeed loads the committed seed file.
func loadSeed(t *testing.T) *seed.Seed {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "data", "seed-pathogens.json"))
	if err != nil {
		t.Fatal(err)
	}
	s, err := seed.Load(data)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestOverviewCountsAndOrder(t *testing.T) {
	s := loadSeed(t)
	ov, err := Build(s)
	if err != nil {
		t.Fatal(err)
	}
	sum := 0
	for _, g := range ov.Groups {
		sum += g.Count
		for i := 1; i < len(g.Items); i++ {
			if byName(g.Items[i], g.Items[i-1]) {
				t.Fatalf("group %s not sorted at %d", g.Group, i)
			}
		}
	}
	if sum != ov.Total || ov.Total != len(s.File.Entries) {
		t.Fatalf("group counts %d, total %d, entries %d", sum, ov.Total, len(s.File.Entries))
	}
	for _, l := range ov.Lists {
		if l.Count != len(l.Members) || l.Citation == "" {
			t.Fatalf("list %s: count %d members %d", l.ID, l.Count, len(l.Members))
		}
		for i := 1; i < len(l.Members); i++ {
			if tierRank(l.Members[i].Tier) < tierRank(l.Members[i-1].Tier) {
				t.Fatalf("list %s tiers out of order", l.ID)
			}
		}
	}
}

func TestTreeContainsEveryEntryOnce(t *testing.T) {
	s := loadSeed(t)
	root := Tree(s)
	seen := map[int64]int{}
	var walk func(n *Node, depth int)
	walk = func(n *Node, depth int) {
		if n.InSeed {
			seen[int64(n.TaxonID)]++
		}
		childSum := 0
		for _, c := range n.Children {
			childSum += c.Count
			walk(c, depth+1)
		}
		own := 0
		if n.InSeed {
			own = 1
		}
		if n != root && childSum+own != n.Count {
			t.Fatalf("node %s: count %d != children %d + own %d", n.Name, n.Count, childSum, own)
		}
	}
	walk(root, 0)
	if root.Count != len(s.File.Entries) || len(seen) != len(s.File.Entries) {
		t.Fatalf("root %d, distinct in-seed nodes %d, entries %d", root.Count, len(seen), len(s.File.Entries))
	}
	for id, n := range seen {
		if n != 1 {
			t.Fatalf("taxon %d appears %d times", id, n)
		}
	}
}
