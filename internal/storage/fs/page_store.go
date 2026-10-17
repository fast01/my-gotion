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

// PageDoc represents a document file stored on disk.
type PageDoc struct {
	ID        string          `json:"id"`
	ParentID  string          `json:"parentId,omitempty"`
	Title     string          `json:"title"`
	Icon      string          `json:"icon,omitempty"`
	Cover     string          `json:"cover,omitempty"`
	SortOrder float64         `json:"sortOrder"`
	// DatabaseID marks a page that is a database record: it opens as a full
	// document but belongs to its database, never to the page tree.
	DatabaseID string          `json:"databaseId,omitempty"`
	Blocks     json.RawMessage `json:"blocks,omitempty"`
	CreatedAt  int64           `json:"createdAt"`
	UpdatedAt  int64           `json:"updatedAt"`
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
			return PageDoc{}, fmt.Errorf("page not found: %s", id)
		}
		return PageDoc{}, fmt.Errorf("failed to read page file: %w", err)
	}

	var doc PageDoc
	if err := json.Unmarshal(data, &doc); err != nil {
		return PageDoc{}, fmt.Errorf("corrupt page file json: %w", err)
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
