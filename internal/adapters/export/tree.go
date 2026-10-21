package export

import (
	"fmt"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strings"

	"my-gotion/internal/domain"
)

// assetNamePattern matches the content-addressed names AssetStore writes.
var assetNamePattern = regexp.MustCompile(`^[0-9a-f]{64}\.[a-z0-9]+$`)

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
func CollectAssetRefs(pages []domain.PageDoc) []string {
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
