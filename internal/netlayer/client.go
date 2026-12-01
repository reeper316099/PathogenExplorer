// Package netlayer is the ONLY code in PathogenExplorer that talks to the network.
//
// Every request passes the same checks, in this order:
//  1. validate: https only, exact-hostname allowlist, GET (POST only where a host needs it),
//     no credentials in the URL, only allowlisted headers.
//  2. dedupe: identical in-flight requests (same method, URL and body) share one network call.
//  3. priority gate: user-visible requests go before background prefetches for the same host,
//     and every request waits while a host has told us to back off (429 + Retry-After).
//  4. token bucket: a per-host rate limiter keeps us below each source's published limit.
//  5. send with a per-attempt timeout and a response size cap.
//  6. retry with exponential backoff and jitter on 429/5xx/timeouts, honoring Retry-After.
//
// Failures come back as *Error with a Kind the UI can show directly.
package netlayer

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"math"
	"math/rand/v2"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// Priority orders requests competing for the same host.
type Priority int

// User requests are what the person is looking at right now; Prefetch is speculative work.
const (
	PriorityUser Priority = iota
	PriorityPrefetch
)

// Request is one outgoing HTTP request. Body is only allowed for POST.
type Request struct {
	Method   string
	URL      string
	Body     []byte
	Header   map[string]string // only Accept and Content-Type are accepted
	Priority Priority
}

// Response is a successful (2xx) reply. Body is a private copy the caller may keep.
type Response struct {
	Status      int
	Body        []byte
	ContentType string
	FetchedAt   time.Time
}

// Event reports something the status bar may want to show, such as a retry wait.
type Event struct {
	Host    string
	Type    string // "retry_wait"
	Reason  Kind   // why we are waiting (rate_limited, server_error, timeout)
	Wait    time.Duration
	Attempt int
}

// Options configures a Client. Zero values pick production defaults.
type Options struct {
	Policies     map[string]HostPolicy // default: DefaultPolicies()
	UserAgent    string                // project name and version only; never personal data
	Transport    http.RoundTripper     // tests inject a TLS test server transport here
	Observer     func(Event)           // optional; called from request goroutines
	MaxAttempts  int                   // default 4 (1 try + 3 retries)
	MaxRetryWait time.Duration         // longest Retry-After we will sit through; default 30 s
	Sleep        func(context.Context, time.Duration) error
	Now          func() time.Time
	Jitter       func() float64 // returns [0,1); default math/rand
}

// Client is safe for concurrent use. Create one per app with New.
type Client struct {
	policies     map[string]HostPolicy
	httpClient   *http.Client
	userAgent    string
	observer     func(Event)
	maxAttempts  int
	maxRetryWait time.Duration
	sleep        func(context.Context, time.Duration) error
	now          func() time.Time
	jitter       func() float64

	mu       sync.Mutex
	hosts    map[string]*hostState
	inflight map[string]*call
}

// hostState holds the limiter and priority gate for one host.
type hostState struct {
	limiter     *rate.Limiter
	mu          sync.Mutex
	userWaiting int           // user-priority requests not yet past the limiter
	wake        chan struct{} // closed when userWaiting drops to zero
	pausedUntil time.Time     // set from Retry-After so all requests to the host back off
}

// call is one shared in-flight network request (see dedupe in Do).
type call struct {
	done     chan struct{}
	resp     Response
	err      error
	waiters  int
	cancel   context.CancelFunc
	priority Priority
}

// New builds a Client from options, filling in safe defaults.
func New(o Options) *Client {
	if o.Policies == nil {
		o.Policies = DefaultPolicies()
	}
	if o.UserAgent == "" {
		o.UserAgent = "PathogenExplorer/dev"
	}
	if o.MaxAttempts <= 0 {
		o.MaxAttempts = 4
	}
	if o.MaxRetryWait <= 0 {
		o.MaxRetryWait = 30 * time.Second
	}
	if o.Sleep == nil {
		o.Sleep = sleepCtx
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Jitter == nil {
		o.Jitter = rand.Float64
	}
	c := &Client{
		policies: o.Policies, userAgent: o.UserAgent, observer: o.Observer,
		maxAttempts: o.MaxAttempts, maxRetryWait: o.MaxRetryWait,
		sleep: o.Sleep, now: o.Now, jitter: o.Jitter,
		hosts: map[string]*hostState{}, inflight: map[string]*call{},
	}
	c.httpClient = &http.Client{
		Transport: o.Transport,
		// Redirects are re-validated so a source can never bounce us to a non-allowlisted host.
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return errString("too many redirects")
			}
			if _, _, _, verr := validate(c.policies, http.MethodGet, req.URL.String()); verr != nil {
				return verr
			}
			return nil
		},
	}
	return c
}

// Do sends req (or joins an identical in-flight request) and returns the response or an *Error.
func (c *Client) Do(ctx context.Context, req Request) (Response, error) {
	host, policy, u, verr := validate(c.policies, req.Method, req.URL)
	if verr != nil {
		return Response{}, verr
	}
	for k := range req.Header {
		if !allowedRequestHeaders[http.CanonicalHeaderKey(k)] {
			return Response{}, &Error{Kind: KindBlockedHost, Host: host, Err: errString("header " + k + " is not allowed")}
		}
	}
	if req.Method == http.MethodGet && len(req.Body) > 0 {
		return Response{}, &Error{Kind: KindBlockedHost, Host: host, Err: errString("GET requests may not have a body")}
	}
	key := dedupeKey(req.Method, u.String(), req.Body)

	c.mu.Lock()
	cl, joined := c.inflight[key]
	if joined {
		cl.waiters++
		if req.Priority < cl.priority {
			cl.priority = req.Priority // a user now needs it: stop treating it as prefetch
		}
	} else {
		// The shared call gets its own context so one caller canceling does not cancel others;
		// it is canceled only when the last waiter leaves.
		callCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
		cl = &call{done: make(chan struct{}), waiters: 1, cancel: cancel, priority: req.Priority}
		c.inflight[key] = cl
		go c.run(callCtx, key, host, policy, req, cl)
	}
	c.mu.Unlock()

	select {
	case <-cl.done:
		c.leave(key, cl)
		if cl.err != nil {
			return Response{}, cl.err
		}
		r := cl.resp
		r.Body = bytes.Clone(cl.resp.Body)
		return r, nil
	case <-ctx.Done():
		c.leave(key, cl)
		return Response{}, &Error{Kind: KindCanceled, Host: host, Err: ctx.Err()}
	}
}

// leave drops one waiter from a shared call and cancels the network work if nobody is left.
func (c *Client) leave(key string, cl *call) {
	c.mu.Lock()
	defer c.mu.Unlock()
	cl.waiters--
	if cl.waiters == 0 {
		cl.cancel()
		if c.inflight[key] == cl {
			delete(c.inflight, key)
		}
	}
}

// run performs the attempts for one shared call and publishes the result.
func (c *Client) run(ctx context.Context, key, host string, p HostPolicy, req Request, cl *call) {
	resp, err := c.attempts(ctx, host, p, req, cl)
	c.mu.Lock()
	cl.resp, cl.err = resp, err
	// Remove from the dedupe map before signaling, so a request that starts after this point
	// makes a fresh call instead of receiving a finished one.
	if c.inflight[key] == cl {
		delete(c.inflight, key)
	}
	c.mu.Unlock()
	close(cl.done)
}

// attempts runs the send/classify/backoff loop until success, a final error, or cancellation.
func (c *Client) attempts(ctx context.Context, host string, p HostPolicy, req Request, cl *call) (Response, error) {
	hs := c.host(host, p)
	var last *Error
	for attempt := 1; attempt <= c.maxAttempts; attempt++ {
		if err := c.admit(ctx, hs, c.currentPriority(cl)); err != nil {
			return Response{}, canceledOr(host, err)
		}
		resp, ferr, retryAfter := c.send(ctx, host, p, req)
		if ferr == nil {
			return resp, nil
		}
		last = ferr
		retryable := ferr.Kind == KindRateLimited || ferr.Kind == KindServerError || ferr.Kind == KindTimeout
		if !retryable || attempt == c.maxAttempts {
			break
		}
		if retryAfter > c.maxRetryWait {
			// The server wants a longer break than a person should stare at a spinner for.
			ferr.RetryAfter = retryAfter
			c.pause(hs, retryAfter)
			return Response{}, ferr
		}
		wait := c.backoff(attempt)
		if retryAfter > wait {
			wait = retryAfter
		}
		if retryAfter > 0 {
			c.pause(hs, retryAfter)
		}
		if c.observer != nil {
			c.observer(Event{Host: host, Type: "retry_wait", Reason: ferr.Kind, Wait: wait, Attempt: attempt})
		}
		if err := c.sleep(ctx, wait); err != nil {
			return Response{}, canceledOr(host, err)
		}
	}
	return Response{}, last
}

// currentPriority reads the call's priority under the lock (a user request may upgrade it).
func (c *Client) currentPriority(cl *call) Priority {
	c.mu.Lock()
	defer c.mu.Unlock()
	return cl.priority
}

// host returns (creating on first use) the limiter and gate for a host.
func (c *Client) host(host string, p HostPolicy) *hostState {
	c.mu.Lock()
	defer c.mu.Unlock()
	hs, ok := c.hosts[host]
	if !ok {
		burst := p.Burst
		if burst < 1 {
			burst = 1
		}
		hs = &hostState{limiter: rate.NewLimiter(p.RequestsPerSecond, burst), wake: make(chan struct{})}
		c.hosts[host] = hs
	}
	return hs
}

// admit blocks until this request may be sent: after any Retry-After pause, after queued user
// requests (for prefetch), and after the token bucket grants a token.
func (c *Client) admit(ctx context.Context, hs *hostState, prio Priority) error {
	if prio == PriorityUser {
		hs.mu.Lock()
		hs.userWaiting++
		hs.mu.Unlock()
		defer func() {
			hs.mu.Lock()
			hs.userWaiting--
			if hs.userWaiting == 0 {
				close(hs.wake)
				hs.wake = make(chan struct{})
			}
			hs.mu.Unlock()
		}()
	}
	for {
		hs.mu.Lock()
		if d := hs.pausedUntil.Sub(c.now()); d > 0 {
			hs.mu.Unlock()
			if err := c.sleep(ctx, d); err != nil {
				return err
			}
			continue
		}
		if prio == PriorityPrefetch && hs.userWaiting > 0 {
			wake := hs.wake
			hs.mu.Unlock()
			select {
			case <-wake:
				continue
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		hs.mu.Unlock()
		break
	}
	return hs.limiter.Wait(ctx)
}

// pause makes every request to the host wait d (used when a server sends Retry-After).
func (c *Client) pause(hs *hostState, d time.Duration) {
	hs.mu.Lock()
	defer hs.mu.Unlock()
	until := c.now().Add(d)
	if until.After(hs.pausedUntil) {
		hs.pausedUntil = until
	}
}

// send makes one HTTP attempt and classifies the outcome; retryAfter is the server's hint, if any.
func (c *Client) send(ctx context.Context, host string, p HostPolicy, req Request) (Response, *Error, time.Duration) {
	actx, cancel := context.WithTimeout(ctx, p.Timeout)
	defer cancel()
	var body io.Reader
	if len(req.Body) > 0 {
		body = bytes.NewReader(req.Body)
	}
	hreq, err := http.NewRequestWithContext(actx, req.Method, req.URL, body)
	if err != nil {
		return Response{}, &Error{Kind: KindBlockedHost, Host: host, Err: err}, 0
	}
	hreq.Header.Set("User-Agent", c.userAgent)
	for k, v := range req.Header {
		hreq.Header.Set(k, v)
	}
	hresp, err := c.httpClient.Do(hreq)
	if err != nil {
		return Response{}, classifyTransportError(ctx, host, err), 0
	}
	defer func() {
		// Closing a response body only fails for broken connections; nothing useful to do here
		// beyond letting the transport drop the connection, so the error is deliberately discarded.
		_ = hresp.Body.Close()
	}()

	retryAfter := parseRetryAfter(hresp.Header.Get("Retry-After"), c.now())
	switch {
	case hresp.StatusCode >= 200 && hresp.StatusCode < 300:
		// Read one byte past the cap so "exactly at the cap" and "over the cap" are distinguishable.
		data, rerr := io.ReadAll(io.LimitReader(hresp.Body, p.MaxBodyBytes+1))
		if rerr != nil {
			return Response{}, classifyTransportError(ctx, host, rerr), 0
		}
		if int64(len(data)) > p.MaxBodyBytes {
			return Response{}, &Error{Kind: KindTooLarge, Host: host, Status: hresp.StatusCode}, 0
		}
		return Response{Status: hresp.StatusCode, Body: data, ContentType: hresp.Header.Get("Content-Type"), FetchedAt: c.now()}, nil, 0
	case hresp.StatusCode == http.StatusNotFound:
		return Response{}, &Error{Kind: KindNotFound, Host: host, Status: hresp.StatusCode}, 0
	case hresp.StatusCode == http.StatusTooManyRequests:
		return Response{}, &Error{Kind: KindRateLimited, Host: host, Status: hresp.StatusCode, RetryAfter: retryAfter}, retryAfter
	case hresp.StatusCode == http.StatusServiceUnavailable && retryAfter > 0:
		return Response{}, &Error{Kind: KindRateLimited, Host: host, Status: hresp.StatusCode, RetryAfter: retryAfter}, retryAfter
	case hresp.StatusCode >= 500:
		return Response{}, &Error{Kind: KindServerError, Host: host, Status: hresp.StatusCode}, retryAfter
	default:
		return Response{}, &Error{Kind: KindBadResponse, Host: host, Status: hresp.StatusCode}, 0
	}
}

// backoff returns the wait before retry n using "full jitter": a random time between 0 and
// min(cap, base*2^(n-1)). Randomness spreads retries out so many clients don't retry in lockstep.
func (c *Client) backoff(attempt int) time.Duration {
	const base, ceiling = 500 * time.Millisecond, 8 * time.Second
	d := float64(base) * math.Pow(2, float64(attempt-1))
	if d > float64(ceiling) {
		d = float64(ceiling)
	}
	return time.Duration(d * c.jitter())
}

// classifyTransportError maps Go network errors to Kinds (timeout vs offline vs canceled).
func classifyTransportError(parent context.Context, host string, err error) *Error {
	if parent.Err() != nil {
		return &Error{Kind: KindCanceled, Host: host, Err: parent.Err()}
	}
	var ne *Error
	if errors.As(err, &ne) { // a redirect that failed validation
		return ne
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return &Error{Kind: KindTimeout, Host: host, Err: err}
	}
	var nerr net.Error
	if errors.As(err, &nerr) && nerr.Timeout() {
		return &Error{Kind: KindTimeout, Host: host, Err: err}
	}
	// Everything else (DNS failure, connection refused, no route, TLS reset) means we could
	// not reach the server, which the UI treats as "offline" and answers from the cache.
	return &Error{Kind: KindNetworkDown, Host: host, Err: err}
}

// canceledOr wraps a context error as a canceled *Error.
func canceledOr(host string, err error) *Error {
	return &Error{Kind: KindCanceled, Host: host, Err: err}
}

// parseRetryAfter understands both forms of the header: delay seconds or an HTTP date.
func parseRetryAfter(v string, now time.Time) time.Duration {
	if v == "" {
		return 0
	}
	if secs, err := strconv.Atoi(v); err == nil && secs >= 0 {
		return time.Duration(secs) * time.Second
	}
	if t, err := http.ParseTime(v); err == nil {
		if d := t.Sub(now); d > 0 {
			return d
		}
	}
	return 0
}

// dedupeKey identifies "the same request": method, full URL and a hash of the body.
func dedupeKey(method, url string, body []byte) string {
	sum := sha256.Sum256(body)
	return method + " " + url + " " + hex.EncodeToString(sum[:])
}

// sleepCtx waits for d or until ctx is canceled, whichever comes first.
func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
