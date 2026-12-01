// Command recordfixtures re-records the API fixtures used by the tests. Instead of a hand-made
// list of URLs, it runs the app's real code (resolver and profile builder) for the whole test set
// through a recording Getter, so the fixtures contain exactly the requests the app makes.
// It needs the LIVE network and is polite (it uses the production rate limits).
//
//	go run ./tools/recordfixtures
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/reeper316099/pathogenexplorer/internal/diag"
	"github.com/reeper316099/pathogenexplorer/internal/model"
	"github.com/reeper316099/pathogenexplorer/internal/netlayer"
	"github.com/reeper316099/pathogenexplorer/internal/profile"
	"github.com/reeper316099/pathogenexplorer/internal/resolve"
	"github.com/reeper316099/pathogenexplorer/internal/seed"
	"github.com/reeper316099/pathogenexplorer/internal/testfix"
	"github.com/reeper316099/pathogenexplorer/internal/version"
)

// main records profiles and resolver queries for the test set and reports what loaded.
func main() {
	dir := filepath.Join("testdata", "fixtures", "api")
	if err := os.RemoveAll(dir); err != nil {
		log.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		log.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join("data", "seed-pathogens.json"))
	if err != nil {
		log.Fatalf("read seed (run from the repo root): %v", err)
	}
	sd, err := seed.Load(data)
	if err != nil {
		log.Fatal(err)
	}
	rec := &testfix.Recorder{Net: netlayer.New(netlayer.Options{UserAgent: version.UserAgent()}), Dir: dir}
	ctx := context.Background()
	b := profile.NewBuilder(rec, diag.New(""), sd)
	failed := 0
	for _, tc := range testfix.TestSet {
		id, err := model.ParseTaxonID(tc.ID)
		if err != nil {
			log.Fatal(err)
		}
		p, err := b.Build(ctx, id)
		if err != nil {
			fmt.Printf("%-16s %-8s ERROR %v\n", tc.Label, tc.ID, err)
			if !tc.ExpectNoRecord {
				failed++
			}
			continue
		}
		fmt.Printf("%-16s %-8s %-48s coverage %2d/%2d  section errors: %d\n", tc.Label, tc.ID,
			p.ScientificName.Value, p.Coverage.Filled, p.Coverage.Applicable, len(p.Errors))
		for _, e := range p.Errors {
			fmt.Printf("    section %s: %s %s\n", e.Section, e.Kind, e.Message)
		}
	}
	r := resolve.New(b.Tax, sd)
	for _, q := range testfix.TestQueries {
		res, err := r.Resolve(ctx, q, "")
		if err != nil {
			fmt.Printf("query %-24q ERROR %v\n", q, err)
			failed++
			continue
		}
		fmt.Printf("query %-24q %-9s %d candidates\n", q, res.Kind, len(res.Candidates))
	}
	fmt.Printf("recorded %d fixtures into %s (LIVE network)\n", rec.N, dir)
	if failed > 0 {
		os.Exit(1)
	}
}
