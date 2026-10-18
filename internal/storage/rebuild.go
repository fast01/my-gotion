package storage

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"my-gotion/internal/storage/fs"
)

// rowsOnDiskVersion is the cache user_version from which database row
// properties live in the row's page file. A cache below it holds the only copy
// of its rows' properties, which migrateRowsToDisk moves to the files.
const rowsOnDiskVersion = 1

// hydrate brings the projection in line with the files on disk. It runs once
// the stores are open, before the service is shared. The JSON files are the
// single source of truth, so every launch reconciles the cache with them: that
// also covers a deleted or fresh cache.db and files changed while the app was
// closed.
func (s *WorkspaceService) hydrate() error {
	if err := s.migrateRowsToDisk(); err != nil {
		return fmt.Errorf("failed to move database rows to disk: %w", err)
	}
	// This must follow migrateRowsToDisk: a version 0 cache may still hold the
	// only copy of its row properties, and migrating to the views schema
	// records a version that migration would then skip.
	if err := s.index.MigrateSchema(); err != nil {
		return fmt.Errorf("failed to migrate cache schema: %w", err)
	}
	if _, err := s.rebuildIndex(); err != nil {
		return fmt.Errorf("failed to build index: %w", err)
	}
	return nil
}

// RebuildIndex scans all JSON files from disk and reconstructs the SQLite
// index: pages, search, databases, database rows and page links.
func (s *WorkspaceService) RebuildIndex() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	started := time.Now()
	databaseIDs, err := s.rebuildIndex()
	if err != nil {
		logger.Error("index rebuild failed", "error", err, "duration", time.Since(started))
		return err
	}
	logger.Info("index rebuilt", "databases", len(databaseIDs), "duration", time.Since(started))

	_ = TreeUpdated.Broadcast(true)
	for _, id := range databaseIDs {
		_ = DatabaseUpdated.Broadcast(id)
	}
	return nil
}

// rebuildIndex reads every page and database file once and repopulates the
// whole projection in a single transaction. A database's rows are the pages
// that name it, whatever its RowIDs lists, so rows created on another device
// show up as soon as their page files arrive. It returns the IDs of the
// databases that were indexed. The caller holds s.mu or owns the service
// exclusively.
func (s *WorkspaceService) rebuildIndex() ([]string, error) {
	pages, err := s.store.ListPages()
	if err != nil {
		return nil, fmt.Errorf("failed to list pages: %w", err)
	}
	databases, err := s.dbStore.ListDatabases()
	if err != nil {
		return nil, fmt.Errorf("failed to list databases: %w", err)
	}

	if err := s.index.RebuildIndexFromDisk(pages, databases); err != nil {
		return nil, fmt.Errorf("failed to rebuild index: %w", err)
	}

	databaseIDs := make([]string, 0, len(databases))
	for _, d := range databases {
		databaseIDs = append(databaseIDs, d.ID)
	}
	return databaseIDs, nil
}

// migrateRowsToDisk is the one-time move of database row properties from the
// SQLite cache, where older versions kept them exclusively, into the row page
// files. It also restores a missing row page and the databaseId of row pages
// written before records were marked. It must run before the first rebuild,
// which discards the cache's copy of the rows.
func (s *WorkspaceService) migrateRowsToDisk() error {
	version, err := s.index.UserVersion()
	if err != nil {
		return err
	}
	if version >= rowsOnDiskVersion {
		return nil
	}

	rows, err := s.index.AllDatabaseRows()
	if err != nil {
		return err
	}
	for _, row := range rows {
		doc, err := s.store.LoadPage(row.ID)
		switch {
		case errors.Is(err, fs.ErrPageNotFound):
			doc = fs.PageDoc{
				ID:        row.ID,
				Title:     row.Title,
				SortOrder: row.SortOrder,
				CreatedAt: row.CreatedAt,
				UpdatedAt: row.UpdatedAt,
			}
		case err != nil:
			// Rewriting a damaged file would destroy what is left of it.
			logger.Warn("row keeps no properties, its page is unreadable", "row", row.ID, "error", err)
			continue
		}

		changed := errors.Is(err, fs.ErrPageNotFound)
		if doc.DatabaseID == "" {
			doc.DatabaseID = row.DatabaseID
			changed = true
		}
		if len(doc.Properties) == 0 {
			props, err := fs.NormalizeProperties(row.Properties)
			if err != nil {
				logger.Warn("row had unreadable properties, starting empty", "row", row.ID, "error", err)
				props = json.RawMessage("{}")
			}
			doc.Properties = props
			changed = true
		}
		if !changed {
			continue
		}
		if err := s.store.SavePage(doc); err != nil {
			return fmt.Errorf("failed to save row %s: %w", row.ID, err)
		}
	}

	return s.index.SetUserVersion(rowsOnDiskVersion)
}
