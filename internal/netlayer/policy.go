package netlayer

import (
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/time/rate"
)

// HostPolicy is everything the network layer enforces for one allowlisted host.
type HostPolicy struct {
	RequestsPerSecond rate.Limit    // steady rate, always below the source's published limit
	Burst             int           // short bursts allowed by the token bucket
	MaxBodyBytes      int64         // responses larger than this fail with too_large
	Timeout           time.Duration // per-attempt deadline
	AllowPOST         bool          // only SPARQL needs POST
}

// DefaultPolicies is the production allowlist. Hostnames are exact (no wildcards) and each
// rate is set below the limit verified in Phase 1 (see DATA-SOURCES.md):
//   - NCBI Datasets publishes 5 req/s without a key; we use 3.
//   - Wikidata Query Service allows 60 s of query time per minute per client; we send at most one
//     query every 2 s, one at a time.
//   - Wikimedia REST returned HTTP 429 at ~3 req/s during testing; we use 1 req/s.
//   - MedlinePlus Connect allows 100 req/min per IP; we use 1 req/s (60/min).
//   - BacDive publishes no number; we use 1 req/s.
func DefaultPolicies() map[string]HostPolicy {
	return map[string]HostPolicy{
		"api.ncbi.nlm.nih.gov":    {RequestsPerSecond: 3, Burst: 3, MaxBodyBytes: 4 << 20, Timeout: 30 * time.Second},
		"query.wikidata.org":      {RequestsPerSecond: 0.5, Burst: 1, MaxBodyBytes: 4 << 20, Timeout: 65 * time.Second, AllowPOST: true},
		"en.wikipedia.org":        {RequestsPerSecond: 1, Burst: 1, MaxBodyBytes: 512 << 10, Timeout: 20 * time.Second},
		"connect.medlineplus.gov": {RequestsPerSecond: 1, Burst: 1, MaxBodyBytes: 1 << 20, Timeout: 20 * time.Second},
		"api.bacdive.dsmz.de":     {RequestsPerSecond: 1, Burst: 1, MaxBodyBytes: 2 << 20, Timeout: 30 * time.Second},
	}
}

// allowedRequestHeaders is the only set of headers callers may set; everything else is dropped,
// so no cookie, auth or tracking header can ever leave the app.
var allowedRequestHeaders = map[string]bool{
	"Accept":       true,
	"Content-Type": true,
}

// validate checks a request against the allowlist before anything touches the network and
// returns the canonical host key used for rate limiting and policy lookup.
func validate(policies map[string]HostPolicy, method, rawURL string) (string, HostPolicy, *url.URL, *Error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", HostPolicy{}, nil, &Error{Kind: KindBlockedHost, Err: err}
	}
	if u.Scheme != "https" {
		return "", HostPolicy{}, nil, &Error{Kind: KindBlockedHost, Host: u.Host, Err: errString("only https URLs are allowed")}
	}
	if u.User != nil {
		return "", HostPolicy{}, nil, &Error{Kind: KindBlockedHost, Host: u.Host, Err: errString("credentials in URL are not allowed")}
	}
	host := hostKey(u)
	p, ok := policies[host]
	if !ok {
		return "", HostPolicy{}, nil, &Error{Kind: KindBlockedHost, Host: host, Err: errString("host is not on the allowlist")}
	}
	switch method {
	case http.MethodGet:
	case http.MethodPost:
		if !p.AllowPOST {
			return "", HostPolicy{}, nil, &Error{Kind: KindBlockedHost, Host: host, Err: errString("POST is not allowed for this host")}
		}
	default:
		return "", HostPolicy{}, nil, &Error{Kind: KindBlockedHost, Host: host, Err: errString("method " + method + " is not allowed")}
	}
	return host, p, u, nil
}

// hostKey lower-cases the host and drops an explicit default port, so "API.ncbi...:443"
// and "api.ncbi..." map to the same policy and the same rate limiter.
func hostKey(u *url.URL) string {
	h := strings.ToLower(u.Host)
	return strings.TrimSuffix(h, ":443")
}

// errString is a tiny constant error type used for validation messages.
type errString string

// Error returns the message.
func (e errString) Error() string { return string(e) }
