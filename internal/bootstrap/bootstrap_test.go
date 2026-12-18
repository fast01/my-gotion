package bootstrap

import (
	"os"
	"path/filepath"
	"testing"

	"my-gotion/internal/adapters/mygoevents"
	"my-gotion/internal/ports"
)

type testRegistry struct{ reg ports.WorkspaceRegistry }

func (r *testRegistry) Load() (ports.WorkspaceRegistry, error) { return r.reg, nil }
func (r *testRegistry) Save(reg ports.WorkspaceRegistry) error { r.reg = reg; return nil }
func (r *testRegistry) CreateDir(string) (string, error)       { return "", nil }
func (r *testRegistry) SamePath(a, b string) bool              { return filepath.Clean(a) == filepath.Clean(b) }

// TestOpenWiresRealAdapters drives the composition root end to end: a page
// created through the service must land as a JSON file and come back from a
// fresh read.
func TestOpenWiresRealAdapters(t *testing.T) {
	root := t.TempDir()
	svc, err := Open(root, filepath.Join(root, "cache.db"), mygoevents.New(), &testRegistry{})
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer func() { _ = svc.Close() }()

	doc, err := svc.CreatePage("", "Hello")
	if err != nil {
		t.Fatalf("CreatePage failed: %v", err)
	}

	pageFile := filepath.Join(root, "pages", doc.ID+".json")
	if _, err := os.Stat(pageFile); err != nil {
		t.Fatalf("page file %s is missing: %v", pageFile, err)
	}

	reloaded, err := svc.GetPage(doc.ID)
	if err != nil {
		t.Fatalf("GetPage failed: %v", err)
	}
	if reloaded.Title != "Hello" {
		t.Errorf("reloaded title = %q, want Hello", reloaded.Title)
	}
}
