// Command recordfixtures runs real requests for the PathogenExplorer test set against the live
// public APIs and saves each response as a labeled fixture (URL, method, parameters, time, status,
// latency, body) under testdata/fixtures/api. Tests then replay these files instead of hitting the
// network. It is deliberately slow and sequential so it stays far below every published rate limit.
//
// Usage (from the repo root):
//
//	go run ./tools/recordfixtures            # record everything
//	go run ./tools/recordfixtures -only ncbi # record one source group
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// userAgent identifies the tool generically: project name and version only, no personal data.
const userAgent = "PathogenExplorer-fixture-recorder/0.1.0-dev (open-source desktop reference app)"

// maxBody caps a single recorded response so a surprise payload cannot fill the disk.
const maxBody = 8 << 20

// Fixture is the on-disk format of one recorded request and its response.
type Fixture struct {
	Name       string            `json:"name"`
	Source     string            `json:"source"`
	Method     string            `json:"method"`
	URL        string            `json:"url"`
	Params     map[string]string `json:"params,omitempty"`
	RecordedAt time.Time         `json:"recordedAt"`
	Status     int               `json:"status"`
	LatencyMs  int64             `json:"latencyMs"`
	Bytes      int               `json:"bytes"`
	Live       bool              `json:"live"`
	Body       json.RawMessage   `json:"body"`
}

// request describes one fixture to record.
type request struct {
	name   string            // file name stem, unique
	source string            // ncbi | wikidata | wikipedia | medlineplus | bacdive
	method string            // GET or POST
	url    string            // full https URL (GET) or endpoint (POST)
	form   url.Values        // POST form body, if any
	params map[string]string // human-readable parameters stored with the fixture
}

// gapBySource is the pause after each request to a source, chosen well below published limits:
// NCBI Datasets allows 5 req/s without a key; Wikimedia asks for polite, low-rate clients;
// MedlinePlus Connect allows 100 req/min per IP; BacDive publishes no number, so we stay at 1 req/s.
var gapBySource = map[string]time.Duration{
	"ncbi":        400 * time.Millisecond,
	"wikidata":    2 * time.Second,
	"wikipedia":   1500 * time.Millisecond,
	"medlineplus": 1 * time.Second,
	"bacdive":     1 * time.Second,
}

// digitsOnly guards every taxon ID before it is placed in a URL or SPARQL template.
var digitsOnly = regexp.MustCompile(`^[0-9]{1,10}$`)

// main parses flags, builds the request list, and records each fixture in order.
func main() {
	only := flag.String("only", "", "record only this source (ncbi, wikidata, wikipedia, medlineplus, bacdive)")
	out := flag.String("out", filepath.Join("testdata", "fixtures", "api"), "output directory")
	flag.Parse()

	if err := os.MkdirAll(*out, 0o750); err != nil {
		log.Fatalf("create output dir: %v", err)
	}
	client := &http.Client{Timeout: 90 * time.Second}
	reqs, err := buildRequests()
	if err != nil {
		log.Fatalf("build requests: %v", err)
	}
	failures := 0
	for _, r := range reqs {
		if *only != "" && r.source != *only {
			continue
		}
		f, err := record(context.Background(), client, r)
		if err != nil {
			failures++
			log.Printf("FAIL %-40s %v", r.name, err)
		} else if err := write(*out, f); err != nil {
			failures++
			log.Printf("FAIL %-40s write: %v", r.name, err)
		} else {
			log.Printf("ok   %-40s %3d %7dB %5dms", r.name, f.Status, f.Bytes, f.LatencyMs)
		}
		time.Sleep(gapBySource[r.source])
	}
	if failures > 0 {
		log.Printf("%d request(s) failed", failures)
		os.Exit(1)
	}
}

// record performs one request and returns the fixture; non-JSON bodies are stored as JSON strings.
func record(ctx context.Context, c *http.Client, r request) (Fixture, error) {
	var body io.Reader
	if r.method == http.MethodPost {
		body = strings.NewReader(r.form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, r.method, r.url, body)
	if err != nil {
		return Fixture{}, fmt.Errorf("new request: %w", err)
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json, application/sparql-results+json;q=0.9")
	if r.method == http.MethodPost {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	start := time.Now()
	resp, err := c.Do(req)
	if err != nil {
		return Fixture{}, fmt.Errorf("do: %w", err)
	}
	defer func() {
		if cerr := resp.Body.Close(); cerr != nil {
			log.Printf("close body for %s: %v", r.name, cerr)
		}
	}()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return Fixture{}, fmt.Errorf("read: %w", err)
	}
	if len(raw) > maxBody {
		return Fixture{}, errors.New("response larger than cap")
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		return Fixture{}, fmt.Errorf("rate limited (Retry-After %q)", resp.Header.Get("Retry-After"))
	}
	stored := json.RawMessage(raw)
	if !json.Valid(raw) {
		quoted, err := json.Marshal(string(raw))
		if err != nil {
			return Fixture{}, fmt.Errorf("quote body: %w", err)
		}
		stored = quoted
	}
	fullURL := r.url
	if r.method == http.MethodPost {
		fullURL = r.url + " (POST form)"
	}
	return Fixture{
		Name: r.name, Source: r.source, Method: r.method, URL: fullURL, Params: r.params,
		RecordedAt: start.UTC(), Status: resp.StatusCode, LatencyMs: time.Since(start).Milliseconds(),
		Bytes: len(raw), Live: true, Body: stored,
	}, nil
}

// write saves a fixture as indented JSON named after the request.
func write(dir string, f Fixture) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", " ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(f); err != nil {
		return fmt.Errorf("encode: %w", err)
	}
	return os.WriteFile(filepath.Join(dir, f.Name+".json"), buf.Bytes(), 0o600)
}

// testTaxa is the Phase 1 test set: label -> NCBI Taxonomy ID (all verified by live lookup).
var testTaxa = []struct{ label, id string }{
	{"ecoli", "562"}, {"saureus", "1280"}, {"mtb", "1773"}, {"cdifficile", "1496"},
	{"sarscov2", "2697049"}, {"influenzaa", "11320"}, {"hiv1", "11676"}, {"hsv1", "10298"}, {"norovirus", "142786"},
	{"calbicans", "5476"}, {"afumigatus", "746128"}, {"cauris", "498019"},
	{"pfalciparum", "5833"}, {"tgondii", "5811"},
	{"alumbricoides", "6252"}, {"tsolium", "6204"},
	{"bsubtilis", "1423"}, {"dfragilis", "43352"},
}

// buildRequests lists every fixture to record, validating IDs before they enter any URL or query.
func buildRequests() ([]request, error) {
	const ncbi = "https://api.ncbi.nlm.nih.gov/datasets/v2"
	var rs []request
	add := func(r request) { rs = append(rs, r) }

	for _, t := range testTaxa {
		if !digitsOnly.MatchString(t.id) {
			return nil, fmt.Errorf("bad taxon id %q", t.id)
		}
		p := map[string]string{"taxId": t.id}
		add(request{"ncbi_tax_" + t.label, "ncbi", http.MethodGet, ncbi + "/taxonomy/taxon/" + t.id + "/dataset_report", nil, p})
		add(request{"ncbi_names_" + t.label, "ncbi", http.MethodGet, ncbi + "/taxonomy/taxon/" + t.id + "/name_report", nil, p})
		add(request{"ncbi_genome_ref_" + t.label, "ncbi", http.MethodGet, ncbi + "/genome/taxon/" + t.id + "/dataset_report?filters.reference_only=true&page_size=10", nil, p})
		add(request{"ncbi_genome_refseq_" + t.label, "ncbi", http.MethodGet, ncbi + "/genome/taxon/" + t.id + "/dataset_report?filters.assembly_source=refseq&page_size=10", nil, p})
		add(request{"wikidata_profile_" + t.label, "wikidata", http.MethodPost, "https://query.wikidata.org/sparql", url.Values{"query": {profileQuery(t.id)}}, p})
	}
	// Edge cases: merged ID (469598 -> 562), deleted ID (3), unknown name, common-name lookups.
	add(request{"ncbi_tax_merged_469598", "ncbi", http.MethodGet, ncbi + "/taxonomy/taxon/469598/dataset_report", nil, map[string]string{"taxId": "469598"}})
	add(request{"ncbi_tax_deleted_3", "ncbi", http.MethodGet, ncbi + "/taxonomy/taxon/3/dataset_report", nil, map[string]string{"taxId": "3"}})
	for _, n := range []string{"Candida auris", "Clostridium difficile", "yeast"} {
		add(request{"ncbi_tax_byname_" + slug(n), "ncbi", http.MethodGet, ncbi + "/taxonomy/taxon/" + url.PathEscape(n) + "/dataset_report", nil, map[string]string{"name": n}})
	}
	for _, q := range []string{"yeast", "strep", "e. coli", "staphylo"} {
		add(request{"ncbi_suggest_" + slug(q), "ncbi", http.MethodGet, ncbi + "/taxonomy/taxon_suggest/" + url.PathEscape(q), nil, map[string]string{"query": q}})
	}
	for _, lvl := range []string{"complete_genome", "chromosome", "scaffold", "contig"} {
		add(request{"ncbi_genome_level_ecoli_" + lvl, "ncbi", http.MethodGet, ncbi + "/genome/taxon/562/dataset_report?filters.assembly_level=" + lvl + "&page_size=1&returned_content=ASSM_ACC", nil, map[string]string{"taxId": "562", "level": lvl}})
	}
	// Wikipedia summaries reached through Wikidata sitelinks.
	for _, title := range []string{"Toxoplasma_gondii", "Escherichia_coli", "Candida_auris", "No_such_page_pathogenexplorer"} {
		add(request{"wikipedia_summary_" + slug(title), "wikipedia", http.MethodGet, "https://en.wikipedia.org/api/rest_v1/page/summary/" + url.PathEscape(title), nil, map[string]string{"title": title}})
	}
	// MedlinePlus Connect by ICD-10-CM code (codes come from Wikidata P4229 in the real app).
	for _, code := range []string{"A15.0", "B58.9", "U07.1", "B37.9", "B20", "B77.9", "Z99.99"} {
		v := url.Values{
			"mainSearchCriteria.v.cs":             {"2.16.840.1.113883.6.90"},
			"mainSearchCriteria.v.c":              {code},
			"knowledgeResponseType":               {"application/json"},
			"informationRecipient.languageCode.c": {"en"},
		}
		add(request{"medlineplus_icd10_" + slug(code), "medlineplus", http.MethodGet, "https://connect.medlineplus.gov/service?" + v.Encode(), nil, map[string]string{"icd10cm": code}})
	}
	// BacDive: type-strain lookup by culture collection number (from NCBI name_report), then record.
	add(request{"bacdive_ccno_dsm30083", "bacdive", http.MethodGet, "https://api.bacdive.dsmz.de/v2/culturecollectionno/" + url.PathEscape("DSM 30083"), nil, map[string]string{"ccno": "DSM 30083"}})
	add(request{"bacdive_fetch_4907", "bacdive", http.MethodGet, "https://api.bacdive.dsmz.de/v2/fetch/4907", nil, map[string]string{"bacdiveId": "4907"}})
	add(request{"bacdive_fetch_14487", "bacdive", http.MethodGet, "https://api.bacdive.dsmz.de/v2/fetch/14487", nil, map[string]string{"bacdiveId": "14487"}})
	return rs, nil
}

// profileQuery is the fixed SPARQL template for one organism; the only parameter is a digits-only
// taxon ID placed inside a string literal, so user text can never change the query's structure.
// Drug lists (P2176) are intentionally NOT queried: Wikidata mixes trial candidates with approved drugs.
func profileQuery(taxID string) string {
	const tmpl = `SELECT ?item ?itemLabel ?enwiki
  ?host ?hostLabel ?route ?routeLabel ?image ?gram ?gramLabel ?diameter ?diameterUnitLabel
  ?disease ?diseaseLabel ?diseaseRoute ?diseaseRouteLabel ?site ?siteLabel ?icd10cm ?medlineplus ?vaccine ?vaccineLabel
WHERE {
  ?item wdt:P685 "%s" .
  OPTIONAL { ?enwiki schema:about ?item ; schema:isPartOf <https://en.wikipedia.org/> . }
  OPTIONAL { ?item wdt:P2975 ?host . }
  OPTIONAL { ?item wdt:P1060 ?route . }
  OPTIONAL { ?item wdt:P18 ?image . }
  OPTIONAL { ?item wdt:P2597 ?gram . }
  OPTIONAL { ?item p:P2386/psv:P2386 [ wikibase:quantityAmount ?diameter ; wikibase:quantityUnit ?diameterUnit ] . }
  OPTIONAL {
    ?disease wdt:P828 ?item .
    OPTIONAL { ?disease wdt:P1060 ?diseaseRoute . }
    OPTIONAL { ?disease wdt:P927 ?site . }
    OPTIONAL { ?disease wdt:P4229 ?icd10cm . }
    OPTIONAL { ?disease wdt:P604 ?medlineplus . }
    OPTIONAL { ?vaccine wdt:P1924 ?disease . }
  }
  SERVICE wikibase:label { bd:serviceParam wikibase:language "en". }
}
LIMIT 2000`
	return fmt.Sprintf(tmpl, taxID)
}

// slug turns a name into a safe, lowercase file-name fragment.
func slug(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	return strings.Trim(b.String(), "_")
}
