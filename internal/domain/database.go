package domain

import (
	"bytes"
	"encoding/json"
	"fmt"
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
