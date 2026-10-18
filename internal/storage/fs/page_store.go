package fs

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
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

// PageStore handles atomic file persistence for pages in data/pages/.
type PageStore struct {
	baseDir string
}

// NewPageStore initializes the PageStore directory.
func NewPageStore(baseDir string) (*PageStore, error) {
	if err := os.MkdirAll(baseDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create page store dir: %w", err)
	}
	return &PageStore{baseDir: baseDir}, nil
}

// ValidateID ensures ID is a valid UUID v4 without path traversal characters.
func ValidateID(id string) error {
	if !uuidRegex.MatchString(id) {
		return fmt.Errorf("invalid page id format: %s", id)
	}
	return nil
}

// SavePage writes PageDoc to disk atomically using a temp file and rename.
func (s *PageStore) SavePage(doc PageDoc) error {
	if err := ValidateID(doc.ID); err != nil {
		return err
	}
	if doc.ParentID != "" {
		if err := ValidateID(doc.ParentID); err != nil {
			return fmt.Errorf("invalid parent id: %w", err)
		}
	}

	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal page: %w", err)
	}

	targetPath := filepath.Join(s.baseDir, doc.ID+".json")
	tmpPath := filepath.Join(s.baseDir, doc.ID+".tmp")

	if err := os.WriteFile(tmpPath, data, 0644); err != nil {
		return fmt.Errorf("failed to write tmp page file: %w", err)
	}

	if err := os.Rename(tmpPath, targetPath); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("failed to commit page file: %w", err)
	}

	return nil
}

// LoadPage reads a page document from disk.
func (s *PageStore) LoadPage(id string) (PageDoc, error) {
	if err := ValidateID(id); err != nil {
		return PageDoc{}, err
	}

	targetPath := filepath.Join(s.baseDir, id+".json")
	data, err := os.ReadFile(targetPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return PageDoc{}, fmt.Errorf("%w: %s", ErrPageNotFound, id)
		}
		return PageDoc{}, fmt.Errorf("failed to read page file: %w", err)
	}

	var doc PageDoc
	if err := json.Unmarshal(data, &doc); err != nil {
		return PageDoc{}, fmt.Errorf("corrupt page file json: %w", err)
	}
	if doc.ID != id {
		return PageDoc{}, fmt.Errorf("corrupt page file: id %q does not match file name %s", doc.ID, id)
	}

	return doc, nil
}

// ListPages reads all existing .json pages from the directory.
func (s *PageStore) ListPages() ([]PageDoc, error) {
	entries, err := os.ReadDir(s.baseDir)
	if err != nil {
		return nil, fmt.Errorf("failed to read page dir: %w", err)
	}

	var pages []PageDoc
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") || strings.Contains(entry.Name(), ".conflict") {
			continue
		}

		id := strings.TrimSuffix(entry.Name(), ".json")
		if err := ValidateID(id); err != nil {
			continue
		}

		doc, err := s.LoadPage(id)
		if err != nil {
			continue
		}
		pages = append(pages, doc)
	}

	return pages, nil
}

// DeletePage removes a page JSON file from disk.
func (s *PageStore) DeletePage(id string) error {
	if err := ValidateID(id); err != nil {
		return err
	}
	targetPath := filepath.Join(s.baseDir, id+".json")
	if err := os.Remove(targetPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("failed to delete page file: %w", err)
	}
	return nil
}

// AdoptStrayPages moves page files that sit directly in fromDir into the
// store's directory. An earlier layout wrote pages beside pages/ instead of
// inside it; a file that would overwrite an existing page is left untouched.
func (s *PageStore) AdoptStrayPages(fromDir string) error {
	entries, err := os.ReadDir(fromDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("failed to read %s: %w", fromDir, err)
	}

	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".json") {
			continue
		}
		if ValidateID(strings.TrimSuffix(name, ".json")) != nil {
			continue
		}

		target := filepath.Join(s.baseDir, name)
		if _, err := os.Stat(target); err == nil {
			continue
		}
		if err := os.Rename(filepath.Join(fromDir, name), target); err != nil {
			return fmt.Errorf("failed to move stray page %s: %w", name, err)
		}
	}
	return nil
}
