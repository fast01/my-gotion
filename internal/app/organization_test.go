package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"my-gotion/internal/adapters/sqlite"
	"my-gotion/internal/adapters/workspaceregistry"
	"my-gotion/internal/domain"
	"my-gotion/internal/ports"
)

// TestMain points the workspace registry and new workspace directories at a
// throwaway home, so the suite never reads or writes the developer's config.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "mygotion-test-home-*")
	if err != nil {
		panic(err)
	}
	os.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))
	os.Setenv("XDG_DATA_HOME", filepath.Join(dir, "data"))
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

func treeIDs(nodes []domain.PageNode) []string {
	ids := make([]string, 0, len(nodes))
	var walk func([]domain.PageNode)
	walk = func(nodes []domain.PageNode) {
		for _, node := range nodes {
			ids = append(ids, node.ID)
			for _, child := range node.Children {
				walk([]domain.PageNode{*child})
			}
		}
	}
	walk(nodes)
	return ids
}

func hasID(ids []string, id string) bool {
	for _, candidate := range ids {
		if candidate == id {
			return true
		}
	}
	return false
}

func TestStarredAndTemplateFlags(t *testing.T) {
	root := t.TempDir()
	svc := openWorkspace(t, root)

	if version, err := svc.index.UserVersion(); err != nil || version != sqlite.SchemaVersion {
		t.Fatalf("user_version = %d, %v; want %d", version, err, sqlite.SchemaVersion)
	}

	page, err := svc.CreatePage("", "Notes")
	if err != nil {
		t.Fatal(err)
	}
	child, err := svc.CreatePage(page.ID, "Child")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.SavePageContent(child.ID, 1, textDoc("template secret")); err != nil {
		t.Fatal(err)
	}

	starred, err := svc.SetPageStarred(child.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	if !starred.Starred {
		t.Error("SetPageStarred returned an unstarred page")
	}

	// The flag is persisted in the page file, not only in the projection.
	raw, err := os.ReadFile(filepath.Join(root, "pages", child.ID+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var onDisk domain.PageDoc
	if err := json.Unmarshal(raw, &onDisk); err != nil {
		t.Fatal(err)
	}
	if !onDisk.Starred {
		t.Error("starred flag missing from the page file")
	}

	pinned, err := svc.ListStarredPages()
	if err != nil {
		t.Fatal(err)
	}
	if len(pinned) != 1 || pinned[0].ID != child.ID {
		t.Fatalf("ListStarredPages = %+v, want only %s", pinned, child.ID)
	}

	tmpl, err := svc.SaveAsTemplate(page.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !tmpl.IsTemplate {
		t.Error("template root is not marked as a template")
	}
	if tmpl.Title != "Notes (template)" {
		t.Errorf("template title = %q, want %q", tmpl.Title, "Notes (template)")
	}
	if tmpl.ParentID != "" {
		t.Errorf("template root parent = %q, want top level", tmpl.ParentID)
	}
	if tmpl.Starred {
		t.Error("template root inherited the starred flag")
	}

	// Every page of the template subtree is marked, so none of them can leak
	// into the tree as an orphan.
	copiedIDs, err := svc.index.DescendantIDs(tmpl.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(copiedIDs) != 2 {
		t.Fatalf("template subtree has %d pages, want 2", len(copiedIDs))
	}
	for _, id := range copiedIDs {
		doc, err := svc.GetPage(id)
		if err != nil {
			t.Fatal(err)
		}
		if !doc.IsTemplate {
			t.Errorf("template page %s is not marked", id)
		}
	}

	tree := mustTree(t, svc)
	if hasID(treeIDs(tree), tmpl.ID) || hasID(treeIDs(tree), copiedIDs[1]) {
		t.Error("template pages leaked into the page tree")
	}

	// Search still finds the original page but never its template copies.
	results, err := svc.SearchPages("secret")
	if err != nil {
		t.Fatal(err)
	}
	for _, result := range results {
		for _, id := range copiedIDs {
			if result.ID == id {
				t.Errorf("template page %s leaked into search", id)
			}
		}
	}

	templates, err := svc.ListTemplates()
	if err != nil {
		t.Fatal(err)
	}
	if len(templates) != 1 || templates[0].ID != tmpl.ID {
		t.Fatalf("ListTemplates = %+v, want only %s", templates, tmpl.ID)
	}

	// Templates never appear in the favorites section.
	pinned, err = svc.ListStarredPages()
	if err != nil {
		t.Fatal(err)
	}
	for _, node := range pinned {
		if node.IsTemplate {
			t.Errorf("template %s appears in favorites", node.ID)
		}
	}
}

func TestTemplateCopyRemapsLinksAndIDs(t *testing.T) {
	root := t.TempDir()
	svc := openWorkspace(t, root)

	external, err := svc.CreatePage("", "External")
	if err != nil {
		t.Fatal(err)
	}
	project, err := svc.CreatePage("", "Project")
	if err != nil {
		t.Fatal(err)
	}
	child, err := svc.CreatePage(project.ID, "Child")
	if err != nil {
		t.Fatal(err)
	}

	// Project links to its child and to a page outside the subtree; the child
	// links back to Project. A synced block carries a syncId that must survive.
	synced := json.RawMessage(`{"type":"doc","content":[` +
		`{"type":"syncedBlock","attrs":{"syncId":"shared-1"}},` +
		`{"type":"paragraph","content":[{"type":"text","text":"See "}` +
		`,{"type":"pageLink","attrs":{"id":"` + child.ID + `","title":"Child"}}` +
		`,{"type":"pageLink","attrs":{"id":"` + external.ID + `","title":"External"}}]}]}`)
	if err := svc.SavePageContent(project.ID, 1, synced); err != nil {
		t.Fatal(err)
	}
	if err := svc.SavePageContent(child.ID, 1, linkDoc("Back", project.ID)); err != nil {
		t.Fatal(err)
	}

	tmpl, err := svc.SaveAsTemplate(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	copiedIDs, err := svc.index.DescendantIDs(tmpl.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(copiedIDs) != 2 {
		t.Fatalf("copied subtree has %d pages, want 2", len(copiedIDs))
	}
	var copiedChild domain.PageDoc
	for _, id := range copiedIDs {
		if id == tmpl.ID {
			continue
		}
		copiedChild, err = svc.GetPage(id)
		if err != nil {
			t.Fatal(err)
		}
	}
	if copiedChild.ID == child.ID || tmpl.ID == project.ID {
		t.Fatal("template copy reused an original page ID")
	}
	if copiedChild.ParentID != tmpl.ID {
		t.Errorf("copied child parent = %s, want %s", copiedChild.ParentID, tmpl.ID)
	}

	// Internal links point at the copies; the external link is gone but its
	// label text remains.
	_, links := domain.ExtractContent(tmpl.Blocks)
	if len(links) != 1 || links[0].TargetID != copiedChild.ID {
		t.Fatalf("template links = %+v, want only copied child %s", links, copiedChild.ID)
	}
	if bytes.Contains(tmpl.Blocks, []byte(external.ID)) {
		t.Error("template still references a page outside its subtree")
	}
	if text, _ := domain.ExtractContent(tmpl.Blocks); !strings.Contains(text, "External") {
		t.Error("dropped external link lost its label text")
	}
	if !bytes.Contains(tmpl.Blocks, []byte("shared-1")) {
		t.Error("syncedBlock syncId was not preserved")
	}

	_, childLinks := domain.ExtractContent(copiedChild.Blocks)
	if len(childLinks) != 1 || childLinks[0].TargetID != tmpl.ID {
		t.Fatalf("copied child links = %+v, want back to %s", childLinks, tmpl.ID)
	}

	// The source keeps its original links.
	original, err := svc.GetPage(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, originalLinks := domain.ExtractContent(original.Blocks); len(originalLinks) != 2 {
		t.Errorf("original page links changed: %+v", originalLinks)
	}

	// Instantiating the template gives another fresh generation of IDs.
	created, err := svc.CreateFromTemplate(tmpl.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if created.IsTemplate {
		t.Error("page created from a template is marked as a template")
	}
	if created.Title != "Project" {
		t.Errorf("created title = %q, want %q", created.Title, "Project")
	}
	if created.ID == tmpl.ID {
		t.Error("created page reused the template ID")
	}
	createdIDs, err := svc.index.DescendantIDs(created.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(createdIDs) != 2 {
		t.Fatalf("created subtree has %d pages, want 2", len(createdIDs))
	}
	var createdChild domain.PageDoc
	for _, id := range createdIDs {
		if id == created.ID {
			continue
		}
		createdChild, err = svc.GetPage(id)
		if err != nil {
			t.Fatal(err)
		}
	}
	if createdChild.ID == copiedChild.ID {
		t.Error("instantiated page reused a template page ID")
	}
	if createdChild.ParentID != created.ID {
		t.Errorf("created child parent = %s, want %s", createdChild.ParentID, created.ID)
	}
	_, createdLinks := domain.ExtractContent(created.Blocks)
	if len(createdLinks) != 1 || createdLinks[0].TargetID != createdChild.ID {
		t.Fatalf("created links = %+v, want only created child %s", createdLinks, createdChild.ID)
	}
	if bytes.Contains(created.Blocks, []byte(external.ID)) {
		t.Error("instantiated page still references a page outside the template")
	}

	tree := mustTree(t, svc)
	if !hasID(treeIDs(tree), created.ID) {
		t.Error("page created from a template is missing from the tree")
	}
	if hasID(treeIDs(tree), tmpl.ID) {
		t.Error("template leaked into the tree after instantiation")
	}
}

func TestRecentPagesAreLocalOnly(t *testing.T) {
	root := t.TempDir()
	svc := openWorkspace(t, root)

	page, err := svc.CreatePage("", "First")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "pages", page.ID+".json")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	if err := svc.RecordPageAccess(page.ID); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Error("recording access rewrote the page file")
	}

	recent, err := svc.ListRecentPages(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(recent) != 1 || recent[0].ID != page.ID {
		t.Fatalf("ListRecentPages = %+v, want only %s", recent, page.ID)
	}
	if recent[0].AccessedAt == 0 {
		t.Error("recent entry has no access time")
	}

	time.Sleep(2 * time.Millisecond)
	second, err := svc.CreatePage("", "Second")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.RecordPageAccess(second.ID); err != nil {
		t.Fatal(err)
	}
	recent, err = svc.ListRecentPages(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(recent) != 2 || recent[0].ID != second.ID {
		t.Fatalf("recent order = %+v, want %s first", recent, second.ID)
	}

	// Trashed pages and templates stay out of the history.
	if err := svc.DeletePage(second.ID); err != nil {
		t.Fatal(err)
	}
	recent, err = svc.ListRecentPages(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(recent) != 1 || recent[0].ID != page.ID {
		t.Fatalf("recent after trash = %+v, want only %s", recent, page.ID)
	}

	tmpl, err := svc.SaveAsTemplate(page.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.RecordPageAccess(tmpl.ID); err != nil {
		t.Fatal(err)
	}
	recent, err = svc.ListRecentPages(10)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range recent {
		if strings.HasSuffix(entry.Title, "(template)") {
			t.Errorf("template %s appears in recents", entry.ID)
		}
	}

	// The list is capped at 50 even when more pages were visited.
	for range 55 {
		extra, err := svc.CreatePage("", "Recent")
		if err != nil {
			t.Fatal(err)
		}
		if err := svc.RecordPageAccess(extra.ID); err != nil {
			t.Fatal(err)
		}
	}
	recent, err = svc.ListRecentPages(100)
	if err != nil {
		t.Fatal(err)
	}
	if len(recent) != 50 {
		t.Fatalf("recent list has %d entries, want 50", len(recent))
	}
}

func TestWorkspaceCreateSwitchRenameAndIsolation(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	defaultRoot := t.TempDir()
	registry := workspaceregistry.New()
	svc := openWorkspaceWithRegistry(t, defaultRoot, registry)

	list, err := svc.ListWorkspaces()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("ListWorkspaces = %+v, want the default entry", list)
	}
	if list[0].Name != "Default" || !list[0].Active || !registry.SamePath(list[0].Path, defaultRoot) {
		t.Fatalf("default workspace = %+v", list[0])
	}

	defaultPage, err := svc.CreatePage("", "Default page")
	if err != nil {
		t.Fatal(err)
	}
	defaultDB, err := svc.CreateDatabase("Default database")
	if err != nil {
		t.Fatal(err)
	}

	work, err := svc.CreateWorkspace("Work")
	if err != nil {
		t.Fatal(err)
	}
	dataRoot, err := workspaceregistry.DataRoot()
	if err != nil {
		t.Fatal(err)
	}
	if !registry.SamePath(filepath.Dir(work.Path), dataRoot) {
		t.Errorf("new workspace path = %s, want under %s", work.Path, dataRoot)
	}
	if info, err := os.Stat(work.Path); err != nil || !info.IsDir() {
		t.Fatalf("workspace directory was not created: %v", err)
	}

	renamed, err := svc.RenameWorkspace(work.ID, "Work renamed")
	if err != nil {
		t.Fatal(err)
	}
	if renamed.Name != "Work renamed" {
		t.Errorf("renamed workspace = %+v", renamed)
	}

	if err := svc.SwitchWorkspace(work.ID); err != nil {
		t.Fatal(err)
	}
	list, err = svc.ListWorkspaces()
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range list {
		if item.ID == work.ID && !item.Active {
			t.Error("switched workspace is not active")
		}
	}
	if tree := mustTree(t, svc); len(tree) != 0 {
		t.Fatalf("new workspace tree = %+v, want empty", tree)
	}
	if databases, err := svc.ListDatabases(); err != nil || len(databases) != 0 {
		t.Fatalf("new workspace databases = %+v, %v", databases, err)
	}
	if _, err := svc.GetPage(defaultPage.ID); !errors.Is(err, domain.ErrPageNotFound) {
		t.Errorf("default page is visible in the new workspace: %v", err)
	}

	workPage, err := svc.CreatePage("", "Work page")
	if err != nil {
		t.Fatal(err)
	}
	workDB, err := svc.CreateDatabase("Work database")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.RecordPageAccess(workPage.ID); err != nil {
		t.Fatal(err)
	}

	if err := svc.SwitchWorkspace(list[0].ID); err != nil {
		t.Fatal(err)
	}
	tree := mustTree(t, svc)
	if len(tree) != 1 || tree[0].ID != defaultPage.ID {
		t.Fatalf("default tree = %+v, want only %s", tree, defaultPage.ID)
	}
	databases, err := svc.ListDatabases()
	if err != nil || len(databases) != 1 || databases[0].ID != defaultDB.ID {
		t.Fatalf("default databases = %+v, %v", databases, err)
	}
	if _, err := svc.GetPage(workPage.ID); !errors.Is(err, domain.ErrPageNotFound) {
		t.Errorf("work page is visible in the default workspace: %v", err)
	}
	if recent, err := svc.ListRecentPages(10); err != nil || len(recent) != 0 {
		t.Errorf("default recents = %+v, %v; want empty", recent, err)
	}

	if err := svc.SwitchWorkspace(work.ID); err != nil {
		t.Fatal(err)
	}
	databases, err = svc.ListDatabases()
	if err != nil || len(databases) != 1 || databases[0].ID != workDB.ID {
		t.Fatalf("work databases = %+v, %v", databases, err)
	}
	if _, err := svc.GetPage(workPage.ID); err != nil {
		t.Errorf("work page missing after returning: %v", err)
	}
	if recent, err := svc.ListRecentPages(10); err != nil || len(recent) != 1 || recent[0].ID != workPage.ID {
		t.Errorf("work recents = %+v, %v", recent, err)
	}

	if err := svc.SwitchWorkspace("missing"); err == nil {
		t.Error("switching to an unknown workspace succeeded")
	}
	if _, err := svc.GetPage(workPage.ID); err != nil {
		t.Errorf("failed switch disturbed the active workspace: %v", err)
	}
}

func TestSwitchWorkspaceRollsBackOnFailure(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", t.TempDir())

	root := t.TempDir()
	registry := workspaceregistry.New()
	svc := openWorkspaceWithRegistry(t, root, registry)
	page, err := svc.CreatePage("", "Keep me")
	if err != nil {
		t.Fatal(err)
	}

	reg, err := registry.Load()
	if err != nil {
		t.Fatal(err)
	}
	activeID := reg.ActiveID

	// A regular file is not a directory: opening a workspace there fails
	// halfway through the switch and must trigger the rollback.
	notADir := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(notADir, []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	reg.Items = append(reg.Items, ports.WorkspaceEntry{
		ID:        "broken",
		Name:      "Broken",
		Path:      notADir,
		CreatedAt: time.Now().UnixMilli(),
	})
	if err := registry.Save(reg); err != nil {
		t.Fatal(err)
	}

	if err := svc.SwitchWorkspace("broken"); err == nil {
		t.Fatal("switching to a workspace that cannot be opened succeeded")
	}

	if got, err := svc.GetPage(page.ID); err != nil || got.Title != "Keep me" {
		t.Fatalf("original workspace not restored: %+v, %v", got, err)
	}
	if tree := mustTree(t, svc); len(tree) != 1 || tree[0].ID != page.ID {
		t.Fatalf("restored tree = %+v, want only %s", tree, page.ID)
	}
	if _, err := svc.CreatePage("", "After rollback"); err != nil {
		t.Fatalf("service is unusable after rollback: %v", err)
	}

	list, err := svc.ListWorkspaces()
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range list {
		if item.ID == "broken" && item.Active {
			t.Error("broken workspace was left active")
		}
		if item.ID == activeID && !item.Active {
			t.Error("rollback did not restore the active workspace")
		}
	}
}
