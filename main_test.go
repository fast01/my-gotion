package main

import (
	"os"
	"path/filepath"
	"testing"

	"my-gotion/internal/ports"
)

func TestStartupDataDirFromFinder(t *testing.T) {
	dataHome := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dataHome)
	t.Chdir("/")

	got, err := startupDataDir(ports.WorkspaceRegistry{})
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(dataHome, "mygotion", "workspaces", "default")
	if got != want {
		t.Fatalf("startup directory = %q, want %q", got, want)
	}
}

func TestStartupDataDirPreservesActiveWorkspace(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "existing"), 0755); err != nil {
		t.Fatal(err)
	}
	reg := ports.WorkspaceRegistry{
		ActiveID: "existing",
		Items: []ports.WorkspaceEntry{
			{ID: "other", Path: filepath.Join(root, "other")},
			{ID: "existing", Path: filepath.Join(root, "existing")},
		},
	}
	t.Chdir("/")
	got, err := startupDataDir(reg)
	if err != nil {
		t.Fatal(err)
	}
	if got != reg.Items[1].Path {
		t.Fatalf("startup directory = %q, want existing workspace %q", got, reg.Items[1].Path)
	}
}

func TestStartupDataDirRejectsUnavailableWorkspace(t *testing.T) {
	for _, file := range []bool{false, true} {
		path := filepath.Join(t.TempDir(), "workspace")
		if file {
			if err := os.WriteFile(path, nil, 0600); err != nil {
				t.Fatal(err)
			}
		}
		reg := ports.WorkspaceRegistry{
			ActiveID: "existing",
			Items:    []ports.WorkspaceEntry{{ID: "existing", Path: path}},
		}
		if _, err := startupDataDir(reg); err == nil {
			t.Fatalf("expected unavailable workspace %q to fail", path)
		}
		if !file {
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Fatalf("missing workspace must not be recreated: %v", err)
			}
		}
	}
}

func TestAppServicePing(t *testing.T) {
	app := AppService{}
	if got := app.Ping(); got != "pong" {
		t.Errorf("AppService.Ping() = %v, want pong", got)
	}
}

func TestAppServiceInfo(t *testing.T) {
	app := AppService{}
	info := app.Info()
	if info.OS == "" || info.Arch == "" || info.GoVersion == "" {
		t.Errorf("AppService.Info() returned empty fields: %+v", info)
	}
}
