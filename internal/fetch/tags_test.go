package fetch

import (
	"context"
	"testing"

	"github.com/reeper316099/pathogenexplorer/internal/netlayer"
)

func TestTagIsAppliedOnNetworkAndCacheHits(t *testing.T) {
	f, _, _ := setup(t)
	if _, err := f.Get(WithTag(context.Background(), "562"), "ncbi", req); err != nil {
		t.Fatal(err)
	}
	// A second organism reading the same cached response shares it.
	if _, err := f.Get(WithTag(context.Background(), "1280"), "ncbi", req); err != nil {
		t.Fatal(err)
	}
	u := f.cache.Usage()
	if u["562"].Entries != 1 || u["1280"].Entries != 1 || u["562"].SharedBytes == 0 {
		t.Fatalf("usage %+v", u)
	}
	// Untagged calls (search) add nothing.
	if _, err := f.Get(context.Background(), "ncbi", netlayer.Request{Method: "GET", URL: req.URL + "/other"}); err != nil {
		t.Fatal(err)
	}
	if len(f.cache.Usage()) != 2 {
		t.Fatal("untagged fetch must not create a tag")
	}
}

func TestRefreshAsksNetworkAndCounts(t *testing.T) {
	f, fn, _ := setup(t)
	if _, err := f.Get(context.Background(), "ncbi", req); err != nil {
		t.Fatal(err)
	}
	fn.body = []byte("v2")
	var tr Tracker
	ctx := WithTracker(WithRefresh(context.Background()), &tr)
	r, err := f.Get(ctx, "ncbi", req)
	if err != nil || r.FromCache || string(r.Body) != "v2" {
		t.Fatalf("refresh should return the new body, got %+v %v", r, err)
	}
	if fn.calls.Load() != 2 || tr.Network.Load() != 1 || tr.KeptStale.Load() != 0 {
		t.Fatalf("calls %d, tracker %d/%d", fn.calls.Load(), tr.Network.Load(), tr.KeptStale.Load())
	}
	// Without refresh the new body now comes from the cache.
	var tr2 Tracker
	r, _ = f.Get(WithTracker(context.Background(), &tr2), "ncbi", req)
	if !r.FromCache || string(r.Body) != "v2" || tr2.Cached.Load() != 1 {
		t.Fatalf("want cached v2, got %+v", r)
	}
}

func TestRefreshFailureKeepsSavedCopy(t *testing.T) {
	f, fn, _ := setup(t)
	if _, err := f.Get(context.Background(), "ncbi", req); err != nil {
		t.Fatal(err)
	}
	fn.err = &netlayer.Error{Kind: netlayer.KindNetworkDown}
	var tr Tracker
	r, err := f.Get(WithTracker(WithRefresh(context.Background()), &tr), "ncbi", req)
	if err != nil || !r.FromCache || string(r.Body) != "v1" || r.Stale {
		t.Fatalf("a failed refresh must return the saved (still fresh) copy, got %+v %v", r, err)
	}
	if tr.KeptStale.Load() != 1 || tr.Network.Load() != 0 {
		t.Fatalf("tracker %d/%d", tr.KeptStale.Load(), tr.Network.Load())
	}
	if f.cache.Stats().Entries != 1 {
		t.Fatal("the saved copy must not be deleted")
	}
}
