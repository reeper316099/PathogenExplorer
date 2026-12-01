package diag

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRecordAppendsJSONLinesAndRotates(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sub", "diagnostics.log")
	l := New(p)
	for range 3 {
		if err := l.Record("ncbi", "https://api.ncbi.nlm.nih.gov/x", "missing tax_id"); err != nil {
			t.Fatal(err)
		}
	}
	f, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var e Entry
		if err := json.Unmarshal(sc.Bytes(), &e); err != nil || e.Source != "ncbi" || e.Problem == "" {
			_ = f.Close()
			t.Fatalf("bad line %q: %v", sc.Text(), err)
		}
		n++
	}
	// Close before rotating: Windows cannot rename a file that is still open.
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Fatalf("lines = %d", n)
	}
	// Grow past the cap: the next write rotates the old file to .1.
	if err := os.WriteFile(p, []byte(strings.Repeat("x", maxLogBytes+1)), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := l.Record("wikidata", "u", "p"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p + ".1"); err != nil {
		t.Fatal("expected rotated file")
	}
}

func TestNilLoggerDiscards(t *testing.T) {
	var l *Logger
	if err := l.Record("a", "b", "c"); err != nil {
		t.Fatal(err)
	}
	if err := New("").Record("a", "b", "c"); err != nil {
		t.Fatal(err)
	}
}
