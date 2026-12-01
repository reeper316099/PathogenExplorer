// Package export turns a profile into files people keep: a JSON document (the full profile with
// provenance, plus export metadata and the licence notice) and a citation string.
package export

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/reeper316099/pathogenexplorer/internal/model"
)

// Notice travels with every export.
const Notice = "Educational reference only. Not medical advice. Data and text belong to their providers under their own licences (listed per value); Wikipedia text is CC BY-SA 4.0 and must stay attributed; MedlinePlus content: Courtesy of MedlinePlus from the National Library of Medicine."

// Meta describes the export itself.
type Meta struct {
	App        string `json:"app"`
	Version    string `json:"version"`
	ExportedAt string `json:"exportedAt"`
	Notice     string `json:"notice"`
	Citation   string `json:"citation"`
}

// Document is the JSON export.
type Document struct {
	Meta    Meta                  `json:"meta"`
	Profile model.PathogenProfile `json:"profile"`
}

// JSON renders the profile export (indented, UTF-8).
func JSON(p model.PathogenProfile, version string, now time.Time) ([]byte, error) {
	doc := Document{Meta: Meta{App: "PathogenExplorer", Version: version, ExportedAt: now.UTC().Format(time.RFC3339),
		Notice: Notice, Citation: Citation(p, version, now)}, Profile: p}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("export: encode json: %w", err)
	}
	return append(data, '\n'), nil
}

// Citation builds a plain-text citation: the organism and taxon ID, the app version and date, and
// every source with its licence and the date it was accessed (oldest fetch per source).
func Citation(p model.PathogenProfile, version string, now time.Time) string {
	type src struct{ licence, accessed string }
	sources := map[string]src{}
	for _, pr := range p.Sources {
		day := pr.FetchedAt
		if len(day) >= 10 {
			day = day[:10]
		}
		cur, ok := sources[pr.Source]
		if !ok || day < cur.accessed {
			sources[pr.Source] = src{licence: pr.License, accessed: day}
		}
	}
	names := make([]string, 0, len(sources))
	for n := range sources {
		names = append(names, n)
	}
	sort.Strings(names)
	parts := make([]string, 0, len(names))
	for _, n := range names {
		parts = append(parts, fmt.Sprintf("%s (%s; accessed %s)", n, sources[n].licence, sources[n].accessed))
	}
	return fmt.Sprintf("%s (NCBI Taxonomy ID %s). PathogenExplorer %s profile, generated %s. Sources: %s.",
		p.ScientificName.Value, p.TaxonID, version, now.UTC().Format("2006-01-02"), strings.Join(parts, "; "))
}
