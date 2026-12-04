// Package livecheck is the "Current data" tab: for a built-in organism the user can ask one
// source for what it says today and see it next to what shipped with the app.
//
// Rules:
//   - Nothing is fetched until the user asks, one source at a time.
//   - Live data never changes the built-in data. It is only shown in this tab.
//   - The live answer goes through the same merge and safety rules as the built-in data.
//   - If any needed request fails, or only a saved copy could be had, the check FAILS. A bad
//     moment on the network is never reported as "the source removed this".
package livecheck

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/reeper316099/pathogenexplorer/internal/fetch"
	"github.com/reeper316099/pathogenexplorer/internal/model"
	"github.com/reeper316099/pathogenexplorer/internal/netlayer"
	"github.com/reeper316099/pathogenexplorer/internal/profile"
	"github.com/reeper316099/pathogenexplorer/internal/sources/bacdive"
	"github.com/reeper316099/pathogenexplorer/internal/sources/wikidata"
)

// Source is one card on the tab.
type Source struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Host  string `json:"host"`
	// Needs says what else has to be asked first, in plain words ("" = nothing but taxonomy).
	Needs string `json:"needs"`
}

// Sources lists the cards in display order.
var Sources = []Source{
	{"ncbiTaxonomy", "NCBI taxonomy: names and lineage", "api.ncbi.nlm.nih.gov", ""},
	{"ncbiGenome", "NCBI genome assemblies", "api.ncbi.nlm.nih.gov", ""},
	{"wikidata", "Wikidata: diseases, hosts, spread, vaccines", "query.wikidata.org", ""},
	{"wikipedia", "Wikipedia summary", "en.wikipedia.org", "Asks Wikidata first, to find the article."},
	{"medlineplus", "MedlinePlus patient pages and treatment", "connect.medlineplus.gov", "Asks Wikidata first, for the disease codes."},
	{"bacdive", "BacDive: Gram stain, shape, motility", "api.bacdive.dsmz.de", "Asks NCBI first, for the type strain number."},
}

// parts maps a source key to what must be built.
var parts = map[string]profile.Parts{
	"ncbiTaxonomy": {Names: true},
	"ncbiGenome":   {Genome: true},
	"wikidata":     {Organisms: true, Diseases: true},
	"wikipedia":    {Organisms: true, Summary: true},
	"medlineplus":  {Diseases: true, PatientInfo: true},
	"bacdive":      {Names: true, BacDive: true},
}

// Known reports whether key is a source.
func Known(key string) bool { _, ok := parts[key]; return ok }

// Applicable reports whether a source can say anything about this organism, and why not.
func Applicable(key string, p model.PathogenProfile) (bool, string) {
	if key == "bacdive" && (p.Group != model.GroupBacteria || p.Rank != "species") {
		return false, "BacDive only covers bacterial species."
	}
	return true, ""
}

// Field is one kind of fact, built-in next to live.
type Field struct {
	Label   string   `json:"label"`
	BuiltIn []string `json:"builtIn"`
	Live    []string `json:"live"`
	Differs bool     `json:"differs"`
}

// Status of a check.
const (
	StatusSame    = "same"
	StatusDiffers = "differs"
	StatusFailed  = "failed"
)

// Result is one completed check.
type Result struct {
	Source    string  `json:"source"`
	CheckedAt string  `json:"checkedAt"`
	Status    string  `json:"status"`
	Message   string  `json:"message"` // why it failed
	Fields    []Field `json:"fields"`
}

// Builder is the part of profile.Builder a check needs.
type Builder interface {
	BuildParts(ctx context.Context, id model.TaxonID, want profile.Parts) (model.PathogenProfile, error)
}

// Run asks one source live and compares it with the built-in profile. The returned error is only
// for bad arguments or cancellation; network trouble is a Result with StatusFailed.
func Run(ctx context.Context, b Builder, builtIn model.PathogenProfile, key string, now time.Time) (Result, error) {
	want, ok := parts[key]
	if !ok {
		return Result{}, errors.New("livecheck: unknown source " + key)
	}
	if ok, why := Applicable(key, builtIn); !ok {
		return Result{}, errors.New("livecheck: " + why)
	}
	res := Result{Source: key, CheckedAt: now.UTC().Format(time.RFC3339), Fields: []Field{}}
	var tr fetch.Tracker
	live, err := b.BuildParts(fetch.WithTracker(fetch.WithRefresh(ctx), &tr), builtIn.TaxonID, want)
	if ctx.Err() != nil {
		return Result{}, ctx.Err()
	}
	switch {
	case err != nil:
		res.Status, res.Message = StatusFailed, failure(netlayer.KindOf(err))
		return res, nil
	case len(live.Errors) > 0:
		res.Status, res.Message = StatusFailed, failure(netlayer.Kind(live.Errors[0].Kind))
		return res, nil
	case tr.KeptStale.Load() > 0:
		res.Status, res.Message = StatusFailed, failure(netlayer.KindNetworkDown)
		return res, nil
	}
	res.Status = StatusSame
	before, after := Facts(key, builtIn), Facts(key, live)
	for i, f := range before {
		field := Field{Label: f.Label, BuiltIn: f.Values, Live: after[i].Values}
		field.Differs = !sameSet(field.BuiltIn, field.Live)
		if field.Differs {
			res.Status = StatusDiffers
		}
		res.Fields = append(res.Fields, field)
	}
	return res, nil
}

// failure is the plain-words reason a check could not be done.
func failure(k netlayer.Kind) string {
	switch k {
	case netlayer.KindNetworkDown:
		return "Could not reach the source. Are you offline?"
	case netlayer.KindRateLimited:
		return "The source asked the app to slow down. Try again in a little while."
	case netlayer.KindTimeout:
		return "The source took too long to answer."
	case netlayer.KindServerError:
		return "The source is having problems right now."
	default:
		return "The source's answer could not be read."
	}
}

// Fact is the values one source gives for one kind of information.
type Fact struct {
	Label  string
	Values []string
}

// sameSet compares ignoring order and repeats.
func sameSet(a, b []string) bool {
	norm := func(s []string) []string {
		c := slices.Clone(s)
		slices.Sort(c)
		return slices.Compact(c)
	}
	return slices.Equal(norm(a), norm(b))
}

// Facts extracts what one source contributed to a profile. The labels and their order depend only
// on key, so two profiles can be compared position by position.
func Facts(key string, p model.PathogenProfile) []Fact {
	f := func(label string, values []string) Fact {
		if values == nil {
			values = []string{}
		}
		return Fact{label, values}
	}
	one := func(v string) []string {
		if v == "" {
			return nil
		}
		return []string{v}
	}
	sourced := func(list []model.Sourced[string], source string) []string {
		var out []string
		for _, v := range list {
			if source == "" || v.Prov.Source == source {
				out = append(out, v.Value)
			}
		}
		return out
	}
	switch key {
	case "ncbiTaxonomy":
		var common, syn, lin []string
		for _, c := range p.Names.Common {
			common = append(common, c.Value)
		}
		for _, s := range p.Names.Synonyms {
			syn = append(syn, s.Value.Name)
		}
		for _, n := range p.Lineage {
			lin = append(lin, n.Rank+": "+n.Name)
		}
		return []Fact{f("Scientific name", one(p.ScientificName.Value)), f("Rank", one(p.Rank)), f("Common names", common),
			f("Synonyms and former names", syn), f("Lineage", lin)}
	case "ncbiGenome":
		var asm, levels, all []string
		for _, a := range p.Genome.Assemblies {
			v := a.Value
			s := fmt.Sprintf("%s: %s, %d bp", v.Accession, strings.ReplaceAll(v.Level, "_", " "), v.SizeBp)
			if v.GCPercent != nil {
				s += fmt.Sprintf(", GC %.2f%%", *v.GCPercent)
			}
			asm = append(asm, s)
		}
		for _, c := range p.Genome.LevelCounts {
			levels = append(levels, fmt.Sprintf("%s: %d", strings.ReplaceAll(c.Value.Level, "_", " "), c.Value.Count))
		}
		if p.Genome.AllCount != nil {
			all = one(fmt.Sprint(p.Genome.AllCount.Value))
		}
		return []Fact{f("Reference assemblies", asm), f("All assemblies", all), f("Assemblies by level", levels)}
	case "wikidata":
		var diseases []string
		for _, d := range p.Diseases {
			s := d.Name
			if len(d.ICD10CM) > 0 {
				s += " (ICD-10-CM " + strings.Join(d.ICD10CM, ", ") + ")"
			}
			diseases = append(diseases, s)
		}
		return []Fact{f("Diseases", diseases), f("Hosts", sourced(p.Hosts, "")), f("Transmission", sourced(p.Transmission, "")),
			f("Body sites", sourced(p.Tissues, "")), f("Vaccines", sourced(p.Prevention.Vaccines, "")),
			f("Gram stain", sourced(p.Physical.GramStain, wikidata.SourceName)), f("Size", sourced(p.Physical.Size, wikidata.SourceName))}
	case "wikipedia":
		var sum []string
		if p.Summary != nil {
			sum = one(p.Summary.Value.Extract)
		}
		return []Fact{f("Summary", sum)}
	case "medlineplus":
		var pages, treat []string
		for _, d := range p.Diseases {
			for _, pi := range d.PatientInfo {
				pages = append(pages, pi.Value.Title+" ("+pi.Value.URL+")")
			}
		}
		for _, s := range p.Treatment.Summaries {
			treat = append(treat, s.Value.Disease+": "+s.Value.Text)
		}
		slices.Sort(pages)
		return []Fact{f("Patient pages", slices.Compact(pages)), f("Treatment sentences", treat)}
	case "bacdive":
		return []Fact{f("Gram stain", sourced(p.Physical.GramStain, bacdive.SourceName)), f("Cell shape", sourced(p.Physical.CellShape, bacdive.SourceName)),
			f("Motility", sourced(p.Physical.Motility, bacdive.SourceName)), f("Size", sourced(p.Physical.Size, bacdive.SourceName))}
	}
	return nil
}
