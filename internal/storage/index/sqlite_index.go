package index

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
	"my-gotion/internal/storage/fs"
)

// PageNode represents a node in the page tree returned to the frontend.
type PageNode struct {
	ID        string      `json:"id"`
	ParentID  string      `json:"parentId,omitempty"`
	Title     string      `json:"title"`
	Icon      string      `json:"icon,omitempty"`
	SortOrder float64     `json:"sortOrder"`
	Children  []*PageNode `json:"children"`
	CreatedAt int64       `json:"createdAt"`
	UpdatedAt int64       `json:"updatedAt"`
}

// SQLiteIndex manages projection caching in cache.db.
type SQLiteIndex struct {
	db *sql.DB
}

// NewSQLiteIndex initializes SQLite in WAL mode with a single writer connection.
func NewSQLiteIndex(dbPath string) (*SQLiteIndex, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0755); err != nil {
		return nil, fmt.Errorf("failed to create db dir: %w", err)
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open sqlite: %w", err)
	}

	// Avoid lock contention with pure Go SQLite
	db.SetMaxOpenConns(1)

	pragmas := []string{
		"PRAGMA journal_mode = WAL;",
		"PRAGMA busy_timeout = 5000;",
		"PRAGMA synchronous = NORMAL;",
	}
	for _, p := range pragmas {
		if _, err := db.Exec(p); err != nil {
			db.Close()
			return nil, fmt.Errorf("failed to execute pragma %s: %w", p, err)
		}
	}

	schema := `
	CREATE TABLE IF NOT EXISTS pages_index (
		id TEXT PRIMARY KEY,
		parent_id TEXT,
		title TEXT NOT NULL,
		icon TEXT,
		sort_order REAL NOT NULL DEFAULT 0,
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL
	);
	CREATE INDEX IF NOT EXISTS idx_pages_parent ON pages_index(parent_id);
	`
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("failed to create schema: %w", err)
	}

	return &SQLiteIndex{db: db}, nil
}

// Close closes the database connection.
func (idx *SQLiteIndex) Close() error {
	return idx.db.Close()
}

// UpsertPage inserts or updates a page record in pages_index.
func (idx *SQLiteIndex) UpsertPage(p fs.PageDoc) error {
	query := `
	INSERT INTO pages_index (id, parent_id, title, icon, sort_order, created_at, updated_at)
	VALUES (?, ?, ?, ?, ?, ?, ?)
	ON CONFLICT(id) DO UPDATE SET
		parent_id = excluded.parent_id,
		title = excluded.title,
		icon = excluded.icon,
		sort_order = excluded.sort_order,
		updated_at = excluded.updated_at;
	`
	_, err := idx.db.Exec(query, p.ID, p.ParentID, p.Title, p.Icon, p.SortOrder, p.CreatedAt, p.UpdatedAt)
	if err != nil {
		return fmt.Errorf("failed to upsert page index: %w", err)
	}
	return nil
}

// DeletePage removes a page from pages_index.
func (idx *SQLiteIndex) DeletePage(id string) error {
	_, err := idx.db.Exec("DELETE FROM pages_index WHERE id = ?", id)
	return err
}

// GetPageTree returns all pages structured as a recursive tree.
func (idx *SQLiteIndex) GetPageTree() ([]PageNode, error) {
	rows, err := idx.db.Query(`
		SELECT id, parent_id, title, icon, sort_order, created_at, updated_at
		FROM pages_index
		ORDER BY sort_order ASC, created_at ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("failed to query pages: %w", err)
	}
	defer rows.Close()

	nodes := make(map[string]*PageNode)
	var allNodes []*PageNode

	for rows.Next() {
		n := &PageNode{}
		var parentID, icon sql.NullString
		if err := rows.Scan(&n.ID, &parentID, &n.Title, &icon, &n.SortOrder, &n.CreatedAt, &n.UpdatedAt); err != nil {
			return nil, fmt.Errorf("failed to scan page: %w", err)
		}
		if parentID.Valid {
			n.ParentID = parentID.String
		}
		if icon.Valid {
			n.Icon = icon.String
		}
		n.Children = make([]*PageNode, 0)
		nodes[n.ID] = n
		allNodes = append(allNodes, n)
	}

	for _, n := range allNodes {
		if n.ParentID != "" && nodes[n.ParentID] != nil {
			parent := nodes[n.ParentID]
			parent.Children = append(parent.Children, n)
		}
	}

	var rootNodes []PageNode
	for _, n := range allNodes {
		if n.ParentID == "" || nodes[n.ParentID] == nil {
			rootNodes = append(rootNodes, *n)
		}
	}

	return rootNodes, nil
}

// RebuildIndexFromDisk drops all records and repopulates pages_index in one transaction.
func (idx *SQLiteIndex) RebuildIndexFromDisk(pages []fs.PageDoc) error {
	tx, err := idx.db.Begin()
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.Exec("DELETE FROM pages_index;"); err != nil {
		return fmt.Errorf("failed to clear pages_index: %w", err)
	}

	stmt, err := tx.Prepare(`
		INSERT INTO pages_index (id, parent_id, title, icon, sort_order, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?);
	`)
	if err != nil {
		return fmt.Errorf("failed to prepare insert: %w", err)
	}
	defer stmt.Close()

	for _, p := range pages {
		if _, err := stmt.Exec(p.ID, p.ParentID, p.Title, p.Icon, p.SortOrder, p.CreatedAt, p.UpdatedAt); err != nil {
			return fmt.Errorf("failed to insert page %s: %w", p.ID, err)
		}
	}

	return tx.Commit()
}
