package app

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	gosync "sync"
	"testing"

	"my-gotion/internal/adapters/export"
	"my-gotion/internal/adapters/fs"
	"my-gotion/internal/adapters/sqlite"
	"my-gotion/internal/adapters/sync"
	"my-gotion/internal/domain"
	"my-gotion/internal/ports"
)

// testResourcesAt opens the same adapter set the composition root would, but
// without a real asset listener and without any event registration.
func testResourcesAt(root string) (ports.Resources, error) {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return ports.Resources{}, err
	}
	store, err := fs.NewPageStore(filepath.Join(absRoot, "pages"))
	if err != nil {
		return ports.Resources{}, err
	}
	if err := store.AdoptStrayPages(absRoot); err != nil {
		return ports.Resources{}, err
	}
	idx, err := sqlite.NewSQLiteIndex(filepath.Join(absRoot, "cache.db"))
	if err != nil {
		return ports.Resources{}, err
	}
	assetStore, err := fs.NewAssetStore(absRoot)
	if err != nil {
		_ = idx.Close()
		return ports.Resources{}, err
	}
	dbStore, err := fs.NewDatabaseStore(absRoot)
	if err != nil {
		_ = idx.Close()
		return ports.Resources{}, err
	}
	syncedStore, err := fs.NewSyncedBlockStore(filepath.Join(absRoot, "synced"))
	if err != nil {
		_ = idx.Close()
		return ports.Resources{}, err
	}
	configStore := sync.NewConfigStore(absRoot)
	return ports.Resources{
		BaseDir:     absRoot,
		Pages:       store,
		Index:       idx,
		Assets:      assetStore,
		AssetServer: fakeAssetServer{},
		Databases:   dbStore,
		Synced:      syncedStore,
		Sync:        sync.NewSyncEngine(absRoot, configStore),
		Config:      configStore,
		Renderer:    export.Renderer{},
	}, nil
}

// testFactory reopens a workspace root for switch and restore tests.
type testFactory struct{}

func (testFactory) Open(baseDir, dbPath string) (ports.Resources, error) {
	return testResourcesAt(baseDir)
}

// fakeAssetServer publishes a loopback URL without opening a listener, so unit
// tests never bind a port.
type fakeAssetServer struct{}

func (fakeAssetServer) BaseURL() string { return "http://127.0.0.1:1/assets/" }
func (fakeAssetServer) Close() error    { return nil }

// recordingEvents records every notification the service publishes.
type recordingEvents struct {
	mu gosync.Mutex

	treeUpdated       int
	pageUpdated       []string
	databaseUpdated   []string
	syncedBlockIDs    []string
	syncStatuses      []domain.SyncStatus
	syncConflicts     []string
	workspaceSwitches []string
	taskProgress      []ports.TaskProgress
}

func (e *recordingEvents) TreeUpdated() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.treeUpdated++
}

func (e *recordingEvents) PageUpdated(id string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.pageUpdated = append(e.pageUpdated, id)
}

func (e *recordingEvents) DatabaseUpdated(id string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.databaseUpdated = append(e.databaseUpdated, id)
}

func (e *recordingEvents) SyncedBlockUpdated(id string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.syncedBlockIDs = append(e.syncedBlockIDs, id)
}

func (e *recordingEvents) SyncStatusChanged(status domain.SyncStatus) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.syncStatuses = append(e.syncStatuses, status)
}

func (e *recordingEvents) SyncConflict(name string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.syncConflicts = append(e.syncConflicts, name)
}

func (e *recordingEvents) WorkspaceSwitched(id string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.workspaceSwitches = append(e.workspaceSwitches, id)
}

func (e *recordingEvents) TaskProgress(progress ports.TaskProgress) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.taskProgress = append(e.taskProgress, progress)
}

// treeUpdates returns how many tree_updated events were published.
func (e *recordingEvents) treeUpdates() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.treeUpdated
}

// lastSyncedBlock returns the last synced block ID and how many were announced.
func (e *recordingEvents) lastSyncedBlock() (string, int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.syncedBlockIDs) == 0 {
		return "", 0
	}
	return e.syncedBlockIDs[len(e.syncedBlockIDs)-1], len(e.syncedBlockIDs)
}

// memRegistry is an in-memory ports.WorkspaceStore rooted at a test directory,
// so unit tests never read or write the developer's config.
type memRegistry struct {
	mu   gosync.Mutex
	root string
	reg  ports.WorkspaceRegistry
}

func newMemRegistry(root string) *memRegistry {
	return &memRegistry{root: root, reg: ports.WorkspaceRegistry{Items: []ports.WorkspaceEntry{}}}
}

func (m *memRegistry) Load() (ports.WorkspaceRegistry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := m.reg
	out.Items = append([]ports.WorkspaceEntry{}, m.reg.Items...)
	return out, nil
}

func (m *memRegistry) Save(reg ports.WorkspaceRegistry) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	reg.Items = append([]ports.WorkspaceEntry{}, reg.Items...)
	m.reg = reg
	return nil
}

func (m *memRegistry) CreateDir(id string) (string, error) {
	dir := filepath.Join(m.root, id)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	return dir, nil
}

func (m *memRegistry) SamePath(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// openWorkspace opens a service over root with an in-memory registry.
func openWorkspace(t *testing.T, root string) *WorkspaceService {
	t.Helper()
	return openWorkspaceWithRegistry(t, root, newMemRegistry(root))
}

// openWorkspaceWithRegistry opens a service over root with the given registry.
func openWorkspaceWithRegistry(t *testing.T, root string, registry ports.WorkspaceStore) *WorkspaceService {
	t.Helper()
	res, err := testResourcesAt(root)
	if err != nil {
		t.Fatalf("failed to open resources: %v", err)
	}
	svc, err := NewWorkspaceService(res, testFactory{}, &recordingEvents{}, registry)
	if err != nil {
		t.Fatalf("NewWorkspaceService failed: %v", err)
	}
	t.Cleanup(func() { _ = svc.Close() })
	return svc
}
