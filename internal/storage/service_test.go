package storage

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestWorkspaceService(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "workspacesvc-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	pagesDir := filepath.Join(tmpDir, "pages")
	dbPath := filepath.Join(tmpDir, "cache.db")

	svc, err := NewWorkspaceService(pagesDir, dbPath)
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

	// 5. Test RebuildIndex
	if err := svc.RebuildIndex(); err != nil {
		t.Fatalf("RebuildIndex failed: %v", err)
	}
	rebuiltTree, err := svc.GetPageTree()
	if err != nil {
		t.Fatalf("GetPageTree after rebuild failed: %v", err)
	}
	if len(rebuiltTree) != 1 || len(rebuiltTree[0].Children) != 1 {
		t.Fatalf("rebuilt tree structure incorrect: %+v", rebuiltTree)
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
}
