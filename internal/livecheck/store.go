package livecheck

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/reeper316099/pathogenexplorer/internal/model"
)

// Store keeps the last result of each check, one small JSON file per organism, so the tab can
// still say "checked on …" next time. A missing or unreadable file just means "not checked".
type Store struct {
	dir string
	mu  sync.Mutex
}

// NewStore keeps results under dir.
func NewStore(dir string) *Store { return &Store{dir: dir} }

// DefaultDir returns <user config dir>/PathogenExplorer/checks.
func DefaultDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("locate user config dir: %w", err)
	}
	return filepath.Join(base, "PathogenExplorer", "checks"), nil
}

// path is safe by construction: a TaxonID is digits only.
func (s *Store) path(id model.TaxonID) string { return filepath.Join(s.dir, id.String()+".json") }

// Get returns the saved results for id by source key.
func (s *Store) Get(id model.TaxonID) map[string]Result {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.read(id)
}

// read loads a file; the caller holds the lock.
func (s *Store) read(id model.TaxonID) map[string]Result {
	out := map[string]Result{}
	data, err := os.ReadFile(s.path(id))
	if err != nil {
		return out
	}
	var m map[string]Result
	if json.Unmarshal(data, &m) != nil {
		return out
	}
	for k, r := range m {
		if Known(k) && r.Source == k {
			out[k] = r
		}
	}
	return out
}

// Put saves one result. A failed check does not replace an earlier successful one.
func (s *Store) Put(id model.TaxonID, r Result) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.read(id)
	if old, ok := m[r.Source]; ok && r.Status == StatusFailed && old.Status != StatusFailed {
		return nil
	}
	m[r.Source] = r
	data, err := json.Marshal(m)
	if err != nil {
		return fmt.Errorf("livecheck: encode: %w", err)
	}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return fmt.Errorf("livecheck: mkdir: %w", err)
	}
	tmp := s.path(id) + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("livecheck: write: %w", err)
	}
	if err := os.Rename(tmp, s.path(id)); err != nil {
		return fmt.Errorf("livecheck: rename: %w", err)
	}
	return nil
}

// Delete forgets the results for id.
func (s *Store) Delete(id model.TaxonID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.Remove(s.path(id)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("livecheck: delete: %w", err)
	}
	return nil
}
