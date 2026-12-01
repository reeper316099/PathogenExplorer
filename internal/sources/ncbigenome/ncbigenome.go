// Package ncbigenome reads genome assembly summaries from NCBI Datasets v2.
//
// Which assemblies count as "the genome" (rule, also in ALGORITHMS.md):
//   - Cellular organisms: assemblies NCBI flags as reference genomes (filters.reference_only=true).
//   - Viruses: RefSeq assemblies (filters.assembly_source=refseq), because NCBI does not flag
//     virus reference genomes and each RefSeq virus genome is a curated representative.
//   - If several assemblies match (E. coli has two reference genomes; Influenza A has 7 RefSeq
//     strains), all are shown side by side. None is picked as "the" value.
//   - If none match, genome size is "not available" (e.g. Dientamoeba fragilis has no assembly).
package ncbigenome

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/reeper316099/pathogenexplorer/internal/diag"
	"github.com/reeper316099/pathogenexplorer/internal/model"
	"github.com/reeper316099/pathogenexplorer/internal/netlayer"
	"github.com/reeper316099/pathogenexplorer/internal/sources"
)

// Source names.
const (
	SourceKey  = "ncbi"
	SourceName = "NCBI Datasets (genome assemblies)"
	License    = "NCBI places no restrictions on use; courtesy of the U.S. National Library of Medicine"
	base       = "https://api.ncbi.nlm.nih.gov/datasets/v2"
	// PageSize is how many matching assemblies we fetch and show.
	PageSize = 10
)

// Levels are NCBI's assembly levels, most to least complete.
var Levels = []string{"complete_genome", "chromosome", "scaffold", "contig"}

// Rule says how assemblies were chosen; its text is shown in the Genome tab.
type Rule string

// The two rules.
const (
	RuleReference Rule = "NCBI reference genome(s)"
	RuleRefSeq    Rule = "NCBI RefSeq virus genome(s)"
)

// RuleFor picks the rule by group.
func RuleFor(g model.Group) Rule {
	if g == model.GroupVirus {
		return RuleRefSeq
	}
	return RuleReference
}

// AssembliesURL returns the report URL for a taxon under a rule.
func AssembliesURL(id model.TaxonID, r Rule) string {
	q := "filters.reference_only=true"
	if r == RuleRefSeq {
		q = "filters.assembly_source=refseq"
	}
	return fmt.Sprintf("%s/genome/taxon/%s/dataset_report?%s&page_size=%d", base, id, q, PageSize)
}

// LevelCountURL asks only for the count of assemblies at one level.
func LevelCountURL(id model.TaxonID, level string) string {
	return fmt.Sprintf("%s/genome/taxon/%s/dataset_report?filters.assembly_level=%s&page_size=1&returned_content=ASSM_ACC", base, id, level)
}

// PageURL is the NCBI page listing the taxon's genomes.
func PageURL(id model.TaxonID) string {
	return "https://www.ncbi.nlm.nih.gov/datasets/genome/?taxon=" + id.String()
}

// AssemblyPageURL is the NCBI page for one assembly.
func AssemblyPageURL(acc string) string {
	return "https://www.ncbi.nlm.nih.gov/datasets/genome/" + acc + "/"
}

type wireAssembly struct {
	Accession string `json:"accession"`
	Organism  struct {
		Name string `json:"organism_name"`
	} `json:"organism"`
	Info struct {
		Level    string `json:"assembly_level"`
		Category string `json:"refseq_category"`
	} `json:"assembly_info"`
	Stats struct {
		TotalLength string   `json:"total_sequence_length"`
		GCCount     string   `json:"gc_count"`
		ATGCCount   string   `json:"atgc_count"`
		GCPercent   *float64 `json:"gc_percent"`
		Chromosomes int      `json:"total_number_of_chromosomes"`
		Organelles  int      `json:"number_of_organelles"`
	} `json:"assembly_stats"`
}

// Report is a parsed genome dataset_report page.
type Report struct {
	Total      int
	Assemblies []model.Assembly
	Meta       sources.Meta
}

// Client calls the genome endpoints.
type Client struct {
	get sources.Getter
	log *diag.Logger
}

// New creates a client.
func New(g sources.Getter, log *diag.Logger) *Client { return &Client{get: g, log: log} }

// Assemblies fetches the assemblies selected by the rule.
func (c *Client) Assemblies(ctx context.Context, id model.TaxonID, r Rule) (Report, error) {
	u := AssembliesURL(id, r)
	res, err := c.get.Get(ctx, SourceKey, netlayer.Request{Method: http.MethodGet, URL: u, Header: map[string]string{"Accept": "application/json"}})
	if err != nil {
		return Report{}, err
	}
	rep, err := ParseReport(c.log, u, res.Body)
	rep.Meta = sources.MetaOf(u, res)
	return rep, err
}

// LevelCount fetches the number of assemblies at one level.
func (c *Client) LevelCount(ctx context.Context, id model.TaxonID, level string) (int64, sources.Meta, error) {
	u := LevelCountURL(id, level)
	res, err := c.get.Get(ctx, SourceKey, netlayer.Request{Method: http.MethodGet, URL: u, Header: map[string]string{"Accept": "application/json"}})
	if err != nil {
		return 0, sources.Meta{}, err
	}
	var w struct {
		Total *int64 `json:"total_count"`
	}
	if err := sources.Decode(c.log, SourceKey, u, res.Body, &w); err != nil {
		return 0, sources.Meta{}, err
	}
	if w.Total == nil {
		// NCBI omits total_count when nothing matches (verified with D. fragilis).
		return 0, sources.MetaOf(u, res), nil
	}
	return *w.Total, sources.MetaOf(u, res), nil
}

// ParseReport decodes a genome dataset_report. A missing reports array means zero assemblies.
func ParseReport(log *diag.Logger, u string, body []byte) (Report, error) {
	var w struct {
		Reports []wireAssembly `json:"reports"`
		Total   int            `json:"total_count"`
	}
	if err := sources.Decode(log, SourceKey, u, body, &w); err != nil {
		return Report{}, err
	}
	rep := Report{Total: w.Total}
	for _, a := range w.Reports {
		asm, err := convert(a)
		if err != nil {
			return Report{}, sources.Drift(log, SourceKey, u, err.Error())
		}
		rep.Assemblies = append(rep.Assemblies, asm)
	}
	return rep, nil
}

// convert validates one assembly and derives GC% from the base counts.
func convert(a wireAssembly) (model.Assembly, error) {
	if a.Accession == "" {
		return model.Assembly{}, fmt.Errorf("assembly without accession")
	}
	size, err := strconv.ParseInt(strings.TrimSpace(a.Stats.TotalLength), 10, 64)
	if err != nil || size <= 0 {
		return model.Assembly{}, fmt.Errorf("assembly %s: total_sequence_length %q", a.Accession, a.Stats.TotalLength)
	}
	out := model.Assembly{Accession: a.Accession, OrganismName: a.Organism.Name, Level: a.Info.Level,
		Category: a.Info.Category, SizeBp: size, GCReported: a.Stats.GCPercent, Sequences: a.Stats.Chromosomes,
		Organelles: a.Stats.Organelles}
	gc, gerr := strconv.ParseInt(a.Stats.GCCount, 10, 64)
	atgc, aerr := strconv.ParseInt(a.Stats.ATGCCount, 10, 64)
	if gerr == nil && aerr == nil && atgc > 0 && gc >= 0 && gc <= atgc {
		// NCBI rounds gc_percent to 0.5; the counts give the exact value.
		v := math.Round(float64(gc)/float64(atgc)*10000) / 100
		out.GCPercent = &v
	}
	return out, nil
}
