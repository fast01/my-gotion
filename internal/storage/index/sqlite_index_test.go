package index

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"
	"my-gotion/internal/storage/fs"
)

func TestSQLiteIndexTreeAndRebuild(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "sqlite-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	dbPath := filepath.Join(tmpDir, "cache.db")
	idx, err := NewSQLiteIndex(dbPath)
	if err != nil {
		t.Fatalf("NewSQLiteIndex failed: %v", err)
	}
	defer idx.Close()

	rootID := uuid.NewString()
	childID := uuid.NewString()

	rootDoc := fs.PageDoc{
		ID:        rootID,
		Title:     "Root Page",
		SortOrder: 1.0,
		CreatedAt: time.Now().UnixMilli(),
		UpdatedAt: time.Now().UnixMilli(),
	}

	childDoc := fs.PageDoc{
		ID:        childID,
		ParentID:  rootID,
		Title:     "Child Page",
		SortOrder: 1.0,
		CreatedAt: time.Now().UnixMilli() + 10,
		UpdatedAt: time.Now().UnixMilli() + 10,
	}

	if err := idx.UpsertPage(rootDoc); err != nil {
		t.Fatalf("UpsertPage root failed: %v", err)
	}
	if err := idx.UpsertPage(childDoc); err != nil {
		t.Fatalf("UpsertPage child failed: %v", err)
	}

	tree, err := idx.GetPageTree()
	if err != nil {
		t.Fatalf("GetPageTree failed: %v", err)
	}
	if len(tree) != 1 {
		t.Fatalf("expected 1 root page, got %d", len(tree))
	}
	if len(tree[0].Children) != 1 {
		t.Fatalf("expected 1 child in root, got %d", len(tree[0].Children))
	}
	if tree[0].Children[0].Title != "Child Page" {
		t.Errorf("expected child title 'Child Page', got %s", tree[0].Children[0].Title)
	}

	// Test RebuildIndexFromDisk
	updatedRoot := rootDoc
	updatedRoot.Title = "Rebuilt Root"
	if err := idx.RebuildIndexFromDisk([]fs.PageDoc{updatedRoot}, nil); err != nil {
		t.Fatalf("RebuildIndexFromDisk failed: %v", err)
	}

	rebuiltTree, err := idx.GetPageTree()
	if err != nil {
		t.Fatalf("GetPageTree after rebuild failed: %v", err)
	}
	if len(rebuiltTree) != 1 {
		t.Fatalf("expected 1 page, got %d", len(rebuiltTree))
	}
	if rebuiltTree[0].Title != "Rebuilt Root" {
		t.Errorf("expected rebuilt title 'Rebuilt Root', got %s", rebuiltTree[0].Title)
	}
	if len(rebuiltTree[0].Children) != 0 {
		t.Errorf("expected 0 children, got %d", len(rebuiltTree[0].Children))
	}
}

func newTestIndex(t *testing.T) *SQLiteIndex {
	t.Helper()
	idx, err := NewSQLiteIndex(filepath.Join(t.TempDir(), "cache.db"))
	if err != nil {
		t.Fatalf("NewSQLiteIndex failed: %v", err)
	}
	t.Cleanup(func() { idx.Close() })
	return idx
}

func newDoc(title, parentID string) fs.PageDoc {
	now := time.Now().UnixMilli()
	return fs.PageDoc{
		ID:        uuid.NewString(),
		ParentID:  parentID,
		Title:     title,
		SortOrder: 1,
		CreatedAt: now,
		UpdatedAt: now,
	}
}

func newDatabase(title string) fs.DatabaseDoc {
	return fs.DatabaseDoc{
		ID:        uuid.NewString(),
		Title:     title,
		Columns:   []fs.ColumnDef{{ID: "status", Name: "Status", Type: fs.ColumnTypeText}},
		RowIDs:    []string{},
		CreatedAt: 1,
		UpdatedAt: 1,
	}
}

func textBlocks(text string) json.RawMessage {
	quoted, _ := json.Marshal(text)
	return json.RawMessage(fmt.Sprintf(
		`{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":%s}]}]}`, quoted))
}

func linkBlocks(text string, targets ...string) json.RawMessage {
	quoted, _ := json.Marshal(text)
	links := ""
	for _, target := range targets {
		links += fmt.Sprintf(`,{"type":"pageLink","attrs":{"id":%q,"title":"Linked"}}`, target)
	}
	return json.RawMessage(fmt.Sprintf(
		`{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":%s}%s]}]}`, quoted, links))
}

func ids(results []SearchResult) []string {
	out := make([]string, 0, len(results))
	for _, r := range results {
		out = append(out, r.ID)
	}
	return out
}

func TestRebuildProjectsDatabasesRowsAndLinks(t *testing.T) {
	idx := newTestIndex(t)

	database := newDatabase("Roadmap")
	target := newDoc("Target page", "")
	linking := newDoc("Linking page", "")
	linking.Blocks = linkBlocks("see the plan", target.ID)
	row := newDoc("Ship search", "")
	row.DatabaseID = database.ID
	row.Properties = json.RawMessage("{\n  \"status\": \"open\"\n}")
	row.Blocks = textBlocks("quarterly objective")
	orphan := newDoc("Orphan record", "")
	orphan.DatabaseID = uuid.NewString()
	trashed := newDoc("Old notes", "")
	trashed.TrashedAt = 99

	pages := []fs.PageDoc{target, linking, row, orphan, trashed}
	if err := idx.RebuildIndexFromDisk(pages, []fs.DatabaseDoc{database}); err != nil {
		t.Fatalf("RebuildIndexFromDisk failed: %v", err)
	}

	rows, err := idx.GetDatabaseRows(database.ID, "", true)
	if err != nil || len(rows) != 1 {
		t.Fatalf("expected 1 row, got %d (err %v)", len(rows), err)
	}
	if rows[0].ID != row.ID || rows[0].Title != "Ship search" {
		t.Errorf("unexpected row: %+v", rows[0])
	}
	if string(rows[0].Properties) != `{"status":"open"}` {
		t.Errorf("row properties not stored compact: %s", rows[0].Properties)
	}

	tree, err := idx.GetPageTree()
	if err != nil {
		t.Fatalf("GetPageTree failed: %v", err)
	}
	gotTree := map[string]bool{}
	for _, n := range tree {
		gotTree[n.ID] = true
	}
	if len(tree) != 2 || !gotTree[target.ID] || !gotTree[linking.ID] {
		t.Errorf("tree should hold only the two live pages, got %+v", tree)
	}

	trash, err := idx.ListTrash()
	if err != nil || len(trash) != 1 || trash[0].ID != trashed.ID || trash[0].TrashedAt != 99 {
		t.Errorf("unexpected trash: %+v (err %v)", trash, err)
	}

	backlinks, err := idx.GetBacklinks(target.ID)
	if err != nil || len(backlinks) != 1 || backlinks[0].ID != linking.ID || backlinks[0].Kind != KindPage {
		t.Errorf("unexpected backlinks: %+v (err %v)", backlinks, err)
	}

	hits, err := idx.SearchPages("quarterly")
	if err != nil || len(hits) != 1 {
		t.Fatalf("expected one hit for row body, got %+v (err %v)", hits, err)
	}
	if hits[0].ID != row.ID || hits[0].Kind != KindRow || hits[0].DatabaseID != database.ID {
		t.Errorf("row hit should carry kind and databaseId: %+v", hits[0])
	}

	hits, err = idx.SearchPages("roadmap")
	if err != nil || len(hits) != 1 {
		t.Fatalf("expected one hit for database title, got %+v (err %v)", hits, err)
	}
	if hits[0].ID != database.ID || hits[0].Kind != KindDatabase || hits[0].DatabaseID != database.ID {
		t.Errorf("database hit should point at the database: %+v", hits[0])
	}

	for _, query := range []string{"Orphan", "Old"} {
		if hits, _ := idx.SearchPages(query); len(hits) != 0 {
			t.Errorf("search %q should skip orphan rows and trashed pages, got %+v", query, hits)
		}
	}
}

func TestTrashHidesSubtrees(t *testing.T) {
	idx := newTestIndex(t)

	parent := newDoc("Parent", "")
	child := newDoc("Child", parent.ID)
	grandchild := newDoc("Grandchild", child.ID)
	sibling := newDoc("Sibling", "")
	for _, p := range []fs.PageDoc{parent, child, grandchild, sibling} {
		if err := idx.UpsertPage(p); err != nil {
			t.Fatal(err)
		}
		if err := idx.UpsertFTS(p.ID, p.Title, "shared words"); err != nil {
			t.Fatal(err)
		}
	}

	// The grandchild was trashed on its own first, then the parent.
	trashedGrandchild := grandchild
	trashedGrandchild.TrashedAt = 10
	trashedParent := parent
	trashedParent.TrashedAt = 20
	if err := idx.UpsertPage(trashedGrandchild); err != nil {
		t.Fatal(err)
	}
	if err := idx.UpsertPage(trashedParent); err != nil {
		t.Fatal(err)
	}

	tree, err := idx.GetPageTree()
	if err != nil || len(tree) != 1 || tree[0].ID != sibling.ID {
		t.Fatalf("only the sibling should stay visible, got %+v (err %v)", tree, err)
	}

	trash, err := idx.ListTrash()
	if err != nil || len(trash) != 1 || trash[0].ID != parent.ID {
		t.Fatalf("trash should list only the trashed root, got %+v (err %v)", trash, err)
	}

	hits, err := idx.SearchPages("shared")
	if err != nil || !reflect.DeepEqual(ids(hits), []string{sibling.ID}) {
		t.Errorf("search must skip the trashed subtree, got %+v (err %v)", hits, err)
	}

	// Restoring the parent un-hides the child but leaves the individually
	// trashed grandchild in the trash as its own root.
	if err := idx.UpsertPage(parent); err != nil {
		t.Fatal(err)
	}
	trash, err = idx.ListTrash()
	if err != nil || len(trash) != 1 || trash[0].ID != grandchild.ID {
		t.Errorf("grandchild should surface as the trash root, got %+v (err %v)", trash, err)
	}
	tree, _ = idx.GetPageTree()
	if len(tree) != 2 {
		t.Errorf("expected parent subtree back in the tree, got %+v", tree)
	}
}

func TestDescendantIDsAndSiblingOrder(t *testing.T) {
	idx := newTestIndex(t)

	root := newDoc("Root", "")
	root.SortOrder = 10
	a := newDoc("A", root.ID)
	b := newDoc("B", root.ID)
	trashedChild := newDoc("Trashed", root.ID)
	trashedChild.TrashedAt = 5
	deep := newDoc("Deep", trashedChild.ID)
	next := newDoc("Next root", "")
	next.SortOrder = 30
	for _, p := range []fs.PageDoc{root, a, b, trashedChild, deep, next} {
		if err := idx.UpsertPage(p); err != nil {
			t.Fatal(err)
		}
	}

	all, err := idx.DescendantIDs(root.ID, false)
	if err != nil || len(all) != 5 || all[0] != root.ID {
		t.Errorf("expected root first and 5 pages, got %v (err %v)", all, err)
	}
	live, err := idx.DescendantIDs(root.ID, true)
	if err != nil || len(live) != 3 {
		t.Errorf("live subtree should skip the trashed branch, got %v (err %v)", live, err)
	}

	got, found, err := idx.NextSiblingSortOrder("", 10)
	if err != nil || !found || got != 30 {
		t.Errorf("next root sibling: got %v found %v err %v", got, found, err)
	}
	if _, found, _ := idx.NextSiblingSortOrder("", 30); found {
		t.Errorf("last root should have no next sibling")
	}
}

func TestSearchRanksTitlesAndSurvivesPunctuation(t *testing.T) {
	idx := newTestIndex(t)

	inBody := newDoc("Meeting", "")
	inTitle := newDoc("Budget", "")
	for _, p := range []struct {
		doc  fs.PageDoc
		body string
	}{{inBody, "the budget is large"}, {inTitle, "numbers"}} {
		if err := idx.UpsertPage(p.doc); err != nil {
			t.Fatal(err)
		}
		if err := idx.UpsertFTS(p.doc.ID, p.doc.Title, p.body); err != nil {
			t.Fatal(err)
		}
	}
	// A search entry whose page is gone must not surface.
	if err := idx.UpsertFTS(uuid.NewString(), "Budget ghost", ""); err != nil {
		t.Fatal(err)
	}

	hits, err := idx.SearchPages("budget")
	if err != nil {
		t.Fatalf("SearchPages failed: %v", err)
	}
	if !reflect.DeepEqual(ids(hits), []string{inTitle.ID, inBody.ID}) {
		t.Errorf("title match should outrank body match and ghosts be skipped, got %+v", hits)
	}

	// FTS5 rejects a bare "node.js*"; the phrase fallback must still find it.
	dotted := newDoc("Tooling", "")
	if err := idx.UpsertPage(dotted); err != nil {
		t.Fatal(err)
	}
	if err := idx.UpsertFTS(dotted.ID, dotted.Title, "we run node.js daily"); err != nil {
		t.Fatal(err)
	}
	hits, err = idx.SearchPages("node.js")
	if err != nil || !reflect.DeepEqual(ids(hits), []string{dotted.ID}) {
		t.Errorf("dotted term should fall back to phrase search, got %+v (err %v)", hits, err)
	}

	for _, query := range []string{"budget-plan", `"budget`, "(budget)", "bud*get", "a:b"} {
		if _, err := idx.SearchPages(query); err != nil {
			t.Errorf("SearchPages(%q) failed: %v", query, err)
		}
	}
}

func TestDeletePagesAndDatabaseClearEveryProjection(t *testing.T) {
	idx := newTestIndex(t)

	database := newDatabase("Tasks")
	row := newDoc("Task one", "")
	row.DatabaseID = database.ID
	row.Blocks = linkBlocks("links out", uuid.NewString())
	page := newDoc("Plain page", "")
	page.Blocks = linkBlocks("links to row", row.ID)
	if err := idx.RebuildIndexFromDisk([]fs.PageDoc{row, page}, []fs.DatabaseDoc{database}); err != nil {
		t.Fatal(err)
	}

	if err := idx.DeletePages([]string{page.ID}); err != nil {
		t.Fatalf("DeletePages failed: %v", err)
	}
	if hits, _ := idx.SearchPages("Plain"); len(hits) != 0 {
		t.Errorf("deleted page still searchable: %+v", hits)
	}
	if links, _ := idx.GetBacklinks(row.ID); len(links) != 0 {
		t.Errorf("links of a deleted page should be gone: %+v", links)
	}

	if err := idx.DeleteDatabase(database.ID); err != nil {
		t.Fatalf("DeleteDatabase failed: %v", err)
	}
	if rows, _ := idx.GetDatabaseRows(database.ID, "", true); len(rows) != 0 {
		t.Errorf("rows should be gone with their database: %+v", rows)
	}
	for _, query := range []string{"Tasks", "Task"} {
		if hits, _ := idx.SearchPages(query); len(hits) != 0 {
			t.Errorf("search %q should find nothing after DeleteDatabase, got %+v", query, hits)
		}
	}
	all, err := idx.AllDatabaseRows()
	if err != nil || len(all) != 0 {
		t.Errorf("AllDatabaseRows after delete: %+v (err %v)", all, err)
	}
}

func TestExtractContentTextAndLinks(t *testing.T) {
	first, second := uuid.NewString(), uuid.NewString()
	blocks := json.RawMessage(fmt.Sprintf(`{"type":"doc","content":[
		{"type":"paragraph","content":[
			{"type":"text","text":"alpha"},
			{"type":"pageLink","attrs":{"id":%q,"title":"First"}},
			{"type":"text","text":"beta"}]},
		{"type":"pageLink","attrs":{"id":%q,"title":"Second"}},
		{"type":"pageLink","attrs":{"id":%q,"title":"Again"}},
		{"type":"pageLink","attrs":{"id":"not-a-uuid"}},
		{"type":"paragraph","content":[{"type":"text","text":"gamma"}]}]}`, first, second, first))

	text, links := ExtractContent(blocks)
	if text != "alpha beta gamma" {
		t.Errorf("unexpected text %q", text)
	}
	if !reflect.DeepEqual(links, []string{first, second}) {
		t.Errorf("links should be unique valid ids in document order, got %v", links)
	}

	if text, links := ExtractContent(nil); text != "" || links != nil {
		t.Errorf("empty blocks should yield nothing, got %q %v", text, links)
	}
	if text, links := ExtractContent(json.RawMessage(`{broken`)); text != "" || links != nil {
		t.Errorf("invalid blocks should yield nothing, got %q %v", text, links)
	}
}

func TestUserVersionRoundTrip(t *testing.T) {
	idx := newTestIndex(t)

	if v, err := idx.UserVersion(); err != nil || v != 0 {
		t.Fatalf("fresh cache should be version 0, got %d (err %v)", v, err)
	}
	if err := idx.SetUserVersion(3); err != nil {
		t.Fatal(err)
	}
	if v, err := idx.UserVersion(); err != nil || v != 3 {
		t.Errorf("expected version 3, got %d (err %v)", v, err)
	}
}

func TestDatabaseViewsProjection(t *testing.T) {
	idx := newTestIndex(t)
	db := newDatabase("Views")
	db.Views = []fs.DatabaseView{
		{
			ID:              "view-board",
			Name:            "Board",
			Type:            fs.ViewTypeKanban,
			Filters:         []fs.ViewFilter{{ColumnID: "status", Operator: fs.FilterEquals, Value: "todo"}},
			Sorts:           []fs.ViewSort{{ColumnID: "status", Desc: true}},
			GroupByColumnID: "status",
			VisibleColumns:  []string{"status"},
		},
		{
			ID:      "view-table",
			Name:    "Table",
			Type:    fs.ViewTypeTable,
			Filters: []fs.ViewFilter{},
			Sorts:   []fs.ViewSort{},
		},
	}
	db.DefaultViewID = "view-board"

	if err := idx.UpsertDatabase(db); err != nil {
		t.Fatalf("UpsertDatabase failed: %v", err)
	}
	views, err := idx.GetDatabaseViews(db.ID)
	if err != nil {
		t.Fatalf("GetDatabaseViews failed: %v", err)
	}
	if len(views) != 2 {
		t.Fatalf("expected 2 views, got %+v", views)
	}
	if !reflect.DeepEqual(views, db.Views) {
		t.Errorf("views should round-trip in saved order, got %+v", views)
	}

	// Re-upserting replaces removed views instead of leaving them behind.
	db.Views = db.Views[1:]
	db.Views[0].Name = "All rows"
	if err := idx.UpsertDatabase(db); err != nil {
		t.Fatalf("UpsertDatabase failed: %v", err)
	}
	views, err = idx.GetDatabaseViews(db.ID)
	if err != nil || len(views) != 1 || views[0].Name != "All rows" {
		t.Fatalf("upsert should replace the saved views, got %+v (err %v)", views, err)
	}

	// A rebuild projects views from the database documents on disk.
	rebuilt := db
	rebuilt.Views = []fs.DatabaseView{{
		ID:           "view-calendar",
		Name:         "Calendar",
		Type:         fs.ViewTypeCalendar,
		DateColumnID: "status",
		Filters:      []fs.ViewFilter{},
		Sorts:        []fs.ViewSort{},
	}}
	rebuilt.DefaultViewID = "view-calendar"
	if err := idx.RebuildIndexFromDisk(nil, []fs.DatabaseDoc{rebuilt}); err != nil {
		t.Fatalf("RebuildIndexFromDisk failed: %v", err)
	}
	views, err = idx.GetDatabaseViews(db.ID)
	if err != nil || len(views) != 1 || views[0].ID != "view-calendar" || views[0].DateColumnID != "status" {
		t.Fatalf("rebuild should project disk views, got %+v (err %v)", views, err)
	}

	// Deleting the database removes its views.
	if err := idx.DeleteDatabase(db.ID); err != nil {
		t.Fatalf("DeleteDatabase failed: %v", err)
	}
	if views, err := idx.GetDatabaseViews(db.ID); err != nil || len(views) != 0 {
		t.Errorf("views should not outlive their database, got %+v (err %v)", views, err)
	}
}

func TestVersionOneCacheGainsViewsProjection(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "cache.db")

	// A pre-views cache: user_version 1 and no database_views table.
	raw, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec("PRAGMA user_version = 1"); err != nil {
		t.Fatalf("writing user_version failed: %v", err)
	}
	if err := raw.Close(); err != nil {
		t.Fatal(err)
	}

	idx, err := NewSQLiteIndex(dbPath)
	if err != nil {
		t.Fatalf("NewSQLiteIndex failed: %v", err)
	}
	t.Cleanup(func() { idx.Close() })

	if v, err := idx.UserVersion(); err != nil || v != 1 {
		t.Fatalf("the workspace owns the version bump, got %d (err %v)", v, err)
	}
	db := newDatabase("Old cache")
	db.Views = []fs.DatabaseView{{
		ID:      "view-table",
		Name:    "Table",
		Type:    fs.ViewTypeTable,
		Filters: []fs.ViewFilter{},
		Sorts:   []fs.ViewSort{},
	}}
	db.DefaultViewID = "view-table"
	if err := idx.UpsertDatabase(db); err != nil {
		t.Fatalf("opening a version 1 cache should create the views table: %v", err)
	}
	if views, err := idx.GetDatabaseViews(db.ID); err != nil || len(views) != 1 {
		t.Fatalf("views should project without a version bump, got %+v (err %v)", views, err)
	}

	if err := idx.MigrateSchema(); err != nil {
		t.Fatalf("MigrateSchema failed: %v", err)
	}
	if v, err := idx.UserVersion(); err != nil || v != SchemaVersion {
		t.Errorf("expected schema %d, got %d (err %v)", SchemaVersion, v, err)
	}
}
