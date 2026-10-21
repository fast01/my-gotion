package app

import (
	"testing"
	"time"

	"my-gotion/internal/domain"
	"my-gotion/internal/ports"
)

// fakePageStore is an in-memory ports.PageStore. No temp directory, no disk.
type fakePageStore struct {
	pages map[string]domain.PageDoc
}

func newFakePageStore() *fakePageStore {
	return &fakePageStore{pages: make(map[string]domain.PageDoc)}
}

func (s *fakePageStore) SavePage(doc domain.PageDoc) error {
	s.pages[doc.ID] = doc
	return nil
}

func (s *fakePageStore) LoadPage(id string) (domain.PageDoc, error) {
	doc, ok := s.pages[id]
	if !ok {
		return domain.PageDoc{}, domain.ErrPageNotFound
	}
	return doc, nil
}

func (s *fakePageStore) ListPages() ([]domain.PageDoc, error) {
	pages := make([]domain.PageDoc, 0, len(s.pages))
	for _, doc := range s.pages {
		pages = append(pages, doc)
	}
	return pages, nil
}

func (s *fakePageStore) DeletePage(id string) error {
	delete(s.pages, id)
	return nil
}

// fakeIndex implements only what the page use cases touch. Everything else
// panics through the embedded nil port, so an unexpected call is loud.
type fakeIndex struct {
	ports.Index

	upserted []domain.PageDoc
	fts      map[string]string
	links    map[string][]domain.PageLink
	children map[string][]string
}

func newFakeIndex() *fakeIndex {
	return &fakeIndex{
		fts:      make(map[string]string),
		links:    make(map[string][]domain.PageLink),
		children: make(map[string][]string),
	}
}

func (idx *fakeIndex) UpsertPage(doc domain.PageDoc) error {
	idx.upserted = append(idx.upserted, doc)
	return nil
}

func (idx *fakeIndex) UpsertFTS(id, title, content string) error {
	idx.fts[id] = content
	return nil
}

func (idx *fakeIndex) ReplacePageLinks(sourceID string, links []domain.PageLink) error {
	idx.links[sourceID] = links
	return nil
}

func (idx *fakeIndex) DescendantIDs(id string, liveOnly bool) ([]string, error) {
	return append([]string{id}, idx.children[id]...), nil
}

// noopSync satisfies the one port method the write paths call.
type noopSync struct {
	ports.SyncController
}

func (noopSync) TriggerDebouncedSync() {}

// TestCreatePageWithoutInfrastructure proves the core rule for creating a page
// runs with no database, no webview and no filesystem.
func TestCreatePageWithoutInfrastructure(t *testing.T) {
	store := newFakePageStore()
	idx := newFakeIndex()
	events := &recordingEvents{}
	svc := &WorkspaceService{
		store:      store,
		index:      idx,
		events:     events,
		syncEngine: noopSync{},
		tasks:      newTaskRegistry(events),
	}

	doc, err := svc.CreatePage("", "Hello")
	if err != nil {
		t.Fatalf("CreatePage failed: %v", err)
	}
	if doc.Title != "Hello" {
		t.Errorf("title = %q, want Hello", doc.Title)
	}
	if len(store.pages) != 1 {
		t.Fatalf("store holds %d pages, want 1", len(store.pages))
	}
	if _, ok := store.pages[doc.ID]; !ok {
		t.Errorf("page %s was not saved", doc.ID)
	}
	if len(idx.upserted) != 1 || idx.upserted[0].ID != doc.ID {
		t.Fatalf("indexed pages = %+v, want just %s", idx.upserted, doc.ID)
	}
	if got := events.treeUpdates(); got != 1 {
		t.Errorf("tree_updated published %d times, want 1", got)
	}
}

// TestDeletePageTrashesThroughPorts proves deleting a page stamps only that
// page and never reaches into storage for its descendants.
func TestDeletePageTrashesThroughPorts(t *testing.T) {
	store := newFakePageStore()
	parent, child := domain.PageDoc{}, domain.PageDoc{}
	parent = domain.PageDoc{ID: "11111111-1111-4111-8111-111111111111", Title: "Parent", CreatedAt: 1, UpdatedAt: 1}
	child = domain.PageDoc{ID: "22222222-2222-4222-8222-222222222222", Title: "Child", ParentID: parent.ID, CreatedAt: 2, UpdatedAt: 2}
	if err := store.SavePage(parent); err != nil {
		t.Fatal(err)
	}
	if err := store.SavePage(child); err != nil {
		t.Fatal(err)
	}

	idx := newFakeIndex()
	idx.children[parent.ID] = []string{child.ID}
	events := &recordingEvents{}
	svc := &WorkspaceService{
		store:      store,
		index:      idx,
		events:     events,
		syncEngine: noopSync{},
		tasks:      newTaskRegistry(events),
	}

	before := time.Now().UnixMilli()
	if err := svc.DeletePage(parent.ID); err != nil {
		t.Fatalf("DeletePage failed: %v", err)
	}

	trashed := store.pages[parent.ID]
	if trashed.TrashedAt < before {
		t.Errorf("parent TrashedAt = %d, want a stamp at or after %d", trashed.TrashedAt, before)
	}
	if kept := store.pages[child.ID]; kept.TrashedAt != 0 {
		t.Errorf("child TrashedAt = %d, want 0", kept.TrashedAt)
	}
	if got := events.treeUpdates(); got != 1 {
		t.Errorf("tree_updated published %d times, want 1", got)
	}
}
