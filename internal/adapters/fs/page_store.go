package fs

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"my-gotion/internal/domain"
)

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

// SavePage writes PageDoc to disk atomically using a temp file and rename.
func (s *PageStore) SavePage(doc domain.PageDoc) error {
	if err := domain.ValidateID(doc.ID); err != nil {
		return err
	}
	if doc.ParentID != "" {
		if err := domain.ValidateID(doc.ParentID); err != nil {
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
func (s *PageStore) LoadPage(id string) (domain.PageDoc, error) {
	if err := domain.ValidateID(id); err != nil {
		return domain.PageDoc{}, err
	}

	targetPath := filepath.Join(s.baseDir, id+".json")
	data, err := os.ReadFile(targetPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return domain.PageDoc{}, fmt.Errorf("%w: %s", domain.ErrPageNotFound, id)
		}
		return domain.PageDoc{}, fmt.Errorf("failed to read page file: %w", err)
	}

	var doc domain.PageDoc
	if err := json.Unmarshal(data, &doc); err != nil {
		return domain.PageDoc{}, fmt.Errorf("corrupt page file json: %w", err)
	}
	if doc.ID != id {
		return domain.PageDoc{}, fmt.Errorf("corrupt page file: id %q does not match file name %s", doc.ID, id)
	}

	return doc, nil
}

// ListPages reads all existing .json pages from the directory.
func (s *PageStore) ListPages() ([]domain.PageDoc, error) {
	entries, err := os.ReadDir(s.baseDir)
	if err != nil {
		return nil, fmt.Errorf("failed to read page dir: %w", err)
	}

	var pages []domain.PageDoc
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") || strings.Contains(entry.Name(), ".conflict") {
			continue
		}

		id := strings.TrimSuffix(entry.Name(), ".json")
		if err := domain.ValidateID(id); err != nil {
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
	if err := domain.ValidateID(id); err != nil {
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
		if domain.ValidateID(strings.TrimSuffix(name, ".json")) != nil {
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
