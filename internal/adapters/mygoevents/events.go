// Package mygoevents publishes the application's change notifications through
// the mygo bridge. It is an adapter: the core only sees ports.EventPublisher.
package mygoevents

import (
	"github.com/egoist/mygo"
	"my-gotion/internal/domain"
	"my-gotion/internal/ports"
)

// The eight events the webview subscribes to. Their names are part of the
// generated client contract and must not change.
var (
	treeUpdated       = mygo.NewEvent[bool]("tree_updated")
	pageUpdated       = mygo.NewEvent[string]("page_updated")
	databaseUpdated   = mygo.NewEvent[string]("database_updated")
	syncedBlockEvent  = mygo.NewEvent[string]("synced_block_updated")
	syncStatusEvent   = mygo.NewEvent[domain.SyncStatus]("sync_status_changed")
	syncConflictEvent = mygo.NewEvent[string]("sync_conflict")
	workspaceSwitched = mygo.NewEvent[string]("workspace_switched")
	taskProgressEvent = mygo.NewEvent[ports.TaskProgress]("task_progress")
)

// Events implements ports.EventPublisher by broadcasting on the mygo bus.
type Events struct{}

// New returns the publisher. Registration happens in the package's var block,
// so it runs before mygo.Bind sees the services.
func New() *Events { return &Events{} }

// TreeUpdated announces that page hierarchy or titles changed.
func (*Events) TreeUpdated() { _ = treeUpdated.Broadcast(true) }

// PageUpdated announces that a specific page's content changed.
func (*Events) PageUpdated(id string) { _ = pageUpdated.Broadcast(id) }

// DatabaseUpdated announces a database schema or row change.
func (*Events) DatabaseUpdated(id string) { _ = databaseUpdated.Broadcast(id) }

// SyncedBlockUpdated announces a canonical synced block change.
func (*Events) SyncedBlockUpdated(id string) { _ = syncedBlockEvent.Broadcast(id) }

// SyncStatusChanged announces a sync state change.
func (*Events) SyncStatusChanged(status domain.SyncStatus) {
	_ = syncStatusEvent.Broadcast(status)
}

// SyncConflict announces a conflict copy kept during a sync.
func (*Events) SyncConflict(name string) { _ = syncConflictEvent.Broadcast(name) }

// WorkspaceSwitched announces the workspace that is now active.
func (*Events) WorkspaceSwitched(id string) { _ = workspaceSwitched.Broadcast(id) }

// TaskProgress announces an export, backup or restore progress change.
func (*Events) TaskProgress(progress ports.TaskProgress) {
	_ = taskProgressEvent.Broadcast(progress)
}
