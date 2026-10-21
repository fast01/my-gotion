package app

import (
	"encoding/json"

	"my-gotion/internal/domain"
)

// maxSyncedInlineDepth bounds how deeply nested synced blocks are expanded
// during export. Stored content is cycle-checked on save, but a depth cap keeps
// a hand-edited or synced-in file from producing an unbounded export.
const maxSyncedInlineDepth = 8

// inlineSyncedBlocks expands syncedBlock nodes into the canonical content they
// reference, so exported documents contain the text a reader expects instead
// of an empty placeholder. Unknown or unreadable references become a short
// placeholder paragraph rather than failing the whole export.
func (s *WorkspaceService) inlineSyncedBlocks(pages []domain.PageDoc) []domain.PageDoc {
	cache := make(map[string]json.RawMessage)
	out := make([]domain.PageDoc, len(pages))
	for i, page := range pages {
		out[i] = page
		if len(page.Blocks) == 0 {
			continue
		}
		var doc map[string]any
		if err := json.Unmarshal(page.Blocks, &doc); err != nil {
			continue
		}
		visited := map[string]bool{}
		expanded := s.expandSyncedNode(doc, cache, visited, 0)
		if data, err := json.Marshal(expanded); err == nil {
			out[i].Blocks = data
		}
	}
	return out
}

// expandSyncedNode walks one node. A syncedBlock node is replaced by the
// content of its canonical document, spliced into the surrounding content
// list by the caller.
func (s *WorkspaceService) expandSyncedNode(
	node map[string]any,
	cache map[string]json.RawMessage,
	visited map[string]bool,
	depth int,
) map[string]any {
	if node == nil {
		return node
	}
	if content, ok := node["content"].([]any); ok {
		replaced := make([]any, 0, len(content))
		for _, child := range content {
			childMap, ok := child.(map[string]any)
			if !ok {
				replaced = append(replaced, child)
				continue
			}
			if nodeTypeOf(childMap) == "syncedBlock" && depth < maxSyncedInlineDepth {
				replaced = append(replaced, s.syncedBlockContent(childMap, cache, visited, depth)...)
				continue
			}
			replaced = append(replaced, s.expandSyncedNode(childMap, cache, visited, depth))
		}
		node["content"] = replaced
	}
	return node
}

// syncedBlockContent returns the canonical blocks of one syncedBlock node,
// already expanded for nested synced blocks.
func (s *WorkspaceService) syncedBlockContent(
	node map[string]any,
	cache map[string]json.RawMessage,
	visited map[string]bool,
	depth int,
) []any {
	attrs, _ := node["attrs"].(map[string]any)
	id, _ := attrs["syncId"].(string)
	if id == "" || visited[id] {
		return []any{placeholderBlock("Synced block unavailable")}
	}
	visited[id] = true
	defer delete(visited, id)

	raw, ok := cache[id]
	if !ok {
		doc, err := s.syncedStore.LoadSyncedBlock(id)
		if err != nil {
			return []any{placeholderBlock("Synced block unavailable")}
		}
		raw = doc.Blocks
		cache[id] = raw
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return []any{placeholderBlock("Synced block unavailable")}
	}
	blocks, _ := doc["content"].([]any)
	expanded := make([]any, 0, len(blocks))
	for _, block := range blocks {
		childMap, ok := block.(map[string]any)
		if !ok {
			expanded = append(expanded, block)
			continue
		}
		expanded = append(expanded, s.expandSyncedNode(childMap, cache, visited, depth+1))
	}
	return expanded
}

func placeholderBlock(text string) map[string]any {
	return map[string]any{
		"type":    "paragraph",
		"content": []any{map[string]any{"type": "text", "text": text}},
	}
}

func nodeTypeOf(node map[string]any) string {
	kind, _ := node["type"].(string)
	return kind
}
