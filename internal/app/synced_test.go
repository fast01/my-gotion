package app

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"my-gotion/internal/domain"
)

// syncedDocJSON wraps block content in a TipTap document node.
func syncedDocJSON(content string) json.RawMessage {
	return json.RawMessage(`{"type":"doc","content":[` + content + `]}`)
}

// syncedRefJSON builds a syncedBlock node that references id.
func syncedRefJSON(id string) string {
	return `{"type":"syncedBlock","attrs":{"syncId":"` + id + `"}}`
}

func TestSyncedBlockCRUD(t *testing.T) {
	root := t.TempDir()
	svc := openWorkspace(t, root)

	created, err := svc.CreateSyncedBlock(syncedDocJSON(`{"type":"paragraph","content":[{"type":"text","text":"Shared body"}]}`))
	if err != nil {
		t.Fatalf("CreateSyncedBlock failed: %v", err)
	}
	if created.ID == "" || created.UpdatedAt == 0 {
		t.Fatalf("created doc is incomplete: %+v", created)
	}

	// The canonical document lives in synced/<id>.json.
	data, err := os.ReadFile(filepath.Join(root, "synced", created.ID+".json"))
	if err != nil {
		t.Fatalf("canonical document missing: %v", err)
	}
	var onDisk domain.SyncedBlockDoc
	if err := json.Unmarshal(data, &onDisk); err != nil {
		t.Fatal(err)
	}
	if onDisk.ID != created.ID {
		t.Errorf("file id = %q, want %q", onDisk.ID, created.ID)
	}

	loaded, err := svc.GetSyncedBlock(created.ID)
	if err != nil {
		t.Fatalf("GetSyncedBlock failed: %v", err)
	}
	assertJSONEqual(t, loaded.Blocks, `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Shared body"}]}]}`)

	// Saving replaces the canonical content for every instance.
	if err := svc.SaveSyncedBlock(created.ID, syncedDocJSON(`{"type":"paragraph","content":[{"type":"text","text":"Edited"}]}`)); err != nil {
		t.Fatalf("SaveSyncedBlock failed: %v", err)
	}
	loaded, err = svc.GetSyncedBlock(created.ID)
	if err != nil {
		t.Fatalf("GetSyncedBlock after save failed: %v", err)
	}
	assertJSONEqual(t, loaded.Blocks, `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Edited"}]}]}`)

	// Invalid content is refused and leaves the stored document alone.
	if err := svc.SaveSyncedBlock(created.ID, json.RawMessage(`{`)); err == nil {
		t.Fatal("invalid JSON must be rejected")
	}
	loaded, err = svc.GetSyncedBlock(created.ID)
	if err != nil {
		t.Fatal(err)
	}
	assertJSONEqual(t, loaded.Blocks, `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Edited"}]}]}`)

	if err := svc.DeleteSyncedBlock(created.ID); err != nil {
		t.Fatalf("DeleteSyncedBlock failed: %v", err)
	}
	if _, err := svc.GetSyncedBlock(created.ID); !errors.Is(err, domain.ErrSyncedBlockNotFound) {
		t.Fatalf("deleted document must be gone, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "synced", created.ID+".json")); !os.IsNotExist(err) {
		t.Fatal("delete must remove the canonical file")
	}

	// IDs are validated: a traversal attempt never touches the filesystem.
	if _, err := svc.GetSyncedBlock("../../etc/passwd"); err == nil {
		t.Fatal("invalid synced block id must be rejected")
	}
}

func TestSyncedBlockRejectsDirectCycle(t *testing.T) {
	svc := openWorkspace(t, t.TempDir())

	block, err := svc.CreateSyncedBlock(json.RawMessage{})
	if err != nil {
		t.Fatal(err)
	}
	err = svc.SaveSyncedBlock(block.ID, syncedDocJSON(syncedRefJSON(block.ID)))
	if !errors.Is(err, ErrSyncedBlockCycle) {
		t.Fatalf("direct self-reference must be rejected, got %v", err)
	}

	// The rejected save left the canonical content untouched.
	loaded, err := svc.GetSyncedBlock(block.ID)
	if err != nil {
		t.Fatal(err)
	}
	assertJSONEqual(t, loaded.Blocks, `{"type":"doc","content":[]}`)
}

func TestSyncedBlockRejectsIndirectCycle(t *testing.T) {
	svc := openWorkspace(t, t.TempDir())

	a, err := svc.CreateSyncedBlock(json.RawMessage{})
	if err != nil {
		t.Fatal(err)
	}
	b, err := svc.CreateSyncedBlock(json.RawMessage{})
	if err != nil {
		t.Fatal(err)
	}
	c, err := svc.CreateSyncedBlock(json.RawMessage{})
	if err != nil {
		t.Fatal(err)
	}

	// b -> a
	if err := svc.SaveSyncedBlock(b.ID, syncedDocJSON(syncedRefJSON(a.ID))); err != nil {
		t.Fatalf("saving a non-cyclic reference failed: %v", err)
	}
	// c -> b -> a
	if err := svc.SaveSyncedBlock(c.ID, syncedDocJSON(syncedRefJSON(b.ID))); err != nil {
		t.Fatalf("saving a non-cyclic chain failed: %v", err)
	}
	// a -> c would close a -> c -> b -> a.
	err = svc.SaveSyncedBlock(a.ID, syncedDocJSON(syncedRefJSON(c.ID)))
	if !errors.Is(err, ErrSyncedBlockCycle) {
		t.Fatalf("transitive self-reference must be rejected, got %v", err)
	}

	// A reference that does not lead back is still allowed.
	d, err := svc.CreateSyncedBlock(json.RawMessage{})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.SaveSyncedBlock(a.ID, syncedDocJSON(syncedRefJSON(d.ID))); err != nil {
		t.Fatalf("saving a safe reference failed: %v", err)
	}
}

func TestSaveSyncedBlockBroadcastsUpdate(t *testing.T) {
	res, err := testResourcesAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	events := &recordingEvents{}
	svc, err := NewWorkspaceService(res, testFactory{}, events, newMemRegistry(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = svc.Close() })

	block, err := svc.CreateSyncedBlock(json.RawMessage{})
	if err != nil {
		t.Fatal(err)
	}

	if err := svc.SaveSyncedBlock(block.ID, syncedDocJSON(`{"type":"paragraph"}`)); err != nil {
		t.Fatal(err)
	}

	// Creating and saving the block announce it twice, in that order.
	last, count := events.lastSyncedBlock()
	if count != 2 || last != block.ID {
		t.Fatalf("synced block notifications = %d, last %q; want 2, %q", count, last, block.ID)
	}

	// A rejected cyclic save must not announce a change.
	if err := svc.SaveSyncedBlock(block.ID, syncedDocJSON(syncedRefJSON(block.ID))); !errors.Is(err, ErrSyncedBlockCycle) {
		t.Fatalf("expected a cycle error, got %v", err)
	}
	if _, count := events.lastSyncedBlock(); count != 2 {
		t.Fatalf("rejected save must not broadcast, got %d notifications", count)
	}
}

func TestSyncedBlocksAreNotIndexed(t *testing.T) {
	svc := openWorkspace(t, t.TempDir())

	block, err := svc.CreateSyncedBlock(syncedDocJSON(`{"type":"paragraph","content":[{"type":"text","text":"CanonicalOnly"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.RebuildIndex(); err != nil {
		t.Fatalf("RebuildIndex failed: %v", err)
	}

	// A canonical synced document is not a page: it never enters the tree,
	// search or the page store.
	if _, err := svc.GetPage(block.ID); err == nil {
		t.Error("a synced block document must not be readable as a page")
	}
	if hits, err := svc.SearchPages("CanonicalOnly"); err != nil || len(hits) != 0 {
		t.Errorf("synced content must not enter search: %v %+v", err, hits)
	}
	if titles := nodeTitles(mustTree(t, svc)); len(titles) != 0 {
		t.Errorf("synced documents must not enter the page tree, got %v", titles)
	}
}
