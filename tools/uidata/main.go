// Command uidata exports profiles and search results built from the recorded API fixtures (no
// network) as JSON for the frontend's test double. The UI tests and screenshots therefore show
// exactly what the Go code produces from real (recorded) API responses — not hand-made data.
//
//	go run ./tools/uidata
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/reeper316099/pathogenexplorer/internal/browse"
	"github.com/reeper316099/pathogenexplorer/internal/compare"
	"github.com/reeper316099/pathogenexplorer/internal/diag"
	"github.com/reeper316099/pathogenexplorer/internal/model"
	"github.com/reeper316099/pathogenexplorer/internal/profile"
	"github.com/reeper316099/pathogenexplorer/internal/resolve"
	"github.com/reeper316099/pathogenexplorer/internal/seed"
	"github.com/reeper316099/pathogenexplorer/internal/testfix"
)

// main builds every test-set profile and every test query from fixtures and writes them out.
func main() {
	out := filepath.Join("frontend", "tests", "data")
	if err := os.MkdirAll(out, 0o750); err != nil {
		log.Fatal(err)
	}
	fs, err := testfix.Load(testfix.Dir())
	if err != nil {
		log.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join("data", "seed-pathogens.json"))
	if err != nil {
		log.Fatal(err)
	}
	sd, err := seed.Load(raw)
	if err != nil {
		log.Fatal(err)
	}
	b := profile.NewBuilder(testfix.NewReplayer(fs), diag.New(""), sd)
	ctx := context.Background()
	profiles := map[string]model.PathogenProfile{}
	for _, tc := range testfix.TestSet {
		id, err := model.ParseTaxonID(tc.ID)
		if err != nil {
			log.Fatal(err)
		}
		p, err := b.Build(ctx, id)
		if err != nil {
			continue // the deleted-ID case has no profile; the UI test double reports no_record
		}
		profiles[tc.ID] = p
	}
	searches := map[string]resolve.Result{}
	r := resolve.New(b.Tax, sd)
	for _, q := range testfix.TestQueries {
		res, err := r.Resolve(ctx, q, "")
		if err != nil {
			log.Fatalf("resolve %q: %v", q, err)
		}
		searches[q] = res
	}
	// Only these fixed file names are ever written (they are literals in this file).
	allowed := map[string]bool{"profiles.json": true, "searches.json": true, "comparisons.json": true, "browse.json": true, "tree.json": true}
	write := func(name string, v any) {
		if !allowed[name] {
			log.Fatalf("refusing to write unexpected file %q", name)
		}
		data, err := json.MarshalIndent(v, "", " ")
		if err != nil {
			log.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(out, name), append(data, '\n'), 0o600); err != nil { //nolint:gosec // name checked against the fixed allowlist above
			log.Fatal(err)
		}
	}
	// Comparisons for the compare view's test double: same group, cross group, different ranks.
	comparisons := map[string]compare.Comparison{}
	for _, pair := range [][2]string{{"562", "1280"}, {"562", "2697049"}, {"5476", "746128"}, {"5833", "6252"}, {"2697049", "142786"}} {
		a, okA := profiles[pair[0]]
		b, okB := profiles[pair[1]]
		if !okA || !okB {
			log.Fatalf("missing profile for pair %v", pair)
		}
		comparisons[pair[0]+"-"+pair[1]] = compare.Compare(a, b)
	}
	write("comparisons.json", comparisons)
	ov, err := browse.Build(sd)
	if err != nil {
		log.Fatal(err)
	}
	write("browse.json", ov)
	write("tree.json", browse.Tree(sd))
	write("profiles.json", profiles)
	write("searches.json", searches)
	fmt.Printf("wrote %d profiles and %d searches to %s (built from recorded fixtures)\n", len(profiles), len(searches), out)
}
