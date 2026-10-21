package export

import (
	"context"
	"encoding/json"
	"io"

	"my-gotion/internal/domain"
	"my-gotion/internal/ports"
)

// Renderer implements ports.Renderer on top of this package's functions. It
// holds no state: everything it needs arrives in the arguments.
type Renderer struct{}

// RenderPageMarkdown renders one page as Markdown.
func (Renderer) RenderPageMarkdown(doc domain.PageDoc, assetLink func(string) (string, bool)) (string, error) {
	return RenderPageMarkdown(doc, MarkdownOptions{AssetLink: assetLink})
}

// RenderHTMLDocument renders a set of pages as one standalone HTML document.
func (Renderer) RenderHTMLDocument(pages []domain.PageDoc, inlineAssets bool, assetsDir string, assetPath func(string) (string, bool)) (string, error) {
	return RenderHTMLDocument(pages, HTMLOptions{
		InlineAssets: inlineAssets,
		AssetsDir:    assetsDir,
		AssetPath:    assetPath,
	})
}

// CollectAssetRefs returns the content-addressed assets a set of pages uses.
func (Renderer) CollectAssetRefs(pages []domain.PageDoc) []string { return CollectAssetRefs(pages) }

// WriteMarkdownZip writes a Markdown mirror of the page tree to w.
func (Renderer) WriteMarkdownZip(w io.Writer, req ports.ZipRequest) error {
	return WriteMarkdownZip(w, ZipOptions{
		BaseDir:   req.BaseDir,
		Pages:     req.Pages,
		Databases: req.Databases,
		RootID:    req.RootID,
		Context:   req.Context,
		Progress:  req.Progress,
	})
}

// ConvertMarkdown turns a Markdown file into a page title and TipTap blocks.
func (Renderer) ConvertMarkdown(name string, data []byte) (string, json.RawMessage, error) {
	return ConvertMarkdown(name, data)
}

// CreateBackup writes a whole-workspace backup archive to w.
func (Renderer) CreateBackup(w io.Writer, req ports.BackupRequest) error {
	return CreateBackup(w, BackupOptions{BaseDir: req.BaseDir, Context: req.Context, Progress: req.Progress})
}

// RestoreWorkspace replaces the workspace data directories from an archive.
func (Renderer) RestoreWorkspace(ctx context.Context, req ports.RestoreRequest) error {
	return RestoreWorkspace(ctx, req.BaseDir, req.ZipPath, req.Progress)
}
