package fetch

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reeper316099/pathogenexplorer/internal/cache"
	"github.com/reeper316099/pathogenexplorer/internal/netlayer"
)

// fakeNet answers every request with a fixed body or a fixed error and counts calls.
type fakeNet struct {
	body  []byte
	err   error
	calls atomic.Int32
}

// Do returns the configured answer.
func (f *fakeNet) Do(_ context.Context, _ netlayer.Request) (netlayer.Response, error) {
	f.calls.Add(1)
	if f.err != nil {
		return netlayer.Response{}, f.err
	}
	return netlayer.Response{Status: 200, Body: f.body, FetchedAt: time.Now()}, nil
}

// setup returns a fetcher over a fake network and a cache with a controllable clock.
func setup(t *testing.T) (*Fetcher, *fakeNet, *time.Time) {
	t.Helper()
	now := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	c, err := cache.Open(t.TempDir(), 1<<20, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	fn := &fakeNet{body: []byte("v1")}
	return New(fn, c), fn, &now
}

var req = netlayer.Request{Method: "GET", URL: "https://api.ncbi.nlm.nih.gov/datasets/v2/taxonomy/taxon/562"}

func TestFreshCacheSkipsNetwork(t *testing.T) {
	f, fn, _ := setup(t)
	if _, err := f.Get(context.Background(), "ncbi", req); err != nil {
		t.Fatal(err)
	}
	r, err := f.Get(context.Background(), "ncbi", req)
	if err != nil || !r.FromCache || r.Stale || string(r.Body) != "v1" {
		t.Fatalf("want fresh cache hit, got %+v %v", r, err)
	}
	if fn.calls.Load() != 1 {
		t.Fatalf("network calls = %d, want 1", fn.calls.Load())
	}
}

func TestOfflineServesStaleWithLabel(t *testing.T) {
	f, fn, now := setup(t)
	if _, err := f.Get(context.Background(), "ncbi", req); err != nil {
		t.Fatal(err)
	}
	*now = now.Add(31 * 24 * time.Hour) // past the 30-day NCBI TTL
	fn.err = &netlayer.Error{Kind: netlayer.KindNetworkDown}
	r, err := f.Get(context.Background(), "ncbi", req)
	if err != nil || !r.Stale || !r.FromCache || r.NetErr == nil {
		t.Fatalf("want stale result with network error attached, got %+v %v", r, err)
	}
	if !f.Offline() {
		t.Fatal("offline should be detected for the status bar")
	}
}

func TestForcedOfflineNeverCallsNetwork(t *testing.T) {
	f, fn, _ := setup(t)
	f.SetOffline(true)
	if _, err := f.Get(context.Background(), "ncbi", req); netlayer.KindOf(err) != netlayer.KindNetworkDown {
		t.Fatalf("want network_down with empty cache, got %v", err)
	}
	if fn.calls.Load() != 0 {
		t.Fatal("forced offline must not touch the network")
	}
}

func TestNotFoundIsNotMaskedByStaleData(t *testing.T) {
	f, fn, now := setup(t)
	if _, err := f.Get(context.Background(), "ncbi", req); err != nil {
		t.Fatal(err)
	}
	*now = now.Add(31 * 24 * time.Hour)
	fn.err = &netlayer.Error{Kind: netlayer.KindNotFound}
	if _, err := f.Get(context.Background(), "ncbi", req); netlayer.KindOf(err) != netlayer.KindNotFound {
		t.Fatalf("a real not_found must be reported, not hidden behind stale data; got %v", err)
	}
}

func TestUnknownSourceRejected(t *testing.T) {
	f, _, _ := setup(t)
	if _, err := f.Get(context.Background(), "made-up", req); err == nil {
		t.Fatal("unknown source should error")
	}
}
