package fs

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"my-gotion/internal/domain"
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
	doc := domain.PageDoc{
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
	badDoc := domain.PageDoc{ID: "../evil", Title: "Hack"}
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

func TestPageStorePersistsPropertiesAndTrashStamp(t *testing.T) {
	store, err := NewPageStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	doc := domain.PageDoc{
		ID:         uuid.NewString(),
		Title:      "Record",
		DatabaseID: uuid.NewString(),
		Properties: json.RawMessage(`{"status":true,"tags":"opt-1"}`),
		TrashedAt:  1234,
	}
	if err := store.SavePage(doc); err != nil {
		t.Fatalf("SavePage failed: %v", err)
	}

	loaded, err := store.LoadPage(doc.ID)
	if err != nil {
		t.Fatalf("LoadPage failed: %v", err)
	}
	var props map[string]any
	if err := json.Unmarshal(loaded.Properties, &props); err != nil {
		t.Fatalf("properties did not round-trip as JSON: %v", err)
	}
	if props["status"] != true || props["tags"] != "opt-1" {
		t.Errorf("unexpected properties: %v", props)
	}
	if loaded.TrashedAt != 1234 {
		t.Errorf("expected trashedAt 1234, got %d", loaded.TrashedAt)
	}

	// Plain pages carry neither field in their file.
	plain := domain.PageDoc{ID: uuid.NewString(), Title: "Plain"}
	if err := store.SavePage(plain); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(store.baseDir, plain.ID+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"properties", "trashedAt", "databaseId"} {
		if _, present := fields[key]; present {
			t.Errorf("plain page should omit %q, file has %v", key, fields)
		}
	}
}

func TestPageStoreLoadMissingPageIsNotFound(t *testing.T) {
	store, err := NewPageStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.LoadPage(uuid.NewString()); !errors.Is(err, domain.ErrPageNotFound) {
		t.Errorf("expected domain.ErrPageNotFound, got %v", err)
	}
}

func TestPageStoreAdoptStrayPages(t *testing.T) {
	root := t.TempDir()
	store, err := NewPageStore(filepath.Join(root, "pages"))
	if err != nil {
		t.Fatal(err)
	}

	stray := uuid.NewString()
	clash := uuid.NewString()
	for id, body := range map[string]string{stray: `{"id":"` + stray + `","title":"Stray"}`, clash: `{"id":"` + clash + `","title":"Stray copy"}`} {
		if err := os.WriteFile(filepath.Join(root, id+".json"), []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.SavePage(domain.PageDoc{ID: clash, Title: "Already in pages"}); err != nil {
		t.Fatal(err)
	}
	// Neither config files nor non-UUID names are pages.
	if err := os.WriteFile(filepath.Join(root, "sync_config.json"), []byte(`{}`), 0600); err != nil {
		t.Fatal(err)
	}

	if err := store.AdoptStrayPages(root); err != nil {
		t.Fatalf("AdoptStrayPages failed: %v", err)
	}

	adopted, err := store.LoadPage(stray)
	if err != nil || adopted.Title != "Stray" {
		t.Errorf("stray page should be moved into the store, got %+v (err %v)", adopted, err)
	}
	if _, err := os.Stat(filepath.Join(root, stray+".json")); !os.IsNotExist(err) {
		t.Errorf("stray file should have moved out of the root")
	}

	kept, err := store.LoadPage(clash)
	if err != nil || kept.Title != "Already in pages" {
		t.Errorf("existing page must not be overwritten, got %+v (err %v)", kept, err)
	}
	if _, err := os.Stat(filepath.Join(root, clash+".json")); err != nil {
		t.Errorf("clashing stray file should be left untouched: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "sync_config.json")); err != nil {
		t.Errorf("non-page files must stay: %v", err)
	}

	// A root that does not exist is simply nothing to adopt.
	if err := store.AdoptStrayPages(filepath.Join(root, "missing")); err != nil {
		t.Errorf("missing source dir should be fine, got %v", err)
	}
}

func TestPageStoreIgnoresFilesWhoseIDDoesNotMatchTheirName(t *testing.T) {
	dir := t.TempDir()
	store, err := NewPageStore(dir)
	if err != nil {
		t.Fatal(err)
	}

	real := domain.PageDoc{ID: uuid.NewString(), Title: "Real"}
	if err := store.SavePage(real); err != nil {
		t.Fatal(err)
	}
	// A page file copied under a new name still says it is the original: it
	// would otherwise index two pages under one ID.
	copyID := uuid.NewString()
	data, err := os.ReadFile(filepath.Join(dir, real.ID+".json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, copyID+".json"), data, 0644); err != nil {
		t.Fatal(err)
	}

	if _, err := store.LoadPage(copyID); err == nil {
		t.Errorf("a file naming another page must not load")
	}
	pages, err := store.ListPages()
	if err != nil || len(pages) != 1 || pages[0].ID != real.ID {
		t.Errorf("only the genuine page should be listed, got %+v (err %v)", pages, err)
	}
}
