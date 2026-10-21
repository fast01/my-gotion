package ports

// Export kinds accepted by StartExport.
const (
	ExportKindPageMarkdown = "page-markdown"
	ExportKindPageHTML     = "page-html"
	ExportKindSubtreeZip   = "subtree-zip"
	ExportKindWorkspaceZip = "workspace-zip"
)

// Task statuses reported in TaskProgress.
const (
	TaskRunning   = "running"
	TaskCompleted = "completed"
	TaskFailed    = "failed"
	TaskCancelled = "cancelled"
)

// ExportOptions selects what to export and where.
type ExportOptions struct {
	// Kind is one of page-markdown, page-html, subtree-zip, workspace-zip.
	Kind string `json:"kind"`
	// PageID is the exported page (and, for page-html and subtree-zip, its
	// subtree). It is ignored for workspace-zip.
	PageID string `json:"pageId"`
	// DestDir is an absolute destination directory. Empty picks a timestamped
	// folder under the user's Downloads/MyGotion.
	DestDir string `json:"destDir"`
	// InlineAssets embeds images as data URIs in the standalone HTML export.
	InlineAssets bool `json:"inlineAssets"`
}

// TaskProgress is the payload of the task_progress event and the record kept
// by ListRecentTasks.
type TaskProgress struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	Status     string `json:"status"`
	Percent    int    `json:"percent"`
	Message    string `json:"message"`
	Dest       string `json:"dest,omitempty"`
	Error      string `json:"error,omitempty"`
	StartedAt  int64  `json:"startedAt"`
	FinishedAt int64  `json:"finishedAt,omitempty"`
}

// MarkdownFile is one Markdown document read by the frontend and imported as a
// new page.
type MarkdownFile struct {
	Name    string `json:"name"`
	Content string `json:"content"`
}
