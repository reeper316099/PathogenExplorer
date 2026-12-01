package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/reeper316099/pathogenexplorer/internal/cache"
	"github.com/reeper316099/pathogenexplorer/internal/diag"
	"github.com/reeper316099/pathogenexplorer/internal/fetch"
	"github.com/reeper316099/pathogenexplorer/internal/model"
	"github.com/reeper316099/pathogenexplorer/internal/netlayer"
	"github.com/reeper316099/pathogenexplorer/internal/profile"
	"github.com/reeper316099/pathogenexplorer/internal/resolve"
	"github.com/reeper316099/pathogenexplorer/internal/safety"
	"github.com/reeper316099/pathogenexplorer/internal/seed"
	"github.com/reeper316099/pathogenexplorer/internal/testfix"
)

// sourceOfSection maps profile section names to the source they depend on.
var sourceOfSection = map[string]string{
	"names": "NCBI", "genome": "NCBI", "wikidata": "Wikidata", "summary": "Wikipedia",
	"patientInfo": "MedlinePlus", "biology": "BacDive",
}

// runProfiles builds every test organism LIVE through the real fetch layer with an empty
// temporary cache (cold), then again (warm, from cache), and reports per-organism, per-source
// PASS/FAIL, latencies, schema drift (diagnostics log lines) and a live treatment audit.
// It returns the number of failures.
func runProfiles(client *netlayer.Client) int {
	tmp, err := os.MkdirTemp("", "pe-smoke-")
	if err != nil {
		fmt.Println("FAIL temp dir:", err)
		return 1
	}
	defer func() { _ = os.RemoveAll(tmp) }() // best-effort cleanup of a temp dir
	c, err := cache.Open(filepath.Join(tmp, "cache"), 200<<20, nil)
	if err != nil {
		fmt.Println("FAIL cache:", err)
		return 1
	}
	data, err := os.ReadFile(filepath.Join("data", "seed-pathogens.json"))
	if err != nil {
		fmt.Println("FAIL read seed (run from repo root):", err)
		return 1
	}
	sd, err := seed.Load(data)
	if err != nil {
		fmt.Println("FAIL seed:", err)
		return 1
	}
	diagPath := filepath.Join(tmp, "diagnostics.log")
	b := profile.NewBuilder(fetch.New(client, c), diag.New(diagPath), sd)
	ctx := context.Background()
	failures := 0
	fmt.Println()
	fmt.Println("Per-organism LIVE check (cold = empty cache, warm = second load from cache)")
	fmt.Printf("%-4s %-16s %-9s %8s %8s  %-46s %s\n", "", "organism", "taxon", "cold ms", "warm ms", "per-source", "treatment audit")
	for _, tc := range testfix.TestSet {
		id, err := model.ParseTaxonID(tc.ID)
		if err != nil {
			fmt.Println("FAIL bad test id", tc.ID)
			failures++
			continue
		}
		start := time.Now()
		p, err := b.Build(ctx, id)
		cold := time.Since(start).Milliseconds()
		if tc.ExpectNoRecord {
			status := "PASS"
			if err == nil {
				status = "FAIL"
				failures++
			}
			fmt.Printf("%-4s %-16s %-9s %8d %8s  %-46s %s\n", status, tc.Label, tc.ID, cold, "-", "no record, as expected", "-")
			continue
		}
		if err != nil {
			fmt.Printf("%-4s %-16s %-9s %8d %8s  %v\n", "FAIL", tc.Label, tc.ID, cold, "-", err)
			failures++
			continue
		}
		start = time.Now()
		p2, err := b.Build(ctx, id)
		warm := time.Since(start).Milliseconds()
		if err != nil || !p2.ScientificName.Prov.FromCache {
			failures++
		}
		bad := map[string]bool{}
		for _, e := range p.Errors {
			bad[sourceOfSection[e.Section]] = true
		}
		var per []string
		for _, s := range []string{"NCBI", "Wikidata", "Wikipedia", "MedlinePlus", "BacDive"} {
			if bad[s] {
				per = append(per, s+":FAIL")
			} else {
				per = append(per, s+":ok")
			}
		}
		audit := treatmentAudit(p)
		status := "PASS"
		if len(p.Errors) > 0 || p.ScientificName.Value != tc.Name || audit != "ok" {
			status = "FAIL"
			failures++
		}
		fmt.Printf("%-4s %-16s %-9s %8d %8d  %-46s %s\n", status, tc.Label, tc.ID, cold, warm, strings.Join(per, " "), audit)
	}
	// Search timing: cold (network) vs warm (cached), through the real resolver.
	r := resolve.New(b.Tax, sd)
	for _, q := range []string{"Clostridium difficile", "yeast"} {
		start := time.Now()
		_, err1 := r.Resolve(ctx, q, "")
		cold := time.Since(start).Milliseconds()
		start = time.Now()
		_, err2 := r.Resolve(ctx, q, "")
		warm := time.Since(start).Milliseconds()
		status := "PASS"
		if err1 != nil || err2 != nil {
			status = "FAIL"
			failures++
		}
		fmt.Printf("%-4s search %-24q cold %d ms, warm %d ms\n", status, q, cold, warm)
	}
	drift := 0
	if raw, err := os.ReadFile(diagPath); err == nil {
		drift = len(strings.Split(strings.TrimSpace(string(raw)), "\n"))
		fmt.Println("schema drift entries:\n" + string(raw))
	}
	if drift > 0 {
		failures++
	}
	fmt.Printf("schema drift: %d diagnostics entries\n", drift)
	stats := c.Stats()
	fmt.Printf("cache after run: %d responses, %d bytes\n", stats.Entries, stats.Bytes)
	return failures
}

// treatmentAudit re-checks the treatment contract on a live profile.
func treatmentAudit(p model.PathogenProfile) string {
	if !p.Treatment.BannerRequired {
		return "FAIL banner flag"
	}
	for _, s := range p.Treatment.Summaries {
		if !safety.TreatmentSentenceOK(s.Value.Text) || s.Prov.Source == "" || s.Prov.FetchedAt == "" || s.Prov.URL == "" {
			return "FAIL unsafe or unattributed: " + s.Value.Text
		}
	}
	if len(p.Treatment.LinkOuts) == 0 {
		return "FAIL no link-outs"
	}
	return "ok"
}
