// Package bootstrap is the composition root: the only place that knows which
// concrete adapter implements each port. Nothing else may import it.
package bootstrap

import (
	"fmt"
	"path/filepath"

	"my-gotion/internal/adapters/asset"
	"my-gotion/internal/adapters/export"
	"my-gotion/internal/adapters/fs"
	"my-gotion/internal/adapters/sqlite"
	"my-gotion/internal/adapters/sync"
	"my-gotion/internal/app"
	"my-gotion/internal/ports"
)

// factory opens the adapter set rooted at a workspace directory. The service
// keeps it so a workspace switch can open another root without knowing an
// adapter.
type factory struct{}

// Open builds the workspace service for baseDir. It is the only function that
// constructs adapters.
func Open(
	baseDir, dbPath string,
	events ports.EventPublisher,
	registry ports.WorkspaceStore,
) (*app.WorkspaceService, error) {
	res, err := factory{}.Open(baseDir, dbPath)
	if err != nil {
		return nil, err
	}
	return app.NewWorkspaceService(res, factory{}, events, registry)
}

// Open opens every store rooted at baseDir. Stray-page adoption runs here too,
// so a workspace created by an older layout or restored from a backup is
// reconciled like the initial one.
func (factory) Open(baseDir, dbPath string) (ports.Resources, error) {
	absBaseDir, err := filepath.Abs(baseDir)
	if err != nil {
		return ports.Resources{}, fmt.Errorf("failed to resolve workspace directory: %w", err)
	}
	store, err := fs.NewPageStore(filepath.Join(absBaseDir, "pages"))
	if err != nil {
		return ports.Resources{}, fmt.Errorf("failed to init page store: %w", err)
	}
	// An earlier layout wrote pages beside pages/ rather than inside it.
	if err := store.AdoptStrayPages(absBaseDir); err != nil {
		return ports.Resources{}, fmt.Errorf("failed to adopt stray pages: %w", err)
	}

	idx, err := sqlite.NewSQLiteIndex(dbPath)
	if err != nil {
		return ports.Resources{}, fmt.Errorf("failed to init sqlite index: %w", err)
	}

	assetStore, err := fs.NewAssetStore(absBaseDir)
	if err != nil {
		_ = idx.Close()
		return ports.Resources{}, fmt.Errorf("failed to init asset store: %w", err)
	}

	assetServer, err := asset.NewAssetServer(assetStore.AssetsDir())
	if err != nil {
		_ = idx.Close()
		return ports.Resources{}, fmt.Errorf("failed to init asset server: %w", err)
	}
	dbStore, err := fs.NewDatabaseStore(absBaseDir)
	if err != nil {
		_ = assetServer.Close()
		_ = idx.Close()
		return ports.Resources{}, fmt.Errorf("failed to init database store: %w", err)
	}
	syncedStore, err := fs.NewSyncedBlockStore(filepath.Join(absBaseDir, "synced"))
	if err != nil {
		_ = assetServer.Close()
		_ = idx.Close()
		return ports.Resources{}, fmt.Errorf("failed to init synced block store: %w", err)
	}

	syncConfigStore := sync.NewConfigStore(absBaseDir)
	syncEngine := sync.NewSyncEngine(absBaseDir, syncConfigStore)

	return ports.Resources{
		BaseDir:     absBaseDir,
		Pages:       store,
		Index:       idx,
		Assets:      assetStore,
		AssetServer: assetServer,
		Databases:   dbStore,
		Synced:      syncedStore,
		Sync:        syncEngine,
		Config:      syncConfigStore,
		Renderer:    export.Renderer{},
	}, nil
}
