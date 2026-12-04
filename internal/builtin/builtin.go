// Package builtin is the data that ships inside the app: one full profile for each organism on the
// curated starting list, gathered from the live sources by tools/builddata and embedded as a
// gzipped JSON file. Opening one of these organisms makes no network request, and nothing the app
// fetches later ever changes this data; live results are shown separately (the Current data tab).
package builtin

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/reeper316099/pathogenexplorer/internal/model"
)

// FileVersion is the format of the packed file.
const FileVersion = 1

// maxUnpacked caps the decompressed size, so a bad file cannot exhaust memory.
const maxUnpacked = 64 << 20

// File is the packed dataset.
type File struct {
	Version    int                     `json:"version"`
	GatheredAt string                  `json:"gatheredAt"` // RFC 3339, UTC
	AppVersion string                  `json:"appVersion"` // version of the code that merged the data
	Profiles   []model.PathogenProfile `json:"profiles"`
}

// Pack is the loaded dataset. It is read-only and safe for concurrent use.
type Pack struct {
	gatheredAt string
	raw        map[model.TaxonID][]byte // one encoded profile each, so every caller gets its own copy
}

// Empty is a pack with no organisms (everything is then fetched live).
func Empty() *Pack { return &Pack{raw: map[model.TaxonID][]byte{}} }

// Encode writes f as gzipped JSON.
func Encode(w io.Writer, f File) error {
	zw, err := gzip.NewWriterLevel(w, gzip.BestCompression)
	if err != nil {
		return err
	}
	if err := json.NewEncoder(zw).Encode(f); err != nil {
		return fmt.Errorf("builtin: encode: %w", err)
	}
	return zw.Close()
}

// Load reads a packed file strictly and validates it.
func Load(data []byte) (*Pack, error) {
	zr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("builtin: gzip: %w", err)
	}
	plain, err := io.ReadAll(io.LimitReader(zr, maxUnpacked+1))
	if err != nil {
		return nil, fmt.Errorf("builtin: read: %w", err)
	}
	if len(plain) > maxUnpacked {
		return nil, errors.New("builtin: data too large")
	}
	var f File
	dec := json.NewDecoder(bytes.NewReader(plain))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("builtin: decode: %w", err)
	}
	if f.Version != FileVersion {
		return nil, fmt.Errorf("builtin: unsupported version %d", f.Version)
	}
	if _, err := time.Parse(time.RFC3339, f.GatheredAt); err != nil {
		return nil, fmt.Errorf("builtin: bad date: %w", err)
	}
	p := &Pack{gatheredAt: f.GatheredAt, raw: map[model.TaxonID][]byte{}}
	for _, pr := range f.Profiles {
		if _, err := model.NewTaxonID(int64(pr.TaxonID)); err != nil || pr.ScientificName.Value == "" {
			return nil, fmt.Errorf("builtin: invalid profile %d", pr.TaxonID)
		}
		if _, dup := p.raw[pr.TaxonID]; dup {
			return nil, fmt.Errorf("builtin: duplicate taxon %s", pr.TaxonID)
		}
		if len(pr.Errors) != 0 {
			return nil, fmt.Errorf("builtin: taxon %s was packed with a failed section", pr.TaxonID)
		}
		enc, err := json.Marshal(pr)
		if err != nil {
			return nil, fmt.Errorf("builtin: re-encode: %w", err)
		}
		p.raw[pr.TaxonID] = enc
	}
	return p, nil
}

// GatheredAt is when the data was collected ("" for an empty pack).
func (p *Pack) GatheredAt() string { return p.gatheredAt }

// Len is how many organisms are built in.
func (p *Pack) Len() int { return len(p.raw) }

// Has reports whether id is built in.
func (p *Pack) Has(id model.TaxonID) bool { _, ok := p.raw[id]; return ok }

// IDs lists the built-in organisms in no particular order.
func (p *Pack) IDs() []model.TaxonID {
	out := make([]model.TaxonID, 0, len(p.raw))
	for id := range p.raw {
		out = append(out, id)
	}
	return out
}

// Profile returns a fresh copy of the built-in profile for id.
func (p *Pack) Profile(id model.TaxonID) (model.PathogenProfile, bool) {
	raw, ok := p.raw[id]
	if !ok {
		return model.PathogenProfile{}, false
	}
	var pr model.PathogenProfile
	if err := json.Unmarshal(raw, &pr); err != nil {
		return model.PathogenProfile{}, false // unreachable: Load encoded it from a valid profile
	}
	return pr, true
}
