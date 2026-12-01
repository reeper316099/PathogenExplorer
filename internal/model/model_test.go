package model

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseTaxonID(t *testing.T) {
	good := map[string]TaxonID{"562": 562, " 1 ": 1, "1000000000": 1000000000}
	for in, want := range good {
		got, err := ParseTaxonID(in)
		if err != nil || got != want {
			t.Errorf("ParseTaxonID(%q) = %v, %v", in, got, err)
		}
	}
	for _, bad := range []string{"", "0", "-5", "+5", "5.0", "0x10", "12345678901", "1 2", "1000000001", "٥"} {
		if _, err := ParseTaxonID(bad); err == nil {
			t.Errorf("ParseTaxonID(%q) should fail", bad)
		}
	}
}

// TestNoUncheckedTaxonIDConversions enforces "identifiers are created only through parsing
// functions": outside this package, no code may write model.TaxonID(x).
func TestNoUncheckedTaxonIDConversions(t *testing.T) {
	root := filepath.Join("..", "..")
	fset := token.NewFileSet()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case "node_modules", "scratch", ".git", "frontend", "bin", "testdata":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.Contains(path, filepath.Join("internal", "model")) {
			return nil
		}
		f, perr := parser.ParseFile(fset, path, nil, 0)
		if perr != nil {
			return perr
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "TaxonID" {
				if x, ok := sel.X.(*ast.Ident); ok && x.Name == "model" {
					t.Errorf("%s: unchecked model.TaxonID(...) conversion; use model.ParseTaxonID/NewTaxonID", fset.Position(call.Pos()))
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestCoverageFieldsAreWellFormed(t *testing.T) {
	seen := map[string]bool{}
	for _, f := range CoverageFields {
		if f.Key == "" || f.Label == "" || f.Tab == "" || seen[f.Key] {
			t.Errorf("bad or duplicate field %+v", f)
		}
		seen[f.Key] = true
	}
	if (FieldDef{Groups: []Group{GroupVirus}}).Applies(GroupBacteria) {
		t.Error("virus-only field must not apply to bacteria")
	}
}
