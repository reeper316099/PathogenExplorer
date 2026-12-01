package cache

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"pgregory.net/rapid"
)

// clock is a controllable time source for TTL and LRU tests.
type clock struct {
	mu sync.Mutex
	t  time.Time
}

// now returns the current fake time.
func (c *clock) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }

// add moves fake time forward.
func (c *clock) add(d time.Duration) { c.mu.Lock(); c.t = c.t.Add(d); c.mu.Unlock() }

// newClock starts a fake clock at a fixed date.
func newClock() *clock { return &clock{t: time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)} }

// item builds a test item with a body of n bytes.
func item(url string, n int, ttl time.Duration) Item {
	return Item{Method: "GET", URL: url, Source: "ncbi", Body: bytes.Repeat([]byte("a"), n), TTL: ttl}
}

func TestPutGetFreshThenStale(t *testing.T) {
	clk := newClock()
	c, err := Open(t.TempDir(), 1<<20, clk.now)
	if err != nil {
		t.Fatal(err)
	}
	k := Key("GET", "https://x/1", nil)
	if err := c.Put(k, item("https://x/1", 10, time.Hour)); err != nil {
		t.Fatal(err)
	}
	e, ok := c.Get(k)
	if !ok || !e.Fresh || len(e.Body) != 10 || e.Source != "ncbi" {
		t.Fatalf("want fresh hit, got ok=%v %+v", ok, e)
	}
	clk.add(2 * time.Hour)
	e, ok = c.Get(k)
	if !ok || e.Fresh {
		t.Fatalf("want stale hit after TTL, got ok=%v fresh=%v", ok, e.Fresh)
	}
	s := c.Stats()
	if s.Hits != 1 || s.StaleHits != 1 || s.Entries != 1 {
		t.Fatalf("stats %+v", s)
	}
	if _, ok := c.Get(Key("GET", "https://x/missing", nil)); ok {
		t.Fatal("unexpected hit")
	}
}

func TestPersistsAcrossReopen(t *testing.T) {
	dir := t.TempDir()
	clk := newClock()
	c, err := Open(dir, 1<<20, clk.now)
	if err != nil {
		t.Fatal(err)
	}
	k := Key("POST", "https://q/sparql", []byte("SELECT 1"))
	if err := c.Put(k, item("https://q/sparql", 5, time.Hour)); err != nil {
		t.Fatal(err)
	}
	c2, err := Open(dir, 1<<20, clk.now)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := c2.Get(k); !ok {
		t.Fatal("entry lost after reopen")
	}
}

func TestCorruptEntriesAreDiscardedNotFatal(t *testing.T) {
	dir := t.TempDir()
	clk := newClock()
	c, err := Open(dir, 1<<20, clk.now)
	if err != nil {
		t.Fatal(err)
	}
	keys := []string{Key("GET", "a", nil), Key("GET", "b", nil), Key("GET", "c", nil), Key("GET", "d", nil)}
	for i, k := range keys {
		if err := c.Put(k, item(fmt.Sprint(i), 20, time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	path := func(k string) string { return filepath.Join(dir, k+fileExt) }
	// a: flip a body byte (hash mismatch). b: truncate. c: garbage header. d: left intact.
	data, err := os.ReadFile(path(keys[0]))
	if err != nil {
		t.Fatal(err)
	}
	data[len(data)-1] = 'Z'
	mustWrite(t, path(keys[0]), data)
	mustWrite(t, path(keys[1]), data[:10])
	mustWrite(t, path(keys[2]), []byte("not json\nbody"))

	// Corruption found on read: entry a.
	if _, ok := c.Get(keys[0]); ok {
		t.Fatal("tampered entry must be a miss")
	}
	if _, err := os.Stat(path(keys[0])); !os.IsNotExist(err) {
		t.Fatal("tampered entry file should be deleted")
	}
	// Corruption found on open: entries b and c. Also a leftover temp file.
	mustWrite(t, filepath.Join(dir, "leftover-123.tmp"), []byte("x"))
	c2, err := Open(dir, 1<<20, clk.now)
	if err != nil {
		t.Fatalf("open must survive corrupt files: %v", err)
	}
	if s := c2.Stats(); s.Corrupt != 2 || s.Entries != 1 {
		t.Fatalf("stats after reopen %+v", s)
	}
	if _, ok := c2.Get(keys[3]); !ok {
		t.Fatal("intact entry should survive")
	}
	if _, err := os.Stat(filepath.Join(dir, "leftover-123.tmp")); !os.IsNotExist(err) {
		t.Fatal("temp file should be removed on open")
	}
}

func TestLRUEvictionRespectsAccessOrder(t *testing.T) {
	clk := newClock()
	c, err := Open(t.TempDir(), 1800, clk.now) // each entry is ~470 bytes incl. its header
	if err != nil {
		t.Fatal(err)
	}
	k := func(i int) string { return Key("GET", fmt.Sprint(i), nil) }
	for i := range 3 {
		if err := c.Put(k(i), item(fmt.Sprint(i), 200, time.Hour)); err != nil {
			t.Fatal(err)
		}
		clk.add(time.Second)
	}
	if _, ok := c.Get(k(0)); !ok { // 0 becomes most recently used
		t.Fatal("miss")
	}
	clk.add(time.Second)
	// Adding a 4th ~570-byte entry must push out 1 (now the least recently used), not 0.
	if err := c.Put(k(3), item("3", 300, time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, ok := c.Get(k(1)); ok {
		t.Fatal("entry 1 should have been evicted")
	}
	for _, i := range []int{0, 3} {
		if _, ok := c.Get(k(i)); !ok {
			t.Fatalf("entry %d should remain", i)
		}
	}
	if s := c.Stats(); s.Bytes > s.MaxBytes || s.Evictions == 0 {
		t.Fatalf("stats %+v", s)
	}
}

func TestRejectsOversizeAndBadKeys(t *testing.T) {
	c, err := Open(t.TempDir(), 100, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Put(Key("GET", "big", nil), item("big", 500, time.Hour)); err == nil {
		t.Fatal("entry larger than the whole cache must be rejected")
	}
	for _, bad := range []string{"", "../../etc/passwd", strings.Repeat("g", 64), strings.Repeat("A", 64)} {
		if err := c.Put(bad, item("x", 1, time.Hour)); err == nil {
			t.Errorf("key %q should be rejected", bad)
		}
		if _, ok := c.Get(bad); ok {
			t.Errorf("key %q should never hit", bad)
		}
	}
}

func TestClear(t *testing.T) {
	c, err := Open(t.TempDir(), 1<<20, nil)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 5 {
		if err := c.Put(Key("GET", fmt.Sprint(i), nil), item(fmt.Sprint(i), 10, time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.Clear(); err != nil {
		t.Fatal(err)
	}
	if s := c.Stats(); s.Entries != 0 || s.Bytes != 0 {
		t.Fatalf("stats after clear %+v", s)
	}
}

func TestConcurrentUseIsRaceFree(t *testing.T) {
	c, err := Open(t.TempDir(), 4000, nil)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for g := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range 30 {
				k := Key("GET", fmt.Sprint(g, "-", i%7), nil)
				if err := c.Put(k, item("x", 100, time.Hour)); err != nil {
					t.Error(err)
					return
				}
				c.Get(k)
				c.Stats()
			}
		}()
	}
	wg.Wait()
	if s := c.Stats(); s.Bytes > s.MaxBytes {
		t.Fatalf("cap exceeded: %+v", s)
	}
}

// TestKeyProperties: keys are always 64 hex chars and differ when any input part differs,
// including when bytes move between the URL and the body (length prefixing prevents that).
func TestKeyProperties(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		m := rapid.SampledFrom([]string{"GET", "POST"}).Draw(rt, "m")
		u := rapid.String().Draw(rt, "u")
		b := rapid.SliceOf(rapid.Byte()).Draw(rt, "b")
		k := Key(m, u, b)
		if !validKey(k) {
			rt.Fatalf("invalid key %q", k)
		}
		if len(u) > 0 && Key(m, u[:len(u)-1], append([]byte{u[len(u)-1]}, b...)) == k {
			rt.Fatal("moving a byte from URL to body must change the key")
		}
	})
}

// mustWrite overwrites a file or fails the test.
func mustWrite(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}
