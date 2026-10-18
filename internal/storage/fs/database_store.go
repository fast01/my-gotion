package fs

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ColumnType defines the supported database property data types.
type ColumnType string

const (
	ColumnTypeText     ColumnType = "text"
	ColumnTypeNumber   ColumnType = "number"
	ColumnTypeSelect   ColumnType = "select"
	ColumnTypeDate     ColumnType = "date"
	ColumnTypeCheckbox ColumnType = "checkbox"
)

// SelectOption represents a dropdown item in a select property.
type SelectOption struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
}

// ColumnDef defines a database column schema.
type ColumnDef struct {
	ID      string         `json:"id"`
	Name    string         `json:"name"`
	Type    ColumnType     `json:"type"`
	Options []SelectOption `json:"options,omitempty"`
}

// DatabaseDoc represents a multi-dimensional table definition stored on disk.
type DatabaseDoc struct {
	ID            string         `json:"id"`
	Title         string         `json:"title"`
	Columns       []ColumnDef    `json:"columns"`
	Views         []DatabaseView `json:"views,omitempty"`
	DefaultViewID string         `json:"defaultViewId,omitempty"`
	RowIDs        []string       `json:"rowIds"`
	CreatedAt     int64          `json:"createdAt"`
	UpdatedAt     int64          `json:"updatedAt"`
}

// DatabaseRow represents an individual row entry in a database.
type DatabaseRow struct {
	ID         string          `json:"id"`
	DatabaseID string          `json:"databaseId"`
	Title      string          `json:"title"`
	Properties json.RawMessage `json:"properties"`
	SortOrder  float64         `json:"sortOrder"`
	CreatedAt  int64           `json:"createdAt"`
	UpdatedAt  int64           `json:"updatedAt"`
}

// NormalizeProperties returns raw as compact JSON. Empty and null become an
// empty object so every row carries a properties object.
func NormalizeProperties(raw json.RawMessage) (json.RawMessage, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return json.RawMessage("{}"), nil
	}
	var buf bytes.Buffer
	if err := json.Compact(&buf, trimmed); err != nil {
		return nil, fmt.Errorf("invalid row properties: %w", err)
	}
	return json.RawMessage(buf.Bytes()), nil
}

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
func (s *DatabaseStore) SaveDatabase(doc DatabaseDoc) error {
	if err := ValidateID(doc.ID); err != nil {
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
func (s *DatabaseStore) LoadDatabase(id string) (DatabaseDoc, error) {
	if err := ValidateID(id); err != nil {
		return DatabaseDoc{}, fmt.Errorf("invalid database ID: %w", err)
	}

	filePath := filepath.Join(s.baseDir, id+".json")
	data, err := os.ReadFile(filePath)
	if err != nil {
		return DatabaseDoc{}, fmt.Errorf("failed to read database file: %w", err)
	}

	var doc DatabaseDoc
	if err := json.Unmarshal(data, &doc); err != nil {
		return DatabaseDoc{}, fmt.Errorf("failed to unmarshal database JSON: %w", err)
	}
	if doc.ID != id {
		return DatabaseDoc{}, fmt.Errorf("corrupt database file: id %q does not match file name %s", doc.ID, id)
	}

	return doc, nil
}

// ListDatabases reads all existing database JSON files from disk.
func (s *DatabaseStore) ListDatabases() ([]DatabaseDoc, error) {
	entries, err := os.ReadDir(s.baseDir)
	if err != nil {
		return nil, fmt.Errorf("failed to read databases dir: %w", err)
	}

	var databases []DatabaseDoc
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
	if err := ValidateID(id); err != nil {
		return fmt.Errorf("invalid database ID: %w", err)
	}
	filePath := filepath.Join(s.baseDir, id+".json")
	if err := os.Remove(filePath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("failed to delete database file: %w", err)
	}
	return nil
}
