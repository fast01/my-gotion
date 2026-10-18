package export

import (
	"archive/zip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"my-gotion/internal/storage/fs"
)

// ZipOptions describes a Markdown tree export.
type ZipOptions struct {
	// BaseDir is the workspace data root, used to read databases and assets.
	BaseDir string
	// Pages is every page of the workspace, including database records.
	Pages []fs.PageDoc
	// Databases is every database of the workspace.
	Databases []fs.DatabaseDoc
	// RootID selects one subtree; empty exports the whole workspace.
	RootID string
	// Context cancels the archive between entries. Nil means no cancellation.
	Context context.Context
	// Progress receives the number of finished entries and the total.
	Progress func(done, total int)
}

// WriteMarkdownZip writes a Markdown mirror of the page tree to w:
//
//	pages/<path>/<title>.md
//	databases/<title>.json
//	databases/<title>.md
//	assets/<hash>.<ext>
//
// Every referenced asset is written once. Page files link to the shared
// assets folder with a relative path that resolves from their own depth.
func WriteMarkdownZip(w io.Writer, opts ZipOptions) error {
	ctx := opts.Context
	if ctx == nil {
		ctx = context.Background()
	}

	tree, err := BuildPageTree(opts.Pages, opts.RootID)
	if err != nil {
		return err
	}
	entries := flattenPages(tree)

	included := make([]fs.PageDoc, 0, len(entries))
	for _, entry := range entries {
		included = append(included, entry.doc)
	}
	assets := availableAssets(opts.BaseDir, CollectAssetRefs(included))

	databases := append([]fs.DatabaseDoc(nil), opts.Databases...)
	sort.SliceStable(databases, func(i, j int) bool {
		if databases[i].CreatedAt != databases[j].CreatedAt {
			return databases[i].CreatedAt < databases[j].CreatedAt
		}
		return databases[i].Title < databases[j].Title
	})

	rowsByDatabase := make(map[string][]fs.PageDoc)
	for _, page := range opts.Pages {
		if page.DatabaseID == "" || page.TrashedAt != 0 {
			continue
		}
		rowsByDatabase[page.DatabaseID] = append(rowsByDatabase[page.DatabaseID], page)
	}
	for id := range rowsByDatabase {
		sortPages(rowsByDatabase[id])
	}

	total := len(entries) + len(assets) + len(databases)*2
	if opts.Progress != nil {
		opts.Progress(0, total)
	}
	done := 0
	advance := func() {
		done++
		if opts.Progress != nil {
			opts.Progress(done, total)
		}
	}
	cancelled := func() error {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
			return nil
		}
	}

	zw := zip.NewWriter(w)

	// Pages, in tree order.
	for _, entry := range entries {
		if err := cancelled(); err != nil {
			return err
		}
		modified := time.UnixMilli(entry.doc.UpdatedAt)
		markdown, err := RenderPageMarkdown(entry.doc, MarkdownOptions{
			AssetLink: func(name string) (string, bool) {
				if !assets[name] {
					return "", false
				}
				return assetRelPath(entry.path, name), true
			},
		})
		if err != nil {
			return fmt.Errorf("failed to render page %q: %w", entry.doc.Title, err)
		}
		if err := writeZipEntry(zw, entry.path, modified, []byte(markdown)); err != nil {
			return err
		}
		advance()
	}

	// Databases: the JSON source of truth plus a readable Markdown view.
	usedDatabaseNames := make(map[string]bool)
	for _, database := range databases {
		if err := cancelled(); err != nil {
			return err
		}
		base := uniqueName(SanitizeFilename(database.Title), usedDatabaseNames)

		raw, err := readDatabaseJSON(opts.BaseDir, database)
		if err != nil {
			return err
		}
		modified := time.UnixMilli(database.UpdatedAt)
		if err := writeZipEntry(zw, path.Join("databases", base+".json"), modified, raw); err != nil {
			return err
		}
		advance()

		markdown := RenderDatabaseMarkdown(database, rowsByDatabase[database.ID])
		if err := writeZipEntry(zw, path.Join("databases", base+".md"), modified, []byte(markdown)); err != nil {
			return err
		}
		advance()
	}

	// Assets, once each.
	names := make([]string, 0, len(assets))
	for name := range assets {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if err := cancelled(); err != nil {
			return err
		}
		if err := appendAssetEntry(zw, filepath.Join(opts.BaseDir, "assets", name), path.Join("assets", name)); err != nil {
			return err
		}
		advance()
	}

	if err := zw.Close(); err != nil {
		return fmt.Errorf("failed to finish zip: %w", err)
	}
	return nil
}

type pageEntry struct {
	doc  fs.PageDoc
	path string
}

func flattenPages(nodes []*TreeNode) []pageEntry {
	var entries []pageEntry
	var walk func(nodes []*TreeNode, dir string)
	walk = func(nodes []*TreeNode, dir string) {
		used := make(map[string]bool)
		for _, node := range nodes {
			base := uniqueName(SanitizeFilename(node.Doc.Title), used)
			entries = append(entries, pageEntry{
				doc:  node.Doc,
				path: path.Join("pages", dir, base+".md"),
			})
			childDir := base
			if dir != "" {
				childDir = path.Join(dir, base)
			}
			walk(node.Children, childDir)
		}
	}
	walk(nodes, "")
	return entries
}

// availableAssets filters referenced names down to files that exist on disk.
// A dangling reference stays as its original URL rather than becoming a broken
// relative link.
func availableAssets(baseDir string, names []string) map[string]bool {
	available := make(map[string]bool, len(names))
	for _, name := range names {
		info, err := os.Stat(filepath.Join(baseDir, "assets", name))
		if err == nil && info.Mode().IsRegular() {
			available[name] = true
		}
	}
	return available
}

func readDatabaseJSON(baseDir string, database fs.DatabaseDoc) ([]byte, error) {
	data, err := os.ReadFile(filepath.Join(baseDir, "databases", database.ID+".json"))
	if err == nil {
		return data, nil
	}
	encoded, marshalErr := json.Marshal(database)
	if marshalErr != nil {
		return nil, fmt.Errorf("failed to encode database %q: %w", database.Title, marshalErr)
	}
	return encoded, nil
}

func writeZipEntry(zw *zip.Writer, name string, modified time.Time, data []byte) error {
	header := &zip.FileHeader{Name: name, Method: zip.Deflate, Modified: modified}
	header.SetMode(0o644)
	writer, err := zw.CreateHeader(header)
	if err != nil {
		return fmt.Errorf("failed to create zip entry %s: %w", name, err)
	}
	if _, err := writer.Write(data); err != nil {
		return fmt.Errorf("failed to write zip entry %s: %w", name, err)
	}
	return nil
}

func appendAssetEntry(zw *zip.Writer, source, name string) error {
	file, err := os.Open(source)
	if err != nil {
		return fmt.Errorf("failed to open asset %s: %w", name, err)
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return fmt.Errorf("failed to stat asset %s: %w", name, err)
	}
	header := &zip.FileHeader{Name: name, Method: zip.Deflate, Modified: info.ModTime()}
	header.SetMode(0o644)
	writer, err := zw.CreateHeader(header)
	if err != nil {
		return fmt.Errorf("failed to create zip entry %s: %w", name, err)
	}
	if _, err := io.Copy(writer, file); err != nil {
		return fmt.Errorf("failed to copy asset %s: %w", name, err)
	}
	return nil
}

// MarkdownZipName is the archive name used for an export root.
func MarkdownZipName(title string) string {
	title = strings.TrimSpace(title)
	if title == "" {
		return "workspace.zip"
	}
	return SanitizeFilename(title) + ".zip"
}
