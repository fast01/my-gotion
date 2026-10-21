package ports

import (
	"context"
	"encoding/json"
	"io"

	"my-gotion/internal/domain"
)

// ZipRequest describes a Markdown tree export.
type ZipRequest struct {
	// BaseDir is the workspace data root, used to read databases and assets.
	BaseDir string
	// Pages is every page of the workspace, including database records.
	Pages []domain.PageDoc
	// Databases is every database of the workspace.
	Databases []domain.DatabaseDoc
	// RootID selects one subtree; empty exports the whole workspace.
	RootID string
	// Context cancels the archive between entries. Nil means no cancellation.
	Context context.Context
	// Progress receives the number of finished entries and the total.
	Progress func(done, total int)
}

// BackupRequest describes a whole-workspace backup.
type BackupRequest struct {
	// BaseDir is the workspace data root.
	BaseDir string
	// Context cancels the archive between files. Nil means no cancellation.
	Context context.Context
	// Progress receives the number of finished files and the total.
	Progress func(done, total int)
}

// RestoreRequest describes a restore from a backup archive.
type RestoreRequest struct {
	// BaseDir is the workspace data root the archive replaces.
	BaseDir string
	// ZipPath is the absolute path of the backup archive.
	ZipPath string
	// Context cancels the restore between entries. Nil means no cancellation.
	Context context.Context
	// Progress receives the number of finished entries and the total.
	Progress func(done, total int)
}

// Renderer turns documents into Markdown, HTML and archives. It never reads
// the workspace by itself: every input arrives in the request.
type Renderer interface {
	RenderPageMarkdown(doc domain.PageDoc, assetLink func(string) (string, bool)) (string, error)
	RenderHTMLDocument(pages []domain.PageDoc, inlineAssets bool, assetsDir string, assetPath func(string) (string, bool)) (string, error)
	CollectAssetRefs(pages []domain.PageDoc) []string
	WriteMarkdownZip(w io.Writer, req ZipRequest) error
	ConvertMarkdown(name string, data []byte) (string, json.RawMessage, error)
	CreateBackup(w io.Writer, req BackupRequest) error
	RestoreWorkspace(ctx context.Context, req RestoreRequest) error
}
