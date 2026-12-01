package library

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/reeper316099/pathogenexplorer/internal/model"
)

// tid returns a validated taxon ID.
func tid(t *testing.T, n int64) model.TaxonID {
	t.Helper()
	v, err := model.NewTaxonID(n)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestRecentsOrderAndCap(t *testing.T) {
	s, _, err := Open(filepath.Join(t.TempDir(), "library.json"), func() time.Time { return time.Unix(0, 0) })
	if err != nil {
		t.Fatal(err)
	}
	for i := int64(1); i <= MaxRecents+5; i++ {
		if err := s.AddRecent(Item{TaxonID: tid(t, i), Name: "n"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.AddRecent(Item{TaxonID: tid(t, 10), Name: "again"}); err != nil {
		t.Fatal(err)
	}
	l := s.Get()
	if len(l.Recents) != MaxRecents || l.Recents[0].TaxonID != 10 || l.Recents[0].Name != "again" {
		t.Fatalf("recents = %+v", l.Recents[:3])
	}
	for i, r := range l.Recents {
		for _, x := range l.Recents[i+1:] {
			if x.TaxonID == r.TaxonID {
				t.Fatal("duplicate in recents")
			}
		}
	}
}

func TestToggleFavoriteRequiresViewedOrganism(t *testing.T) {
	p := filepath.Join(t.TempDir(), "library.json")
	s, _, err := Open(p, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ToggleFavorite(tid(t, 562)); err == nil {
		t.Fatal("favoriting an unseen organism must fail")
	}
	if err := s.AddRecent(Item{TaxonID: tid(t, 562), Name: "Escherichia coli", Group: model.GroupBacteria}); err != nil {
		t.Fatal(err)
	}
	on, err := s.ToggleFavorite(tid(t, 562))
	if err != nil || !on {
		t.Fatalf("toggle on: %v %v", on, err)
	}
	s2, _, err := Open(p, nil)
	if err != nil || len(s2.Get().Favorites) != 1 {
		t.Fatalf("favorite not persisted: %v %+v", err, s2.Get())
	}
	off, err := s2.ToggleFavorite(tid(t, 562))
	if err != nil || off || len(s2.Get().Favorites) != 0 {
		t.Fatalf("toggle off: %v %v", off, err)
	}
}

func TestCorruptLibraryIsRecovered(t *testing.T) {
	for name, content := range map[string]string{
		"garbage":       "{{",
		"bad id":        `{"version":1,"recents":[{"taxonId":-1,"name":"x","group":"","rank":"","viewedAt":""}],"favorites":[]}`,
		"unknown field": `{"version":1,"recents":[],"favorites":[],"x":1}`,
	} {
		t.Run(name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "library.json")
			if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			s, recovered, err := Open(p, nil)
			if err != nil || !recovered || len(s.Get().Recents) != 0 {
				t.Fatalf("err=%v recovered=%v", err, recovered)
			}
		})
	}
}
