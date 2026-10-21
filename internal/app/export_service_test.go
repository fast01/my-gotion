package app

import (
	"archive/zip"
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"my-gotion/internal/domain"
	"my-gotion/internal/ports"
)

func waitTask(t *testing.T, svc *WorkspaceService, id string) ports.TaskProgress {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		for _, task := range svc.ListRecentTasks() {
			if task.ID != id {
				continue
			}
			if task.Status != ports.TaskRunning {
				return task
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("task %s did not finish", id)
	return ports.TaskProgress{}
}

func findPageByTitle(t *testing.T, svc *WorkspaceService, title string) domain.PageDoc {
	t.Helper()
	pages, err := svc.store.ListPages()
	if err != nil {
		t.Fatal(err)
	}
	for _, page := range pages {
		if page.Title == title {
			return page
		}
	}
	t.Fatalf("page %q not found", title)
	return domain.PageDoc{}
}

func TestStartExportPageMarkdownWithAsset(t *testing.T) {
	root := t.TempDir()
	svc := openWorkspace(t, root)

	page := mustPage(t, svc, "", "Export Me")
	assetURL, err := svc.UploadAsset("pic.png", base64.StdEncoding.EncodeToString([]byte("image-bytes")))
	if err != nil {
		t.Fatal(err)
	}
	blocks := json.RawMessage(`{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Hello"}]},{"type":"image","attrs":{"src":` + quoteJSON(assetURL) + `,"alt":"pic"}}]}`)
	if err := svc.SavePageContent(page, 1, blocks); err != nil {
		t.Fatal(err)
	}

	dest := filepath.Join(t.TempDir(), "out")
	id, err := svc.StartExport(ports.ExportOptions{Kind: ports.ExportKindPageMarkdown, PageID: page, DestDir: dest})
	if err != nil {
		t.Fatal(err)
	}
	task := waitTask(t, svc, id)
	if task.Status != ports.TaskCompleted {
		t.Fatalf("task = %+v", task)
	}
	if task.Percent != 100 || task.Kind != ports.ExportKindPageMarkdown {
		t.Fatalf("task progress = %+v", task)
	}
	if task.Dest == "" {
		t.Fatal("completed task must report its destination")
	}

	markdown, err := os.ReadFile(task.Dest)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(markdown), "id: "+page) || !strings.Contains(string(markdown), "Export Me") {
		t.Fatalf("frontmatter missing:\n%s", markdown)
	}
	assetNames, err := os.ReadDir(filepath.Join(dest, "assets"))
	if err != nil || len(assetNames) != 1 {
		t.Fatalf("asset was not copied: %v %v", assetNames, err)
	}
	if !strings.Contains(string(markdown), "./assets/"+assetNames[0].Name()) {
		t.Fatalf("asset link was not rewritten relative:\n%s", markdown)
	}

	recent := svc.ListRecentTasks()
	if len(recent) == 0 || recent[0].ID != id {
		t.Fatalf("recent tasks = %+v", recent)
	}
}

func quoteJSON(value string) string {
	encoded, _ := json.Marshal(value)
	return string(encoded)
}

func TestStartExportWorkspaceZip(t *testing.T) {
	svc := openWorkspace(t, t.TempDir())
	root := mustPage(t, svc, "", "Root")
	child := mustPage(t, svc, root, "Child")
	if err := svc.SavePageContent(child, 1, textDoc("nested body")); err != nil {
		t.Fatal(err)
	}

	dest := t.TempDir()
	id, err := svc.StartExport(ports.ExportOptions{Kind: ports.ExportKindWorkspaceZip, DestDir: dest})
	if err != nil {
		t.Fatal(err)
	}
	task := waitTask(t, svc, id)
	if task.Status != ports.TaskCompleted {
		t.Fatalf("task = %+v", task)
	}
	if !strings.HasSuffix(task.Dest, "workspace.zip") {
		t.Fatalf("dest = %s", task.Dest)
	}

	reader, err := zip.OpenReader(task.Dest)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	names := make(map[string]bool)
	for _, entry := range reader.File {
		names[entry.Name] = true
	}
	if !names["pages/Root.md"] || !names["pages/Root/Child.md"] {
		t.Fatalf("zip entries = %v", names)
	}
}

func TestImportMarkdownCreatesPagesWithFreshIDs(t *testing.T) {
	svc := openWorkspace(t, t.TempDir())
	parent := mustPage(t, svc, "", "Parent")

	docs, err := svc.ImportMarkdown(parent, []ports.MarkdownFile{
		{Name: "first.md", Content: "# First Import\n\nHello **world**\n\n- one\n- two"},
		{Name: "second.md", Content: "Just a paragraph."},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(docs) != 2 {
		t.Fatalf("imported %d docs", len(docs))
	}
	if docs[0].Title != "First Import" || docs[1].Title != "second" {
		t.Fatalf("titles = %q, %q", docs[0].Title, docs[1].Title)
	}
	if docs[0].ID == docs[1].ID {
		t.Fatal("imported pages must have fresh, distinct IDs")
	}
	if err := domain.ValidateID(docs[0].ID); err != nil {
		t.Fatalf("imported ID is not a UUID: %v", err)
	}
	if docs[0].ParentID != parent {
		t.Fatalf("parent = %q", docs[0].ParentID)
	}

	stored, err := svc.GetPage(docs[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(stored.Blocks), "Hello") || !strings.Contains(string(stored.Blocks), "bulletList") {
		t.Fatalf("imported blocks missing:\n%s", stored.Blocks)
	}

	children, err := svc.index.GetPageTree()
	if err != nil {
		t.Fatal(err)
	}
	if len(children) != 1 || len(children[0].Children) != 2 {
		t.Fatalf("imported pages are not in the tree: %+v", children)
	}

	if _, err := svc.ImportMarkdown(uuid.NewString(), []ports.MarkdownFile{{Name: "x.md", Content: "x"}}); err == nil {
		t.Fatal("import under a missing parent must fail")
	}
}

func TestStartBackupRejectsDestinationInsideDataRoot(t *testing.T) {
	root := t.TempDir()
	svc := openWorkspace(t, root)
	if _, err := svc.StartBackup(filepath.Join(root, "backups")); err == nil {
		t.Fatal("backup inside the data root must be rejected")
	}
	if _, err := svc.StartBackup(filepath.Join(root, "pages")); err == nil {
		t.Fatal("backup inside pages/ must be rejected")
	}
}

func TestBackupAndRestoreRoundTrip(t *testing.T) {
	root := t.TempDir()
	svc := openWorkspace(t, root)

	kept := mustPage(t, svc, "", "Kept")
	if err := svc.SavePageContent(kept, 1, textDoc("original")); err != nil {
		t.Fatal(err)
	}
	keptDoc, _ := svc.GetPage(kept)

	backupDir := t.TempDir()
	backupID, err := svc.StartBackup(backupDir)
	if err != nil {
		t.Fatal(err)
	}
	backupTask := waitTask(t, svc, backupID)
	if backupTask.Status != ports.TaskCompleted {
		t.Fatalf("backup task = %+v", backupTask)
	}

	extra := mustPage(t, svc, "", "Created After Backup")

	if err := svc.RestoreBackup(backupTask.Dest); err != nil {
		t.Fatalf("RestoreBackup failed: %v", err)
	}

	restored, err := svc.GetPage(kept)
	if err != nil {
		t.Fatalf("restored page missing: %v", err)
	}
	if restored.Title != keptDoc.Title || !strings.Contains(string(restored.Blocks), "original") {
		t.Fatalf("restored page = %+v", restored)
	}
	if _, err := svc.GetPage(extra); err == nil {
		t.Fatal("page created after the backup must disappear after restore")
	}
	tree, err := svc.GetPageTree()
	if err != nil {
		t.Fatal(err)
	}
	if len(tree) != 1 || tree[0].Title != "Kept" {
		t.Fatalf("index was not rebuilt: %+v", tree)
	}

	// A successful restore must release the sync pause and leave the engine usable.
	if err := svc.TriggerSync(); err != nil {
		t.Fatalf("sync engine unusable after restore: %v", err)
	}

	restoreTask := svc.ListRecentTasks()[0]
	if restoreTask.Kind != "restore" || restoreTask.Status != ports.TaskCompleted {
		t.Fatalf("restore task = %+v", restoreTask)
	}
}

func TestRestoreBackupRejectsTraversal(t *testing.T) {
	svc := openWorkspace(t, t.TempDir())
	mustPage(t, svc, "", "Survivor")

	archivePath := filepath.Join(t.TempDir(), "evil.zip")
	file, err := os.Create(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(file)
	entry, err := writer.Create("../escape.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := entry.Write([]byte("{}")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	if err := svc.RestoreBackup(archivePath); err == nil {
		t.Fatal("traversal archive must be rejected")
	}
	tree, err := svc.GetPageTree()
	if err != nil || len(tree) != 1 || tree[0].Title != "Survivor" {
		t.Fatalf("rejected restore must not touch data: %+v %v", tree, err)
	}
}

func TestRestoreBackupRejectsNonAbsolutePath(t *testing.T) {
	svc := openWorkspace(t, t.TempDir())
	if err := svc.RestoreBackup("relative.zip"); err == nil {
		t.Fatal("relative restore path must be rejected")
	}
}

func TestStartExportPageHTMLIncludesSubtreeAndInlinesAssets(t *testing.T) {
	svc := openWorkspace(t, t.TempDir())
	root := mustPage(t, svc, "", "HTML Root")
	child := mustPage(t, svc, root, "HTML Child")
	if err := svc.SavePageContent(child, 1, textDoc("child body")); err != nil {
		t.Fatal(err)
	}
	assetURL, err := svc.UploadAsset("pic.png", base64.StdEncoding.EncodeToString([]byte("image-bytes")))
	if err != nil {
		t.Fatal(err)
	}
	blocks := json.RawMessage(`{"type":"doc","content":[{"type":"paragraph","content":[{"type":"image","attrs":{"src":` + quoteJSON(assetURL) + `,"alt":"pic"}}]}]}`)
	if err := svc.SavePageContent(root, 1, blocks); err != nil {
		t.Fatal(err)
	}

	dest := t.TempDir()
	id, err := svc.StartExport(ports.ExportOptions{Kind: ports.ExportKindPageHTML, PageID: root, DestDir: dest, InlineAssets: true})
	if err != nil {
		t.Fatal(err)
	}
	task := waitTask(t, svc, id)
	if task.Status != ports.TaskCompleted {
		t.Fatalf("task = %+v", task)
	}
	htmlBytes, err := os.ReadFile(task.Dest)
	if err != nil {
		t.Fatal(err)
	}
	html := string(htmlBytes)
	if !strings.Contains(html, "HTML Root") || !strings.Contains(html, "HTML Child") {
		t.Fatalf("subtree pages missing from HTML:\n%s", html)
	}
	if !strings.Contains(html, "data:image/png;base64,") {
		t.Fatalf("asset was not inlined:\n%s", html)
	}
	if strings.Contains(html, "127.0.0.1") {
		t.Fatalf("inlined HTML still points at the loopback asset server")
	}
}

func TestCancelTaskStopsBackgroundWork(t *testing.T) {
	svc := openWorkspace(t, t.TempDir())
	started := make(chan struct{})
	id := svc.startTask("test", func(ctx context.Context, task *task) (string, error) {
		close(started)
		<-ctx.Done()
		return "", ctx.Err()
	})
	<-started
	svc.CancelTask(id)

	task := waitTask(t, svc, id)
	if task.Status != ports.TaskCancelled {
		t.Fatalf("task = %+v", task)
	}
	if task.Message != "Cancelled" {
		t.Fatalf("message = %q", task.Message)
	}
}

func TestExportExpandsSyncedBlocks(t *testing.T) {
	root := t.TempDir()
	svc := openWorkspace(t, root)

	canonical, err := svc.CreateSyncedBlock(json.RawMessage(`{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"shared text"}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	pageID := mustPage(t, svc, "", "With Synced")
	blocks := json.RawMessage(`{"type":"doc","content":[` +
		`{"type":"paragraph","content":[{"type":"text","text":"before"}]},` +
		`{"type":"syncedBlock","attrs":{"syncId":"` + canonical.ID + `"}},` +
		`{"type":"paragraph","content":[{"type":"text","text":"after"}]}]}`)
	if err := svc.SavePageContent(pageID, 2, blocks); err != nil {
		t.Fatal(err)
	}

	dest := t.TempDir()
	id, err := svc.StartExport(ports.ExportOptions{Kind: ports.ExportKindPageMarkdown, PageID: pageID, DestDir: dest})
	if err != nil {
		t.Fatal(err)
	}
	task := waitTask(t, svc, id)
	if task.Status != ports.TaskCompleted {
		t.Fatalf("export failed: %+v", task)
	}
	content, err := os.ReadFile(task.Dest)
	if err != nil {
		t.Fatal(err)
	}
	text := string(content)
	if !strings.Contains(text, "shared text") {
		t.Fatalf("synced content missing from export:\n%s", text)
	}
	if strings.Index(text, "before") > strings.Index(text, "shared text") || strings.Index(text, "shared text") > strings.Index(text, "after") {
		t.Fatalf("synced content was spliced out of order:\n%s", text)
	}

	missingID := mustPage(t, svc, "", "Missing Synced")
	_ = svc.SavePageContent(missingID, 2, json.RawMessage(`{"type":"doc","content":[{"type":"syncedBlock","attrs":{"syncId":"00000000-0000-4000-8000-000000000000"}}]}`))
	id, err = svc.StartExport(ports.ExportOptions{Kind: ports.ExportKindPageMarkdown, PageID: missingID, DestDir: dest})
	if err != nil {
		t.Fatal(err)
	}
	task = waitTask(t, svc, id)
	data, err := os.ReadFile(task.Dest)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "Synced block unavailable") {
		t.Fatalf("a missing synced block must leave a placeholder, got:\n%s", string(data))
	}
}
