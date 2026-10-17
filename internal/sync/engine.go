package sync

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/studio-b12/gowebdav"
)

// SyncState defines the sync engine operational status.
type SyncState string

const (
	StateSynced  SyncState = "synced"
	StateSyncing SyncState = "syncing"
	StateOffline SyncState = "offline"
	StateError   SyncState = "error"
)

// SyncStatus holds current status and last sync timestamp.
type SyncStatus struct {
	State        SyncState `json:"state"`
	Message      string    `json:"message"`
	LastSyncTime int64     `json:"lastSyncTime"`
}

// FileMeta tracks sync metadata for change detection.
type FileMeta struct {
	Hash    string `json:"hash"`
	ModTime int64  `json:"modTime"`
}

// SyncEngine coordinates incremental WebDAV synchronization and conflict copy generation.
type SyncEngine struct {
	baseDir        string
	configStore    *ConfigStore
	status         SyncStatus
	statusMu       sync.RWMutex
	syncMu         sync.Mutex
	debounceTimer  *time.Timer
	onStatusChange func(status SyncStatus)
	deviceName     string
}

// NewSyncEngine initializes a new SyncEngine instance.
func NewSyncEngine(baseDir string, configStore *ConfigStore) *SyncEngine {
	hostname, err := os.Hostname()
	if err != nil || hostname == "" {
		hostname = "device"
	}
	// Sanitize device name
	deviceName := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' {
			return r
		}
		return '-'
	}, hostname)

	return &SyncEngine{
		baseDir:     baseDir,
		configStore: configStore,
		deviceName:  deviceName,
		status: SyncStatus{
			State:        StateSynced,
			Message:      "Idle",
			LastSyncTime: 0,
		},
	}
}

// SetStatusCallback registers a listener called whenever SyncStatus changes.
func (e *SyncEngine) SetStatusCallback(cb func(status SyncStatus)) {
	e.statusMu.Lock()
	e.onStatusChange = cb
	e.statusMu.Unlock()
}

// GetStatus returns the current sync status.
func (e *SyncEngine) GetStatus() SyncStatus {
	e.statusMu.RLock()
	defer e.statusMu.RUnlock()
	return e.status
}

func (e *SyncEngine) setStatus(state SyncState, msg string) {
	e.statusMu.Lock()
	e.status.State = state
	e.status.Message = msg
	if state == StateSynced {
		e.status.LastSyncTime = time.Now().UnixMilli()
	}
	st := e.status
	cb := e.onStatusChange
	e.statusMu.Unlock()

	if cb != nil {
		cb(st)
	}
}

// TestConnection checks WebDAV credentials and measures connection latency.
func (e *SyncEngine) TestConnection(cfg SyncConfig) (time.Duration, error) {
	if cfg.URL == "" {
		return 0, fmt.Errorf("webdav url is empty")
	}

	client := gowebdav.NewClient(cfg.URL, cfg.Username, cfg.Password)
	client.SetTimeout(5 * time.Second)

	start := time.Now()
	err := client.Connect()
	if err != nil {
		return 0, fmt.Errorf("failed to connect to webdav: %w", err)
	}

	remotePath := cfg.RemotePath
	if remotePath == "" {
		remotePath = "/mygotion"
	}
	_ = client.MkdirAll(remotePath, 0755)

	return time.Since(start), nil
}

// TriggerDebouncedSync schedules a sync run after 3 seconds of idle time.
func (e *SyncEngine) TriggerDebouncedSync() {
	cfg, err := e.configStore.Load()
	if err != nil || !cfg.Enabled || cfg.URL == "" {
		return
	}

	e.statusMu.Lock()
	if e.debounceTimer != nil {
		e.debounceTimer.Stop()
	}
	e.debounceTimer = time.AfterFunc(3*time.Second, func() {
		_ = e.SyncNow()
	})
	e.statusMu.Unlock()
}

// SyncNow executes an immediate bi-directional incremental synchronization.
func (e *SyncEngine) SyncNow() error {
	e.syncMu.Lock()
	defer e.syncMu.Unlock()

	cfg, err := e.configStore.Load()
	if err != nil {
		e.setStatus(StateError, "Failed to load sync configuration")
		return err
	}

	if !cfg.Enabled || cfg.URL == "" {
		return nil
	}

	e.setStatus(StateSyncing, "Connecting to WebDAV...")

	client := gowebdav.NewClient(cfg.URL, cfg.Username, cfg.Password)
	client.SetTimeout(15 * time.Second)

	if err := client.Connect(); err != nil {
		e.setStatus(StateOffline, fmt.Sprintf("WebDAV offline: %v", err))
		return err
	}

	remoteRoot := cfg.RemotePath
	if remoteRoot == "" {
		remoteRoot = "/mygotion"
	}

	// Ensure remote directories exist
	for _, sub := range []string{"pages", "databases", "assets"} {
		_ = client.MkdirAll(path.Join(remoteRoot, sub), 0755)
	}

	e.setStatus(StateSyncing, "Syncing pages...")
	if err := e.syncFolder(client, "pages", remoteRoot, true); err != nil {
		e.setStatus(StateError, fmt.Sprintf("Error syncing pages: %v", err))
		return err
	}

	e.setStatus(StateSyncing, "Syncing databases...")
	if err := e.syncFolder(client, "databases", remoteRoot, false); err != nil {
		e.setStatus(StateError, fmt.Sprintf("Error syncing databases: %v", err))
		return err
	}

	e.setStatus(StateSyncing, "Syncing assets...")
	if err := e.syncAssets(client, remoteRoot); err != nil {
		e.setStatus(StateError, fmt.Sprintf("Error syncing assets: %v", err))
		return err
	}

	e.setStatus(StateSynced, "All changes synchronized")
	return nil
}

func (e *SyncEngine) syncFolder(client *gowebdav.Client, subDir, remoteRoot string, detectConflicts bool) error {
	localDir := filepath.Join(e.baseDir, subDir)
	remoteDir := path.Join(remoteRoot, subDir)

	_ = os.MkdirAll(localDir, 0755)

	// List remote files
	remoteFiles, err := client.ReadDir(remoteDir)
	if err != nil {
		return fmt.Errorf("failed to read remote dir %s: %w", remoteDir, err)
	}
	remoteMap := make(map[string]os.FileInfo)
	for _, rf := range remoteFiles {
		if !rf.IsDir() && strings.HasSuffix(rf.Name(), ".json") {
			remoteMap[rf.Name()] = rf
		}
	}

	// List local files
	localEntries, err := os.ReadDir(localDir)
	if err != nil {
		return fmt.Errorf("failed to read local dir %s: %w", localDir, err)
	}
	localMap := make(map[string]os.DirEntry)
	for _, le := range localEntries {
		if !le.IsDir() && strings.HasSuffix(le.Name(), ".json") && !strings.Contains(le.Name(), ".conflict-") {
			localMap[le.Name()] = le
		}
	}

	// 1. Process local files -> check against remote
	for name, le := range localMap {
		localPath := filepath.Join(localDir, name)
		remotePath := path.Join(remoteDir, name)

		info, err := le.Info()
		if err != nil {
			continue
		}

		rf, existsOnRemote := remoteMap[name]
		if !existsOnRemote {
			// Local only -> upload
			data, err := os.ReadFile(localPath)
			if err == nil {
				_ = client.Write(remotePath, data, 0644)
			}
			continue
		}

		// File exists both locally and remotely
		localMod := info.ModTime()
		remoteMod := rf.ModTime()

		if detectConflicts && remoteMod.After(localMod) {
			// Check if local file was modified after last sync
			lastSync := time.UnixMilli(e.GetStatus().LastSyncTime)
			if e.GetStatus().LastSyncTime > 0 && localMod.After(lastSync) {
				// Conflict: both modified!
				// Save local as conflict copy
				conflictName := fmt.Sprintf("%s.conflict-%s-%d.json", strings.TrimSuffix(name, ".json"), e.deviceName, time.Now().UnixMilli())
				conflictPath := filepath.Join(localDir, conflictName)
				localData, _ := os.ReadFile(localPath)
				_ = os.WriteFile(conflictPath, localData, 0644)

				// Download remote into main local file
				remoteData, err := client.Read(remotePath)
				if err == nil {
					_ = os.WriteFile(localPath, remoteData, 0644)
				}
				continue
			}
		}

		if localMod.After(remoteMod) {
			// Local is newer -> upload
			data, err := os.ReadFile(localPath)
			if err == nil {
				_ = client.Write(remotePath, data, 0644)
			}
		} else if remoteMod.After(localMod) {
			// Remote is newer -> download
			remoteData, err := client.Read(remotePath)
			if err == nil {
				_ = os.WriteFile(localPath, remoteData, 0644)
			}
		}
	}

	// 2. Process remote files missing locally -> download
	for name := range remoteMap {
		if _, existsLocally := localMap[name]; !existsLocally {
			remotePath := path.Join(remoteDir, name)
			localPath := filepath.Join(localDir, name)
			data, err := client.Read(remotePath)
			if err == nil {
				_ = os.WriteFile(localPath, data, 0644)
			}
		}
	}

	return nil
}

func (e *SyncEngine) syncAssets(client *gowebdav.Client, remoteRoot string) error {
	localAssetsDir := filepath.Join(e.baseDir, "assets")
	remoteAssetsDir := path.Join(remoteRoot, "assets")

	_ = os.MkdirAll(localAssetsDir, 0755)

	remoteFiles, err := client.ReadDir(remoteAssetsDir)
	if err != nil {
		return err
	}
	remoteMap := make(map[string]bool)
	for _, rf := range remoteFiles {
		if !rf.IsDir() {
			remoteMap[rf.Name()] = true
		}
	}

	localEntries, err := os.ReadDir(localAssetsDir)
	if err != nil {
		return err
	}
	localMap := make(map[string]bool)
	for _, le := range localEntries {
		if !le.IsDir() {
			localMap[le.Name()] = true
			if !remoteMap[le.Name()] {
				// Local asset not on remote -> upload
				localPath := filepath.Join(localAssetsDir, le.Name())
				data, err := os.ReadFile(localPath)
				if err == nil {
					_ = client.Write(path.Join(remoteAssetsDir, le.Name()), data, 0644)
				}
			}
		}
	}

	// Download remote assets missing locally
	for name := range remoteMap {
		if !localMap[name] {
			data, err := client.Read(path.Join(remoteAssetsDir, name))
			if err == nil {
				_ = os.WriteFile(filepath.Join(localAssetsDir, name), data, 0644)
			}
		}
	}

	return nil
}

// ComputeHash calculates sha256 of data.
func ComputeHash(data []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(data))
}
