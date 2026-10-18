package storage

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	gosync "sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/google/uuid"
	"my-gotion/internal/export"
	"my-gotion/internal/storage/fs"
)

// TaskProgressEvent is broadcast whenever an export, backup or restore task
// changes state.
var TaskProgressEvent = mygo.NewEvent[TaskProgress]("task_progress")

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

type exportTask struct {
	mu       gosync.Mutex
	progress TaskProgress
	cancel   context.CancelFunc
}

func (t *exportTask) report(percent int, message string) {
	if percent < 0 {
		percent = 0
	}
	if percent > 100 {
		percent = 100
	}
	t.mu.Lock()
	if t.progress.Status != TaskRunning {
		t.mu.Unlock()
		return
	}
	t.progress.Percent = percent
	if message != "" {
		t.progress.Message = message
	}
	snapshot := t.progress
	t.mu.Unlock()
	_ = TaskProgressEvent.Broadcast(snapshot)
}

func (t *exportTask) complete(dest string) {
	t.mu.Lock()
	t.progress.Status = TaskCompleted
	t.progress.Percent = 100
	t.progress.Dest = dest
	t.progress.Message = "Completed"
	t.progress.FinishedAt = time.Now().UnixMilli()
	snapshot := t.progress
	t.mu.Unlock()
	_ = TaskProgressEvent.Broadcast(snapshot)
}

func (t *exportTask) fail(err error) {
	t.mu.Lock()
	if errors.Is(err, context.Canceled) {
		t.progress.Status = TaskCancelled
		t.progress.Message = "Cancelled"
	} else {
		t.progress.Status = TaskFailed
		t.progress.Message = err.Error()
		t.progress.Error = err.Error()
	}
	t.progress.FinishedAt = time.Now().UnixMilli()
	snapshot := t.progress
	t.mu.Unlock()
	_ = TaskProgressEvent.Broadcast(snapshot)
}

func (t *exportTask) snapshot() TaskProgress {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.progress
}

type taskRegistry struct {
	mu    gosync.Mutex
	order []string
	tasks map[string]*exportTask
}

func newTaskRegistry() *taskRegistry {
	return &taskRegistry{tasks: make(map[string]*exportTask)}
}

func (r *taskRegistry) add(task *exportTask) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.order = append(r.order, task.progress.ID)
	r.tasks[task.progress.ID] = task
	r.pruneLocked()
}

// pruneLocked keeps the registry bounded: once it holds more than 64 tasks,
// finished ones are dropped oldest first.
func (r *taskRegistry) pruneLocked() {
	if len(r.order) <= 64 {
		return
	}
	kept := r.order[:0]
	for _, id := range r.order {
		task, ok := r.tasks[id]
		if !ok {
			continue
		}
		if len(r.order)-len(kept) > 64 && task.snapshot().Status != TaskRunning {
			delete(r.tasks, id)
			continue
		}
		kept = append(kept, id)
	}
	r.order = kept
}

func (r *taskRegistry) get(id string) *exportTask {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.tasks[id]
}

func (r *taskRegistry) recent(limit int) []TaskProgress {
	r.mu.Lock()
	defer r.mu.Unlock()
	if limit <= 0 || limit > len(r.order) {
		limit = len(r.order)
	}
	result := make([]TaskProgress, 0, limit)
	for index := len(r.order) - 1; index >= 0 && len(result) < limit; index-- {
		if task, ok := r.tasks[r.order[index]]; ok {
			result = append(result, task.snapshot())
		}
	}
	return result
}

func (r *taskRegistry) cancelAll() {
	r.mu.Lock()
	tasks := make([]*exportTask, 0, len(r.tasks))
	for _, task := range r.tasks {
		tasks = append(tasks, task)
	}
	r.mu.Unlock()
	for _, task := range tasks {
		task.cancel()
	}
}

func (s *WorkspaceService) startTask(kind string, run func(ctx context.Context, task *exportTask) (string, error)) string {
	ctx, cancel := context.WithCancel(context.Background())
	task := &exportTask{
		progress: TaskProgress{
			ID:        uuid.NewString(),
			Kind:      kind,
			Status:    TaskRunning,
			StartedAt: time.Now().UnixMilli(),
			Message:   "Starting",
		},
		cancel: cancel,
	}
	s.tasks.add(task)
	_ = TaskProgressEvent.Broadcast(task.snapshot())

	s.taskWG.Add(1)
	go func() {
		defer s.taskWG.Done()
		defer cancel()
		dest, err := run(ctx, task)
		if err != nil {
			task.fail(err)
			return
		}
		task.complete(dest)
	}()
	return task.snapshot().ID
}

// StartExport starts a Markdown, HTML or ZIP export in the background and
// returns the task ID. Progress arrives through the task_progress event.
func (s *WorkspaceService) StartExport(opts ExportOptions) (string, error) {
	switch opts.Kind {
	case ExportKindPageMarkdown, ExportKindPageHTML, ExportKindSubtreeZip:
		if opts.PageID == "" {
			return "", fmt.Errorf("a page must be selected for %s", opts.Kind)
		}
	case ExportKindWorkspaceZip:
	default:
		return "", fmt.Errorf("unknown export kind %q", opts.Kind)
	}

	dest, err := prepareDestination(opts.DestDir)
	if err != nil {
		return "", err
	}
	return s.startTask(opts.Kind, func(ctx context.Context, task *exportTask) (string, error) {
		return s.runExport(ctx, opts, dest, task)
	}), nil
}

// StartBackup writes a whole-workspace backup in the background. The
// destination directory must be outside the synced data root.
func (s *WorkspaceService) StartBackup(destDir string) (string, error) {
	dir, err := prepareBackupDestination(s.baseDir, destDir)
	if err != nil {
		return "", err
	}
	return s.startTask("backup", func(ctx context.Context, task *exportTask) (string, error) {
		return s.runBackup(ctx, dir, task)
	}), nil
}

// StartRestore replaces the workspace from a backup archive in the
// background. Sync is paused, the index rebuilt, and the tree refreshed before
// the task completes.
func (s *WorkspaceService) StartRestore(zipPath string) (string, error) {
	if err := validateBackupPath(zipPath); err != nil {
		return "", err
	}
	return s.startTask("restore", func(ctx context.Context, task *exportTask) (string, error) {
		if err := s.runRestore(ctx, zipPath, task); err != nil {
			return "", err
		}
		return zipPath, nil
	}), nil
}

// RestoreBackup restores a backup synchronously. The UI uses StartRestore so
// the window stays responsive; this entry point is for scripted restores and
// tests. Progress is broadcast the same way.
func (s *WorkspaceService) RestoreBackup(zipPath string) error {
	if err := validateBackupPath(zipPath); err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	task := &exportTask{
		progress: TaskProgress{
			ID:        uuid.NewString(),
			Kind:      "restore",
			Status:    TaskRunning,
			StartedAt: time.Now().UnixMilli(),
			Message:   "Starting",
		},
		cancel: cancel,
	}
	s.tasks.add(task)
	_ = TaskProgressEvent.Broadcast(task.snapshot())

	s.taskWG.Add(1)
	defer s.taskWG.Done()
	if err := s.runRestore(ctx, zipPath, task); err != nil {
		task.fail(err)
		return err
	}
	task.complete(zipPath)
	return nil
}

// ImportMarkdown creates one new page per Markdown file under parentID (or at
// the workspace root when parentID is empty). Every page and block gets fresh
// IDs; the frontmatter of an exported page is ignored.
func (s *WorkspaceService) ImportMarkdown(parentID string, files []MarkdownFile) ([]fs.PageDoc, error) {
	if len(files) == 0 {
		return []fs.PageDoc{}, nil
	}

	type parsedFile struct {
		title  string
		blocks []byte
	}
	parsed := make([]parsedFile, 0, len(files))
	for _, file := range files {
		title, blocks, err := export.ConvertMarkdown(file.Name, []byte(file.Content))
		if err != nil {
			return nil, fmt.Errorf("failed to import %q: %w", file.Name, err)
		}
		parsed = append(parsed, parsedFile{title: title, blocks: blocks})
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if parentID != "" && !s.isLiveChain(parentID) {
		return nil, fmt.Errorf("parent page %s does not exist or is in the trash", parentID)
	}

	now := time.Now().UnixMilli()
	docs := make([]fs.PageDoc, 0, len(parsed))
	created := make([]fs.PageDoc, 0, len(parsed))
	for index, item := range parsed {
		doc := fs.PageDoc{
			ID:        uuid.NewString(),
			ParentID:  parentID,
			Title:     item.title,
			Blocks:    item.blocks,
			SortOrder: float64(now) + float64(index),
			CreatedAt: now,
			UpdatedAt: now,
		}
		if err := s.store.SavePage(doc); err != nil {
			s.rollbackImported(created)
			return nil, fmt.Errorf("failed to save imported page %q: %w", doc.Title, err)
		}
		created = append(created, doc)
		if err := s.indexPage(doc); err != nil {
			s.rollbackImported(created)
			return nil, fmt.Errorf("failed to index imported page %q: %w", doc.Title, err)
		}
		docs = append(docs, doc)
	}

	s.touch()
	_ = TreeUpdated.Broadcast(true)
	return docs, nil
}

// rollbackImported removes the files this call already wrote. The index is
// repaired by the next rebuild, so only the files need undoing.
func (s *WorkspaceService) rollbackImported(created []fs.PageDoc) {
	for _, doc := range created {
		_ = s.store.DeletePage(doc.ID)
	}
	_, _ = s.rebuildIndex()
}

// ListRecentTasks returns the most recent tasks, newest first.
func (s *WorkspaceService) ListRecentTasks() []TaskProgress {
	return s.tasks.recent(50)
}

// CancelTask asks a running task to stop at the next safe point.
func (s *WorkspaceService) CancelTask(id string) {
	task := s.tasks.get(id)
	if task == nil {
		return
	}
	snapshot := task.snapshot()
	if snapshot.Status != TaskRunning {
		return
	}
	task.cancel()
	task.report(snapshot.Percent, "Cancelling...")
}

func (s *WorkspaceService) runExport(ctx context.Context, opts ExportOptions, dest string, task *exportTask) (string, error) {
	s.ioMu.RLock()
	defer s.ioMu.RUnlock()

	task.report(2, "Loading workspace")
	pages, err := s.store.ListPages()
	if err != nil {
		return "", fmt.Errorf("failed to list pages: %w", err)
	}
	// Synced blocks reference content stored elsewhere; exports must contain
	// the text, not an empty placeholder.
	pages = s.inlineSyncedBlocks(pages)

	switch opts.Kind {
	case ExportKindPageMarkdown:
		doc, err := findExportPage(pages, opts.PageID)
		if err != nil {
			return "", err
		}
		task.report(20, "Rendering Markdown")
		if err := ctx.Err(); err != nil {
			return "", err
		}
		copied, err := s.copyAssets(ctx, dest, export.CollectAssetRefs([]fs.PageDoc{doc}))
		if err != nil {
			return "", err
		}
		markdown, err := export.RenderPageMarkdown(doc, export.MarkdownOptions{
			AssetLink: func(name string) (string, bool) {
				if !copied[name] {
					return "", false
				}
				return "./assets/" + name, true
			},
		})
		if err != nil {
			return "", err
		}
		path := filepath.Join(dest, export.SanitizeFilename(doc.Title)+".md")
		if err := writeFileAtomic(path, []byte(markdown)); err != nil {
			return "", err
		}
		task.report(95, "Writing file")
		return path, nil

	case ExportKindPageHTML:
		doc, err := findExportPage(pages, opts.PageID)
		if err != nil {
			return "", err
		}
		docs := []fs.PageDoc{doc}
		if doc.DatabaseID == "" {
			tree, err := export.BuildPageTree(pages, doc.ID)
			if err != nil {
				return "", err
			}
			docs = flattenTreeDocs(tree)
		}
		task.report(30, "Rendering HTML")

		var assetPath func(string) (string, bool)
		if !opts.InlineAssets {
			referenced := export.CollectAssetRefs(docs)
			copied, err := s.copyAssets(ctx, dest, referenced)
			if err != nil {
				return "", err
			}
			assetPath = func(name string) (string, bool) {
				if !copied[name] {
					return "", false
				}
				return "assets/" + name, true
			}
		}
		html, err := export.RenderHTMLDocument(docs, export.HTMLOptions{
			InlineAssets: opts.InlineAssets,
			AssetsDir:    s.assetStore.AssetsDir(),
			AssetPath:    assetPath,
		})
		if err != nil {
			return "", err
		}
		path := filepath.Join(dest, export.SanitizeFilename(doc.Title)+".html")
		if err := writeFileAtomic(path, []byte(html)); err != nil {
			return "", err
		}
		task.report(95, "Writing file")
		return path, nil

	case ExportKindSubtreeZip, ExportKindWorkspaceZip:
		databases, err := s.dbStore.ListDatabases()
		if err != nil {
			return "", fmt.Errorf("failed to list databases: %w", err)
		}
		rootID := ""
		archiveName := "workspace.zip"
		if opts.Kind == ExportKindSubtreeZip {
			rootID = opts.PageID
			doc, err := findExportPage(pages, rootID)
			if err != nil {
				return "", err
			}
			archiveName = export.MarkdownZipName(doc.Title)
		}

		task.report(5, "Building archive")
		temp, err := os.CreateTemp(dest, ".export-*.zip")
		if err != nil {
			return "", fmt.Errorf("failed to create export archive: %w", err)
		}
		tempPath := temp.Name()
		renamed := false
		defer func() {
			_ = temp.Close()
			if !renamed {
				_ = os.Remove(tempPath)
			}
		}()

		progress := progressMapper(func(percent int, message string) { task.report(percent, message) }, 5, 95, "Writing archive")
		if err := export.WriteMarkdownZip(temp, export.ZipOptions{
			BaseDir:   s.baseDir,
			Pages:     pages,
			Databases: databases,
			RootID:    rootID,
			Context:   ctx,
			Progress:  progress,
		}); err != nil {
			return "", err
		}
		if err := temp.Close(); err != nil {
			return "", fmt.Errorf("failed to finish export archive: %w", err)
		}
		finalPath := filepath.Join(dest, archiveName)
		if err := os.Rename(tempPath, finalPath); err != nil {
			return "", fmt.Errorf("failed to move export archive into place: %w", err)
		}
		renamed = true
		return finalPath, nil
	}
	return "", fmt.Errorf("unknown export kind %q", opts.Kind)
}

func (s *WorkspaceService) runBackup(ctx context.Context, destDir string, task *exportTask) (string, error) {
	s.ioMu.RLock()
	defer s.ioMu.RUnlock()

	task.report(2, "Creating backup")
	temp, err := os.CreateTemp(destDir, ".workspace-backup-*.zip")
	if err != nil {
		return "", fmt.Errorf("failed to create backup archive: %w", err)
	}
	tempPath := temp.Name()
	renamed := false
	defer func() {
		_ = temp.Close()
		if !renamed {
			_ = os.Remove(tempPath)
		}
	}()

	progress := progressMapper(func(percent int, message string) { task.report(percent, message) }, 5, 95, "Backing up")
	if err := export.CreateBackup(temp, export.BackupOptions{
		BaseDir:  s.baseDir,
		Context:  ctx,
		Progress: progress,
	}); err != nil {
		return "", err
	}
	if err := temp.Close(); err != nil {
		return "", fmt.Errorf("failed to finish backup archive: %w", err)
	}
	name := "workspace-backup-" + time.Now().Format("20060102-150405") + ".zip"
	finalPath := filepath.Join(destDir, name)
	if err := os.Rename(tempPath, finalPath); err != nil {
		return "", fmt.Errorf("failed to move backup archive into place: %w", err)
	}
	renamed = true
	return finalPath, nil
}

func (s *WorkspaceService) runRestore(ctx context.Context, zipPath string, task *exportTask) error {
	s.ioMu.Lock()
	defer s.ioMu.Unlock()

	s.syncEngine.Pause()
	defer func() {
		s.syncEngine.Resume()
		s.touch()
	}()

	s.mu.Lock()
	defer s.mu.Unlock()

	task.report(2, "Validating backup")
	progress := progressMapper(func(percent int, message string) { task.report(percent, message) }, 5, 85, "Restoring")
	if err := export.RestoreWorkspace(ctx, s.baseDir, zipPath, progress); err != nil {
		return err
	}

	task.report(88, "Rebuilding index")
	databaseIDs, err := s.rebuildIndex()
	if err != nil {
		return fmt.Errorf("failed to rebuild index after restore: %w", err)
	}
	_ = TreeUpdated.Broadcast(true)
	for _, id := range databaseIDs {
		_ = DatabaseUpdated.Broadcast(id)
	}
	task.report(100, "Restore complete")
	return nil
}

func findExportPage(pages []fs.PageDoc, id string) (fs.PageDoc, error) {
	for _, page := range pages {
		if page.ID != id {
			continue
		}
		if page.TrashedAt != 0 {
			return fs.PageDoc{}, fmt.Errorf("page %s is in the trash", id)
		}
		return page, nil
	}
	return fs.PageDoc{}, fmt.Errorf("page %s not found", id)
}

func flattenTreeDocs(nodes []*export.TreeNode) []fs.PageDoc {
	var docs []fs.PageDoc
	var walk func([]*export.TreeNode)
	walk = func(nodes []*export.TreeNode) {
		for _, node := range nodes {
			docs = append(docs, node.Doc)
			walk(node.Children)
		}
	}
	walk(nodes)
	return docs
}

func prepareDestination(requested string) (string, error) {
	if requested == "" {
		root, err := defaultDownloadRoot()
		if err != nil {
			return "", err
		}
		return newTaskDirectory(root)
	}
	if !filepath.IsAbs(requested) {
		return "", fmt.Errorf("destination path must be absolute: %s", requested)
	}
	dest := filepath.Clean(requested)
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return "", fmt.Errorf("failed to create destination directory: %w", err)
	}
	return dest, nil
}

// prepareBackupDestination rejects a destination inside the data root before
// creating it, so a refused backup leaves no empty synced directory behind.
func prepareBackupDestination(baseDir, requested string) (string, error) {
	if requested == "" {
		return prepareDestination("")
	}
	if !filepath.IsAbs(requested) {
		return "", fmt.Errorf("destination path must be absolute: %s", requested)
	}
	dest := filepath.Clean(requested)
	if err := ensureOutsideDataRoot(baseDir, dest); err != nil {
		return "", err
	}
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return "", fmt.Errorf("failed to create destination directory: %w", err)
	}
	return dest, nil
}

func defaultDownloadRoot() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("failed to find the home directory: %w", err)
	}
	return filepath.Join(home, "Downloads", "MyGotion"), nil
}

func newTaskDirectory(root string) (string, error) {
	if err := os.MkdirAll(root, 0o755); err != nil {
		return "", fmt.Errorf("failed to create export directory: %w", err)
	}
	base := time.Now().Format("20060102-150405")
	for index := 0; ; index++ {
		name := base
		if index > 0 {
			name = fmt.Sprintf("%s-%d", base, index)
		}
		path := filepath.Join(root, name)
		err := os.Mkdir(path, 0o755)
		if err == nil {
			return path, nil
		}
		if !os.IsExist(err) {
			return "", fmt.Errorf("failed to create export directory: %w", err)
		}
	}
}

func ensureOutsideDataRoot(baseDir, target string) error {
	// Resolve symlinks: a destination that lives outside the data root but is
	// linked into it would still sync.
	resolvedBase := resolveWithExistingAncestors(baseDir)
	resolvedTarget := resolveWithExistingAncestors(target)
	rel, err := filepath.Rel(resolvedBase, resolvedTarget)
	if err != nil {
		return nil
	}
	if rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))) {
		return fmt.Errorf("backup destination %q must be outside the workspace data directory %q", target, baseDir)
	}
	return nil
}

// resolveWithExistingAncestors resolves the symlinks of the deepest existing
// ancestor and appends the not-yet-existing remainder. The destination often
// does not exist when it is validated.
func resolveWithExistingAncestors(target string) string {
	current := filepath.Clean(target)
	remainder := ""
	for {
		if resolved, err := filepath.EvalSymlinks(current); err == nil {
			if remainder == "" {
				return resolved
			}
			return filepath.Join(resolved, remainder)
		}
		parent := filepath.Dir(current)
		if parent == current {
			return filepath.Clean(target)
		}
		remainder = filepath.Join(filepath.Base(current), remainder)
		current = parent
	}
}

func validateBackupPath(zipPath string) error {
	if !filepath.IsAbs(zipPath) {
		return fmt.Errorf("backup path must be absolute: %s", zipPath)
	}
	info, err := os.Stat(zipPath)
	if err != nil {
		return fmt.Errorf("failed to read backup archive: %w", err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("backup path is not a file: %s", zipPath)
	}
	return nil
}

func (s *WorkspaceService) copyAssets(ctx context.Context, dest string, names []string) (map[string]bool, error) {
	copied := make(map[string]bool, len(names))
	if len(names) == 0 {
		return copied, nil
	}
	assetsDir := filepath.Join(dest, "assets")
	if err := os.MkdirAll(assetsDir, 0o755); err != nil {
		return nil, fmt.Errorf("failed to create assets directory: %w", err)
	}
	for _, name := range names {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		source := filepath.Join(s.assetStore.AssetsDir(), name)
		info, err := os.Stat(source)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		if err := copyFile(source, filepath.Join(assetsDir, name)); err != nil {
			return nil, fmt.Errorf("failed to copy asset %s: %w", name, err)
		}
		copied[name] = true
	}
	return copied, nil
}

func copyFile(source, target string) error {
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()

	output, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := output.ReadFrom(input); err != nil {
		output.Close()
		return err
	}
	return output.Close()
}

func writeFileAtomic(path string, data []byte) error {
	temp, err := os.CreateTemp(filepath.Dir(path), ".export-*")
	if err != nil {
		return fmt.Errorf("failed to create export file: %w", err)
	}
	tempName := temp.Name()
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		os.Remove(temp.Name())
		return fmt.Errorf("failed to write export file: %w", err)
	}
	if err := temp.Chmod(0o644); err != nil {
		temp.Close()
		os.Remove(temp.Name())
		return fmt.Errorf("failed to set export file permissions: %w", err)
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		os.Remove(temp.Name())
		return fmt.Errorf("failed to sync export file: %w", err)
	}
	if err := temp.Close(); err != nil {
		os.Remove(tempName)
		return fmt.Errorf("failed to close export file: %w", err)
	}
	if err := os.Rename(tempName, path); err != nil {
		os.Remove(tempName)
		return fmt.Errorf("failed to move export file into place: %w", err)
	}
	return nil
}

func progressMapper(report func(percent int, message string), from, to int, verb string) func(done, total int) {
	return func(done, total int) {
		if total <= 0 {
			report(from, verb)
			return
		}
		percent := from + done*(to-from)/total
		report(percent, fmt.Sprintf("%s (%d/%d)", verb, done, total))
	}
}
