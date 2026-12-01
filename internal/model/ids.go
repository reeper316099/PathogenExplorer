// Package model defines the pathogen profile and the small typed building blocks it is made of.
// It has no network or disk code; everything here is plain data plus validation.
package model

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// TaxonID is NCBI's number for a taxon. It is a distinct type so it cannot be mixed up with other
// integers, and values must come from ParseTaxonID or NewTaxonID (a repo test checks that no code
// outside this package converts plain integers with TaxonID(...)). It is an int64 underneath so
// Wails can send it to TypeScript as a plain number.
type TaxonID int64

// maxTaxonID is far above NCBI's current maximum (~4 million) but rejects absurd input.
const maxTaxonID = 1_000_000_000

// ErrBadTaxonID is returned for anything that is not a positive taxon number.
var ErrBadTaxonID = errors.New("invalid NCBI taxon ID")

// ParseTaxonID accepts only decimal digits (surrounding spaces trimmed), 1 to 10 characters.
// Signs, decimals, hex and embedded spaces are rejected so the value is always safe to place
// in a URL path or a SPARQL string literal.
func ParseTaxonID(s string) (TaxonID, error) {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 10 {
		return 0, fmt.Errorf("%w: %q", ErrBadTaxonID, s)
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, fmt.Errorf("%w: %q", ErrBadTaxonID, s)
		}
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%w: %q", ErrBadTaxonID, s)
	}
	return NewTaxonID(n)
}

// NewTaxonID validates a number received from an API (1 to maxTaxonID).
func NewTaxonID(n int64) (TaxonID, error) {
	if n < 1 || n > maxTaxonID {
		return 0, fmt.Errorf("%w: %d", ErrBadTaxonID, n)
	}
	return TaxonID(n), nil
}

// String returns the decimal form used in URLs and queries.
func (t TaxonID) String() string { return strconv.FormatInt(int64(t), 10) }
