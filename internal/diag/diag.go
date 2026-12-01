// Package diag writes a local diagnostics log of API responses that did not have the shape we
// expect (a missing required field, a wrong type). This is how "schema drift" — a source changing
// its API — is noticed. The log stays on this computer, is size-capped, and never contains
// anything about the user; only the source, the URL and a short description of the problem.
package diag

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// maxLogBytes caps the file; when exceeded, the old file is renamed to .1 and a new one begins.
const maxLogBytes = 1 << 20

// Entry is one JSON line in the log.
type Entry struct {
	Time    time.Time `json:"time"`
	Source  string    `json:"source"`
	URL     string    `json:"url"`
	Problem string    `json:"problem"`
}

// Logger appends entries; the zero value (nil path) discards them, which tests use.
type Logger struct {
	mu   sync.Mutex
	path string
	now  func() time.Time
}

// New returns a logger writing to path (created on first write).
func New(path string) *Logger { return &Logger{path: path, now: time.Now} }

// DefaultPath returns <user config dir>/PathogenExplorer/diagnostics.log.
func DefaultPath() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("locate user config dir: %w", err)
	}
	return filepath.Join(base, "PathogenExplorer", "diagnostics.log"), nil
}

// Record appends one entry. Errors are returned so callers can count them, but a failing
// diagnostics log must never stop the app from showing data.
func (l *Logger) Record(source, url, problem string) error {
	if l == nil || l.path == "" {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(l.path), 0o700); err != nil {
		return fmt.Errorf("diag: mkdir: %w", err)
	}
	if info, err := os.Stat(l.path); err == nil && info.Size() > maxLogBytes {
		if err := os.Rename(l.path, l.path+".1"); err != nil {
			return fmt.Errorf("diag: rotate: %w", err)
		}
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("diag: stat: %w", err)
	}
	line, err := json.Marshal(Entry{Time: l.now().UTC(), Source: source, URL: url, Problem: problem})
	if err != nil {
		return fmt.Errorf("diag: encode: %w", err)
	}
	f, err := os.OpenFile(l.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("diag: open: %w", err)
	}
	_, werr := f.Write(append(line, '\n'))
	cerr := f.Close()
	return errors.Join(werr, cerr)
}
