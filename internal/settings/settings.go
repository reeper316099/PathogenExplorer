// Package settings stores the user's preferences (theme, window size and position) in a small
// JSON file in the OS config directory. Loading never fails the app: a missing file gives
// defaults, and a corrupt file is moved aside (settings.json.corrupt) and replaced by defaults.
// Saving writes a temp file and renames it, so a crash cannot leave a half-written file.
package settings

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Theme is the user's color scheme choice.
type Theme string

// Allowed themes. "system" follows the OS preference.
const (
	ThemeSystem Theme = "system"
	ThemeLight  Theme = "light"
	ThemeDark   Theme = "dark"
)

// Minimum window size from the spec.
const (
	MinWidth  = 1200
	MinHeight = 760
)

// Window is the last window geometry; Saved=false means "use defaults and center".
type Window struct {
	Saved     bool `json:"saved"`
	X         int  `json:"x"`
	Y         int  `json:"y"`
	Width     int  `json:"width"`
	Height    int  `json:"height"`
	Maximised bool `json:"maximised"`
}

// Settings is the whole file.
type Settings struct {
	Version int    `json:"version"`
	Theme   Theme  `json:"theme"`
	Window  Window `json:"window"`
}

// Defaults returns the settings used on first run or after corruption.
func Defaults() Settings {
	return Settings{Version: 1, Theme: ThemeSystem, Window: Window{Width: 1360, Height: 860}}
}

// Store loads and saves one settings file. Safe for concurrent use.
type Store struct {
	path string
	mu   sync.Mutex
	cur  Settings
}

// DefaultPath returns <user config dir>/PathogenExplorer/settings.json.
func DefaultPath() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("locate user config dir: %w", err)
	}
	return filepath.Join(base, "PathogenExplorer", "settings.json"), nil
}

// Open loads settings from path. recovered is true when a corrupt file was moved aside.
func Open(path string) (s *Store, recovered bool, err error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, false, fmt.Errorf("settings: create dir: %w", err)
	}
	st := &Store{path: path, cur: Defaults()}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return st, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("settings: read: %w", err)
	}
	loaded, perr := parse(data)
	if perr != nil {
		if rerr := os.Rename(path, path+".corrupt"); rerr != nil {
			return nil, false, fmt.Errorf("settings: move corrupt file aside: %w", rerr)
		}
		return st, true, nil
	}
	st.cur = loaded
	return st, false, nil
}

// parse decodes strictly and normalizes values so the rest of the app can trust them.
func parse(data []byte) (Settings, error) {
	var s Settings
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil {
		return Settings{}, err
	}
	if s.Version != 1 {
		return Settings{}, fmt.Errorf("unsupported settings version %d", s.Version)
	}
	switch s.Theme {
	case ThemeSystem, ThemeLight, ThemeDark:
	default:
		return Settings{}, fmt.Errorf("invalid theme %q", s.Theme)
	}
	s.Window = clampWindow(s.Window)
	return s, nil
}

// clampWindow enforces the minimum size and a sane maximum so a bad file can't create a
// 0x0 or 100000-pixel window.
func clampWindow(w Window) Window {
	const maxDim = 16384
	w.Width = min(max(w.Width, MinWidth), maxDim)
	w.Height = min(max(w.Height, MinHeight), maxDim)
	if w.X < -maxDim || w.X > maxDim || w.Y < -maxDim || w.Y > maxDim {
		w.Saved = false // position is nonsense: fall back to centering
	}
	return w
}

// Get returns a copy of the current settings.
func (s *Store) Get() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cur
}

// SetTheme validates and persists a new theme.
func (s *Store) SetTheme(t Theme) error {
	switch t {
	case ThemeSystem, ThemeLight, ThemeDark:
	default:
		return fmt.Errorf("settings: invalid theme %q", t)
	}
	return s.update(func(st *Settings) { st.Theme = t })
}

// SetWindow persists window geometry (clamped).
func (s *Store) SetWindow(w Window) error {
	w.Saved = true
	return s.update(func(st *Settings) { st.Window = clampWindow(w) })
}

// update applies f and writes the file atomically.
func (s *Store) update(f func(*Settings)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.cur
	f(&next)
	data, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return fmt.Errorf("settings: encode: %w", err)
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("settings: write: %w", err)
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return fmt.Errorf("settings: rename: %w", err)
	}
	s.cur = next
	return nil
}
