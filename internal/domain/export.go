package domain

import (
	"fmt"
	"sort"
	"strings"
)

// PageTree is a live page together with its live subpages.
type PageTree struct {
	Doc      PageDoc
	Children []*PageTree
}

// BuildPageTree resolves the exported hierarchy. A non-empty rootID exports
// that page and its subtree; an empty rootID exports every top-level page of
// the workspace. Trashed pages, the descendants hidden through them, and
// database records (which are exported with their database) are left out.
func BuildPageTree(pages []PageDoc, rootID string) ([]*PageTree, error) {
	byID := make(map[string]PageDoc, len(pages))
	for _, page := range pages {
		byID[page.ID] = page
	}

	childrenOf := make(map[string][]PageDoc)
	for _, page := range pages {
		if page.DatabaseID != "" || page.TrashedAt != 0 {
			continue
		}
		childrenOf[page.ParentID] = append(childrenOf[page.ParentID], page)
	}
	for parent := range childrenOf {
		SortPages(childrenOf[parent])
	}

	if rootID != "" {
		root, ok := byID[rootID]
		if !ok {
			return nil, fmt.Errorf("page %s not found", rootID)
		}
		if root.TrashedAt != 0 {
			return nil, fmt.Errorf("page %s is in the trash", rootID)
		}
		if root.DatabaseID != "" {
			return nil, fmt.Errorf("page %s belongs to a database", rootID)
		}
		if isHidden(root, byID) {
			return nil, fmt.Errorf("page %s is hidden by a trashed ancestor", rootID)
		}
		node, err := buildNode(root, childrenOf, map[string]bool{})
		if err != nil {
			return nil, err
		}
		return []*PageTree{node}, nil
	}

	roots := make([]PageDoc, 0, len(childrenOf[""]))
	for _, page := range pages {
		if page.DatabaseID != "" || page.TrashedAt != 0 || isHidden(page, byID) {
			continue
		}
		if _, ok := byID[page.ParentID]; page.ParentID == "" || !ok {
			roots = append(roots, page)
		}
	}
	SortPages(roots)

	nodes := make([]*PageTree, 0, len(roots))
	for _, page := range roots {
		node, err := buildNode(page, childrenOf, map[string]bool{})
		if err != nil {
			return nil, err
		}
		nodes = append(nodes, node)
	}
	return nodes, nil
}

func buildNode(page PageDoc, childrenOf map[string][]PageDoc, visiting map[string]bool) (*PageTree, error) {
	if visiting[page.ID] {
		return nil, fmt.Errorf("page tree contains a cycle at %s", page.ID)
	}
	visiting[page.ID] = true
	defer delete(visiting, page.ID)

	node := &PageTree{Doc: page}
	for _, child := range childrenOf[page.ID] {
		childNode, err := buildNode(child, childrenOf, visiting)
		if err != nil {
			return nil, err
		}
		node.Children = append(node.Children, childNode)
	}
	return node, nil
}

// SortPages orders siblings by sort order, then creation time, then ID, so an
// export is deterministic even when several pages share a position.
func SortPages(pages []PageDoc) {
	sort.SliceStable(pages, func(i, j int) bool {
		if pages[i].SortOrder != pages[j].SortOrder {
			return pages[i].SortOrder < pages[j].SortOrder
		}
		if pages[i].CreatedAt != pages[j].CreatedAt {
			return pages[i].CreatedAt < pages[j].CreatedAt
		}
		return pages[i].ID < pages[j].ID
	})
}

// isHidden reports whether the page sits below a trashed page.
func isHidden(page PageDoc, byID map[string]PageDoc) bool {
	seen := make(map[string]bool)
	for parentID := page.ParentID; parentID != ""; {
		if seen[parentID] {
			return false
		}
		seen[parentID] = true
		parent, ok := byID[parentID]
		if !ok {
			return false
		}
		if parent.TrashedAt != 0 {
			return true
		}
		parentID = parent.ParentID
	}
	return false
}

// SanitizeFilename turns a page title into a portable file name. It removes
// characters that are illegal on common file systems and caps the length
// without splitting a UTF-8 sequence.
func SanitizeFilename(title string) string {
	title = strings.TrimSpace(title)
	var b strings.Builder
	for _, r := range title {
		switch {
		case r < 0x20 || r == 0x7f:
			continue
		case strings.ContainsRune(`/\:*?"<>|`, r):
			b.WriteRune('_')
		default:
			b.WriteRune(r)
		}
	}
	name := strings.Trim(b.String(), " .")
	if name == "" {
		name = "Untitled"
	}
	runes := []rune(name)
	if len(runes) > 80 {
		name = strings.TrimSpace(string(runes[:80]))
		if name == "" {
			name = "Untitled"
		}
	}
	return name
}

// MarkdownZipName is the archive name used for an export root.
func MarkdownZipName(title string) string {
	title = strings.TrimSpace(title)
	if title == "" {
		return "workspace.zip"
	}
	return SanitizeFilename(title) + ".zip"
}
