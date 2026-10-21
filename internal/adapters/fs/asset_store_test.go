package fs

import (
	"os"
	"testing"
)

func TestAssetStore(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "assetstore-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	store, err := NewAssetStore(tmpDir)
	if err != nil {
		t.Fatalf("NewAssetStore failed: %v", err)
	}

	content := []byte("fake image data 12345")
	name, err := store.SaveAsset("sample.PNG", content)
	if err != nil {
		t.Fatalf("SaveAsset failed: %v", err)
	}

	if name == "" {
		t.Fatal("expected non-empty hash name")
	}

	path, err := store.GetAssetPath(name)
	if err != nil {
		t.Fatalf("GetAssetPath failed: %v", err)
	}

	readBack, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile failed: %v", err)
	}

	if string(readBack) != string(content) {
		t.Fatalf("expected content %s, got %s", string(content), string(readBack))
	}

	// Test idempotency
	name2, err := store.SaveAsset("another_name.png", content)
	if err != nil {
		t.Fatalf("SaveAsset second time failed: %v", err)
	}
	if name2 != name {
		t.Errorf("expected same hash name %s, got %s", name, name2)
	}
}
