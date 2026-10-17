package index

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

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

// SearchResult represents a matching page from FTS5.
type SearchResult struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Snippet string `json:"snippet"`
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

	CREATE VIRTUAL TABLE IF NOT EXISTS pages_fts USING fts5(
		id UNINDEXED,
		title,
		content,
		tokenize = 'unicode61'
	);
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

// MovePage updates parent_id and sort_order of a page.
func (idx *SQLiteIndex) MovePage(id, newParentID string, newSortOrder float64) error {
	var parentVal sql.NullString
	if newParentID != "" {
		parentVal = sql.NullString{String: newParentID, Valid: true}
	}
	_, err := idx.db.Exec(`
		UPDATE pages_index
		SET parent_id = ?, sort_order = ?, updated_at = ?
		WHERE id = ?
	`, parentVal, newSortOrder, time.Now().UnixMilli(), id)
	return err
}

// UpsertFTS updates the FTS5 search index for a page.
func (idx *SQLiteIndex) UpsertFTS(id, title, content string) error {
	_, _ = idx.db.Exec("DELETE FROM pages_fts WHERE id = ?", id)
	_, err := idx.db.Exec("INSERT INTO pages_fts (id, title, content) VALUES (?, ?, ?)", id, title, content)
	return err
}

// DeleteFTS removes a page from the FTS5 search index.
func (idx *SQLiteIndex) DeleteFTS(id string) error {
	_, err := idx.db.Exec("DELETE FROM pages_fts WHERE id = ?", id)
	return err
}

// SearchPages executes a full-text search query across page titles and contents.
func (idx *SQLiteIndex) SearchPages(rawQuery string) ([]SearchResult, error) {
	clean := strings.TrimSpace(rawQuery)
	if clean == "" {
		return []SearchResult{}, nil
	}

	// Strip syntax characters that break FTS5
	sanitized := strings.Map(func(r rune) rune {
		if strings.ContainsRune(`"*()^:+-`, r) {
			return ' '
		}
		return r
	}, clean)
	sanitized = strings.TrimSpace(sanitized)
	if sanitized == "" {
		return []SearchResult{}, nil
	}

	matchTerm := sanitized + "*"
	rows, err := idx.db.Query(`
		SELECT id, title, snippet(pages_fts, 2, '<mark>', '</mark>', '...', 20)
		FROM pages_fts
		WHERE pages_fts MATCH ?
		ORDER BY bm25(pages_fts, 10.0, 1.0)
		LIMIT 20
	`, matchTerm)
	if err != nil {
		// Fallback to phrase search
		rows, err = idx.db.Query(`
			SELECT id, title, snippet(pages_fts, 2, '<mark>', '</mark>', '...', 20)
			FROM pages_fts
			WHERE pages_fts MATCH ?
			LIMIT 20
		`, `"`+sanitized+`"`)
		if err != nil {
			return nil, fmt.Errorf("fts query failed: %w", err)
		}
	}
	defer rows.Close()

	results := make([]SearchResult, 0)
	for rows.Next() {
		var res SearchResult
		if err := rows.Scan(&res.ID, &res.Title, &res.Snippet); err != nil {
			return nil, err
		}
		results = append(results, res)
	}
	return results, nil
}

// ExtractPlainText pulls plain text content from TipTap JSON blocks.
func ExtractPlainText(blocks json.RawMessage) string {
	if len(blocks) == 0 {
		return ""
	}
	var data any
	if err := json.Unmarshal(blocks, &data); err != nil {
		return ""
	}
	var b strings.Builder
	var walk func(v any)
	walk = func(v any) {
		switch val := v.(type) {
		case map[string]any:
			if t, ok := val["text"].(string); ok {
				b.WriteString(t)
				b.WriteString(" ")
			}
			for _, child := range val {
				walk(child)
			}
		case []any:
			for _, item := range val {
				walk(item)
			}
		}
	}
	walk(data)
	return strings.TrimSpace(b.String())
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
	if _, err := tx.Exec("DELETE FROM pages_index; DELETE FROM pages_fts;"); err != nil {
		return fmt.Errorf("failed to clear indexes: %w", err)
	}

	stmt, err := tx.Prepare(`
		INSERT INTO pages_index (id, parent_id, title, icon, sort_order, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?);
	`)
	if err != nil {
		return fmt.Errorf("failed to prepare insert: %w", err)
	}
	defer stmt.Close()

	ftsStmt, err := tx.Prepare(`
		INSERT INTO pages_fts (id, title, content)
		VALUES (?, ?, ?);
	`)
	if err != nil {
		return fmt.Errorf("failed to prepare fts insert: %w", err)
	}
	defer ftsStmt.Close()

	for _, p := range pages {
		if _, err := stmt.Exec(p.ID, p.ParentID, p.Title, p.Icon, p.SortOrder, p.CreatedAt, p.UpdatedAt); err != nil {
			return fmt.Errorf("failed to insert page %s: %w", p.ID, err)
		}
		plainText := ExtractPlainText(p.Blocks)
		if _, err := ftsStmt.Exec(p.ID, p.Title, plainText); err != nil {
			return fmt.Errorf("failed to insert fts %s: %w", p.ID, err)
		}
	}

	return tx.Commit()
}
