// Package fetch combines the disk cache and the network layer into the one call every data source
// uses: Get. The rule is simple and visible to the user:
//
//  1. A fresh cache entry is returned without touching the network.
//  2. Otherwise the network is asked. A 2xx answer is cached with the source's TTL and returned.
//  3. If the network fails because we are offline, timed out, rate limited or the server is
//     down, a stale cache entry (if any) is returned and marked Stale, so the UI can say
//     "Offline — showing data from 3 days ago". Without a stale entry the error is returned.
//  4. In forced offline mode the network is never touched.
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
	entry, have := f.cache.Get(key)
	if have && entry.Fresh {
		return Result{Body: entry.Body, FetchedAt: entry.StoredAt, FromCache: true}, nil
	}
	if f.offline.Load() {
		if have {
			return Result{Body: entry.Body, FetchedAt: entry.StoredAt, FromCache: true, Stale: true}, nil
		}
		return Result{}, &netlayer.Error{Kind: netlayer.KindNetworkDown, Err: errors.New("offline mode is on and nothing is cached")}
	}

	resp, err := f.net.Do(ctx, req)
	if err != nil {
		f.lastNetDown.Store(netlayer.KindOf(err) == netlayer.KindNetworkDown)
		if have && staleAllowed(netlayer.KindOf(err)) {
			return Result{Body: entry.Body, FetchedAt: entry.StoredAt, FromCache: true, Stale: true, NetErr: err}, nil
		}
		return Result{}, err
	}
	f.lastNetDown.Store(false)
	if perr := f.cache.Put(key, cache.Item{Method: req.Method, URL: req.URL, Source: source, Body: resp.Body, TTL: ttl}); perr != nil {
		// The answer is still good; failing to cache it only costs a refetch later.
		// Returning it with the error joined would force every caller to special-case this,
		// so the error is surfaced through the result instead.
		return Result{Body: resp.Body, FetchedAt: resp.FetchedAt, NetErr: perr}, nil
	}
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
