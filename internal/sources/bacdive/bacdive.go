// Package bacdive reads curated bacterial morphology (Gram stain, cell shape, motility, cell
// size) from BacDive (DSMZ), CC BY 4.0, no account needed since February 2026.
//
// Join rule (never by name): NCBI's name report lists the species' type strain DSM number →
// BacDive culturecollectionno lookup → BacDive record. The record is used only if BacDive itself
// says it is the type strain AND lists the same NCBI taxon ID at species level.
//
// Only the "Morphology > cell morphology" section is parsed. BacDive also holds culture media,
// growth conditions, isolation sources and safety data; none of it is read or shown.
package bacdive

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/reeper316099/pathogenexplorer/internal/diag"
	"github.com/reeper316099/pathogenexplorer/internal/model"
	"github.com/reeper316099/pathogenexplorer/internal/netlayer"
	"github.com/reeper316099/pathogenexplorer/internal/sources"
)

// Source names.
const (
	SourceKey  = "bacdive"
	SourceName = "BacDive (DSMZ)"
	License    = "CC BY 4.0"
	base       = "https://api.bacdive.dsmz.de/v2"
)

// ccnoRE accepts only "DSM <digits>" keys produced by ncbitax.
var ccnoRE = regexp.MustCompile(`^DSM [0-9]{1,7}$`)

// CCNoURL returns the culture-collection lookup URL, or "" for a malformed key.
func CCNoURL(key string) string {
	if !ccnoRE.MatchString(key) {
		return ""
	}
	return base + "/culturecollectionno/" + url.PathEscape(key)
}

// FetchURL returns the record URL for a BacDive ID.
func FetchURL(id int64) string { return base + "/fetch/" + strconv.FormatInt(id, 10) }

// PageURL is the public strain page.
func PageURL(id int64) string { return "https://bacdive.dsmz.de/strain/" + strconv.FormatInt(id, 10) }

// Morphology is what we keep from one record.
type Morphology struct {
	BacDiveID int64
	GramStain []string
	CellShape []string
	Motility  []string
	CellSize  []string // e.g. "2.0-6.0 µm (cell length)"
	Meta      sources.Meta
}

// Client calls BacDive.
type Client struct {
	get sources.Getter
	log *diag.Logger
}

// New creates a client.
func New(g sources.Getter, log *diag.Logger) *Client { return &Client{get: g, log: log} }

// ForSpecies tries each type-strain key (at most three) and returns the first record that passes
// the join rule, or nil when none does.
func (c *Client) ForSpecies(ctx context.Context, species model.TaxonID, keys []string) (*Morphology, error) {
	for i, key := range keys {
		if i == 3 {
			break
		}
		u := CCNoURL(key)
		if u == "" {
			continue
		}
		res, err := c.get.Get(ctx, SourceKey, netlayer.Request{Method: http.MethodGet, URL: u, Header: map[string]string{"Accept": "application/json"}})
		if netlayer.KindOf(err) == netlayer.KindNotFound {
			continue
		}
		if err != nil {
			return nil, err
		}
		ids, err := ParseIDList(c.log, u, res.Body)
		if err != nil {
			return nil, err
		}
		for _, id := range ids {
			fu := FetchURL(id)
			fres, err := c.get.Get(ctx, SourceKey, netlayer.Request{Method: http.MethodGet, URL: fu, Header: map[string]string{"Accept": "application/json"}})
			if err != nil {
				return nil, err
			}
			m, err := ParseRecord(c.log, fu, fres.Body, species)
			if err != nil {
				return nil, err
			}
			if m != nil {
				m.Meta = sources.MetaOf(fu, fres)
				return m, nil
			}
		}
	}
	return nil, nil
}

// ParseIDList decodes the {"results":[4907]} list returned by searches.
func ParseIDList(log *diag.Logger, u string, body []byte) ([]int64, error) {
	var w struct {
		Results []int64 `json:"results"`
	}
	if err := sources.Decode(log, SourceKey, u, body, &w); err != nil {
		return nil, err
	}
	return w.Results, nil
}

// oneOrMany decodes a JSON value that BacDive sends either as an object or as a list of objects.
func oneOrMany(raw json.RawMessage) ([]map[string]json.RawMessage, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	if raw[0] == '[' {
		var list []map[string]json.RawMessage
		err := json.Unmarshal(raw, &list)
		return list, err
	}
	var one map[string]json.RawMessage
	err := json.Unmarshal(raw, &one)
	return []map[string]json.RawMessage{one}, err
}

// str reads a field as a string if it is one (numbers are formatted), else "".
func str(m map[string]json.RawMessage, key string) string {
	raw, ok := m[key]
	if !ok {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return strings.TrimSpace(s)
	}
	var f float64
	if json.Unmarshal(raw, &f) == nil {
		return strconv.FormatFloat(f, 'f', -1, 64)
	}
	return ""
}

// ParseRecord applies the join rule to a fetched record and extracts morphology. It returns nil
// (no error) when the record is not the type strain of the requested species.
func ParseRecord(log *diag.Logger, u string, body []byte, species model.TaxonID) (*Morphology, error) {
	var w struct {
		Results map[string]map[string]json.RawMessage `json:"results"`
	}
	if err := sources.Decode(log, SourceKey, u, body, &w); err != nil {
		return nil, err
	}
	if len(w.Results) != 1 {
		return nil, sources.Drift(log, SourceKey, u, fmt.Sprintf("expected one record, got %d", len(w.Results)))
	}
	for idStr, rec := range w.Results {
		id, err := strconv.ParseInt(idStr, 10, 64)
		if err != nil {
			return nil, sources.Drift(log, SourceKey, u, "record key is not a BacDive ID")
		}
		var general, naming, morph map[string]json.RawMessage
		for key, dst := range map[string]*map[string]json.RawMessage{"General": &general, "Name and taxonomic classification": &naming, "Morphology": &morph} {
			if raw, ok := rec[key]; ok {
				if err := json.Unmarshal(raw, dst); err != nil {
					return nil, sources.Drift(log, SourceKey, u, key+": "+err.Error())
				}
			}
		}
		if general == nil || naming == nil {
			return nil, sources.Drift(log, SourceKey, u, "record missing General or Name sections")
		}
		if !strings.EqualFold(str(naming, "type strain"), "yes") {
			return nil, nil
		}
		taxRefs, err := oneOrMany(general["NCBI tax id"])
		if err != nil {
			return nil, sources.Drift(log, SourceKey, u, "NCBI tax id: "+err.Error())
		}
		matched := false
		for _, ref := range taxRefs {
			if str(ref, "Matching level") == "species" && str(ref, "NCBI tax id") == species.String() {
				matched = true
			}
		}
		if !matched {
			return nil, nil
		}
		m := &Morphology{BacDiveID: id}
		cells, err := oneOrMany(morph["cell morphology"])
		if err != nil {
			return nil, sources.Drift(log, SourceKey, u, "cell morphology: "+err.Error())
		}
		for _, cm := range cells {
			m.GramStain = addUnique(m.GramStain, str(cm, "gram stain"))
			m.CellShape = addUnique(m.CellShape, str(cm, "cell shape"))
			m.Motility = addUnique(m.Motility, str(cm, "motility"))
			for _, k := range []string{"cell length", "cell width"} {
				if v := str(cm, k); v != "" {
					unit := str(cm, k+" unit")
					m.CellSize = addUnique(m.CellSize, strings.TrimSpace(v+" "+unit)+" ("+k+")")
				}
			}
		}
		return m, nil
	}
	return nil, nil
}

// addUnique appends v if non-empty and not already present.
func addUnique(list []string, v string) []string {
	if v == "" {
		return list
	}
	for _, x := range list {
		if x == v {
			return list
		}
	}
	return append(list, v)
}
