// Package wikidata runs two FIXED SPARQL queries against the Wikidata Query Service and parses
// the results. Wikidata is CC0 and crowd-sourced, so every value is labeled "crowdsourced".
//
// Safety: the only thing ever inserted into a query is a list of model.TaxonID values, each
// re-validated and written as digits inside a string literal. No user text reaches SPARQL.
//
// Row explosion: Phase 1 showed that joining hosts × diseases × vaccines in one query hit the
// LIMIT for SARS-CoV-2 and silently dropped data. Both queries therefore use UNION branches,
// which add rows instead of multiplying them, and a result that reaches LIMIT is reported as
// truncated instead of being treated as complete.
//
// Property IDs were verified with the Wikidata API on 2026-11-30 (see DATA-SOURCES.md):
// P685 NCBI taxonomy ID, P2975 host, P1060 transmission process, P2597 Gram staining,
// P2386 diameter, P2043 length, P828 has cause, P4229 ICD-10-CM, P927 anatomical location,
// P1924 vaccine for. P2176 (drug used for treatment) is deliberately NOT queried.
package wikidata

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/reeper316099/pathogenexplorer/internal/diag"
	"github.com/reeper316099/pathogenexplorer/internal/model"
	"github.com/reeper316099/pathogenexplorer/internal/netlayer"
	"github.com/reeper316099/pathogenexplorer/internal/sources"
)

// Source names.
const (
	SourceKey  = "wikidata"
	SourceName = "Wikidata"
	License    = "CC0 1.0 (public domain dedication)"
	Endpoint   = "https://query.wikidata.org/sparql"
	// Limits for the two queries; reaching a limit marks the result truncated.
	OrganismLimit = 1000
	DiseaseLimit  = 2000
)

// ItemURL is the human page for an item.
func ItemURL(qid string) string { return "https://www.wikidata.org/wiki/" + qid }

// valuesClause renders `"562" "561"` from validated IDs, sorted so the query text (and the cache
// key) is the same however the caller ordered them.
func valuesClause(ids []model.TaxonID) (string, error) {
	if len(ids) == 0 || len(ids) > 20 {
		return "", fmt.Errorf("wikidata: need 1–20 taxon IDs, got %d", len(ids))
	}
	nums := make([]int64, 0, len(ids))
	for _, id := range ids {
		v, err := model.NewTaxonID(int64(id)) // re-validate: never trust the caller
		if err != nil {
			return "", err
		}
		nums = append(nums, int64(v))
	}
	sort.Slice(nums, func(i, j int) bool { return nums[i] < nums[j] })
	parts := make([]string, 0, len(nums))
	for i, n := range nums {
		if i > 0 && n == nums[i-1] {
			continue
		}
		parts = append(parts, `"`+strconv.FormatInt(n, 10)+`"`)
	}
	return strings.Join(parts, " "), nil
}

// organismTemplate: one UNION branch per fact, so rows add up rather than multiply.
const organismTemplate = `SELECT ?tid ?item ?itemLabel ?kind ?val ?valLabel ?valTaxon ?amount ?unit ?unitLabel ?enwiki WHERE {
  VALUES ?tid { %s }
  ?item wdt:P685 ?tid .
  { BIND("item" AS ?kind) }
  UNION { ?enwiki schema:about ?item ; schema:isPartOf <https://en.wikipedia.org/> . BIND("enwiki" AS ?kind) }
  UNION { ?item wdt:P2975 ?val . OPTIONAL { ?val wdt:P225 ?valTaxon } BIND("host" AS ?kind) }
  UNION { ?item wdt:P1060 ?val . BIND("route" AS ?kind) }
  UNION { ?item wdt:P2597 ?val . BIND("gram" AS ?kind) }
  UNION { ?item p:P2386/psv:P2386 [ wikibase:quantityAmount ?amount ; wikibase:quantityUnit ?unit ] . BIND("diameter" AS ?kind) }
  UNION { ?item p:P2043/psv:P2043 [ wikibase:quantityAmount ?amount ; wikibase:quantityUnit ?unit ] . BIND("length" AS ?kind) }
  SERVICE wikibase:label { bd:serviceParam wikibase:language "en". }
}
LIMIT %d`

// diseaseTemplate: diseases whose "has cause" is the organism, with codes, sites, routes, vaccines.
const diseaseTemplate = `SELECT ?tid ?disease ?diseaseLabel ?kind ?val ?valLabel WHERE {
  VALUES ?tid { %s }
  ?item wdt:P685 ?tid .
  ?disease wdt:P828 ?item .
  { BIND("disease" AS ?kind) }
  UNION { ?disease wdt:P4229 ?val . BIND("icd10cm" AS ?kind) }
  UNION { ?disease wdt:P927 ?val . BIND("site" AS ?kind) }
  UNION { ?disease wdt:P1060 ?val . BIND("route" AS ?kind) }
  UNION { ?val wdt:P1924 ?disease . BIND("vaccine" AS ?kind) }
  SERVICE wikibase:label { bd:serviceParam wikibase:language "en". }
}
LIMIT %d`

// OrganismQuery builds the organism-facts query for the given taxa (the profile taxon and,
// optionally, its ancestors up to genus).
func OrganismQuery(ids []model.TaxonID) (string, error) {
	v, err := valuesClause(ids)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(organismTemplate, v, OrganismLimit), nil
}

// DiseaseQuery builds the diseases query.
func DiseaseQuery(ids []model.TaxonID) (string, error) {
	v, err := valuesClause(ids)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(diseaseTemplate, v, DiseaseLimit), nil
}

// Request wraps a query as the POST request the network layer sends.
func Request(query string) netlayer.Request {
	return netlayer.Request{
		Method: http.MethodPost, URL: Endpoint, Body: []byte(url.Values{"query": {query}}.Encode()),
		Header: map[string]string{"Content-Type": "application/x-www-form-urlencoded", "Accept": "application/sparql-results+json"},
	}
}

// ---- parsing ----

type binding struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}

type wireResult struct {
	Results *struct {
		Bindings []map[string]binding `json:"bindings"`
	} `json:"results"`
}

// Value is a Wikidata item (or literal) with its English label.
type Value struct {
	QID   string // "" for literals such as ICD codes
	Label string
}

// Size is a quantity with its unit label.
type Size struct {
	Measure string // "diameter" or "length"
	Amount  float64
	Unit    string
}

// Organism holds the facts for one taxon's item.
type Organism struct {
	TaxonID     model.TaxonID
	QID         string
	Label       string
	EnwikiTitle string
	Hosts       []Value
	Routes      []Value
	Gram        []Value
	Sizes       []Size
}

// Disease is one disease with the facts attached to it.
type Disease struct {
	CausedBy model.TaxonID // which queried taxon the disease's "has cause" points to
	QID      string
	Label    string
	ICD10CM  []string
	Sites    []Value
	Routes   []Value
	Vaccines []Value
}

// OrganismResult is the parsed organism query.
type OrganismResult struct {
	ByTaxon   map[model.TaxonID]*Organism
	Truncated bool
	Meta      sources.Meta
}

// DiseaseResult is the parsed disease query.
type DiseaseResult struct {
	Diseases  []Disease
	Truncated bool
	Meta      sources.Meta
}

var (
	entityRE = regexp.MustCompile(`^http://www\.wikidata\.org/entity/(Q[0-9]{1,12})$`)
	// ICD-10-CM codes look like A15.0 or U07.1; anything else is dropped so it can never be sent
	// to MedlinePlus as a malformed parameter.
	icdRE = regexp.MustCompile(`^[A-Z][0-9][0-9A-Z](\.[0-9A-Z]{1,4})?$`)
)

// qidOf extracts "Q123" from an entity URI, or "" if it is not one.
func qidOf(uri string) string {
	if m := entityRE.FindStringSubmatch(uri); m != nil {
		return m[1]
	}
	return ""
}

// Client runs the queries.
type Client struct {
	get sources.Getter
	log *diag.Logger
}

// New creates a client.
func New(g sources.Getter, log *diag.Logger) *Client { return &Client{get: g, log: log} }

// Organisms runs the organism query.
func (c *Client) Organisms(ctx context.Context, ids []model.TaxonID) (OrganismResult, error) {
	q, err := OrganismQuery(ids)
	if err != nil {
		return OrganismResult{}, err
	}
	res, err := c.get.Get(ctx, SourceKey, Request(q))
	if err != nil {
		return OrganismResult{}, err
	}
	out, err := ParseOrganisms(c.log, Endpoint, res.Body)
	out.Meta = sources.MetaOf(Endpoint, res)
	return out, err
}

// Diseases runs the disease query.
func (c *Client) Diseases(ctx context.Context, ids []model.TaxonID) (DiseaseResult, error) {
	q, err := DiseaseQuery(ids)
	if err != nil {
		return DiseaseResult{}, err
	}
	res, err := c.get.Get(ctx, SourceKey, Request(q))
	if err != nil {
		return DiseaseResult{}, err
	}
	out, err := ParseDiseases(c.log, Endpoint, res.Body)
	out.Meta = sources.MetaOf(Endpoint, res)
	return out, err
}

// bindings decodes the SPARQL JSON envelope.
func bindings(log *diag.Logger, u string, body []byte) ([]map[string]binding, error) {
	var w wireResult
	if err := sources.Decode(log, SourceKey, u, body, &w); err != nil {
		return nil, err
	}
	if w.Results == nil {
		return nil, sources.Drift(log, SourceKey, u, "missing results.bindings")
	}
	return w.Results.Bindings, nil
}

// rowTaxon reads and validates ?tid.
func rowTaxon(b map[string]binding) (model.TaxonID, error) {
	return model.ParseTaxonID(b["tid"].Value)
}

// ParseOrganisms groups organism rows by taxon.
func ParseOrganisms(log *diag.Logger, u string, body []byte) (OrganismResult, error) {
	rows, err := bindings(log, u, body)
	if err != nil {
		return OrganismResult{}, err
	}
	out := OrganismResult{ByTaxon: map[model.TaxonID]*Organism{}, Truncated: len(rows) >= OrganismLimit}
	for _, b := range rows {
		tid, err := rowTaxon(b)
		if err != nil {
			return OrganismResult{}, sources.Drift(log, SourceKey, u, "row with bad ?tid")
		}
		qid := qidOf(b["item"].Value)
		if qid == "" {
			return OrganismResult{}, sources.Drift(log, SourceKey, u, "row with bad ?item")
		}
		o := out.ByTaxon[tid]
		if o == nil {
			o = &Organism{TaxonID: tid, QID: qid, Label: b["itemLabel"].Value}
			out.ByTaxon[tid] = o
		}
		val := labeledOrTaxon(Value{QID: qidOf(b["val"].Value), Label: b["valLabel"].Value}, b["valTaxon"].Value)
		switch b["kind"].Value {
		case "item":
		case "enwiki":
			if t := enwikiTitle(b["enwiki"].Value); t != "" {
				o.EnwikiTitle = t
			}
		case "host":
			o.Hosts = appendUnique(o.Hosts, val)
		case "route":
			o.Routes = appendUnique(o.Routes, val)
		case "gram":
			o.Gram = appendUnique(o.Gram, val)
		case "diameter", "length":
			amt, perr := strconv.ParseFloat(b["amount"].Value, 64)
			if perr != nil {
				return OrganismResult{}, sources.Drift(log, SourceKey, u, "quantity amount not a number")
			}
			o.Sizes = append(o.Sizes, Size{Measure: b["kind"].Value, Amount: amt, Unit: b["unitLabel"].Value})
		default:
			return OrganismResult{}, sources.Drift(log, SourceKey, u, "unknown ?kind "+b["kind"].Value)
		}
	}
	return out, nil
}

// ParseDiseases groups disease rows by disease item.
func ParseDiseases(log *diag.Logger, u string, body []byte) (DiseaseResult, error) {
	rows, err := bindings(log, u, body)
	if err != nil {
		return DiseaseResult{}, err
	}
	out := DiseaseResult{Truncated: len(rows) >= DiseaseLimit}
	index := map[string]int{}
	for _, b := range rows {
		tid, err := rowTaxon(b)
		if err != nil {
			return DiseaseResult{}, sources.Drift(log, SourceKey, u, "row with bad ?tid")
		}
		qid := qidOf(b["disease"].Value)
		if qid == "" {
			return DiseaseResult{}, sources.Drift(log, SourceKey, u, "row with bad ?disease")
		}
		key := tid.String() + "/" + qid
		i, ok := index[key]
		if !ok {
			out.Diseases = append(out.Diseases, Disease{CausedBy: tid, QID: qid, Label: labeled(Value{QID: qid, Label: b["diseaseLabel"].Value}).Label})
			i = len(out.Diseases) - 1
			index[key] = i
		}
		d := &out.Diseases[i]
		val := labeled(Value{QID: qidOf(b["val"].Value), Label: b["valLabel"].Value})
		switch b["kind"].Value {
		case "disease":
		case "icd10cm":
			code := strings.TrimSpace(b["val"].Value)
			if icdRE.MatchString(code) && !contains(d.ICD10CM, code) {
				d.ICD10CM = append(d.ICD10CM, code)
			}
		case "site":
			d.Sites = appendUnique(d.Sites, val)
		case "route":
			d.Routes = appendUnique(d.Routes, val)
		case "vaccine":
			d.Vaccines = appendUnique(d.Vaccines, val)
		default:
			return DiseaseResult{}, sources.Drift(log, SourceKey, u, "unknown ?kind "+b["kind"].Value)
		}
	}
	sort.SliceStable(out.Diseases, func(i, j int) bool {
		return strings.ToLower(out.Diseases[i].Label) < strings.ToLower(out.Diseases[j].Label)
	})
	for i := range out.Diseases {
		sort.Strings(out.Diseases[i].ICD10CM)
	}
	return out, nil
}

// enwikiTitle turns https://en.wikipedia.org/wiki/Escherichia_coli into "Escherichia_coli".
func enwikiTitle(u string) string {
	const prefix = "https://en.wikipedia.org/wiki/"
	if !strings.HasPrefix(u, prefix) {
		return ""
	}
	t, err := url.PathUnescape(strings.TrimPrefix(u, prefix))
	if err != nil || t == "" || strings.ContainsAny(t, "/?#") {
		return ""
	}
	return t
}

// appendUnique adds v unless an equal value is already present.
func appendUnique(list []Value, v Value) []Value {
	if v.Label == "" && v.QID == "" {
		return list
	}
	for _, x := range list {
		if x == v {
			return list
		}
	}
	return append(list, v)
}

// contains reports whether s is in list.
func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// labeledOrTaxon is labeled, but first falls back to the item's taxon name (P225, a
// language-independent scientific name) when the item has no English label: host items are
// usually taxa, e.g. Q15978631 is "Homo sapiens".
func labeledOrTaxon(v Value, taxonName string) Value {
	if v.QID != "" && (v.Label == "" || v.Label == v.QID) && taxonName != "" {
		v.Label = taxonName
		return v
	}
	return labeled(v)
}

// labeled handles items without an English label. Wikidata's label service then returns the
// bare ID (e.g. "Q15978631"), which must not be shown as if it were a name.
func labeled(v Value) Value {
	if v.QID != "" && (v.Label == "" || v.Label == v.QID) {
		v.Label = "Wikidata item " + v.QID + " (no English label)"
	}
	return v
}
