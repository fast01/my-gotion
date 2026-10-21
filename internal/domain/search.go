package domain

import (
	"encoding/json"
	"strings"
)

// PageNode represents a node in the page tree returned to the frontend.
type PageNode struct {
	ID        string      `json:"id"`
	ParentID  string      `json:"parentId,omitempty"`
	Title     string      `json:"title"`
	Icon      string      `json:"icon,omitempty"`
	SortOrder float64     `json:"sortOrder"`
	Children  []*PageNode `json:"children"`
	TrashedAt int64       `json:"trashedAt,omitempty"`
	// Starred reports whether the page is pinned in the favorites section.
	Starred bool `json:"starred"`
	// IsTemplate reports whether this node is a template root or one of its
	// descendants. Templates never appear in the page tree; the templates
	// section uses ListTemplates.
	IsTemplate bool  `json:"isTemplate,omitempty"`
	CreatedAt  int64 `json:"createdAt"`
	UpdatedAt  int64 `json:"updatedAt"`
}

// RecentPage is one entry of the device-local recent access list. It is
// resolved against the page projection, so a page that was deleted or turned
// into a template disappears from the list.
type RecentPage struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	Icon       string `json:"icon,omitempty"`
	DatabaseID string `json:"databaseId,omitempty"`
	AccessedAt int64  `json:"accessedAt"`
}

// SearchResult kinds.
const (
	KindPage     = "page"
	KindDatabase = "database"
	KindRow      = "row"
)

// SearchResult represents a matching page, database or database row. For a
// database ID is the database itself; for a row DatabaseID names the database
// that owns it, so the UI can open the right table.
type SearchResult struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	Snippet    string `json:"snippet"`
	Kind       string `json:"kind"`
	DatabaseID string `json:"databaseId,omitempty"`
	// BacklinkKind is set by GetBacklinks: "link" for a pageLink node and
	// "mention" for a page mention. Kind keeps naming the result's entity.
	BacklinkKind string `json:"backlinkKind,omitempty"`
}

// Kinds of an edge in page_links.
const (
	BacklinkKindLink    = "link"
	BacklinkKindMention = "mention"
)

// PageLink is a page referenced by document content. Kind tells an explicit
// pageLink node apart from an @-mention of that page.
type PageLink struct {
	TargetID string
	Kind     string
}

// TipTap node types the extraction understands.
const (
	pageLinkNodeType = "pageLink"
	mentionNodeType  = "mention"
)

// ExtractContent walks TipTap JSON blocks once and returns their plain text
// together with the pages they link to or mention, in document order and
// without duplicate targets. Text-bearing atom nodes contribute their
// human-readable attributes; an unknownBlock contributes the content of the
// raw node it preserved, so text written by a newer client stays searchable.
func ExtractContent(blocks json.RawMessage) (text string, links []PageLink) {
	if len(blocks) == 0 {
		return "", nil
	}
	var data any
	if err := json.Unmarshal(blocks, &data); err != nil {
		return "", nil
	}

	var b strings.Builder
	writeString := func(s string) {
		s = strings.TrimSpace(s)
		if s == "" {
			return
		}
		b.WriteString(s)
		b.WriteString(" ")
	}
	writeAttr := func(attrs map[string]any, key string) {
		s, _ := attrs[key].(string)
		writeString(s)
	}

	// An explicit pageLink outranks a mention when a document does both.
	linkAt := make(map[string]int)
	addLink := func(id, kind string) {
		if id == "" || ValidateID(id) != nil {
			return
		}
		if i, ok := linkAt[id]; ok {
			if kind == BacklinkKindLink {
				links[i].Kind = kind
			}
			return
		}
		linkAt[id] = len(links)
		links = append(links, PageLink{TargetID: id, Kind: kind})
	}

	var walk func(v any)
	walk = func(v any) {
		switch val := v.(type) {
		case map[string]any:
			nodeType, _ := val["type"].(string)
			attrs, _ := val["attrs"].(map[string]any)
			switch nodeType {
			case "text":
				writeAttr(val, "text")
			case pageLinkNodeType:
				id, _ := attrs["id"].(string)
				addLink(id, BacklinkKindLink)
			case mentionNodeType:
				writeAttr(attrs, "label")
				if kind, _ := attrs["type"].(string); kind == "page" {
					id, _ := attrs["id"].(string)
					addLink(id, BacklinkKindMention)
				}
			case "bookmark", "embed":
				for _, key := range []string{"title", "description", "url"} {
					writeAttr(attrs, key)
				}
			case "pdf", "video", "audio":
				for _, key := range []string{"name", "title", "caption"} {
					writeAttr(attrs, key)
				}
			case "mathBlock", "mathInline":
				writeAttr(attrs, "latex")
			case "mermaid":
				for _, key := range []string{"code", "caption"} {
					writeAttr(attrs, key)
				}
			case "unknownBlock":
				switch raw := attrs["raw"].(type) {
				case string:
					var original any
					if json.Unmarshal([]byte(raw), &original) == nil {
						walk(original)
					}
				case map[string]any, []any:
					walk(raw)
				}
			}
			// Container nodes (columnList, column, toggle, lists, ...) keep
			// their children in document order.
			if content, ok := val["content"].([]any); ok {
				for _, child := range content {
					walk(child)
				}
			}
		case []any:
			for _, item := range val {
				walk(item)
			}
		}
	}
	walk(data)
	return strings.TrimSpace(b.String()), links
}
