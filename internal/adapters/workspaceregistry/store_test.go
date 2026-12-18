package workspaceregistry

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"my-gotion/internal/ports"
)

func TestSaveWithBackupPreservesOriginal(t *testing.T) {
	path := filepath.Join(t.TempDir(), "workspaces.json")
	original := []byte("{\n  \"original\": true\n}\n")
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	reg := ports.WorkspaceRegistry{ActiveID: "selected", Items: []ports.WorkspaceEntry{{ID: "selected", Path: "/new"}}}
	if err := saveWithBackup(path, reg); err != nil {
		t.Fatal(err)
	}
	backups, err := filepath.Glob(path + ".backup-*")
	if err != nil || len(backups) != 1 {
		t.Fatalf("backups %v: %v", backups, err)
	}
	content, err := os.ReadFile(backups[0])
	if err != nil || string(content) != string(original) {
		t.Fatalf("original backup = %q: %v", content, err)
	}
	info, err := os.Stat(backups[0])
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("backup mode: %v %v", info, err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var got ports.WorkspaceRegistry
	if err := json.Unmarshal(data, &got); err != nil || got.ActiveID != reg.ActiveID || got.Items[0].Path != "/new" {
		t.Fatalf("saved registry = %+v: %v", got, err)
	}
}

func TestSaveWithBackupMissingOriginalDoesNotCreateRegistry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "workspaces.json")
	if err := saveWithBackup(path, ports.WorkspaceRegistry{}); err == nil {
		t.Fatal("expected missing original error")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("original unexpectedly created: %v", err)
	}
}

func TestSaveWithBackupWriteFailurePreservesOriginal(t *testing.T) {
	path := filepath.Join(t.TempDir(), "workspaces.json")
	original := []byte("original")
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path+".tmp", 0700); err != nil {
		t.Fatal(err)
	}
	if err := saveWithBackup(path, ports.WorkspaceRegistry{}); err == nil {
		t.Fatal("expected save failure")
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != string(original) {
		t.Fatalf("original changed: %q %v", data, err)
	}
	backups, err := filepath.Glob(path + ".backup-*")
	if err != nil || len(backups) != 1 {
		t.Fatalf("backup absent: %v %v", backups, err)
	}
}
