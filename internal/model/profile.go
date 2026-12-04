package model

// Group is the broad kind of organism used for browsing and for deciding which fields apply.
// "Protozoan" and "helminth" are traditional medical groupings, not taxonomic ranks; the rule for
// assigning them from NCBI's classification is written in ALGORITHMS.md.
type Group string

// The six groups.
const (
	GroupBacteria  Group = "bacteria"
	GroupVirus     Group = "virus"
	GroupFungus    Group = "fungus"
	GroupProtozoan Group = "protozoan"
	GroupHelminth  Group = "helminth"
	GroupOther     Group = "other"
)

// Groups lists every group in display order.
var Groups = []Group{GroupBacteria, GroupVirus, GroupFungus, GroupProtozoan, GroupHelminth, GroupOther}

// LineageNode is one step in the taxonomy from the root down to the organism.
type LineageNode struct {
	Rank    string  `json:"rank"`
	Name    string  `json:"name"`
	TaxonID TaxonID `json:"taxonId"`
}

// Synonym is an alternative scientific name from NCBI. Kind is "homotypic" (same type material,
// often a former name after reclassification), "heterotypic" (different type, judged the same
// taxon) or "informal".
type Synonym struct {
	Name      string `json:"name"`
	Authority string `json:"authority"`
	Kind      string `json:"kind"`
}

// Names groups every name the profile knows.
type Names struct {
	Common   []Sourced[string]  `json:"common"`
	Synonyms []Sourced[Synonym] `json:"synonyms"`
}

// ListMembership records that a curated public list names this organism.
type ListMembership struct {
	ListID   string `json:"listId"`
	Title    string `json:"title"`
	Version  string `json:"version"`
	Tier     string `json:"tier"`
	ListedAs string `json:"listedAs"`
	Citation string `json:"citation"`
	URL      string `json:"url"`
	// Via is set when the list names an ancestor (e.g. "Enterobacterales") rather than this taxon.
	Via *RankLevel `json:"via,omitempty"`
}

// Assembly summarizes one genome assembly chosen by the documented rule.
type Assembly struct {
	Accession    string   `json:"accession"`
	OrganismName string   `json:"organismName"`
	Level        string   `json:"level"`
	Category     string   `json:"category"` // e.g. "reference genome", or "" for RefSeq virus genomes
	SizeBp       int64    `json:"sizeBp"`
	GCPercent    *float64 `json:"gcPercent"`  // derived: gc_count / atgc_count * 100, rounded to 0.01; nil = not available
	GCReported   *float64 `json:"gcReported"` // NCBI's own field, rounded by NCBI to the nearest 0.5; nil = absent
	Sequences    int      `json:"sequences"`  // chromosomes/segments reported by NCBI
	// Organelles is how many organelle sequences (mitochondrion, apicoplast, ...) the assembly
	// has. NCBI Datasets' total length leaves them out (verified against E-utilities: T. gondii's
	// total differs by exactly its apicoplast), so the UI says so when this is above zero.
	Organelles int `json:"organelles"`
}

// LevelCount is how many assemblies NCBI lists at one assembly level.
type LevelCount struct {
	Level string `json:"level"`
	Count int64  `json:"count"`
}

// Genome is the Genome tab. Basis explains which rule picked the assemblies.
type Genome struct {
	Basis       string                `json:"basis"`
	Assemblies  []Sourced[Assembly]   `json:"assemblies"`
	Shown       int                   `json:"shown"`
	Total       int                   `json:"total"` // how many assemblies matched the rule (may exceed Shown)
	MolType     *Sourced[string]      `json:"molType,omitempty"`
	AllCount    *Sourced[int64]       `json:"allCount,omitempty"` // every assembly NCBI lists for the taxon
	LevelCounts []Sourced[LevelCount] `json:"levelCounts"`
}

// Physical holds structure fields; each list is empty when no verified source has a value.
type Physical struct {
	GramStain []Sourced[string] `json:"gramStain"`
	CellShape []Sourced[string] `json:"cellShape"`
	Motility  []Sourced[string] `json:"motility"`
	Size      []Sourced[string] `json:"size"` // verbatim as the source states it, e.g. "100 nanometre (diameter)"
}

// PatientInfo is the patient-level page for a disease (MedlinePlus).
type PatientInfo struct {
	Title     string `json:"title"`
	URL       string `json:"url"`
	Overview  string `json:"overview"`  // plain text of the first section, unchanged except whitespace
	IsGeneral bool   `json:"isGeneral"` // true when the code maps only to a broad topic (e.g. "Parasitic Diseases")
}

// Disease is one disease the organism causes, per Wikidata's "has cause" (P828).
type Disease struct {
	Name        string                 `json:"name"`
	WikidataID  string                 `json:"wikidataId"`
	ICD10CM     []string               `json:"icd10cm"`
	Routes      []Sourced[string]      `json:"routes"`
	Sites       []Sourced[string]      `json:"sites"`
	PatientInfo []Sourced[PatientInfo] `json:"patientInfo"`
	Prov        Provenance             `json:"prov"`
}

// LinkOut is a link to an authoritative page we do not copy text from.
type LinkOut struct {
	Label     string `json:"label"`
	URL       string `json:"url"`
	Publisher string `json:"publisher"`
}

// TreatmentSummary is one short sentence taken verbatim from a named source, only when it passed
// the treatment-safety filter (no numbers, doses, durations or schedules).
type TreatmentSummary struct {
	Text    string `json:"text"`
	Disease string `json:"disease"`
}

// Treatment is the Treatment & Prevention tab's treatment half. BannerRequired is always true;
// it exists in the data so a test can assert the UI never renders treatment without it.
type Treatment struct {
	BannerRequired bool                        `json:"bannerRequired"`
	Summaries      []Sourced[TreatmentSummary] `json:"summaries"`
	LinkOuts       []LinkOut                   `json:"linkOuts"`
}

// Prevention lists vaccines (crowd-sourced, Wikidata) and link-outs.
type Prevention struct {
	Vaccines []Sourced[string] `json:"vaccines"`
	LinkOuts []LinkOut         `json:"linkOuts"`
}

// TextSummary is a Wikipedia extract shown unmodified with attribution.
type TextSummary struct {
	Title   string `json:"title"`
	Extract string `json:"extract"`
}

// Conflict records that sources disagree; both values stay visible, none is picked.
type Conflict struct {
	Field  string            `json:"field"`
	Values []Sourced[string] `json:"values"`
}

// FieldStatus is one row of the coverage meter.
type FieldStatus struct {
	Field  string `json:"field"`
	Label  string `json:"label"`
	Tab    string `json:"tab"`
	Status string `json:"status"` // "filled", "notAvailable" or "notApplicable"
	// AtOtherRank is true when the value is known only at an ancestor (counted as filled, labeled).
	AtOtherRank bool `json:"atOtherRank"`
}

// Coverage is filled / applicable, with the per-field breakdown.
type Coverage struct {
	Filled     int           `json:"filled"`
	Applicable int           `json:"applicable"`
	PerField   []FieldStatus `json:"perField"`
}

// TaxonNote explains identity events: merged IDs, renamed organisms, rank caveats.
type TaxonNote struct {
	Kind string `json:"kind"` // "merged", "renamed", "noRank", "aboveSpecies"
	Text string `json:"text"`
}

// PathogenProfile is everything the profile page shows. Lists are never nil (empty = "not
// available"), so the frontend never has to distinguish null from [].
type PathogenProfile struct {
	// BuiltIn is set when this is the data that shipped with the app (nil = fetched live).
	BuiltIn        *BuiltInInfo          `json:"builtIn,omitempty"`
	TaxonID        TaxonID               `json:"taxonId"`
	Rank           string                `json:"rank"` // NCBI rank, or "no rank"
	ScientificName Sourced[string]       `json:"scientificName"`
	Authority      string                `json:"authority"`
	Group          Group                 `json:"group"`
	Names          Names                 `json:"names"`
	Lineage        []LineageNode         `json:"lineage"`
	LineageProv    Provenance            `json:"lineageProv"`
	Notes          []TaxonNote           `json:"notes"`
	PathogenLists  []ListMembership      `json:"pathogenLists"`
	Summary        *Sourced[TextSummary] `json:"summary,omitempty"`
	Genome         Genome                `json:"genome"`
	Physical       Physical              `json:"physical"`
	Hosts          []Sourced[string]     `json:"hosts"`
	Transmission   []Sourced[string]     `json:"transmission"`
	Tissues        []Sourced[string]     `json:"tissues"`
	RegionLinkOuts []LinkOut             `json:"regionLinkOuts"`
	Diseases       []Disease             `json:"diseases"`
	Treatment      Treatment             `json:"treatment"`
	Prevention     Prevention            `json:"prevention"`
	Coverage       Coverage              `json:"coverage"`
	Conflicts      []Conflict            `json:"conflicts"`
	Sources        []Provenance          `json:"sources"` // de-duplicated list for the sources drawer
	// Errors lists sections that could not be loaded (each panel shows its own retry button).
	Errors []SectionError `json:"errors"`
}

// BuiltInInfo says when shipped data was gathered.
type BuiltInInfo struct {
	GatheredAt string `json:"gatheredAt"`
}

// SectionError says one section failed to load and why, so the rest of the profile still shows.
type SectionError struct {
	Section string `json:"section"` // "genome", "wikidata", "summary", "patientInfo", "biology", "names"
	Kind    string `json:"kind"`    // netlayer kind ("network_down", "rate_limited", ...) or "bad_response"
	Message string `json:"message"`
}
