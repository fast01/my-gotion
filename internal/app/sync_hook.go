package app

import (
	"strings"

	"my-gotion/internal/domain"
)

// touch tells the sync engine that local data changed. The engine debounces, so
// calling it from every write path is cheap, and it never blocks: it only
// re-arms a timer. Write paths call it once their change is on disk.
func (s *WorkspaceService) touch() {
	s.syncEngine.TriggerDebouncedSync()
}

// startSync hands the engine its callbacks and starts its background loop: one
// sync at startup, then one a minute while enabled. It runs last in
// NewWorkspaceService, once the service is complete enough to be called into.
func (s *WorkspaceService) startSync() {
	s.syncEngine.SetStatusCallback(func(st domain.SyncStatus) { s.events.SyncStatusChanged(st) })
	s.syncEngine.SetConflictCallback(func(name string) { s.events.SyncConflict(name) })
	s.syncEngine.SetPulledCallback(s.onSyncPulled)
	s.syncEngine.Start()
}

// onSyncPulled runs after a sync wrote pages, databases or synced-block
// documents that another device changed. The files are the source of truth, so
// the index is rebuilt from them, and the pulled pages and synced blocks are
// announced so an open editor can reload instead of saving its stale copy over
// them. RebuildIndex already announces the tree and the databases. It must not
// call touch: pulled files are already on the server.
func (s *WorkspaceService) onSyncPulled(changed []string) {
	if err := s.RebuildIndex(); err != nil {
		logger.Warn("index rebuild after sync failed", "error", err)
		return
	}
	for _, rel := range changed {
		if file, ok := strings.CutPrefix(rel, "pages/"); ok {
			s.events.PageUpdated(strings.TrimSuffix(file, ".json"))
			continue
		}
		// Synced documents are not indexed; their open instances reload
		// their canonical content when the event arrives.
		if file, ok := strings.CutPrefix(rel, "synced/"); ok {
			s.events.SyncedBlockUpdated(strings.TrimSuffix(file, ".json"))
		}
	}
}
