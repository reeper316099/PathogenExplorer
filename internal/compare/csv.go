package compare

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"sort"
	"strings"
	"time"
)

// statusWords is how statuses read in the exported file.
var statusWords = map[Status]string{
	StatusSame: "same", StatusDifferent: "different", StatusMissingA: "missing in A",
	StatusMissingB: "missing in B", StatusMissingBoth: "missing in both", StatusNotComparable: "not comparable",
}

// safeCell defuses spreadsheet formula injection: a cell starting with = + - @ (or a tab/CR)
// would be executed as a formula by Excel or Sheets, so it is prefixed with an apostrophe.
func safeCell(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

// CSV renders the comparison. The first row is metadata (app version, export time, the two
// organisms and every source used), then the table's header row, then one row per field.
func CSV(c Comparison, appVersion string, now time.Time) ([]byte, error) {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	sources := map[string]bool{}
	for _, r := range c.Rows {
		for _, s := range append(append([]string{}, r.A.Sources...), r.B.Sources...) {
			sources[s] = true
		}
	}
	srcList := make([]string, 0, len(sources))
	for s := range sources {
		srcList = append(srcList, s)
	}
	sort.Strings(srcList)
	meta := []string{
		"PathogenExplorer " + appVersion,
		"exported " + now.UTC().Format(time.RFC3339),
		fmt.Sprintf("A: %s (NCBI taxon %s)", c.A.Name, c.A.TaxonID),
		fmt.Sprintf("B: %s (NCBI taxon %s)", c.B.Name, c.B.TaxonID),
		"sources: " + strings.Join(srcList, "; "),
		"Educational reference only. Not medical advice. " + strings.Join(c.Warnings, " "),
	}
	rows := [][]string{meta, {"field", "status", "A values", "A sources", "B values", "B sources", "note"}}
	for _, r := range c.Rows {
		rows = append(rows, []string{r.Label, statusWords[r.Status], strings.Join(r.A.Values, "; "),
			strings.Join(r.A.Sources, "; "), strings.Join(r.B.Values, "; "), strings.Join(r.B.Sources, "; "), r.Note})
	}
	for _, row := range rows {
		safe := make([]string, len(row))
		for i, cell := range row {
			safe[i] = safeCell(cell)
		}
		if err := w.Write(safe); err != nil {
			return nil, fmt.Errorf("compare: write csv: %w", err)
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, fmt.Errorf("compare: flush csv: %w", err)
	}
	return buf.Bytes(), nil
}
