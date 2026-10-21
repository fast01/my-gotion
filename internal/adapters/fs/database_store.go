package fs

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"my-gotion/internal/domain"
)

// DatabaseStore manages atomic file persistence for database definitions in data/databases/.
type DatabaseStore struct {
	baseDir string
}

// NewDatabaseStore initializes the DatabaseStore directory.
func NewDatabaseStore(baseDir string) (*DatabaseStore, error) {
	dbDir := filepath.Join(baseDir, "databases")
	if err := os.MkdirAll(dbDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create databases dir: %w", err)
	}
	return &DatabaseStore{baseDir: dbDir}, nil
}

// SaveDatabase writes DatabaseDoc to disk atomically using a temp file and rename.
func (s *DatabaseStore) SaveDatabase(doc domain.DatabaseDoc) error {
	if err := domain.ValidateID(doc.ID); err != nil {
		return fmt.Errorf("invalid database ID: %w", err)
	}

	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal database: %w", err)
	}

	finalPath := filepath.Join(s.baseDir, doc.ID+".json")
	tmpFile, err := os.CreateTemp(s.baseDir, "db-*.tmp")
	if err != nil {
		return fmt.Errorf("failed to create temp file: %w", err)
	}
	tmpName := tmpFile.Name()

	if _, err := tmpFile.Write(data); err != nil {
		tmpFile.Close()
		_ = os.Remove(tmpName)
		return fmt.Errorf("failed to write temp database file: %w", err)
	}

	if err := tmpFile.Sync(); err != nil {
		tmpFile.Close()
		_ = os.Remove(tmpName)
		return fmt.Errorf("failed to sync temp database file: %w", err)
	}

	if err := tmpFile.Close(); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("failed to close temp database file: %w", err)
	}

	if err := os.Rename(tmpName, finalPath); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("failed to commit database file: %w", err)
	}

	return nil
}

// LoadDatabase reads a database document from disk.
func (s *DatabaseStore) LoadDatabase(id string) (domain.DatabaseDoc, error) {
	if err := domain.ValidateID(id); err != nil {
		return domain.DatabaseDoc{}, fmt.Errorf("invalid database ID: %w", err)
	}

	filePath := filepath.Join(s.baseDir, id+".json")
	data, err := os.ReadFile(filePath)
	if err != nil {
		return domain.DatabaseDoc{}, fmt.Errorf("failed to read database file: %w", err)
	}

	var doc domain.DatabaseDoc
	if err := json.Unmarshal(data, &doc); err != nil {
		return domain.DatabaseDoc{}, fmt.Errorf("failed to unmarshal database JSON: %w", err)
	}
	if doc.ID != id {
		return domain.DatabaseDoc{}, fmt.Errorf("corrupt database file: id %q does not match file name %s", doc.ID, id)
	}

	return doc, nil
}

// ListDatabases reads all existing database JSON files from disk.
func (s *DatabaseStore) ListDatabases() ([]domain.DatabaseDoc, error) {
	entries, err := os.ReadDir(s.baseDir)
	if err != nil {
		return nil, fmt.Errorf("failed to read databases dir: %w", err)
	}

	var databases []domain.DatabaseDoc
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		id := strings.TrimSuffix(entry.Name(), ".json")
		if doc, err := s.LoadDatabase(id); err == nil {
			databases = append(databases, doc)
		}
	}

	return databases, nil
}

// DeleteDatabase removes a database JSON file from disk.
func (s *DatabaseStore) DeleteDatabase(id string) error {
	if err := domain.ValidateID(id); err != nil {
		return fmt.Errorf("invalid database ID: %w", err)
	}
	filePath := filepath.Join(s.baseDir, id+".json")
	if err := os.Remove(filePath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("failed to delete database file: %w", err)
	}
	return nil
}
