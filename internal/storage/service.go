package storage

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/egoist/mygo"
	"github.com/google/uuid"
	"my-gotion/internal/storage/fs"
	"my-gotion/internal/storage/index"
)

// TreeUpdated event broadcast when page hierarchy or titles change.
var TreeUpdated = mygo.NewEvent[bool]("tree_updated")

// PageUpdated event broadcast when a specific page content changes.
var PageUpdated = mygo.NewEvent[string]("page_updated")

// WorkspaceService is exposed to the frontend via mygo.Bind.
type WorkspaceService struct {
	store *fs.PageStore
	index *index.SQLiteIndex
}

// NewWorkspaceService initializes storage and projection index.
func NewWorkspaceService(baseDir, dbPath string) (*WorkspaceService, error) {
	store, err := fs.NewPageStore(baseDir)
	if err != nil {
		return nil, fmt.Errorf("failed to init page store: %w", err)
	}

	idx, err := index.NewSQLiteIndex(dbPath)
	if err != nil {
		return nil, fmt.Errorf("failed to init sqlite index: %w", err)
	}

	svc := &WorkspaceService{
		store: store,
		index: idx,
	}

	pages, err := store.ListPages()
	if err == nil && len(pages) > 0 {
		_ = idx.RebuildIndexFromDisk(pages)
	}

	return svc, nil
}

// Close closes the underlying resources.
func (s *WorkspaceService) Close() error {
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
