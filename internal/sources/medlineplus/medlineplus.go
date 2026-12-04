// Package medlineplus looks up MedlinePlus health topics through MedlinePlus Connect by
// ICD-10-CM code (codes come from Wikidata P4229). Health-topic summaries are public domain;
// NLM asks for the credit line "Courtesy of MedlinePlus from the National Library of Medicine"
// and that its logo not be used. The service allows 100 requests per minute per IP.
//
// The summary arrives as HTML. It is parsed with golang.org/x/net/html into sections (an <h3>
// heading followed by paragraphs/list items) and converted to plain text; markup is never
// passed to the UI. What we keep:
//   - Overview: up to two paragraphs from the first section, each passing safety.ParagraphOK.
//   - Treatment lead: the first sentence of the section whose heading mentions treatment, only if
//     it passes safety.TreatmentSentenceOK. Everything else in that section is replaced by a link.
package medlineplus

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/reeper316099/pathogenexplorer/internal/diag"
	"github.com/reeper316099/pathogenexplorer/internal/netlayer"
	"github.com/reeper316099/pathogenexplorer/internal/safety"
	"github.com/reeper316099/pathogenexplorer/internal/sources"
)

// Source names.
const (
	SourceKey   = "medlineplus"
	SourceName  = "MedlinePlus (U.S. National Library of Medicine)"
	License     = "Public domain (U.S. government work)"
	Attribution = "Courtesy of MedlinePlus from the National Library of Medicine"
	base        = "https://connect.medlineplus.gov/service"
)

// icdRE mirrors the Wikidata parser's check; codes failing it are never sent.
var icdRE = regexp.MustCompile(`^[A-Z][0-9][0-9A-Z](\.[0-9A-Z]{1,4})?$`)

// generalTopics are broad pages a specific code sometimes maps to; they are labeled as general.
var generalTopics = map[string]bool{
	"Parasitic Diseases": true, "Bacterial Infections": true, "Viral Infections": true,
	"Fungal Infections": true, "Infections": true,
}

// ConnectURL builds the request for one ICD-10-CM code, or "" if the code is malformed.
func ConnectURL(code string) string {
	if !icdRE.MatchString(code) {
		return ""
	}
	v := url.Values{
		"mainSearchCriteria.v.cs":             {"2.16.840.1.113883.6.90"}, // the ICD-10-CM code system
		"mainSearchCriteria.v.c":              {code},
		"knowledgeResponseType":               {"application/json"},
		"informationRecipient.languageCode.c": {"en"},
	}
	return base + "?" + v.Encode()
}

// Topic is one parsed health topic.
type Topic struct {
	Code          string
	Title         string
	URL           string
	Overview      []string // safe paragraphs, plain text
	TreatmentLead string   // "" if the section is missing or the sentence failed the filter
	IsGeneral     bool
	Meta          sources.Meta
}

// Client calls MedlinePlus Connect.
type Client struct {
	get sources.Getter
	log *diag.Logger
}

// New creates a client.
func New(g sources.Getter, log *diag.Logger) *Client { return &Client{get: g, log: log} }

// ByICD10CM returns the topics for a code (usually zero or one).
func (c *Client) ByICD10CM(ctx context.Context, code string) ([]Topic, error) {
	u := ConnectURL(code)
	if u == "" {
		return nil, nil
	}
	res, err := c.get.Get(ctx, SourceKey, netlayer.Request{Method: http.MethodGet, URL: u, Header: map[string]string{"Accept": "application/json"}})
	if err != nil {
		return nil, err
	}
	topics, err := Parse(c.log, u, res.Body)
	for i := range topics {
		topics[i].Code = code
		topics[i].Meta = sources.MetaOf(u, res)
	}
	return topics, err
}

type wireText struct {
	Value string `json:"_value"`
}

// otherNIHSite reports whether href is an https page on a nih.gov host.
func otherNIHSite(href string) bool {
	u, err := url.Parse(href)
	return err == nil && u.Scheme == "https" && strings.HasSuffix(u.Hostname(), ".nih.gov")
}

// Parse decodes the Connect JSON feed and extracts safe text from each entry.
func Parse(log *diag.Logger, u string, body []byte) ([]Topic, error) {
	var w struct {
		Feed *struct {
			Entry []struct {
				Title wireText `json:"title"`
				Link  []struct {
					Href string `json:"href"`
				} `json:"link"`
				Summary wireText `json:"summary"`
			} `json:"entry"`
		} `json:"feed"`
	}
	if err := sources.Decode(log, SourceKey, u, body, &w); err != nil {
		return nil, err
	}
	if w.Feed == nil {
		return nil, sources.Drift(log, SourceKey, u, "missing feed")
	}
	var out []Topic
	for _, e := range w.Feed.Entry {
		if e.Title.Value == "" || len(e.Link) == 0 {
			return nil, sources.Drift(log, SourceKey, u, "entry without title or link")
		}
		// Connect also lists related pages on other NIH sites (e.g. niddk.nih.gov). Those are not
		// MedlinePlus content, so they are left out and the MedlinePlus entries are still used.
		// A link anywhere else means the response is not what we think it is.
		if !strings.HasPrefix(e.Link[0].Href, "https://medlineplus.gov/") {
			if otherNIHSite(e.Link[0].Href) {
				continue
			}
			return nil, sources.Drift(log, SourceKey, u, "entry linking outside medlineplus.gov and nih.gov")
		}
		secs, err := Sections(e.Summary.Value)
		if err != nil {
			return nil, sources.Drift(log, SourceKey, u, "summary HTML: "+err.Error())
		}
		t := Topic{Title: e.Title.Value, URL: e.Link[0].Href, IsGeneral: generalTopics[e.Title.Value]}
		if len(secs) > 0 {
			for _, p := range secs[0].Paragraphs {
				if len(t.Overview) == 2 {
					break
				}
				if safety.ParagraphOK(p) {
					t.Overview = append(t.Overview, p)
				}
			}
		}
		for _, s := range secs {
			if strings.Contains(strings.ToLower(s.Heading), "treat") && len(s.Paragraphs) > 0 {
				lead := safety.FirstSentence(s.Paragraphs[0])
				if safety.TreatmentSentenceOK(lead) {
					t.TreatmentLead = lead
				}
				break
			}
		}
		out = append(out, t)
	}
	return out, nil
}

// Section is a heading and its paragraphs as plain text.
type Section struct {
	Heading    string
	Paragraphs []string
}

// Sections walks the HTML tree: each <h3> starts a section; text inside <p> and <li> becomes
// paragraphs. Text before the first <h3> forms a section with an empty heading.
func Sections(fragment string) ([]Section, error) {
	nodes, err := html.ParseFragment(strings.NewReader(fragment), &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div})
	if err != nil {
		return nil, err
	}
	var secs []Section
	cur := func() *Section {
		if len(secs) == 0 {
			secs = append(secs, Section{})
		}
		return &secs[len(secs)-1]
	}
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch n.DataAtom {
			case atom.H1, atom.H2, atom.H3, atom.H4:
				secs = append(secs, Section{Heading: textOf(n)})
				return
			case atom.P, atom.Li:
				if t := textOf(n); t != "" {
					s := cur()
					s.Paragraphs = append(s.Paragraphs, t)
				}
				return
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	for _, n := range nodes {
		walk(n)
	}
	// Drop an empty leading section created only by stray whitespace.
	if len(secs) > 0 && secs[0].Heading == "" && len(secs[0].Paragraphs) == 0 {
		secs = secs[1:]
	}
	return secs, nil
}

// textOf concatenates all text under n and collapses whitespace.
func textOf(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return strings.Join(strings.Fields(b.String()), " ")
}
