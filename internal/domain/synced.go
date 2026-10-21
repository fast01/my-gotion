package domain

import (
	"encoding/json"
	"errors"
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
