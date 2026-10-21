package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"my-gotion/internal/domain"
)

// CreatePage creates a new page both on disk and in the projection index.
func (s *WorkspaceService) CreatePage(parentID, title string) (domain.PageDoc, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if title == "" {
		title = "Untitled"
	}
	now := time.Now().UnixMilli()
	doc := domain.PageDoc{
		ID:        uuid.NewString(),
		ParentID:  parentID,
		Title:     title,
		SortOrder: float64(now),
		CreatedAt: now,
		UpdatedAt: now,
	}

	if err := s.store.SavePage(doc); err != nil {
		return domain.PageDoc{}, fmt.Errorf("failed to save page: %w", err)
	}
	s.touch()
	if err := s.indexPage(doc); err != nil {
		return domain.PageDoc{}, err
	}

	s.events.TreeUpdated()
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

	s.events.TreeUpdated()
	s.events.PageUpdated(id)
	if doc.DatabaseID != "" {
		s.events.DatabaseUpdated(doc.DatabaseID)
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

	s.events.PageUpdated(id)
	return nil
}

// UpdatePageMeta sets a page's icon (an emoji) and cover (a CSS gradient or an
// asset URL). An empty string clears the field.
func (s *WorkspaceService) UpdatePageMeta(id, icon, cover string) (domain.PageDoc, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	doc, err := s.store.LoadPage(id)
	if err != nil {
		return domain.PageDoc{}, fmt.Errorf("page not found: %w", err)
	}

	doc.Icon = icon
	doc.Cover = cover
	doc.UpdatedAt = time.Now().UnixMilli()

	if err := s.store.SavePage(doc); err != nil {
		return domain.PageDoc{}, fmt.Errorf("failed to save page meta: %w", err)
	}
	s.touch()
	if err := s.indexPage(doc); err != nil {
		return domain.PageDoc{}, err
	}

	s.events.TreeUpdated()
	s.events.PageUpdated(id)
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

	s.events.TreeUpdated()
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
		if errors.Is(err, domain.ErrPageNotFound) {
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

	s.events.TreeUpdated()
	return nil
}

// ListTrash returns the roots of the trash, most recently deleted first. The
// subpages of a trashed page are not listed; they come back with it.
func (s *WorkspaceService) ListTrash() ([]domain.PageNode, error) {
	s.ioMu.RLock()
	defer s.ioMu.RUnlock()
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

	s.events.TreeUpdated()
	s.events.PageUpdated(id)
	return nil
}

// PurgePage permanently deletes a page together with all of its subpages.
func (s *WorkspaceService) PurgePage(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.purge(id); err != nil {
		return err
	}

	s.events.TreeUpdated()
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

	s.events.TreeUpdated()
	return firstErr
}

// DuplicatePage deep-copies a page with all of its live subpages. The copy is
// titled "<title> (copy)" and sits right after the original. Duplicating a
// database record adds a new record to the same database instead.
func (s *WorkspaceService) DuplicatePage(id string) (domain.PageDoc, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	src, err := s.store.LoadPage(id)
	if err != nil {
		return domain.PageDoc{}, fmt.Errorf("page not found: %w", err)
	}
	if src.TrashedAt != 0 {
		return domain.PageDoc{}, fmt.Errorf("cannot duplicate a page in the trash")
	}
	now := time.Now().UnixMilli()
	if src.DatabaseID != "" {
		return s.duplicateRow(src, now)
	}

	subtree, err := s.index.DescendantIDs(id, true)
	if err != nil {
		return domain.PageDoc{}, err
	}
	byParent := make(map[string][]domain.PageDoc)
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

	copies := []domain.PageDoc{root}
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
			return domain.PageDoc{}, fmt.Errorf("failed to save page copy: %w", err)
		}
	}
	s.touch()
	for _, dup := range copies {
		if err := s.indexPage(dup); err != nil {
			return domain.PageDoc{}, err
		}
	}

	s.events.TreeUpdated()
	return root, nil
}

// GetBacklinks returns the pages and database records whose content links to
// pageID through a pageLink node.
func (s *WorkspaceService) GetBacklinks(pageID string) ([]domain.SearchResult, error) {
	s.ioMu.RLock()
	defer s.ioMu.RUnlock()
	return s.index.GetBacklinks(pageID)
}

// SearchPages searches the titles and contents of pages and database records
// and the titles of databases via SQLite FTS5. Trashed pages are not returned.
func (s *WorkspaceService) SearchPages(query string) ([]domain.SearchResult, error) {
	s.ioMu.RLock()
	defer s.ioMu.RUnlock()
	return s.index.SearchPages(query)
}

// indexPage refreshes everything the projection derives from a page: its tree
// entry, its database row (for records), its search entry and its links. The
// page file is written first; a failure here leaves the file as the truth and
// the next rebuild repairs the index.
func (s *WorkspaceService) indexPage(doc domain.PageDoc) error {
	if err := s.index.UpsertPage(doc); err != nil {
		return fmt.Errorf("failed to index page: %w", err)
	}
	if doc.DatabaseID != "" {
		if err := s.index.UpsertDatabaseRow(rowFromPage(doc)); err != nil {
			return fmt.Errorf("failed to index database row: %w", err)
		}
	}
	text, links := domain.ExtractContent(doc.Blocks)
	_ = s.index.UpsertFTS(doc.ID, doc.Title, text)
	_ = s.index.ReplacePageLinks(doc.ID, links)
	return nil
}

// rowFromPage projects a record page into the row the table views read.
func rowFromPage(doc domain.PageDoc) domain.DatabaseRow {
	return domain.DatabaseRow{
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
		if err != nil || doc.TrashedAt != 0 || doc.DatabaseID != "" || doc.IsTemplate {
			return false
		}
		id = doc.ParentID
	}
	return true
}

// sortOrderAfter returns a sort order that places a new sibling directly
// after doc.
func (s *WorkspaceService) sortOrderAfter(doc domain.PageDoc) float64 {
	next, found, err := s.index.NextSiblingSortOrder(doc.ParentID, doc.SortOrder)
	if err != nil || !found {
		return doc.SortOrder + 1
	}
	return (doc.SortOrder + next) / 2
}

// SetPageStarred pins or unpins a page. The flag lives in the page file, so it
// syncs with the document; the sidebar's favorites section reads the
// projection.
func (s *WorkspaceService) SetPageStarred(id string, starred bool) (*domain.PageDoc, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	doc, err := s.store.LoadPage(id)
	if err != nil {
		return nil, fmt.Errorf("page not found: %w", err)
	}
	if doc.Starred == starred {
		return &doc, nil
	}

	doc.Starred = starred
	doc.UpdatedAt = time.Now().UnixMilli()
	if err := s.store.SavePage(doc); err != nil {
		return nil, fmt.Errorf("failed to save page star: %w", err)
	}
	s.touch()
	if err := s.indexPage(doc); err != nil {
		return nil, err
	}

	s.events.TreeUpdated()
	return &doc, nil
}

// ListStarredPages returns the pinned pages, most recently edited first.
func (s *WorkspaceService) ListStarredPages() ([]domain.PageNode, error) {
	s.ioMu.RLock()
	defer s.ioMu.RUnlock()
	return s.index.ListStarredPages()
}

// RecordPageAccess remembers that the user opened a page. The history is local
// to this device and its cache: it never writes the page file or sync state.
func (s *WorkspaceService) RecordPageAccess(pageID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	doc, err := s.store.LoadPage(pageID)
	if err != nil {
		return fmt.Errorf("page not found: %w", err)
	}
	// Templates are only ever used through the templates section, and trashed
	// pages cannot be opened; neither belongs in the recent list.
	if doc.TrashedAt != 0 || doc.IsTemplate {
		return nil
	}
	return s.index.RecordRecentPage(pageID, time.Now().UnixMilli())
}

// ListRecentPages returns the most recently opened pages, newest first. A
// limit of zero or less, or above 50, means 50.
func (s *WorkspaceService) ListRecentPages(limit int) ([]domain.RecentPage, error) {
	s.ioMu.RLock()
	defer s.ioMu.RUnlock()
	return s.index.ListRecentPages(limit)
}

// ListTemplates returns the roots of the saved templates, newest first.
func (s *WorkspaceService) ListTemplates() ([]domain.PageNode, error) {
	s.ioMu.RLock()
	defer s.ioMu.RUnlock()
	return s.index.ListTemplates()
}

// SaveAsTemplate deep-copies a page and its live subpages into a template. The
// copy gets fresh page IDs: internal page links are remapped to them and links
// pointing outside the copied subtree become plain text. Synced block
// references keep their syncId, so every instance shares the same content.
func (s *WorkspaceService) SaveAsTemplate(pageID string) (domain.PageDoc, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	src, err := s.store.LoadPage(pageID)
	if err != nil {
		return domain.PageDoc{}, fmt.Errorf("page not found: %w", err)
	}
	if src.TrashedAt != 0 {
		return domain.PageDoc{}, fmt.Errorf("cannot save a page in the trash as a template")
	}
	if src.IsTemplate {
		return domain.PageDoc{}, fmt.Errorf("page %s is already a template", pageID)
	}
	if src.DatabaseID != "" {
		return domain.PageDoc{}, fmt.Errorf("cannot save a database record as a template")
	}

	docs, err := s.liveSubtree(src)
	if err != nil {
		return domain.PageDoc{}, err
	}
	for _, doc := range docs {
		if doc.DatabaseID != "" {
			return domain.PageDoc{}, fmt.Errorf("cannot save a page containing database records as a template")
		}
	}

	now := time.Now().UnixMilli()
	copies, root := cloneSubtree(docs, src.ID, "", true, now)
	if err := s.saveCopiedPages(copies); err != nil {
		return domain.PageDoc{}, err
	}

	s.events.TreeUpdated()
	return root, nil
}

// CreateFromTemplate instantiates a template under parentID (or at the top
// level when parentID is empty). Every page and database record gets a fresh
// ID; page links inside the template are remapped and links leaving it become
// plain text.
func (s *WorkspaceService) CreateFromTemplate(templateID, parentID string) (domain.PageDoc, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	tmpl, err := s.store.LoadPage(templateID)
	if err != nil {
		return domain.PageDoc{}, fmt.Errorf("template not found: %w", err)
	}
	if !tmpl.IsTemplate || tmpl.TrashedAt != 0 {
		return domain.PageDoc{}, fmt.Errorf("page %s is not a live template", templateID)
	}
	if parentID != "" && !s.isLiveChain(parentID) {
		return domain.PageDoc{}, fmt.Errorf("cannot create a page under %s", parentID)
	}

	docs, err := s.liveSubtree(tmpl)
	if err != nil {
		return domain.PageDoc{}, err
	}

	now := time.Now().UnixMilli()
	copies, root := cloneSubtree(docs, tmpl.ID, parentID, false, now)
	if err := s.saveCopiedPages(copies); err != nil {
		return domain.PageDoc{}, err
	}
	if err := s.registerCopiedRows(copies); err != nil {
		return domain.PageDoc{}, err
	}

	s.events.TreeUpdated()
	return root, nil
}

// liveSubtree loads root and its readable, non-trashed descendants.
func (s *WorkspaceService) liveSubtree(root domain.PageDoc) ([]domain.PageDoc, error) {
	ids, err := s.index.DescendantIDs(root.ID, true)
	if err != nil {
		return nil, fmt.Errorf("failed to inspect page subtree: %w", err)
	}
	docs := make([]domain.PageDoc, 0, len(ids))
	docs = append(docs, root)
	for _, id := range ids {
		if id == root.ID {
			continue
		}
		doc, err := s.store.LoadPage(id)
		if err != nil {
			// The index can briefly hold a page whose file is gone; a template
			// must not fail because of one stale entry.
			continue
		}
		docs = append(docs, doc)
	}
	return docs, nil
}

// cloneSubtree returns fresh copies of docs and the copy of rootID. The caller
// holds s.mu. asTemplate marks every copy as part of a template; otherwise the
// copies are ordinary pages.
func cloneSubtree(docs []domain.PageDoc, rootID, parentID string, asTemplate bool, now int64) ([]domain.PageDoc, domain.PageDoc) {
	idMap := make(map[string]string, len(docs))
	for _, doc := range docs {
		idMap[doc.ID] = uuid.NewString()
	}

	copies := make([]domain.PageDoc, 0, len(docs))
	var root domain.PageDoc
	for _, doc := range docs {
		copyDoc := doc
		copyDoc.ID = idMap[doc.ID]
		if newParent, ok := idMap[doc.ParentID]; ok {
			copyDoc.ParentID = newParent
		} else {
			copyDoc.ParentID = ""
		}
		if doc.ID == rootID {
			copyDoc.ParentID = parentID
			copyDoc.SortOrder = float64(now)
			if asTemplate {
				copyDoc.Title = doc.Title + " (template)"
			} else {
				copyDoc.Title = strings.TrimSuffix(doc.Title, " (template)")
				if copyDoc.Title == "" {
					copyDoc.Title = "Untitled"
				}
			}
		}
		copyDoc.Blocks = remapTemplateLinks(doc.Blocks, idMap)
		copyDoc.Starred = false
		copyDoc.IsTemplate = asTemplate
		copyDoc.TrashedAt = 0
		copyDoc.CreatedAt, copyDoc.UpdatedAt = now, now
		if doc.ID == rootID {
			root = copyDoc
		}
		copies = append(copies, copyDoc)
	}
	return copies, root
}

// saveCopiedPages writes the copies and projects them. If a write fails, the
// pages already written are removed again so a template copy cannot leave a
// half-created subtree behind.
func (s *WorkspaceService) saveCopiedPages(copies []domain.PageDoc) error {
	for i, doc := range copies {
		if err := s.store.SavePage(doc); err != nil {
			for _, written := range copies[:i] {
				_ = s.store.DeletePage(written.ID)
			}
			return fmt.Errorf("failed to save page copy: %w", err)
		}
	}
	s.touch()
	for _, doc := range copies {
		if err := s.indexPage(doc); err != nil {
			return err
		}
	}
	return nil
}

// registerCopiedRows lists copied database records in their databases. A
// template normally contains no records, but a hand-written or imported one
// may, and those rows need fresh IDs in the database's RowIDs too.
func (s *WorkspaceService) registerCopiedRows(copies []domain.PageDoc) error {
	byDatabase := make(map[string][]string)
	for _, doc := range copies {
		if doc.DatabaseID != "" {
			byDatabase[doc.DatabaseID] = append(byDatabase[doc.DatabaseID], doc.ID)
		}
	}
	for databaseID, ids := range byDatabase {
		db, err := s.dbStore.LoadDatabase(databaseID)
		if err != nil {
			// The record kept its databaseId in the page file; a later rebuild
			// still projects it, and the database may reappear through sync.
			continue
		}
		db.RowIDs = append(db.RowIDs, ids...)
		db.UpdatedAt = time.Now().UnixMilli()
		if err := s.dbStore.SaveDatabase(db); err != nil {
			return fmt.Errorf("failed to save database rows: %w", err)
		}
		if err := s.index.UpsertDatabase(db); err != nil {
			return fmt.Errorf("failed to index database rows: %w", err)
		}
		s.events.DatabaseUpdated(databaseID)
	}
	return nil
}

// remapTemplateLinks rewrites page links and page mentions in a copied block
// tree. A target inside the copied subtree is remapped to the new ID; a target
// outside it is dropped, keeping its label as text, so the copy never points at
// pages it does not own. Every other node, including syncedBlock references,
// is preserved unchanged.
func remapTemplateLinks(blocks json.RawMessage, idMap map[string]string) json.RawMessage {
	if len(blocks) == 0 {
		return blocks
	}
	var data any
	if err := json.Unmarshal(blocks, &data); err != nil {
		// An unreadable block tree is copied verbatim; the editor's own
		// validation is the authority on it.
		return blocks
	}
	rewritten, err := json.Marshal(remapLinkNode(data, idMap))
	if err != nil {
		return blocks
	}
	return rewritten
}

func remapLinkNode(node any, idMap map[string]string) any {
	switch value := node.(type) {
	case []any:
		for i, child := range value {
			value[i] = remapLinkNode(child, idMap)
		}
		return value
	case map[string]any:
		nodeType, _ := value["type"].(string)
		attrs, _ := value["attrs"].(map[string]any)
		switch nodeType {
		case "pageLink":
			if attrs != nil {
				if id, _ := attrs["id"].(string); id != "" {
					if mapped, ok := idMap[id]; ok {
						attrs["id"] = mapped
						return value
					}
				}
				label, _ := attrs["title"].(string)
				if label == "" {
					label = "Untitled"
				}
				return map[string]any{"type": "text", "text": label}
			}
		case "mention":
			if attrs != nil {
				if kind, _ := attrs["type"].(string); kind == "page" {
					if id, _ := attrs["id"].(string); id != "" {
						if mapped, ok := idMap[id]; ok {
							attrs["id"] = mapped
							return value
						}
					}
					label, _ := attrs["label"].(string)
					if label == "" {
						label = "Untitled"
					}
					return map[string]any{"type": "text", "text": label}
				}
			}
		}
		if content, ok := value["content"].([]any); ok {
			value["content"] = remapLinkNode(content, idMap)
		}
		return value
	default:
		return node
	}
}
