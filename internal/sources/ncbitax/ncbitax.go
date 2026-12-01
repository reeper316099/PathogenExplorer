// Package ncbitax reads NCBI Taxonomy through the NCBI Datasets v2 API: taxonomy dataset reports
// (rank, lineage, merged IDs), name reports (synonyms, common names) and name suggestions.
//
// Verified behavior (Phase 1, 2026-11-30): "not found" comes back as HTTP 200 with an errors
// array; a merged ID silently returns the new taxon (so we compare requested vs returned ID);
// a deleted ID is indistinguishable from one that never existed; rank is absent for many viruses.
package ncbitax

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/reeper316099/pathogenexplorer/internal/diag"
	"github.com/reeper316099/pathogenexplorer/internal/model"
	"github.com/reeper316099/pathogenexplorer/internal/netlayer"
	"github.com/reeper316099/pathogenexplorer/internal/sources"
)

// Source names used for caching, provenance and licensing.
const (
	SourceKey  = "ncbi"
	SourceName = "NCBI Taxonomy (via NCBI Datasets)"
	License    = "NCBI places no restrictions on use; courtesy of the U.S. National Library of Medicine"
	base       = "https://api.ncbi.nlm.nih.gov/datasets/v2"
)

// DatasetReportURL is the taxonomy report for an ID or a name.
func DatasetReportURL(idOrName string) string {
	return base + "/taxonomy/taxon/" + url.PathEscape(idOrName) + "/dataset_report"
}

// NameReportURL is the name report (synonyms, common names) for an ID.
func NameReportURL(id model.TaxonID) string {
	return base + "/taxonomy/taxon/" + id.String() + "/name_report"
}

// SuggestURL is the prefix-suggestion endpoint.
func SuggestURL(prefix string) string {
	return base + "/taxonomy/taxon_suggest/" + url.PathEscape(prefix)
}

// PageURL is the NCBI Taxonomy browser page a person can open to check a value.
func PageURL(id model.TaxonID) string {
	return "https://www.ncbi.nlm.nih.gov/Taxonomy/Browser/wwwtax.cgi?id=" + id.String()
}

// ---- wire types (only the fields we use; unknown fields are ignored) ----

type wireName struct {
	Name      string `json:"name"`
	Authority string `json:"authority"`
}

type wireRankNode struct {
	Name string          `json:"name"`
	ID   sources.FlexInt `json:"id"`
}

type wireCount struct {
	Type  string `json:"type"`
	Count int64  `json:"count"`
}

type wireTaxonomy struct {
	TaxID             sources.FlexInt         `json:"tax_id"`
	Rank              string                  `json:"rank"`
	CurrentName       wireName                `json:"current_scientific_name"`
	GroupName         string                  `json:"group_name"`
	CuratorCommonName string                  `json:"curator_common_name"`
	Classification    map[string]wireRankNode `json:"classification"`
	Parents           []sources.FlexInt       `json:"parents"`
	SecondaryTaxIDs   []sources.FlexInt       `json:"secondary_tax_ids"`
	Counts            []wireCount             `json:"counts"`
	GenomicMoltype    string                  `json:"genomic_moltype"`
}

type wireError struct {
	Reason             string   `json:"reason"`
	InvalidIdentifiers []string `json:"invalid_identifiers"`
}

type wireReport struct {
	Query    []string      `json:"query"`
	Taxonomy *wireTaxonomy `json:"taxonomy"`
	Errors   []wireError   `json:"errors"`
}

type wireDatasetReport struct {
	Reports []wireReport `json:"reports"`
}

// ---- parsed types ----

// Taxon is one parsed taxonomy record.
type Taxon struct {
	ID             model.TaxonID
	Rank           string // lower-case NCBI rank, or "no rank"
	Name           string
	Authority      string
	GroupName      string // NCBI's informal group, e.g. "enterobacteria"
	CuratorCommon  string
	Lineage        []model.LineageNode // root to this taxon, major ranks only
	ParentIDs      []model.TaxonID
	SecondaryIDs   []model.TaxonID // IDs that were merged into this one
	AssemblyCount  *int64
	MolType        string
	Classification map[string]model.LineageNode
}

// Status says what a lookup by ID found.
type Status string

// Lookup outcomes.
const (
	StatusFound    Status = "found"
	StatusMerged   Status = "merged"   // requested ID now belongs to another taxon
	StatusNotFound Status = "notFound" // deleted or never assigned: NCBI does not say which
)

// LookupResult is the outcome of ByID.
type LookupResult struct {
	Requested model.TaxonID
	Status    Status
	Taxon     *Taxon
	Meta      sources.Meta
}

// Client calls the taxonomy endpoints.
type Client struct {
	get sources.Getter
	log *diag.Logger
}

// New creates a client.
func New(g sources.Getter, log *diag.Logger) *Client { return &Client{get: g, log: log} }

// ByID looks up one taxon ID and reports merges and missing IDs explicitly.
func (c *Client) ByID(ctx context.Context, id model.TaxonID) (LookupResult, error) {
	u := DatasetReportURL(id.String())
	res, err := c.get.Get(ctx, SourceKey, netlayer.Request{Method: http.MethodGet, URL: u, Header: map[string]string{"Accept": "application/json"}})
	if err != nil {
		return LookupResult{}, err
	}
	meta := sources.MetaOf(u, res)
	taxa, missing, err := ParseDatasetReport(c.log, u, res.Body)
	if err != nil {
		return LookupResult{}, err
	}
	out := LookupResult{Requested: id, Meta: meta}
	switch {
	case len(taxa) == 0 && missing:
		out.Status = StatusNotFound
	case len(taxa) == 1:
		t := taxa[0]
		out.Taxon = &t
		out.Status = StatusFound
		if t.ID != id {
			out.Status = StatusMerged
		}
	default:
		return LookupResult{}, sources.Drift(c.log, SourceKey, u, fmt.Sprintf("expected 1 report for an ID, got %d", len(taxa)))
	}
	return out, nil
}

// ByName looks up an exact scientific name or synonym. NCBI does not accept common names here.
// An empty slice (no error) means NCBI does not recognize the name.
func (c *Client) ByName(ctx context.Context, name string) ([]Taxon, sources.Meta, error) {
	name, err := CleanQuery(name)
	if err != nil {
		return nil, sources.Meta{}, err
	}
	u := DatasetReportURL(name)
	res, err := c.get.Get(ctx, SourceKey, netlayer.Request{Method: http.MethodGet, URL: u, Header: map[string]string{"Accept": "application/json"}})
	if err != nil {
		return nil, sources.Meta{}, err
	}
	taxa, _, err := ParseDatasetReport(c.log, u, res.Body)
	return taxa, sources.MetaOf(u, res), err
}

// CleanQuery trims a user-typed name and rejects anything that is not plain text of sane length.
// Path-escaping happens later; this only keeps garbage (control characters, 10 kB pastes) out.
func CleanQuery(s string) (string, error) {
	s = strings.Join(strings.Fields(s), " ")
	if s == "" || utf8.RuneCountInString(s) > 200 || !utf8.ValidString(s) {
		return "", fmt.Errorf("query must be 1–200 characters of text")
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return "", fmt.Errorf("query contains control characters")
		}
	}
	return s, nil
}

// ParseDatasetReport decodes a taxonomy dataset_report. missing is true when NCBI answered with
// an "not a recognized NCBI Taxonomy name" error instead of a record.
func ParseDatasetReport(log *diag.Logger, u string, body []byte) (taxa []Taxon, missing bool, err error) {
	var w wireDatasetReport
	if err := sources.Decode(log, SourceKey, u, body, &w); err != nil {
		return nil, false, err
	}
	if w.Reports == nil {
		return nil, false, sources.Drift(log, SourceKey, u, "missing reports array")
	}
	for _, r := range w.Reports {
		if len(r.Errors) > 0 {
			missing = true
			continue
		}
		if r.Taxonomy == nil {
			return nil, false, sources.Drift(log, SourceKey, u, "report without taxonomy or errors")
		}
		t, perr := convertTaxon(*r.Taxonomy)
		if perr != nil {
			return nil, false, sources.Drift(log, SourceKey, u, perr.Error())
		}
		taxa = append(taxa, t)
	}
	return taxa, missing, nil
}

// rankOrder lists the classification keys NCBI returns, from the root down.
var rankOrder = []string{"acellular_root", "domain", "realm", "kingdom", "phylum", "class", "order", "family", "genus", "species"}

// convertTaxon validates required fields and builds a Taxon.
func convertTaxon(w wireTaxonomy) (Taxon, error) {
	id, err := model.NewTaxonID(int64(w.TaxID))
	if err != nil {
		return Taxon{}, fmt.Errorf("tax_id: %w", err)
	}
	if strings.TrimSpace(w.CurrentName.Name) == "" {
		return Taxon{}, fmt.Errorf("taxon %d has no current_scientific_name.name", id)
	}
	rank := strings.ToLower(strings.TrimSpace(w.Rank))
	if rank == "" {
		rank = "no rank"
	}
	t := Taxon{ID: id, Rank: rank, Name: w.CurrentName.Name, Authority: w.CurrentName.Authority,
		GroupName: w.GroupName, CuratorCommon: w.CuratorCommonName, MolType: w.GenomicMoltype,
		Classification: map[string]model.LineageNode{}}
	for _, key := range rankOrder {
		node, ok := w.Classification[key]
		if !ok || node.Name == "" {
			continue
		}
		nid, err := model.NewTaxonID(int64(node.ID))
		if err != nil {
			return Taxon{}, fmt.Errorf("classification %s: %w", key, err)
		}
		ln := model.LineageNode{Rank: strings.ReplaceAll(key, "_", " "), Name: node.Name, TaxonID: nid}
		t.Lineage = append(t.Lineage, ln)
		t.Classification[key] = ln
	}
	for _, p := range w.Parents {
		if pid, err := model.NewTaxonID(int64(p)); err == nil {
			t.ParentIDs = append(t.ParentIDs, pid)
		}
	}
	for _, s := range w.SecondaryTaxIDs {
		if sid, err := model.NewTaxonID(int64(s)); err == nil {
			t.SecondaryIDs = append(t.SecondaryIDs, sid)
		}
	}
	sort.Slice(t.SecondaryIDs, func(i, j int) bool { return t.SecondaryIDs[i] < t.SecondaryIDs[j] })
	for _, c := range w.Counts {
		if c.Type == "COUNT_TYPE_ASSEMBLY" {
			n := c.Count
			t.AssemblyCount = &n
		}
	}
	return t, nil
}

// GroupOf assigns the app's group from NCBI's classification (rule in ALGORITHMS.md):
// Bacteria → bacteria; viruses → virus; kingdom Fungi → fungus; Metazoa in Nematoda,
// Platyhelminthes or Acanthocephala → helminth; other eukaryotes except plants and animals →
// protozoan; everything else (archaea, plants, other animals) → other.
func GroupOf(t Taxon) model.Group {
	c := t.Classification
	name := func(k string) string { return c[k].Name }
	switch {
	case name("domain") == "Bacteria":
		return model.GroupBacteria
	case name("acellular_root") == "Viruses":
		return model.GroupVirus
	case name("kingdom") == "Fungi":
		return model.GroupFungus
	case name("kingdom") == "Metazoa":
		switch name("phylum") {
		case "Nematoda", "Platyhelminthes", "Acanthocephala":
			return model.GroupHelminth
		}
		return model.GroupOther
	case name("domain") == "Eukaryota" && name("kingdom") != "Viridiplantae":
		return model.GroupProtozoan
	}
	return model.GroupOther
}

// ---- name report ----

type wireSyn struct {
	Name      string `json:"name"`
	Authority string `json:"authority"`
}

type wireNameTaxonomy struct {
	TaxID       sources.FlexInt `json:"tax_id"`
	CurrentName struct {
		Name        string    `json:"name"`
		Homotypic   []wireSyn `json:"homotypic_synonyms"`
		Heterotypic []wireSyn `json:"heterotypic_synonyms"`
		Informal    []string  `json:"informal_names"` // plain strings, unlike the synonym lists
		TypeStrains []struct {
			Name string `json:"type_strain_name"`
		} `json:"type_strains"`
	} `json:"current_scientific_name"`
	OtherCommonNames  []string `json:"other_common_names"`
	CuratorCommonName string   `json:"curator_common_name"`
	GenbankCommonName string   `json:"genbank_common_name"`
}

// NameReport holds synonyms and common names.
//
// TypeStrainKeys holds DSM culture-collection numbers ("DSM 30083") for the species' type strain.
// They are used ONLY as a join key to look up curated morphology in BacDive and are never put in
// the profile or shown: culture-collection numbers tell people where to obtain organisms.
type NameReport struct {
	ID             model.TaxonID
	Synonyms       []model.Synonym
	CommonNames    []string
	TypeStrainKeys []string
	Meta           sources.Meta
}

// Names fetches the name report for id.
func (c *Client) Names(ctx context.Context, id model.TaxonID) (NameReport, error) {
	u := NameReportURL(id)
	res, err := c.get.Get(ctx, SourceKey, netlayer.Request{Method: http.MethodGet, URL: u, Header: map[string]string{"Accept": "application/json"}})
	if err != nil {
		return NameReport{}, err
	}
	nr, err := ParseNameReport(c.log, u, res.Body)
	nr.Meta = sources.MetaOf(u, res)
	return nr, err
}

// ParseNameReport decodes a name_report and strips the quotes NCBI puts around invalid names
// (e.g. "\"Bacterium coli\""), keeping the name itself.
func ParseNameReport(log *diag.Logger, u string, body []byte) (NameReport, error) {
	var w struct {
		Reports []struct {
			Taxonomy *wireNameTaxonomy `json:"taxonomy"`
		} `json:"reports"`
	}
	if err := sources.Decode(log, SourceKey, u, body, &w); err != nil {
		return NameReport{}, err
	}
	if len(w.Reports) != 1 || w.Reports[0].Taxonomy == nil {
		return NameReport{}, sources.Drift(log, SourceKey, u, "name_report: expected exactly one taxonomy report")
	}
	t := w.Reports[0].Taxonomy
	id, err := model.NewTaxonID(int64(t.TaxID))
	if err != nil {
		return NameReport{}, sources.Drift(log, SourceKey, u, "name_report tax_id: "+err.Error())
	}
	nr := NameReport{ID: id}
	add := func(list []wireSyn, kind string) {
		for _, s := range list {
			n := strings.Trim(s.Name, `"`)
			if n != "" {
				nr.Synonyms = append(nr.Synonyms, model.Synonym{Name: n, Authority: s.Authority, Kind: kind})
			}
		}
	}
	for _, ts := range t.CurrentName.TypeStrains {
		// NCBI writes "DSM:30083"; BacDive's lookup wants "DSM 30083". Only DSM numbers are kept
		// because BacDive is the DSMZ's own database and resolves them reliably.
		if num, ok := strings.CutPrefix(ts.Name, "DSM:"); ok && num != "" && isDigits(num) {
			nr.TypeStrainKeys = append(nr.TypeStrainKeys, "DSM "+num)
		}
	}
	add(t.CurrentName.Homotypic, "homotypic")
	add(t.CurrentName.Heterotypic, "heterotypic")
	for _, n := range t.CurrentName.Informal {
		if n = strings.Trim(n, `"`); n != "" {
			nr.Synonyms = append(nr.Synonyms, model.Synonym{Name: n, Kind: "informal"})
		}
	}
	seen := map[string]bool{}
	for _, n := range append([]string{t.GenbankCommonName, t.CuratorCommonName}, t.OtherCommonNames...) {
		n = strings.TrimSpace(n)
		if n != "" && !seen[strings.ToLower(n)] {
			seen[strings.ToLower(n)] = true
			nr.CommonNames = append(nr.CommonNames, n)
		}
	}
	return nr, nil
}

// ---- suggestions ----

// Suggestion is one NCBI prefix match (any organism, not only pathogens).
type Suggestion struct {
	ID          model.TaxonID
	Name        string
	MatchedTerm string
	Rank        string
}

// Suggest asks NCBI for names starting with prefix. Results are unranked for our purpose and are
// shown in a separate "All organisms (NCBI)" group, never auto-selected.
func (c *Client) Suggest(ctx context.Context, prefix string) ([]Suggestion, sources.Meta, error) {
	prefix, err := CleanQuery(prefix)
	if err != nil {
		return nil, sources.Meta{}, err
	}
	u := SuggestURL(prefix)
	res, err := c.get.Get(ctx, SourceKey, netlayer.Request{Method: http.MethodGet, URL: u, Header: map[string]string{"Accept": "application/json"}})
	if err != nil {
		return nil, sources.Meta{}, err
	}
	s, err := ParseSuggest(c.log, u, res.Body)
	return s, sources.MetaOf(u, res), err
}

// ParseSuggest decodes taxon_suggest. An empty object (no matches) is valid.
func ParseSuggest(log *diag.Logger, u string, body []byte) ([]Suggestion, error) {
	var w struct {
		Items []struct {
			SciName     string          `json:"sci_name"`
			TaxID       sources.FlexInt `json:"tax_id"`
			MatchedTerm string          `json:"matched_term"`
			Rank        string          `json:"rank"`
		} `json:"sci_name_and_ids"`
	}
	if err := sources.Decode(log, SourceKey, u, body, &w); err != nil {
		return nil, err
	}
	out := make([]Suggestion, 0, len(w.Items))
	for _, it := range w.Items {
		id, err := model.NewTaxonID(int64(it.TaxID))
		if err != nil || it.SciName == "" {
			return nil, sources.Drift(log, SourceKey, u, "suggestion without tax_id or sci_name")
		}
		rank := strings.ToLower(it.Rank)
		if rank == "" {
			rank = "no rank"
		}
		out = append(out, Suggestion{ID: id, Name: it.SciName, MatchedTerm: it.MatchedTerm, Rank: rank})
	}
	return out, nil
}

// isDigits reports whether s is non-empty and all ASCII digits.
func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
