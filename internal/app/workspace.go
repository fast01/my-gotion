package app

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"my-gotion/internal/ports"
)

// findWorkspace returns the position of id in the registry, or -1.
func findWorkspace(reg ports.WorkspaceRegistry, id string) int {
	for i, item := range reg.Items {
		if item.ID == id {
			return i
		}
	}
	return -1
}

// workspaceInfo projects a stored entry into the view the switcher renders.
func workspaceInfo(entry ports.WorkspaceEntry, activeID string) ports.WorkspaceInfo {
	return ports.WorkspaceInfo{
		ID:        entry.ID,
		Name:      entry.Name,
		Path:      entry.Path,
		Active:    entry.ID == activeID,
		CreatedAt: entry.CreatedAt,
	}
}

// registerWorkspace records the directory this service opened. On the first
// run that entry is "Default" and points at the existing data directory: no
// file is moved, so WebDAV paths and sync baselines keep working.
func (s *WorkspaceService) registerWorkspace() error {
	reg, err := s.registry.Load()
	if err != nil {
		return err
	}

	position := -1
	for i, item := range reg.Items {
		if s.registry.SamePath(item.Path, s.baseDir) {
			position = i
			break
		}
	}
	if position < 0 {
		name := "Default"
		id := "default"
		if len(reg.Items) > 0 {
			id = uuid.NewString()
			name = filepath.Base(s.baseDir)
			if name == "." || name == string(filepath.Separator) || name == "" {
				name = "Workspace"
			}
		}
		reg.Items = append(reg.Items, ports.WorkspaceEntry{
			ID:        id,
			Name:      name,
			Path:      s.baseDir,
			CreatedAt: time.Now().UnixMilli(),
		})
		position = len(reg.Items) - 1
	}
	reg.ActiveID = reg.Items[position].ID
	return s.registry.Save(reg)
}

// ListWorkspaces returns every registered workspace with the active one
// marked.
func (s *WorkspaceService) ListWorkspaces() ([]ports.WorkspaceInfo, error) {
	s.registryMu.Lock()
	defer s.registryMu.Unlock()

	reg, err := s.registry.Load()
	if err != nil {
		return nil, err
	}

	items := make([]ports.WorkspaceInfo, 0, len(reg.Items))
	for _, entry := range reg.Items {
		items = append(items, workspaceInfo(entry, reg.ActiveID))
	}
	return items, nil
}

// CreateWorkspace creates an isolated workspace directory under the user data
// directory and registers it. It does not switch to it.
func (s *WorkspaceService) CreateWorkspace(name string) (ports.WorkspaceInfo, error) {
	s.registryMu.Lock()
	defer s.registryMu.Unlock()

	name = strings.TrimSpace(name)
	if name == "" {
		name = "Untitled Workspace"
	}

	reg, err := s.registry.Load()
	if err != nil {
		return ports.WorkspaceInfo{}, err
	}

	id := uuid.NewString()
	dir, err := s.registry.CreateDir(id)
	if err != nil {
		return ports.WorkspaceInfo{}, err
	}

	entry := ports.WorkspaceEntry{
		ID:        id,
		Name:      name,
		Path:      dir,
		CreatedAt: time.Now().UnixMilli(),
	}
	reg.Items = append(reg.Items, entry)
	if err := s.registry.Save(reg); err != nil {
		return ports.WorkspaceInfo{}, err
	}
	logger.Info("workspace created", "id", id, "name", name, "path", dir)
	return workspaceInfo(entry, reg.ActiveID), nil
}

// RenameWorkspace changes the display name of a registered workspace.
func (s *WorkspaceService) RenameWorkspace(id, name string) (ports.WorkspaceInfo, error) {
	s.registryMu.Lock()
	defer s.registryMu.Unlock()

	name = strings.TrimSpace(name)
	if name == "" {
		return ports.WorkspaceInfo{}, fmt.Errorf("workspace name is required")
	}

	reg, err := s.registry.Load()
	if err != nil {
		return ports.WorkspaceInfo{}, err
	}
	position := findWorkspace(reg, id)
	if position < 0 {
		return ports.WorkspaceInfo{}, fmt.Errorf("workspace %s not found", id)
	}

	reg.Items[position].Name = name
	if err := s.registry.Save(reg); err != nil {
		return ports.WorkspaceInfo{}, err
	}
	logger.Info("workspace renamed", "id", id, "name", name)
	return workspaceInfo(reg.Items[position], reg.ActiveID), nil
}

// SwitchWorkspace tears the current workspace down and opens another one. The
// order is fixed: stop sync, close the cache and asset server, swap the stores,
// reconcile the index, start sync. If any step fails the previous workspace is
// reopened from its files and the error is returned.
func (s *WorkspaceService) SwitchWorkspace(id string) error {
	s.registryMu.Lock()
	defer s.registryMu.Unlock()

	reg, err := s.registry.Load()
	if err != nil {
		return err
	}
	position := findWorkspace(reg, id)
	if position < 0 {
		return fmt.Errorf("workspace %s not found", id)
	}
	target := reg.Items[position]
	targetPath, err := filepath.Abs(target.Path)
	if err != nil {
		return fmt.Errorf("failed to resolve workspace %s: %w", id, err)
	}
	logger.Info("switching workspace", "id", target.ID, "path", targetPath)

	s.stateMu.Lock()
	closed := s.closed
	s.stateMu.Unlock()
	if closed {
		return fmt.Errorf("workspace service is closed")
	}

	// No read, export, backup or restore may run while the stores are swapped.
	s.ioMu.Lock()
	defer s.ioMu.Unlock()

	s.stateMu.Lock()
	closed = s.closed
	s.stateMu.Unlock()
	if closed {
		return fmt.Errorf("workspace service is closed")
	}

	if s.registry.SamePath(targetPath, s.baseDir) {
		reg.ActiveID = target.ID
		if err := s.registry.Save(reg); err != nil {
			return err
		}
		s.events.WorkspaceSwitched(target.ID)
		return nil
	}

	oldBase := s.baseDir
	oldDBPath := filepath.Join(oldBase, "cache.db")

	// Stop sync before acquiring mu: a run in flight calls back into the
	// service and needs mu to rebuild the index. Pause waits for it, Resume
	// releases the run lock Close waits on, and Close aborts polling.
	s.syncEngine.Pause()
	s.syncEngine.Resume()
	s.syncEngine.Close()

	s.mu.Lock()
	defer s.mu.Unlock()

	_ = s.index.Close()
	_ = s.assetServer.Close()

	res, err := s.factory.Open(targetPath, filepath.Join(targetPath, "cache.db"))
	if err != nil {
		return switchFailure(err, s.restoreWorkspace(oldBase, oldDBPath))
	}
	s.adopt(res)
	if err := s.hydrate(); err != nil {
		res.Close()
		return switchFailure(err, s.restoreWorkspace(oldBase, oldDBPath))
	}

	reg.ActiveID = target.ID
	if err := s.registry.Save(reg); err != nil {
		res.Close()
		return switchFailure(err, s.restoreWorkspace(oldBase, oldDBPath))
	}

	s.startSync()
	logger.Info("workspace switched", "id", target.ID, "path", targetPath)
	s.events.WorkspaceSwitched(target.ID)
	return nil
}

// restoreWorkspace reopens the workspace that was active before a failed
// switch. The caller holds ioMu and mu.
func (s *WorkspaceService) restoreWorkspace(baseDir, dbPath string) error {
	res, err := s.factory.Open(baseDir, dbPath)
	if err != nil {
		return err
	}
	s.adopt(res)
	if err := s.hydrate(); err != nil {
		res.Close()
		return err
	}
	s.startSync()
	logger.Info("workspace restored", "root", baseDir, "db", dbPath)
	return nil
}

// switchFailure reports a failed switch and whether the rollback succeeded.
func switchFailure(cause, rollback error) error {
	if rollback != nil {
		return fmt.Errorf("failed to switch workspace: %w (rollback failed: %v)", cause, rollback)
	}
	return fmt.Errorf("failed to switch workspace: %w", cause)
}
