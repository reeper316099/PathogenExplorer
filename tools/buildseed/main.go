// Command buildseed regenerates data/seed-pathogens.json from tools/buildseed/sources.json
// (the hand-transcribed list entries). It needs the LIVE network and takes a few minutes because
// it stays well under NCBI's rate limit.
//
// For every row it:
//
//  1. resolves the organism name through NCBI Taxonomy (taxon ID, current name, rank, group);
//
//  2. adds NCBI synonyms and common names (for local search);
//
//  3. for a row that maps a listed DISEASE to an organism, fetches each evidence page and keeps
//     the mapping only if the page contains the organism's name (first passing page is stored);
//
//  4. reports renames, unresolved names and dropped mappings, then writes the file.
//
//     go run ./tools/buildseed
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"log"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/reeper316099/pathogenexplorer/internal/diag"
	"github.com/reeper316099/pathogenexplorer/internal/fetch"
	"github.com/reeper316099/pathogenexplorer/internal/model"
	"github.com/reeper316099/pathogenexplorer/internal/netlayer"
	"github.com/reeper316099/pathogenexplorer/internal/seed"
	"github.com/reeper316099/pathogenexplorer/internal/sources/ncbitax"
	"github.com/reeper316099/pathogenexplorer/internal/version"
)

// input mirrors sources.json.
type input struct {
	Lists map[string]seed.List `json:"lists"`
	Rows  []struct {
		ListID             string           `json:"listId"`
		Tier               string           `json:"tier"`
		ListedAs           string           `json:"listedAs"`
		NCBIName           string           `json:"ncbiName"`
		ExpectRank         string           `json:"expectRank"` // set only to disambiguate NCBI homonyms
		Evidence           []seed.Evidence  `json:"evidence"`
		SpellingCorrection *seed.Correction `json:"spellingCorrection"`
	} `json:"rows"`
}

// netGetter adapts netlayer.Client to the sources.Getter interface without any caching, so the
// builder always sees current data.
type netGetter struct{ c *netlayer.Client }

// Get performs the request directly.
func (g netGetter) Get(ctx context.Context, _ string, req netlayer.Request) (fetch.Result, error) {
	r, err := g.c.Do(ctx, req)
	if err != nil {
		return fetch.Result{}, err
	}
	return fetch.Result{Body: r.Body, FetchedAt: r.FetchedAt}, nil
}

// main runs the pipeline described in the package comment.
func main() {
	raw, err := os.ReadFile("tools/buildseed/sources.json")
	if err != nil {
		log.Fatalf("read sources (run from the repo root): %v", err)
	}
	var in input
	if err := json.Unmarshal(raw, &in); err != nil {
		log.Fatalf("parse sources.json: %v", err)
	}
	pol := netlayer.DefaultPolicies()
	// Evidence pages live on these hosts; this tool (not the app) may read them.
	for _, h := range []string{"www.who.int", "www.cdc.gov", "medlineplus.gov"} {
		pol[h] = netlayer.HostPolicy{RequestsPerSecond: 1, Burst: 1, MaxBodyBytes: 4 << 20, Timeout: 30 * time.Second}
	}
	nc := netlayer.New(netlayer.Options{Policies: pol, UserAgent: version.UserAgent()})
	tax := ncbitax.New(netGetter{nc}, diag.New(""))
	ctx := context.Background()

	type resolved struct {
		t     ncbitax.Taxon
		names ncbitax.NameReport
	}
	byName := map[string]*resolved{}
	var report []string
	names := map[string]bool{}
	expectRank := map[string]string{}
	for _, r := range in.Rows {
		names[r.NCBIName] = true
		if r.ExpectRank != "" {
			expectRank[r.NCBIName] = r.ExpectRank
		}
	}
	sorted := make([]string, 0, len(names))
	for n := range names {
		sorted = append(sorted, n)
	}
	sort.Strings(sorted)
	for _, n := range sorted {
		taxa, _, err := tax.ByName(ctx, n)
		if err != nil {
			log.Fatalf("NCBI lookup %q: %v", n, err)
		}
		if want := expectRank[n]; want != "" && len(taxa) > 1 {
			// Homonyms (e.g. genus and subgenus "Plasmodium"): keep only the rank the input states.
			var keep []ncbitax.Taxon
			for _, t := range taxa {
				if t.Rank == want {
					keep = append(keep, t)
				}
			}
			taxa = keep
		}
		if len(taxa) != 1 {
			report = append(report, fmt.Sprintf("UNRESOLVED (%d matches): %q", len(taxa), n))
			continue
		}
		nr, err := tax.Names(ctx, taxa[0].ID)
		if err != nil {
			log.Fatalf("NCBI names %q: %v", n, err)
		}
		if taxa[0].Name != n {
			report = append(report, fmt.Sprintf("RENAMED: %q is now %q (taxid %d)", n, taxa[0].Name, taxa[0].ID))
		}
		byName[n] = &resolved{t: taxa[0], names: nr}
	}

	evidenceOK := map[seed.Evidence]bool{}
	entries := map[model.TaxonID]*seed.Entry{}
	for _, r := range in.Rows {
		res, ok := byName[r.NCBIName]
		if !ok {
			continue
		}
		m := seed.Membership{ListID: r.ListID, Tier: r.Tier, ListedAs: r.ListedAs, SpellingCorrection: r.SpellingCorrection}
		if len(r.Evidence) > 0 {
			for _, ev := range r.Evidence {
				okEv, seenEv := evidenceOK[ev]
				if !seenEv {
					okEv = pageContains(ctx, nc, ev)
					evidenceOK[ev] = okEv
				}
				if okEv {
					e := ev
					m.MappingEvidence = &e
					break
				}
			}
			if m.MappingEvidence == nil {
				report = append(report, fmt.Sprintf("MAPPING DROPPED (no evidence page names it): %s %q -> %s", r.ListID, r.ListedAs, r.NCBIName))
				continue
			}
		}
		e := entries[res.t.ID]
		if e == nil {
			e = &seed.Entry{TaxID: int64(res.t.ID), ScientificName: res.t.Name, Rank: res.t.Rank,
				Group: ncbitax.GroupOf(res.t), Synonyms: []string{}, CommonNames: res.names.CommonNames,
				Lineage: lineageWithSelf(res.t)}
			if e.CommonNames == nil {
				e.CommonNames = []string{}
			}
			for _, s := range res.names.Synonyms {
				if s.Kind != "informal" {
					e.Synonyms = append(e.Synonyms, s.Name)
				}
			}
			entries[res.t.ID] = e
		}
		dup := false
		for _, x := range e.Lists {
			if x.ListID == m.ListID && x.ListedAs == m.ListedAs {
				dup = true
			}
		}
		if !dup {
			e.Lists = append(e.Lists, m)
		}
	}

	out := seed.File{SchemaVersion: seed.SchemaVersion, GeneratedAt: time.Now().UTC().Format("2006-01-02"),
		Generator: "go run ./tools/buildseed", Lists: in.Lists}
	for _, e := range entries {
		out.Entries = append(out.Entries, *e)
	}
	sort.Slice(out.Entries, func(i, j int) bool {
		return strings.ToLower(out.Entries[i].ScientificName) < strings.ToLower(out.Entries[j].ScientificName)
	})
	if err := seed.Validate(out); err != nil {
		log.Fatalf("generated seed is invalid: %v", err)
	}
	data, err := json.MarshalIndent(out, "", " ")
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile("data/seed-pathogens.json", append(data, '\n'), 0o600); err != nil {
		log.Fatal(err)
	}
	sort.Strings(report)
	for _, line := range report {
		fmt.Println(line)
	}
	fmt.Printf("wrote data/seed-pathogens.json: %d organisms\n", len(out.Entries))
}

var tagRE = regexp.MustCompile(`(?s)<script.*?</script>|<style.*?</style>|<[^>]+>`)

// pageContains fetches an evidence page and checks (case-insensitively) that it names the term.
func pageContains(ctx context.Context, c *netlayer.Client, ev seed.Evidence) bool {
	r, err := c.Do(ctx, netlayer.Request{Method: http.MethodGet, URL: ev.URL, Header: map[string]string{"Accept": "text/html"}})
	if err != nil {
		log.Printf("evidence fetch failed (%s): %v", ev.URL, err)
		return false
	}
	text := strings.Join(strings.Fields(html.UnescapeString(tagRE.ReplaceAllString(string(r.Body), " "))), " ")
	return strings.Contains(strings.ToLower(text), strings.ToLower(ev.Term))
}

// lineageWithSelf returns NCBI's major-rank lineage, appending the taxon itself when it has no
// major rank (e.g. "no rank" virus names), so every entry is a node in the browse tree.
func lineageWithSelf(t ncbitax.Taxon) []model.LineageNode {
	out := append([]model.LineageNode{}, t.Lineage...)
	if len(out) == 0 || out[len(out)-1].TaxonID != t.ID {
		out = append(out, model.LineageNode{Rank: t.Rank, Name: t.Name, TaxonID: t.ID})
	}
	return out
}
