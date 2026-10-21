package app

import (
	"database/sql"
	"path/filepath"
	"reflect"
	"testing"

	"my-gotion/internal/adapters/fs"
	"my-gotion/internal/adapters/sqlite"
	"my-gotion/internal/domain"
)

func mustViews(t *testing.T, svc *WorkspaceService, databaseID string) []domain.DatabaseView {
	t.Helper()
	views, err := svc.ListViews(databaseID)
	if err != nil {
		t.Fatalf("ListViews failed: %v", err)
	}
	return views
}

func viewByName(views []domain.DatabaseView, name string) (domain.DatabaseView, bool) {
	for _, view := range views {
		if view.Name == name {
			return view, true
		}
	}
	return domain.DatabaseView{}, false
}

func TestDatabaseViewsPersistAcrossRestart(t *testing.T) {
	root := t.TempDir()
	svc := openWorkspace(t, root)

	db, err := svc.CreateDatabase("Roadmap")
	if err != nil {
		t.Fatal(err)
	}

	// A brand-new database reports the synthesized view in memory only.
	if len(db.Views) != 1 || db.Views[0].ID != domain.DefaultTableViewID || db.DefaultViewID != domain.DefaultTableViewID {
		t.Fatalf("new database should report the default view, got %+v", db)
	}
	store, err := fs.NewDatabaseStore(root)
	if err != nil {
		t.Fatal(err)
	}
	if onDisk, err := store.LoadDatabase(db.ID); err != nil || len(onDisk.Views) != 0 {
		t.Fatalf("reading views must not write them, got %+v (err %v)", onDisk.Views, err)
	}

	views := mustViews(t, svc, db.ID)
	if len(views) != 1 || views[0].Type != domain.ViewTypeTable {
		t.Fatalf("empty database should list one table view, got %+v", views)
	}

	// Saving a view materializes the default alongside it.
	created, err := svc.CreateView(db.ID, domain.DatabaseView{
		Name: "By status",
		Type: domain.ViewTypeKanban,
		Filters: []domain.ViewFilter{
			{ColumnID: "tags", Operator: domain.FilterEquals, Value: "opt-1"},
			{ColumnID: "title", Operator: domain.FilterContains, Value: "task"},
			{ColumnID: "tags", Operator: domain.FilterIsNotEmpty},
		},
		Sorts:           []domain.ViewSort{{ColumnID: "title"}, {ColumnID: "tags", Desc: true}},
		GroupByColumnID: "tags",
		VisibleColumns:  []string{"title", "tags", "title"},
	})
	if err != nil {
		t.Fatalf("CreateView failed: %v", err)
	}
	if created.ID == "" {
		t.Fatal("CreateView should assign an id")
	}
	if !reflect.DeepEqual(created.VisibleColumns, []string{"title", "tags"}) {
		t.Errorf("visible columns should be deduplicated, got %v", created.VisibleColumns)
	}

	views = mustViews(t, svc, db.ID)
	if len(views) != 2 || views[0].ID != domain.DefaultTableViewID || views[1].Name != "By status" {
		t.Fatalf("default view should be materialized before the new one, got %+v", views)
	}

	created.Name = "Kanban"
	created.Filters = []domain.ViewFilter{{ColumnID: "tags", Operator: domain.FilterEquals, Value: "opt-2"}}
	updated, err := svc.UpdateView(db.ID, created)
	if err != nil {
		t.Fatalf("UpdateView failed: %v", err)
	}
	if updated.Name != "Kanban" || len(updated.Filters) != 1 {
		t.Fatalf("UpdateView did not persist, got %+v", updated)
	}

	if err := svc.SetDefaultView(db.ID, created.ID); err != nil {
		t.Fatalf("SetDefaultView failed: %v", err)
	}
	loaded, err := svc.GetDatabase(db.ID)
	if err != nil || loaded.DefaultViewID != created.ID {
		t.Fatalf("default view id should persist, got %+v (err %v)", loaded.DefaultViewID, err)
	}

	if projected, err := svc.index.GetDatabaseViews(db.ID); err != nil || len(projected) != 2 {
		t.Fatalf("index should project both views, got %+v (err %v)", projected, err)
	}

	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}
	svc = openWorkspace(t, root)

	views = mustViews(t, svc, db.ID)
	if len(views) != 2 || views[0].ID != domain.DefaultTableViewID {
		t.Fatalf("views should survive a restart, got %+v", views)
	}
	saved, ok := viewByName(views, "Kanban")
	if !ok || saved.Type != domain.ViewTypeKanban || saved.GroupByColumnID != "tags" {
		t.Fatalf("saved view should survive a restart, got %+v", saved)
	}
	if len(saved.Filters) != 1 || saved.Filters[0].Value != "opt-2" {
		t.Errorf("filters should survive a restart, got %+v", saved.Filters)
	}
	loaded, err = svc.GetDatabase(db.ID)
	if err != nil || loaded.DefaultViewID != created.ID {
		t.Errorf("default view should survive a restart, got %+v (err %v)", loaded.DefaultViewID, err)
	}
	projected, err := svc.index.GetDatabaseViews(db.ID)
	if err != nil || len(projected) != 2 || projected[1].Name != "Kanban" {
		t.Errorf("rebuilt index should project the saved views, got %+v (err %v)", projected, err)
	}
}

func TestUpdateDatabaseColumnsClearsDanglingViewReferences(t *testing.T) {
	svc := openWorkspace(t, t.TempDir())

	db, err := svc.CreateDatabase("Tasks")
	if err != nil {
		t.Fatal(err)
	}
	created, err := svc.CreateView(db.ID, domain.DatabaseView{
		Name: "Tagged",
		Type: domain.ViewTypeKanban,
		Filters: []domain.ViewFilter{
			{ColumnID: "tags", Operator: domain.FilterEquals, Value: "opt-1"},
			{ColumnID: "tags", Operator: domain.FilterEquals, Value: "opt-2"},
			{ColumnID: "title", Operator: domain.FilterContains, Value: "task"},
			{ColumnID: "status", Operator: domain.FilterEquals, Value: "true"},
		},
		Sorts:           []domain.ViewSort{{ColumnID: "tags", Desc: true}, {ColumnID: "title"}},
		GroupByColumnID: "tags",
		DateColumnID:    "status",
		CoverColumnID:   "title",
		VisibleColumns:  []string{"title", "tags", "status"},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Deleting a select option drops only filters that compared against it.
	columns := []domain.ColumnDef{
		{ID: "title", Name: "Name", Type: domain.ColumnTypeText},
		{ID: "status", Name: "Status", Type: domain.ColumnTypeCheckbox},
		{ID: "tags", Name: "Tags", Type: domain.ColumnTypeSelect, Options: []domain.SelectOption{
			{ID: "opt-2", Name: "Done", Color: "green"},
		}},
	}
	if err := svc.UpdateDatabaseColumns(db.ID, columns); err != nil {
		t.Fatalf("UpdateDatabaseColumns failed: %v", err)
	}

	views := mustViews(t, svc, db.ID)
	saved, ok := viewByName(views, "Tagged")
	if !ok {
		t.Fatalf("view should remain after an option change, got %+v", views)
	}
	if len(saved.Filters) != 3 {
		t.Fatalf("only the deleted option filter should be removed, got %+v", saved.Filters)
	}
	for _, filter := range saved.Filters {
		if filter.ColumnID == "tags" && filter.Value == "opt-1" {
			t.Errorf("filter for the deleted option should be gone, got %+v", saved.Filters)
		}
	}
	if saved.GroupByColumnID != "tags" || saved.DateColumnID != "status" || saved.CoverColumnID != "title" {
		t.Errorf("surviving columns must keep their view roles, got %+v", saved)
	}
	if !reflect.DeepEqual(saved.VisibleColumns, []string{"title", "tags", "status"}) {
		t.Errorf("visible columns should be untouched, got %v", saved.VisibleColumns)
	}

	// Deleting the column drops every reference to it.
	if err := svc.UpdateDatabaseColumns(db.ID, columns[:2]); err != nil {
		t.Fatalf("UpdateDatabaseColumns failed: %v", err)
	}
	views = mustViews(t, svc, db.ID)
	if len(views) != 2 || views[1].ID != created.ID {
		t.Fatalf("the database should still keep both views, got %+v", views)
	}
	saved = views[1]
	if len(saved.Filters) != 2 {
		t.Fatalf("filters on the deleted column should be gone, got %+v", saved.Filters)
	}
	if len(saved.Sorts) != 1 || saved.Sorts[0].ColumnID != "title" {
		t.Errorf("sorts on the deleted column should be gone, got %+v", saved.Sorts)
	}
	if saved.GroupByColumnID != "" {
		t.Errorf("grouping on the deleted column should be cleared, got %q", saved.GroupByColumnID)
	}
	if !reflect.DeepEqual(saved.VisibleColumns, []string{"title", "status"}) {
		t.Errorf("visible columns should drop the deleted column, got %v", saved.VisibleColumns)
	}
	if saved.DateColumnID != "status" || saved.CoverColumnID != "title" {
		t.Errorf("roles on surviving columns must stay, got %+v", saved)
	}

	if projected, err := svc.index.GetDatabaseViews(db.ID); err != nil {
		t.Fatalf("GetDatabaseViews failed: %v", err)
	} else if len(projected) != 2 || len(projected[1].Filters) != 2 {
		t.Errorf("index should project the cleaned view, got %+v", projected)
	}
}

func TestViewValidation(t *testing.T) {
	svc := openWorkspace(t, t.TempDir())

	db, err := svc.CreateDatabase("Validation")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateView(db.ID, domain.DatabaseView{Name: "Bad", Type: "grid"}); err == nil {
		t.Error("an unknown view type should be rejected")
	}
	if _, err := svc.CreateView(db.ID, domain.DatabaseView{Name: "No type"}); err == nil {
		t.Error("a missing view type should be rejected")
	}
	if _, err := svc.CreateView(db.ID, domain.DatabaseView{Name: "  ", Type: domain.ViewTypeTable}); err == nil {
		t.Error("an empty view name should be rejected")
	}
	if _, err := svc.CreateView(db.ID, domain.DatabaseView{
		Name:    "Bad filter",
		Type:    domain.ViewTypeTable,
		Filters: []domain.ViewFilter{{ColumnID: "title", Operator: "matches", Value: "x"}},
	}); err == nil {
		t.Error("an unknown filter operator should be rejected")
	}

	board, err := svc.CreateView(db.ID, domain.DatabaseView{Name: "Board", Type: domain.ViewTypeKanban})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateView(db.ID, domain.DatabaseView{Name: "board", Type: domain.ViewTypeTable}); err == nil {
		t.Error("view names should be unique regardless of case")
	}
	if _, err := svc.UpdateView(db.ID, domain.DatabaseView{ID: board.ID, Name: "Table", Type: domain.ViewTypeTable}); err == nil {
		t.Error("renaming a view onto an existing name should fail")
	}
	if _, err := svc.UpdateView(db.ID, domain.DatabaseView{ID: "missing", Name: "Ghost", Type: domain.ViewTypeTable}); err == nil {
		t.Error("updating an unknown view should fail")
	}
	if err := svc.SetDefaultView(db.ID, "missing"); err == nil {
		t.Error("setting an unknown default view should fail")
	}

	// Deleting the last view is refused; deleting the default hands the role
	// to the remaining view.
	if err := svc.DeleteView(db.ID, domain.DefaultTableViewID); err != nil {
		t.Fatalf("deleting the default while another view exists should work: %v", err)
	}
	loaded, err := svc.GetDatabase(db.ID)
	if err != nil || loaded.DefaultViewID != board.ID || len(loaded.Views) != 1 {
		t.Fatalf("default should fall back to the remaining view, got %+v (err %v)", loaded, err)
	}
	if err := svc.DeleteView(db.ID, board.ID); err == nil {
		t.Error("the last view should not be deletable")
	}
	if err := svc.DeleteView(db.ID, "missing"); err == nil {
		t.Error("deleting an unknown view should fail")
	}
}

func TestViewsSchemaMigratesFromUserVersionOne(t *testing.T) {
	root := t.TempDir()
	svc := openWorkspace(t, root)

	db, err := svc.CreateDatabase("Old cache")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateView(db.ID, domain.DatabaseView{
		Name:            "Board",
		Type:            domain.ViewTypeKanban,
		GroupByColumnID: "tags",
	}); err != nil {
		t.Fatal(err)
	}
	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}

	// Simulate the pre-views cache: version 1 and no database_views table.
	raw, err := sql.Open("sqlite", filepath.Join(root, "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec("DROP TABLE IF EXISTS database_views"); err != nil {
		t.Fatalf("dropping database_views failed: %v", err)
	}
	if _, err := raw.Exec("PRAGMA user_version = 1"); err != nil {
		t.Fatalf("writing user_version failed: %v", err)
	}
	if err := raw.Close(); err != nil {
		t.Fatal(err)
	}

	svc = openWorkspace(t, root)
	if version, err := svc.index.UserVersion(); err != nil || version != sqlite.SchemaVersion {
		t.Fatalf("cache should migrate to schema %d, got %d (err %v)", sqlite.SchemaVersion, version, err)
	}
	projected, err := svc.index.GetDatabaseViews(db.ID)
	if err != nil || len(projected) != 2 {
		t.Fatalf("views should be projected after migration, got %+v (err %v)", projected, err)
	}
	if projected[0].ID != domain.DefaultTableViewID || projected[1].Name != "Board" {
		t.Errorf("migration should preserve the saved views, got %+v", projected)
	}
}

func TestDeleteDatabaseRemovesItsViews(t *testing.T) {
	svc := openWorkspace(t, t.TempDir())

	db, err := svc.CreateDatabase("Dropped")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateView(db.ID, domain.DatabaseView{Name: "Board", Type: domain.ViewTypeKanban}); err != nil {
		t.Fatal(err)
	}
	if projected, err := svc.index.GetDatabaseViews(db.ID); err != nil || len(projected) != 2 {
		t.Fatalf("views should be projected before the delete, got %+v (err %v)", projected, err)
	}

	if err := svc.DeleteDatabase(db.ID); err != nil {
		t.Fatalf("DeleteDatabase failed: %v", err)
	}
	if projected, err := svc.index.GetDatabaseViews(db.ID); err != nil || len(projected) != 0 {
		t.Errorf("views should be gone with their database, got %+v (err %v)", projected, err)
	}
}

func TestDefaultViewIDIsScopedToItsDatabase(t *testing.T) {
	svc := openWorkspace(t, t.TempDir())

	first, err := svc.CreateDatabase("First")
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.CreateDatabase("Second")
	if err != nil {
		t.Fatal(err)
	}

	// Saving a view in each database materializes the same synthesized default
	// id twice; the projection keys views by database, not globally.
	for _, db := range []domain.DatabaseDoc{first, second} {
		if _, err := svc.CreateView(db.ID, domain.DatabaseView{Name: "Board", Type: domain.ViewTypeKanban}); err != nil {
			t.Fatalf("CreateView in %s failed: %v", db.Title, err)
		}
	}
	for _, db := range []domain.DatabaseDoc{first, second} {
		projected, err := svc.index.GetDatabaseViews(db.ID)
		if err != nil || len(projected) != 2 || projected[0].ID != domain.DefaultTableViewID {
			t.Errorf("database %s should project its own default view, got %+v (err %v)", db.Title, projected, err)
		}
	}
}
