package cache

// Tags record which saved organisms used each cached response, so the dashboard can show how
// much space one organism takes, whether its data is out of date, and delete it without touching
// data another organism still needs. A response used by several organisms (for example a
// MedlinePlus page for a disease two organisms cause) carries several tags and is "shared".
//
// Tags live in one small JSON file next to the entries (tags.json), written atomically. It is
// only an index: if it is missing or corrupt the cache still works, sizes simply start at zero.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"
)

const tagsFile = "tags.json"

// maxTagLen bounds a tag; tags are taxon IDs in this app.
const maxTagLen = 40

// TagUsage is what one tag (one organism) accounts for in the cache.
type TagUsage struct {
	Entries int   `json:"entries"`
	Bytes   int64 `json:"bytes"`
	// SharedBytes is the part of Bytes in entries that other tags use too; deleting this tag
	// keeps those entries.
	SharedBytes int64 `json:"sharedBytes"`
	// OldestStoredAt is when the oldest of its entries was downloaded (zero if none).
	OldestStoredAt time.Time `json:"oldestStoredAt"`
	// Stale is true when at least one entry is past its source's freshness period.
	Stale bool `json:"stale"`
}

// tagFile is the on-disk format.
type tagFile struct {
	Version int                 `json:"v"`
	Tags    map[string][]string `json:"tags"` // entry key -> tags
}

// validTag accepts short tags made of letters, digits, '-' and ':'.
func validTag(tag string) bool {
	if tag == "" || len(tag) > maxTagLen {
		return false
	}
	for _, r := range tag {
		ok := (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || r == '-' || r == ':'
		if !ok {
			return false
		}
	}
	return true
}

// loadTagsLocked reads tags.json, keeping only keys present in the index.
func (c *Cache) loadTagsLocked() {
	c.tags = map[string]map[string]struct{}{}
	data, err := os.ReadFile(filepath.Join(c.dir, tagsFile))
	if err != nil {
		return
	}
	var tf tagFile
	if json.Unmarshal(data, &tf) != nil || tf.Version != 1 {
		return
	}
	for key, tags := range tf.Tags {
		if _, ok := c.index[key]; !ok {
			continue
		}
		for _, t := range tags {
			if validTag(t) {
				c.addTagLocked(key, t)
			}
		}
	}
}

// addTagLocked adds tag to key in memory and reports whether it was new.
func (c *Cache) addTagLocked(key, tag string) bool {
	set := c.tags[key]
	if set == nil {
		set = map[string]struct{}{}
		c.tags[key] = set
	}
	if _, ok := set[tag]; ok {
		return false
	}
	set[tag] = struct{}{}
	return true
}

// saveTagsLocked writes tags.json atomically.
func (c *Cache) saveTagsLocked() error {
	tf := tagFile{Version: 1, Tags: map[string][]string{}}
	for key, set := range c.tags {
		if len(set) == 0 {
			continue
		}
		list := make([]string, 0, len(set))
		for t := range set {
			list = append(list, t)
		}
		sort.Strings(list)
		tf.Tags[key] = list
	}
	data, err := json.Marshal(tf)
	if err != nil {
		return fmt.Errorf("cache: encode tags: %w", err)
	}
	tmp, err := os.CreateTemp(c.dir, "tags-*.tmp")
	if err != nil {
		return fmt.Errorf("cache: create tags temp: %w", err)
	}
	name := tmp.Name()
	_, werr := tmp.Write(data)
	if cerr := tmp.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		return errors.Join(fmt.Errorf("cache: write tags: %w", werr), removeIfExists(name))
	}
	if err := os.Rename(name, filepath.Join(c.dir, tagsFile)); err != nil {
		return errors.Join(fmt.Errorf("cache: rename tags: %w", err), removeIfExists(name))
	}
	return nil
}

// Tag marks the entry for key as used by tag. Unknown keys are ignored (the entry may have been
// evicted in the meantime). The file is rewritten only when the tag is new.
func (c *Cache) Tag(key, tag string) error {
	if !validKey(key) || !validTag(tag) {
		return fmt.Errorf("cache: invalid key or tag %q", tag)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.index[key]; !ok {
		return nil
	}
	if !c.addTagLocked(key, tag) {
		return nil
	}
	return c.saveTagsLocked()
}

// Retag moves every use of from to to (used when NCBI has merged one taxon ID into another).
func (c *Cache) Retag(from, to string) error {
	if !validTag(from) || !validTag(to) {
		return errors.New("cache: invalid tag")
	}
	if from == to {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	changed := false
	for _, set := range c.tags {
		if _, ok := set[from]; ok {
			delete(set, from)
			set[to] = struct{}{}
			changed = true
		}
	}
	if !changed {
		return nil
	}
	return c.saveTagsLocked()
}

// Usage reports, for every tag, how many entries and bytes it accounts for.
func (c *Cache) Usage() map[string]TagUsage {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	out := map[string]TagUsage{}
	for key, set := range c.tags {
		m, ok := c.index[key]
		if !ok {
			continue
		}
		for t := range set {
			u := out[t]
			u.Entries++
			u.Bytes += m.size
			if len(set) > 1 {
				u.SharedBytes += m.size
			}
			if !m.storedAt.IsZero() && (u.OldestStoredAt.IsZero() || m.storedAt.Before(u.OldestStoredAt)) {
				u.OldestStoredAt = m.storedAt
			}
			if !m.expiresAt.IsZero() && !now.Before(m.expiresAt) {
				u.Stale = true
			}
			out[t] = u
		}
	}
	return out
}

// DeleteTag removes tag everywhere and deletes the entries that no other tag uses. It returns
// how many entries were deleted. Entries shared with other tags are kept.
func (c *Cache) DeleteTag(tag string) (int, error) {
	if !validTag(tag) {
		return 0, errors.New("cache: invalid tag")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	var errs []error
	deleted := 0
	changed := false
	keys := make([]string, 0, len(c.tags))
	for key := range c.tags {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		set := c.tags[key]
		if _, ok := set[tag]; !ok {
			continue
		}
		changed = true
		delete(set, tag)
		if len(set) > 0 {
			continue
		}
		delete(c.tags, key)
		m, ok := c.index[key]
		if !ok {
			continue
		}
		if err := removeIfExists(c.path(key)); err != nil {
			errs = append(errs, err)
			continue
		}
		c.total -= m.size
		delete(c.index, key)
		deleted++
	}
	if changed {
		if err := c.saveTagsLocked(); err != nil {
			errs = append(errs, err)
		}
	}
	return deleted, errors.Join(errs...)
}

// forgetTagsLocked drops the tags of a key that left the index. The caller saves.
func (c *Cache) forgetTagsLocked(key string) bool {
	if _, ok := c.tags[key]; !ok {
		return false
	}
	delete(c.tags, key)
	return true
}
