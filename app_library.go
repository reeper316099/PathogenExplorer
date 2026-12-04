package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/reeper316099/pathogenexplorer/internal/cache"
	"github.com/reeper316099/pathogenexplorer/internal/fetch"
	"github.com/reeper316099/pathogenexplorer/internal/library"
	"github.com/reeper316099/pathogenexplorer/internal/model"
)

// DashboardItem is one saved organism on the dashboard: what the library knows about it plus
// what it occupies in the cache.
type DashboardItem struct {
	library.Item
	Bytes       int64 `json:"bytes"`
	SharedBytes int64 `json:"sharedBytes"`
	Entries     int   `json:"entries"`
	// DataFrom is when the oldest saved response was downloaded ("" if nothing is saved).
	DataFrom string `json:"dataFrom"`
	// OutOfDate is true when some saved data is past its source's freshness period. Nothing is
	// refreshed or deleted automatically; the user decides when to press Refresh.
	OutOfDate bool `json:"outOfDate"`
	// BuiltIn means the organism's profile ships with the app; any saved data is only from
	// checks on the Current data tab.
	BuiltIn bool `json:"builtIn"`
}

// Dashboard is the home page: saved organisms, folders, and cache totals.
type Dashboard struct {
	Items      []DashboardItem  `json:"items"`
	Folders    []library.Folder `json:"folders"`
	CacheBytes int64            `json:"cacheBytes"`
	CacheMax   int64            `json:"cacheMax"`
	Limits     DashboardLimits  `json:"limits"`
}

// DashboardLimits lets the UI explain the rules without hard-coding them.
type DashboardLimits struct {
	MaxDepth      int `json:"maxDepth"`
	MaxFolderName int `json:"maxFolderName"`
}

// LibraryOp is one change to the saved organisms or folders. Kind selects which fields are used:
//
//	createFolder    ParentID, Name
//	renameFolder    FolderID, Name
//	moveFolder      FolderID, ParentID ("" = top level)
//	deleteFolder    FolderID, WithContents
//	setItemFolders  TaxonIDs (exactly one), FolderIDs
//	moveItem        TaxonIDs (exactly one), From, To ("" = top level)
//	deleteItems     TaxonIDs (one or more)
type LibraryOp struct {
	Kind         string   `json:"kind"`
	FolderID     string   `json:"folderId"`
	ParentID     string   `json:"parentId"`
	Name         string   `json:"name"`
	TaxonIDs     []int64  `json:"taxonIds"`
	FolderIDs    []string `json:"folderIds"`
	From         string   `json:"from"`
	To           string   `json:"to"`
	WithContents bool     `json:"withContents"`
}

// maxOpTaxa bounds a single delete.
const maxOpTaxa = library.MaxItems

// RefreshResult says what a Refresh did.
type RefreshResult struct {
	Item DashboardItem `json:"item"`
	// Refreshed is the number of responses downloaded again; Kept is how many saved copies were
	// kept because the network failed for them.
	Refreshed int64 `json:"refreshed"`
	Kept      int64 `json:"kept"`
}

// taxonTag is the cache tag for an organism.
func taxonTag(id model.TaxonID) string { return id.String() }

// buildProfile builds a profile, tagging every response it uses with the organism, so the
// dashboard can report sizes. When NCBI has merged the requested ID into another, the tags move
// to the current ID.
//
// A built-in organism is answered from the shipped data without any network request.
func (a *AppService) buildProfile(ctx context.Context, id model.TaxonID) (model.PathogenProfile, error) {
	if p, ok := a.builtInProfile(id); ok {
		return p, nil
	}
	p, err := a.builder.Build(a.tagged(ctx, id), id)
	if err != nil {
		return p, err
	}
	if p.TaxonID != id {
		// Only the dashboard's size figures depend on this; the profile itself is fine.
		_ = a.cache.Retag(taxonTag(id), taxonTag(p.TaxonID)) // best effort, see above
	}
	// An old (merged) ID can turn out to be a built-in organism: show the shipped data, with the
	// note that explains the redirect.
	if bp, ok := a.builtInProfile(p.TaxonID); ok {
		for _, n := range p.Notes {
			if n.Kind == "merged" {
				bp.Notes = append([]model.TaxonNote{n}, bp.Notes...)
			}
		}
		return bp, nil
	}
	return p, nil
}

// tagged marks the requests made with ctx as belonging to an organism.
func (a *AppService) tagged(ctx context.Context, id model.TaxonID) context.Context {
	return fetch.WithTag(ctx, taxonTag(id))
}

// builtInProfile returns the shipped profile for id, marked as such.
func (a *AppService) builtInProfile(id model.TaxonID) (model.PathogenProfile, bool) {
	p, ok := a.pack.Profile(id)
	if ok {
		p.BuiltIn = &model.BuiltInInfo{GatheredAt: a.pack.GatheredAt()}
	}
	return p, ok
}

// libraryItem is the library record for a freshly built profile.
func libraryItem(p model.PathogenProfile) library.Item {
	return library.Item{TaxonID: p.TaxonID, Name: p.ScientificName.Value, Group: p.Group, Rank: p.Rank,
		Filled: p.Coverage.Filled, Applicable: p.Coverage.Applicable}
}

// dashboard assembles the home page from the library and the cache.
func (a *AppService) dashboard() Dashboard {
	d := a.library.Snapshot()
	usage := a.cache.Usage()
	stats := a.cache.Stats()
	out := Dashboard{Items: make([]DashboardItem, 0, len(d.Items)), Folders: d.Folders,
		CacheBytes: stats.Bytes, CacheMax: stats.MaxBytes,
		Limits: DashboardLimits{MaxDepth: library.MaxDepth, MaxFolderName: library.MaxFolderName}}
	for _, it := range d.Items {
		di := dashboardItem(it, usage[taxonTag(it.TaxonID)])
		if a.pack.Has(it.TaxonID) {
			di.BuiltIn, di.OutOfDate, di.DataFrom = true, false, a.pack.GatheredAt()
		}
		out.Items = append(out.Items, di)
	}
	return out
}

// dashboardItem combines a library item with its cache usage.
func dashboardItem(it library.Item, u cache.TagUsage) DashboardItem {
	di := DashboardItem{Item: it, Bytes: u.Bytes, SharedBytes: u.SharedBytes, Entries: u.Entries, OutOfDate: u.Stale}
	if !u.OldestStoredAt.IsZero() {
		di.DataFrom = u.OldestStoredAt.UTC().Format(time.RFC3339)
	}
	return di
}

// GetDashboard returns the saved organisms, folders and sizes for the home page.
func (a *AppService) GetDashboard() Dashboard {
	return a.dashboard()
}

// EditLibrary applies one validated change and returns the updated dashboard. Deleting
// organisms (directly, or with "delete folder and everything inside") also deletes their saved
// data, except responses another saved organism still uses.
func (a *AppService) EditLibrary(op LibraryOp) (Dashboard, error) {
	if len(op.TaxonIDs) > maxOpTaxa || len(op.FolderIDs) > library.MaxFolders || len(op.Name) > 4*library.MaxFolderName {
		return Dashboard{}, invalid("That request is too large.")
	}
	ids := make([]model.TaxonID, 0, len(op.TaxonIDs))
	for _, raw := range op.TaxonIDs {
		id, err := model.NewTaxonID(raw)
		if err != nil {
			return Dashboard{}, invalid("That is not a valid NCBI taxon ID.")
		}
		ids = append(ids, id)
	}
	one := func() (model.TaxonID, error) {
		if len(ids) != 1 {
			return 0, invalid("Choose exactly one organism.")
		}
		return ids[0], nil
	}
	var removed []model.TaxonID
	var err error
	switch op.Kind {
	case "createFolder":
		_, err = a.library.CreateFolder(op.ParentID, op.Name)
	case "renameFolder":
		err = a.library.RenameFolder(op.FolderID, op.Name)
	case "moveFolder":
		err = a.library.MoveFolder(op.FolderID, op.ParentID)
	case "deleteFolder":
		removed, err = a.library.DeleteFolder(op.FolderID, op.WithContents)
	case "setItemFolders":
		var id model.TaxonID
		if id, err = one(); err == nil {
			err = a.library.SetItemFolders(id, op.FolderIDs)
		}
	case "moveItem":
		var id model.TaxonID
		if id, err = one(); err == nil {
			err = a.library.MoveItem(id, op.From, op.To)
		}
	case "deleteItems":
		if len(ids) == 0 {
			return Dashboard{}, invalid("Choose at least one organism.")
		}
		if err = a.library.DeleteItems(ids); err == nil {
			removed = ids
		}
	default:
		return Dashboard{}, invalid("Unknown library change.")
	}
	if err != nil {
		var ae *APIError
		if errors.As(err, &ae) {
			return Dashboard{}, ae
		}
		if errors.Is(err, library.ErrInvalid) {
			return Dashboard{}, invalid(libraryMessage(err))
		}
		return Dashboard{}, apiError(err)
	}
	var cacheErrs []error
	for _, id := range removed {
		if _, derr := a.cache.DeleteTag(taxonTag(id)); derr != nil {
			cacheErrs = append(cacheErrs, derr)
		}
		if derr := a.checks.Delete(id); derr != nil {
			cacheErrs = append(cacheErrs, derr)
		}
	}
	if len(cacheErrs) > 0 {
		// The organisms are gone from the library; only some saved files could not be removed.
		return a.dashboard(), &APIError{Kind: "internal", Message: "Removed, but some saved data could not be deleted: " + errors.Join(cacheErrs...).Error()}
	}
	return a.dashboard(), nil
}

// libraryMessage strips the "invalid library request: " prefix for the UI.
func libraryMessage(err error) string {
	msg := err.Error()
	prefix := library.ErrInvalid.Error() + ": "
	if len(msg) > len(prefix) && msg[:len(prefix)] == prefix {
		return msg[len(prefix):]
	}
	return msg
}

// RefreshOrganism downloads a saved organism's data again. If the network fails for some
// responses, the saved copies are kept (and counted in Kept), never deleted.
func (a *AppService) RefreshOrganism(ctx context.Context, taxonID int64) (RefreshResult, error) {
	id, err := model.NewTaxonID(taxonID)
	if err != nil {
		return RefreshResult{}, invalid("That is not a valid NCBI taxon ID.")
	}
	saved := false
	for _, it := range a.library.Snapshot().Items {
		if it.TaxonID == id {
			saved = true
		}
	}
	if !saved {
		return RefreshResult{}, invalid("That organism is not saved.")
	}
	if a.pack.Has(id) {
		return RefreshResult{}, invalid("Built-in data does not change. Use the Current data tab to see what a source says today.")
	}
	var tr fetch.Tracker
	p, err := a.buildProfile(fetch.WithTracker(fetch.WithRefresh(ctx), &tr), id)
	if err != nil {
		return RefreshResult{}, apiError(err)
	}
	if err := a.library.AddViewed(libraryItem(p)); err != nil {
		return RefreshResult{}, apiError(fmt.Errorf("save refreshed organism: %w", err))
	}
	res := RefreshResult{Refreshed: tr.Network.Load(), Kept: tr.KeptStale.Load()}
	for _, di := range a.dashboard().Items {
		if di.TaxonID == p.TaxonID {
			res.Item = di
		}
	}
	return res, nil
}
