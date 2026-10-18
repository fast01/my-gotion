package index

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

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
	TrashedAt int64       `json:"trashedAt,omitempty"`
	CreatedAt int64       `json:"createdAt"`
	UpdatedAt int64       `json:"updatedAt"`
}

// SearchResult kinds.
const (
	KindPage     = "page"
	KindDatabase = "database"
	KindRow      = "row"
)

// SearchResult represents a matching page, database or database row. For a
// database ID is the database itself; for a row DatabaseID names the database
// that owns it, so the UI can open the right table.
type SearchResult struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	Snippet    string `json:"snippet"`
	Kind       string `json:"kind"`
	DatabaseID string `json:"databaseId,omitempty"`
}

// pageLinkNodeType is the TipTap node that links to another page.
const pageLinkNodeType = "pageLink"

// hiddenCTE defines hidden(id): every page the trash hides, i.e. pages with a
// trashed_at plus all of their descendants. UNION (not UNION ALL) keeps the
// walk finite even if a parent cycle sneaks in through sync.
const hiddenCTE = `
WITH RECURSIVE hidden(id) AS (
	SELECT id FROM pages_index WHERE trashed_at IS NOT NULL
	UNION
	SELECT c.id FROM pages_index c JOIN hidden h ON c.parent_id = h.id
)`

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
		database_id TEXT,
		trashed_at INTEGER,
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

	CREATE TABLE IF NOT EXISTS databases_index (
		id TEXT PRIMARY KEY,
		title TEXT NOT NULL,
		columns_json TEXT NOT NULL,
		updated_at INTEGER NOT NULL
	);

	CREATE TABLE IF NOT EXISTS database_rows (
		id TEXT PRIMARY KEY,
		database_id TEXT NOT NULL,
		title TEXT NOT NULL,
		properties_json TEXT NOT NULL,
		sort_order REAL NOT NULL DEFAULT 0,
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL
	);
	CREATE INDEX IF NOT EXISTS idx_rows_db ON database_rows(database_id);

	CREATE TABLE IF NOT EXISTS database_views (
		id TEXT NOT NULL,
		database_id TEXT NOT NULL,
		name TEXT NOT NULL,
		type TEXT NOT NULL,
		config_json TEXT NOT NULL,
		sort_order REAL NOT NULL DEFAULT 0,
		updated_at INTEGER NOT NULL,
		PRIMARY KEY (database_id, id)
	);
	CREATE INDEX IF NOT EXISTS idx_db_views ON database_views(database_id);

	CREATE TABLE IF NOT EXISTS page_links (
		source_id TEXT NOT NULL,
		target_id TEXT NOT NULL,
		PRIMARY KEY (source_id, target_id)
	);
	CREATE INDEX IF NOT EXISTS idx_links_target ON page_links(target_id);
	`
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("failed to create schema: %w", err)
	}

	// Older caches predate these pages_index columns; add them in place.
	for _, column := range []string{"database_id TEXT", "trashed_at INTEGER"} {
		if _, err := db.Exec("ALTER TABLE pages_index ADD COLUMN " + column); err != nil &&
			!strings.Contains(err.Error(), "duplicate column name") {
			db.Close()
			return nil, fmt.Errorf("failed to migrate pages_index: %w", err)
		}
	}

	return &SQLiteIndex{db: db}, nil
}

// Close closes the database connection.
func (idx *SQLiteIndex) Close() error {
	return idx.db.Close()
}

// UserVersion returns the cache's PRAGMA user_version, which the workspace
// uses to record which one-time migrations have already run on this cache.
func (idx *SQLiteIndex) UserVersion() (int, error) {
	var v int
	if err := idx.db.QueryRow("PRAGMA user_version").Scan(&v); err != nil {
		return 0, fmt.Errorf("failed to read user_version: %w", err)
	}
	return v, nil
}

// SetUserVersion stores the cache's PRAGMA user_version.
func (idx *SQLiteIndex) SetUserVersion(v int) error {
	if _, err := idx.db.Exec(fmt.Sprintf("PRAGMA user_version = %d", v)); err != nil {
		return fmt.Errorf("failed to write user_version: %w", err)
	}
	return nil
}

// SchemaVersion is the current cache schema. Version 2 added the
// database_views projection.
const SchemaVersion = 2

// MigrateSchema records the current schema version. The projection tables
// themselves are created idempotently when the index opens, so this only
// marks the version; callers must run migrations of cached data (such as
// moving row properties to disk) before calling it.
func (idx *SQLiteIndex) MigrateSchema() error {
	v, err := idx.UserVersion()
	if err != nil {
		return err
	}
	if v >= SchemaVersion {
		return nil
	}
	return idx.SetUserVersion(SchemaVersion)
}

func nullString(s string) sql.NullString {
	return sql.NullString{String: s, Valid: s != ""}
}

func nullInt(n int64) sql.NullInt64 {
	return sql.NullInt64{Int64: n, Valid: n != 0}
}

// UpsertPage inserts or updates a page record in pages_index.
func (idx *SQLiteIndex) UpsertPage(p fs.PageDoc) error {
	query := `
	INSERT INTO pages_index (id, parent_id, title, icon, sort_order, database_id, trashed_at, created_at, updated_at)
	VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	ON CONFLICT(id) DO UPDATE SET
		parent_id = excluded.parent_id,
		title = excluded.title,
		icon = excluded.icon,
		sort_order = excluded.sort_order,
		database_id = excluded.database_id,
		trashed_at = excluded.trashed_at,
		updated_at = excluded.updated_at;
	`
	_, err := idx.db.Exec(query, p.ID, nullString(p.ParentID), p.Title, p.Icon, p.SortOrder,
		nullString(p.DatabaseID), nullInt(p.TrashedAt), p.CreatedAt, p.UpdatedAt)
	if err != nil {
		return fmt.Errorf("failed to upsert page index: %w", err)
	}
	return nil
}

// DeletePages removes everything the projection derives from the given pages:
// tree entry, search entry, database row, and links in either direction.
func (idx *SQLiteIndex) DeletePages(ids []string) error {
	tx, err := idx.db.Begin()
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback()

	for _, id := range ids {
		for _, stmt := range []string{
			"DELETE FROM pages_index WHERE id = ?",
			"DELETE FROM pages_fts WHERE id = ?",
			"DELETE FROM database_rows WHERE id = ?",
			"DELETE FROM page_links WHERE source_id = ?",
			"DELETE FROM page_links WHERE target_id = ?",
		} {
			if _, err := tx.Exec(stmt, id); err != nil {
				return fmt.Errorf("failed to delete page %s from index: %w", id, err)
			}
		}
	}
	return tx.Commit()
}

// UpsertFTS updates the FTS5 search index for a page.
func (idx *SQLiteIndex) UpsertFTS(id, title, content string) error {
	tx, err := idx.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if err := upsertFTS(tx, id, title, content); err != nil {
		return err
	}
	return tx.Commit()
}

func upsertFTS(tx *sql.Tx, id, title, content string) error {
	if _, err := tx.Exec("DELETE FROM pages_fts WHERE id = ?", id); err != nil {
		return err
	}
	_, err := tx.Exec("INSERT INTO pages_fts (id, title, content) VALUES (?, ?, ?)", id, title, content)
	return err
}

// ReplacePageLinks sets the pages that sourceID links to, replacing any
// previously recorded links.
func (idx *SQLiteIndex) ReplacePageLinks(sourceID string, targets []string) error {
	tx, err := idx.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec("DELETE FROM page_links WHERE source_id = ?", sourceID); err != nil {
		return err
	}
	for _, target := range targets {
		if _, err := tx.Exec("INSERT OR IGNORE INTO page_links (source_id, target_id) VALUES (?, ?)", sourceID, target); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// GetBacklinks returns the live pages and database rows whose content links to
// pageID, most recently edited first.
func (idx *SQLiteIndex) GetBacklinks(pageID string) ([]SearchResult, error) {
	rows, err := idx.db.Query(hiddenCTE+`
		SELECT p.id, p.title, p.database_id
		FROM page_links l
		JOIN pages_index p ON p.id = l.source_id
		WHERE l.target_id = ? AND l.source_id <> l.target_id
		  AND p.id NOT IN (SELECT id FROM hidden)
		ORDER BY p.updated_at DESC, p.title ASC
	`, pageID)
	if err != nil {
		return nil, fmt.Errorf("failed to query backlinks: %w", err)
	}
	defer rows.Close()

	results := make([]SearchResult, 0)
	for rows.Next() {
		var res SearchResult
		var databaseID sql.NullString
		if err := rows.Scan(&res.ID, &res.Title, &databaseID); err != nil {
			return nil, err
		}
		res.Kind = KindPage
		if databaseID.Valid {
			res.Kind = KindRow
			res.DatabaseID = databaseID.String
		}
		results = append(results, res)
	}
	return results, rows.Err()
}

// UpsertDatabase inserts or updates a database metadata record and its search
// entry.
func (idx *SQLiteIndex) UpsertDatabase(doc fs.DatabaseDoc) error {
	cols, err := json.Marshal(doc.Columns)
	if err != nil {
		return fmt.Errorf("failed to marshal columns: %w", err)
	}
	tx, err := idx.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if err := upsertDatabase(tx, doc, string(cols)); err != nil {
		return err
	}
	return tx.Commit()
}

func upsertDatabase(tx *sql.Tx, doc fs.DatabaseDoc, columnsJSON string) error {
	query := `
	INSERT INTO databases_index (id, title, columns_json, updated_at)
	VALUES (?, ?, ?, ?)
	ON CONFLICT(id) DO UPDATE SET
		title = excluded.title,
		columns_json = excluded.columns_json,
		updated_at = excluded.updated_at;
	`
	if _, err := tx.Exec(query, doc.ID, doc.Title, columnsJSON, doc.UpdatedAt); err != nil {
		return err
	}
	if err := upsertFTS(tx, doc.ID, doc.Title, ""); err != nil {
		return err
	}
	return replaceDatabaseViews(tx, doc)
}

// replaceDatabaseViews rewrites the views projected for one database. The
// full view is stored as JSON besides the columns the projection queries, so
// fields added to DatabaseView later round-trip without a schema change.
func replaceDatabaseViews(tx *sql.Tx, doc fs.DatabaseDoc) error {
	if _, err := tx.Exec("DELETE FROM database_views WHERE database_id = ?", doc.ID); err != nil {
		return fmt.Errorf("failed to clear views of database %s: %w", doc.ID, err)
	}
	query := `
	INSERT INTO database_views (id, database_id, name, type, config_json, sort_order, updated_at)
	VALUES (?, ?, ?, ?, ?, ?, ?);
	`
	for i, view := range doc.Views {
		config, err := json.Marshal(view)
		if err != nil {
			return fmt.Errorf("failed to marshal view %s: %w", view.ID, err)
		}
		if _, err := tx.Exec(query, view.ID, doc.ID, view.Name, string(view.Type), string(config), float64(i), doc.UpdatedAt); err != nil {
			return fmt.Errorf("failed to insert view %s: %w", view.ID, err)
		}
	}
	return nil
}

// GetDatabaseViews returns the views projected for a database in saved order.
func (idx *SQLiteIndex) GetDatabaseViews(databaseID string) ([]fs.DatabaseView, error) {
	rows, err := idx.db.Query(`
		SELECT id, name, type, config_json
		FROM database_views
		WHERE database_id = ?
		ORDER BY sort_order ASC, id ASC
	`, databaseID)
	if err != nil {
		return nil, fmt.Errorf("failed to query database views: %w", err)
	}
	defer rows.Close()

	views := make([]fs.DatabaseView, 0)
	for rows.Next() {
		var id, name, viewType, config string
		if err := rows.Scan(&id, &name, &viewType, &config); err != nil {
			return nil, err
		}
		var view fs.DatabaseView
		if err := json.Unmarshal([]byte(config), &view); err != nil {
			return nil, fmt.Errorf("invalid config of view %s: %w", id, err)
		}
		// The table columns are authoritative for the queryable fields.
		view.ID = id
		view.Name = name
		view.Type = fs.ViewType(viewType)
		views = append(views, view)
	}
	return views, rows.Err()
}

// DeleteDatabase removes a database from the projection together with its
// rows, their pages, search entries and links.
func (idx *SQLiteIndex) DeleteDatabase(id string) error {
	tx, err := idx.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	rowPages := "SELECT id FROM pages_index WHERE database_id = ?"
	for _, stmt := range []string{
		"DELETE FROM pages_fts WHERE id IN (" + rowPages + ")",
		"DELETE FROM page_links WHERE source_id IN (" + rowPages + ")",
		"DELETE FROM page_links WHERE target_id IN (" + rowPages + ")",
		"DELETE FROM pages_index WHERE database_id = ?",
		"DELETE FROM database_rows WHERE database_id = ?",
		"DELETE FROM database_views WHERE database_id = ?",
	} {
		if _, err := tx.Exec(stmt, id); err != nil {
			return err
		}
	}
	if _, err := tx.Exec("DELETE FROM pages_fts WHERE id = ?", id); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM databases_index WHERE id = ?", id); err != nil {
		return err
	}
	return tx.Commit()
}

// UpsertDatabaseRow inserts or updates a row in database_rows.
func (idx *SQLiteIndex) UpsertDatabaseRow(row fs.DatabaseRow) error {
	props, err := fs.NormalizeProperties(row.Properties)
	if err != nil {
		return err
	}
	query := `
	INSERT INTO database_rows (id, database_id, title, properties_json, sort_order, created_at, updated_at)
	VALUES (?, ?, ?, ?, ?, ?, ?)
	ON CONFLICT(id) DO UPDATE SET
		title = excluded.title,
		properties_json = excluded.properties_json,
		sort_order = excluded.sort_order,
		updated_at = excluded.updated_at;
	`
	_, err = idx.db.Exec(query, row.ID, row.DatabaseID, row.Title, string(props), row.SortOrder, row.CreatedAt, row.UpdatedAt)
	return err
}

// AllDatabaseRows returns every cached row of every database.
func (idx *SQLiteIndex) AllDatabaseRows() ([]fs.DatabaseRow, error) {
	rows, err := idx.db.Query(`
		SELECT id, database_id, title, properties_json, sort_order, created_at, updated_at
		FROM database_rows
	`)
	if err != nil {
		return nil, fmt.Errorf("failed to query database rows: %w", err)
	}
	defer rows.Close()

	results := make([]fs.DatabaseRow, 0)
	for rows.Next() {
		var r fs.DatabaseRow
		var props string
		if err := rows.Scan(&r.ID, &r.DatabaseID, &r.Title, &props, &r.SortOrder, &r.CreatedAt, &r.UpdatedAt); err != nil {
			return nil, err
		}
		r.Properties = json.RawMessage(props)
		results = append(results, r)
	}
	return results, rows.Err()
}

// GetDatabaseRows returns all rows for a given database, sorted optionally by a column.
func (idx *SQLiteIndex) GetDatabaseRows(databaseID string, sortCol string, sortAsc bool) ([]fs.DatabaseRow, error) {
	// Equal sort orders keep a stable order: the most recently edited row goes
	// last, and the ID breaks the remaining ties so repeated reads agree.
	orderBy := "sort_order ASC, updated_at ASC, id ASC"
	if sortCol == "title" {
		dir := "ASC"
		if !sortAsc {
			dir = "DESC"
		}
		orderBy = fmt.Sprintf("title %s, created_at ASC", dir)
	} else if sortCol != "" {
		dir := "ASC"
		if !sortAsc {
			dir = "DESC"
		}
		cleanCol := strings.Map(func(r rune) rune {
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
				return r
			}
			return -1
		}, sortCol)
		if cleanCol != "" {
			orderBy = fmt.Sprintf("json_extract(properties_json, '$.%s') %s, created_at ASC", cleanCol, dir)
		}
	}

	query := fmt.Sprintf(`
		SELECT id, database_id, title, properties_json, sort_order, created_at, updated_at
		FROM database_rows
		WHERE database_id = ?
		ORDER BY %s
	`, orderBy)

	rows, err := idx.db.Query(query, databaseID)
	if err != nil {
		return nil, fmt.Errorf("failed to query database rows: %w", err)
	}
	defer rows.Close()

	results := make([]fs.DatabaseRow, 0)
	for rows.Next() {
		var r fs.DatabaseRow
		var props string
		if err := rows.Scan(&r.ID, &r.DatabaseID, &r.Title, &props, &r.SortOrder, &r.CreatedAt, &r.UpdatedAt); err != nil {
			return nil, err
		}
		r.Properties = json.RawMessage(props)
		results = append(results, r)
	}
	return results, nil
}

// SearchPages executes a full-text search query across page titles and
// contents, database titles, and database row titles and contents. Pages in
// the trash, and everything beneath them, are not returned.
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

	results, err := idx.searchFTS(sanitized + "*")
	if err != nil {
		// Fallback to phrase search
		results, err = idx.searchFTS(`"` + sanitized + `"`)
		if err != nil {
			return nil, fmt.Errorf("fts query failed: %w", err)
		}
	}
	return results, nil
}

func (idx *SQLiteIndex) searchFTS(match string) ([]SearchResult, error) {
	// A row in pages_fts is a page, a database row (pages_index with a
	// database_id) or a database (databases_index only); entries that match
	// none of them are stale and skipped. Title hits outrank body hits.
	rows, err := idx.db.Query(hiddenCTE+`
		SELECT pages_fts.id, pages_fts.title,
		       snippet(pages_fts, 2, '<mark>', '</mark>', '...', 20),
		       p.id, p.database_id
		FROM pages_fts
		LEFT JOIN pages_index p ON p.id = pages_fts.id
		LEFT JOIN databases_index d ON d.id = pages_fts.id
		WHERE pages_fts MATCH ?
		  AND (p.id IS NOT NULL OR d.id IS NOT NULL)
		  AND pages_fts.id NOT IN (SELECT id FROM hidden)
		ORDER BY bm25(pages_fts, 0.0, 10.0, 1.0)
		LIMIT 20
	`, match)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	results := make([]SearchResult, 0)
	for rows.Next() {
		var res SearchResult
		var pageID, databaseID sql.NullString
		if err := rows.Scan(&res.ID, &res.Title, &res.Snippet, &pageID, &databaseID); err != nil {
			return nil, err
		}
		switch {
		case !pageID.Valid:
			res.Kind = KindDatabase
			res.DatabaseID = res.ID
		case databaseID.Valid:
			res.Kind = KindRow
			res.DatabaseID = databaseID.String
		default:
			res.Kind = KindPage
		}
		results = append(results, res)
	}
	return results, rows.Err()
}

// ExtractContent walks TipTap JSON blocks once and returns their plain text
// together with the IDs of the pages they link to through pageLink nodes, in
// document order and without duplicates.
func ExtractContent(blocks json.RawMessage) (text string, links []string) {
	if len(blocks) == 0 {
		return "", nil
	}
	var data any
	if err := json.Unmarshal(blocks, &data); err != nil {
		return "", nil
	}
	var b strings.Builder
	seen := make(map[string]bool)
	var walk func(v any)
	walk = func(v any) {
		switch val := v.(type) {
		case map[string]any:
			if t, ok := val["text"].(string); ok {
				b.WriteString(t)
				b.WriteString(" ")
			}
			if val["type"] == pageLinkNodeType {
				if attrs, ok := val["attrs"].(map[string]any); ok {
					if id, ok := attrs["id"].(string); ok && !seen[id] && fs.ValidateID(id) == nil {
						seen[id] = true
						links = append(links, id)
					}
				}
			}
			// Sorted keys keep the extracted text deterministic.
			keys := make([]string, 0, len(val))
			for k := range val {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				walk(val[k])
			}
		case []any:
			for _, item := range val {
				walk(item)
			}
		}
	}
	walk(data)
	return strings.TrimSpace(b.String()), links
}

// GetPageTree returns all live pages structured as a recursive tree. Pages in
// the trash and their descendants are left out.
func (idx *SQLiteIndex) GetPageTree() ([]PageNode, error) {
	// Row pages are real documents that belong to a database, so they never
	// appear in the page tree.
	rows, err := idx.db.Query(hiddenCTE + `
		SELECT id, parent_id, title, icon, sort_order, created_at, updated_at
		FROM pages_index
		WHERE database_id IS NULL AND id NOT IN (SELECT id FROM hidden)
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

// ListTrash returns the roots of the trash, most recently deleted first: pages
// that were trashed themselves and are not already hidden by a trashed
// ancestor. Their subtrees stay out of the result.
func (idx *SQLiteIndex) ListTrash() ([]PageNode, error) {
	rows, err := idx.db.Query(hiddenCTE + `
		SELECT id, parent_id, title, icon, sort_order, trashed_at, created_at, updated_at
		FROM pages_index
		WHERE trashed_at IS NOT NULL AND database_id IS NULL
		  AND (parent_id IS NULL OR parent_id NOT IN (SELECT id FROM hidden))
		ORDER BY trashed_at DESC, title ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("failed to query trash: %w", err)
	}
	defer rows.Close()

	nodes := make([]PageNode, 0)
	for rows.Next() {
		n := PageNode{Children: make([]*PageNode, 0)}
		var parentID, icon sql.NullString
		if err := rows.Scan(&n.ID, &parentID, &n.Title, &icon, &n.SortOrder, &n.TrashedAt, &n.CreatedAt, &n.UpdatedAt); err != nil {
			return nil, fmt.Errorf("failed to scan trashed page: %w", err)
		}
		n.ParentID = parentID.String
		n.Icon = icon.String
		nodes = append(nodes, n)
	}
	return nodes, rows.Err()
}

// DescendantIDs returns id and every page beneath it. With liveOnly set,
// trashed pages and their subtrees are skipped. SQLite walks the tree breadth
// first in practice, so parents tend to precede children, but callers must not
// rely on the order.
func (idx *SQLiteIndex) DescendantIDs(id string, liveOnly bool) ([]string, error) {
	filter := ""
	if liveOnly {
		filter = "WHERE c.trashed_at IS NULL"
	}
	rows, err := idx.db.Query(`
		WITH RECURSIVE sub(id) AS (
			SELECT ?
			UNION
			SELECT c.id FROM pages_index c JOIN sub s ON c.parent_id = s.id `+filter+`
		)
		SELECT id FROM sub
	`, id)
	if err != nil {
		return nil, fmt.Errorf("failed to query descendants: %w", err)
	}
	defer rows.Close()

	ids := make([]string, 0)
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			return nil, err
		}
		ids = append(ids, d)
	}
	return ids, rows.Err()
}

// NextSiblingSortOrder returns the smallest sort order above after among the
// live pages under parentID, and whether such a sibling exists.
func (idx *SQLiteIndex) NextSiblingSortOrder(parentID string, after float64) (float64, bool, error) {
	var next sql.NullFloat64
	err := idx.db.QueryRow(`
		SELECT MIN(sort_order) FROM pages_index
		WHERE COALESCE(parent_id, '') = ? AND database_id IS NULL
		  AND trashed_at IS NULL AND sort_order > ?
	`, parentID, after).Scan(&next)
	if err != nil {
		return 0, false, fmt.Errorf("failed to query next sibling: %w", err)
	}
	return next.Float64, next.Valid, nil
}

// RebuildIndexFromDisk drops all records and repopulates every projection
// (pages, search, databases, database rows, page links) in one transaction.
// Database rows are the pages whose DatabaseID is set; rows whose database no
// longer exists on disk are orphans and stay out of the projection.
func (idx *SQLiteIndex) RebuildIndexFromDisk(pages []fs.PageDoc, databases []fs.DatabaseDoc) error {
	tx, err := idx.db.Begin()
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback()

	for _, table := range []string{"pages_index", "pages_fts", "databases_index", "database_rows", "database_views", "page_links"} {
		if _, err := tx.Exec("DELETE FROM " + table); err != nil {
			return fmt.Errorf("failed to clear %s: %w", table, err)
		}
	}

	known := make(map[string]bool, len(databases))
	for _, d := range databases {
		cols, err := json.Marshal(d.Columns)
		if err != nil {
			return fmt.Errorf("failed to marshal columns of database %s: %w", d.ID, err)
		}
		if err := upsertDatabase(tx, d, string(cols)); err != nil {
			return fmt.Errorf("failed to insert database %s: %w", d.ID, err)
		}
		known[d.ID] = true
	}

	pageStmt, err := tx.Prepare(`
		INSERT INTO pages_index (id, parent_id, title, icon, sort_order, database_id, trashed_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?);
	`)
	if err != nil {
		return fmt.Errorf("failed to prepare insert: %w", err)
	}
	defer pageStmt.Close()

	ftsStmt, err := tx.Prepare(`
		INSERT INTO pages_fts (id, title, content)
		VALUES (?, ?, ?);
	`)
	if err != nil {
		return fmt.Errorf("failed to prepare fts insert: %w", err)
	}
	defer ftsStmt.Close()

	rowStmt, err := tx.Prepare(`
		INSERT INTO database_rows (id, database_id, title, properties_json, sort_order, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?);
	`)
	if err != nil {
		return fmt.Errorf("failed to prepare row insert: %w", err)
	}
	defer rowStmt.Close()

	linkStmt, err := tx.Prepare(`
		INSERT OR IGNORE INTO page_links (source_id, target_id)
		VALUES (?, ?);
	`)
	if err != nil {
		return fmt.Errorf("failed to prepare link insert: %w", err)
	}
	defer linkStmt.Close()

	for _, p := range pages {
		if p.DatabaseID != "" && !known[p.DatabaseID] {
			continue
		}
		if _, err := pageStmt.Exec(p.ID, nullString(p.ParentID), p.Title, p.Icon, p.SortOrder,
			nullString(p.DatabaseID), nullInt(p.TrashedAt), p.CreatedAt, p.UpdatedAt); err != nil {
			return fmt.Errorf("failed to insert page %s: %w", p.ID, err)
		}
		plainText, links := ExtractContent(p.Blocks)
		if _, err := ftsStmt.Exec(p.ID, p.Title, plainText); err != nil {
			return fmt.Errorf("failed to insert fts %s: %w", p.ID, err)
		}
		for _, target := range links {
			if _, err := linkStmt.Exec(p.ID, target); err != nil {
				return fmt.Errorf("failed to insert link %s -> %s: %w", p.ID, target, err)
			}
		}
		if p.DatabaseID != "" {
			props, err := fs.NormalizeProperties(p.Properties)
			if err != nil {
				return fmt.Errorf("invalid properties on row %s: %w", p.ID, err)
			}
			if _, err := rowStmt.Exec(p.ID, p.DatabaseID, p.Title, string(props), p.SortOrder, p.CreatedAt, p.UpdatedAt); err != nil {
				return fmt.Errorf("failed to insert row %s: %w", p.ID, err)
			}
		}
	}

	return tx.Commit()
}
