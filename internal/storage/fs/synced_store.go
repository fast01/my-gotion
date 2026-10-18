package fs

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// ErrSyncedBlockNotFound is returned when no canonical synced block document
// exists for an ID.
var ErrSyncedBlockNotFound = errors.New("synced block not found")

// SyncedBlockDoc is the canonical content of a synced block. Pages reference it
// by ID only, so every instance shows the same blocks.
type SyncedBlockDoc struct {
	ID string `json:"id"`
	// Blocks is the TipTap document of the canonical content.
	Blocks    json.RawMessage `json:"blocks,omitempty"`
	UpdatedAt int64           `json:"updatedAt"`
}

// SyncedBlockStore handles atomic file persistence for canonical synced block
// documents in data/synced/.
type SyncedBlockStore struct {
	baseDir string
}

// NewSyncedBlockStore initializes the SyncedBlockStore directory.
func NewSyncedBlockStore(baseDir string) (*SyncedBlockStore, error) {
	if err := os.MkdirAll(baseDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create synced block store dir: %w", err)
	}
	return &SyncedBlockStore{baseDir: baseDir}, nil
}

// SaveSyncedBlock writes doc to disk atomically using a temp file and rename.
// A synced block document is edited from every page that references it, so a
// reader must never see a half-written file.
func (s *SyncedBlockStore) SaveSyncedBlock(doc SyncedBlockDoc) error {
	if err := ValidateID(doc.ID); err != nil {
		return err
	}

	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal synced block: %w", err)
	}

	targetPath := filepath.Join(s.baseDir, doc.ID+".json")
	tmpPath := filepath.Join(s.baseDir, doc.ID+".tmp")

	if err := os.WriteFile(tmpPath, data, 0644); err != nil {
		return fmt.Errorf("failed to write tmp synced block file: %w", err)
	}

	if err := os.Rename(tmpPath, targetPath); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("failed to commit synced block file: %w", err)
	}

	return nil
}

// LoadSyncedBlock reads a canonical synced block document from disk.
func (s *SyncedBlockStore) LoadSyncedBlock(id string) (SyncedBlockDoc, error) {
	if err := ValidateID(id); err != nil {
		return SyncedBlockDoc{}, err
	}

	targetPath := filepath.Join(s.baseDir, id+".json")
	data, err := os.ReadFile(targetPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return SyncedBlockDoc{}, fmt.Errorf("%w: %s", ErrSyncedBlockNotFound, id)
		}
		return SyncedBlockDoc{}, fmt.Errorf("failed to read synced block file: %w", err)
	}

	var doc SyncedBlockDoc
	if err := json.Unmarshal(data, &doc); err != nil {
		return SyncedBlockDoc{}, fmt.Errorf("corrupt synced block file json: %w", err)
	}
	if doc.ID != id {
		return SyncedBlockDoc{}, fmt.Errorf("corrupt synced block file: id %q does not match file name %s", doc.ID, id)
	}

	return doc, nil
}

// DeleteSyncedBlock removes a canonical synced block document from disk.
func (s *SyncedBlockStore) DeleteSyncedBlock(id string) error {
	if err := ValidateID(id); err != nil {
		return err
	}
	targetPath := filepath.Join(s.baseDir, id+".json")
	if err := os.Remove(targetPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("failed to delete synced block file: %w", err)
	}
	return nil
}
