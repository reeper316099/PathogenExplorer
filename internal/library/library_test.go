package library

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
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

// open creates a store in a temp dir with a fixed clock.
func open(t *testing.T) (*Store, string) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "library.json")
	s, _, err := Open(p, func() time.Time { return time.Unix(0, 0) })
	if err != nil {
		t.Fatal(err)
	}
	return s, p
}

// view saves an organism as opened.
func view(t *testing.T, s *Store, id int64, name string) {
	t.Helper()
	if err := s.AddViewed(Item{TaxonID: tid(t, id), Name: name, Group: model.GroupBacteria, Rank: "species", Filled: 3, Applicable: 10}); err != nil {
		t.Fatal(err)
	}
}

// mustFolder creates a folder or fails.
func mustFolder(t *testing.T, s *Store, parent, name string) string {
	t.Helper()
	f, err := s.CreateFolder(parent, name)
	if err != nil {
		t.Fatal(err)
	}
	return f.ID
}

// item finds a saved organism.
func item(t *testing.T, s *Store, id int64) Item {
	t.Helper()
	d := s.Snapshot()
	for _, it := range d.Items {
		if it.TaxonID == tid(t, id) {
			return it
		}
	}
	t.Fatalf("organism %d is not saved", id)
	return Item{}
}

// isInvalid reports whether err is a user-facing validation error.
func isInvalid(err error) bool { return errors.Is(err, ErrInvalid) }

func TestRecentsOrderAndCap(t *testing.T) {
	s, _ := open(t)
	for i := int64(1); i <= MaxRecents+5; i++ {
		view(t, s, i, "n")
	}
	view(t, s, 10, "again")
	l := s.Get()
	if len(l.Recents) != MaxRecents || l.Recents[0].TaxonID != 10 || l.Recents[0].Name != "again" {
		t.Fatalf("recents = %+v", l.Recents[:3])
	}
	if len(s.Snapshot().Items) != MaxRecents+5 {
		t.Fatal("every opened organism stays saved; only the rail's Recents list is capped")
	}
	for i, r := range l.Recents {
		for _, x := range l.Recents[i+1:] {
			if x.TaxonID == r.TaxonID {
				t.Fatal("duplicate in recents")
			}
		}
	}
}

func TestAddViewedKeepsFoldersAndFavoriteAndUpdatesCoverage(t *testing.T) {
	s, _ := open(t)
	view(t, s, 562, "Escherichia coli")
	f := mustFolder(t, s, "", "Gut")
	if err := s.SetItemFolders(tid(t, 562), []string{f}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ToggleFavorite(tid(t, 562)); err != nil {
		t.Fatal(err)
	}
	if err := s.AddViewed(Item{TaxonID: tid(t, 562), Name: "Escherichia coli", Filled: 7, Applicable: 9}); err != nil {
		t.Fatal(err)
	}
	it := item(t, s, 562)
	if !it.Favorite || !slices.Equal(it.FolderIDs, []string{f}) || it.Filled != 7 || it.Applicable != 9 || it.FirstViewedAt == "" {
		t.Fatalf("item %+v", it)
	}
	if err := s.AddViewed(Item{TaxonID: tid(t, 1), Name: ""}); !isInvalid(err) {
		t.Fatalf("nameless item must be rejected: %v", err)
	}
}

func TestToggleFavoriteRequiresViewedOrganism(t *testing.T) {
	s, p := open(t)
	if _, err := s.ToggleFavorite(tid(t, 562)); !isInvalid(err) {
		t.Fatal("favoriting an unseen organism must fail")
	}
	view(t, s, 562, "Escherichia coli")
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

func TestVersion1FileIsUpgraded(t *testing.T) {
	p := filepath.Join(t.TempDir(), "library.json")
	v1 := `{"version":1,
	  "recents":[{"taxonId":562,"name":"Escherichia coli","group":"bacteria","rank":"species","viewedAt":"2026-11-30T10:00:00Z"},
	             {"taxonId":1280,"name":"Staphylococcus aureus","group":"bacteria","rank":"species","viewedAt":"2026-11-30T09:00:00Z"}],
	  "favorites":[{"taxonId":1280,"name":"Staphylococcus aureus","group":"bacteria","rank":"species","viewedAt":"2026-11-30T09:00:00Z"},
	               {"taxonId":5833,"name":"Plasmodium falciparum","group":"protozoan","rank":"species","viewedAt":"2026-11-29T09:00:00Z"}]}`
	if err := os.WriteFile(p, []byte(v1), 0o600); err != nil {
		t.Fatal(err)
	}
	s, recovered, err := Open(p, nil)
	if err != nil || recovered {
		t.Fatalf("upgrade failed: %v recovered=%v", err, recovered)
	}
	d := s.Snapshot()
	if d.Version != 2 || len(d.Items) != 3 || d.Items[0].TaxonID != 562 {
		t.Fatalf("upgraded = %+v", d)
	}
	l := s.Get()
	if len(l.Favorites) != 2 || len(l.Recents) != 3 {
		t.Fatalf("rail view after upgrade: %+v", l)
	}
	// The upgraded library is written as version 2 on the next change.
	if _, err := s.CreateFolder("", "x"); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(p)
	if !strings.Contains(string(raw), `"version": 2`) {
		t.Fatal("file should be saved as version 2")
	}
}

func TestCorruptLibraryIsRecovered(t *testing.T) {
	for name, content := range map[string]string{
		"garbage":        "{{",
		"bad id":         `{"version":1,"recents":[{"taxonId":-1,"name":"x","group":"","rank":"","viewedAt":""}],"favorites":[]}`,
		"unknown field":  `{"version":1,"recents":[],"favorites":[],"x":1}`,
		"future version": `{"version":9}`,
		"missing folder": `{"version":2,"items":[{"taxonId":562,"name":"E","group":"","rank":"","viewedAt":"","firstViewedAt":"","favorite":false,"folderIds":["f9"],"filled":0,"applicable":0}],"folders":[],"nextFolder":1}`,
		"folder cycle":   `{"version":2,"items":[],"folders":[{"id":"f1","name":"a","parentId":"f2"},{"id":"f2","name":"b","parentId":"f1"}],"nextFolder":3}`,
		"bad folder id":  `{"version":2,"items":[],"folders":[{"id":"../x","name":"a","parentId":""}],"nextFolder":2}`,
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

func TestFolderNamesAndNesting(t *testing.T) {
	s, _ := open(t)
	for _, bad := range []string{"", "   ", strings.Repeat("x", MaxFolderName+1), "tab\there"} {
		if _, err := s.CreateFolder("", bad); !isInvalid(err) {
			t.Errorf("name %q should be rejected, got %v", bad, err)
		}
	}
	top := mustFolder(t, s, "", "  Respiratory  ")
	if f := s.Snapshot().Folders[0]; f.Name != "Respiratory" {
		t.Fatalf("name should be trimmed: %q", f.Name)
	}
	if _, err := s.CreateFolder("", "respiratory"); !isInvalid(err) {
		t.Fatal("sibling names are unique, ignoring case")
	}
	if _, err := s.CreateFolder(top, "Respiratory"); err != nil {
		t.Fatalf("the same name in a different folder is fine: %v", err)
	}
	if _, err := s.CreateFolder("f999", "x"); !isInvalid(err) {
		t.Fatal("missing parent must be rejected")
	}
	// Nest to the limit.
	parent := ""
	for i := range MaxDepth {
		parent = mustFolder(t, s, parent, "level"+string(rune('a'+i)))
	}
	if _, err := s.CreateFolder(parent, "too deep"); !isInvalid(err) {
		t.Fatalf("level %d must be rejected", MaxDepth+1)
	}
	if err := s.RenameFolder(top, "Lungs"); err != nil {
		t.Fatal(err)
	}
	if err := s.RenameFolder("f999", "x"); !isInvalid(err) {
		t.Fatal("renaming a missing folder must fail")
	}
}

func TestMoveFolderRejectsCyclesAndTooDeep(t *testing.T) {
	s, _ := open(t)
	a := mustFolder(t, s, "", "a")
	b := mustFolder(t, s, a, "b")
	c := mustFolder(t, s, b, "c")
	if err := s.MoveFolder(a, c); !isInvalid(err) {
		t.Fatal("moving a folder into its own descendant must fail")
	}
	if err := s.MoveFolder(a, a); !isInvalid(err) {
		t.Fatal("moving a folder into itself must fail")
	}
	if err := s.MoveFolder(c, ""); err != nil {
		t.Fatalf("move to top level: %v", err)
	}
	// Build a chain of depth 5 and try to put the 3-level subtree a/b under it.
	chain := ""
	for i := range 5 {
		chain = mustFolder(t, s, chain, "d"+string(rune('0'+i)))
	}
	if err := s.MoveFolder(a, chain); !isInvalid(err) {
		t.Fatal("5 + 2 levels exceeds the limit")
	}
	if err := s.MoveFolder(c, chain); err != nil {
		t.Fatalf("5 + 1 levels fits: %v", err)
	}
	other := mustFolder(t, s, "", "b")
	_ = other
	if err := s.MoveFolder(b, ""); !isInvalid(err) {
		t.Fatal("a same-named sibling at the destination must be rejected")
	}
}

func TestItemsInSeveralFoldersAndMove(t *testing.T) {
	s, _ := open(t)
	view(t, s, 562, "Escherichia coli")
	gut := mustFolder(t, s, "", "Gut")
	food := mustFolder(t, s, "", "Foodborne")
	if err := s.SetItemFolders(tid(t, 562), []string{gut, food, gut}); err != nil {
		t.Fatal(err)
	}
	if got := item(t, s, 562).FolderIDs; len(got) != 2 {
		t.Fatalf("duplicates should collapse: %v", got)
	}
	// Dragging out of Gut into a new folder: leaves Gut, joins the target, keeps Foodborne.
	lab := mustFolder(t, s, "", "Lab")
	if err := s.MoveItem(tid(t, 562), gut, lab); err != nil {
		t.Fatal(err)
	}
	if got := item(t, s, 562).FolderIDs; !slices.Equal(got, []string{food, lab}) {
		t.Fatalf("after move: %v", got)
	}
	// Moving from the top level adds without removing.
	if err := s.MoveItem(tid(t, 562), "", gut); err != nil {
		t.Fatal(err)
	}
	if got := item(t, s, 562).FolderIDs; len(got) != 3 {
		t.Fatalf("after add: %v", got)
	}
	if err := s.SetItemFolders(tid(t, 562), []string{}); err != nil {
		t.Fatal(err)
	}
	if len(item(t, s, 562).FolderIDs) != 0 {
		t.Fatal("empty list puts it at the top level only")
	}
	if err := s.SetItemFolders(tid(t, 562), []string{"f999"}); !isInvalid(err) {
		t.Fatal("unknown folder must be rejected")
	}
	if err := s.MoveItem(tid(t, 999), "", gut); !isInvalid(err) {
		t.Fatal("unsaved organism must be rejected")
	}
}

func TestDeleteFolderOnlyKeepsOrganismsAndLiftsSubfolders(t *testing.T) {
	s, _ := open(t)
	view(t, s, 562, "E. coli")
	resp := mustFolder(t, s, "", "Resp")
	sub := mustFolder(t, s, resp, "Viral")
	clash := mustFolder(t, s, resp, "Bacterial")
	mustFolder(t, s, "", "Bacterial") // a top-level sibling with the same name as clash
	if err := s.SetItemFolders(tid(t, 562), []string{resp}); err != nil {
		t.Fatal(err)
	}
	removed, err := s.DeleteFolder(resp, false)
	if err != nil || len(removed) != 0 {
		t.Fatalf("folder-only delete removed %v (%v)", removed, err)
	}
	d := s.Snapshot()
	names := map[string]Folder{}
	for _, f := range d.Folders {
		names[f.ID] = f
	}
	if names[sub].ParentID != "" || names[clash].ParentID != "" {
		t.Fatalf("subfolders should move up: %+v", d.Folders)
	}
	if names[clash].Name != "Bacterial (2)" {
		t.Fatalf("clashing name should be numbered, got %q", names[clash].Name)
	}
	if it := item(t, s, 562); len(it.FolderIDs) != 0 {
		t.Fatalf("organism should be at the top level now: %+v", it)
	}
}

func TestDeleteFolderWithContentsKeepsOrganismsFiledElsewhere(t *testing.T) {
	s, _ := open(t)
	view(t, s, 562, "E. coli")
	view(t, s, 1280, "S. aureus")
	view(t, s, 5833, "P. falciparum")
	view(t, s, 1773, "M. tuberculosis") // at top level, untouched
	gone := mustFolder(t, s, "", "Old")
	inner := mustFolder(t, s, gone, "Inner")
	keep := mustFolder(t, s, "", "Keep")
	_ = s.SetItemFolders(tid(t, 562), []string{gone})
	_ = s.SetItemFolders(tid(t, 1280), []string{inner})
	_ = s.SetItemFolders(tid(t, 5833), []string{inner, keep})

	removed, err := s.DeleteFolder(gone, true)
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(removed)
	if !slices.Equal(removed, []model.TaxonID{tid(t, 562), tid(t, 1280)}) {
		t.Fatalf("removed %v", removed)
	}
	d := s.Snapshot()
	if len(d.Folders) != 1 || d.Folders[0].ID != keep || len(d.Items) != 2 {
		t.Fatalf("after delete: %+v", d)
	}
	if it := item(t, s, 5833); !slices.Equal(it.FolderIDs, []string{keep}) {
		t.Fatalf("P. falciparum should stay in Keep: %+v", it)
	}
}

func TestDeleteItemsAndLimits(t *testing.T) {
	s, _ := open(t)
	view(t, s, 562, "E. coli")
	view(t, s, 1280, "S. aureus")
	if err := s.DeleteItems([]model.TaxonID{tid(t, 562), tid(t, 9)}); !isInvalid(err) {
		t.Fatal("an unknown ID must fail the whole delete")
	}
	if len(s.Snapshot().Items) != 2 {
		t.Fatal("a failed delete must change nothing")
	}
	if err := s.DeleteItems([]model.TaxonID{tid(t, 562)}); err != nil || len(s.Snapshot().Items) != 1 {
		t.Fatalf("delete: %v", err)
	}
}

func TestOldestUnorganizedIsDroppedAtTheCap(t *testing.T) {
	d := empty()
	for i := range int64(MaxItems) {
		d.Items = append(d.Items, Item{TaxonID: tid(t, i+1), Name: "n", FolderIDs: []string{}})
	}
	d.Items[MaxItems-1].Favorite = true // the oldest is a favorite: keep it
	dropOldest(&d)
	if len(d.Items) != MaxItems-1 || d.Items[len(d.Items)-1].TaxonID != tid(t, MaxItems) {
		t.Fatalf("expected the oldest non-favorite to go; last is now %v", d.Items[len(d.Items)-1].TaxonID)
	}
}
