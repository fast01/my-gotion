package index

import (
	"os"
	"path/filepath"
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
	if err := idx.RebuildIndexFromDisk([]fs.PageDoc{updatedRoot}); err != nil {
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
