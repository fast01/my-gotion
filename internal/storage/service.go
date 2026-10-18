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

// WorkspaceSwitched event broadcast after a workspace switch completed; it
// carries the ID of the workspace now active.
var WorkspaceSwitched = mygo.NewEvent[string]("workspace_switched")

// WorkspaceService is exposed to the frontend via mygo.Bind.
type WorkspaceService struct {
	// mu serialises every change to the files and the index, and index
	// rebuilds, so a rebuild can never drop a page created while it was reading.
	mu gosync.Mutex

	// ioMu serialises long-running workspace reads (export, backup) against a
	// restore, which replaces the data directories.
	ioMu gosync.RWMutex

	// registryMu serialises reads and writes of workspaces.json, including a
	// switch that keeps the registry and the live resources in step.
	registryMu gosync.Mutex

	// stateMu guards closed, which makes Close idempotent and stops a switch
	// from starting while the service is shutting down.
	stateMu gosync.Mutex
	closed  bool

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
	res, err := openWorkspaceResources(baseDir, dbPath)
	if err != nil {
		return nil, err
	}

	svc := &WorkspaceService{
		baseDir:         res.baseDir,
		tasks:           newTaskRegistry(),
		store:           res.store,
		index:           res.index,
		assetStore:      res.assetStore,
		assetServer:     res.assetServer,
		dbStore:         res.dbStore,
		syncedStore:     res.syncedStore,
		syncEngine:      res.syncEngine,
		syncConfigStore: res.syncConfigStore,
	}

	if err := svc.hydrate(); err != nil {
		res.close()
		return nil, err
	}
	// The registry lives in the user's config directory, outside the
	// workspace, so even the first run writes nothing into the data tree.
	if err := svc.registerWorkspace(); err != nil {
		res.close()
		return nil, err
	}

	// The engine calls back into the service after pulling, so it starts last.
	svc.startSync()
	logger.Info("workspace ready", "root", res.baseDir, "db", dbPath)

	return svc, nil
}

// workspaceResources holds every store one workspace root owns. Switching
// workspaces opens a fresh set and swaps it in.
type workspaceResources struct {
	baseDir         string
	store           *fs.PageStore
	index           *index.SQLiteIndex
	assetStore      *fs.AssetStore
	assetServer     *server.AssetServer
	dbStore         *fs.DatabaseStore
	syncedStore     *fs.SyncedBlockStore
	syncEngine      *sync.SyncEngine
	syncConfigStore *sync.ConfigStore
}

// openWorkspaceResources opens every store rooted at baseDir. Stray-page
// adoption runs here too, so a workspace created by an older layout or
// restored from a backup is reconciled like the initial one.
func openWorkspaceResources(baseDir, dbPath string) (*workspaceResources, error) {
	absBaseDir, err := filepath.Abs(baseDir)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve workspace directory: %w", err)
	}
	store, err := fs.NewPageStore(filepath.Join(absBaseDir, "pages"))
	if err != nil {
		return nil, fmt.Errorf("failed to init page store: %w", err)
	}
	// An earlier layout wrote pages beside pages/ rather than inside it.
	if err := store.AdoptStrayPages(absBaseDir); err != nil {
		return nil, fmt.Errorf("failed to adopt stray pages: %w", err)
	}

	idx, err := index.NewSQLiteIndex(dbPath)
	if err != nil {
		return nil, fmt.Errorf("failed to init sqlite index: %w", err)
	}

	assetStore, err := fs.NewAssetStore(absBaseDir)
	if err != nil {
		_ = idx.Close()
		return nil, fmt.Errorf("failed to init asset store: %w", err)
	}

	assetServer, err := server.NewAssetServer(assetStore.AssetsDir())
	if err != nil {
		_ = idx.Close()
		return nil, fmt.Errorf("failed to init asset server: %w", err)
	}
	dbStore, err := fs.NewDatabaseStore(absBaseDir)
	if err != nil {
		_ = assetServer.Close()
		_ = idx.Close()
		return nil, fmt.Errorf("failed to init database store: %w", err)
	}
	syncedStore, err := fs.NewSyncedBlockStore(filepath.Join(absBaseDir, "synced"))
	if err != nil {
		_ = assetServer.Close()
		_ = idx.Close()
		return nil, fmt.Errorf("failed to init synced block store: %w", err)
	}

	syncConfigStore := sync.NewConfigStore(absBaseDir)
	syncEngine := sync.NewSyncEngine(absBaseDir, syncConfigStore)
	syncEngine.SetStatusCallback(func(status sync.SyncStatus) {
		_ = SyncStatusChanged.Broadcast(status)
	})
	syncEngine.SetConflictCallback(func(name string) {
		_ = SyncConflict.Broadcast(name)
	})

	return &workspaceResources{
		baseDir:         absBaseDir,
		store:           store,
		index:           idx,
		assetStore:      assetStore,
		assetServer:     assetServer,
		dbStore:         dbStore,
		syncedStore:     syncedStore,
		syncEngine:      syncEngine,
		syncConfigStore: syncConfigStore,
	}, nil
}

// adopt makes res the service's live resource set. The caller holds ioMu and
// mu, so no bound call can observe a half-swapped service.
func (s *WorkspaceService) adopt(res *workspaceResources) {
	s.baseDir = res.baseDir
	s.store = res.store
	s.index = res.index
	s.assetStore = res.assetStore
	s.assetServer = res.assetServer
	s.dbStore = res.dbStore
	s.syncedStore = res.syncedStore
	s.syncEngine = res.syncEngine
	s.syncConfigStore = res.syncConfigStore
}

func (r *workspaceResources) close() {
	r.syncEngine.Close()
	_ = r.assetServer.Close()
	_ = r.index.Close()
}

// Close closes the underlying resources. It is safe to call more than once and
// waits for a switch or restore that is already running.
func (s *WorkspaceService) Close() error {
	s.stateMu.Lock()
	if s.closed {
		s.stateMu.Unlock()
		return nil
	}
	s.closed = true
	s.stateMu.Unlock()

	// Stop background exports first: they read the stores and the index. They
	// are waited on before taking mu, because a restore task may hold it.
	s.tasks.cancelAll()
	s.taskWG.Wait()

	// A switch or restore may still hold these locks; once it is done no
	// bound call can touch the resources we are about to close.
	s.ioMu.Lock()
	defer s.ioMu.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()

	s.syncEngine.Close()
	_ = s.assetServer.Close()
	return s.index.Close()
}

// GetPageTree returns the hierarchical page tree.
func (s *WorkspaceService) GetPageTree() ([]index.PageNode, error) {
	s.ioMu.RLock()
	defer s.ioMu.RUnlock()
	return s.index.GetPageTree()
}

// GetPage loads a single page by ID.
func (s *WorkspaceService) GetPage(id string) (fs.PageDoc, error) {
	s.ioMu.RLock()
	defer s.ioMu.RUnlock()
	return s.store.LoadPage(id)
}

// UploadAsset saves a base64 encoded asset and returns its full loopback URL.
func (s *WorkspaceService) UploadAsset(filename, base64Data string) (string, error) {
	s.ioMu.RLock()
	defer s.ioMu.RUnlock()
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
	s.ioMu.RLock()
	defer s.ioMu.RUnlock()
	return s.assetServer.BaseURL()
}

// GetSyncConfig loads the sync configuration.
func (s *WorkspaceService) GetSyncConfig() (sync.SyncConfig, error) {
	s.ioMu.RLock()
	defer s.ioMu.RUnlock()
	return s.syncConfigStore.Load()
}

// SaveSyncConfig saves the sync configuration.
func (s *WorkspaceService) SaveSyncConfig(cfg sync.SyncConfig) error {
	s.ioMu.RLock()
	defer s.ioMu.RUnlock()
	if err := s.syncConfigStore.Save(cfg); err != nil {
		return err
	}
	// Enabling sync, or pointing it elsewhere, should not wait for the next poll.
	s.touch()
	return nil
}

// TestSyncConnection checks the configured backend and returns latency in milliseconds.
func (s *WorkspaceService) TestSyncConnection(cfg sync.SyncConfig) (int64, error) {
	s.ioMu.RLock()
	defer s.ioMu.RUnlock()
	duration, err := s.syncEngine.TestConnection(cfg)
	if err != nil {
		return 0, err
	}
	return duration.Milliseconds(), nil
}

// TriggerSync initiates immediate synchronization.
func (s *WorkspaceService) TriggerSync() error {
	s.ioMu.RLock()
	defer s.ioMu.RUnlock()
	return s.syncEngine.SyncNow()
}

// GetSyncStatus returns the current sync status.
func (s *WorkspaceService) GetSyncStatus() sync.SyncStatus {
	s.ioMu.RLock()
	defer s.ioMu.RUnlock()
	return s.syncEngine.GetStatus()
}
