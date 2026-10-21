// Package domain holds MyGotion's entities and business rules. It depends on
// the Go standard library only, so every rule here is testable without a
// database, a webview or a running app.
package domain

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
)

// UUID v4 pattern to prevent path traversal attacks.
var uuidRegex = regexp.MustCompile(`^[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}$`)

// ErrPageNotFound is returned when no page file exists for an ID.
var ErrPageNotFound = errors.New("page not found")

// PageDoc represents a document file stored on disk.
type PageDoc struct {
	ID        string  `json:"id"`
	ParentID  string  `json:"parentId,omitempty"`
	Title     string  `json:"title"`
	Icon      string  `json:"icon,omitempty"`
	Cover     string  `json:"cover,omitempty"`
	SortOrder float64 `json:"sortOrder"`
	// DatabaseID marks a page that is a database record: it opens as a full
	// document but belongs to its database, never to the page tree.
	DatabaseID string `json:"databaseId,omitempty"`
	// Properties holds a database record's cell values keyed by column ID. It
	// lives here, not only in the SQLite cache, so rows survive a cache wipe
	// and travel with the page file during sync.
	Properties json.RawMessage `json:"properties,omitempty"`
	Blocks     json.RawMessage `json:"blocks,omitempty"`
	// SchemaVersion is the editor schema the blocks were written with. Zero
	// (and therefore an absent field) means version 1, so pages written before
	// versioning need no rewrite.
	SchemaVersion int `json:"schemaVersion,omitempty"`
	// TrashedAt is the Unix-millisecond time the page was moved to the trash.
	// Only the page that was deleted carries it; its descendants are hidden
	// through their ancestor and keep a zero value.
	TrashedAt int64 `json:"trashedAt,omitempty"`
	// Starred pins the page in the sidebar's favorites section. It is a page
	// field, not local state, so it syncs with the document.
	Starred bool `json:"starred,omitempty"`
	// IsTemplate marks a page as a template. Templates and their descendants
	// are kept out of the page tree, search and backlinks; only the templates
	// section lists them.
	IsTemplate bool  `json:"isTemplate,omitempty"`
	CreatedAt  int64 `json:"createdAt"`
	UpdatedAt  int64 `json:"updatedAt"`
}

// ValidateID ensures ID is a valid UUID v4 without path traversal characters.
func ValidateID(id string) error {
	if !uuidRegex.MatchString(id) {
		return fmt.Errorf("invalid page id format: %s", id)
	}
	return nil
}
