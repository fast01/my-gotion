package fs

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestPageStoreAtomicSaveAndLoad(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "pagestore-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	store, err := NewPageStore(tmpDir)
	if err != nil {
		t.Fatal(err)
	}

	id := uuid.NewString()
	doc := PageDoc{
		ID:        id,
		Title:     "Getting Started",
		SortOrder: 1.0,
		CreatedAt: time.Now().UnixMilli(),
		UpdatedAt: time.Now().UnixMilli(),
	}

	if err := store.SavePage(doc); err != nil {
		t.Fatalf("SavePage failed: %v", err)
	}

	// Verify .tmp file does not remain
	tmpFile := filepath.Join(tmpDir, id+".tmp")
	if _, err := os.Stat(tmpFile); !os.IsNotExist(err) {
		t.Errorf("temporary file %s was not cleaned up", tmpFile)
	}

	// Verify loaded content matches
	loaded, err := store.LoadPage(id)
	if err != nil {
		t.Fatalf("LoadPage failed: %v", err)
	}
	if loaded.Title != doc.Title {
		t.Errorf("expected title %q, got %q", doc.Title, loaded.Title)
	}

	// Test path traversal defense
	badDoc := PageDoc{ID: "../evil", Title: "Hack"}
	if err := store.SavePage(badDoc); err == nil {
		t.Errorf("expected error on path traversal ID, got nil")
	}

	// Test list pages
	pages, err := store.ListPages()
	if err != nil {
		t.Fatalf("ListPages failed: %v", err)
	}
	if len(pages) != 1 {
		t.Errorf("expected 1 page, got %d", len(pages))
	}

	// Test delete page
	if err := store.DeletePage(id); err != nil {
		t.Fatalf("DeletePage failed: %v", err)
	}
	if _, err := store.LoadPage(id); err == nil {
		t.Errorf("expected error loading deleted page, got nil")
	}
}
