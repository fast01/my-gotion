package storage

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"my-gotion/internal/storage/fs"
	"my-gotion/internal/storage/index"
)

// CreatePage creates a new page both on disk and in the projection index.
func (s *WorkspaceService) CreatePage(parentID, title string) (fs.PageDoc, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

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
	s.touch()
	if err := s.indexPage(doc); err != nil {
		return fs.PageDoc{}, err
	}

	_ = TreeUpdated.Broadcast(true)
	return doc, nil
}

// RenamePage updates the title of an existing page.
func (s *WorkspaceService) RenamePage(id, newTitle string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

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
	s.touch()
	if err := s.indexPage(doc); err != nil {
		return err
	}

	_ = TreeUpdated.Broadcast(true)
	_ = PageUpdated.Broadcast(id)
	if doc.DatabaseID != "" {
		_ = DatabaseUpdated.Broadcast(doc.DatabaseID)
	}
	return nil
}

// SavePageContent updates the blocks content of an existing page together
// with the editor schema version they were written with. A negative version
// is rejected; zero means schema version 1 and stays absent on disk.
func (s *WorkspaceService) SavePageContent(id string, schemaVersion int, blocks json.RawMessage) error {
	if schemaVersion < 0 {
		return fmt.Errorf("invalid schema version %d: must not be negative", schemaVersion)
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	doc, err := s.store.LoadPage(id)
	if err != nil {
		return fmt.Errorf("failed to load page for content update: %w", err)
	}

	doc.Blocks = blocks
	doc.SchemaVersion = schemaVersion
	doc.UpdatedAt = time.Now().UnixMilli()

	if err := s.store.SavePage(doc); err != nil {
		return fmt.Errorf("failed to save page content: %w", err)
	}
	s.touch()
	if err := s.indexPage(doc); err != nil {
		return err
	}

	_ = PageUpdated.Broadcast(id)
	return nil
}

// UpdatePageMeta sets a page's icon (an emoji) and cover (a CSS gradient or an
// asset URL). An empty string clears the field.
func (s *WorkspaceService) UpdatePageMeta(id, icon, cover string) (fs.PageDoc, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	doc, err := s.store.LoadPage(id)
	if err != nil {
		return fs.PageDoc{}, fmt.Errorf("page not found: %w", err)
	}

	doc.Icon = icon
	doc.Cover = cover
	doc.UpdatedAt = time.Now().UnixMilli()

	if err := s.store.SavePage(doc); err != nil {
		return fs.PageDoc{}, fmt.Errorf("failed to save page meta: %w", err)
	}
	s.touch()
	if err := s.indexPage(doc); err != nil {
		return fs.PageDoc{}, err
	}

	_ = TreeUpdated.Broadcast(true)
	_ = PageUpdated.Broadcast(id)
	return doc, nil
}

// MovePage updates parentId and sortOrder of a page atomically.
func (s *WorkspaceService) MovePage(id, newParentID string, newSortOrder float64) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	doc, err := s.store.LoadPage(id)
	if err != nil {
		return fmt.Errorf("failed to load page for move: %w", err)
	}

	// A page under its own subtree would drop out of the tree for good.
	if newParentID != "" {
		subtree, err := s.index.DescendantIDs(id, false)
		if err != nil {
			return fmt.Errorf("failed to inspect page subtree: %w", err)
		}
		if slices.Contains(subtree, newParentID) {
			return fmt.Errorf("cannot move a page into itself or its own subpages")
		}
	}

	doc.ParentID = newParentID
	doc.SortOrder = newSortOrder
	doc.UpdatedAt = time.Now().UnixMilli()

	if err := s.store.SavePage(doc); err != nil {
		return fmt.Errorf("failed to save moved page to disk: %w", err)
	}
	s.touch()
	if err := s.indexPage(doc); err != nil {
		return err
	}

	_ = TreeUpdated.Broadcast(true)
	return nil
}

// DeletePage moves a page and its subpages to the trash. Only the page itself
// is stamped; its descendants are hidden through it, so restoring the page
// brings the whole subtree back. A database record cannot be trashed: it is
// removed together with its row.
func (s *WorkspaceService) DeletePage(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	doc, err := s.store.LoadPage(id)
	if err != nil {
		if errors.Is(err, fs.ErrPageNotFound) {
			return nil
		}
		return fmt.Errorf("failed to load page for delete: %w", err)
	}
	if doc.DatabaseID != "" {
		return s.deleteRow(doc.DatabaseID, id)
	}
	if doc.TrashedAt != 0 {
		return nil
	}

	now := time.Now().UnixMilli()
	doc.TrashedAt = now
	doc.UpdatedAt = now
	if err := s.store.SavePage(doc); err != nil {
		return fmt.Errorf("failed to move page to trash: %w", err)
	}
	s.touch()
	if err := s.indexPage(doc); err != nil {
		return err
	}

	_ = TreeUpdated.Broadcast(true)
	return nil
}

// ListTrash returns the roots of the trash, most recently deleted first. The
// subpages of a trashed page are not listed; they come back with it.
func (s *WorkspaceService) ListTrash() ([]index.PageNode, error) {
	return s.index.ListTrash()
}

// RestorePage takes a page out of the trash. If its parent is gone or trashed
// itself, the page returns to the top level so it is visible again.
func (s *WorkspaceService) RestorePage(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	doc, err := s.store.LoadPage(id)
	if err != nil {
		return fmt.Errorf("page not found: %w", err)
	}
	if doc.TrashedAt == 0 {
		return nil
	}

	doc.TrashedAt = 0
	if doc.ParentID != "" && !s.isLiveChain(doc.ParentID) {
		doc.ParentID = ""
	}
	doc.UpdatedAt = time.Now().UnixMilli()

	if err := s.store.SavePage(doc); err != nil {
		return fmt.Errorf("failed to restore page: %w", err)
	}
	s.touch()
	if err := s.indexPage(doc); err != nil {
		return err
	}

	_ = TreeUpdated.Broadcast(true)
	_ = PageUpdated.Broadcast(id)
	return nil
}

// PurgePage permanently deletes a page together with all of its subpages.
func (s *WorkspaceService) PurgePage(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.purge(id); err != nil {
		return err
	}

	_ = TreeUpdated.Broadcast(true)
	return nil
}

// EmptyTrash permanently deletes everything in the trash.
func (s *WorkspaceService) EmptyTrash() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	roots, err := s.index.ListTrash()
	if err != nil {
		return err
	}

	var firstErr error
	for _, root := range roots {
		if err := s.purge(root.ID); err != nil && firstErr == nil {
			firstErr = err
		}
	}

	_ = TreeUpdated.Broadcast(true)
	return firstErr
}

// DuplicatePage deep-copies a page with all of its live subpages. The copy is
// titled "<title> (copy)" and sits right after the original. Duplicating a
// database record adds a new record to the same database instead.
func (s *WorkspaceService) DuplicatePage(id string) (fs.PageDoc, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	src, err := s.store.LoadPage(id)
	if err != nil {
		return fs.PageDoc{}, fmt.Errorf("page not found: %w", err)
	}
	if src.TrashedAt != 0 {
		return fs.PageDoc{}, fmt.Errorf("cannot duplicate a page in the trash")
	}
	now := time.Now().UnixMilli()
	if src.DatabaseID != "" {
		return s.duplicateRow(src, now)
	}

	subtree, err := s.index.DescendantIDs(id, true)
	if err != nil {
		return fs.PageDoc{}, err
	}
	byParent := make(map[string][]fs.PageDoc)
	for _, subID := range subtree {
		if subID == id {
			continue
		}
		// An index entry without a readable file is stale; skip it.
		if sub, err := s.store.LoadPage(subID); err == nil {
			byParent[sub.ParentID] = append(byParent[sub.ParentID], sub)
		}
	}

	root := src
	root.ID = uuid.NewString()
	root.Title = src.Title + " (copy)"
	root.SortOrder = s.sortOrderAfter(src)
	root.CreatedAt, root.UpdatedAt = now, now

	copies := []fs.PageDoc{root}
	visited := map[string]bool{id: true}
	var copyChildren func(oldParentID, newParentID string)
	copyChildren = func(oldParentID, newParentID string) {
		for _, child := range byParent[oldParentID] {
			if visited[child.ID] {
				continue
			}
			visited[child.ID] = true
			dup := child
			dup.ID = uuid.NewString()
			dup.ParentID = newParentID
			dup.CreatedAt, dup.UpdatedAt = now, now
			copies = append(copies, dup)
			copyChildren(child.ID, dup.ID)
		}
	}
	copyChildren(id, root.ID)

	for i, dup := range copies {
		if err := s.store.SavePage(dup); err != nil {
			for _, written := range copies[:i] {
				_ = s.store.DeletePage(written.ID)
			}
			return fs.PageDoc{}, fmt.Errorf("failed to save page copy: %w", err)
		}
	}
	s.touch()
	for _, dup := range copies {
		if err := s.indexPage(dup); err != nil {
			return fs.PageDoc{}, err
		}
	}

	_ = TreeUpdated.Broadcast(true)
	return root, nil
}

// GetBacklinks returns the pages and database records whose content links to
// pageID through a pageLink node.
func (s *WorkspaceService) GetBacklinks(pageID string) ([]index.SearchResult, error) {
	return s.index.GetBacklinks(pageID)
}

// SearchPages searches the titles and contents of pages and database records
// and the titles of databases via SQLite FTS5. Trashed pages are not returned.
func (s *WorkspaceService) SearchPages(query string) ([]index.SearchResult, error) {
	return s.index.SearchPages(query)
}

// indexPage refreshes everything the projection derives from a page: its tree
// entry, its database row (for records), its search entry and its links. The
// page file is written first; a failure here leaves the file as the truth and
// the next rebuild repairs the index.
func (s *WorkspaceService) indexPage(doc fs.PageDoc) error {
	if err := s.index.UpsertPage(doc); err != nil {
		return fmt.Errorf("failed to index page: %w", err)
	}
	if doc.DatabaseID != "" {
		if err := s.index.UpsertDatabaseRow(rowFromPage(doc)); err != nil {
			return fmt.Errorf("failed to index database row: %w", err)
		}
	}
	text, links := index.ExtractContent(doc.Blocks)
	_ = s.index.UpsertFTS(doc.ID, doc.Title, text)
	_ = s.index.ReplacePageLinks(doc.ID, links)
	return nil
}

// rowFromPage projects a record page into the row the table views read.
func rowFromPage(doc fs.PageDoc) fs.DatabaseRow {
	return fs.DatabaseRow{
		ID:         doc.ID,
		DatabaseID: doc.DatabaseID,
		Title:      doc.Title,
		Properties: doc.Properties,
		SortOrder:  doc.SortOrder,
		CreatedAt:  doc.CreatedAt,
		UpdatedAt:  doc.UpdatedAt,
	}
}

// purge hard-deletes a page and its descendants from disk and the index. A
// database record is deleted through its row so the database stays consistent.
func (s *WorkspaceService) purge(id string) error {
	if doc, err := s.store.LoadPage(id); err == nil && doc.DatabaseID != "" {
		return s.deleteRow(doc.DatabaseID, id)
	}

	subtree, err := s.index.DescendantIDs(id, false)
	if err != nil {
		return err
	}

	// Leaves first, so an interrupted purge never strands subpages whose parent
	// is already gone.
	deleted := make([]string, 0, len(subtree))
	var firstErr error
	for i := len(subtree) - 1; i >= 0; i-- {
		if err := s.store.DeletePage(subtree[i]); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		deleted = append(deleted, subtree[i])
	}
	if len(deleted) > 0 {
		s.touch()
	}
	if err := s.index.DeletePages(deleted); err != nil && firstErr == nil {
		firstErr = fmt.Errorf("failed to delete pages from index: %w", err)
	}
	return firstErr
}

// isLiveChain reports whether id and all of its ancestors exist on disk and
// none of them is trashed, i.e. whether a page parented at id would be visible.
func (s *WorkspaceService) isLiveChain(id string) bool {
	seen := make(map[string]bool)
	for id != "" {
		if seen[id] {
			return false
		}
		seen[id] = true
		doc, err := s.store.LoadPage(id)
		if err != nil || doc.TrashedAt != 0 || doc.DatabaseID != "" {
			return false
		}
		id = doc.ParentID
	}
	return true
}

// sortOrderAfter returns a sort order that places a new sibling directly
// after doc.
func (s *WorkspaceService) sortOrderAfter(doc fs.PageDoc) float64 {
	next, found, err := s.index.NextSiblingSortOrder(doc.ParentID, doc.SortOrder)
	if err != nil || !found {
		return doc.SortOrder + 1
	}
	return (doc.SortOrder + next) / 2
}
