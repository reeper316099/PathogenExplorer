// Package library stores the user's saved organisms and their folders in a small JSON file in the
// OS config directory.
//
// Every organism the user opens is saved automatically (like a browser's history, but kept until
// the user deletes it). Favorites are a flag on a saved organism, and Recents is simply the saved
// list ordered by when each was last opened. Folders are labels: an organism can be in several
// folders or in none (then it sits at the top level), folders nest up to MaxDepth levels, and
// deleting a folder never deletes organisms unless the user explicitly asks for that.
//
// Like settings, the library never fails the app: a corrupt file is moved aside and replaced by an
// empty library, and writes are atomic (temp file + rename). Version 1 files (recents and
// favorites only) are upgraded on load.
package library

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/reeper316099/pathogenexplorer/internal/model"
)

// Limits. They keep the file small and the UI usable; none is close to normal use.
const (
	MaxRecents    = 20   // how many organisms the rail's Recents list shows
	MaxItems      = 2000 // saved organisms
	MaxFolders    = 500
	MaxDepth      = 6 // folder nesting levels
	MaxFolderName = 60
	fileVersion   = 2
)

// ErrInvalid marks a request the user (or UI) got wrong, as opposed to a disk failure.
var ErrInvalid = errors.New("invalid library request")

// invalid wraps ErrInvalid with a message the UI can show.
func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, a...))
}

// Item is one saved organism.
type Item struct {
	TaxonID       model.TaxonID `json:"taxonId"`
	Name          string        `json:"name"`
	Group         model.Group   `json:"group"`
	Rank          string        `json:"rank"`
	ViewedAt      string        `json:"viewedAt"`      // last opened (RFC 3339, UTC)
	FirstViewedAt string        `json:"firstViewedAt"` // when it was first saved
	Favorite      bool          `json:"favorite"`
	FolderIDs     []string      `json:"folderIds"`
	// Coverage at the last successful load (filled / applicable profile fields).
	Filled     int `json:"filled"`
	Applicable int `json:"applicable"`
}

// Folder is a label that can contain organisms and other folders.
type Folder struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	ParentID string `json:"parentId"` // "" = top level
}

// Data is the stored file and what the dashboard receives.
type Data struct {
	Version    int      `json:"version"`
	Items      []Item   `json:"items"`
	Folders    []Folder `json:"folders"`
	NextFolder int      `json:"nextFolder"`
}

// Library is the rail's view: Recents and Favorites, derived from Data.
type Library struct {
	Version   int    `json:"version"`
	Recents   []Item `json:"recents"`
	Favorites []Item `json:"favorites"`
}

// Store reads and writes the library file. Safe for concurrent use.
type Store struct {
	path string
	mu   sync.Mutex
	cur  Data
	now  func() time.Time
}

// DefaultPath returns <user config dir>/PathogenExplorer/library.json.
func DefaultPath() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("locate user config dir: %w", err)
	}
	return filepath.Join(base, "PathogenExplorer", "library.json"), nil
}

// empty returns a valid empty library.
func empty() Data {
	return Data{Version: fileVersion, Items: []Item{}, Folders: []Folder{}, NextFolder: 1}
}

// Open loads the library; recovered is true when a corrupt file was moved aside.
func Open(path string, now func() time.Time) (*Store, bool, error) {
	if now == nil {
		now = time.Now
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, false, fmt.Errorf("library: mkdir: %w", err)
	}
	s := &Store{path: path, cur: empty(), now: now}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("library: read: %w", err)
	}
	d, perr := parse(data)
	if perr != nil {
		if rerr := os.Rename(path, path+".corrupt"); rerr != nil {
			return nil, false, fmt.Errorf("library: move corrupt file aside: %w", rerr)
		}
		return s, true, nil
	}
	s.cur = d
	return s, false, nil
}

// v1 is the original file format (recents capped at 20, favorites).
type v1 struct {
	Version   int      `json:"version"`
	Recents   []v1Item `json:"recents"`
	Favorites []v1Item `json:"favorites"`
}

// v1Item is an item in a version 1 file.
type v1Item struct {
	TaxonID  model.TaxonID `json:"taxonId"`
	Name     string        `json:"name"`
	Group    model.Group   `json:"group"`
	Rank     string        `json:"rank"`
	ViewedAt string        `json:"viewedAt"`
}

// parse decodes strictly, upgrades version 1, and validates everything.
func parse(data []byte) (Data, error) {
	var probe struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(data, &probe); err != nil {
		return Data{}, err
	}
	var d Data
	switch probe.Version {
	case 1:
		var old v1
		if err := strictDecode(data, &old); err != nil {
			return Data{}, err
		}
		d = upgrade(old)
	case fileVersion:
		if err := strictDecode(data, &d); err != nil {
			return Data{}, err
		}
	default:
		return Data{}, fmt.Errorf("unsupported library version %d", probe.Version)
	}
	if err := validate(&d); err != nil {
		return Data{}, err
	}
	return d, nil
}

// strictDecode rejects unknown fields.
func strictDecode(data []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

// upgrade turns a version 1 file into version 2: recents (newest first) then any favorites
// not among them; all at the top level.
func upgrade(old v1) Data {
	d := empty()
	seen := map[model.TaxonID]int{}
	add := func(it v1Item, fav bool) {
		if i, ok := seen[it.TaxonID]; ok {
			d.Items[i].Favorite = d.Items[i].Favorite || fav
			return
		}
		seen[it.TaxonID] = len(d.Items)
		d.Items = append(d.Items, Item{TaxonID: it.TaxonID, Name: it.Name, Group: it.Group, Rank: it.Rank,
			ViewedAt: it.ViewedAt, FirstViewedAt: it.ViewedAt, Favorite: fav, FolderIDs: []string{}})
	}
	for _, it := range old.Recents {
		add(it, false)
	}
	for _, it := range old.Favorites {
		add(it, true)
	}
	return d
}

// folderIDPattern is the only shape of folder ID the store creates or accepts.
var folderIDPattern = regexp.MustCompile(`^f[0-9]{1,6}$`)

// validate checks every item and folder and repairs nil slices.
func validate(d *Data) error {
	if d.Items == nil {
		d.Items = []Item{}
	}
	if d.Folders == nil {
		d.Folders = []Folder{}
	}
	if len(d.Items) > MaxItems || len(d.Folders) > MaxFolders {
		return errors.New("library too large")
	}
	if d.NextFolder < 1 {
		d.NextFolder = 1
	}
	folders := map[string]Folder{}
	for _, f := range d.Folders {
		if !folderIDPattern.MatchString(f.ID) || folders[f.ID].ID != "" {
			return fmt.Errorf("invalid folder %+v", f)
		}
		if _, err := cleanName(f.Name); err != nil {
			return fmt.Errorf("invalid folder name %q", f.Name)
		}
		folders[f.ID] = f
	}
	for _, f := range d.Folders {
		if f.ParentID != "" && folders[f.ParentID].ID == "" {
			return fmt.Errorf("folder %s has a missing parent", f.ID)
		}
		if depthOf(folders, f.ID) > MaxDepth { // also catches cycles
			return fmt.Errorf("folder %s nests too deep or in a cycle", f.ID)
		}
	}
	ids := map[model.TaxonID]bool{}
	for i := range d.Items {
		it := &d.Items[i]
		if _, err := model.NewTaxonID(int64(it.TaxonID)); err != nil || it.Name == "" || ids[it.TaxonID] {
			return fmt.Errorf("invalid item %+v", *it)
		}
		ids[it.TaxonID] = true
		if it.FolderIDs == nil {
			it.FolderIDs = []string{}
		}
		for _, fid := range it.FolderIDs {
			if folders[fid].ID == "" {
				return fmt.Errorf("item %s is in a missing folder %s", it.TaxonID, fid)
			}
		}
		if it.Filled < 0 || it.Applicable < 0 || it.Filled > it.Applicable {
			return fmt.Errorf("invalid coverage on %s", it.TaxonID)
		}
	}
	return nil
}

// depthOf is 1 for a top-level folder; it returns MaxDepth+1 for a cycle or a missing link.
func depthOf(folders map[string]Folder, id string) int {
	depth := 0
	for cur := id; cur != ""; cur = folders[cur].ParentID {
		if folders[cur].ID == "" {
			return MaxDepth + 1
		}
		depth++
		if depth > MaxDepth {
			return MaxDepth + 1
		}
	}
	return depth
}

// cleanName trims a folder name and checks its length and characters.
func cleanName(name string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", invalid("A folder needs a name.")
	}
	if utf8.RuneCountInString(n) > MaxFolderName {
		return "", invalid("Folder names can be at most %d characters.", MaxFolderName)
	}
	for _, r := range n {
		if unicode.IsControl(r) {
			return "", invalid("Folder names cannot contain control characters.")
		}
	}
	return n, nil
}

// Snapshot returns a deep copy of the stored data.
func (s *Store) Snapshot() Data {
	s.mu.Lock()
	defer s.mu.Unlock()
	return clone(s.cur)
}

// clone deep-copies Data.
func clone(d Data) Data {
	out := Data{Version: d.Version, NextFolder: d.NextFolder, Items: make([]Item, len(d.Items)), Folders: append([]Folder{}, d.Folders...)}
	for i, it := range d.Items {
		it.FolderIDs = append([]string{}, it.FolderIDs...)
		out.Items[i] = it
	}
	return out
}

// Get returns the rail's view: the MaxRecents most recently opened, and the favorites. Items
// are stored most recently opened first, so no sorting by timestamp (which can tie) is needed.
func (s *Store) Get() Library {
	d := s.Snapshot()
	lib := Library{Version: 1, Recents: []Item{}, Favorites: []Item{}}
	for i, it := range d.Items {
		if i < MaxRecents {
			lib.Recents = append(lib.Recents, it)
		}
		if it.Favorite {
			lib.Favorites = append(lib.Favorites, it)
		}
	}
	return lib
}

// AddViewed saves the organism (or updates it) and marks it as just opened. Name, group, rank
// and coverage come from the freshly built profile; folders and the favorite flag are kept.
func (s *Store) AddViewed(it Item) error {
	if _, err := model.NewTaxonID(int64(it.TaxonID)); err != nil || it.Name == "" {
		return invalid("A saved organism needs a valid taxon ID and a name.")
	}
	return s.update(func(d *Data) error {
		now := s.now().UTC().Format(time.RFC3339)
		if i := indexOf(d, it.TaxonID); i >= 0 {
			x := d.Items[i]
			x.Name, x.Group, x.Rank, x.ViewedAt = it.Name, it.Group, it.Rank, now
			x.Filled, x.Applicable = it.Filled, it.Applicable
			d.Items = slices.Insert(slices.Delete(d.Items, i, i+1), 0, x) // most recent first
			return nil
		}
		if len(d.Items) >= MaxItems {
			dropOldest(d)
		}
		d.Items = slices.Insert(d.Items, 0, Item{TaxonID: it.TaxonID, Name: it.Name, Group: it.Group, Rank: it.Rank,
			ViewedAt: now, FirstViewedAt: now, FolderIDs: []string{}, Filled: it.Filled, Applicable: it.Applicable})
		return nil
	})
}

// dropOldest removes the least recently opened organism (items are newest first), preferring
// ones the user has not organized (not a favorite, in no folder).
func dropOldest(d *Data) {
	pick := len(d.Items) - 1
	for i := len(d.Items) - 1; i >= 0; i-- {
		if !d.Items[i].Favorite && len(d.Items[i].FolderIDs) == 0 {
			pick = i
			break
		}
	}
	if pick >= 0 {
		d.Items = slices.Delete(d.Items, pick, pick+1)
	}
}

// ToggleFavorite stars or unstars a saved organism and returns the new state. Only saved
// organisms can be starred, so the frontend cannot inject arbitrary names.
func (s *Store) ToggleFavorite(id model.TaxonID) (bool, error) {
	var on bool
	err := s.update(func(d *Data) error {
		i := indexOf(d, id)
		if i < 0 {
			return invalid("taxon %s has not been viewed", id)
		}
		d.Items[i].Favorite = !d.Items[i].Favorite
		on = d.Items[i].Favorite
		return nil
	})
	return on, err
}

// indexOf finds a saved organism.
func indexOf(d *Data, id model.TaxonID) int {
	for i, it := range d.Items {
		if it.TaxonID == id {
			return i
		}
	}
	return -1
}

// folderMap indexes folders by ID.
func folderMap(d *Data) map[string]Folder {
	m := make(map[string]Folder, len(d.Folders))
	for _, f := range d.Folders {
		m[f.ID] = f
	}
	return m
}

// requireFolder checks that id is "" (top level, when allowed) or an existing folder.
func requireFolder(d *Data, id string, allowTop bool) error {
	if id == "" {
		if allowTop {
			return nil
		}
		return invalid("Choose a folder.")
	}
	if !folderIDPattern.MatchString(id) || folderMap(d)[id].ID == "" {
		return invalid("That folder no longer exists.")
	}
	return nil
}

// siblingNameTaken reports whether another folder under parent already has name.
func siblingNameTaken(d *Data, parent, name, except string) bool {
	for _, f := range d.Folders {
		if f.ParentID == parent && f.ID != except && strings.EqualFold(f.Name, name) {
			return true
		}
	}
	return false
}

// CreateFolder makes a folder inside parent ("" = top level) and returns it.
func (s *Store) CreateFolder(parent, name string) (Folder, error) {
	var made Folder
	err := s.update(func(d *Data) error {
		n, err := cleanName(name)
		if err != nil {
			return err
		}
		if err := requireFolder(d, parent, true); err != nil {
			return err
		}
		if len(d.Folders) >= MaxFolders {
			return invalid("You can have at most %d folders.", MaxFolders)
		}
		if parent != "" && depthOf(folderMap(d), parent)+1 > MaxDepth {
			return invalid("Folders can be nested at most %d levels deep.", MaxDepth)
		}
		if siblingNameTaken(d, parent, n, "") {
			return invalid("A folder called %q is already here.", n)
		}
		made = Folder{ID: fmt.Sprintf("f%d", d.NextFolder), Name: n, ParentID: parent}
		d.NextFolder++
		d.Folders = append(d.Folders, made)
		return nil
	})
	return made, err
}

// RenameFolder changes a folder's name.
func (s *Store) RenameFolder(id, name string) error {
	return s.update(func(d *Data) error {
		n, err := cleanName(name)
		if err != nil {
			return err
		}
		if err := requireFolder(d, id, false); err != nil {
			return err
		}
		for i := range d.Folders {
			if d.Folders[i].ID == id {
				if siblingNameTaken(d, d.Folders[i].ParentID, n, id) {
					return invalid("A folder called %q is already here.", n)
				}
				d.Folders[i].Name = n
			}
		}
		return nil
	})
}

// subtree returns id and every folder below it.
func subtree(d *Data, id string) map[string]bool {
	in := map[string]bool{id: true}
	for changed := true; changed; {
		changed = false
		for _, f := range d.Folders {
			if !in[f.ID] && in[f.ParentID] {
				in[f.ID] = true
				changed = true
			}
		}
	}
	return in
}

// height is how many levels the subtree under id spans (1 for a folder with no subfolders).
func height(d *Data, id string) int {
	best := 1
	for _, f := range d.Folders {
		if f.ParentID == id {
			if h := 1 + height(d, f.ID); h > best {
				best = h
			}
		}
	}
	return best
}

// MoveFolder moves a folder (with everything inside) under newParent ("" = top level).
func (s *Store) MoveFolder(id, newParent string) error {
	return s.update(func(d *Data) error {
		if err := requireFolder(d, id, false); err != nil {
			return err
		}
		if err := requireFolder(d, newParent, true); err != nil {
			return err
		}
		if subtree(d, id)[newParent] {
			return invalid("A folder cannot be moved into itself.")
		}
		parentDepth := 0
		if newParent != "" {
			parentDepth = depthOf(folderMap(d), newParent)
		}
		if parentDepth+height(d, id) > MaxDepth {
			return invalid("That would nest folders more than %d levels deep.", MaxDepth)
		}
		for i := range d.Folders {
			if d.Folders[i].ID == id {
				if siblingNameTaken(d, newParent, d.Folders[i].Name, id) {
					return invalid("A folder called %q is already there.", d.Folders[i].Name)
				}
				d.Folders[i].ParentID = newParent
			}
		}
		return nil
	})
}

// DeleteFolder removes a folder.
//
//   - withContents false ("Delete folder only"): its subfolders move up one level and its
//     organisms simply leave it; nothing else is deleted.
//   - withContents true ("Delete folder and everything inside"): the folder and all its
//     subfolders are removed, and so are the saved organisms that were inside and are in no
//     folder outside it. Organisms that are also filed elsewhere are kept there.
//
// It returns the organisms that were deleted (so their cached data can be removed too).
func (s *Store) DeleteFolder(id string, withContents bool) ([]model.TaxonID, error) {
	var removed []model.TaxonID
	err := s.update(func(d *Data) error {
		if err := requireFolder(d, id, false); err != nil {
			return err
		}
		parent := folderMap(d)[id].ParentID
		gone := map[string]bool{id: true}
		if withContents {
			gone = subtree(d, id)
		}
		folders := d.Folders[:0:0]
		var movedUp []string
		for _, f := range d.Folders {
			if gone[f.ID] {
				continue
			}
			if f.ParentID == id { // only reachable when !withContents
				f.ParentID = parent
				movedUp = append(movedUp, f.ID)
			}
			folders = append(folders, f)
		}
		d.Folders = folders
		// A subfolder moving up may meet a sibling with the same name: number it.
		for _, mid := range movedUp {
			for i := range d.Folders {
				f := &d.Folders[i]
				if f.ID == mid && siblingNameTaken(d, f.ParentID, f.Name, f.ID) {
					f.Name = uniqueName(d, f.ParentID, f.Name, f.ID)
				}
			}
		}
		items := d.Items[:0:0]
		for _, it := range d.Items {
			wasInside := false
			kept := []string{}
			for _, fid := range it.FolderIDs {
				if gone[fid] {
					wasInside = true
				} else {
					kept = append(kept, fid)
				}
			}
			it.FolderIDs = kept
			if withContents && wasInside && len(kept) == 0 {
				removed = append(removed, it.TaxonID)
				continue
			}
			items = append(items, it)
		}
		d.Items = items
		return nil
	})
	return removed, err
}

// uniqueName appends " (2)", " (3)", … until name is free among parent's children.
func uniqueName(d *Data, parent, name, except string) string {
	base := name
	for n := 2; ; n++ {
		suffix := fmt.Sprintf(" (%d)", n)
		cand := base
		if utf8.RuneCountInString(base)+len(suffix) > MaxFolderName {
			cand = string([]rune(base)[:MaxFolderName-len(suffix)])
		}
		cand += suffix
		if !siblingNameTaken(d, parent, cand, except) {
			return cand
		}
	}
}

// SetItemFolders puts a saved organism in exactly the given folders ([] = top level only).
func (s *Store) SetItemFolders(id model.TaxonID, folderIDs []string) error {
	return s.update(func(d *Data) error {
		i := indexOf(d, id)
		if i < 0 {
			return invalid("That organism is not saved.")
		}
		if len(folderIDs) > MaxFolders {
			return invalid("Too many folders.")
		}
		seen := map[string]bool{}
		list := []string{}
		for _, fid := range folderIDs {
			if err := requireFolder(d, fid, false); err != nil {
				return err
			}
			if !seen[fid] {
				seen[fid] = true
				list = append(list, fid)
			}
		}
		sort.Strings(list)
		d.Items[i].FolderIDs = list
		return nil
	})
}

// MoveItem takes a saved organism out of folder from ("" = it was shown at the top level) and
// puts it into folder to ("" = top level). Other folder memberships are kept.
func (s *Store) MoveItem(id model.TaxonID, from, to string) error {
	return s.update(func(d *Data) error {
		i := indexOf(d, id)
		if i < 0 {
			return invalid("That organism is not saved.")
		}
		if err := requireFolder(d, from, true); err != nil {
			return err
		}
		if err := requireFolder(d, to, true); err != nil {
			return err
		}
		list := []string{}
		for _, fid := range d.Items[i].FolderIDs {
			if fid != from {
				list = append(list, fid)
			}
		}
		if to != "" && !slices.Contains(list, to) {
			list = append(list, to)
		}
		sort.Strings(list)
		d.Items[i].FolderIDs = list
		return nil
	})
}

// DeleteItems removes saved organisms. Unknown IDs are an error (nothing is changed).
func (s *Store) DeleteItems(ids []model.TaxonID) error {
	return s.update(func(d *Data) error {
		drop := map[model.TaxonID]bool{}
		for _, id := range ids {
			if indexOf(d, id) < 0 {
				return invalid("Organism %s is not saved.", id)
			}
			drop[id] = true
		}
		d.Items = slices.DeleteFunc(d.Items, func(it Item) bool { return drop[it.TaxonID] })
		return nil
	})
}

// update applies f to a copy and, if it succeeds, writes the file atomically.
func (s *Store) update(f func(*Data) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := clone(s.cur)
	if err := f(&next); err != nil {
		return err
	}
	if err := validate(&next); err != nil {
		return fmt.Errorf("library: refusing to save an invalid library: %w", err)
	}
	data, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return fmt.Errorf("library: encode: %w", err)
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("library: write: %w", err)
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return fmt.Errorf("library: rename: %w", err)
	}
	s.cur = next
	return nil
}
