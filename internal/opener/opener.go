// Package opener validates link-outs before they are handed to the user's default browser.
//
// The webview never navigates anywhere itself; every external link goes through Open, which only
// accepts https URLs on an exact list of hosts we link to (sources and authoritative references).
package opener

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// AllowedHosts are the only hosts the app will open in the browser. Exact matches, no wildcards.
var AllowedHosts = map[string]bool{
	"www.ncbi.nlm.nih.gov":    true,
	"api.ncbi.nlm.nih.gov":    true,
	"www.wikidata.org":        true,
	"en.wikipedia.org":        true,
	"medlineplus.gov":         true,
	"www.cdc.gov":             true,
	"search.cdc.gov":          true,
	"www.who.int":             true,
	"bacdive.dsmz.de":         true,
	"viralzone.expasy.org":    true,
	"creativecommons.org":     true,
	"github.com":              true,
	"ndc.services.cdc.gov":    true,
	"arpsp.cdc.gov":           true,
	"connect.medlineplus.gov": true,
}

// ErrNotAllowed is returned for any URL that fails validation.
var ErrNotAllowed = errors.New("opener: link is not on the allowlist")

// maxURLLen stops absurdly long strings from reaching the OS URL handler.
const maxURLLen = 2048

// Validate returns the normalized URL if it may be opened, or an error explaining why not.
func Validate(raw string) (string, error) {
	if len(raw) == 0 || len(raw) > maxURLLen {
		return "", fmt.Errorf("%w: empty or too long", ErrNotAllowed)
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrNotAllowed, err)
	}
	if u.Scheme != "https" {
		return "", fmt.Errorf("%w: only https links open", ErrNotAllowed)
	}
	if u.User != nil {
		return "", fmt.Errorf("%w: credentials in link", ErrNotAllowed)
	}
	if u.Port() != "" && u.Port() != "443" {
		return "", fmt.Errorf("%w: non-standard port", ErrNotAllowed)
	}
	if !AllowedHosts[strings.ToLower(u.Hostname())] {
		return "", fmt.Errorf("%w: host %q", ErrNotAllowed, u.Hostname())
	}
	return u.String(), nil
}

// Opener opens validated links with the platform browser function it was given.
type Opener struct {
	open func(string) error
}

// New wraps the platform's "open in browser" function (Wails' Browser.OpenURL in the app).
func New(open func(string) error) *Opener { return &Opener{open: open} }

// Open validates raw and, only if it passes, asks the OS to open it.
func (o *Opener) Open(raw string) error {
	u, err := Validate(raw)
	if err != nil {
		return err
	}
	if err := o.open(u); err != nil {
		return fmt.Errorf("opener: open browser: %w", err)
	}
	return nil
}
