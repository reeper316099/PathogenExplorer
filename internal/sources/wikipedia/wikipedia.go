// Package wikipedia fetches the English Wikipedia REST page summary for an article reached
// through a Wikidata sitelink. Text is CC BY-SA 4.0: it is shown unmodified, with a link to the
// article and to the licence. The summary's own wikibase_item must equal the Wikidata item we
// came from, otherwise the summary is not used (protects against redirects to another topic).
package wikipedia

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/reeper316099/pathogenexplorer/internal/diag"
	"github.com/reeper316099/pathogenexplorer/internal/netlayer"
	"github.com/reeper316099/pathogenexplorer/internal/sources"
)

// Source names.
const (
	SourceKey  = "wikipedia"
	SourceName = "Wikipedia (English)"
	License    = "CC BY-SA 4.0"
	LicenseURL = "https://creativecommons.org/licenses/by-sa/4.0/"
	base       = "https://en.wikipedia.org/api/rest_v1/page/summary/"
)

// ErrMismatch means the article is about a different Wikidata item than expected.
var ErrMismatch = errors.New("wikipedia: summary belongs to a different Wikidata item")

// SummaryURL returns the REST URL for a title, or "" if the title is unusable.
func SummaryURL(title string) string {
	if title == "" || len(title) > 300 || strings.ContainsAny(title, "/?#") {
		return ""
	}
	return base + url.PathEscape(strings.ReplaceAll(title, " ", "_"))
}

// Summary is the parsed REST summary.
type Summary struct {
	Title    string
	Extract  string
	PageURL  string
	Revision string
	QID      string
	Meta     sources.Meta
}

// Client fetches summaries.
type Client struct {
	get sources.Getter
	log *diag.Logger
}

// New creates a client.
func New(g sources.Getter, log *diag.Logger) *Client { return &Client{get: g, log: log} }

// ForItem fetches the summary for title and checks it belongs to wantQID. A missing article
// (404) or a disambiguation page returns (nil, nil): no summary, not an error.
func (c *Client) ForItem(ctx context.Context, title, wantQID string) (*Summary, error) {
	u := SummaryURL(title)
	if u == "" {
		return nil, nil
	}
	res, err := c.get.Get(ctx, SourceKey, netlayer.Request{Method: http.MethodGet, URL: u, Header: map[string]string{"Accept": "application/json"}})
	if netlayer.KindOf(err) == netlayer.KindNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	s, err := Parse(c.log, u, res.Body)
	if err != nil || s == nil {
		return nil, err
	}
	if s.QID != wantQID {
		return nil, ErrMismatch
	}
	s.Meta = sources.MetaOf(u, res)
	return s, nil
}

// Parse decodes a REST summary; disambiguation pages yield nil.
func Parse(log *diag.Logger, u string, body []byte) (*Summary, error) {
	var w struct {
		Type        string `json:"type"`
		Title       string `json:"title"`
		Extract     string `json:"extract"`
		WikibaseItm string `json:"wikibase_item"`
		Revision    string `json:"revision"`
		ContentURLs struct {
			Desktop struct {
				Page string `json:"page"`
			} `json:"desktop"`
		} `json:"content_urls"`
	}
	if err := sources.Decode(log, SourceKey, u, body, &w); err != nil {
		return nil, err
	}
	if w.Type == "disambiguation" {
		return nil, nil
	}
	if w.Title == "" || w.Extract == "" || !strings.HasPrefix(w.ContentURLs.Desktop.Page, "https://en.wikipedia.org/wiki/") {
		return nil, sources.Drift(log, SourceKey, u, "summary missing title, extract or desktop page URL")
	}
	return &Summary{Title: w.Title, Extract: w.Extract, PageURL: w.ContentURLs.Desktop.Page, Revision: w.Revision, QID: w.WikibaseItm}, nil
}
