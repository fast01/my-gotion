package storage

import (
	"encoding/json"
	"fmt"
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

// DeleteDatabaseRow deletes a row from the database and removes its page doc.
func (s *WorkspaceService) DeleteDatabaseRow(databaseID, rowID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.deleteRow(databaseID, rowID)
}

// GetDatabaseRows retrieves all rows for a database with sorting.
func (s *WorkspaceService) GetDatabaseRows(databaseID string, sortCol string, sortAsc bool) ([]fs.DatabaseRow, error) {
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
