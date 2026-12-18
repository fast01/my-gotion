// Package workspaceregistry persists the list of workspaces in the user's
// config directory. It is an adapter: the application core only sees
// ports.WorkspaceStore.
package workspaceregistry

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"my-gotion/internal/ports"
)

// Store reads and writes <user config dir>/mygotion/workspaces.json and
// creates workspace directories under the user data directory.
type Store struct{}

// New returns a registry store backed by the current user's directories.
func New() *Store { return &Store{} }

// Path returns <user config dir>/mygotion/workspaces.json.
func Path() (string, error) {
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

// DataRoot is where newly created workspaces live.
func DataRoot() (string, error) {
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

// Load reads the registry. A missing file is an empty registry, not an error.
func (Store) Load() (ports.WorkspaceRegistry, error) {
	reg := ports.WorkspaceRegistry{Items: []ports.WorkspaceEntry{}}
	path, err := Path()
	if err != nil {
		return reg, err
	}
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
		reg.Items = []ports.WorkspaceEntry{}
	}
	normalize(&reg)
	return reg, nil
}

// Save writes the registry atomically.
func (Store) Save(reg ports.WorkspaceRegistry) error {
	path, err := Path()
	if err != nil {
		return err
	}
	return save(path, reg)
}

// SaveWithBackup preserves the previous registry before replacing it.
func (Store) SaveWithBackup(reg ports.WorkspaceRegistry) error {
	path, err := Path()
	if err != nil {
		return err
	}
	return saveWithBackup(path, reg)
}

func saveWithBackup(path string, reg ports.WorkspaceRegistry) error {
	original, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("failed to read workspace registry for backup: %w", err)
	}
	backup := path + ".backup-" + time.Now().UTC().Format("20060102T150405.000000000Z")
	f, err := os.OpenFile(backup, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return fmt.Errorf("failed to create workspace registry backup: %w", err)
	}
	_, writeErr := f.Write(original)
	closeErr := f.Close()
	if writeErr != nil || closeErr != nil {
		_ = os.Remove(backup)
		return fmt.Errorf("failed to write workspace registry backup: %w", errors.Join(writeErr, closeErr))
	}
	return save(path, reg)
}

func save(path string, reg ports.WorkspaceRegistry) error {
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

// CreateDir creates the directory of a new workspace and returns its absolute
// path.
func (Store) CreateDir(id string) (string, error) {
	root, err := DataRoot()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(root, id)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", fmt.Errorf("failed to create workspace directory: %w", err)
	}
	return dir, nil
}

// SamePath reports whether two workspace roots name the same directory.
func (Store) SamePath(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// normalize repairs an empty or dangling activeId so callers can rely on it
// naming an existing entry.
func normalize(reg *ports.WorkspaceRegistry) {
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
