package fs

import (
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestDatabaseStore(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "dbstore-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	store, err := NewDatabaseStore(tmpDir)
	if err != nil {
		t.Fatalf("NewDatabaseStore failed: %v", err)
	}

	dbID := uuid.NewString()
	doc := DatabaseDoc{
		ID:    dbID,
		Title: "Tasks Database",
		Columns: []ColumnDef{
			{ID: "c1", Name: "Name", Type: ColumnTypeText},
			{ID: "c2", Name: "Priority", Type: ColumnTypeSelect, Options: []SelectOption{
				{ID: "o1", Name: "High", Color: "red"},
				{ID: "o2", Name: "Low", Color: "green"},
			}},
			{ID: "c3", Name: "Done", Type: ColumnTypeCheckbox},
		},
		RowIDs:    []string{},
		CreatedAt: time.Now().UnixMilli(),
		UpdatedAt: time.Now().UnixMilli(),
	}

	if err := store.SaveDatabase(doc); err != nil {
		t.Fatalf("SaveDatabase failed: %v", err)
	}

	loaded, err := store.LoadDatabase(dbID)
	if err != nil {
		t.Fatalf("LoadDatabase failed: %v", err)
	}

	if loaded.Title != "Tasks Database" {
		t.Errorf("expected title 'Tasks Database', got %s", loaded.Title)
	}
	if len(loaded.Columns) != 3 {
		t.Errorf("expected 3 columns, got %d", len(loaded.Columns))
	}

	all, err := store.ListDatabases()
	if err != nil {
		t.Fatalf("ListDatabases failed: %v", err)
	}
	if len(all) != 1 {
		t.Errorf("expected 1 database, got %d", len(all))
	}

	if err := store.DeleteDatabase(dbID); err != nil {
		t.Fatalf("DeleteDatabase failed: %v", err)
	}

	afterDelete, err := store.ListDatabases()
	if err != nil {
		t.Fatalf("ListDatabases after delete failed: %v", err)
	}
	if len(afterDelete) != 0 {
		t.Errorf("expected 0 databases after delete, got %d", len(afterDelete))
	}
}
