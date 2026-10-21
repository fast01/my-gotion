package fs

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"my-gotion/internal/domain"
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
	doc := domain.DatabaseDoc{
		ID:    dbID,
		Title: "Tasks Database",
		Columns: []domain.ColumnDef{
			{ID: "c1", Name: "Name", Type: domain.ColumnTypeText},
			{ID: "c2", Name: "Priority", Type: domain.ColumnTypeSelect, Options: []domain.SelectOption{
				{ID: "o1", Name: "High", Color: "red"},
				{ID: "o2", Name: "Low", Color: "green"},
			}},
			{ID: "c3", Name: "Done", Type: domain.ColumnTypeCheckbox},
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

func TestNormalizeProperties(t *testing.T) {
	cases := []struct {
		name string
		in   json.RawMessage
		want string
	}{
		{"nil", nil, "{}"},
		{"empty", json.RawMessage(""), "{}"},
		{"null", json.RawMessage("null"), "{}"},
		{"object", json.RawMessage("{\n  \"a\": 1,\n  \"b\": [true]\n}"), `{"a":1,"b":[true]}`},
	}
	for _, c := range cases {
		got, err := domain.NormalizeProperties(c.in)
		if err != nil || string(got) != c.want {
			t.Errorf("%s: got %q (err %v), want %q", c.name, got, err, c.want)
		}
	}

	if _, err := domain.NormalizeProperties(json.RawMessage(`{"a":`)); err == nil {
		t.Errorf("invalid JSON should be rejected")
	}
}

func TestDatabaseStoreIgnoresFilesWhoseIDDoesNotMatchTheirName(t *testing.T) {
	dir := t.TempDir()
	store, err := NewDatabaseStore(dir)
	if err != nil {
		t.Fatal(err)
	}

	real := domain.DatabaseDoc{ID: uuid.NewString(), Title: "Real", Columns: []domain.ColumnDef{}, RowIDs: []string{}}
	if err := store.SaveDatabase(real); err != nil {
		t.Fatal(err)
	}
	copyID := uuid.NewString()
	data, err := os.ReadFile(filepath.Join(dir, "databases", real.ID+".json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "databases", copyID+".json"), data, 0644); err != nil {
		t.Fatal(err)
	}

	if _, err := store.LoadDatabase(copyID); err == nil {
		t.Errorf("a file naming another database must not load")
	}
	all, err := store.ListDatabases()
	if err != nil || len(all) != 1 || all[0].ID != real.ID {
		t.Errorf("only the genuine database should be listed, got %+v (err %v)", all, err)
	}
}
