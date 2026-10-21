package ports

import (
	"time"

	"my-gotion/internal/domain"
)

// ConfigStore persists the sync configuration.
type ConfigStore interface {
	Load() (domain.SyncConfig, error)
	Save(domain.SyncConfig) error
}

// SyncController drives background synchronization. It mirrors the engine's
// public method set: callbacks in, status out.
type SyncController interface {
	SetStatusCallback(func(domain.SyncStatus))
	SetConflictCallback(func(string))
	SetPulledCallback(func([]string))
	GetStatus() domain.SyncStatus
	TestConnection(domain.SyncConfig) (time.Duration, error)
	Start()
	Pause()
	Resume()
	TriggerDebouncedSync()
	SyncNow() error
	Close()
}
