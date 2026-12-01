package model

// SourceKind tells the reader how much editorial control a source has. It is shown as a badge
// next to every value.
type SourceKind string

// The three kinds of source.
const (
	KindCurated      SourceKind = "curated"      // maintained by an expert organization (NCBI, NLM, DSMZ)
	KindCrowdsourced SourceKind = "crowdsourced" // anyone can edit (Wikidata, Wikipedia)
	KindDerived      SourceKind = "derived"      // computed by this app from sourced numbers (e.g. GC% from counts)
)

// Provenance says exactly where one value came from. Every displayed fact carries one.
type Provenance struct {
	Source    string     `json:"source"`    // human name, e.g. "NCBI Taxonomy"
	RecordID  string     `json:"recordId"`  // the source's own identifier, e.g. "562" or "Q25419"
	URL       string     `json:"url"`       // a page a person can open to check the value
	FetchedAt string     `json:"fetchedAt"` // RFC 3339 time the data was fetched
	Kind      SourceKind `json:"kind"`
	License   string     `json:"license"`          // e.g. "Public domain (U.S. government)", "CC0", "CC BY-SA 4.0"
	FromCache bool       `json:"fromCache"`        // served from the local cache
	Stale     bool       `json:"stale"`            // cache entry older than its TTL (offline fallback)
	Note      string     `json:"note,omitempty"`   // e.g. "derived: gc_count / atgc_count"
	AtRank    *RankLevel `json:"atRank,omitempty"` // set when the value is known only at another rank
}

// RankLevel identifies the taxon a value really belongs to when it is not the profile's taxon,
// e.g. disease data that Wikidata attaches to the genus Candida, not to Candida albicans.
type RankLevel struct {
	TaxonID TaxonID `json:"taxonId"`
	Name    string  `json:"name"`
	Rank    string  `json:"rank"`
}

// Sourced wraps any value with its provenance. Generic so one type covers strings, numbers and
// structs; Wails v3 generates a matching generic TypeScript type.
type Sourced[T any] struct {
	Value T          `json:"value"`
	Prov  Provenance `json:"prov"`
}

// Of is a small constructor that reads well at call sites: model.Of(v, prov).
func Of[T any](v T, p Provenance) Sourced[T] { return Sourced[T]{Value: v, Prov: p} }
