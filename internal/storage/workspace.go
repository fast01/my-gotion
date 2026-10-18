package storage

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/google/uuid"
)

// WorkspaceInfo describes one registered workspace.
type WorkspaceInfo struct {
	ID string `json:"id"`
	// Name is the display name shown in the workspace switcher.
	Name string `json:"name"`
	// Path is the absolute workspace root that holds pages/, databases/,
	// assets/ and its own cache.db and sync configuration.
	Path string `json:"path"`
	// Active marks the workspace the service currently serves.
	Active    bool  `json:"active"`
	CreatedAt int64 `json:"createdAt"`
}

// workspaceEntry is one persisted row of workspaces.json. Active is derived
// from the registry's activeId, so it is not stored per entry.
type workspaceEntry struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Path      string `json:"path"`
	CreatedAt int64  `json:"createdAt"`
}

type workspaceRegistry struct {
	ActiveID string           `json:"activeId"`
	Items    []workspaceEntry `json:"items"`
}

// workspaceRegistryPath returns <user config dir>/mygotion/workspaces.json.
func workspaceRegistryPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("failed to resolve user config directory: %w", err)
	}
	return filepath.Join(dir, "mygotion", "workspaces.json"), nil
}

// UserDataDir resolves the platform's per-user data directory. Go has no
// os.UserDataDir, so the documented XDG/Apple/Windows locations are used.
func UserDataDir() (string, error) {
	if dir := os.Getenv("XDG_DATA_HOME"); dir != "" {
		return dir, nil
	}
	if runtime.GOOS == "windows" {
		if dir := os.Getenv("LOCALAPPDATA"); dir != "" {
			return dir, nil
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("failed to resolve user home directory: %w", err)
	}
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(home, "Library", "Application Support"), nil
	case "windows":
		return filepath.Join(home, "AppData", "Local"), nil
	default:
		return filepath.Join(home, ".local", "share"), nil
	}
}

// workspaceDataRoot is where newly created workspaces live.
func workspaceDataRoot() (string, error) {
	dir, err := UserDataDir()
	if err != nil {
		return "", err
	}
	root, err := filepath.Abs(filepath.Join(dir, "mygotion", "workspaces"))
	if err != nil {
		return "", fmt.Errorf("failed to resolve workspace data directory: %w", err)
	}
	return root, nil
}

func readWorkspaceRegistry(path string) (workspaceRegistry, error) {
	reg := workspaceRegistry{Items: []workspaceEntry{}}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return reg, nil
	}
	if err != nil {
		return reg, fmt.Errorf("failed to read workspace registry: %w", err)
	}
	if err := json.Unmarshal(data, &reg); err != nil {
		return reg, fmt.Errorf("corrupt workspace registry %s: %w", path, err)
	}
	if reg.Items == nil {
		reg.Items = []workspaceEntry{}
	}
	normalizeRegistry(&reg)
	return reg, nil
}

func writeWorkspaceRegistry(path string, reg workspaceRegistry) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return fmt.Errorf("failed to create config directory: %w", err)
	}
	data, err := json.MarshalIndent(reg, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal workspace registry: %w", err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		return fmt.Errorf("failed to write workspace registry: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("failed to commit workspace registry: %w", err)
	}
	return nil
}

// normalizeRegistry repairs an empty or dangling activeId so callers can rely
// on it naming an existing entry.
func normalizeRegistry(reg *workspaceRegistry) {
	for _, item := range reg.Items {
		if item.ID == reg.ActiveID {
			return
		}
	}
	if len(reg.Items) == 0 {
		reg.ActiveID = ""
		return
	}
	reg.ActiveID = reg.Items[0].ID
}

func findWorkspace(reg workspaceRegistry, id string) int {
	for i, item := range reg.Items {
		if item.ID == id {
			return i
		}
	}
	return -1
}

func samePath(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

func workspaceInfo(entry workspaceEntry, activeID string) WorkspaceInfo {
	return WorkspaceInfo{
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
	path, err := workspaceRegistryPath()
	if err != nil {
		return err
	}
	reg, err := readWorkspaceRegistry(path)
	if err != nil {
		return err
	}

	position := -1
	for i, item := range reg.Items {
		if samePath(item.Path, s.baseDir) {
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
		reg.Items = append(reg.Items, workspaceEntry{
			ID:        id,
			Name:      name,
			Path:      s.baseDir,
			CreatedAt: time.Now().UnixMilli(),
		})
		position = len(reg.Items) - 1
	}
	reg.ActiveID = reg.Items[position].ID
	return writeWorkspaceRegistry(path, reg)
}

// ListWorkspaces returns every registered workspace with the active one
// marked.
func (s *WorkspaceService) ListWorkspaces() ([]WorkspaceInfo, error) {
	s.registryMu.Lock()
	defer s.registryMu.Unlock()

	path, err := workspaceRegistryPath()
	if err != nil {
		return nil, err
	}
	reg, err := readWorkspaceRegistry(path)
	if err != nil {
		return nil, err
	}

	items := make([]WorkspaceInfo, 0, len(reg.Items))
	for _, entry := range reg.Items {
		items = append(items, workspaceInfo(entry, reg.ActiveID))
	}
	return items, nil
}

// CreateWorkspace creates an isolated workspace directory under the user data
// directory and registers it. It does not switch to it.
func (s *WorkspaceService) CreateWorkspace(name string) (WorkspaceInfo, error) {
	s.registryMu.Lock()
	defer s.registryMu.Unlock()

	name = strings.TrimSpace(name)
	if name == "" {
		name = "Untitled Workspace"
	}

	path, err := workspaceRegistryPath()
	if err != nil {
		return WorkspaceInfo{}, err
	}
	reg, err := readWorkspaceRegistry(path)
	if err != nil {
		return WorkspaceInfo{}, err
	}
	root, err := workspaceDataRoot()
	if err != nil {
		return WorkspaceInfo{}, err
	}

	id := uuid.NewString()
	dir := filepath.Join(root, id)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return WorkspaceInfo{}, fmt.Errorf("failed to create workspace directory: %w", err)
	}

	entry := workspaceEntry{
		ID:        id,
		Name:      name,
		Path:      dir,
		CreatedAt: time.Now().UnixMilli(),
	}
	reg.Items = append(reg.Items, entry)
	if err := writeWorkspaceRegistry(path, reg); err != nil {
		return WorkspaceInfo{}, err
	}
	logger.Info("workspace created", "id", id, "name", name, "path", dir)
	return workspaceInfo(entry, reg.ActiveID), nil
}

// RenameWorkspace changes the display name of a registered workspace.
func (s *WorkspaceService) RenameWorkspace(id, name string) (WorkspaceInfo, error) {
	s.registryMu.Lock()
	defer s.registryMu.Unlock()

	name = strings.TrimSpace(name)
	if name == "" {
		return WorkspaceInfo{}, fmt.Errorf("workspace name is required")
	}

	path, err := workspaceRegistryPath()
	if err != nil {
		return WorkspaceInfo{}, err
	}
	reg, err := readWorkspaceRegistry(path)
	if err != nil {
		return WorkspaceInfo{}, err
	}
	position := findWorkspace(reg, id)
	if position < 0 {
		return WorkspaceInfo{}, fmt.Errorf("workspace %s not found", id)
	}

	reg.Items[position].Name = name
	if err := writeWorkspaceRegistry(path, reg); err != nil {
		return WorkspaceInfo{}, err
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

	path, err := workspaceRegistryPath()
	if err != nil {
		return err
	}
	reg, err := readWorkspaceRegistry(path)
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

	if samePath(targetPath, s.baseDir) {
		reg.ActiveID = target.ID
		if err := writeWorkspaceRegistry(path, reg); err != nil {
			return err
		}
		_ = WorkspaceSwitched.Broadcast(target.ID)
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

	res, err := openWorkspaceResources(targetPath, filepath.Join(targetPath, "cache.db"))
	if err != nil {
		return switchFailure(err, s.restoreWorkspace(oldBase, oldDBPath))
	}
	s.adopt(res)
	if err := s.hydrate(); err != nil {
		res.close()
		return switchFailure(err, s.restoreWorkspace(oldBase, oldDBPath))
	}

	reg.ActiveID = target.ID
	if err := writeWorkspaceRegistry(path, reg); err != nil {
		res.close()
		return switchFailure(err, s.restoreWorkspace(oldBase, oldDBPath))
	}

	s.startSync()
	logger.Info("workspace switched", "id", target.ID, "path", targetPath)
	_ = WorkspaceSwitched.Broadcast(target.ID)
	return nil
}

// restoreWorkspace reopens the workspace that was active before a failed
// switch. The caller holds ioMu and mu.
func (s *WorkspaceService) restoreWorkspace(baseDir, dbPath string) error {
	res, err := openWorkspaceResources(baseDir, dbPath)
	if err != nil {
		return err
	}
	s.adopt(res)
	if err := s.hydrate(); err != nil {
		res.close()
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
