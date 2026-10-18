package storage

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"my-gotion/internal/storage/fs"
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
	if err := svc.SavePageContent(childPage.ID, 1, testBlocks); err != nil {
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
	assetURL, err := svc.UploadAsset("sample.png", "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAA=")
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

// orderedRowIDs returns the row IDs in the order GetDatabaseRows reports them.
func orderedRowIDs(rows []fs.DatabaseRow) []string {
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	return ids
}

func assertRowOrder(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("row order %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("row order %v, want %v", got, want)
		}
	}
}

func TestUpdateDatabaseRowOrderPersistsAcrossRestart(t *testing.T) {
	root := t.TempDir()
	svc := openWorkspace(t, root)

	db, err := svc.CreateDatabase("Board")
	if err != nil {
		t.Fatal(err)
	}
	alpha, err := svc.CreateDatabaseRow(db.ID, "Alpha", json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	beta, err := svc.CreateDatabaseRow(db.ID, "Beta", json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	gamma, err := svc.CreateDatabaseRow(db.ID, "Gamma", json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}

	// Pin explicit positions so the assertion does not depend on clock
	// resolution between creations.
	for _, step := range []struct {
		id    string
		order float64
	}{{alpha.ID, 10}, {beta.ID, 20}, {gamma.ID, 30}} {
		if _, err := svc.UpdateDatabaseRowOrder(db.ID, step.id, step.order); err != nil {
			t.Fatalf("UpdateDatabaseRowOrder(%s, %v) failed: %v", step.id, step.order, err)
		}
	}

	moved, err := svc.UpdateDatabaseRowOrder(db.ID, gamma.ID, 5)
	if err != nil {
		t.Fatalf("moving Gamma failed: %v", err)
	}
	if moved.ID != gamma.ID || moved.SortOrder != 5 || moved.Title != "Gamma" {
		t.Fatalf("unexpected moved row: %+v", moved)
	}
	assertRowOrder(t, orderedRowIDs(mustRows(t, svc, db.ID, "")), []string{gamma.ID, alpha.ID, beta.ID})

	// The order lives in the row page, not the cache: wipe the cache and start
	// the service again as a new process would.
	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}
	removeCache(t, root)
	svc = openWorkspace(t, root)

	assertRowOrder(t, orderedRowIDs(mustRows(t, svc, db.ID, "")), []string{gamma.ID, alpha.ID, beta.ID})
	page, err := svc.GetPage(gamma.ID)
	if err != nil {
		t.Fatal(err)
	}
	if page.SortOrder != 5 {
		t.Errorf("expected Gamma to keep sort order 5, got %v", page.SortOrder)
	}
}

func TestUpdateDatabaseRowOrderLeavesOtherRowsUntouched(t *testing.T) {
	root := t.TempDir()
	svc := openWorkspace(t, root)

	db, err := svc.CreateDatabase("Board")
	if err != nil {
		t.Fatal(err)
	}
	alpha, err := svc.CreateDatabaseRow(db.ID, "Alpha", json.RawMessage(`{"status":"opt-1"}`))
	if err != nil {
		t.Fatal(err)
	}
	beta, err := svc.CreateDatabaseRow(db.ID, "Beta", json.RawMessage(`{"status":"opt-2"}`))
	if err != nil {
		t.Fatal(err)
	}

	if _, err := svc.UpdateDatabaseRowOrder(db.ID, alpha.ID, 10); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateDatabaseRowOrder(db.ID, beta.ID, 20); err != nil {
		t.Fatal(err)
	}

	readFile := func(path string) []byte {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	alphaPagePath := filepath.Join(root, "pages", alpha.ID+".json")
	dbPath := filepath.Join(root, "databases", db.ID+".json")
	alphaBefore := readFile(alphaPagePath)
	dbBefore := readFile(dbPath)

	if _, err := svc.UpdateDatabaseRowOrder(db.ID, beta.ID, 15); err != nil {
		t.Fatal(err)
	}

	if got := readFile(alphaPagePath); !bytes.Equal(got, alphaBefore) {
		t.Errorf("moving Beta rewrote Alpha's page file")
	}
	if got := readFile(dbPath); !bytes.Equal(got, dbBefore) {
		t.Errorf("moving Beta rewrote the database file")
	}

	alphaRows := mustRows(t, svc, db.ID, "")
	if len(alphaRows) != 2 {
		t.Fatalf("expected 2 rows, got %d", len(alphaRows))
	}
	if alphaRows[0].ID != alpha.ID || alphaRows[0].SortOrder != 10 || alphaRows[0].Title != "Alpha" {
		t.Errorf("Alpha changed: %+v", alphaRows[0])
	}
	assertJSONEqual(t, alphaRows[0].Properties, `{"status":"opt-1"}`)
	if alphaRows[1].ID != beta.ID || alphaRows[1].SortOrder != 15 {
		t.Errorf("Beta was not moved: %+v", alphaRows[1])
	}
}

func TestUpdateDatabaseRowOrderIsStableForEqualValues(t *testing.T) {
	root := t.TempDir()
	svc := openWorkspace(t, root)

	db, err := svc.CreateDatabase("Board")
	if err != nil {
		t.Fatal(err)
	}
	var rows []fs.DatabaseRow
	for _, title := range []string{"Alpha", "Beta", "Gamma"} {
		row, err := svc.CreateDatabaseRow(db.ID, title, json.RawMessage(`{}`))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := svc.UpdateDatabaseRowOrder(db.ID, row.ID, 42); err != nil {
			t.Fatal(err)
		}
		rows = append(rows, row)
	}

	// Give the rows distinct edit times: with equal sort orders the oldest edit
	// comes first, whatever order the rows were written in.
	for i, updatedAt := range []int64{3000, 1000, 2000} {
		doc, err := svc.GetPage(rows[i].ID)
		if err != nil {
			t.Fatal(err)
		}
		doc.UpdatedAt = updatedAt
		if err := svc.store.SavePage(doc); err != nil {
			t.Fatal(err)
		}
	}
	if err := svc.RebuildIndex(); err != nil {
		t.Fatal(err)
	}

	want := []string{rows[1].ID, rows[2].ID, rows[0].ID}
	first := orderedRowIDs(mustRows(t, svc, db.ID, ""))
	assertRowOrder(t, first, want)
	// Repeating the read must not reshuffle equal sort orders.
	assertRowOrder(t, orderedRowIDs(mustRows(t, svc, db.ID, "")), want)
}

func TestUpdateDatabaseRowOrderValidatesRow(t *testing.T) {
	root := t.TempDir()
	svc := openWorkspace(t, root)

	first, err := svc.CreateDatabase("First")
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.CreateDatabase("Second")
	if err != nil {
		t.Fatal(err)
	}
	row, err := svc.CreateDatabaseRow(first.ID, "Alpha", json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}

	if _, err := svc.UpdateDatabaseRowOrder(second.ID, row.ID, 1); err == nil {
		t.Error("expected an error when the row belongs to another database")
	}
	if _, err := svc.UpdateDatabaseRowOrder(first.ID, "11111111-1111-4111-8111-111111111111", 1); err == nil {
		t.Error("expected an error when the row does not exist")
	}

	doc, err := svc.GetPage(row.ID)
	if err != nil {
		t.Fatal(err)
	}
	doc.TrashedAt = 123
	if err := svc.store.SavePage(doc); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateDatabaseRowOrder(first.ID, row.ID, 1); err == nil {
		t.Error("expected an error when the row is in the trash")
	}
}
