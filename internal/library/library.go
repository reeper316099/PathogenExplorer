// Package library stores the user's recently viewed organisms and favorites in a small JSON file
// in the OS config directory. Like settings, it never fails the app: a corrupt file is moved
// aside and replaced by an empty library; writes are atomic (temp file + rename).
package library

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/reeper316099/pathogenexplorer/internal/model"
)

// MaxRecents is how many recently viewed organisms are kept.
const MaxRecents = 20

// Item is one organism in recents or favorites.
type Item struct {
	TaxonID  model.TaxonID `json:"taxonId"`
	Name     string        `json:"name"`
	Group    model.Group   `json:"group"`
	Rank     string        `json:"rank"`
	ViewedAt string        `json:"viewedAt"`
}

// Library is the stored data; the frontend receives it as-is.
type Library struct {
	Version   int    `json:"version"`
	Recents   []Item `json:"recents"`
	Favorites []Item `json:"favorites"`
}

// Store reads and writes the library file. Safe for concurrent use.
type Store struct {
	path string
	mu   sync.Mutex
	cur  Library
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
func empty() Library { return Library{Version: 1, Recents: []Item{}, Favorites: []Item{}} }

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
	lib, perr := parse(data)
	if perr != nil {
		if rerr := os.Rename(path, path+".corrupt"); rerr != nil {
			return nil, false, fmt.Errorf("library: move corrupt file aside: %w", rerr)
		}
		return s, true, nil
	}
	s.cur = lib
	return s, false, nil
}

// parse decodes strictly and validates every item.
func parse(data []byte) (Library, error) {
	var l Library
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&l); err != nil {
		return Library{}, err
	}
	if l.Version != 1 {
		return Library{}, fmt.Errorf("unsupported library version %d", l.Version)
	}
	for _, list := range [][]Item{l.Recents, l.Favorites} {
		for _, it := range list {
			if _, err := model.NewTaxonID(int64(it.TaxonID)); err != nil || it.Name == "" {
				return Library{}, fmt.Errorf("invalid item %+v", it)
			}
		}
	}
	if l.Recents == nil {
		l.Recents = []Item{}
	}
	if l.Favorites == nil {
		l.Favorites = []Item{}
	}
	if len(l.Recents) > MaxRecents {
		l.Recents = l.Recents[:MaxRecents]
	}
	return l, nil
}

// Get returns a copy of the library.
func (s *Store) Get() Library {
	s.mu.Lock()
	defer s.mu.Unlock()
	return Library{Version: 1, Recents: append([]Item{}, s.cur.Recents...), Favorites: append([]Item{}, s.cur.Favorites...)}
}

// AddRecent moves (or inserts) the organism to the front of recents.
func (s *Store) AddRecent(it Item) error {
	return s.update(func(l *Library) {
		it.ViewedAt = s.now().UTC().Format(time.RFC3339)
		out := []Item{it}
		for _, x := range l.Recents {
			if x.TaxonID != it.TaxonID {
				out = append(out, x)
			}
		}
		if len(out) > MaxRecents {
			out = out[:MaxRecents]
		}
		l.Recents = out
	})
}

// ToggleFavorite adds the organism to favorites, or removes it if present. The organism must
// have been viewed (it is looked up in recents), so the frontend cannot inject arbitrary names.
// It returns whether the organism is a favorite afterwards.
func (s *Store) ToggleFavorite(id model.TaxonID) (bool, error) {
	var now bool
	var missing bool
	err := s.update(func(l *Library) {
		for i, f := range l.Favorites {
			if f.TaxonID == id {
				l.Favorites = append(l.Favorites[:i:i], l.Favorites[i+1:]...)
				now = false
				return
			}
		}
		for _, r := range l.Recents {
			if r.TaxonID == id {
				l.Favorites = append(l.Favorites, r)
				now = true
				return
			}
		}
		missing = true
	})
	if err == nil && missing {
		return false, fmt.Errorf("library: taxon %s has not been viewed", id)
	}
	return now, err
}

// update applies f and writes the file atomically.
func (s *Store) update(f func(*Library)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.cur
	next.Recents = append([]Item{}, s.cur.Recents...)
	next.Favorites = append([]Item{}, s.cur.Favorites...)
	f(&next)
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
