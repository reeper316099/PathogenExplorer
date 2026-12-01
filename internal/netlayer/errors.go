package netlayer

import (
	"errors"
	"fmt"
	"time"
)

// Kind classifies every network failure so the UI can show a specific, friendly message
// ("Offline", "Rate limited, retrying in 4 s") instead of a raw Go error string.
type Kind string

// The complete set of error kinds the network layer can return.
const (
	KindRateLimited Kind = "rate_limited" // server said 429 (or 503 with Retry-After) and we gave up waiting
	KindNotFound    Kind = "not_found"    // HTTP 404
	KindTimeout     Kind = "timeout"      // request or per-host deadline exceeded
	KindBlockedHost Kind = "blocked_host" // URL failed the allowlist / https / method checks; never sent
	KindTooLarge    Kind = "too_large"    // response body exceeded the per-host size cap
	KindNetworkDown Kind = "network_down" // DNS failure, connection refused, no route: likely offline
	KindServerError Kind = "server_error" // 5xx that persisted after retries
	KindBadResponse Kind = "bad_response" // other unexpected status codes
	KindCanceled    Kind = "canceled"     // the caller no longer needs the result
)

// Error is the single error type returned by Client.Do. Use errors.As to inspect it.
type Error struct {
	Kind       Kind
	Host       string
	Status     int           // HTTP status when one was received, else 0
	RetryAfter time.Duration // server-requested wait, when known (rate_limited)
	Err        error         // underlying cause, may be nil
}

// Error formats the failure for logs; the UI uses Kind, not this text.
func (e *Error) Error() string {
	msg := fmt.Sprintf("netlayer: %s (host %q", e.Kind, e.Host)
	if e.Status != 0 {
		msg += fmt.Sprintf(", status %d", e.Status)
	}
	if e.RetryAfter > 0 {
		msg += fmt.Sprintf(", retry after %s", e.RetryAfter)
	}
	msg += ")"
	if e.Err != nil {
		msg += ": " + e.Err.Error()
	}
	return msg
}

// Unwrap exposes the cause so errors.Is(err, context.Canceled) keeps working.
func (e *Error) Unwrap() error { return e.Err }

// KindOf returns the Kind of err, or "" if err did not come from this package.
func KindOf(err error) Kind {
	var ne *Error
	if errors.As(err, &ne) {
		return ne.Kind
	}
	return ""
}
