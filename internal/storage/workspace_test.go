package storage

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"my-gotion/internal/storage/fs"
	"my-gotion/internal/storage/index"
)

func openWorkspace(t *testing.T, root string) *WorkspaceService {
	t.Helper()
	svc, err := NewWorkspaceService(root, filepath.Join(root, "cache.db"))
	if err != nil {
		t.Fatalf("NewWorkspaceService failed: %v", err)
	}
	t.Cleanup(func() { _ = svc.Close() })
	return svc
}

// removeCache deletes cache.db the way a user wiping the rebuildable cache would.
func removeCache(t *testing.T, root string) {
	t.Helper()
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if err := os.Remove(filepath.Join(root, "cache.db"+suffix)); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
}

func textDoc(text string) json.RawMessage {
	quoted, _ := json.Marshal(text)
	return json.RawMessage(fmt.Sprintf(
		`{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":%s}]}]}`, quoted))
}

func linkDoc(text string, targets ...string) json.RawMessage {
	quoted, _ := json.Marshal(text)
	links := ""
	for _, target := range targets {
		links += fmt.Sprintf(`,{"type":"pageLink","attrs":{"id":%q,"title":"Linked"}}`, target)
	}
	return json.RawMessage(fmt.Sprintf(
		`{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":%s}%s]}]}`, quoted, links))
}

func assertJSONEqual(t *testing.T, got json.RawMessage, want string) {
	t.Helper()
	var g, w any
	if err := json.Unmarshal(got, &g); err != nil {
		t.Fatalf("invalid JSON %q: %v", got, err)
	}
	if err := json.Unmarshal([]byte(want), &w); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(g, w) {
		t.Errorf("got %s, want %s", got, want)
	}
}

func nodeTitles(nodes []index.PageNode) []string {
	titles := make([]string, 0, len(nodes))
	for _, n := range nodes {
		titles = append(titles, n.Title)
	}
	return titles
}

func plainText(blocks json.RawMessage) string {
	text, _ := index.ExtractContent(blocks)
	return text
}

func resultIDs(results []index.SearchResult) []string {
	ids := make([]string, 0, len(results))
	for _, r := range results {
		ids = append(ids, r.ID)
	}
	sort.Strings(ids)
	return ids
}

func sortedIDs(ids ...string) []string {
	out := append([]string{}, ids...)
	sort.Strings(out)
	return out
}

func mustTree(t *testing.T, svc *WorkspaceService) []index.PageNode {
	t.Helper()
	tree, err := svc.GetPageTree()
	if err != nil {
		t.Fatalf("GetPageTree failed: %v", err)
	}
	return tree
}

func mustRows(t *testing.T, svc *WorkspaceService, databaseID, sortCol string) []fs.DatabaseRow {
	t.Helper()
	rows, err := svc.GetDatabaseRows(databaseID, sortCol, true)
	if err != nil {
		t.Fatalf("GetDatabaseRows failed: %v", err)
	}
	return rows
}

func TestRowsSurviveCacheWipe(t *testing.T) {
	root := t.TempDir()
	svc := openWorkspace(t, root)

	db, err := svc.CreateDatabase("Projects")
	if err != nil {
		t.Fatal(err)
	}
	first, err := svc.CreateDatabaseRow(db.ID, "Alpha", json.RawMessage(`{"status": true, "tags": "opt-1"}`))
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.CreateDatabaseRow(db.ID, "Beta", json.RawMessage(`{"status": false}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.UpdateDatabaseRowProperty(db.ID, second.ID, "Beta v2", json.RawMessage(`{"status": true, "tags": "opt-2"}`)); err != nil {
		t.Fatal(err)
	}
	if err := svc.SavePageContent(first.ID, 1, textDoc("kickoff agenda")); err != nil {
		t.Fatal(err)
	}

	// The cell values are in the row's page file, written before the index.
	page, err := svc.GetPage(second.ID)
	if err != nil {
		t.Fatal(err)
	}
	if page.DatabaseID != db.ID || page.Title != "Beta v2" {
		t.Errorf("row page should carry its database and title, got %+v", page)
	}
	assertJSONEqual(t, page.Properties, `{"status":true,"tags":"opt-2"}`)

	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}
	removeCache(t, root)
	svc = openWorkspace(t, root)

	rows := mustRows(t, svc, db.ID, "title")
	if len(rows) != 2 || rows[0].Title != "Alpha" || rows[1].Title != "Beta v2" {
		t.Fatalf("rows should survive a cache wipe, got %+v", rows)
	}
	assertJSONEqual(t, rows[0].Properties, `{"status":true,"tags":"opt-1"}`)
	assertJSONEqual(t, rows[1].Properties, `{"status":true,"tags":"opt-2"}`)

	byTag := mustRows(t, svc, db.ID, "tags")
	if len(byTag) != 2 || byTag[0].ID != first.ID || byTag[1].ID != second.ID {
		t.Errorf("sorting by a property column should work on rebuilt rows, got %+v", byTag)
	}

	loaded, err := svc.GetDatabase(db.ID)
	if err != nil || !reflect.DeepEqual(loaded.RowIDs, []string{first.ID, second.ID}) {
		t.Errorf("database should list both rows, got %+v (err %v)", loaded.RowIDs, err)
	}
	if tree := mustTree(t, svc); len(tree) != 0 {
		t.Errorf("row pages must stay out of the page tree, got %+v", tree)
	}

	hits, err := svc.SearchPages("kickoff")
	if err != nil || len(hits) != 1 {
		t.Fatalf("row body should be searchable after the wipe, got %+v (err %v)", hits, err)
	}
	if hits[0].ID != first.ID || hits[0].Kind != index.KindRow || hits[0].DatabaseID != db.ID {
		t.Errorf("row hit should name its database: %+v", hits[0])
	}
}

func TestLegacyRowsMigrateToDisk(t *testing.T) {
	root := t.TempDir()
	dbPath := filepath.Join(root, "cache.db")

	pageStore, err := fs.NewPageStore(filepath.Join(root, "pages"))
	if err != nil {
		t.Fatal(err)
	}
	dbStore, err := fs.NewDatabaseStore(root)
	if err != nil {
		t.Fatal(err)
	}

	database := fs.DatabaseDoc{
		ID:        uuid.NewString(),
		Title:     "Legacy",
		Columns:   []fs.ColumnDef{{ID: "status", Name: "Status", Type: fs.ColumnTypeText}},
		CreatedAt: 1,
		UpdatedAt: 1,
	}
	// Row A: written before records were marked, so no databaseId either.
	// Row B: marked, but its properties exist only in the cache.
	// Row C: its page file never made it to disk.
	rowIDs := []string{uuid.NewString(), uuid.NewString(), uuid.NewString()}
	database.RowIDs = rowIDs
	if err := dbStore.SaveDatabase(database); err != nil {
		t.Fatal(err)
	}
	if err := pageStore.SavePage(fs.PageDoc{ID: rowIDs[0], Title: "Row A", SortOrder: 1, CreatedAt: 1, UpdatedAt: 1}); err != nil {
		t.Fatal(err)
	}
	if err := pageStore.SavePage(fs.PageDoc{ID: rowIDs[1], Title: "Row B", DatabaseID: database.ID, SortOrder: 2, CreatedAt: 2, UpdatedAt: 2}); err != nil {
		t.Fatal(err)
	}

	legacy, err := index.NewSQLiteIndex(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	for i, props := range []string{`{"status": "open"}`, `{"status": "done"}`, `{"status": "later"}`} {
		err := legacy.UpsertDatabaseRow(fs.DatabaseRow{
			ID:         rowIDs[i],
			DatabaseID: database.ID,
			Title:      fmt.Sprintf("Row %c", 'A'+i),
			Properties: json.RawMessage(props),
			SortOrder:  float64(i + 1),
			CreatedAt:  int64(i + 1),
			UpdatedAt:  int64(i + 1),
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := legacy.Close(); err != nil {
		t.Fatal(err)
	}

	svc := openWorkspace(t, root)
	want := map[string]string{
		rowIDs[0]: `{"status":"open"}`,
		rowIDs[1]: `{"status":"done"}`,
		rowIDs[2]: `{"status":"later"}`,
	}
	check := func(svc *WorkspaceService) {
		t.Helper()
		rows := mustRows(t, svc, database.ID, "")
		if len(rows) != 3 {
			t.Fatalf("expected 3 rows, got %+v", rows)
		}
		for _, row := range rows {
			assertJSONEqual(t, row.Properties, want[row.ID])
			page, err := svc.GetPage(row.ID)
			if err != nil {
				t.Fatalf("row %s should have a page file: %v", row.ID, err)
			}
			if page.DatabaseID != database.ID {
				t.Errorf("row page %s should name its database, got %q", row.ID, page.DatabaseID)
			}
			assertJSONEqual(t, page.Properties, want[row.ID])
		}
		if tree := mustTree(t, svc); len(tree) != 0 {
			t.Errorf("migrated rows must not appear in the page tree, got %+v", tree)
		}
	}
	check(svc)

	// An edit made after the migration must win over the stale cache copy on
	// every later launch, with or without a cache.
	if err := svc.UpdateDatabaseRowProperty(database.ID, rowIDs[0], "Row A", json.RawMessage(`{"status":"edited"}`)); err != nil {
		t.Fatal(err)
	}
	want[rowIDs[0]] = `{"status":"edited"}`
	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}
	check(openWorkspace(t, root))

	removeCache(t, root)
	check(openWorkspace(t, root))
}

func TestPagesLiveInThePagesDirectory(t *testing.T) {
	root := t.TempDir()

	// The layout of an earlier build: a page file next to pages/, not in it.
	strayID := uuid.NewString()
	raw, err := json.Marshal(fs.PageDoc{ID: strayID, Title: "Stray page", SortOrder: 1, CreatedAt: 1, UpdatedAt: 1})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, strayID+".json"), raw, 0644); err != nil {
		t.Fatal(err)
	}

	svc := openWorkspace(t, root)
	created, err := svc.CreatePage("", "Fresh page")
	if err != nil {
		t.Fatal(err)
	}

	for _, id := range []string{strayID, created.ID} {
		if _, err := os.Stat(filepath.Join(root, "pages", id+".json")); err != nil {
			t.Errorf("page %s should live in pages/: %v", id, err)
		}
	}
	if _, err := os.Stat(filepath.Join(root, strayID+".json")); !os.IsNotExist(err) {
		t.Errorf("stray file should have moved into pages/")
	}
	if titles := nodeTitles(mustTree(t, svc)); !reflect.DeepEqual(titles, []string{"Stray page", "Fresh page"}) {
		t.Errorf("both pages should be in the tree, got %v", titles)
	}
}

// Startup rebuilds the whole index, so one bad file must never keep the app
// from opening.
func TestStartupSurvivesCopiedAndTruncatedPageFiles(t *testing.T) {
	root := t.TempDir()
	svc := openWorkspace(t, root)
	good, err := svc.CreatePage("", "Good page")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}

	// What a file manager or a half-finished sync can leave behind: a copy of a
	// page under a new name, and a truncated file.
	pagesDir := filepath.Join(root, "pages")
	data, err := os.ReadFile(filepath.Join(pagesDir, good.ID+".json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pagesDir, uuid.NewString()+".json"), data, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pagesDir, uuid.NewString()+".json"), data[:len(data)/2], 0644); err != nil {
		t.Fatal(err)
	}

	svc = openWorkspace(t, root)
	if titles := nodeTitles(mustTree(t, svc)); !reflect.DeepEqual(titles, []string{"Good page"}) {
		t.Errorf("only the genuine page should be indexed, got %v", titles)
	}
}

func TestRebuildReconcilesFilesChangedOutsideTheService(t *testing.T) {
	root := t.TempDir()
	svc := openWorkspace(t, root)

	kept, err := svc.CreatePage("", "Kept")
	if err != nil {
		t.Fatal(err)
	}
	doomed, err := svc.CreatePage("", "Doomed")
	if err != nil {
		t.Fatal(err)
	}
	db, err := svc.CreateDatabase("Shared")
	if err != nil {
		t.Fatal(err)
	}
	local, err := svc.CreateDatabaseRow(db.ID, "Local row", json.RawMessage(`{"status":true}`))
	if err != nil {
		t.Fatal(err)
	}

	// Another device's changes land as plain files: a new page, a deleted page,
	// a new row the database file does not list, and a deleted row.
	pageStore, err := fs.NewPageStore(filepath.Join(root, "pages"))
	if err != nil {
		t.Fatal(err)
	}
	pulledPage := fs.PageDoc{ID: uuid.NewString(), Title: "Pulled page", SortOrder: 1, CreatedAt: 1, UpdatedAt: 1}
	pulledRow := fs.PageDoc{
		ID: uuid.NewString(), Title: "Pulled row", DatabaseID: db.ID,
		Properties: json.RawMessage(`{"status":false}`),
		SortOrder:  2, CreatedAt: 2, UpdatedAt: 2,
	}
	for _, doc := range []fs.PageDoc{pulledPage, pulledRow} {
		if err := pageStore.SavePage(doc); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{doomed.ID, local.ID} {
		if err := pageStore.DeletePage(id); err != nil {
			t.Fatal(err)
		}
	}

	if err := svc.RebuildIndex(); err != nil {
		t.Fatalf("RebuildIndex failed: %v", err)
	}

	titles := nodeTitles(mustTree(t, svc))
	sort.Strings(titles)
	if !reflect.DeepEqual(titles, []string{"Kept", "Pulled page"}) {
		t.Errorf("tree should follow the files, got %v", titles)
	}
	if _, err := svc.GetPage(kept.ID); err != nil {
		t.Errorf("kept page vanished: %v", err)
	}

	rows := mustRows(t, svc, db.ID, "")
	if len(rows) != 1 || rows[0].ID != pulledRow.ID {
		t.Fatalf("rows should follow the row pages, got %+v", rows)
	}
	assertJSONEqual(t, rows[0].Properties, `{"status":false}`)

	// The database file still lists the deleted row and not the pulled one;
	// membership comes from the row pages, so the table is right regardless.
	loaded, err := svc.GetDatabase(db.ID)
	if err != nil || !reflect.DeepEqual(loaded.RowIDs, []string{local.ID}) {
		t.Errorf("rebuilding must not rewrite the database file, got %v (err %v)", loaded.RowIDs, err)
	}

	for _, query := range []string{"Doomed", "Local"} {
		if hits, _ := svc.SearchPages(query); len(hits) != 0 {
			t.Errorf("search %q should not find removed files, got %+v", query, hits)
		}
	}
	if hits, _ := svc.SearchPages("Pulled"); len(hits) != 2 {
		t.Errorf("search should find the pulled page and row, got %+v", hits)
	}
}

func TestRowPageEditsKeepTheRowInSync(t *testing.T) {
	svc := openWorkspace(t, t.TempDir())

	db, err := svc.CreateDatabase("Tasks")
	if err != nil {
		t.Fatal(err)
	}
	row, err := svc.CreateDatabaseRow(db.ID, "Draft", json.RawMessage(`{"status":true}`))
	if err != nil {
		t.Fatal(err)
	}

	// Renaming the record's page renames the table row too, and keeps its cells.
	if err := svc.RenamePage(row.ID, "Final"); err != nil {
		t.Fatal(err)
	}
	rows := mustRows(t, svc, db.ID, "")
	if len(rows) != 1 || rows[0].Title != "Final" {
		t.Fatalf("row should follow its page title, got %+v", rows)
	}
	assertJSONEqual(t, rows[0].Properties, `{"status":true}`)

	// An update aimed at the wrong database is refused, not misfiled.
	other, err := svc.CreateDatabase("Other")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.UpdateDatabaseRowProperty(other.ID, row.ID, "Hijack", json.RawMessage(`{}`)); err == nil {
		t.Errorf("updating a row through another database should fail")
	}
	if err := svc.UpdateDatabaseRowProperty(db.ID, uuid.NewString(), "Ghost", json.RawMessage(`{}`)); err == nil {
		t.Errorf("updating a missing row should fail")
	}
	if err := svc.UpdateDatabaseRowProperty(db.ID, row.ID, "Final", json.RawMessage(`{"status":`)); err == nil {
		t.Errorf("invalid properties should be rejected")
	}

	// Deleting a record through the page API removes the record, never trashes it.
	if err := svc.DeletePage(row.ID); err != nil {
		t.Fatal(err)
	}
	if rows := mustRows(t, svc, db.ID, ""); len(rows) != 0 {
		t.Errorf("row should be gone, got %+v", rows)
	}
	if _, err := svc.GetPage(row.ID); err == nil {
		t.Errorf("row page file should be gone")
	}
	if loaded, _ := svc.GetDatabase(db.ID); len(loaded.RowIDs) != 0 {
		t.Errorf("database should no longer list the row, got %v", loaded.RowIDs)
	}
	if trash, _ := svc.ListTrash(); len(trash) != 0 {
		t.Errorf("records never enter the trash, got %+v", trash)
	}
}

func TestSearchReportsPagesDatabasesAndRows(t *testing.T) {
	svc := openWorkspace(t, t.TempDir())

	page, err := svc.CreatePage("", "Zebra notes")
	if err != nil {
		t.Fatal(err)
	}
	db, err := svc.CreateDatabase("Zebra tracker")
	if err != nil {
		t.Fatal(err)
	}
	row, err := svc.CreateDatabaseRow(db.ID, "Zebra sighting", json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}

	hits, err := svc.SearchPages("zebra")
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]index.SearchResult{}
	for _, h := range hits {
		byID[h.ID] = h
	}
	if len(hits) != 3 {
		t.Fatalf("expected a page, a database and a row, got %+v", hits)
	}
	if got := byID[page.ID]; got.Kind != index.KindPage || got.DatabaseID != "" {
		t.Errorf("page hit: %+v", got)
	}
	if got := byID[db.ID]; got.Kind != index.KindDatabase || got.DatabaseID != db.ID {
		t.Errorf("database hit: %+v", got)
	}
	if got := byID[row.ID]; got.Kind != index.KindRow || got.DatabaseID != db.ID {
		t.Errorf("row hit: %+v", got)
	}

	// Body edits of a record page reach the search index.
	if err := svc.SavePageContent(row.ID, 1, textDoc("migratory herd")); err != nil {
		t.Fatal(err)
	}
	if hits, _ := svc.SearchPages("migratory"); len(hits) != 1 || hits[0].ID != row.ID {
		t.Errorf("row body should be searchable, got %+v", hits)
	}

	// Deleting the row and the database takes their search entries along.
	if err := svc.DeleteDatabase(db.ID); err != nil {
		t.Fatal(err)
	}
	hits, _ = svc.SearchPages("zebra")
	if len(hits) != 1 || hits[0].ID != page.ID {
		t.Errorf("only the page should remain searchable, got %+v", hits)
	}
}

func TestRenameDatabase(t *testing.T) {
	svc := openWorkspace(t, t.TempDir())

	db, err := svc.CreateDatabase("Old name")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.RenameDatabase(db.ID, "New name"); err != nil {
		t.Fatalf("RenameDatabase failed: %v", err)
	}

	loaded, err := svc.GetDatabase(db.ID)
	if err != nil || loaded.Title != "New name" {
		t.Errorf("title should persist, got %+v (err %v)", loaded, err)
	}
	if len(loaded.Columns) != len(db.Columns) {
		t.Errorf("rename must keep the schema, got %+v", loaded.Columns)
	}
	if hits, _ := svc.SearchPages("Old"); len(hits) != 0 {
		t.Errorf("old title should not match, got %+v", hits)
	}
	if hits, _ := svc.SearchPages("New"); len(hits) != 1 || hits[0].ID != db.ID || hits[0].Kind != index.KindDatabase {
		t.Errorf("new title should match the database, got %+v", hits)
	}

	if err := svc.RenameDatabase(db.ID, ""); err != nil {
		t.Fatal(err)
	}
	if loaded, _ := svc.GetDatabase(db.ID); loaded.Title != "Untitled Database" {
		t.Errorf("empty title should fall back, got %q", loaded.Title)
	}
	if err := svc.RenameDatabase(uuid.NewString(), "Nope"); err == nil {
		t.Errorf("renaming an unknown database should fail")
	}
}

func TestDeleteDatabaseRemovesRowsMissingFromItsRecord(t *testing.T) {
	root := t.TempDir()
	svc := openWorkspace(t, root)

	db, err := svc.CreateDatabase("Doomed")
	if err != nil {
		t.Fatal(err)
	}
	row, err := svc.CreateDatabaseRow(db.ID, "Listed", json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}

	// A row created elsewhere that the database file does not list yet.
	pageStore, err := fs.NewPageStore(filepath.Join(root, "pages"))
	if err != nil {
		t.Fatal(err)
	}
	unlisted := fs.PageDoc{ID: uuid.NewString(), Title: "Unlisted", DatabaseID: db.ID, CreatedAt: 1, UpdatedAt: 1}
	if err := pageStore.SavePage(unlisted); err != nil {
		t.Fatal(err)
	}
	if err := svc.index.UpsertPage(unlisted); err != nil {
		t.Fatal(err)
	}
	if err := svc.index.UpsertDatabaseRow(rowFromPage(unlisted)); err != nil {
		t.Fatal(err)
	}

	if err := svc.DeleteDatabase(db.ID); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{row.ID, unlisted.ID} {
		if _, err := svc.GetPage(id); err == nil {
			t.Errorf("row page %s should be deleted with its database", id)
		}
	}
	if err := svc.RebuildIndex(); err != nil {
		t.Fatal(err)
	}
	if hits, _ := svc.SearchPages("Unlisted"); len(hits) != 0 {
		t.Errorf("no row should be left behind, got %+v", hits)
	}
}

func TestRebuildDoesNotDropPagesCreatedMeanwhile(t *testing.T) {
	svc := openWorkspace(t, t.TempDir())

	const writers, perWriter = 6, 15
	var wg sync.WaitGroup
	stop := make(chan struct{})
	rebuilt := make(chan struct{})
	go func() {
		defer close(rebuilt)
		for {
			select {
			case <-stop:
				return
			default:
				if err := svc.RebuildIndex(); err != nil {
					t.Errorf("RebuildIndex failed: %v", err)
					return
				}
			}
		}
	}()

	for w := range writers {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for i := range perWriter {
				if _, err := svc.CreatePage("", fmt.Sprintf("Page %d-%d", w, i)); err != nil {
					t.Errorf("CreatePage failed: %v", err)
					return
				}
			}
		}(w)
	}
	wg.Wait()
	close(stop)
	<-rebuilt

	// No final rebuild here: every page must already be in the index.
	if tree := mustTree(t, svc); len(tree) != writers*perWriter {
		t.Errorf("expected %d pages, got %d", writers*perWriter, len(tree))
	}
}

// A sync pull can bring in thousands of files at once, and every one of them
// triggers a rebuild, so the rebuild has to stay fast on a large workspace.
func TestRebuildIndexStaysCheapOnLargeWorkspaces(t *testing.T) {
	root := t.TempDir()
	pageStore, err := fs.NewPageStore(filepath.Join(root, "pages"))
	if err != nil {
		t.Fatal(err)
	}
	dbStore, err := fs.NewDatabaseStore(root)
	if err != nil {
		t.Fatal(err)
	}

	const pages, rows = 1500, 1000
	database := fs.DatabaseDoc{
		ID:        uuid.NewString(),
		Title:     "Big",
		Columns:   []fs.ColumnDef{{ID: "status", Name: "Status", Type: fs.ColumnTypeCheckbox}},
		CreatedAt: 1,
		UpdatedAt: 1,
	}
	for i := range pages {
		doc := fs.PageDoc{
			ID:        uuid.NewString(),
			Title:     fmt.Sprintf("Page %d", i),
			Blocks:    textDoc(fmt.Sprintf("some body text for page %d with a few more words", i)),
			SortOrder: float64(i),
			CreatedAt: 1,
			UpdatedAt: 1,
		}
		if err := pageStore.SavePage(doc); err != nil {
			t.Fatal(err)
		}
	}
	for i := range rows {
		doc := fs.PageDoc{
			ID:         uuid.NewString(),
			Title:      fmt.Sprintf("Row %d", i),
			DatabaseID: database.ID,
			Properties: json.RawMessage(`{"status":true,"tags":"opt-1"}`),
			SortOrder:  float64(i),
			CreatedAt:  1,
			UpdatedAt:  1,
		}
		if err := pageStore.SavePage(doc); err != nil {
			t.Fatal(err)
		}
		database.RowIDs = append(database.RowIDs, doc.ID)
	}
	if err := dbStore.SaveDatabase(database); err != nil {
		t.Fatal(err)
	}

	// Opening the workspace builds the index from scratch; time a second pass.
	svc := openWorkspace(t, root)
	start := time.Now()
	if err := svc.RebuildIndex(); err != nil {
		t.Fatal(err)
	}
	elapsed := time.Since(start)
	t.Logf("rebuilt %d pages and %d rows in %v", pages, rows, elapsed)
	if elapsed > 5*time.Second {
		t.Errorf("rebuild took %v, expected well under 5s", elapsed)
	}

	if got := mustRows(t, svc, database.ID, ""); len(got) != rows {
		t.Errorf("expected %d rows after rebuild, got %d", rows, len(got))
	}
	if got := mustTree(t, svc); len(got) != pages {
		t.Errorf("expected %d pages after rebuild, got %d", pages, len(got))
	}
}
