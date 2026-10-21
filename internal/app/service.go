package app

import (
	"encoding/base64"
	"fmt"
	"strings"
	gosync "sync"

	"my-gotion/internal/domain"
	"my-gotion/internal/ports"
)

// WorkspaceService is exposed to the frontend via mygo.Bind. It holds the
// application rules for one workspace root and reaches the outside world only
// through the ports it is given.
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

	store           ports.PageStore
	index           ports.Index
	assetStore      ports.AssetStore
	assetServer     ports.AssetServer
	dbStore         ports.DatabaseStore
	syncedStore     ports.SyncedStore
	syncEngine      ports.SyncController
	syncConfigStore ports.ConfigStore
	renderer        ports.Renderer
	events          ports.EventPublisher
	registry        ports.WorkspaceStore
	factory         ports.ResourcesFactory
}

// NewWorkspaceService builds the service around an opened resource set. The
// caller owns construction of every adapter; this constructor only orders the
// start-up steps the rules require: reconcile the projection with the files,
// register the workspace, then let sync call back into a complete service.
func NewWorkspaceService(
	res ports.Resources,
	factory ports.ResourcesFactory,
	events ports.EventPublisher,
	registry ports.WorkspaceStore,
) (*WorkspaceService, error) {
	svc := &WorkspaceService{
		baseDir:         res.BaseDir,
		tasks:           newTaskRegistry(events),
		store:           res.Pages,
		index:           res.Index,
		assetStore:      res.Assets,
		assetServer:     res.AssetServer,
		dbStore:         res.Databases,
		syncedStore:     res.Synced,
		syncEngine:      res.Sync,
		syncConfigStore: res.Config,
		renderer:        res.Renderer,
		events:          events,
		registry:        registry,
		factory:         factory,
	}

	if err := svc.hydrate(); err != nil {
		res.Close()
		return nil, err
	}
	// The registry lives in the user's config directory, outside the
	// workspace, so even the first run writes nothing into the data tree.
	if err := svc.registerWorkspace(); err != nil {
		res.Close()
		return nil, err
	}

	// The engine calls back into the service after pulling, so it starts last.
	svc.startSync()
	logger.Info("workspace ready", "root", res.BaseDir)

	return svc, nil
}

// adopt makes res the service's live resource set. The caller holds ioMu and
// mu, so no bound call can observe a half-swapped service.
func (s *WorkspaceService) adopt(res ports.Resources) {
	s.baseDir = res.BaseDir
	s.store = res.Pages
	s.index = res.Index
	s.assetStore = res.Assets
	s.assetServer = res.AssetServer
	s.dbStore = res.Databases
	s.syncedStore = res.Synced
	s.syncEngine = res.Sync
	s.syncConfigStore = res.Config
	s.renderer = res.Renderer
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
func (s *WorkspaceService) GetPageTree() ([]domain.PageNode, error) {
	s.ioMu.RLock()
	defer s.ioMu.RUnlock()
	return s.index.GetPageTree()
}

// GetPage loads a single page by ID.
func (s *WorkspaceService) GetPage(id string) (domain.PageDoc, error) {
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
func (s *WorkspaceService) GetSyncConfig() (domain.SyncConfig, error) {
	s.ioMu.RLock()
	defer s.ioMu.RUnlock()
	return s.syncConfigStore.Load()
}

// SaveSyncConfig saves the sync configuration.
func (s *WorkspaceService) SaveSyncConfig(cfg domain.SyncConfig) error {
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
func (s *WorkspaceService) TestSyncConnection(cfg domain.SyncConfig) (int64, error) {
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
func (s *WorkspaceService) GetSyncStatus() domain.SyncStatus {
	s.ioMu.RLock()
	defer s.ioMu.RUnlock()
	return s.syncEngine.GetStatus()
}
