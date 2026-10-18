package storage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/google/uuid"
	"my-gotion/internal/storage/index"
)

func mustPage(t *testing.T, svc *WorkspaceService, parentID, title string) string {
	t.Helper()
	doc, err := svc.CreatePage(parentID, title)
	if err != nil {
		t.Fatalf("CreatePage(%q) failed: %v", title, err)
	}
	return doc.ID
}

func mustTrash(t *testing.T, svc *WorkspaceService) []index.PageNode {
	t.Helper()
	trash, err := svc.ListTrash()
	if err != nil {
		t.Fatalf("ListTrash failed: %v", err)
	}
	return trash
}

func mustBacklinks(t *testing.T, svc *WorkspaceService, pageID string) []index.SearchResult {
	t.Helper()
	links, err := svc.GetBacklinks(pageID)
	if err != nil {
		t.Fatalf("GetBacklinks failed: %v", err)
	}
	return links
}

func pageFileExists(root, id string) bool {
	_, err := os.Stat(filepath.Join(root, "pages", id+".json"))
	return err == nil
}

func TestDeletePageMovesTheSubtreeToTheTrash(t *testing.T) {
	root := t.TempDir()
	svc := openWorkspace(t, root)

	parent := mustPage(t, svc, "", "Parent")
	child := mustPage(t, svc, parent, "Child")
	grand := mustPage(t, svc, child, "Grand")
	mustPage(t, svc, "", "Other")
	if err := svc.SavePageContent(grand, 1, textDoc("needle in a haystack")); err != nil {
		t.Fatal(err)
	}

	if err := svc.DeletePage(parent); err != nil {
		t.Fatalf("DeletePage failed: %v", err)
	}

	if titles := nodeTitles(mustTree(t, svc)); !reflect.DeepEqual(titles, []string{"Other"}) {
		t.Errorf("trashed page and descendants must leave the tree, got %v", titles)
	}
	for _, id := range []string{parent, child, grand} {
		if !pageFileExists(root, id) {
			t.Errorf("soft delete must keep the file of %s", id)
		}
	}

	trashedParent, err := svc.GetPage(parent)
	if err != nil || trashedParent.TrashedAt == 0 {
		t.Fatalf("deleted page should carry a trash stamp, got %+v (err %v)", trashedParent, err)
	}
	if kept, _ := svc.GetPage(child); kept.TrashedAt != 0 {
		t.Errorf("descendants are hidden through their ancestor, not stamped: %+v", kept)
	}

	trash := mustTrash(t, svc)
	if len(trash) != 1 || trash[0].ID != parent || trash[0].TrashedAt != trashedParent.TrashedAt {
		t.Fatalf("trash should hold only the deleted root, got %+v", trash)
	}
	if len(trash[0].Children) != 0 {
		t.Errorf("trash is a flat list, got children %+v", trash[0].Children)
	}

	for _, query := range []string{"needle", "Child", "Grand", "Parent"} {
		if hits, _ := svc.SearchPages(query); len(hits) != 0 {
			t.Errorf("search %q must skip trashed pages, got %+v", query, hits)
		}
	}
	if hits, _ := svc.SearchPages("Other"); len(hits) != 1 {
		t.Errorf("live pages stay searchable, got %+v", hits)
	}

	// Deleting twice, or deleting what is already gone, changes nothing.
	if err := svc.DeletePage(parent); err != nil {
		t.Errorf("second delete failed: %v", err)
	}
	if again, _ := svc.GetPage(parent); again.TrashedAt != trashedParent.TrashedAt {
		t.Errorf("the original trash time must be kept")
	}
	if err := svc.DeletePage(uuid.NewString()); err != nil {
		t.Errorf("deleting an unknown page should be a no-op, got %v", err)
	}
}

func TestRestorePageBringsTheSubtreeBack(t *testing.T) {
	svc := openWorkspace(t, t.TempDir())

	parent := mustPage(t, svc, "", "Parent")
	child := mustPage(t, svc, parent, "Child")
	grand := mustPage(t, svc, child, "Grand")
	if err := svc.SavePageContent(grand, 1, textDoc("needle in a haystack")); err != nil {
		t.Fatal(err)
	}

	if err := svc.DeletePage(parent); err != nil {
		t.Fatal(err)
	}
	if err := svc.RestorePage(parent); err != nil {
		t.Fatalf("RestorePage failed: %v", err)
	}

	tree := mustTree(t, svc)
	if len(tree) != 1 || tree[0].ID != parent || len(tree[0].Children) != 1 ||
		tree[0].Children[0].ID != child || len(tree[0].Children[0].Children) != 1 ||
		tree[0].Children[0].Children[0].ID != grand {
		t.Fatalf("restore should bring the whole subtree back, got %+v", tree)
	}
	if trash := mustTrash(t, svc); len(trash) != 0 {
		t.Errorf("trash should be empty, got %+v", trash)
	}
	if doc, _ := svc.GetPage(parent); doc.TrashedAt != 0 {
		t.Errorf("trash stamp should be cleared, got %d", doc.TrashedAt)
	}
	if hits, _ := svc.SearchPages("needle"); len(hits) != 1 || hits[0].ID != grand {
		t.Errorf("restored pages are searchable again, got %+v", hits)
	}

	if err := svc.RestorePage(parent); err != nil {
		t.Errorf("restoring a live page should be a no-op, got %v", err)
	}
	if err := svc.RestorePage(uuid.NewString()); err == nil {
		t.Errorf("restoring an unknown page should fail")
	}
}

func TestNestedTrashItemsStayIndependent(t *testing.T) {
	svc := openWorkspace(t, t.TempDir())

	parent := mustPage(t, svc, "", "Parent")
	child := mustPage(t, svc, parent, "Child")

	// The child goes first, then its parent.
	if err := svc.DeletePage(child); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeletePage(parent); err != nil {
		t.Fatal(err)
	}
	if titles := nodeTitles(mustTrash(t, svc)); !reflect.DeepEqual(titles, []string{"Parent"}) {
		t.Fatalf("the child is hidden by its trashed parent, got %v", titles)
	}

	// Restoring the parent must not resurrect the child that was deleted on its own.
	if err := svc.RestorePage(parent); err != nil {
		t.Fatal(err)
	}
	if titles := nodeTitles(mustTrash(t, svc)); !reflect.DeepEqual(titles, []string{"Child"}) {
		t.Errorf("the individually deleted child should surface in the trash, got %v", titles)
	}
	if tree := mustTree(t, svc); len(tree) != 1 || len(tree[0].Children) != 0 {
		t.Errorf("parent should be back without the child, got %+v", tree)
	}

	if err := svc.RestorePage(child); err != nil {
		t.Fatal(err)
	}
	if tree := mustTree(t, svc); len(tree) != 1 || len(tree[0].Children) != 1 || tree[0].Children[0].ID != child {
		t.Errorf("child should be back under its parent, got %+v", tree)
	}
}

func TestRestoreUnderATrashedParentReturnsToTheTopLevel(t *testing.T) {
	root := t.TempDir()
	svc := openWorkspace(t, root)

	parent := mustPage(t, svc, "", "Parent")
	child := mustPage(t, svc, parent, "Child")
	grand := mustPage(t, svc, child, "Grand")
	if err := svc.DeletePage(child); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeletePage(parent); err != nil {
		t.Fatal(err)
	}

	if err := svc.RestorePage(child); err != nil {
		t.Fatal(err)
	}
	if doc, _ := svc.GetPage(child); doc.ParentID != "" {
		t.Errorf("a page restored beneath a trashed parent moves to the top level, got parent %q", doc.ParentID)
	}
	tree := mustTree(t, svc)
	if len(tree) != 1 || tree[0].ID != child || len(tree[0].Children) != 1 || tree[0].Children[0].ID != grand {
		t.Fatalf("restored child should be visible with its subtree, got %+v", tree)
	}
	if titles := nodeTitles(mustTrash(t, svc)); !reflect.DeepEqual(titles, []string{"Parent"}) {
		t.Errorf("only the parent should remain in the trash, got %v", titles)
	}

	// Purging the parent no longer reaches the page that moved out from under it.
	if err := svc.PurgePage(parent); err != nil {
		t.Fatal(err)
	}
	if !pageFileExists(root, child) || !pageFileExists(root, grand) {
		t.Errorf("the moved subtree must survive the purge of its old parent")
	}
}

func TestPurgePageDeletesTheWholeSubtree(t *testing.T) {
	root := t.TempDir()
	svc := openWorkspace(t, root)

	parent := mustPage(t, svc, "", "Parent")
	child := mustPage(t, svc, parent, "Child")
	grand := mustPage(t, svc, child, "Grand")
	mustPage(t, svc, "", "Other")
	if err := svc.SavePageContent(grand, 1, textDoc("needle in a haystack")); err != nil {
		t.Fatal(err)
	}

	if err := svc.DeletePage(parent); err != nil {
		t.Fatal(err)
	}
	if err := svc.PurgePage(parent); err != nil {
		t.Fatalf("PurgePage failed: %v", err)
	}

	for _, id := range []string{parent, child, grand} {
		if pageFileExists(root, id) {
			t.Errorf("page file %s should be gone", id)
		}
		if _, err := svc.GetPage(id); err == nil {
			t.Errorf("page %s should no longer load", id)
		}
	}
	if trash := mustTrash(t, svc); len(trash) != 0 {
		t.Errorf("trash should be empty after the purge, got %+v", trash)
	}
	if titles := nodeTitles(mustTree(t, svc)); !reflect.DeepEqual(titles, []string{"Other"}) {
		t.Errorf("only the untouched page should remain, got %v", titles)
	}
	for _, query := range []string{"needle", "Grand"} {
		if hits, _ := svc.SearchPages(query); len(hits) != 0 {
			t.Errorf("search %q must not find purged pages, got %+v", query, hits)
		}
	}

	// The purge is final: a rebuild finds nothing to bring back.
	if err := svc.RebuildIndex(); err != nil {
		t.Fatal(err)
	}
	if len(mustTree(t, svc)) != 1 || len(mustTrash(t, svc)) != 0 {
		t.Errorf("purged pages came back after a rebuild")
	}

	if err := svc.PurgePage(uuid.NewString()); err != nil {
		t.Errorf("purging an unknown page should be harmless, got %v", err)
	}
}

func TestEmptyTrashPurgesEveryTrashedRoot(t *testing.T) {
	root := t.TempDir()
	svc := openWorkspace(t, root)

	first := mustPage(t, svc, "", "First")
	firstChild := mustPage(t, svc, first, "First child")
	second := mustPage(t, svc, "", "Second")
	keep := mustPage(t, svc, "", "Keep")
	for _, id := range []string{first, second} {
		if err := svc.DeletePage(id); err != nil {
			t.Fatal(err)
		}
	}
	if trash := mustTrash(t, svc); len(trash) != 2 {
		t.Fatalf("expected two trashed roots, got %+v", trash)
	}

	if err := svc.EmptyTrash(); err != nil {
		t.Fatalf("EmptyTrash failed: %v", err)
	}

	for _, id := range []string{first, firstChild, second} {
		if pageFileExists(root, id) {
			t.Errorf("page file %s should be gone", id)
		}
	}
	if !pageFileExists(root, keep) {
		t.Errorf("live pages must survive EmptyTrash")
	}
	if trash := mustTrash(t, svc); len(trash) != 0 {
		t.Errorf("trash should be empty, got %+v", trash)
	}
	if titles := nodeTitles(mustTree(t, svc)); !reflect.DeepEqual(titles, []string{"Keep"}) {
		t.Errorf("got tree %v", titles)
	}
}

func TestTrashSurvivesCacheWipe(t *testing.T) {
	root := t.TempDir()
	svc := openWorkspace(t, root)

	parent := mustPage(t, svc, "", "Parent")
	mustPage(t, svc, parent, "Child")
	if err := svc.DeletePage(parent); err != nil {
		t.Fatal(err)
	}
	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}
	removeCache(t, root)
	svc = openWorkspace(t, root)

	if tree := mustTree(t, svc); len(tree) != 0 {
		t.Errorf("trashed subtree must stay hidden after a rebuild, got %+v", tree)
	}
	if trash := mustTrash(t, svc); len(trash) != 1 || trash[0].ID != parent {
		t.Fatalf("trash should be rebuilt from the page files, got %+v", trash)
	}
	if err := svc.RestorePage(parent); err != nil {
		t.Fatal(err)
	}
	if tree := mustTree(t, svc); len(tree) != 1 || len(tree[0].Children) != 1 {
		t.Errorf("restore after a rebuild should bring the subtree back, got %+v", tree)
	}
}

func TestDuplicatePageCopiesTheLiveSubtree(t *testing.T) {
	svc := openWorkspace(t, t.TempDir())

	a := mustPage(t, svc, "", "A")
	b := mustPage(t, svc, "", "B")
	aChild := mustPage(t, svc, a, "A child")
	aGrand := mustPage(t, svc, aChild, "A grand")
	aTrashed := mustPage(t, svc, a, "A trashed")
	// Distinct sort orders so "right after the original" is observable.
	if err := svc.MovePage(a, "", 100); err != nil {
		t.Fatal(err)
	}
	if err := svc.MovePage(b, "", 200); err != nil {
		t.Fatal(err)
	}
	if err := svc.SavePageContent(a, 1, textDoc("alpha body")); err != nil {
		t.Fatal(err)
	}
	if err := svc.SavePageContent(aGrand, 1, textDoc("grand body")); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdatePageMeta(a, "🚀", "linear-gradient(red, blue)"); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeletePage(aTrashed); err != nil {
		t.Fatal(err)
	}

	dup, err := svc.DuplicatePage(a)
	if err != nil {
		t.Fatalf("DuplicatePage failed: %v", err)
	}
	if dup.ID == a || dup.Title != "A (copy)" || dup.Icon != "🚀" || dup.Cover != "linear-gradient(red, blue)" {
		t.Errorf("unexpected copy: %+v", dup)
	}
	if text := plainText(dup.Blocks); text != "alpha body" {
		t.Errorf("copy should carry the blocks, got %q", text)
	}

	tree := mustTree(t, svc)
	if titles := nodeTitles(tree); !reflect.DeepEqual(titles, []string{"A", "A (copy)", "B"}) {
		t.Fatalf("copy should sit right after the original, got %v", titles)
	}
	original, copied := tree[0], tree[1]
	if copied.ID != dup.ID {
		t.Errorf("tree node should be the returned copy")
	}
	if len(original.Children) != 1 || original.Children[0].ID != aChild {
		t.Errorf("the original subtree must be untouched, got %+v", original.Children)
	}
	if len(copied.Children) != 1 || copied.Children[0].Title != "A child" || copied.Children[0].ID == aChild {
		t.Fatalf("children should be copied with new ids, got %+v", copied.Children)
	}
	copiedGrand := copied.Children[0].Children
	if len(copiedGrand) != 1 || copiedGrand[0].Title != "A grand" || copiedGrand[0].ID == aGrand {
		t.Fatalf("grandchildren should be copied with new ids, got %+v", copiedGrand)
	}
	grandDoc, err := svc.GetPage(copiedGrand[0].ID)
	if err != nil || plainText(grandDoc.Blocks) != "grand body" {
		t.Errorf("copied grandchild should keep its blocks, got %+v (err %v)", grandDoc, err)
	}
	if titles := nodeTitles(mustTrash(t, svc)); !reflect.DeepEqual(titles, []string{"A trashed"}) {
		t.Errorf("trashed subpages are not copied, trash is %v", titles)
	}
	if hits, _ := svc.SearchPages("grand body"); len(hits) != 2 {
		t.Errorf("both subtrees should be searchable, got %+v", hits)
	}

	if _, err := svc.DuplicatePage(aTrashed); err == nil {
		t.Errorf("duplicating a trashed page should fail")
	}
	if _, err := svc.DuplicatePage(uuid.NewString()); err == nil {
		t.Errorf("duplicating an unknown page should fail")
	}
}

func TestDuplicateRowAddsAnotherRecord(t *testing.T) {
	svc := openWorkspace(t, t.TempDir())

	db, err := svc.CreateDatabase("Tasks")
	if err != nil {
		t.Fatal(err)
	}
	row, err := svc.CreateDatabaseRow(db.ID, "Task", json.RawMessage(`{"status":true,"tags":"opt-1"}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.SavePageContent(row.ID, 1, textDoc("row body")); err != nil {
		t.Fatal(err)
	}

	dup, err := svc.DuplicatePage(row.ID)
	if err != nil {
		t.Fatalf("DuplicatePage of a record failed: %v", err)
	}
	if dup.ID == row.ID || dup.DatabaseID != db.ID || dup.Title != "Task (copy)" {
		t.Errorf("unexpected record copy: %+v", dup)
	}
	assertJSONEqual(t, dup.Properties, `{"status":true,"tags":"opt-1"}`)

	rows := mustRows(t, svc, db.ID, "title")
	if len(rows) != 2 || rows[0].Title != "Task" || rows[1].ID != dup.ID {
		t.Fatalf("the copy should be a second row of the database, got %+v", rows)
	}
	assertJSONEqual(t, rows[1].Properties, `{"status":true,"tags":"opt-1"}`)
	if loaded, _ := svc.GetDatabase(db.ID); !reflect.DeepEqual(loaded.RowIDs, []string{row.ID, dup.ID}) {
		t.Errorf("database should list the copy, got %v", loaded.RowIDs)
	}
	if tree := mustTree(t, svc); len(tree) != 0 {
		t.Errorf("a record copy must not enter the page tree, got %+v", tree)
	}
	if hits, _ := svc.SearchPages("row body"); len(hits) != 2 {
		t.Errorf("both records should be searchable, got %+v", hits)
	}
}

func TestBacklinksFollowPageLinkNodes(t *testing.T) {
	root := t.TempDir()
	svc := openWorkspace(t, root)

	a := mustPage(t, svc, "", "A")
	b := mustPage(t, svc, "", "B")
	c := mustPage(t, svc, "", "C")
	if err := svc.SavePageContent(b, 1, linkDoc("see A", a)); err != nil {
		t.Fatal(err)
	}
	if err := svc.SavePageContent(c, 1, linkDoc("also A", a, a)); err != nil {
		t.Fatal(err)
	}
	if err := svc.SavePageContent(a, 1, linkDoc("myself", a)); err != nil {
		t.Fatal(err)
	}

	links := mustBacklinks(t, svc, a)
	if !reflect.DeepEqual(resultIDs(links), sortedIDs(b, c)) {
		t.Fatalf("A is linked from B and C (once each, never from itself), got %+v", links)
	}
	for _, l := range links {
		if l.Kind != index.KindPage || l.Title == "" {
			t.Errorf("unexpected backlink %+v", l)
		}
	}

	// Rewriting a page's content replaces the links it had.
	if err := svc.SavePageContent(c, 1, textDoc("no link now")); err != nil {
		t.Fatal(err)
	}
	if got := resultIDs(mustBacklinks(t, svc, a)); !reflect.DeepEqual(got, sortedIDs(b)) {
		t.Errorf("link from C should be gone, got %v", got)
	}

	// Links from trashed pages are hidden until the page is restored.
	if err := svc.DeletePage(b); err != nil {
		t.Fatal(err)
	}
	if links := mustBacklinks(t, svc, a); len(links) != 0 {
		t.Errorf("trashed sources must not count, got %+v", links)
	}
	if err := svc.RestorePage(b); err != nil {
		t.Fatal(err)
	}

	// Database records can link too, and report their database.
	db, err := svc.CreateDatabase("Tasks")
	if err != nil {
		t.Fatal(err)
	}
	row, err := svc.CreateDatabaseRow(db.ID, "Task", json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.SavePageContent(row.ID, 1, linkDoc("row ref", a)); err != nil {
		t.Fatal(err)
	}
	check := func(svc *WorkspaceService) {
		t.Helper()
		links := mustBacklinks(t, svc, a)
		if !reflect.DeepEqual(resultIDs(links), sortedIDs(b, row.ID)) {
			t.Fatalf("expected B and the record, got %+v", links)
		}
		for _, l := range links {
			if l.ID == row.ID && (l.Kind != index.KindRow || l.DatabaseID != db.ID) {
				t.Errorf("record backlink should name its database: %+v", l)
			}
		}
	}
	check(svc)

	// Links are derived from the page files, so a cache wipe loses none.
	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}
	removeCache(t, root)
	svc = openWorkspace(t, root)
	check(svc)

	// Purging a source forgets its links; purging the target forgets all of them.
	if err := svc.PurgePage(b); err != nil {
		t.Fatal(err)
	}
	if got := resultIDs(mustBacklinks(t, svc, a)); !reflect.DeepEqual(got, sortedIDs(row.ID)) {
		t.Errorf("purged source should be gone, got %v", got)
	}
	if err := svc.PurgePage(a); err != nil {
		t.Fatal(err)
	}
	if links := mustBacklinks(t, svc, a); len(links) != 0 {
		t.Errorf("a purged target has no backlinks, got %+v", links)
	}
}

func TestUpdatePageMeta(t *testing.T) {
	root := t.TempDir()
	svc := openWorkspace(t, root)
	page := mustPage(t, svc, "", "Styled")

	got, err := svc.UpdatePageMeta(page, "📘", "linear-gradient(90deg, #fff, #000)")
	if err != nil {
		t.Fatalf("UpdatePageMeta failed: %v", err)
	}
	if got.Icon != "📘" || got.Cover != "linear-gradient(90deg, #fff, #000)" {
		t.Errorf("returned doc should carry the new meta, got %+v", got)
	}
	stored, err := svc.GetPage(page)
	if err != nil || stored.Icon != got.Icon || stored.Cover != got.Cover || stored.Title != "Styled" {
		t.Errorf("meta should be written to the page file, got %+v (err %v)", stored, err)
	}
	if tree := mustTree(t, svc); len(tree) != 1 || tree[0].Icon != "📘" {
		t.Errorf("the tree should show the icon, got %+v", tree)
	}

	// The icon survives a cache wipe: it is read from the page file.
	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}
	removeCache(t, root)
	svc = openWorkspace(t, root)
	if tree := mustTree(t, svc); len(tree) != 1 || tree[0].Icon != "📘" {
		t.Errorf("icon should survive a rebuild, got %+v", tree)
	}

	cleared, err := svc.UpdatePageMeta(page, "", "")
	if err != nil || cleared.Icon != "" || cleared.Cover != "" {
		t.Fatalf("empty strings should clear the meta, got %+v (err %v)", cleared, err)
	}
	if tree := mustTree(t, svc); tree[0].Icon != "" {
		t.Errorf("cleared icon should leave the tree, got %+v", tree)
	}

	if _, err := svc.UpdatePageMeta(uuid.NewString(), "x", "y"); err == nil {
		t.Errorf("updating an unknown page should fail")
	}
}

func TestMovePageRejectsCycles(t *testing.T) {
	svc := openWorkspace(t, t.TempDir())

	parent := mustPage(t, svc, "", "Parent")
	child := mustPage(t, svc, parent, "Child")
	grand := mustPage(t, svc, child, "Grand")

	for _, target := range []string{parent, child, grand} {
		if err := svc.MovePage(parent, target, 1); err == nil {
			t.Errorf("moving a page under %s must be refused", target)
		}
	}
	tree := mustTree(t, svc)
	if len(tree) != 1 || tree[0].ID != parent || len(tree[0].Children) != 1 {
		t.Errorf("a refused move must leave the tree alone, got %+v", tree)
	}

	if err := svc.MovePage(grand, "", 5); err != nil {
		t.Fatalf("moving a leaf to the top level failed: %v", err)
	}
	if err := svc.MovePage(parent, grand, 1); err != nil {
		t.Errorf("moving a page under an unrelated page should work: %v", err)
	}
}

func TestSavePageContentStoresSchemaVersion(t *testing.T) {
	root := t.TempDir()
	svc := openWorkspace(t, root)
	page := mustPage(t, svc, "", "Versioned")
	blocks := textDoc("future blocks")

	if err := svc.SavePageContent(page, 2, blocks); err != nil {
		t.Fatalf("SavePageContent failed: %v", err)
	}
	stored, err := svc.GetPage(page)
	if err != nil || stored.SchemaVersion != 2 {
		t.Fatalf("schema version should be stored as given, got %+v (err %v)", stored, err)
	}

	// Zero means version 1 and therefore stays absent from the file.
	if err := svc.SavePageContent(page, 0, blocks); err != nil {
		t.Fatalf("SavePageContent with version 0 failed: %v", err)
	}
	if stored, _ := svc.GetPage(page); stored.SchemaVersion != 0 {
		t.Errorf("version 0 should stay at its zero value, got %+v", stored)
	}

	// A negative version is refused before anything is written.
	before, err := svc.GetPage(page)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.SavePageContent(page, -1, textDoc("rejected write")); err == nil {
		t.Fatal("a negative schema version should be rejected")
	}
	after, err := svc.GetPage(page)
	if err != nil {
		t.Fatal(err)
	}
	if after.SchemaVersion != before.SchemaVersion || string(after.Blocks) != string(before.Blocks) {
		t.Errorf("a rejected save must not touch the page, got %+v", after)
	}

	// The version travels with the page file across a restart.
	if err := svc.SavePageContent(page, 3, blocks); err != nil {
		t.Fatal(err)
	}
	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}
	reopened := openWorkspace(t, root)
	if stored, err := reopened.GetPage(page); err != nil || stored.SchemaVersion != 3 {
		t.Errorf("schema version should survive a restart, got %+v (err %v)", stored, err)
	}
}

func TestPageMentionsProduceBacklinks(t *testing.T) {
	svc := openWorkspace(t, t.TempDir())
	target := mustPage(t, svc, "", "Target")
	source := mustPage(t, svc, "", "Source")

	mentionDoc := json.RawMessage(`{"type":"doc","content":[{"type":"paragraph","content":[
		{"type":"text","text":"see "},
		{"type":"mention","attrs":{"type":"page","id":"` + target + `","label":"Target"}},
		{"type":"text","text":" on "},
		{"type":"mention","attrs":{"type":"date","date":"2026-10-18","label":"Today"}}]}]}`)
	if err := svc.SavePageContent(source, 1, mentionDoc); err != nil {
		t.Fatalf("SavePageContent failed: %v", err)
	}

	links := mustBacklinks(t, svc, target)
	if len(links) != 1 || links[0].ID != source {
		t.Fatalf("a page mention should produce one backlink, got %+v", links)
	}
	if links[0].BacklinkKind != index.BacklinkKindMention {
		t.Errorf("mention backlink should carry kind %q, got %+v", index.BacklinkKindMention, links[0])
	}

	// A date mention names no page and must not create a link.
	if hits, _ := svc.SearchPages("Today"); len(hits) != 1 {
		t.Errorf("a date mention should still be indexed as text, got %+v", hits)
	}

	// An explicit pageLink replaces the mention kind for the same target.
	if err := svc.SavePageContent(source, 1, linkDoc("explicit", target)); err != nil {
		t.Fatal(err)
	}
	links = mustBacklinks(t, svc, target)
	if len(links) != 1 || links[0].BacklinkKind != index.BacklinkKindLink {
		t.Errorf("explicit link kind should replace the mention, got %+v", links)
	}
}
