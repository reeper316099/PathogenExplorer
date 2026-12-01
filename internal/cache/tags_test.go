package cache

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// putTagged stores an n-byte entry for url and tags it.
func putTagged(t *testing.T, c *Cache, url string, n int, ttl time.Duration, tags ...string) string {
	t.Helper()
	k := Key("GET", url, nil)
	if err := c.Put(k, item(url, n, ttl)); err != nil {
		t.Fatal(err)
	}
	for _, tg := range tags {
		if err := c.Tag(k, tg); err != nil {
			t.Fatal(err)
		}
	}
	return k
}

func TestUsageCountsBytesSharedAndStale(t *testing.T) {
	clk := newClock()
	c, err := Open(t.TempDir(), 1<<20, clk.now)
	if err != nil {
		t.Fatal(err)
	}
	putTagged(t, c, "https://x/ecoli", 100, time.Hour, "562")
	clk.add(time.Minute)
	putTagged(t, c, "https://x/disease", 50, 48*time.Hour, "562", "1280") // shared
	putTagged(t, c, "https://x/saureus", 70, 48*time.Hour, "1280")
	putTagged(t, c, "https://x/untagged", 30, time.Hour)

	u := c.Usage()
	e, s := u["562"], u["1280"]
	if e.Entries != 2 || s.Entries != 2 {
		t.Fatalf("entries: %+v %+v", e, s)
	}
	// Sizes include the one-line header, so compare relative to the body sizes.
	if e.Bytes <= 150 || e.SharedBytes <= 50 || e.SharedBytes >= e.Bytes {
		t.Fatalf("562 usage %+v", e)
	}
	if e.SharedBytes != s.SharedBytes {
		t.Fatalf("shared bytes differ: %d vs %d", e.SharedBytes, s.SharedBytes)
	}
	if !e.OldestStoredAt.Equal(clk.now().Add(-time.Minute)) {
		t.Fatalf("oldest stored at %v", e.OldestStoredAt)
	}
	if e.Stale || s.Stale {
		t.Fatal("nothing should be stale yet")
	}
	clk.add(2 * time.Hour) // the 1-hour E. coli entry expires; S. aureus entries are 48 h
	u = c.Usage()
	if !u["562"].Stale || u["1280"].Stale {
		t.Fatalf("stale flags: %+v %+v", u["562"], u["1280"])
	}
	if _, ok := u[""]; ok {
		t.Fatal("untagged entries must not appear")
	}
}

func TestDeleteTagKeepsSharedEntries(t *testing.T) {
	c, err := Open(t.TempDir(), 1<<20, newClock().now)
	if err != nil {
		t.Fatal(err)
	}
	own := putTagged(t, c, "https://x/ecoli", 100, time.Hour, "562")
	shared := putTagged(t, c, "https://x/disease", 50, time.Hour, "562", "1280")
	other := putTagged(t, c, "https://x/saureus", 70, time.Hour, "1280")

	n, err := c.DeleteTag("562")
	if err != nil || n != 1 {
		t.Fatalf("deleted %d, err %v", n, err)
	}
	if _, ok := c.Get(own); ok {
		t.Fatal("E. coli's own entry should be gone")
	}
	for _, k := range []string{shared, other} {
		if _, ok := c.Get(k); !ok {
			t.Fatal("entries S. aureus still uses must stay")
		}
	}
	u := c.Usage()
	if _, ok := u["562"]; ok {
		t.Fatal("tag 562 should be gone")
	}
	if u["1280"].Entries != 2 || u["1280"].SharedBytes != 0 {
		t.Fatalf("1280 now owns both entries alone: %+v", u["1280"])
	}
	if c.Stats().Entries != 2 {
		t.Fatalf("stats %+v", c.Stats())
	}
}

func TestTagsPersistAndFollowEvictionAndClear(t *testing.T) {
	dir := t.TempDir()
	clk := newClock()
	c, err := Open(dir, 1<<20, clk.now)
	if err != nil {
		t.Fatal(err)
	}
	k := putTagged(t, c, "https://x/a", 100, time.Hour, "562")
	c2, err := Open(dir, 1<<20, clk.now)
	if err != nil {
		t.Fatal(err)
	}
	if c2.Usage()["562"].Entries != 1 {
		t.Fatal("tags should survive reopening")
	}

	// A tags file naming entries that no longer exist is cleaned on open.
	if err := os.Remove(filepath.Join(dir, k+fileExt)); err != nil {
		t.Fatal(err)
	}
	c3, err := Open(dir, 1<<20, clk.now)
	if err != nil {
		t.Fatal(err)
	}
	if len(c3.Usage()) != 0 {
		t.Fatal("tags of missing entries must be dropped")
	}

	// Eviction drops tags of evicted entries.
	small, err := Open(t.TempDir(), 1300, clk.now) // fits two ~600-byte entries
	if err != nil {
		t.Fatal(err)
	}
	putTagged(t, small, "https://x/1", 300, time.Hour, "1")
	clk.add(time.Second)
	putTagged(t, small, "https://x/2", 300, time.Hour, "2")
	clk.add(time.Second)
	putTagged(t, small, "https://x/3", 300, time.Hour, "3") // evicts the oldest
	if _, ok := small.Usage()["1"]; ok {
		t.Fatal("evicted entry's tag should be gone")
	}

	if err := c3.Clear(); err != nil {
		t.Fatal(err)
	}
	putTagged(t, c3, "https://x/b", 10, time.Hour, "9")
	if err := c3.Clear(); err != nil {
		t.Fatal(err)
	}
	if len(c3.Usage()) != 0 {
		t.Fatal("Clear must drop every tag")
	}
}

func TestCorruptTagsFileIsIgnored(t *testing.T) {
	dir := t.TempDir()
	c, err := Open(dir, 1<<20, nil)
	if err != nil {
		t.Fatal(err)
	}
	putTagged(t, c, "https://x/a", 10, time.Hour, "562")
	if err := os.WriteFile(filepath.Join(dir, tagsFile), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	c2, err := Open(dir, 1<<20, nil)
	if err != nil {
		t.Fatalf("a corrupt tags file must not stop the cache: %v", err)
	}
	if len(c2.Usage()) != 0 || c2.Stats().Entries != 1 {
		t.Fatal("entries kept, sizes start from zero")
	}
}

func TestRetagAndValidation(t *testing.T) {
	c, err := Open(t.TempDir(), 1<<20, nil)
	if err != nil {
		t.Fatal(err)
	}
	k := putTagged(t, c, "https://x/merged", 10, time.Hour, "469598")
	if err := c.Retag("469598", "562"); err != nil {
		t.Fatal(err)
	}
	u := c.Usage()
	if _, ok := u["469598"]; ok || u["562"].Entries != 1 {
		t.Fatalf("retag: %+v", u)
	}
	for _, bad := range []string{"", "../x", "UPPER", "with space", string(make([]byte, 41))} {
		if err := c.Tag(k, bad); err == nil {
			t.Errorf("tag %q should be rejected", bad)
		}
	}
	if err := c.Tag("nothex", "1"); err == nil {
		t.Error("bad key should be rejected")
	}
	if err := c.Tag(Key("GET", "https://x/unknown", nil), "1"); err != nil {
		t.Errorf("tagging an evicted/unknown key is a no-op, got %v", err)
	}
	if _, err := c.DeleteTag("../x"); err == nil {
		t.Error("bad tag delete should be rejected")
	}
}
