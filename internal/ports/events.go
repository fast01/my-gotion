package ports

import "my-gotion/internal/domain"

// EventPublisher pushes change notifications to the delivery layer. The core
// names the events it emits; an adapter decides where they go.
type EventPublisher interface {
	TreeUpdated()
	PageUpdated(id string)
	DatabaseUpdated(id string)
	SyncedBlockUpdated(id string)
	SyncStatusChanged(status domain.SyncStatus)
	SyncConflict(name string)
	WorkspaceSwitched(id string)
	TaskProgress(progress TaskProgress)
}
