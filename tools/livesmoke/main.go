// Command livesmoke is a MANUAL, LIVE network check: it sends one small request to every
// allowlisted host through the real netlayer (allowlist, rate limits, retries) and reports
// PASS/FAIL with latency. It also confirms that a non-allowlisted host and a plain-http URL are
// refused before anything is sent. It is not run in CI, because live APIs are flaky by nature.
//
//	go run ./tools/livesmoke
package main

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/reeper316099/pathogenexplorer/internal/netlayer"
	"github.com/reeper316099/pathogenexplorer/internal/version"
)

// check is one smoke request and the condition it must meet.
type check struct {
	name    string
	req     netlayer.Request
	want    netlayer.Kind // "" = must succeed; otherwise the error kind expected
	mustSee string        // substring the body must contain when successful
}

// main runs every check sequentially and exits non-zero if any fails.
func main() {
	client := netlayer.New(netlayer.Options{UserAgent: version.UserAgent()})
	sparql := url.Values{"query": {`SELECT ?item WHERE { ?item wdt:P685 "562" } LIMIT 1`}}
	medline := url.Values{
		"mainSearchCriteria.v.cs":             {"2.16.840.1.113883.6.90"},
		"mainSearchCriteria.v.c":              {"A15.0"},
		"knowledgeResponseType":               {"application/json"},
		"informationRecipient.languageCode.c": {"en"},
	}
	checks := []check{
		{"NCBI Datasets taxonomy 562", netlayer.Request{Method: http.MethodGet, URL: "https://api.ncbi.nlm.nih.gov/datasets/v2/taxonomy/taxon/562/dataset_report"}, "", `"Escherichia coli"`},
		{"Wikidata SPARQL P685=562", netlayer.Request{Method: http.MethodPost, URL: "https://query.wikidata.org/sparql", Body: []byte(sparql.Encode()),
			Header: map[string]string{"Content-Type": "application/x-www-form-urlencoded", "Accept": "application/sparql-results+json"}}, "", "Q25419"},
		{"Wikipedia summary E. coli", netlayer.Request{Method: http.MethodGet, URL: "https://en.wikipedia.org/api/rest_v1/page/summary/Escherichia_coli"}, "", `"wikibase_item":"Q25419"`},
		{"MedlinePlus Connect A15.0", netlayer.Request{Method: http.MethodGet, URL: "https://connect.medlineplus.gov/service?" + medline.Encode()}, "", "Tuberculosis"},
		{"BacDive DSM 30083", netlayer.Request{Method: http.MethodGet, URL: "https://api.bacdive.dsmz.de/v2/culturecollectionno/DSM%2030083"}, "", "4907"},
		{"refuse non-allowlisted host", netlayer.Request{Method: http.MethodGet, URL: "https://example.com/"}, netlayer.KindBlockedHost, ""},
		{"refuse plain http", netlayer.Request{Method: http.MethodGet, URL: "http://api.ncbi.nlm.nih.gov/datasets/v2/taxonomy/taxon/562"}, netlayer.KindBlockedHost, ""},
	}

	fmt.Printf("PathogenExplorer live smoke test — %s (LIVE network)\n", time.Now().Format(time.RFC3339))
	failed := 0
	for _, c := range checks {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		start := time.Now()
		resp, err := client.Do(ctx, c.req)
		cancel()
		ms := time.Since(start).Milliseconds()
		ok, detail := judge(c, resp, err)
		status := "PASS"
		if !ok {
			status = "FAIL"
			failed++
		}
		fmt.Printf("%-4s %-30s %6d ms  %s\n", status, c.name, ms, detail)
	}
	failed += runProfiles(client)
	if failed > 0 {
		fmt.Printf("%d check(s) failed\n", failed)
		os.Exit(1)
	}
	fmt.Println("all live checks passed")
}

// judge decides whether one check met its expectation and returns a short explanation.
func judge(c check, resp netlayer.Response, err error) (bool, string) {
	if c.want != "" {
		if netlayer.KindOf(err) == c.want {
			return true, "refused as expected (" + string(c.want) + ")"
		}
		return false, fmt.Sprintf("expected %s, got %v", c.want, err)
	}
	if err != nil {
		return false, err.Error()
	}
	if !strings.Contains(string(resp.Body), c.mustSee) {
		return false, fmt.Sprintf("status %d but body lacks %q (schema drift?)", resp.Status, c.mustSee)
	}
	return true, fmt.Sprintf("status %d, %d bytes", resp.Status, len(resp.Body))
}
