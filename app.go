package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/reeper316099/pathogenexplorer/internal/browse"
	"github.com/reeper316099/pathogenexplorer/internal/builtin"
	"github.com/reeper316099/pathogenexplorer/internal/cache"
	"github.com/reeper316099/pathogenexplorer/internal/compare"
	"github.com/reeper316099/pathogenexplorer/internal/export"
	"github.com/reeper316099/pathogenexplorer/internal/fetch"
	"github.com/reeper316099/pathogenexplorer/internal/library"
	"github.com/reeper316099/pathogenexplorer/internal/livecheck"
	"github.com/reeper316099/pathogenexplorer/internal/model"
	"github.com/reeper316099/pathogenexplorer/internal/netlayer"
	"github.com/reeper316099/pathogenexplorer/internal/opener"
	"github.com/reeper316099/pathogenexplorer/internal/profile"
	"github.com/reeper316099/pathogenexplorer/internal/resolve"
	"github.com/reeper316099/pathogenexplorer/internal/seed"
	"github.com/reeper316099/pathogenexplorer/internal/settings"
	"github.com/reeper316099/pathogenexplorer/internal/version"
)

// AppService is the ONLY Go type bound to the frontend. Every exported method becomes a callable
// TypeScript function, so the list is short and each method validates its arguments.
//
// Bound methods and why the frontend needs them:
//   - Search: find organisms by name, synonym, common name or taxon ID (search box).
//   - GetProfile: load one organism's profile (profile page). Records it in Recents.
//   - GetLibrary / ToggleFavorite: Recents and Favorites in the left rail; favorite star.
//   - GetCurrentData / CheckSource: the Current data tab (see app_current.go).
//   - GetDashboard / EditLibrary / RefreshOrganism: the home dashboard of saved organisms with
//     their sizes, nested folders, delete, and Refresh (see app_library.go).
//   - AppInfo: version, platform and contacted hosts (About page).
//   - NetStatus / SetOfflineMode / ClearCache: status bar, offline mode, Help > Clear cache.
//   - OpenExternal: open an allowlisted https link in the system browser.
//   - GetSettings / SetTheme: remember the theme.
//   - Compare: field-by-field comparison of two organisms (compare view).
//   - ExportComparisonCSV: save that comparison as CSV through the native save dialog.
//   - Browse / GetTree: offline browse views and lineage tree from the curated seed list.
//   - ExportProfileJSON: save a profile (with provenance) as JSON through the save dialog.
//   - GetCitation: a plain-text citation for a profile (copy to clipboard).
//   - PrintProfile: open the OS print dialog (its "Save as PDF" makes the PDF export).
type AppService struct {
	fetcher  *fetch.Fetcher
	cache    *cache.Cache
	settings *settings.Store
	library  *library.Store
	opener   *opener.Opener
	builder  *profile.Builder
	resolver *resolve.Resolver
	seed     *seed.Seed
	apiHosts []string
	// saveFile asks the user where to save (native dialog, filtered to one file type);
	// returns "" if they cancel.
	saveFile func(defaultName, filterLabel, pattern string) (string, error)
	// printWindow opens the native print dialog for the main window.
	printWindow func() error
	browse      browse.Overview
	tree        *browse.Node
	// pack is the data that ships with the app; checks remembers Current data results.
	pack   *builtin.Pack
	checks *livecheck.Store
}

// maxExportBytes caps any file the app writes.
const maxExportBytes = 5 << 20

// AppInfo is shown on the About page.
type AppInfo struct {
	BuiltInCount int      `json:"builtInCount"`
	BuiltInAt    string   `json:"builtInAt"`
	Name         string   `json:"name"`
	Version      string   `json:"version"`
	GoVersion    string   `json:"goVersion"`
	Platform     string   `json:"platform"`
	APIHosts     []string `json:"apiHosts"`
	SeedCount    int      `json:"seedCount"`
	SeedBuiltAt  string   `json:"seedBuiltAt"`
}

// NetStatus feeds the status bar.
type NetStatus struct {
	Offline       bool        `json:"offline"`
	ForcedOffline bool        `json:"forcedOffline"`
	Cache         cache.Stats `json:"cache"`
}

// UISettings is the subset of settings the frontend reads.
type UISettings struct {
	Theme string `json:"theme"`
}

// APIError is the typed error every bound method returns. Wails JSON-encodes it into the
// JavaScript error's `cause`, where zod validates it, so the UI can react to the kind
// (offline, rate limited, not found) instead of parsing message text.
type APIError struct {
	Kind          string `json:"kind"` // netlayer kind, "invalid_argument", "no_record" or "internal"
	Message       string `json:"message"`
	RetryAfterSec int    `json:"retryAfterSec"`
}

// Error implements error.
func (e *APIError) Error() string { return e.Message }

// apiError converts any internal error into an APIError with a friendly message.
func apiError(err error) *APIError {
	var ne *netlayer.Error
	if errors.As(err, &ne) {
		msgs := map[netlayer.Kind]string{
			netlayer.KindNetworkDown: "You appear to be offline and this isn't in the cache yet.",
			netlayer.KindRateLimited: "A data source asked us to slow down. Try again shortly.",
			netlayer.KindTimeout:     "A data source took too long to answer.",
			netlayer.KindServerError: "A data source is having problems right now.",
			netlayer.KindNotFound:    "The data source has no record for this.",
			netlayer.KindCanceled:    "Request canceled.",
		}
		msg := msgs[ne.Kind]
		if msg == "" {
			msg = "A data source returned something unexpected."
		}
		return &APIError{Kind: string(ne.Kind), Message: msg, RetryAfterSec: int(ne.RetryAfter.Seconds())}
	}
	if errors.Is(err, profile.ErrNoRecord) {
		return &APIError{Kind: "no_record", Message: "NCBI Taxonomy has no current record for this ID. It may have been deleted, or it was never assigned."}
	}
	if errors.Is(err, context.Canceled) {
		return &APIError{Kind: string(netlayer.KindCanceled), Message: "Request canceled."}
	}
	return &APIError{Kind: "internal", Message: err.Error()}
}

// invalid builds an invalid_argument error.
func invalid(msg string) *APIError { return &APIError{Kind: "invalid_argument", Message: msg} }

// newAppService wires the service. The API host list comes from the netlayer allowlist so the
// About page can never drift from what the code contacts.
func newAppService(f *fetch.Fetcher, c *cache.Cache, s *settings.Store, lib *library.Store, o *opener.Opener, b *profile.Builder, sd *seed.Seed,
	saveFile func(defaultName, filterLabel, pattern string) (string, error), printWindow func() error) (*AppService, error) {
	hosts := make([]string, 0, len(netlayer.DefaultPolicies()))
	for h := range netlayer.DefaultPolicies() {
		hosts = append(hosts, h)
	}
	sort.Strings(hosts)
	ov, err := browse.Build(sd)
	if err != nil {
		return nil, fmt.Errorf("build browse views: %w", err)
	}
	return &AppService{fetcher: f, cache: c, settings: s, library: lib, opener: o, builder: b,
		resolver: resolve.New(b.Tax, sd), seed: sd, apiHosts: hosts, saveFile: saveFile,
		printWindow: printWindow, browse: ov, tree: browse.Tree(sd), pack: builtin.Empty(),
		checks: livecheck.NewStore(filepath.Join(os.TempDir(), "pathogenexplorer-checks"))}, nil
}

// validGroup accepts "" (all groups) or one of the model groups.
func validGroup(g string) bool {
	if g == "" {
		return true
	}
	for _, x := range model.Groups {
		if string(x) == g {
			return true
		}
	}
	return false
}

// Search resolves a query to candidates. ctx is canceled by Wails when the frontend cancels the
// call (e.g. the user typed another letter), which cancels any in-flight requests.
func (a *AppService) Search(ctx context.Context, query string, group string) (resolve.Result, error) {
	if len(query) > 400 {
		return resolve.Result{}, invalid("Search text is too long.")
	}
	if !validGroup(group) {
		return resolve.Result{}, invalid("Unknown category.")
	}
	res, err := a.resolver.Resolve(ctx, query, model.Group(group))
	if err != nil {
		return resolve.Result{}, apiError(err)
	}
	return res, nil
}

// GetProfile loads the profile for a taxon ID and records it in Recents.
func (a *AppService) GetProfile(ctx context.Context, taxonID int64) (model.PathogenProfile, error) {
	id, err := model.NewTaxonID(taxonID)
	if err != nil {
		return model.PathogenProfile{}, invalid("That is not a valid NCBI taxon ID.")
	}
	p, err := a.buildProfile(ctx, id)
	if err != nil {
		return model.PathogenProfile{}, apiError(err)
	}
	if err := a.library.AddViewed(libraryItem(p)); err != nil {
		// The profile is still valid; failing to save it only affects the dashboard and Recents.
		p.Errors = append(p.Errors, model.SectionError{Section: "recents", Kind: "internal", Message: err.Error()})
	}
	return p, nil
}

// GetLibrary returns Recents and Favorites.
func (a *AppService) GetLibrary() library.Library {
	return a.library.Get()
}

// ToggleFavorite stars or unstars a previously viewed organism; returns the new state.
func (a *AppService) ToggleFavorite(taxonID int64) (bool, error) {
	id, err := model.NewTaxonID(taxonID)
	if err != nil {
		return false, invalid("That is not a valid NCBI taxon ID.")
	}
	on, err := a.library.ToggleFavorite(id)
	if err != nil {
		return false, invalid(err.Error())
	}
	return on, nil
}

// AppInfo returns static information about this build.
func (a *AppService) AppInfo() AppInfo {
	return AppInfo{Name: version.Name, Version: version.Version, GoVersion: runtime.Version(),
		Platform: runtime.GOOS + "/" + runtime.GOARCH, APIHosts: append([]string(nil), a.apiHosts...),
		SeedCount: len(a.seed.File.Entries), SeedBuiltAt: a.seed.File.GeneratedAt,
		BuiltInCount: a.pack.Len(), BuiltInAt: a.pack.GatheredAt()}
}

// NetStatus reports offline state and cache statistics.
func (a *AppService) NetStatus() NetStatus {
	return NetStatus{Offline: a.fetcher.Offline(), ForcedOffline: a.fetcher.ForcedOffline(), Cache: a.cache.Stats()}
}

// SetOfflineMode turns forced offline mode on or off.
func (a *AppService) SetOfflineMode(on bool) {
	a.fetcher.SetOffline(on)
}

// ClearCache deletes all cached API responses.
func (a *AppService) ClearCache() error {
	if err := a.cache.Clear(); err != nil {
		return apiError(err)
	}
	return nil
}

// OpenExternal opens url in the system browser if, and only if, it passes the opener allowlist.
func (a *AppService) OpenExternal(url string) error {
	if err := a.opener.Open(url); err != nil {
		return invalid(fmt.Sprintf("Link not opened: %v", err))
	}
	return nil
}

// GetSettings returns the UI-relevant settings.
func (a *AppService) GetSettings() UISettings {
	return UISettings{Theme: string(a.settings.Get().Theme)}
}

// SetTheme validates and stores the theme ("system", "light" or "dark").
func (a *AppService) SetTheme(theme string) error {
	switch settings.Theme(theme) {
	case settings.ThemeSystem, settings.ThemeLight, settings.ThemeDark:
		if err := a.settings.SetTheme(settings.Theme(theme)); err != nil {
			return apiError(err)
		}
		return nil
	default:
		return invalid("Unknown theme.")
	}
}

// buildPair loads two profiles concurrently (each benefits from the cache).
func (a *AppService) buildPair(ctx context.Context, idA, idB int64) (model.PathogenProfile, model.PathogenProfile, error) {
	ta, errA := model.NewTaxonID(idA)
	tb, errB := model.NewTaxonID(idB)
	if errA != nil || errB != nil {
		return model.PathogenProfile{}, model.PathogenProfile{}, invalid("Both sides need a valid NCBI taxon ID.")
	}
	type res struct {
		p   model.PathogenProfile
		err error
	}
	ch := make(chan res, 1)
	go func() {
		p, err := a.buildProfile(ctx, tb)
		ch <- res{p, err}
	}()
	pa, err := a.buildProfile(ctx, ta)
	rb := <-ch
	if err != nil {
		return model.PathogenProfile{}, model.PathogenProfile{}, apiError(err)
	}
	if rb.err != nil {
		return model.PathogenProfile{}, model.PathogenProfile{}, apiError(rb.err)
	}
	return pa, rb.p, nil
}

// Compare lines up two organisms field by field.
func (a *AppService) Compare(ctx context.Context, taxonA, taxonB int64) (compare.Comparison, error) {
	pa, pb, err := a.buildPair(ctx, taxonA, taxonB)
	if err != nil {
		return compare.Comparison{}, err
	}
	return compare.Compare(pa, pb), nil
}

// ExportComparisonCSV saves the comparison as a CSV file chosen in the native save dialog.
// It returns the saved path, or "" if the user canceled. Only .csv files are written, and the
// size is capped.
func (a *AppService) ExportComparisonCSV(ctx context.Context, taxonA, taxonB int64) (string, error) {
	pa, pb, err := a.buildPair(ctx, taxonA, taxonB)
	if err != nil {
		return "", err
	}
	data, err := compare.CSV(compare.Compare(pa, pb), version.Version, time.Now())
	if err != nil {
		return "", apiError(err)
	}
	if len(data) > maxExportBytes {
		return "", invalid("The export is unexpectedly large and was not written.")
	}
	return a.writeExport(fmt.Sprintf("comparison-%d-%d.csv", pa.TaxonID, pb.TaxonID), "CSV file", ".csv", data)
}

// writeExport asks where to save via the native dialog, forces the expected extension, caps the
// size, and writes the file. Returns "" when the user cancels.
func (a *AppService) writeExport(defaultName, filterLabel, ext string, data []byte) (string, error) {
	if len(data) > maxExportBytes {
		return "", invalid("The export is unexpectedly large and was not written.")
	}
	path, err := a.saveFile(defaultName, filterLabel, "*"+ext)
	if err != nil {
		return "", apiError(err)
	}
	if path == "" {
		return "", nil // canceled
	}
	if !strings.EqualFold(filepath.Ext(path), ext) {
		path += ext
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return "", &APIError{Kind: "internal", Message: "Could not write the file: " + err.Error()}
	}
	return path, nil
}

// Browse returns the offline browse views (by group and by curated list).
func (a *AppService) Browse() browse.Overview {
	return a.browse
}

// GetTree returns the lineage tree of the curated list.
func (a *AppService) GetTree() *browse.Node {
	return a.tree
}

// GetCitation builds a citation string for a profile.
func (a *AppService) GetCitation(ctx context.Context, taxonID int64) (string, error) {
	id, err := model.NewTaxonID(taxonID)
	if err != nil {
		return "", invalid("That is not a valid NCBI taxon ID.")
	}
	p, err := a.buildProfile(ctx, id)
	if err != nil {
		return "", apiError(err)
	}
	return export.Citation(p, version.Version, time.Now()), nil
}

// ExportProfileJSON saves the full profile, with provenance and a licence notice, as JSON.
func (a *AppService) ExportProfileJSON(ctx context.Context, taxonID int64) (string, error) {
	id, err := model.NewTaxonID(taxonID)
	if err != nil {
		return "", invalid("That is not a valid NCBI taxon ID.")
	}
	p, err := a.buildProfile(ctx, id)
	if err != nil {
		return "", apiError(err)
	}
	data, err := export.JSON(p, version.Version, time.Now())
	if err != nil {
		return "", apiError(err)
	}
	return a.writeExport(fmt.Sprintf("profile-%d.json", p.TaxonID), "JSON file", ".json", data)
}

// PrintProfile opens the OS print dialog for the current window; the frontend has already laid
// out a print-only version of the whole profile. "Save as PDF" in that dialog makes the PDF.
func (a *AppService) PrintProfile() error {
	if err := a.printWindow(); err != nil {
		return apiError(err)
	}
	return nil
}
