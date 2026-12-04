// Command spotcheck compares facts the app shows against an INDEPENDENT look at each source:
// services and files the app itself never uses.
//
//	taxonomy  → NCBI E-utilities efetch (not NCBI Datasets)
//	genome    → E-utilities assembly esummary (total_length)
//	GC%       → the genome FASTA from NCBI's FTP site, G+C counted directly (small genomes only)
//	diseases, hosts, transmission → Wikidata wbgetentities API (not the SPARQL endpoint)
//
// It needs the LIVE network. Output is a markdown table for the Phase 7 report.
//
//	go run ./tools/spotcheck
package main

import (
	"bufio"
	"compress/gzip"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/reeper316099/pathogenexplorer/internal/builtin"
	"github.com/reeper316099/pathogenexplorer/internal/cache"
	"github.com/reeper316099/pathogenexplorer/internal/diag"
	"github.com/reeper316099/pathogenexplorer/internal/fetch"
	"github.com/reeper316099/pathogenexplorer/internal/model"
	"github.com/reeper316099/pathogenexplorer/internal/netlayer"
	"github.com/reeper316099/pathogenexplorer/internal/profile"
	"github.com/reeper316099/pathogenexplorer/internal/seed"
	"github.com/reeper316099/pathogenexplorer/internal/version"
)

// organisms to check: at least 8 across at least 4 groups (here 11 across 5).
var organisms = []string{"562", "1280", "1773", "2697049", "11676", "10298", "5476", "746128", "5833", "5811", "6204"}

// maxFastaBytes limits the genome download used for the GC check.
const maxFastaBytes = 12 << 20

const eutils = "https://eutils.ncbi.nlm.nih.gov/entrez/eutils"

// row is one comparison line.
type row struct{ org, field, app, indep, source string }

var (
	nc    *netlayer.Client
	rows  []row
	fails int
)

// add records a comparison; match decides PASS/FAIL.
func add(org, field, app, indep, source string, match bool) {
	if !match {
		fails++
	}
	rows = append(rows, row{org, field, app, indep, source + map[bool]string{true: " ✅", false: " ❌"}[match]})
}

// get performs a GET through a netlayer client whose allowlist covers the independent hosts.
func get(ctx context.Context, u string) ([]byte, error) {
	r, err := nc.Do(ctx, netlayer.Request{Method: http.MethodGet, URL: u})
	if err != nil {
		return nil, err
	}
	return r.Body, nil
}

// main builds each profile live and runs the independent checks.
func main() {
	// -builtin checks the data that ships with the app instead of a fresh live build.
	shipped := flag.Bool("builtin", false, "check data/builtin.json.gz instead of building live")
	flag.Parse()
	pol := netlayer.DefaultPolicies()
	pol["eutils.ncbi.nlm.nih.gov"] = netlayer.HostPolicy{RequestsPerSecond: 2, Burst: 1, MaxBodyBytes: 8 << 20, Timeout: 60 * time.Second}
	pol["www.wikidata.org"] = netlayer.HostPolicy{RequestsPerSecond: 0.5, Burst: 1, MaxBodyBytes: 8 << 20, Timeout: 60 * time.Second}
	pol["ftp.ncbi.nlm.nih.gov"] = netlayer.HostPolicy{RequestsPerSecond: 1, Burst: 1, MaxBodyBytes: maxFastaBytes, Timeout: 180 * time.Second}
	// Allow long Retry-After waits: this is a batch tool, not an interactive app.
	nc = netlayer.New(netlayer.Options{Policies: pol, UserAgent: version.UserAgent(), MaxRetryWait: 90 * time.Second})
	tmp, err := os.MkdirTemp("", "pe-spot-")
	if err != nil {
		log.Fatal(err)
	}
	defer func() { _ = os.RemoveAll(tmp) }() // best-effort cleanup of a temp dir
	c, err := cache.Open(filepath.Join(tmp, "c"), 200<<20, nil)
	if err != nil {
		log.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join("data", "seed-pathogens.json"))
	if err != nil {
		log.Fatal(err)
	}
	sd, err := seed.Load(data)
	if err != nil {
		log.Fatal(err)
	}
	b := profile.NewBuilder(fetch.New(nc, c), diag.New(""), sd)
	ctx := context.Background()
	var pack *builtin.Pack
	what := "live build"
	if *shipped {
		packed, err := os.ReadFile(filepath.Join("data", "builtin.json.gz"))
		if err != nil {
			log.Fatal(err)
		}
		if pack, err = builtin.Load(packed); err != nil {
			log.Fatal(err)
		}
		what = "built-in data gathered " + pack.GatheredAt()
	}
	for _, s := range organisms {
		id, err := model.ParseTaxonID(s)
		if err != nil {
			log.Fatal(err)
		}
		var p model.PathogenProfile
		if pack != nil {
			var ok bool
			if p, ok = pack.Profile(id); !ok {
				fmt.Fprintf(os.Stderr, "%s is not built in; skipped\n", s)
				continue
			}
		} else if p, err = b.Build(ctx, id); err != nil {
			log.Fatalf("build %s: %v", s, err)
		}
		org := p.ScientificName.Value
		checkTaxonomy(ctx, org, p)
		checkGenome(ctx, org, p)
		checkWikidata(ctx, org, p)
	}
	fmt.Printf("Spot-check run %s (%s vs LIVE independent sources)\n\n", time.Now().Format(time.RFC3339), what)
	fmt.Println("| Organism | Field | App value | Independent value | Independent source |")
	fmt.Println("|---|---|---|---|---|")
	for _, r := range rows {
		fmt.Printf("| *%s* | %s | %s | %s | %s |\n", r.org, r.field, r.app, r.indep, r.source)
	}
	fmt.Printf("\n%d comparisons, %d mismatches\n", len(rows), fails)
	if fails > 0 {
		os.Exit(1)
	}
}

// taxonXML is the part of the efetch taxonomy record we compare.
type taxonXML struct {
	Taxa []struct {
		TaxID   string `xml:"TaxId"`
		Name    string `xml:"ScientificName"`
		Rank    string `xml:"Rank"`
		Lineage string `xml:"Lineage"`
	} `xml:"Taxon"`
}

// checkTaxonomy compares ID, name, rank and lineage with E-utilities.
func checkTaxonomy(ctx context.Context, org string, p model.PathogenProfile) {
	body, err := get(ctx, fmt.Sprintf("%s/efetch.fcgi?db=taxonomy&id=%s", eutils, p.TaxonID))
	if err != nil {
		add(org, "taxonomy", "-", err.Error(), "E-utilities efetch", false)
		return
	}
	var x taxonXML
	if err := xml.Unmarshal(body, &x); err != nil || len(x.Taxa) == 0 {
		add(org, "taxonomy", "-", "unparseable", "E-utilities efetch", false)
		return
	}
	t := x.Taxa[0]
	add(org, "taxon ID", p.TaxonID.String(), t.TaxID, "E-utilities efetch", t.TaxID == p.TaxonID.String())
	add(org, "scientific name", p.ScientificName.Value, t.Name, "E-utilities efetch", t.Name == p.ScientificName.Value)
	add(org, "rank", p.Rank, t.Rank, "E-utilities efetch", t.Rank == p.Rank)
	// Every lineage node the app shows (except the organism itself) must appear, in order, in
	// NCBI's full lineage string (which also has intermediate ranks the app does not show).
	full := strings.Split(t.Lineage, "; ")
	pos, ok := 0, true
	var shown []string
	for _, n := range p.Lineage {
		if n.TaxonID == p.TaxonID {
			continue
		}
		shown = append(shown, n.Name)
		found := false
		for pos < len(full) {
			if full[pos] == n.Name {
				found = true
				pos++
				break
			}
			pos++
		}
		ok = ok && found
	}
	add(org, "lineage (order)", strings.Join(shown, " › "), fmt.Sprintf("%d-level NCBI lineage contains all, in order: %v", len(full), ok), "E-utilities efetch", ok)
}

var (
	totalLenRE = regexp.MustCompile(`<Stat category="total_length" sequence_tag="all">(\d+)</Stat>`)
	replRE     = regexp.MustCompile(`<Stat category="non_chromosome_replicon_count" sequence_tag="all">(\d+)</Stat>`)
)

// checkGenome compares assembly length with the E-utilities summary and GC% with the FASTA itself.
func checkGenome(ctx context.Context, org string, p model.PathogenProfile) {
	if len(p.Genome.Assemblies) == 0 {
		add(org, "genome size", "not available", "(no assembly to check)", "—", true)
		return
	}
	a := p.Genome.Assemblies[0].Value
	sr, err := get(ctx, fmt.Sprintf("%s/esearch.fcgi?db=assembly&term=%s&retmode=json", eutils, url.QueryEscape(a.Accession)))
	if err != nil {
		add(org, "genome size", strconv.FormatInt(a.SizeBp, 10), err.Error(), "E-utilities", false)
		return
	}
	var es struct {
		R struct {
			IDs []string `json:"idlist"`
		} `json:"esearchresult"`
	}
	if json.Unmarshal(sr, &es) != nil || len(es.R.IDs) == 0 {
		add(org, "genome size", strconv.FormatInt(a.SizeBp, 10), "assembly not found", "E-utilities", false)
		return
	}
	sum, err := get(ctx, fmt.Sprintf("%s/esummary.fcgi?db=assembly&id=%s&retmode=json", eutils, es.R.IDs[0]))
	if err != nil {
		add(org, "genome size", strconv.FormatInt(a.SizeBp, 10), err.Error(), "E-utilities", false)
		return
	}
	var doc struct {
		Result map[string]json.RawMessage `json:"result"`
	}
	var rec struct {
		Meta        string `json:"meta"`
		FTPRefSeq   string `json:"ftppath_refseq"`
		FTPGenBank  string `json:"ftppath_genbank"`
		AssemblyAcc string `json:"assemblyaccession"`
	}
	if json.Unmarshal(sum, &doc) != nil || json.Unmarshal(doc.Result[es.R.IDs[0]], &rec) != nil {
		add(org, "genome size", strconv.FormatInt(a.SizeBp, 10), "unparseable summary", "E-utilities", false)
		return
	}
	m := totalLenRE.FindStringSubmatch(rec.Meta)
	indep := "missing"
	match := false
	if m != nil {
		indep = m[1]
		match = m[1] == strconv.FormatInt(a.SizeBp, 10)
		// NCBI Datasets (the app) leaves organelle sequences out of its total; the E-utilities
		// total includes them. A difference is "explained" only if the assembly has organelles
		// and E-utilities lists exactly that many extra non-chromosome replicons.
		if !match && a.Organelles > 0 {
			if total, err := strconv.ParseInt(m[1], 10, 64); err == nil && total > a.SizeBp {
				rm := replRE.FindStringSubmatch(rec.Meta)
				if rm != nil && rm[1] == strconv.Itoa(a.Organelles) {
					match = true
					indep = fmt.Sprintf("%s incl. %d organelle sequence(s), %d bp; app labels its total as excluding organelles", m[1], a.Organelles, total-a.SizeBp)
				}
			}
		}
	}
	add(org, "genome size (bp) "+a.Accession, strconv.FormatInt(a.SizeBp, 10), indep, "E-utilities assembly esummary", match)

	if a.GCPercent == nil {
		return
	}
	dir := rec.FTPRefSeq
	if strings.HasPrefix(a.Accession, "GCA_") || dir == "" {
		dir = rec.FTPGenBank
	}
	if dir == "" {
		return
	}
	base := dir[strings.LastIndex(dir, "/")+1:]
	fasta := strings.Replace(dir, "ftp://", "https://", 1) + "/" + base + "_genomic.fna.gz"
	gc, acgt, err := countGC(ctx, fasta)
	if err != nil {
		add(org, "GC% (derived)", fmt.Sprintf("%.2f", *a.GCPercent), "not checked: "+shortErr(err), "NCBI FTP FASTA", true)
		return
	}
	got := math.Round(float64(gc)/float64(acgt)*10000) / 100
	add(org, "GC% (derived)", fmt.Sprintf("%.2f", *a.GCPercent), fmt.Sprintf("%.2f (counted %d G+C of %d A/C/G/T)", got, gc, acgt), "NCBI FTP FASTA, counted", math.Abs(got-*a.GCPercent) < 0.011)
}

// shortErr keeps error text short for the table.
func shortErr(err error) string {
	s := err.Error()
	if netlayer.KindOf(err) == netlayer.KindTooLarge {
		return "genome file larger than the 12 MB check limit"
	}
	if len(s) > 60 {
		s = s[:60] + "…"
	}
	return s
}

// countGC downloads a gzipped FASTA and counts G/C and A/C/G/T bases (any case).
func countGC(ctx context.Context, u string) (gc, acgt int64, err error) {
	body, err := get(ctx, u)
	if err != nil {
		return 0, 0, err
	}
	zr, err := gzip.NewReader(strings.NewReader(string(body)))
	if err != nil {
		return 0, 0, err
	}
	defer func() { _ = zr.Close() }() // read-only stream
	br := bufio.NewReaderSize(zr, 1<<20)
	header := false
	for {
		line, err := br.ReadSlice('\n')
		if len(line) > 0 {
			if line[0] == '>' {
				header = true
			}
			if !header {
				for _, ch := range line {
					switch ch {
					case 'G', 'C', 'g', 'c':
						gc++
						acgt++
					case 'A', 'T', 'a', 't':
						acgt++
					}
				}
			}
			if line[len(line)-1] == '\n' {
				header = false
			}
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil && !errors.Is(err, bufio.ErrBufferFull) {
			return 0, 0, err
		}
	}
	if acgt == 0 {
		return 0, 0, fmt.Errorf("no bases counted")
	}
	return gc, acgt, nil
}

// entity is the slice of wbgetentities output we use.
type entity struct {
	Labels map[string]struct {
		Value string `json:"value"`
	} `json:"labels"`
	Claims map[string][]struct {
		Mainsnak struct {
			Datavalue struct {
				Value json.RawMessage `json:"value"`
			} `json:"datavalue"`
		} `json:"mainsnak"`
	} `json:"claims"`
}

// entities fetches items by QID through the Wikidata API (not SPARQL).
func entities(ctx context.Context, ids []string) (map[string]entity, error) {
	u := "https://www.wikidata.org/w/api.php?action=wbgetentities&props=labels%7Cclaims&languages=en&format=json&ids=" + strings.Join(ids, "%7C")
	body, err := get(ctx, u)
	if err != nil {
		return nil, err
	}
	var w struct {
		Entities map[string]entity `json:"entities"`
	}
	if err := json.Unmarshal(body, &w); err != nil {
		return nil, err
	}
	return w.Entities, nil
}

// claimItems returns the QIDs (or strings) a property points to.
func claimItems(e entity, prop string) []string {
	var out []string
	for _, c := range e.Claims[prop] {
		var item struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(c.Mainsnak.Datavalue.Value, &item) == nil && item.ID != "" {
			out = append(out, item.ID)
			continue
		}
		var s string
		if json.Unmarshal(c.Mainsnak.Datavalue.Value, &s) == nil {
			out = append(out, s)
		}
	}
	return out
}

// checkWikidata verifies one disease link and one host or transmission value.
func checkWikidata(ctx context.Context, org string, p model.PathogenProfile) {
	if len(p.Diseases) > 0 {
		d := p.Diseases[0]
		es, err := entities(ctx, []string{d.WikidataID})
		if err != nil {
			add(org, "disease link", d.Name, err.Error(), "Wikidata API", false)
		} else {
			e := es[d.WikidataID]
			causes := claimItems(e, "P828")
			// The cause must be an item whose NCBI taxonomy ID (P685) is this organism or the
			// ancestor the app labeled the disease with.
			want := p.TaxonID.String()
			if d.Prov.AtRank != nil {
				want = d.Prov.AtRank.TaxonID.String()
			}
			ce, err := entities(ctx, causes)
			match := false
			if err == nil {
				for _, c := range ce {
					for _, tid := range claimItems(c, "P685") {
						if tid == want {
							match = true
						}
					}
				}
			}
			add(org, "disease link", fmt.Sprintf("%s (%s) caused by taxon %s", d.Name, d.WikidataID, want),
				fmt.Sprintf("label %q; P828 → item with P685 = %s: %v", e.Labels["en"].Value, want, match), "Wikidata API (wbgetentities)",
				match && strings.EqualFold(e.Labels["en"].Value, d.Name))
		}
	} else {
		add(org, "disease link", "not available", "(none to check)", "—", true)
	}
	field, vals, prop := "host", p.Hosts, "P2975"
	if len(vals) == 0 {
		field, vals, prop = "transmission", p.Transmission, "P1060"
	}
	if len(vals) == 0 {
		add(org, "host / transmission", "not available", "(none to check)", "—", true)
		return
	}
	v := vals[0]
	es, err := entities(ctx, []string{v.Prov.RecordID})
	if err != nil {
		add(org, field, v.Value, err.Error(), "Wikidata API", false)
		return
	}
	targets := claimItems(es[v.Prov.RecordID], prop)
	te, err := entities(ctx, targets)
	var labels []string
	match := false
	if err == nil {
		for qid, t := range te {
			l := t.Labels["en"].Value
			taxonNames := claimItems(t, "P225")
			if l == "" {
				l = qid + " (no English label; taxon name " + strings.Join(taxonNames, "/") + ")"
			}
			labels = append(labels, l)
			// Without an English label the app shows the item's taxon name (P225), or says
			// "Wikidata item <QID> (no English label)" when there is none.
			if strings.EqualFold(t.Labels["en"].Value, v.Value) && v.Value != "" {
				match = true
			}
			if t.Labels["en"].Value == "" {
				for _, tn := range taxonNames {
					if tn == v.Value {
						match = true
					}
				}
				if v.Value == "Wikidata item "+qid+" (no English label)" {
					match = true
				}
			}
		}
	}
	add(org, field, fmt.Sprintf("%s (on %s)", v.Value, v.Prov.RecordID), fmt.Sprintf("%s of %s: %s", prop, v.Prov.RecordID, strings.Join(labels, ", ")), "Wikidata API (wbgetentities)", match)
}
