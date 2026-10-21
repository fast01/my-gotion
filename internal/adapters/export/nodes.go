package export

import (
	"encoding/json"
	"fmt"
	"strings"
)

// decodeDocument parses TipTap JSON into a generic document node. Empty input
// is a valid empty document: a page that was never edited has no blocks.
func decodeDocument(blocks json.RawMessage) (map[string]any, error) {
	if len(blocks) == 0 || string(blocks) == "null" {
		return map[string]any{"type": "doc", "content": []any{}}, nil
	}
	var doc map[string]any
	if err := json.Unmarshal(blocks, &doc); err != nil {
		return nil, fmt.Errorf("invalid TipTap JSON: %w", err)
	}
	if doc == nil {
		doc = map[string]any{"type": "doc", "content": []any{}}
	}
	if _, ok := doc["content"]; !ok {
		doc["content"] = []any{}
	}
	return doc, nil
}

// documentContent returns the block children of a document node.
func documentContent(doc map[string]any) []map[string]any {
	return childNodes(doc)
}

func childNodes(n map[string]any) []map[string]any {
	raw, ok := n["content"].([]any)
	if !ok {
		return nil
	}
	children := make([]map[string]any, 0, len(raw))
	for _, item := range raw {
		if child, ok := item.(map[string]any); ok {
			children = append(children, child)
		}
	}
	return children
}

func nodeType(n map[string]any) string {
	t, _ := n["type"].(string)
	return t
}

func nodeAttrs(n map[string]any) map[string]any {
	attrs, _ := n["attrs"].(map[string]any)
	return attrs
}

func attrString(n map[string]any, key string) string {
	value, _ := nodeAttrs(n)[key].(string)
	return value
}

func attrBool(n map[string]any, key string, fallback bool) bool {
	value, ok := nodeAttrs(n)[key].(bool)
	if !ok {
		return fallback
	}
	return value
}

func attrFloat(n map[string]any, key string, fallback float64) float64 {
	switch value := nodeAttrs(n)[key].(type) {
	case float64:
		return value
	case float32:
		return float64(value)
	case int:
		return float64(value)
	case int64:
		return float64(value)
	case json.Number:
		if parsed, err := value.Float64(); err == nil {
			return parsed
		}
	}
	return fallback
}

// textContent concatenates the text a node carries, including the labels of
// inline atoms such as page links and mentions. It is used for headings,
// table cells and titles.
func textContent(n map[string]any) string {
	var b strings.Builder
	var walk func(map[string]any)
	walk = func(current map[string]any) {
		if text, ok := current["text"].(string); ok {
			b.WriteString(text)
		}
		switch nodeType(current) {
		case "pageLink":
			b.WriteString(attrString(current, "title"))
		case "mention":
			b.WriteString(attrString(current, "label"))
		}
		for _, child := range childNodes(current) {
			walk(child)
		}
	}
	walk(n)
	return b.String()
}

// nodeText returns the body of a leaf node, whose editor representation either
// carries a text child or a plain text attribute.
func nodeText(n map[string]any) string {
	if text, ok := n["text"].(string); ok {
		return text
	}
	for _, child := range childNodes(n) {
		if text, ok := child["text"].(string); ok {
			return text
		}
	}
	return textContent(n)
}
