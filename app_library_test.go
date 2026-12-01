package main

import (
	"context"
	"testing"
)

// findItem returns the dashboard item for a taxon ID.
func findItem(d Dashboard, id int64) (DashboardItem, bool) {
	for _, it := range d.Items {
		if int64(it.TaxonID) == id {
			return it, true
		}
	}
	return DashboardItem{}, false
}

func TestDashboardShowsSavedOrganismsWithSizes(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	for _, id := range []int64{562, 1280} {
		if _, err := svc.GetProfile(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	d := svc.GetDashboard()
	if len(d.Items) != 2 || d.Items[0].TaxonID != 1280 {
		t.Fatalf("most recently opened first: %+v", d.Items)
	}
	ec, _ := findItem(d, 562)
	if ec.Bytes <= 0 || ec.Entries < 3 || ec.DataFrom == "" || ec.Applicable == 0 || ec.Name != "Escherichia coli" {
		t.Fatalf("E. coli card: %+v", ec)
	}
	if d.CacheBytes < ec.Bytes || d.CacheMax <= 0 || d.Limits.MaxDepth != 6 {
		t.Fatalf("totals: %+v", d)
	}
}

func TestMergedIDIsSavedUnderTheCurrentIDWithItsData(t *testing.T) {
	svc, _ := newTestService(t)
	if _, err := svc.GetProfile(context.Background(), 469598); err != nil {
		t.Fatal(err)
	}
	d := svc.GetDashboard()
	it, ok := findItem(d, 562)
	if !ok || it.Bytes <= 0 {
		t.Fatalf("merged ID should be saved as 562 with its data counted: %+v", d.Items)
	}
	if _, ok := findItem(d, 469598); ok {
		t.Fatal("the old ID must not appear")
	}
}

func TestFoldersAndDeleteThroughEditLibrary(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	for _, id := range []int64{562, 1280} {
		if _, err := svc.GetProfile(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	d, err := svc.EditLibrary(LibraryOp{Kind: "createFolder", Name: "Bacteria I like"})
	if err != nil || len(d.Folders) != 1 {
		t.Fatalf("create: %v %+v", err, d.Folders)
	}
	fid := d.Folders[0].ID
	if d, err = svc.EditLibrary(LibraryOp{Kind: "moveItem", TaxonIDs: []int64{562}, To: fid}); err != nil {
		t.Fatal(err)
	}
	if it, _ := findItem(d, 562); len(it.FolderIDs) != 1 || it.FolderIDs[0] != fid {
		t.Fatalf("move: %+v", it)
	}
	before := svc.cache.Stats().Bytes
	sa, _ := findItem(d, 1280)

	// "Delete folder and everything inside" removes E. coli and its unshared data only.
	if d, err = svc.EditLibrary(LibraryOp{Kind: "deleteFolder", FolderID: fid, WithContents: true}); err != nil {
		t.Fatal(err)
	}
	if _, ok := findItem(d, 562); ok || len(d.Folders) != 0 {
		t.Fatalf("after delete: %+v", d)
	}
	if after := svc.cache.Stats().Bytes; after >= before {
		t.Fatalf("E. coli's data should be deleted: %d -> %d", before, after)
	}
	sa2, _ := findItem(d, 1280)
	// Each request names its own taxon, so these two share nothing; shared responses are covered
	// by the cache tests (TestDeleteTagKeepsSharedEntries).
	if sa2.Bytes != sa.Bytes || sa2.Entries != sa.Entries || sa2.Bytes <= 0 {
		t.Fatalf("S. aureus must be untouched: before %+v after %+v", sa, sa2)
	}
}

func TestEditLibraryRejectsBadRequests(t *testing.T) {
	svc, _ := newTestService(t)
	for name, op := range map[string]LibraryOp{
		"unknown kind":          {Kind: "dropTables"},
		"no name":               {Kind: "createFolder", Name: "  "},
		"missing parent":        {Kind: "createFolder", ParentID: "f42", Name: "x"},
		"path-like folder id":   {Kind: "renameFolder", FolderID: "../f1", Name: "x"},
		"bad taxon":             {Kind: "deleteItems", TaxonIDs: []int64{-5}},
		"unsaved taxon":         {Kind: "deleteItems", TaxonIDs: []int64{562}},
		"empty delete":          {Kind: "deleteItems"},
		"two taxa for one move": {Kind: "moveItem", TaxonIDs: []int64{1, 2}},
		"huge name":             {Kind: "createFolder", Name: string(make([]byte, 1000))},
	} {
		if _, err := svc.EditLibrary(op); apiKind(err) != "invalid_argument" {
			t.Errorf("%s: want invalid_argument, got %v", name, err)
		}
	}
}

func TestRefreshKeepsSavedDataWhenOffline(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	if _, err := svc.GetProfile(ctx, 562); err != nil {
		t.Fatal(err)
	}
	before, _ := findItem(svc.GetDashboard(), 562)
	svc.SetOfflineMode(true)
	res, err := svc.RefreshOrganism(ctx, 562)
	if err != nil {
		t.Fatal(err)
	}
	if res.Refreshed != 0 || res.Kept == 0 || res.Item.Bytes != before.Bytes {
		t.Fatalf("offline refresh must keep the saved copy: %+v", res)
	}
	svc.SetOfflineMode(false)
	res, err = svc.RefreshOrganism(ctx, 562)
	if err != nil || res.Refreshed == 0 || res.Kept != 0 {
		t.Fatalf("online refresh should download again: %+v %v", res, err)
	}
	if _, err := svc.RefreshOrganism(ctx, 1280); apiKind(err) != "invalid_argument" {
		t.Fatalf("refreshing an unsaved organism must be rejected: %v", err)
	}
}
