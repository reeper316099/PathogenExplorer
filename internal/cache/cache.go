// Package cache is a persistent, size-capped disk cache for API responses.
//
// Each entry is one file named after the SHA-256 of (method, URL, request body). The file starts
// with a one-line JSON header (URL, source, when it was stored, when it expires, and the SHA-256 of
// the body) followed by the raw body. On every read the body hash is re-checked, so a truncated or
// edited file is detected, deleted and treated as a miss instead of crashing the app or showing
// corrupt data. Writes go to a temp file and are renamed into place, so a crash mid-write never
// leaves a half-written entry under a real name.
//
// When the total size passes the cap, the least recently used entries are deleted first (LRU).
// "Recently used" is kept in memory and mirrored to the file's modification time, so the order
// survives restarts.
package cache

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	fileExt       = ".entry"
	headerVersion = 1
	maxHeaderLen  = 64 << 10
)

// header is the first line of every entry file.
type header struct {
	Version    int       `json:"v"`
	Key        string    `json:"key"`
	Method     string    `json:"method"`
	URL        string    `json:"url"`
	Source     string    `json:"source"`
	StoredAt   time.Time `json:"storedAt"`
	ExpiresAt  time.Time `json:"expiresAt"`
	BodySHA256 string    `json:"bodySha256"`
	BodyLen    int       `json:"bodyLen"`
}

// Item is what callers store.
type Item struct {
	Method string
	URL    string
	Source string // e.g. "ncbi"; used for per-source stats and the sources drawer
	Body   []byte
	TTL    time.Duration
}

// Entry is what callers get back. Fresh is false once the TTL has passed; stale entries are
// still returned so the app can work offline, and the UI labels them with their age.
type Entry struct {
	URL       string
	Source    string
	Body      []byte
	StoredAt  time.Time
	ExpiresAt time.Time
	Fresh     bool
}

// Stats is shown in the status bar and the Clear cache dialog.
type Stats struct {
	Entries     int   `json:"entries"`
	Bytes       int64 `json:"bytes"`
	MaxBytes    int64 `json:"maxBytes"`
	Hits        int64 `json:"hits"`
	StaleHits   int64 `json:"staleHits"`
	Misses      int64 `json:"misses"`
	Evictions   int64 `json:"evictions"`
	Corrupt     int64 `json:"corrupt"`
	TouchErrors int64 `json:"touchErrors"`
}

// meta is the in-memory index record for one file.
type meta struct {
	size       int64
	lastAccess time.Time
	storedAt   time.Time
	expiresAt  time.Time
}

// Cache is safe for concurrent use.
type Cache struct {
	dir      string
	maxBytes int64
	now      func() time.Time

	mu    sync.Mutex
	index map[string]*meta
	tags  map[string]map[string]struct{} // entry key -> tags (see tags.go)
	total int64
	stats Stats
}

// DefaultDir returns the per-user cache directory for the app (OS-specific location).
func DefaultDir() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("locate user cache dir: %w", err)
	}
	return filepath.Join(base, "PathogenExplorer", "http"), nil
}

// Key derives the cache key for a request: hex SHA-256 of method, URL and body.
func Key(method, url string, body []byte) string {
	h := sha256.New()
	// Length-prefix each part so ("a","bc") and ("ab","c") can never collide.
	for _, part := range [][]byte{[]byte(method), []byte(url), body} {
		_, _ = fmt.Fprintf(h, "%d:", len(part)) // hash.Hash.Write never returns an error
		_, _ = h.Write(part)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// Open loads (or creates) a cache in dir, discarding corrupt entries and leftover temp files.
func Open(dir string, maxBytes int64, now func() time.Time) (*Cache, error) {
	if now == nil {
		now = time.Now
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create cache dir: %w", err)
	}
	c := &Cache{dir: dir, maxBytes: maxBytes, now: now, index: map[string]*meta{}}
	des, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read cache dir: %w", err)
	}
	for _, de := range des {
		name := de.Name()
		path := filepath.Join(dir, name)
		if strings.HasSuffix(name, ".tmp") {
			if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
				return nil, fmt.Errorf("remove temp file: %w", err)
			}
			continue
		}
		if de.IsDir() || !strings.HasSuffix(name, fileExt) {
			continue
		}
		key := strings.TrimSuffix(name, fileExt)
		info, err := de.Info()
		if err != nil {
			continue // vanished between ReadDir and Info; nothing to index
		}
		h, err := readHeaderFile(path, key)
		if err != nil {
			c.stats.Corrupt++
			if rerr := os.Remove(path); rerr != nil && !errors.Is(rerr, os.ErrNotExist) {
				return nil, fmt.Errorf("remove corrupt entry: %w", rerr)
			}
			continue
		}
		c.index[key] = &meta{size: info.Size(), lastAccess: info.ModTime(), storedAt: h.StoredAt, expiresAt: h.ExpiresAt}
		c.total += info.Size()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.loadTagsLocked()
	if err := c.evictLocked(""); err != nil {
		return nil, err
	}
	return c, nil
}

// Put stores an item under key, replacing any older entry, then evicts LRU entries over the cap.
func (c *Cache) Put(key string, it Item) error {
	if !validKey(key) {
		return fmt.Errorf("cache: invalid key %q", key)
	}
	now := c.now()
	sum := sha256.Sum256(it.Body)
	h := header{Version: headerVersion, Key: key, Method: it.Method, URL: it.URL, Source: it.Source,
		StoredAt: now.UTC(), ExpiresAt: now.Add(it.TTL).UTC(), BodySHA256: hex.EncodeToString(sum[:]), BodyLen: len(it.Body)}
	line, err := json.Marshal(h)
	if err != nil {
		return fmt.Errorf("cache: encode header: %w", err)
	}
	size := int64(len(line) + 1 + len(it.Body))
	if size > c.maxBytes {
		return fmt.Errorf("cache: entry of %d bytes exceeds cache cap %d", size, c.maxBytes)
	}

	tmp, err := os.CreateTemp(c.dir, key+"-*.tmp")
	if err != nil {
		return fmt.Errorf("cache: create temp: %w", err)
	}
	tmpName := tmp.Name()
	werr := writeAll(tmp, line, it.Body)
	if cerr := tmp.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		return errors.Join(fmt.Errorf("cache: write temp: %w", werr), removeIfExists(tmpName))
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if err := os.Rename(tmpName, c.path(key)); err != nil {
		return errors.Join(fmt.Errorf("cache: rename: %w", err), removeIfExists(tmpName))
	}
	if old, ok := c.index[key]; ok {
		c.total -= old.size
	}
	c.index[key] = &meta{size: size, lastAccess: now, storedAt: h.StoredAt, expiresAt: h.ExpiresAt}
	c.total += size
	return c.evictLocked(key)
}

// Get returns the entry for key. ok is false on a miss or when the stored file was corrupt
// (corrupt files are deleted and counted). Stale entries are returned with Fresh=false.
func (c *Cache) Get(key string) (Entry, bool) {
	if !validKey(key) {
		return Entry{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	m, ok := c.index[key]
	if !ok {
		c.stats.Misses++
		return Entry{}, false
	}
	h, body, err := readEntryFile(c.path(key), key)
	if err != nil {
		c.stats.Corrupt++
		c.dropLocked(key)
		c.stats.Misses++
		return Entry{}, false
	}
	now := c.now()
	m.lastAccess = now
	if err := os.Chtimes(c.path(key), now, now); err != nil {
		// Only the LRU order after a restart is affected; count it so it is visible in stats.
		c.stats.TouchErrors++
	}
	fresh := now.Before(h.ExpiresAt)
	if fresh {
		c.stats.Hits++
	} else {
		c.stats.StaleHits++
	}
	return Entry{URL: h.URL, Source: h.Source, Body: body, StoredAt: h.StoredAt, ExpiresAt: h.ExpiresAt, Fresh: fresh}, true
}

// Clear deletes every entry (the user's "Clear cache" action).
func (c *Cache) Clear() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	var errs []error
	for key := range c.index {
		if err := removeIfExists(c.path(key)); err != nil {
			errs = append(errs, err)
			continue
		}
		c.total -= c.index[key].size
		delete(c.index, key)
		c.forgetTagsLocked(key)
	}
	if err := c.saveTagsLocked(); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// Stats returns a snapshot of counters for the UI.
func (c *Cache) Stats() Stats {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := c.stats
	s.Entries = len(c.index)
	s.Bytes = c.total
	s.MaxBytes = c.maxBytes
	return s
}

// evictLocked deletes least-recently-used entries until the total fits the cap, never evicting
// the entry named by keep (the one just written).
func (c *Cache) evictLocked(keep string) error {
	if c.total <= c.maxBytes {
		return nil
	}
	keys := make([]string, 0, len(c.index))
	for k := range c.index {
		if k != keep {
			keys = append(keys, k)
		}
	}
	// Oldest access first; ties broken by key so eviction order is deterministic.
	sort.Slice(keys, func(i, j int) bool {
		a, b := c.index[keys[i]].lastAccess, c.index[keys[j]].lastAccess
		if a.Equal(b) {
			return keys[i] < keys[j]
		}
		return a.Before(b)
	})
	var errs []error
	tagsChanged := false
	for _, k := range keys {
		if c.total <= c.maxBytes {
			break
		}
		if err := removeIfExists(c.path(k)); err != nil {
			errs = append(errs, err)
			continue
		}
		c.total -= c.index[k].size
		delete(c.index, k)
		c.stats.Evictions++
		if c.forgetTagsLocked(k) {
			tagsChanged = true
		}
	}
	if tagsChanged {
		if err := c.saveTagsLocked(); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// dropLocked removes a (corrupt) entry from disk and the index.
func (c *Cache) dropLocked(key string) {
	if m, ok := c.index[key]; ok {
		c.total -= m.size
		delete(c.index, key)
	}
	if c.forgetTagsLocked(key) {
		if err := c.saveTagsLocked(); err != nil {
			c.stats.TouchErrors++
		}
	}
	if err := removeIfExists(c.path(key)); err != nil {
		// The index no longer references the file, so it is harmless; Open() retries removal.
		c.stats.TouchErrors++
	}
}

// path is the on-disk file for a key.
func (c *Cache) path(key string) string { return filepath.Join(c.dir, key+fileExt) }

// validKey accepts only 64 lowercase hex characters, so a key can never escape the cache dir.
func validKey(key string) bool {
	if len(key) != 64 {
		return false
	}
	for _, r := range key {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return false
		}
	}
	return true
}

// readHeaderFile reads and validates only the header line of an entry file.
func readHeaderFile(path, key string) (header, error) {
	f, err := os.Open(path)
	if err != nil {
		return header{}, err
	}
	defer func() { _ = f.Close() }() // read-only file; a close error cannot lose data
	h, _, err := parseHeader(bufio.NewReader(f), key)
	return h, err
}

// readEntryFile reads an entry and verifies the body's length and SHA-256 against the header.
func readEntryFile(path, key string) (header, []byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return header{}, nil, err
	}
	h, n, err := parseHeader(bufio.NewReader(bytes.NewReader(data)), key)
	if err != nil {
		return header{}, nil, err
	}
	body := data[n:]
	if len(body) != h.BodyLen {
		return header{}, nil, errors.New("cache: body length mismatch")
	}
	sum := sha256.Sum256(body)
	if hex.EncodeToString(sum[:]) != h.BodySHA256 {
		return header{}, nil, errors.New("cache: body hash mismatch")
	}
	return h, body, nil
}

// parseHeader reads the first line, decodes it strictly and checks it belongs to key.
// It returns the number of bytes consumed (header line plus newline).
func parseHeader(r *bufio.Reader, key string) (header, int, error) {
	line, err := r.ReadSlice('\n')
	if err != nil {
		return header{}, 0, fmt.Errorf("cache: read header: %w", err)
	}
	if len(line) > maxHeaderLen {
		return header{}, 0, errors.New("cache: header too long")
	}
	var h header
	dec := json.NewDecoder(bytes.NewReader(line))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&h); err != nil {
		return header{}, 0, fmt.Errorf("cache: decode header: %w", err)
	}
	if h.Version != headerVersion || h.Key != key || h.BodyLen < 0 || h.StoredAt.IsZero() {
		return header{}, 0, errors.New("cache: header fields invalid")
	}
	return h, len(line), nil
}

// writeAll writes the header line, a newline and the body.
func writeAll(w io.Writer, line, body []byte) error {
	for _, b := range [][]byte{line, {'\n'}, body} {
		if _, err := w.Write(b); err != nil {
			return err
		}
	}
	return nil
}

// removeIfExists deletes a file, treating "already gone" as success.
func removeIfExists(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
