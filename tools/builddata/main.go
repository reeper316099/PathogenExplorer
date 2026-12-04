// Command builddata gathers a full profile for every organism on the curated starting list from
// the LIVE sources, using the same builder the app uses, and writes data/builtin.json.gz.
//
// It is polite (the app's own per-host rate limits) and resumable: each finished organism is saved
// under scratch/builtin, so a re-run only gathers what is missing. An organism whose profile still
// has a failed section after several tries is LEFT OUT (the app then fetches it live) and listed in
// the report, so the shipped data never contains a hole caused by a bad moment on the network.
//
//	go run ./tools/builddata
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/reeper316099/pathogenexplorer/internal/builtin"
	"github.com/reeper316099/pathogenexplorer/internal/cache"
	"github.com/reeper316099/pathogenexplorer/internal/diag"
	"github.com/reeper316099/pathogenexplorer/internal/fetch"
	"github.com/reeper316099/pathogenexplorer/internal/model"
	"github.com/reeper316099/pathogenexplorer/internal/netlayer"
	"github.com/reeper316099/pathogenexplorer/internal/profile"
	"github.com/reeper316099/pathogenexplorer/internal/safety"
	"github.com/reeper316099/pathogenexplorer/internal/seed"
	"github.com/reeper316099/pathogenexplorer/internal/version"
)

const (
	outFile  = "data/builtin.json.gz"
	workDir  = "scratch/builtin"
	attempts = 4
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

// run gathers, checks, packs and reports.
func run() error {
	raw, err := os.ReadFile("data/seed-pathogens.json")
	if err != nil {
		return err
	}
	sd, err := seed.Load(raw)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(workDir, 0o750); err != nil {
		return err
	}
	c, err := cache.Open(filepath.Join(workDir, "cache"), 2<<30, nil)
	if err != nil {
		return err
	}
	client := netlayer.New(netlayer.Options{UserAgent: version.UserAgent(), MaxRetryWait: 2 * time.Minute})
	builder := profile.NewBuilder(fetch.New(client, c), diag.New(filepath.Join(workDir, "diagnostics.log")), sd)

	var done []model.PathogenProfile
	var skipped []string
	for i, e := range sd.File.Entries {
		id, err := model.NewTaxonID(e.TaxID)
		if err != nil {
			return fmt.Errorf("seed entry %q: %w", e.ScientificName, err)
		}
		path := filepath.Join(workDir, id.String()+".json")
		p, ok := saved(path)
		var why string
		if !ok {
			p, why = gather(builder, id)
			if why == "" {
				data, err := json.Marshal(p)
				if err != nil {
					return err
				}
				if err := os.WriteFile(path, data, 0o600); err != nil { //nolint:gosec // path is workDir plus a digits-only taxon ID
					return err
				}
			}
		}
		if why == "" {
			why = unsafe(p)
		}
		if why != "" {
			skipped = append(skipped, fmt.Sprintf("%s (taxon %s): %s", e.ScientificName, id, why))
			fmt.Printf("[%3d/%d] SKIP %s: %s\n", i+1, len(sd.File.Entries), e.ScientificName, why)
			continue
		}
		clean, err := freshFlags(p)
		if err != nil {
			return err
		}
		done = append(done, clean)
		fmt.Printf("[%3d/%d] ok   %s (%d/%d fields)\n", i+1, len(sd.File.Entries), e.ScientificName, p.Coverage.Filled, p.Coverage.Applicable)
	}
	sort.Slice(done, func(i, j int) bool { return done[i].TaxonID < done[j].TaxonID })

	var buf bytes.Buffer
	f := builtin.File{Version: builtin.FileVersion, GatheredAt: time.Now().UTC().Format(time.RFC3339), AppVersion: version.Version, Profiles: done}
	if err := builtin.Encode(&buf, f); err != nil {
		return err
	}
	if _, err := builtin.Load(buf.Bytes()); err != nil {
		return fmt.Errorf("the packed file does not load: %w", err)
	}
	if err := os.WriteFile(outFile, buf.Bytes(), 0o644); err != nil { //nolint:gosec // a source file in the repository
		return err
	}
	return report(f, len(sd.File.Entries), buf.Len(), skipped)
}

// saved reads an earlier run's result.
func saved(path string) (model.PathogenProfile, bool) {
	data, err := os.ReadFile(path) //nolint:gosec // our own work directory
	if err != nil {
		return model.PathogenProfile{}, false
	}
	var p model.PathogenProfile
	if json.Unmarshal(data, &p) != nil || p.TaxonID == 0 {
		return model.PathogenProfile{}, false
	}
	return p, true
}

// gather builds one profile, retrying while any section fails. Sections that already succeeded
// come from the work cache, so a retry only repeats the failed requests.
func gather(b *profile.Builder, id model.TaxonID) (model.PathogenProfile, string) {
	why := ""
	for try := 1; try <= attempts; try++ {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		p, err := b.Build(ctx, id)
		cancel()
		switch {
		case err != nil:
			why = err.Error()
		case p.TaxonID != id:
			return p, fmt.Sprintf("NCBI now reports taxon %s instead; update the seed list", p.TaxonID)
		case len(p.Errors) > 0:
			var parts []string
			for _, e := range p.Errors {
				parts = append(parts, e.Section+": "+e.Kind)
			}
			why = strings.Join(parts, ", ")
		default:
			return p, ""
		}
		if try < attempts {
			time.Sleep(time.Duration(try) * 20 * time.Second)
		}
	}
	return model.PathogenProfile{}, why
}

// freshFlags clears the "came from the cache" marks. A resumed or retried gather reads some
// answers from its own work cache minutes after downloading them; for the shipped data they are
// simply what was gathered (the fetch time on each value is kept).
func freshFlags(p model.PathogenProfile) (model.PathogenProfile, error) {
	data, err := json.Marshal(p)
	if err != nil {
		return p, err
	}
	data = bytes.ReplaceAll(data, []byte(`"fromCache":true`), []byte(`"fromCache":false`))
	var out model.PathogenProfile
	return out, json.Unmarshal(data, &out)
}

// unsafe re-checks the treatment rules on what is about to be shipped.
func unsafe(p model.PathogenProfile) string {
	if !p.Treatment.BannerRequired {
		return "treatment banner flag missing"
	}
	for _, s := range p.Treatment.Summaries {
		if !safety.TreatmentSentenceOK(s.Value.Text) {
			return "a treatment sentence fails the safety filter"
		}
	}
	return ""
}

// report writes the human-readable record of what was gathered.
func report(f builtin.File, wanted, size int, skipped []string) error {
	var b strings.Builder
	fmt.Fprintf(&b, "# Built-in data\n\nGathered LIVE at %s by `go run ./tools/builddata` (app %s).\n\n", f.GatheredAt, f.AppVersion)
	fmt.Fprintf(&b, "- Organisms included: **%d of %d** on the curated list\n- Packed size: %d KB\n- Left out: %d\n", len(f.Profiles), wanted, size/1024, len(skipped))
	if len(skipped) > 0 {
		b.WriteString("\n## Left out (the app fetches these live)\n\n")
		for _, s := range skipped {
			b.WriteString("- " + s + "\n")
		}
	}
	name := "docs/verification/builtin-data-" + f.GatheredAt[:10] + ".md"
	fmt.Printf("\n%d of %d organisms, %d KB -> %s; report: %s\n", len(f.Profiles), wanted, size/1024, outFile, name)
	return os.WriteFile(name, []byte(b.String()), 0o644) //nolint:gosec // documentation
}
