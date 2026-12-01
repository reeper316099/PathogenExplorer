// Package sources holds what every source client shares: the Getter interface (satisfied by
// fetch.Fetcher in the app and by a fixture replayer in tests), strict-but-tolerant JSON
// decoding, and helpers to turn a fetch result into provenance.
package sources

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/reeper316099/pathogenexplorer/internal/diag"
	"github.com/reeper316099/pathogenexplorer/internal/fetch"
	"github.com/reeper316099/pathogenexplorer/internal/model"
	"github.com/reeper316099/pathogenexplorer/internal/netlayer"
)

// Getter fetches one request for a named source (cache first, then network).
type Getter interface {
	Get(ctx context.Context, source string, req netlayer.Request) (fetch.Result, error)
}

// ErrSchema means a response did not have a required field or had the wrong type.
var ErrSchema = errors.New("unexpected response shape")

// Meta is the fetch information every parsed response keeps for provenance.
type Meta struct {
	URL       string
	FetchedAt time.Time
	FromCache bool
	Stale     bool
}

// MetaOf copies the provenance-relevant parts of a fetch result.
func MetaOf(url string, r fetch.Result) Meta {
	return Meta{URL: url, FetchedAt: r.FetchedAt, FromCache: r.FromCache, Stale: r.Stale}
}

// Prov builds a Provenance from Meta plus the source's fixed description.
func (m Meta) Prov(source, recordID, pageURL string, kind model.SourceKind, license string) model.Provenance {
	return model.Provenance{
		Source: source, RecordID: recordID, URL: pageURL, FetchedAt: m.FetchedAt.UTC().Format(time.RFC3339),
		Kind: kind, License: license, FromCache: m.FromCache, Stale: m.Stale,
	}
}

// Decode parses JSON into v. Unknown fields are ignored on purpose (sources add fields often);
// required fields are checked by each client's validate function after decoding. Any failure is
// written to the diagnostics log so schema drift can be spotted later.
func Decode(log *diag.Logger, source, url string, body []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(body))
	if err := dec.Decode(v); err != nil {
		return Drift(log, source, url, "decode: "+err.Error())
	}
	return nil
}

// Drift records a schema problem and returns an ErrSchema-wrapped error.
func Drift(log *diag.Logger, source, url, problem string) error {
	if lerr := log.Record(source, url, problem); lerr != nil {
		return errors.Join(fmt.Errorf("%w: %s", ErrSchema, problem), lerr)
	}
	return fmt.Errorf("%w: %s", ErrSchema, problem)
}

// FlexInt decodes a JSON number or a numeric string. NCBI sends tax_id as a number in
// dataset_report but as a string in name_report and taxon_suggest.
type FlexInt int64

// UnmarshalJSON accepts 562 or "562".
func (f *FlexInt) UnmarshalJSON(b []byte) error {
	s := string(bytes.Trim(b, `"`))
	if s == "" || s == "null" {
		*f = 0
		return nil
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return fmt.Errorf("not an integer: %s", b)
	}
	*f = FlexInt(n)
	return nil
}
