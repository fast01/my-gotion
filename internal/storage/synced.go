package storage

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"my-gotion/internal/storage/fs"
)

// ErrSyncedBlockCycle is returned when saving canonical content would make a
// synced block reference itself, directly or through other blocks.
var ErrSyncedBlockCycle = errors.New("检测到循环引用")

// notifySyncedBlockUpdated announces a canonical document change to every open
// instance of the block. It is a variable so tests can observe the broadcast
// without a window; production code keeps the default.
var notifySyncedBlockUpdated = func(id string) {
	_ = SyncedBlockUpdated.Broadcast(id)
}

// CreateSyncedBlock creates a canonical synced block document. Pages reference
// it by the returned ID and never carry its content themselves.
func (s *WorkspaceService) CreateSyncedBlock(blocks json.RawMessage) (*fs.SyncedBlockDoc, error) {
	content, err := syncedBlockContent(blocks)
	if err != nil {
		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	doc := fs.SyncedBlockDoc{
		ID:        uuid.NewString(),
		Blocks:    content,
		UpdatedAt: time.Now().UnixMilli(),
	}
	if err := s.syncedStore.SaveSyncedBlock(doc); err != nil {
		return nil, fmt.Errorf("failed to save synced block: %w", err)
	}
	s.touch()
	notifySyncedBlockUpdated(doc.ID)

	return &doc, nil
}

// GetSyncedBlock loads the canonical content of a synced block.
func (s *WorkspaceService) GetSyncedBlock(id string) (fs.SyncedBlockDoc, error) {
	s.ioMu.RLock()
	defer s.ioMu.RUnlock()
	return s.syncedStore.LoadSyncedBlock(id)
}

// SaveSyncedBlock replaces the canonical content of a synced block. Content
// that would make the block reference itself, directly or through other
// blocks, is rejected: expanding it would never end.
func (s *WorkspaceService) SaveSyncedBlock(id string, blocks json.RawMessage) error {
	content, err := syncedBlockContent(blocks)
	if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	doc, err := s.syncedStore.LoadSyncedBlock(id)
	if err != nil {
		return fmt.Errorf("failed to load synced block for update: %w", err)
	}
	if err := s.rejectSyncedBlockCycle(id, content); err != nil {
		return err
	}

	doc.Blocks = content
	doc.UpdatedAt = time.Now().UnixMilli()
	if err := s.syncedStore.SaveSyncedBlock(doc); err != nil {
		return fmt.Errorf("failed to save synced block content: %w", err)
	}
	s.touch()
	notifySyncedBlockUpdated(id)

	return nil
}

// DeleteSyncedBlock removes a canonical synced block document. Pages that
// still reference it keep the reference and can recreate it.
func (s *WorkspaceService) DeleteSyncedBlock(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.syncedStore.DeleteSyncedBlock(id); err != nil {
		return err
	}
	s.touch()
	notifySyncedBlockUpdated(id)

	return nil
}

// syncedBlockContent validates block content and stores empty content as an
// empty document, so every canonical file carries a usable TipTap document.
func syncedBlockContent(blocks json.RawMessage) (json.RawMessage, error) {
	trimmed := bytes.TrimSpace(blocks)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return json.RawMessage(`{"type":"doc","content":[]}`), nil
	}
	var doc map[string]any
	if err := json.Unmarshal(trimmed, &doc); err != nil {
		return nil, fmt.Errorf("invalid synced block content: %w", err)
	}
	if doc == nil {
		return json.RawMessage(`{"type":"doc","content":[]}`), nil
	}
	return blocks, nil
}

// rejectSyncedBlockCycle walks the content that id is about to carry, following
// syncedBlock references through the canonical documents on disk. A reference
// chain that leads back to id would expand forever, so it is rejected.
func (s *WorkspaceService) rejectSyncedBlockCycle(id string, blocks json.RawMessage) error {
	found, err := s.reachesSyncedBlock(id, blocks, map[string]bool{id: true})
	if err != nil {
		return err
	}
	if found {
		return fmt.Errorf("%w：同步块 %s 直接或间接引用了自身", ErrSyncedBlockCycle, id)
	}
	return nil
}

// reachesSyncedBlock reports whether target is reachable from blocks, expanding
// references transitively. visited keeps pre-existing cycles between other
// blocks from looping here.
func (s *WorkspaceService) reachesSyncedBlock(target string, blocks json.RawMessage, visited map[string]bool) (bool, error) {
	refs, err := syncedBlockRefs(blocks)
	if err != nil {
		return false, err
	}
	for _, ref := range refs {
		if ref == target {
			return true, nil
		}
		if visited[ref] {
			continue
		}
		visited[ref] = true

		doc, err := s.syncedStore.LoadSyncedBlock(ref)
		if err != nil {
			// A reference to a document that does not exist yet cannot close
			// a cycle, and a corrupt one has no references we could trust.
			continue
		}
		found, err := s.reachesSyncedBlock(target, doc.Blocks, visited)
		if err != nil {
			return false, err
		}
		if found {
			return true, nil
		}
	}
	return false, nil
}

// syncedBlockRefs collects the syncId of every syncedBlock node in a document,
// at any depth.
func syncedBlockRefs(blocks json.RawMessage) ([]string, error) {
	if len(bytes.TrimSpace(blocks)) == 0 {
		return nil, nil
	}
	var doc map[string]any
	if err := json.Unmarshal(blocks, &doc); err != nil {
		return nil, fmt.Errorf("invalid synced block content: %w", err)
	}

	var refs []string
	var walk func(node any)
	walk = func(node any) {
		n, ok := node.(map[string]any)
		if !ok {
			return
		}
		if nodeType, _ := n["type"].(string); nodeType == "syncedBlock" {
			if attrs, ok := n["attrs"].(map[string]any); ok {
				if syncID, ok := attrs["syncId"].(string); ok && syncID != "" {
					refs = append(refs, syncID)
				}
			}
		}
		if content, ok := n["content"].([]any); ok {
			for _, child := range content {
				walk(child)
			}
		}
	}
	walk(doc)

	return refs, nil
}
