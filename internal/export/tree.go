package export

import (
	"fmt"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strings"

	"my-gotion/internal/storage/fs"
)

// assetNamePattern matches the content-addressed names AssetStore writes.
var assetNamePattern = regexp.MustCompile(`^[0-9a-f]{64}\.[a-z0-9]+$`)

// TreeNode is a live page together with its live subpages.
type TreeNode struct {
	Doc      fs.PageDoc
	Children []*TreeNode
}

// BuildPageTree resolves the exported hierarchy. A non-empty rootID exports
// that page and its subtree; an empty rootID exports every top-level page of
// the workspace. Trashed pages, the descendants hidden through them, and
// database records (which are exported with their database) are left out.
func BuildPageTree(pages []fs.PageDoc, rootID string) ([]*TreeNode, error) {
	byID := make(map[string]fs.PageDoc, len(pages))
	for _, page := range pages {
		byID[page.ID] = page
	}

	childrenOf := make(map[string][]fs.PageDoc)
	for _, page := range pages {
		if page.DatabaseID != "" || page.TrashedAt != 0 {
			continue
		}
		childrenOf[page.ParentID] = append(childrenOf[page.ParentID], page)
	}
	for parent := range childrenOf {
		sortPages(childrenOf[parent])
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
		return []*TreeNode{node}, nil
	}

	roots := make([]fs.PageDoc, 0, len(childrenOf[""]))
	for _, page := range pages {
		if page.DatabaseID != "" || page.TrashedAt != 0 || isHidden(page, byID) {
			continue
		}
		if _, ok := byID[page.ParentID]; page.ParentID == "" || !ok {
			roots = append(roots, page)
		}
	}
	sortPages(roots)

	nodes := make([]*TreeNode, 0, len(roots))
	for _, page := range roots {
		node, err := buildNode(page, childrenOf, map[string]bool{})
		if err != nil {
			return nil, err
		}
		nodes = append(nodes, node)
	}
	return nodes, nil
}

func buildNode(page fs.PageDoc, childrenOf map[string][]fs.PageDoc, visiting map[string]bool) (*TreeNode, error) {
	if visiting[page.ID] {
		return nil, fmt.Errorf("page tree contains a cycle at %s", page.ID)
	}
	visiting[page.ID] = true
	defer delete(visiting, page.ID)

	node := &TreeNode{Doc: page}
	for _, child := range childrenOf[page.ID] {
		childNode, err := buildNode(child, childrenOf, visiting)
		if err != nil {
			return nil, err
		}
		node.Children = append(node.Children, childNode)
	}
	return node, nil
}

func sortPages(pages []fs.PageDoc) {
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
func isHidden(page fs.PageDoc, byID map[string]fs.PageDoc) bool {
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

// uniqueName returns base, or "base (1)", "base (2)"... when a sibling already
// took the name. Comparison is case-insensitive so exports stay portable to
// case-insensitive file systems.
func uniqueName(base string, used map[string]bool) string {
	name := base
	for index := 1; used[strings.ToLower(name)]; index++ {
		name = fmt.Sprintf("%s (%d)", base, index)
	}
	used[strings.ToLower(name)] = true
	return name
}

// assetName extracts the content-addressed file name from an asset source. It
// accepts loopback URLs, relative paths, and bare asset names, and rejects
// external URLs and data URIs.
func assetName(src string) (string, bool) {
	if src == "" || strings.HasPrefix(src, "data:") {
		return "", false
	}
	parsed, err := url.Parse(src)
	if err != nil {
		return "", false
	}
	if parsed.Scheme != "" && parsed.Host != "" {
		// Only local asset URLs are content-addressed files we own. External
		// images keep their original URL.
		host := parsed.Hostname()
		if host != "127.0.0.1" && host != "localhost" && host != "::1" {
			return "", false
		}
	}
	p := parsed.Path
	if p == "" {
		p = strings.SplitN(src, "?", 2)[0]
	}
	p = strings.ReplaceAll(p, `\`, "/")

	var name string
	switch {
	case strings.Contains(p, "/assets/"):
		name = p[strings.LastIndex(p, "/assets/")+len("/assets/"):]
	case strings.HasPrefix(p, "assets/"):
		name = strings.TrimPrefix(p, "assets/")
	case !strings.Contains(p, "/"):
		name = p
	default:
		return "", false
	}
	if name == "" || strings.Contains(name, "/") || !assetNamePattern.MatchString(name) {
		return "", false
	}
	return name, true
}

// CollectAssetRefs returns every content-addressed asset a set of pages refers
// to, once, sorted. Covers count too when they point at an asset.
func CollectAssetRefs(pages []fs.PageDoc) []string {
	seen := make(map[string]bool)
	var visit func(node map[string]any)
	visit = func(node map[string]any) {
		if src := attrString(node, "src"); src != "" {
			if name, ok := assetName(src); ok {
				seen[name] = true
			}
		}
		for _, child := range childNodes(node) {
			visit(child)
		}
	}

	for _, page := range pages {
		if name, ok := assetName(page.Cover); ok {
			seen[name] = true
		}
		doc, err := decodeDocument(page.Blocks)
		if err != nil {
			continue
		}
		for _, block := range documentContent(doc) {
			visit(block)
		}
	}

	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// assetRelPath returns the link from a zip entry to an asset at the archive
// root, e.g. "../../assets/<hash>.png" from pages/Parent/Child.md.
func assetRelPath(entryPath, name string) string {
	depth := strings.Count(entryPath, "/")
	return strings.Repeat("../", depth) + path.Join("assets", name)
}
