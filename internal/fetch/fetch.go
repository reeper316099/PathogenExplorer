// Package fetch combines the disk cache and the network layer into the one call every data source
// uses: Get. The rule is simple and visible to the user:
//
//  1. A fresh cache entry is returned without touching the network.
//  2. Otherwise the network is asked. A 2xx answer is cached with the source's TTL and returned.
//  3. If the network fails because we are offline, timed out, rate limited or the server is
//     down, a stale cache entry (if any) is returned and marked Stale, so the UI can say
//     "Offline — showing data from 3 days ago". Without a stale entry the error is returned.
//  4. In forced offline mode the network is never touched.
//
// Two optional context values change this per call:
//   - WithTag(ctx, tag) records which saved organism used each cached response (see cache tags).
//   - WithRefresh(ctx) skips rule 1, so the network is asked even for fresh entries (the
//     dashboard's Refresh button). Rule 3 still applies: if that fails, the saved copy is kept
//     and returned as stale, never thrown away.
//
// WithTracker(ctx, t) counts what happened, so a caller can say "refreshed" or "kept the saved
// copy because the network failed".
package fetch

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	"github.com/reeper316099/pathogenexplorer/internal/cache"
	"github.com/reeper316099/pathogenexplorer/internal/netlayer"
)

// DefaultTTL is how long each source's answers count as fresh. Taxonomy and genome summaries
// change slowly; crowd-sourced Wikidata and Wikipedia text change more often.
var DefaultTTL = map[string]time.Duration{
	"ncbi":        30 * 24 * time.Hour,
	"wikidata":    7 * 24 * time.Hour,
	"wikipedia":   7 * 24 * time.Hour,
	"medlineplus": 30 * 24 * time.Hour,
	"bacdive":     90 * 24 * time.Hour,
}

// Result is a response body plus where it came from, for the "Loaded from cache 3 days ago" label.
type Result struct {
	Body      []byte
	FetchedAt time.Time
	FromCache bool
	Stale     bool
	// NetErr is the network failure that forced a stale answer (nil otherwise).
	NetErr error
}

// ctxKey is the private type for this package's context values.
type ctxKey int

const (
	tagKey ctxKey = iota
	refreshKey
	trackerKey
)

// WithTag returns a context whose fetches are tagged (in the cache) with tag.
func WithTag(ctx context.Context, tag string) context.Context {
	return context.WithValue(ctx, tagKey, tag)
}

// WithRefresh returns a context whose fetches skip fresh cache entries and ask the network.
func WithRefresh(ctx context.Context) context.Context {
	return context.WithValue(ctx, refreshKey, true)
}

// Tracker counts the outcomes of the fetches made with its context. Safe for concurrent use.
type Tracker struct {
	Network   atomic.Int64 // answered by the network
	Cached    atomic.Int64 // answered by a fresh cache entry
	KeptStale atomic.Int64 // network failed; the saved (stale) copy was returned instead
}

// WithTracker returns a context whose fetches are counted in t.
func WithTracker(ctx context.Context, t *Tracker) context.Context {
	return context.WithValue(ctx, trackerKey, t)
}

// tracker returns the context's Tracker, or a throwaway one.
func tracker(ctx context.Context) *Tracker {
	if t, ok := ctx.Value(trackerKey).(*Tracker); ok && t != nil {
		return t
	}
	return &Tracker{}
}

// tag applies the context's tag (if any) to key. Tagging only feeds the dashboard's size
// figures, so a failure is not allowed to fail the fetch.
func (f *Fetcher) tag(ctx context.Context, key string) {
	if t, ok := ctx.Value(tagKey).(string); ok && t != "" {
		_ = f.cache.Tag(key, t) // best effort: see comment above
	}
}

// Doer is the part of netlayer.Client that fetch needs; tests substitute a fake.
type Doer interface {
	Do(ctx context.Context, req netlayer.Request) (netlayer.Response, error)
}

// Fetcher is safe for concurrent use.
type Fetcher struct {
	net         Doer
	cache       *cache.Cache
	offline     atomic.Bool // user forced offline mode
	lastNetDown atomic.Bool // the most recent network attempt found no connection
}

// New returns a Fetcher over a network client and a cache.
func New(net Doer, c *cache.Cache) *Fetcher {
	return &Fetcher{net: net, cache: c}
}

// SetOffline turns forced offline mode on or off.
func (f *Fetcher) SetOffline(on bool) { f.offline.Store(on) }

// ForcedOffline reports whether the user turned offline mode on.
func (f *Fetcher) ForcedOffline() bool { return f.offline.Load() }

// Offline reports whether the app is (forced or detected) offline, for the status bar.
func (f *Fetcher) Offline() bool { return f.offline.Load() || f.lastNetDown.Load() }

// Get returns the body for req following the cache-then-network rules in the package comment.
func (f *Fetcher) Get(ctx context.Context, source string, req netlayer.Request) (Result, error) {
	ttl, ok := DefaultTTL[source]
	if !ok {
		return Result{}, errors.New("fetch: unknown source " + source)
	}
	key := cache.Key(req.Method, req.URL, req.Body)
	tr := tracker(ctx)
	refresh, _ := ctx.Value(refreshKey).(bool)
	entry, have := f.cache.Get(key)
	if have && entry.Fresh && !refresh {
		f.tag(ctx, key)
		tr.Cached.Add(1)
		return Result{Body: entry.Body, FetchedAt: entry.StoredAt, FromCache: true}, nil
	}
	if f.offline.Load() {
		if have {
			f.tag(ctx, key)
			tr.KeptStale.Add(1)
			return Result{Body: entry.Body, FetchedAt: entry.StoredAt, FromCache: true, Stale: !entry.Fresh}, nil
		}
		return Result{}, &netlayer.Error{Kind: netlayer.KindNetworkDown, Err: errors.New("offline mode is on and nothing is cached")}
	}

	resp, err := f.net.Do(ctx, req)
	if err != nil {
		f.lastNetDown.Store(netlayer.KindOf(err) == netlayer.KindNetworkDown)
		if have && staleAllowed(netlayer.KindOf(err)) {
			f.tag(ctx, key)
			tr.KeptStale.Add(1)
			return Result{Body: entry.Body, FetchedAt: entry.StoredAt, FromCache: true, Stale: !entry.Fresh, NetErr: err}, nil
		}
		return Result{}, err
	}
	f.lastNetDown.Store(false)
	tr.Network.Add(1)
	if perr := f.cache.Put(key, cache.Item{Method: req.Method, URL: req.URL, Source: source, Body: resp.Body, TTL: ttl}); perr != nil {
		// The answer is still good; failing to cache it only costs a refetch later.
		// Returning it with the error joined would force every caller to special-case this,
		// so the error is surfaced through the result instead.
		return Result{Body: resp.Body, FetchedAt: resp.FetchedAt, NetErr: perr}, nil
	}
	f.tag(ctx, key)
	return Result{Body: resp.Body, FetchedAt: resp.FetchedAt}, nil
}

// staleAllowed lists failures where showing older cached data is better than showing nothing.
func staleAllowed(k netlayer.Kind) bool {
	switch k {
	case netlayer.KindNetworkDown, netlayer.KindTimeout, netlayer.KindRateLimited, netlayer.KindServerError:
		return true
	default:
		return false
	}
}
