package main

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"my-gotion/internal/ports"
)

func allowStartupInitialization() error { return nil }

func recoveryWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "pages"), 0755); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestRecoverStartupWorkspacePreservesRecord(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "moved")
	selected := recoveryWorkspace(t)
	reg := ports.WorkspaceRegistry{ActiveID: "work", Items: []ports.WorkspaceEntry{
		{ID: "work", Name: "My notes", Path: missing, CreatedAt: 123},
		{ID: "other", Name: "Other", Path: t.TempDir()},
	}}
	cause := errors.New("original location is missing")
	got, err := recoverStartupWorkspace(reg, cause, func(problem error) (string, error) {
		if !errors.Is(problem, cause) {
			t.Fatalf("prompt omitted original error: %v", problem)
		}
		return selected, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	want := reg.Items[0]
	want.Path = selected
	if got.ActiveID != "work" || len(got.Items) != 2 || got.Items[0] != want || got.Items[1] != reg.Items[1] {
		t.Fatalf("recovery lost workspace identity: %+v", got)
	}
	if reg.Items[0].Path != missing {
		t.Fatal("recovery mutated the original registry before saving")
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatalf("old directory must not be recreated: %v", err)
	}
	if dir, err := startupDataDir(got); err != nil || dir != selected {
		t.Fatalf("recovered workspace cannot start: %q, %v", dir, err)
	}
}

func TestRecoverStartupWorkspaceRetriesCanceledOrInvalidSelection(t *testing.T) {
	valid := recoveryWorkspace(t)
	notWorkspace := t.TempDir()
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0600); err != nil {
		t.Fatal(err)
	}
	choices := []string{"", file, notWorkspace, valid}
	reg := ports.WorkspaceRegistry{ActiveID: "work", Items: []ports.WorkspaceEntry{{ID: "work", Path: "/missing-workspace"}}}
	calls := 0
	got, err := recoverStartupWorkspace(reg, errors.New("missing"), func(problem error) (string, error) {
		if calls >= len(choices) {
			t.Fatal("valid selection was not accepted")
		}
		if calls == 3 && !strings.Contains(problem.Error(), "pages") {
			t.Fatalf("invalid workspace prompt must explain the expected root: %v", problem)
		}
		choice := choices[calls]
		calls++
		return choice, nil
	})
	if err != nil || calls != len(choices) || got.Items[0].Path != valid {
		t.Fatalf("recovery = %+v, %v; prompts = %d", got, err, calls)
	}
	if _, err := os.Stat(filepath.Join(notWorkspace, "pages")); !os.IsNotExist(err) {
		t.Fatalf("invalid selection must not be initialized: %v", err)
	}
}

func TestRecoverStartupWorkspaceCanExitWithoutChanges(t *testing.T) {
	reg := ports.WorkspaceRegistry{ActiveID: "work", Items: []ports.WorkspaceEntry{{ID: "work", Path: "/missing-workspace"}}}
	got, err := recoverStartupWorkspace(reg, errors.New("missing"), func(error) (string, error) {
		return "", errStartupCanceled
	})
	if !errors.Is(err, errStartupCanceled) || !reflect.DeepEqual(got, reg) {
		t.Fatalf("cancel changed registry: %+v, %v", got, err)
	}
}

func TestRecoverStartupWorkspacePropagatesDialogError(t *testing.T) {
	reg := ports.WorkspaceRegistry{ActiveID: "work", Items: []ports.WorkspaceEntry{{ID: "work", Path: "/missing-workspace"}}}
	failure := errors.New("directory picker unavailable")
	got, err := recoverStartupWorkspace(reg, errors.New("missing"), func(error) (string, error) {
		return "", failure
	})
	if !errors.Is(err, failure) || !reflect.DeepEqual(got, reg) {
		t.Fatalf("dialog failure = %+v, %v", got, err)
	}
}

func TestRecoverStartupWorkspaceReusesRegisteredDirectory(t *testing.T) {
	selected := recoveryWorkspace(t)
	reg := ports.WorkspaceRegistry{ActiveID: "lost", Items: []ports.WorkspaceEntry{
		{ID: "lost", Path: "/missing-workspace"},
		{ID: "available", Path: selected},
	}}
	got, err := recoverStartupWorkspace(reg, errors.New("missing"), func(error) (string, error) { return selected, nil })
	if err != nil || got.ActiveID != "available" || !reflect.DeepEqual(got.Items, reg.Items) {
		t.Fatalf("registered workspace was duplicated: %+v, %v", got, err)
	}
}

func TestStartupDataDirRejectsEmptyRegisteredPath(t *testing.T) {
	reg := ports.WorkspaceRegistry{ActiveID: "lost", Items: []ports.WorkspaceEntry{{ID: "lost"}}}
	if _, err := startupDataDir(reg); err == nil {
		t.Fatal("an empty registered path must prompt recovery instead of opening a new workspace")
	}
}

type startupRegistryFixture struct {
	reg       ports.WorkspaceRegistry
	backupErr error
	backups   int
}

func (s *startupRegistryFixture) Load() (ports.WorkspaceRegistry, error) { return s.reg, nil }
func (s *startupRegistryFixture) Save(reg ports.WorkspaceRegistry) error {
	s.reg = reg
	return nil
}
func (s *startupRegistryFixture) SaveWithBackup(reg ports.WorkspaceRegistry) error {
	if s.backupErr != nil {
		return s.backupErr
	}
	s.backups++
	return s.Save(reg)
}
func (s *startupRegistryFixture) CreateDir(string) (string, error) {
	return "", errors.New("unexpected new workspace creation during startup")
}
func (s *startupRegistryFixture) SamePath(a, b string) bool {
	return filepath.Clean(a) == filepath.Clean(b)
}

func TestOpenStartupWorkspaceRecoversBeforeOpeningResources(t *testing.T) {
	selected := recoveryWorkspace(t)
	missing := filepath.Join(t.TempDir(), "missing")
	registry := &startupRegistryFixture{reg: ports.WorkspaceRegistry{ActiveID: "work", Items: []ports.WorkspaceEntry{{ID: "work", Path: missing}}}}
	svc, err := openStartupWorkspace(registry, func(error) (string, error) { return selected, nil }, allowStartupInitialization)
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	if registry.backups != 1 || registry.reg.Items[0].Path != selected {
		t.Fatalf("recovery was not persisted with backup: %+v", registry)
	}
	if _, err := os.Stat(filepath.Join(selected, "cache.db")); err != nil {
		t.Fatalf("selected workspace was not initialized: %v", err)
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatalf("unavailable workspace was recreated: %v", err)
	}
}

func TestOpenStartupWorkspaceBackupFailureDoesNotOpenResources(t *testing.T) {
	selected := recoveryWorkspace(t)
	failure := errors.New("cannot create config backup")
	registry := &startupRegistryFixture{backupErr: failure, reg: ports.WorkspaceRegistry{ActiveID: "work", Items: []ports.WorkspaceEntry{{ID: "work", Path: "/missing-workspace"}}}}
	svc, err := openStartupWorkspace(registry, func(error) (string, error) { return selected, nil }, allowStartupInitialization)
	if svc != nil || !errors.Is(err, failure) {
		t.Fatalf("backup failure = %v, %v", svc, err)
	}
	if registry.reg.Items[0].Path != "/missing-workspace" {
		t.Fatal("failed backup replaced the registered workspace")
	}
	if _, err := os.Stat(filepath.Join(selected, "cache.db")); !os.IsNotExist(err) {
		t.Fatalf("workspace initialized despite backup failure: %v", err)
	}
}

func TestOpenStartupWorkspacePreservesAvailableWorkspace(t *testing.T) {
	root := recoveryWorkspace(t)
	registry := &startupRegistryFixture{reg: ports.WorkspaceRegistry{ActiveID: "work", Items: []ports.WorkspaceEntry{{ID: "work", Path: root}}}}
	svc, err := openStartupWorkspace(registry, func(error) (string, error) {
		t.Fatal("available workspace unexpectedly prompted for relocation")
		return "", nil
	}, allowStartupInitialization)
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	if registry.backups != 0 || registry.reg.ActiveID != "work" || registry.reg.Items[0].Path != root {
		t.Fatalf("normal startup changed workspace: %+v", registry)
	}
}
