package storage

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	syncpkg "my-gotion/internal/sync"
)

func TestWorkspaceService(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "workspacesvc-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	dbPath := filepath.Join(tmpDir, "cache.db")

	// NewWorkspaceService takes the workspace root and derives pages/,
	// databases/ and assets/ beneath it.
	svc, err := NewWorkspaceService(tmpDir, dbPath)
	if err != nil {
		t.Fatalf("NewWorkspaceService failed: %v", err)
	}
	defer svc.Close()

	// 1. Create root page
	rootPage, err := svc.CreatePage("", "Personal Notes")
	if err != nil {
		t.Fatalf("CreatePage failed: %v", err)
	}
	if rootPage.Title != "Personal Notes" {
		t.Errorf("expected title 'Personal Notes', got %s", rootPage.Title)
	}

	// 2. Create child page
	childPage, err := svc.CreatePage(rootPage.ID, "To-Do List")
	if err != nil {
		t.Fatalf("CreatePage child failed: %v", err)
	}

	// 3. Verify tree structure
	tree, err := svc.GetPageTree()
	if err != nil {
		t.Fatalf("GetPageTree failed: %v", err)
	}
	if len(tree) != 1 {
		t.Fatalf("expected 1 root page, got %d", len(tree))
	}
	if len(tree[0].Children) != 1 {
		t.Fatalf("expected 1 child under root, got %d", len(tree[0].Children))
	}
	if tree[0].Children[0].Title != "To-Do List" {
		t.Errorf("expected child title 'To-Do List', got %s", tree[0].Children[0].Title)
	}

	// 4. Rename page
	if err := svc.RenamePage(childPage.ID, "Updated To-Do"); err != nil {
		t.Fatalf("RenamePage failed: %v", err)
	}
	updatedChild, err := svc.GetPage(childPage.ID)
	if err != nil {
		t.Fatalf("GetPage failed: %v", err)
	}
	if updatedChild.Title != "Updated To-Do" {
		t.Errorf("expected title 'Updated To-Do', got %s", updatedChild.Title)
	}

	// 4b. Test SavePageContent
	testBlocks := json.RawMessage(`{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Hello World"}]}]}`)
	if err := svc.SavePageContent(childPage.ID, testBlocks); err != nil {
		t.Fatalf("SavePageContent failed: %v", err)
	}
	pageWithContent, err := svc.GetPage(childPage.ID)
	if err != nil {
		t.Fatalf("GetPage failed: %v", err)
	}
	var expectedNorm, actualNorm bytes.Buffer
	_ = json.Compact(&expectedNorm, testBlocks)
	_ = json.Compact(&actualNorm, pageWithContent.Blocks)
	if expectedNorm.String() != actualNorm.String() {
		t.Errorf("expected blocks %s, got %s", expectedNorm.String(), actualNorm.String())
	}

	// 4c. Test SearchPages (FTS5)
	searchHits, err := svc.SearchPages("Hello")
	if err != nil {
		t.Fatalf("SearchPages failed: %v", err)
	}
	if len(searchHits) == 0 {
		t.Errorf("expected search hit for 'Hello', got 0")
	}

	// 4d. Test MovePage
	secondRoot, err := svc.CreatePage("", "Second Root")
	if err != nil {
		t.Fatalf("CreatePage secondRoot failed: %v", err)
	}
	if err := svc.MovePage(childPage.ID, secondRoot.ID, 50.0); err != nil {
		t.Fatalf("MovePage failed: %v", err)
	}
	movedTree, err := svc.GetPageTree()
	if err != nil {
		t.Fatalf("GetPageTree after move failed: %v", err)
	}
	var foundUnderSecond bool
	for _, r := range movedTree {
		if r.ID == secondRoot.ID && len(r.Children) == 1 && r.Children[0].ID == childPage.ID {
			foundUnderSecond = true
			break
		}
	}
	if !foundUnderSecond {
		t.Errorf("expected child page to be moved under second root")
	}

	// 4e. Test UploadAsset
	assetURL, err := svc.UploadAsset("sample.png", "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAA=");
	if err != nil {
		t.Fatalf("UploadAsset failed: %v", err)
	}
	if assetURL == "" {
		t.Errorf("expected non-empty asset URL")
	}

	// 5. Test RebuildIndex
	if err := svc.RebuildIndex(); err != nil {
		t.Fatalf("RebuildIndex failed: %v", err)
	}
	rebuiltTree, err := svc.GetPageTree()
	if err != nil {
		t.Fatalf("GetPageTree after rebuild failed: %v", err)
	}
	if len(rebuiltTree) != 2 {
		t.Fatalf("expected 2 root pages in rebuilt tree, got %d", len(rebuiltTree))
	}

	// 6. Delete child
	if err := svc.DeletePage(childPage.ID); err != nil {
		t.Fatalf("DeletePage failed: %v", err)
	}
	treeAfterDelete, err := svc.GetPageTree()
	if err != nil {
		t.Fatalf("GetPageTree failed: %v", err)
	}
	if len(treeAfterDelete[0].Children) != 0 {
		t.Errorf("expected 0 children after delete, got %d", len(treeAfterDelete[0].Children))
	}

	// 7. Test Database CRUD
	dbDoc, err := svc.CreateDatabase("Project Tracker")
	if err != nil {
		t.Fatalf("CreateDatabase failed: %v", err)
	}
	if dbDoc.Title != "Project Tracker" {
		t.Errorf("expected title 'Project Tracker', got %s", dbDoc.Title)
	}

	dbs, err := svc.ListDatabases()
	if err != nil || len(dbs) != 1 {
		t.Fatalf("ListDatabases failed: len=%d, err=%v", len(dbs), err)
	}

	// 8. Test Database Row CRUD
	rowProps := json.RawMessage(`{"status": true, "tags": "opt-1"}`)
	row, err := svc.CreateDatabaseRow(dbDoc.ID, "First Task", rowProps)
	if err != nil {
		t.Fatalf("CreateDatabaseRow failed: %v", err)
	}
	if row.Title != "First Task" {
		t.Errorf("expected row title 'First Task', got %s", row.Title)
	}

	rows, err := svc.GetDatabaseRows(dbDoc.ID, "", true)
	if err != nil || len(rows) != 1 {
		t.Fatalf("GetDatabaseRows failed: len=%d, err=%v", len(rows), err)
	}

	// Test UpdateDatabaseRowProperty
	updatedProps := json.RawMessage(`{"status": false, "tags": "opt-2"}`)
	if err := svc.UpdateDatabaseRowProperty(dbDoc.ID, row.ID, "Renamed Task", updatedProps); err != nil {
		t.Fatalf("UpdateDatabaseRowProperty failed: %v", err)
	}

	rowsAfterUpdate, err := svc.GetDatabaseRows(dbDoc.ID, "title", true)
	if err != nil || len(rowsAfterUpdate) != 1 || rowsAfterUpdate[0].Title != "Renamed Task" {
		t.Fatalf("GetDatabaseRows after update failed: %+v", rowsAfterUpdate)
	}

	// Test DeleteDatabaseRow
	if err := svc.DeleteDatabaseRow(dbDoc.ID, row.ID); err != nil {
		t.Fatalf("DeleteDatabaseRow failed: %v", err)
	}
	rowsAfterDelete, err := svc.GetDatabaseRows(dbDoc.ID, "", true)
	if err != nil || len(rowsAfterDelete) != 0 {
		t.Fatalf("expected 0 rows after delete, got %d", len(rowsAfterDelete))
	}

	// Test that row pages stay out of the page tree
	treeWithRows, err := svc.GetPageTree()
	if err != nil {
		t.Fatalf("GetPageTree failed: %v", err)
	}
	for _, node := range treeWithRows {
		if node.ID == row.ID {
			t.Errorf("database row page %s leaked into the page tree", row.ID)
		}
	}

	// Test DeleteDatabase
	if err := svc.DeleteDatabase(dbDoc.ID); err != nil {
		t.Fatalf("DeleteDatabase failed: %v", err)
	}
	dbsAfterDelete, err := svc.ListDatabases()
	if err != nil || len(dbsAfterDelete) != 0 {
		t.Fatalf("expected 0 databases after delete, got %d", len(dbsAfterDelete))
	}

	if _, err := svc.GetPage(row.ID); err == nil {
		t.Errorf("expected row page %s to be deleted with its database", row.ID)
	}

	// 9. Test Sync Configuration and Status
	syncCfg, err := svc.GetSyncConfig()
	if err != nil {
		t.Fatalf("GetSyncConfig failed: %v", err)
	}
	syncCfg.URL = "http://127.0.0.1:18492"
	syncCfg.Username = "tester"
	syncCfg.Password = "secret"
	syncCfg.Enabled = true
	if err := svc.SaveSyncConfig(syncCfg); err != nil {
		t.Fatalf("SaveSyncConfig failed: %v", err)
	}
	reloadedSyncCfg, err := svc.GetSyncConfig()
	if err != nil || reloadedSyncCfg.Username != "tester" {
		t.Fatalf("GetSyncConfig reloaded mismatch: %+v", reloadedSyncCfg)
	}

	syncStatus := svc.GetSyncStatus()
	if syncStatus.State != syncpkg.StateSynced {
		t.Errorf("expected initial sync status StateSynced, got %s", syncStatus.State)
	}
}
