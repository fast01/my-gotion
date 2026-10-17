package storage

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/google/uuid"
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

// SyncStatusChanged event broadcast when sync state changes.
var SyncStatusChanged = mygo.NewEvent[sync.SyncStatus]("sync_status_changed")

// WorkspaceService is exposed to the frontend via mygo.Bind.
type WorkspaceService struct {
	store           *fs.PageStore
	index           *index.SQLiteIndex
	assetStore      *fs.AssetStore
	assetServer     *server.AssetServer
	dbStore         *fs.DatabaseStore
	syncEngine      *sync.SyncEngine
	syncConfigStore *sync.ConfigStore
}

func NewWorkspaceService(baseDir, dbPath string) (*WorkspaceService, error) {
	store, err := fs.NewPageStore(baseDir)
	if err != nil {
		return nil, fmt.Errorf("failed to init page store: %w", err)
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

	syncConfigStore := sync.NewConfigStore(baseDir)
	syncEngine := sync.NewSyncEngine(baseDir, syncConfigStore)
	syncEngine.SetStatusCallback(func(status sync.SyncStatus) {
		_ = SyncStatusChanged.Broadcast(status)
	})

	svc := &WorkspaceService{
		store:           store,
		index:           idx,
		assetStore:  assetStore,
		assetServer: assetServer,
		dbStore:     dbStore,
		syncEngine:      syncEngine,
		syncConfigStore: syncConfigStore,
	}
	// Hydrate databases index
	dbs, _ := dbStore.ListDatabases()
	for _, d := range dbs {
		_ = idx.UpsertDatabase(d)
	}

	pages, err := store.ListPages()
	if err == nil && len(pages) > 0 {
		_ = idx.RebuildIndexFromDisk(pages)
	}

	return svc, nil
}

// Close closes the underlying resources.
func (s *WorkspaceService) Close() error {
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

// CreatePage creates a new page both on disk and in the projection index.
func (s *WorkspaceService) CreatePage(parentID, title string) (fs.PageDoc, error) {
	if title == "" {
		title = "Untitled"
	}
	now := time.Now().UnixMilli()
	doc := fs.PageDoc{
		ID:        uuid.NewString(),
		ParentID:  parentID,
		Title:     title,
		SortOrder: float64(now),
		CreatedAt: now,
		UpdatedAt: now,
	}

	if err := s.store.SavePage(doc); err != nil {
		return fs.PageDoc{}, fmt.Errorf("failed to save page: %w", err)
	}

	if err := s.index.UpsertPage(doc); err != nil {
		return fs.PageDoc{}, fmt.Errorf("failed to index page: %w", err)
	}
	_ = s.index.UpsertFTS(doc.ID, doc.Title, "")

	_ = TreeUpdated.Broadcast(true)
	return doc, nil
}

// RenamePage updates the title of an existing page.
func (s *WorkspaceService) RenamePage(id, newTitle string) error {
	if newTitle == "" {
		newTitle = "Untitled"
	}

	doc, err := s.store.LoadPage(id)
	if err != nil {
		return fmt.Errorf("page not found: %w", err)
	}

	doc.Title = newTitle
	doc.UpdatedAt = time.Now().UnixMilli()

	if err := s.store.SavePage(doc); err != nil {
		return fmt.Errorf("failed to update page file: %w", err)
	}

	if err := s.index.UpsertPage(doc); err != nil {
		return fmt.Errorf("failed to update page index: %w", err)
	}
	_ = s.index.UpsertFTS(id, newTitle, index.ExtractPlainText(doc.Blocks))

	_ = TreeUpdated.Broadcast(true)
	_ = PageUpdated.Broadcast(id)
	return nil
}

// SavePageContent updates the blocks content of an existing page.
func (s *WorkspaceService) SavePageContent(id string, blocks json.RawMessage) error {
	doc, err := s.store.LoadPage(id)
	if err != nil {
		return fmt.Errorf("failed to load page for content update: %w", err)
	}

	doc.Blocks = blocks
	doc.UpdatedAt = time.Now().UnixMilli()

	if err := s.store.SavePage(doc); err != nil {
		return fmt.Errorf("failed to save page content: %w", err)
	}
	_ = s.index.UpsertFTS(id, doc.Title, index.ExtractPlainText(blocks))

	_ = PageUpdated.Broadcast(id)
	return nil
}

// DeletePage removes a page from disk and the projection index.
func (s *WorkspaceService) DeletePage(id string) error {
	if err := s.store.DeletePage(id); err != nil {
		return fmt.Errorf("failed to delete page file: %w", err)
	}

	if err := s.index.DeletePage(id); err != nil {
		return fmt.Errorf("failed to delete page from index: %w", err)
	}
	_ = s.index.DeleteFTS(id)

	_ = TreeUpdated.Broadcast(true)
	return nil
}

// RebuildIndex scans all JSON files from disk and reconstructs the SQLite index.
func (s *WorkspaceService) RebuildIndex() error {
	pages, err := s.store.ListPages()
	if err != nil {
		return fmt.Errorf("failed to list pages: %w", err)
	}

	if err := s.index.RebuildIndexFromDisk(pages); err != nil {
		return fmt.Errorf("failed to rebuild index: %w", err)
	}

	_ = TreeUpdated.Broadcast(true)
	return nil
}

// MovePage updates parentId and sortOrder of a page atomically.
func (s *WorkspaceService) MovePage(id, newParentID string, newSortOrder float64) error {
	doc, err := s.store.LoadPage(id)
	if err != nil {
		return fmt.Errorf("failed to load page for move: %w", err)
	}

	doc.ParentID = newParentID
	doc.SortOrder = newSortOrder
	doc.UpdatedAt = time.Now().UnixMilli()

	if err := s.store.SavePage(doc); err != nil {
		return fmt.Errorf("failed to save moved page to disk: %w", err)
	}

	if err := s.index.MovePage(id, newParentID, newSortOrder); err != nil {
		return fmt.Errorf("failed to update page move in index: %w", err)
	}

	_ = TreeUpdated.Broadcast(true)
	return nil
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

	return s.assetServer.BaseURL() + hashName, nil
}

// GetAssetBaseURL returns the base URL prefix for asset requests.
func (s *WorkspaceService) GetAssetBaseURL() string {
	return s.assetServer.BaseURL()
}

// SearchPages searches page titles and contents via SQLite FTS5.
func (s *WorkspaceService) SearchPages(query string) ([]index.SearchResult, error) {
	return s.index.SearchPages(query)
}

// CreateDatabase creates a new database with default columns.
func (s *WorkspaceService) CreateDatabase(title string) (fs.DatabaseDoc, error) {
	if title == "" {
		title = "Untitled Database"
	}
	now := time.Now().UnixMilli()
	doc := fs.DatabaseDoc{
		ID:    uuid.NewString(),
		Title: title,
		Columns: []fs.ColumnDef{
			{ID: "title", Name: "Name", Type: fs.ColumnTypeText},
			{ID: "status", Name: "Status", Type: fs.ColumnTypeCheckbox},
			{
				ID:   "tags",
				Name: "Tags",
				Type: fs.ColumnTypeSelect,
				Options: []fs.SelectOption{
					{ID: "opt-1", Name: "Planning", Color: "blue"},
					{ID: "opt-2", Name: "Done", Color: "green"},
				},
			},
		},
		RowIDs:    []string{},
		CreatedAt: now,
		UpdatedAt: now,
	}

	if err := s.dbStore.SaveDatabase(doc); err != nil {
		return fs.DatabaseDoc{}, fmt.Errorf("failed to save database: %w", err)
	}

	if err := s.index.UpsertDatabase(doc); err != nil {
		return fs.DatabaseDoc{}, fmt.Errorf("failed to index database: %w", err)
	}

	_ = DatabaseUpdated.Broadcast(doc.ID)
	return doc, nil
}

// GetDatabase loads a database by ID.
func (s *WorkspaceService) GetDatabase(id string) (fs.DatabaseDoc, error) {
	return s.dbStore.LoadDatabase(id)
}

// ListDatabases returns all databases.
func (s *WorkspaceService) ListDatabases() ([]fs.DatabaseDoc, error) {
	return s.dbStore.ListDatabases()
}

// UpdateDatabaseColumns updates the schema columns of a database.
func (s *WorkspaceService) UpdateDatabaseColumns(id string, columns []fs.ColumnDef) error {
	doc, err := s.dbStore.LoadDatabase(id)
	if err != nil {
		return fmt.Errorf("database not found: %w", err)
	}

	doc.Columns = columns
	doc.UpdatedAt = time.Now().UnixMilli()

	if err := s.dbStore.SaveDatabase(doc); err != nil {
		return fmt.Errorf("failed to save database schema: %w", err)
	}

	if err := s.index.UpsertDatabase(doc); err != nil {
		return fmt.Errorf("failed to update database schema index: %w", err)
	}

	_ = DatabaseUpdated.Broadcast(id)
	return nil
}

// DeleteDatabase deletes a database, all its rows, and the row pages.
func (s *WorkspaceService) DeleteDatabase(id string) error {
	db, err := s.dbStore.LoadDatabase(id)
	if err != nil {
		return fmt.Errorf("database not found: %w", err)
	}

	// Rows own a PageDoc each; remove them so no orphan record pages survive.
	for _, rowID := range db.RowIDs {
		_ = s.store.DeletePage(rowID)
		_ = s.index.DeletePage(rowID)
		_ = s.index.DeleteFTS(rowID)
	}

	if err := s.dbStore.DeleteDatabase(id); err != nil {
		return fmt.Errorf("failed to delete database file: %w", err)
	}
	if err := s.index.DeleteDatabase(id); err != nil {
		return fmt.Errorf("failed to delete database from index: %w", err)
	}
	_ = DatabaseUpdated.Broadcast(id)
	return nil
}

// CreateDatabaseRow creates a new row record and its associated page document.
func (s *WorkspaceService) CreateDatabaseRow(databaseID string, title string, properties json.RawMessage) (fs.DatabaseRow, error) {
	db, err := s.dbStore.LoadDatabase(databaseID)
	if err != nil {
		return fs.DatabaseRow{}, fmt.Errorf("database not found: %w", err)
	}

	if title == "" {
		title = "Untitled Record"
	}
	now := time.Now().UnixMilli()
	rowID := uuid.NewString()

	row := fs.DatabaseRow{
		ID:         rowID,
		DatabaseID: databaseID,
		Title:      title,
		Properties: properties,
		SortOrder:  float64(now),
		CreatedAt:  now,
		UpdatedAt:  now,
	}

	// Row pages are real PageDocs so a record can be opened and edited as a full
	// document. DatabaseID marks them as records: the page tree excludes them.
	pageDoc := fs.PageDoc{
		ID:         rowID,
		Title:      title,
		DatabaseID: databaseID,
		SortOrder:  float64(now),
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	if err := s.store.SavePage(pageDoc); err != nil {
		return fs.DatabaseRow{}, fmt.Errorf("failed to save row page: %w", err)
	}
	if err := s.index.UpsertPage(pageDoc); err != nil {
		return fs.DatabaseRow{}, fmt.Errorf("failed to index row page: %w", err)
	}

	if err := s.index.UpsertDatabaseRow(row); err != nil {
		return fs.DatabaseRow{}, fmt.Errorf("failed to index database row: %w", err)
	}

	db.RowIDs = append(db.RowIDs, rowID)
	db.UpdatedAt = now
	_ = s.dbStore.SaveDatabase(db)

	_ = DatabaseUpdated.Broadcast(databaseID)
	return row, nil
}

// UpdateDatabaseRowProperty updates properties on a row.
func (s *WorkspaceService) UpdateDatabaseRowProperty(databaseID, rowID, title string, properties json.RawMessage) error {
	now := time.Now().UnixMilli()
	row := fs.DatabaseRow{
		ID:         rowID,
		DatabaseID: databaseID,
		Title:      title,
		Properties: properties,
		UpdatedAt:  now,
	}

	if err := s.index.UpsertDatabaseRow(row); err != nil {
		return fmt.Errorf("failed to update row in index: %w", err)
	}

	// Sync title to underlying page file if present
	if doc, err := s.store.LoadPage(rowID); err == nil {
		doc.Title = title
		doc.UpdatedAt = now
		_ = s.store.SavePage(doc)
	}

	_ = DatabaseUpdated.Broadcast(databaseID)
	return nil
}

// DeleteDatabaseRow deletes a row from the database and removes its page doc.
func (s *WorkspaceService) DeleteDatabaseRow(databaseID, rowID string) error {
	_ = s.store.DeletePage(rowID)
	_ = s.index.DeletePage(rowID)
	_ = s.index.DeleteFTS(rowID)
	_ = s.index.DeleteDatabaseRow(rowID)

	db, err := s.dbStore.LoadDatabase(databaseID)
	if err == nil {
		var newRowIDs []string
		for _, id := range db.RowIDs {
			if id != rowID {
				newRowIDs = append(newRowIDs, id)
			}
		}
		db.RowIDs = newRowIDs
		db.UpdatedAt = time.Now().UnixMilli()
		_ = s.dbStore.SaveDatabase(db)
	}

	_ = DatabaseUpdated.Broadcast(databaseID)
	return nil
}

// GetDatabaseRows retrieves all rows for a database with sorting.
func (s *WorkspaceService) GetDatabaseRows(databaseID string, sortCol string, sortAsc bool) ([]fs.DatabaseRow, error) {
	return s.index.GetDatabaseRows(databaseID, sortCol, sortAsc)
}

// GetSyncConfig loads the WebDAV sync configuration.
func (s *WorkspaceService) GetSyncConfig() (sync.SyncConfig, error) {
	return s.syncConfigStore.Load()
}

// SaveSyncConfig saves the WebDAV sync configuration.
func (s *WorkspaceService) SaveSyncConfig(cfg sync.SyncConfig) error {
	return s.syncConfigStore.Save(cfg)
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
