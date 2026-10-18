package storage

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
	"my-gotion/internal/storage/fs"
)

// CreateDatabase creates a new database with default columns.
func (s *WorkspaceService) CreateDatabase(title string) (fs.DatabaseDoc, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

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
	s.touch()

	if err := s.index.UpsertDatabase(doc); err != nil {
		return fs.DatabaseDoc{}, fmt.Errorf("failed to index database: %w", err)
	}

	// The returned document is ready to render; the synthesized view is not
	// written until the user saves one.
	doc.NormalizeViews()
	_ = DatabaseUpdated.Broadcast(doc.ID)
	return doc, nil
}

// GetDatabase loads a database by ID. A database that has never saved a view
// reports the synthesized default table view; the file is not written.
func (s *WorkspaceService) GetDatabase(id string) (fs.DatabaseDoc, error) {
	s.ioMu.RLock()
	defer s.ioMu.RUnlock()
	doc, err := s.dbStore.LoadDatabase(id)
	if err != nil {
		return fs.DatabaseDoc{}, err
	}
	doc.NormalizeViews()
	return doc, nil
}

// ListDatabases returns all databases.
func (s *WorkspaceService) ListDatabases() ([]fs.DatabaseDoc, error) {
	s.ioMu.RLock()
	defer s.ioMu.RUnlock()
	databases, err := s.dbStore.ListDatabases()
	if err != nil {
		return nil, err
	}
	for i := range databases {
		databases[i].NormalizeViews()
	}
	return databases, nil
}

// RenameDatabase updates the title of an existing database.
func (s *WorkspaceService) RenameDatabase(id, title string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if title == "" {
		title = "Untitled Database"
	}

	doc, err := s.dbStore.LoadDatabase(id)
	if err != nil {
		return fmt.Errorf("database not found: %w", err)
	}

	doc.Title = title
	doc.UpdatedAt = time.Now().UnixMilli()

	if err := s.dbStore.SaveDatabase(doc); err != nil {
		return fmt.Errorf("failed to save database title: %w", err)
	}
	s.touch()
	if err := s.index.UpsertDatabase(doc); err != nil {
		return fmt.Errorf("failed to update database title index: %w", err)
	}

	_ = DatabaseUpdated.Broadcast(id)
	return nil
}

// UpdateDatabaseColumns updates the schema columns of a database.
func (s *WorkspaceService) UpdateDatabaseColumns(id string, columns []fs.ColumnDef) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	doc, err := s.dbStore.LoadDatabase(id)
	if err != nil {
		return fmt.Errorf("database not found: %w", err)
	}

	pruneViewsForColumns(doc.Views, doc.Columns, columns)
	doc.Columns = columns
	doc.UpdatedAt = time.Now().UnixMilli()

	if err := s.dbStore.SaveDatabase(doc); err != nil {
		return fmt.Errorf("failed to save database schema: %w", err)
	}
	s.touch()

	if err := s.index.UpsertDatabase(doc); err != nil {
		return fmt.Errorf("failed to update database schema index: %w", err)
	}

	_ = DatabaseUpdated.Broadcast(id)
	return nil
}

// ListViews returns the saved views of a database in their saved order. A
// database without saved views reports the synthesized default table view.
func (s *WorkspaceService) ListViews(databaseID string) ([]fs.DatabaseView, error) {
	s.ioMu.RLock()
	defer s.ioMu.RUnlock()
	doc, err := s.dbStore.LoadDatabase(databaseID)
	if err != nil {
		return nil, fmt.Errorf("database not found: %w", err)
	}
	return doc.EffectiveViews(), nil
}

// CreateView appends a named view and returns it. The synthesized default
// view is written together with the first saved view, so a database always
// keeps at least one view.
func (s *WorkspaceService) CreateView(databaseID string, view fs.DatabaseView) (fs.DatabaseView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	doc, err := s.dbStore.LoadDatabase(databaseID)
	if err != nil {
		return fs.DatabaseView{}, fmt.Errorf("database not found: %w", err)
	}

	materializeViews(&doc)
	view = normalizeView(view)
	if view.ID == "" {
		view.ID = uuid.NewString()
	}
	if findView(doc.Views, view.ID) >= 0 {
		return fs.DatabaseView{}, fmt.Errorf("view %s already exists", view.ID)
	}
	if err := validateView(view, doc.Views); err != nil {
		return fs.DatabaseView{}, err
	}

	doc.Views = append(doc.Views, view)
	ensureDefaultView(&doc)
	if err := s.saveDatabaseViews(doc); err != nil {
		return fs.DatabaseView{}, err
	}
	return view, nil
}

// UpdateView replaces the saved view with the same ID.
func (s *WorkspaceService) UpdateView(databaseID string, view fs.DatabaseView) (fs.DatabaseView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	doc, err := s.dbStore.LoadDatabase(databaseID)
	if err != nil {
		return fs.DatabaseView{}, fmt.Errorf("database not found: %w", err)
	}
	materializeViews(&doc)

	if view.ID == "" {
		return fs.DatabaseView{}, fmt.Errorf("view id is required")
	}
	position := findView(doc.Views, view.ID)
	if position < 0 {
		return fs.DatabaseView{}, fmt.Errorf("view %s not found", view.ID)
	}

	view = normalizeView(view)
	if err := validateView(view, doc.Views); err != nil {
		return fs.DatabaseView{}, err
	}
	doc.Views[position] = view
	ensureDefaultView(&doc)
	if err := s.saveDatabaseViews(doc); err != nil {
		return fs.DatabaseView{}, err
	}
	return view, nil
}

// DeleteView removes a view. The last view cannot be deleted.
func (s *WorkspaceService) DeleteView(databaseID, viewID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	doc, err := s.dbStore.LoadDatabase(databaseID)
	if err != nil {
		return fmt.Errorf("database not found: %w", err)
	}
	materializeViews(&doc)

	position := findView(doc.Views, viewID)
	if position < 0 {
		return fmt.Errorf("view %s not found", viewID)
	}
	if len(doc.Views) <= 1 {
		return fmt.Errorf("cannot delete the last view")
	}

	doc.Views = append(doc.Views[:position], doc.Views[position+1:]...)
	ensureDefaultView(&doc)
	return s.saveDatabaseViews(doc)
}

// SetDefaultView marks the view the frontend opens first.
func (s *WorkspaceService) SetDefaultView(databaseID, viewID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	doc, err := s.dbStore.LoadDatabase(databaseID)
	if err != nil {
		return fmt.Errorf("database not found: %w", err)
	}
	materializeViews(&doc)
	if findView(doc.Views, viewID) < 0 {
		return fmt.Errorf("view %s not found", viewID)
	}

	doc.DefaultViewID = viewID
	return s.saveDatabaseViews(doc)
}

// saveDatabaseViews writes the file, projects it and announces the change.
// The caller holds s.mu.
func (s *WorkspaceService) saveDatabaseViews(doc fs.DatabaseDoc) error {
	doc.UpdatedAt = time.Now().UnixMilli()
	if err := s.dbStore.SaveDatabase(doc); err != nil {
		return fmt.Errorf("failed to save database views: %w", err)
	}
	s.touch()
	if err := s.index.UpsertDatabase(doc); err != nil {
		return fmt.Errorf("failed to index database views: %w", err)
	}
	_ = DatabaseUpdated.Broadcast(doc.ID)
	return nil
}

// materializeViews puts the synthesized default view into the document so the
// next save persists it. It does not save on its own.
func materializeViews(doc *fs.DatabaseDoc) {
	if len(doc.Views) == 0 {
		doc.Views = []fs.DatabaseView{fs.DefaultTableView()}
	}
	ensureDefaultView(doc)
}

func ensureDefaultView(doc *fs.DatabaseDoc) {
	if len(doc.Views) == 0 {
		doc.DefaultViewID = ""
		return
	}
	if findView(doc.Views, doc.DefaultViewID) < 0 {
		doc.DefaultViewID = doc.Views[0].ID
	}
}

func findView(views []fs.DatabaseView, id string) int {
	for i, view := range views {
		if view.ID == id {
			return i
		}
	}
	return -1
}

func normalizeView(view fs.DatabaseView) fs.DatabaseView {
	view.Name = strings.TrimSpace(view.Name)
	if view.Filters == nil {
		view.Filters = []fs.ViewFilter{}
	}
	if view.Sorts == nil {
		view.Sorts = []fs.ViewSort{}
	}
	for i := range view.Filters {
		view.Filters[i].ColumnID = strings.TrimSpace(view.Filters[i].ColumnID)
	}
	for i := range view.Sorts {
		view.Sorts[i].ColumnID = strings.TrimSpace(view.Sorts[i].ColumnID)
	}

	visible := make([]string, 0, len(view.VisibleColumns))
	seen := make(map[string]bool, len(view.VisibleColumns))
	for _, columnID := range view.VisibleColumns {
		columnID = strings.TrimSpace(columnID)
		if columnID == "" || seen[columnID] {
			continue
		}
		seen[columnID] = true
		visible = append(visible, columnID)
	}
	if len(visible) == 0 {
		view.VisibleColumns = nil
	} else {
		view.VisibleColumns = visible
	}
	return view
}

func validateView(view fs.DatabaseView, views []fs.DatabaseView) error {
	if view.Name == "" {
		return fmt.Errorf("view name is required")
	}
	switch view.Type {
	case fs.ViewTypeTable, fs.ViewTypeKanban, fs.ViewTypeCalendar, fs.ViewTypeGallery:
	default:
		return fmt.Errorf("invalid view type %q", view.Type)
	}
	for _, filter := range view.Filters {
		if filter.ColumnID == "" {
			return fmt.Errorf("view filter is missing a column")
		}
		switch filter.Operator {
		case fs.FilterEquals, fs.FilterContains, fs.FilterIsEmpty, fs.FilterIsNotEmpty, fs.FilterGreaterThan, fs.FilterLessThan:
		default:
			return fmt.Errorf("invalid filter operator %q", filter.Operator)
		}
	}
	for _, sort := range view.Sorts {
		if sort.ColumnID == "" {
			return fmt.Errorf("view sort is missing a column")
		}
	}
	for _, other := range views {
		if other.ID != view.ID && strings.EqualFold(other.Name, view.Name) {
			return fmt.Errorf("view name %q already exists", view.Name)
		}
	}
	return nil
}

// pruneViewsForColumns drops filters, sorts, grouping and visible-column
// entries that reference columns or select options removed by a schema edit.
func pruneViewsForColumns(views []fs.DatabaseView, oldColumns, newColumns []fs.ColumnDef) {
	if len(views) == 0 {
		return
	}

	deleted := make(map[string]bool)
	removedOptions := make(map[string]map[string]bool)
	kept := make(map[string]fs.ColumnDef, len(newColumns))
	for _, column := range newColumns {
		kept[column.ID] = column
	}
	for _, old := range oldColumns {
		next, ok := kept[old.ID]
		if !ok {
			deleted[old.ID] = true
			continue
		}
		if old.Type != fs.ColumnTypeSelect {
			continue
		}
		// A column that stops being a select loses every option.
		if next.Type != fs.ColumnTypeSelect {
			for _, option := range old.Options {
				if removedOptions[old.ID] == nil {
					removedOptions[old.ID] = make(map[string]bool)
				}
				removedOptions[old.ID][option.ID] = true
			}
			continue
		}
		optionIDs := make(map[string]bool, len(next.Options))
		for _, option := range next.Options {
			optionIDs[option.ID] = true
		}
		for _, option := range old.Options {
			if optionIDs[option.ID] {
				continue
			}
			if removedOptions[old.ID] == nil {
				removedOptions[old.ID] = make(map[string]bool)
			}
			removedOptions[old.ID][option.ID] = true
		}
	}
	if len(deleted) == 0 && len(removedOptions) == 0 {
		return
	}

	for i := range views {
		view := &views[i]

		filters := make([]fs.ViewFilter, 0, len(view.Filters))
		for _, filter := range view.Filters {
			if deleted[filter.ColumnID] {
				continue
			}
			if removedOptions[filter.ColumnID][filter.Value] {
				continue
			}
			filters = append(filters, filter)
		}
		if len(filters) == 0 {
			view.Filters = []fs.ViewFilter{}
		} else {
			view.Filters = filters
		}

		sorts := make([]fs.ViewSort, 0, len(view.Sorts))
		for _, sort := range view.Sorts {
			if !deleted[sort.ColumnID] {
				sorts = append(sorts, sort)
			}
		}
		if len(sorts) == 0 {
			view.Sorts = []fs.ViewSort{}
		} else {
			view.Sorts = sorts
		}

		if deleted[view.GroupByColumnID] {
			view.GroupByColumnID = ""
		}
		if deleted[view.DateColumnID] {
			view.DateColumnID = ""
		}
		if deleted[view.CoverColumnID] {
			view.CoverColumnID = ""
		}
		if view.VisibleColumns != nil {
			visible := make([]string, 0, len(view.VisibleColumns))
			for _, columnID := range view.VisibleColumns {
				if !deleted[columnID] {
					visible = append(visible, columnID)
				}
			}
			if len(visible) == 0 {
				view.VisibleColumns = nil
			} else {
				view.VisibleColumns = visible
			}
		}
	}
}

// DeleteDatabase deletes a database, all its rows, and the row pages.
func (s *WorkspaceService) DeleteDatabase(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	db, err := s.dbStore.LoadDatabase(id)
	if err != nil {
		return fmt.Errorf("database not found: %w", err)
	}

	// The recorded RowIDs can lag behind the row pages (rows created on another
	// device), so add the rows the index knows about.
	seen := make(map[string]bool, len(db.RowIDs))
	rowIDs := make([]string, 0, len(db.RowIDs))
	addRow := func(rowID string) {
		if !seen[rowID] {
			seen[rowID] = true
			rowIDs = append(rowIDs, rowID)
		}
	}
	for _, rowID := range db.RowIDs {
		addRow(rowID)
	}
	if rows, err := s.index.GetDatabaseRows(id, "", true); err == nil {
		for _, row := range rows {
			addRow(row.ID)
		}
	}

	// Rows own a PageDoc each; remove them so no orphan record pages survive.
	for _, rowID := range rowIDs {
		if err := s.store.DeletePage(rowID); err != nil {
			return fmt.Errorf("failed to delete row page: %w", err)
		}
	}
	s.touch()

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
	s.mu.Lock()
	defer s.mu.Unlock()

	db, err := s.dbStore.LoadDatabase(databaseID)
	if err != nil {
		return fs.DatabaseRow{}, fmt.Errorf("database not found: %w", err)
	}
	props, err := fs.NormalizeProperties(properties)
	if err != nil {
		return fs.DatabaseRow{}, err
	}

	if title == "" {
		title = "Untitled Record"
	}
	now := time.Now().UnixMilli()

	// Row pages are real PageDocs so a record can be opened and edited as a full
	// document. DatabaseID marks them as records: the page tree excludes them.
	// The cell values live in the page file, so rows survive a cache wipe and
	// sync together with the pages.
	pageDoc := fs.PageDoc{
		ID:         uuid.NewString(),
		Title:      title,
		DatabaseID: databaseID,
		Properties: props,
		SortOrder:  float64(now),
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	if err := s.addRow(db, pageDoc); err != nil {
		return fs.DatabaseRow{}, err
	}

	_ = DatabaseUpdated.Broadcast(databaseID)
	return rowFromPage(pageDoc), nil
}

// UpdateDatabaseRowProperty updates properties on a row.
func (s *WorkspaceService) UpdateDatabaseRowProperty(databaseID, rowID, title string, properties json.RawMessage) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	doc, err := s.store.LoadPage(rowID)
	if err != nil {
		return fmt.Errorf("row not found: %w", err)
	}
	if doc.DatabaseID != databaseID {
		return fmt.Errorf("row %s does not belong to database %s", rowID, databaseID)
	}
	props, err := fs.NormalizeProperties(properties)
	if err != nil {
		return err
	}

	doc.Title = title
	doc.Properties = props
	doc.UpdatedAt = time.Now().UnixMilli()

	if err := s.store.SavePage(doc); err != nil {
		return fmt.Errorf("failed to save row: %w", err)
	}
	s.touch()
	if err := s.indexPage(doc); err != nil {
		return err
	}

	_ = DatabaseUpdated.Broadcast(databaseID)
	return nil
}

// UpdateDatabaseRowOrder rewrites the position of one row inside its database.
// Kanban columns keep their order as fractional sort orders on the row pages,
// so a drop writes a single page file: the database file and the other rows are
// left untouched and the index follows the page.
func (s *WorkspaceService) UpdateDatabaseRowOrder(databaseID, rowID string, sortOrder float64) (*fs.PageDoc, error) {
	if math.IsNaN(sortOrder) || math.IsInf(sortOrder, 0) {
		return nil, fmt.Errorf("invalid sort order for row %s", rowID)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	doc, err := s.store.LoadPage(rowID)
	if err != nil {
		return nil, fmt.Errorf("row not found: %w", err)
	}
	if doc.DatabaseID != databaseID {
		return nil, fmt.Errorf("row %s does not belong to database %s", rowID, databaseID)
	}
	if doc.TrashedAt != 0 {
		return nil, fmt.Errorf("row %s is in the trash", rowID)
	}

	doc.SortOrder = sortOrder
	doc.UpdatedAt = time.Now().UnixMilli()

	if err := s.store.SavePage(doc); err != nil {
		return nil, fmt.Errorf("failed to save row: %w", err)
	}
	s.touch()
	if err := s.indexPage(doc); err != nil {
		return nil, err
	}

	_ = DatabaseUpdated.Broadcast(databaseID)
	return &doc, nil
}

// DeleteDatabaseRow deletes a row from the database and removes its page doc.
func (s *WorkspaceService) DeleteDatabaseRow(databaseID, rowID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.deleteRow(databaseID, rowID)
}

// GetDatabaseRows retrieves all rows for a database with sorting.
func (s *WorkspaceService) GetDatabaseRows(databaseID string, sortCol string, sortAsc bool) ([]fs.DatabaseRow, error) {
	s.ioMu.RLock()
	defer s.ioMu.RUnlock()
	return s.index.GetDatabaseRows(databaseID, sortCol, sortAsc)
}

// addRow persists a new record page, lists it in its database and indexes it,
// in that order: the files are the truth and the index follows.
func (s *WorkspaceService) addRow(db fs.DatabaseDoc, doc fs.PageDoc) error {
	if err := s.store.SavePage(doc); err != nil {
		return fmt.Errorf("failed to save row page: %w", err)
	}

	db.RowIDs = append(db.RowIDs, doc.ID)
	db.UpdatedAt = doc.UpdatedAt
	if err := s.dbStore.SaveDatabase(db); err != nil {
		_ = s.store.DeletePage(doc.ID)
		return fmt.Errorf("failed to save database rows: %w", err)
	}
	s.touch()

	return s.indexPage(doc)
}

// duplicateRow adds a copy of the record src to its database.
func (s *WorkspaceService) duplicateRow(src fs.PageDoc, now int64) (fs.PageDoc, error) {
	db, err := s.dbStore.LoadDatabase(src.DatabaseID)
	if err != nil {
		return fs.PageDoc{}, fmt.Errorf("database not found: %w", err)
	}

	dup := src
	dup.ID = uuid.NewString()
	dup.Title = src.Title + " (copy)"
	dup.SortOrder = float64(now)
	dup.CreatedAt, dup.UpdatedAt = now, now
	if err := s.addRow(db, dup); err != nil {
		return fs.PageDoc{}, err
	}

	_ = DatabaseUpdated.Broadcast(db.ID)
	return dup, nil
}

// deleteRow removes a record's page and its row. The page file goes first; the
// database's RowIDs is advisory (rebuilds reconcile it from the row pages), so
// failing to update it does not fail the delete.
func (s *WorkspaceService) deleteRow(databaseID, rowID string) error {
	if err := s.store.DeletePage(rowID); err != nil {
		return fmt.Errorf("failed to delete row page: %w", err)
	}
	s.touch()

	if db, err := s.dbStore.LoadDatabase(databaseID); err == nil {
		rowIDs := make([]string, 0, len(db.RowIDs))
		for _, id := range db.RowIDs {
			if id != rowID {
				rowIDs = append(rowIDs, id)
			}
		}
		db.RowIDs = rowIDs
		db.UpdatedAt = time.Now().UnixMilli()
		_ = s.dbStore.SaveDatabase(db)
	}

	if err := s.index.DeletePages([]string{rowID}); err != nil {
		return fmt.Errorf("failed to delete row from index: %w", err)
	}

	_ = DatabaseUpdated.Broadcast(databaseID)
	return nil
}
