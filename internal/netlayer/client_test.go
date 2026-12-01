package netlayer

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"pgregory.net/rapid"
)

// These tests use a local TLS test server (no internet). Its host is allowlisted per test.

// fakeSleep records requested waits and returns immediately, advancing a fake clock by the
// same amount, so retry and Retry-After tests run fast but still see time "pass".
type fakeSleep struct {
	mu    sync.Mutex
	waits []time.Duration
	clock time.Time
}

// sleep records d, advances the fake clock, and honors cancellation.
func (f *fakeSleep) sleep(ctx context.Context, d time.Duration) error {
	f.mu.Lock()
	f.waits = append(f.waits, d)
	f.clock = f.clock.Add(d)
	f.mu.Unlock()
	return ctx.Err()
}

// now returns the fake clock.
func (f *fakeSleep) now() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.clock
}

// all returns a copy of the recorded waits.
func (f *fakeSleep) all() []time.Duration {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]time.Duration(nil), f.waits...)
}

// newTestClient starts a TLS server with handler h and returns a client allowlisting only it.
func newTestClient(t *testing.T, h http.HandlerFunc, mutate func(*Options, *HostPolicy)) (*Client, *httptest.Server, *fakeSleep) {
	t.Helper()
	srv := httptest.NewTLSServer(h)
	t.Cleanup(srv.Close)
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	pol := HostPolicy{RequestsPerSecond: 1000, Burst: 100, MaxBodyBytes: 1 << 10, Timeout: 2 * time.Second, AllowPOST: true}
	fs := &fakeSleep{clock: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	o := Options{Transport: srv.Client().Transport, Sleep: fs.sleep, Now: fs.now, Jitter: func() float64 { return 1 }, UserAgent: "PathogenExplorer/test"}
	if mutate != nil {
		mutate(&o, &pol)
	}
	o.Policies = map[string]HostPolicy{u.Host: pol}
	return New(o), srv, fs
}

// get is a shortcut for a user-priority GET.
func get(ctx context.Context, c *Client, u string) (Response, error) {
	return c.Do(ctx, Request{Method: http.MethodGet, URL: u})
}

func TestValidationRejectsBeforeSending(t *testing.T) {
	var hits atomic.Int32
	c, srv, _ := newTestClient(t, func(_ http.ResponseWriter, _ *http.Request) { hits.Add(1) }, func(_ *Options, p *HostPolicy) { p.AllowPOST = false })
	host := strings.TrimPrefix(srv.URL, "https://")
	cases := []struct {
		name string
		req  Request
	}{
		{"plain http", Request{Method: http.MethodGet, URL: "http://" + host + "/x"}},
		{"not allowlisted", Request{Method: http.MethodGet, URL: "https://example.com/x"}},
		{"lookalike host", Request{Method: http.MethodGet, URL: "https://" + host + ".evil.test/x"}},
		{"credentials", Request{Method: http.MethodGet, URL: "https://user:pw@" + host + "/x"}},
		{"POST not allowed", Request{Method: http.MethodPost, URL: srv.URL + "/x", Body: []byte("q")}},
		{"PUT", Request{Method: http.MethodPut, URL: srv.URL + "/x"}},
		{"cookie header", Request{Method: http.MethodGet, URL: srv.URL + "/x", Header: map[string]string{"Cookie": "a=b"}}},
		{"GET with body", Request{Method: http.MethodGet, URL: srv.URL + "/x", Body: []byte("x")}},
		{"file scheme", Request{Method: http.MethodGet, URL: "file:///etc/passwd"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := c.Do(context.Background(), tc.req)
			if KindOf(err) != KindBlockedHost {
				t.Fatalf("want blocked_host, got %v", err)
			}
		})
	}
	if hits.Load() != 0 {
		t.Fatalf("blocked requests reached the server %d times", hits.Load())
	}
}

func TestProductionAllowlistIsExactHTTPSOnly(t *testing.T) {
	c := New(Options{})
	for _, u := range []string{"http://api.ncbi.nlm.nih.gov/x", "https://evil.com/x", "https://ncbi.nlm.nih.gov/x", "https://api.ncbi.nlm.nih.gov.evil.com/x"} {
		if _, err := get(context.Background(), c, u); KindOf(err) != KindBlockedHost {
			t.Errorf("%s: want blocked_host, got %v", u, err)
		}
	}
}

func TestSuccessSetsUserAgentAndAllowedHeaders(t *testing.T) {
	c, srv, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") != "PathogenExplorer/test" || r.Header.Get("Accept") != "application/json" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}, nil)
	resp, err := c.Do(context.Background(), Request{Method: http.MethodGet, URL: srv.URL + "/ok", Header: map[string]string{"accept": "application/json"}})
	if err != nil {
		t.Fatal(err)
	}
	if string(resp.Body) != `{"ok":true}` || resp.Status != 200 || resp.FetchedAt.IsZero() {
		t.Fatalf("unexpected response %+v", resp)
	}
}

func TestTooLargeAndNotFound(t *testing.T) {
	c, srv, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/big" {
			_, _ = w.Write([]byte(strings.Repeat("x", 1025)))
			return
		}
		if r.URL.Path == "/exact" {
			_, _ = w.Write([]byte(strings.Repeat("x", 1024)))
			return
		}
		http.NotFound(w, r)
	}, nil)
	if _, err := get(context.Background(), c, srv.URL+"/big"); KindOf(err) != KindTooLarge {
		t.Fatalf("want too_large, got %v", err)
	}
	if r, err := get(context.Background(), c, srv.URL+"/exact"); err != nil || len(r.Body) != 1024 {
		t.Fatalf("body exactly at cap should pass, got %v", err)
	}
	if _, err := get(context.Background(), c, srv.URL+"/missing"); KindOf(err) != KindNotFound {
		t.Fatalf("want not_found, got %v", err)
	}
}

func TestRetriesServerErrorsWithBackoff(t *testing.T) {
	var n atomic.Int32
	c, srv, fs := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		if n.Add(1) < 3 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		_, _ = w.Write([]byte("done"))
	}, nil)
	resp, err := get(context.Background(), c, srv.URL+"/flaky")
	if err != nil || string(resp.Body) != "done" {
		t.Fatalf("want success after retries, got %v", err)
	}
	// Jitter is fixed at 1, so waits are exactly the exponential schedule.
	want := []time.Duration{500 * time.Millisecond, time.Second}
	if got := fs.all(); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("waits = %v, want %v", got, want)
	}
}

func TestServerErrorGivesUpAfterMaxAttempts(t *testing.T) {
	var n atomic.Int32
	c, srv, _ := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		n.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}, nil)
	if _, err := get(context.Background(), c, srv.URL+"/down"); KindOf(err) != KindServerError {
		t.Fatalf("want server_error, got %v", err)
	}
	if n.Load() != 4 {
		t.Fatalf("attempts = %d, want 4", n.Load())
	}
}

func TestRetryAfterIsHonoredAndReported(t *testing.T) {
	var n atomic.Int32
	var events []Event
	var emu sync.Mutex
	c, srv, fs := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		if n.Add(1) == 1 {
			w.Header().Set("Retry-After", "4")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = w.Write([]byte("ok"))
	}, func(o *Options, _ *HostPolicy) {
		o.Observer = func(e Event) { emu.Lock(); events = append(events, e); emu.Unlock() }
	})
	if _, err := get(context.Background(), c, srv.URL+"/limited"); err != nil {
		t.Fatal(err)
	}
	waits := fs.all()
	var waited4 bool
	for _, w := range waits {
		if w >= 4*time.Second {
			waited4 = true
		}
	}
	if !waited4 {
		t.Fatalf("expected a wait of at least the Retry-After 4s, got %v", waits)
	}
	emu.Lock()
	defer emu.Unlock()
	if len(events) != 1 || events[0].Reason != KindRateLimited || events[0].Wait != 4*time.Second {
		t.Fatalf("unexpected events %+v", events)
	}
}

func TestLongRetryAfterReturnsRateLimitedImmediately(t *testing.T) {
	var n atomic.Int32
	c, srv, _ := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		n.Add(1)
		w.Header().Set("Retry-After", "120")
		w.WriteHeader(http.StatusTooManyRequests)
	}, nil)
	_, err := get(context.Background(), c, srv.URL+"/slow-down")
	var ne *Error
	if !errors.As(err, &ne) || ne.Kind != KindRateLimited || ne.RetryAfter != 120*time.Second {
		t.Fatalf("want rate_limited with 120s, got %v", err)
	}
	if n.Load() != 1 {
		t.Fatalf("should not retry when Retry-After exceeds the max wait; attempts=%d", n.Load())
	}
}

func TestDedupeSharesOneNetworkCall(t *testing.T) {
	var hits atomic.Int32
	release := make(chan struct{})
	c, srv, _ := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		<-release
		_, _ = w.Write([]byte("shared"))
	}, nil)
	const n = 10
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, err := get(context.Background(), c, srv.URL+"/same")
			if err == nil && string(r.Body) != "shared" {
				err = errors.New("wrong body")
			}
			errs <- err
		}()
	}
	waitFor(t, func() bool { return hits.Load() == 1 })
	time.Sleep(50 * time.Millisecond) // give any (incorrect) duplicate a chance to arrive
	close(release)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if hits.Load() != 1 {
		t.Fatalf("server hits = %d, want 1", hits.Load())
	}
}

func TestCancelOneWaiterKeepsSharedCallAliveCancelAllStopsIt(t *testing.T) {
	release := make(chan struct{})
	serverSawCancel := make(chan struct{}, 1)
	var hits atomic.Int32
	c, srv, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		wait := release
		if r.URL.Path == "/c-blocked" {
			wait = nil // never released: only the client canceling ends this request
		}
		select {
		case <-wait:
			_, _ = w.Write([]byte("ok"))
		case <-r.Context().Done():
			serverSawCancel <- struct{}{}
		}
	}, nil)

	// Part 1: two waiters, one cancels, the other still gets the answer.
	ctxA, cancelA := context.WithCancel(context.Background())
	resB := make(chan error, 1)
	resA := make(chan error, 1)
	go func() { _, err := get(ctxA, c, srv.URL+"/a"); resA <- err }()
	go func() { _, err := get(context.Background(), c, srv.URL+"/a"); resB <- err }()
	waitFor(t, func() bool { return hits.Load() == 1 })
	cancelA()
	if err := <-resA; KindOf(err) != KindCanceled {
		t.Fatalf("canceled waiter: want canceled, got %v", err)
	}
	close(release)
	if err := <-resB; err != nil {
		t.Fatalf("remaining waiter should succeed, got %v", err)
	}

	// Part 2: the only waiter cancels, so the request to the server is canceled too.
	ctxC, cancelC := context.WithCancel(context.Background())
	resC := make(chan error, 1)
	go func() { _, err := get(ctxC, c, srv.URL+"/c-blocked?never"); resC <- err }()
	waitFor(t, func() bool { return hits.Load() == 2 })
	cancelC()
	if err := <-resC; KindOf(err) != KindCanceled {
		t.Fatalf("want canceled, got %v", err)
	}
	select {
	case <-serverSawCancel:
	case <-time.After(3 * time.Second):
		t.Fatal("server request was not canceled after the last waiter left")
	}
}

func TestRateLimiterSpacesRequests(t *testing.T) {
	c, srv, _ := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("x")) },
		func(_ *Options, p *HostPolicy) { p.RequestsPerSecond = 20; p.Burst = 1 })
	start := time.Now()
	for i := range 6 {
		if _, err := get(context.Background(), c, fmt.Sprintf("%s/r%d", srv.URL, i)); err != nil {
			t.Fatal(err)
		}
	}
	// 6 requests at 20/s with burst 1 need at least 5 gaps of 50 ms.
	if el := time.Since(start); el < 240*time.Millisecond {
		t.Fatalf("6 requests took %v; limiter did not space them", el)
	}
}

func TestUserRequestsOvertakeQueuedPrefetch(t *testing.T) {
	var mu sync.Mutex
	var order []string
	c, srv, _ := newTestClient(t, func(_ http.ResponseWriter, r *http.Request) {
		mu.Lock()
		order = append(order, strings.TrimPrefix(r.URL.Path, "/"))
		mu.Unlock()
	}, func(_ *Options, p *HostPolicy) { p.RequestsPerSecond = 10; p.Burst = 1 })

	var wg sync.WaitGroup
	fire := func(name string, prio Priority) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := c.Do(context.Background(), Request{Method: http.MethodGet, URL: srv.URL + "/" + name, Priority: prio}); err != nil {
				t.Error(err)
			}
		}()
		time.Sleep(20 * time.Millisecond) // make the issue order deterministic
	}
	fire("u0", PriorityUser)     // takes the only token
	fire("u1", PriorityUser)     // waits in the limiter
	fire("p1", PriorityPrefetch) // must wait behind user work
	fire("p2", PriorityPrefetch)
	fire("u2", PriorityUser) // issued after the prefetches, but should go before them
	wg.Wait()
	mu.Lock()
	defer mu.Unlock()
	if got := strings.Join(order, ","); got != "u0,u1,u2,p1,p2" && got != "u0,u1,u2,p2,p1" {
		t.Fatalf("order = %s; user requests should precede prefetches", got)
	}
}

func TestRedirectToNonAllowlistedHostIsBlocked(t *testing.T) {
	c, srv, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://example.com/elsewhere", http.StatusFound)
	}, nil)
	if _, err := get(context.Background(), c, srv.URL+"/redir"); KindOf(err) != KindBlockedHost {
		t.Fatalf("want blocked_host for off-allowlist redirect, got %v", err)
	}
}

func TestNetworkDownAndTimeout(t *testing.T) {
	// The handler never answers until released, so the only possible outcome is the client's own
	// 50 ms timeout. (Returning when the request context ended let a 200 race the timeout on a
	// loaded CI machine.)
	release := make(chan struct{})
	c, srv, _ := newTestClient(t, func(_ http.ResponseWriter, _ *http.Request) {
		select {
		case <-release:
		case <-time.After(10 * time.Second):
		}
	}, func(_ *Options, p *HostPolicy) { p.Timeout = 50 * time.Millisecond })
	if _, err := get(context.Background(), c, srv.URL+"/slow"); KindOf(err) != KindTimeout {
		t.Fatalf("want timeout, got %v", err)
	}
	u := srv.URL
	close(release) // let the blocked handlers finish so Close does not wait
	srv.Close()    // nothing listens any more: connection refused
	if _, err := get(context.Background(), c, u+"/gone"); KindOf(err) != KindNetworkDown {
		t.Fatalf("want network_down, got %v", err)
	}
}

func TestParseRetryAfter(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	cases := map[string]time.Duration{
		"":                              0,
		"7":                             7 * time.Second,
		"-3":                            0,
		"soon":                          0,
		"Mon, 30 Nov 2026 12:00:10 GMT": 10 * time.Second,
		"Mon, 30 Nov 2026 11:00:00 GMT": 0,
	}
	for in, want := range cases {
		if got := parseRetryAfter(in, now); got != want {
			t.Errorf("parseRetryAfter(%q) = %v, want %v", in, got, want)
		}
	}
}

// TestBackoffBoundsProperty checks, for any attempt number and jitter value, that the wait is
// never negative and never exceeds the 8 s ceiling.
func TestBackoffBoundsProperty(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		j := rapid.Float64Range(0, 0.999999).Draw(rt, "jitter")
		attempt := rapid.IntRange(1, 60).Draw(rt, "attempt")
		c := New(Options{Jitter: func() float64 { return j }})
		d := c.backoff(attempt)
		if d < 0 || d > 8*time.Second {
			rt.Fatalf("backoff(%d) = %v out of bounds", attempt, d)
		}
	})
}

func TestHostKeyNormalizesCaseAndDefaultPort(t *testing.T) {
	for _, raw := range []string{"https://API.NCBI.NLM.NIH.GOV/x", "https://api.ncbi.nlm.nih.gov:443/x"} {
		if _, _, _, err := validate(DefaultPolicies(), http.MethodGet, raw); err != nil {
			t.Errorf("%s should be allowed: %v", raw, err)
		}
	}
	if _, _, _, err := validate(DefaultPolicies(), http.MethodGet, "https://api.ncbi.nlm.nih.gov:8443/x"); err == nil {
		t.Error("non-default port must not match the allowlist")
	}
}

// waitFor polls cond for up to 3 s; used only to sync with the test server, never for timing.
func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("condition not reached")
		}
		time.Sleep(5 * time.Millisecond)
	}
}
