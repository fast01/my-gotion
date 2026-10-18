package storage

import (
	"encoding/base64"
	"fmt"
	"path/filepath"
	"strings"
	gosync "sync"

	"github.com/egoist/mygo"
	"my-gotion/internal/storage/fs"
	"my-gotion/internal/storage/index"
	"my-gotion/internal/storage/server"
	"my-gotion/internal/sync"
)

// TreeUpdated event broadcast when page hierarchy or titles change.
var TreeUpdated = mygo.NewEvent[bool]("tree_updated")

// PageUpdated event broadcast when a specific page content changes.
var PageUpdated = mygo.NewEvent[string]("page_updated")

// DatabaseUpdated event broadcast when database schema or rows change.
var DatabaseUpdated = mygo.NewEvent[string]("database_updated")

// SyncedBlockUpdated event broadcast when a canonical synced block document
// changes; it carries the synced block ID.
var SyncedBlockUpdated = mygo.NewEvent[string]("synced_block_updated")

// SyncStatusChanged event broadcast when sync state changes.
var SyncStatusChanged = mygo.NewEvent[sync.SyncStatus]("sync_status_changed")

// SyncConflict event broadcast when a sync kept a local copy of a file that
// changed on both sides; it carries the name of the conflict file.
var SyncConflict = mygo.NewEvent[string]("sync_conflict")

// WorkspaceService is exposed to the frontend via mygo.Bind.
type WorkspaceService struct {
	// mu serialises every change to the files and the index, and index
	// rebuilds, so a rebuild can never drop a page created while it was reading.
	mu gosync.Mutex

	// ioMu serialises long-running workspace reads (export, backup) against a
	// restore, which replaces the data directories.
	ioMu gosync.RWMutex

	// baseDir is the absolute workspace root. Exports and backups use it to
	// resolve data paths and to keep archives out of the synced tree.
	baseDir string
	tasks   *taskRegistry
	taskWG  gosync.WaitGroup

	store           *fs.PageStore
	index           *index.SQLiteIndex
	assetStore      *fs.AssetStore
	assetServer     *server.AssetServer
	dbStore         *fs.DatabaseStore
	syncedStore     *fs.SyncedBlockStore
	syncEngine      *sync.SyncEngine
	syncConfigStore *sync.ConfigStore
}

func NewWorkspaceService(baseDir, dbPath string) (*WorkspaceService, error) {
	absBaseDir, err := filepath.Abs(baseDir)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve workspace directory: %w", err)
	}
	store, err := fs.NewPageStore(filepath.Join(baseDir, "pages"))
	if err != nil {
		return nil, fmt.Errorf("failed to init page store: %w", err)
	}
	// An earlier layout wrote pages beside pages/ rather than inside it.
	if err := store.AdoptStrayPages(baseDir); err != nil {
		return nil, fmt.Errorf("failed to adopt stray pages: %w", err)
	}

	idx, err := index.NewSQLiteIndex(dbPath)
	if err != nil {
		return nil, fmt.Errorf("failed to init sqlite index: %w", err)
	}

	assetStore, err := fs.NewAssetStore(baseDir)
	if err != nil {
		return nil, fmt.Errorf("failed to init asset store: %w", err)
	}

	assetServer, err := server.NewAssetServer(assetStore.AssetsDir())
	if err != nil {
		return nil, fmt.Errorf("failed to init asset server: %w", err)
	}
	dbStore, err := fs.NewDatabaseStore(baseDir)
	if err != nil {
		return nil, fmt.Errorf("failed to init database store: %w", err)
	}
	syncedStore, err := fs.NewSyncedBlockStore(filepath.Join(baseDir, "synced"))
	if err != nil {
		return nil, fmt.Errorf("failed to init synced block store: %w", err)
	}

	syncConfigStore := sync.NewConfigStore(baseDir)
	syncEngine := sync.NewSyncEngine(baseDir, syncConfigStore)
	syncEngine.SetStatusCallback(func(status sync.SyncStatus) {
		_ = SyncStatusChanged.Broadcast(status)
	})
	syncEngine.SetConflictCallback(func(name string) {
		_ = SyncConflict.Broadcast(name)
	})

	svc := &WorkspaceService{
		baseDir:         absBaseDir,
		tasks:           newTaskRegistry(),
		store:           store,
		index:           idx,
		assetStore:      assetStore,
		assetServer:     assetServer,
		dbStore:         dbStore,
		syncedStore:     syncedStore,
		syncEngine:      syncEngine,
		syncConfigStore: syncConfigStore,
	}

	if err := svc.hydrate(); err != nil {
		_ = assetServer.Close()
		_ = idx.Close()
		return nil, err
	}

	// The engine calls back into the service after pulling, so it starts last.
	svc.startSync()

	return svc, nil
}

// Close closes the underlying resources.
func (s *WorkspaceService) Close() error {
	// Stop background exports first: they read the stores and the index.
	s.tasks.cancelAll()
	s.taskWG.Wait()
	// Stop sync first: a run in flight calls back into the service.
	s.syncEngine.Close()
	_ = s.assetServer.Close()
	return s.index.Close()
}

// GetPageTree returns the hierarchical page tree.
func (s *WorkspaceService) GetPageTree() ([]index.PageNode, error) {
	return s.index.GetPageTree()
}

// GetPage loads a single page by ID.
func (s *WorkspaceService) GetPage(id string) (fs.PageDoc, error) {
	return s.store.LoadPage(id)
}

// UploadAsset saves a base64 encoded asset and returns its full loopback URL.
func (s *WorkspaceService) UploadAsset(filename, base64Data string) (string, error) {
	if idx := strings.Index(base64Data, ","); idx != -1 && strings.HasPrefix(base64Data, "data:") {
		base64Data = base64Data[idx+1:]
	}

	rawBytes, err := base64.StdEncoding.DecodeString(base64Data)
	if err != nil {
		return "", fmt.Errorf("failed to decode base64 asset: %w", err)
	}

	hashName, err := s.assetStore.SaveAsset(filename, rawBytes)
	if err != nil {
		return "", fmt.Errorf("failed to save asset: %w", err)
	}
	s.touch()

	return s.assetServer.BaseURL() + hashName, nil
}

// GetAssetBaseURL returns the base URL prefix for asset requests.
func (s *WorkspaceService) GetAssetBaseURL() string {
	return s.assetServer.BaseURL()
}

// GetSyncConfig loads the WebDAV sync configuration.
func (s *WorkspaceService) GetSyncConfig() (sync.SyncConfig, error) {
	return s.syncConfigStore.Load()
}

// SaveSyncConfig saves the WebDAV sync configuration.
func (s *WorkspaceService) SaveSyncConfig(cfg sync.SyncConfig) error {
	if err := s.syncConfigStore.Save(cfg); err != nil {
		return err
	}
	// Enabling sync, or pointing it elsewhere, should not wait for the next poll.
	s.touch()
	return nil
}

// TestSyncConnection checks WebDAV credentials and returns latency in milliseconds.
func (s *WorkspaceService) TestSyncConnection(cfg sync.SyncConfig) (int64, error) {
	duration, err := s.syncEngine.TestConnection(cfg)
	if err != nil {
		return 0, err
	}
	return duration.Milliseconds(), nil
}

// TriggerSync initiates immediate synchronization.
func (s *WorkspaceService) TriggerSync() error {
	return s.syncEngine.SyncNow()
}

// GetSyncStatus returns the current sync status.
func (s *WorkspaceService) GetSyncStatus() sync.SyncStatus {
	return s.syncEngine.GetStatus()
}
