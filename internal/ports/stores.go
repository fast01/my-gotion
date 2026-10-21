// Package ports declares the interfaces the application core depends on. The
// core never imports an adapter: it holds these interfaces, and the
// composition root supplies the implementations.
package ports

import "my-gotion/internal/domain"

// PageStore persists page documents.
type PageStore interface {
	SavePage(domain.PageDoc) error
	LoadPage(id string) (domain.PageDoc, error)
	ListPages() ([]domain.PageDoc, error)
	DeletePage(id string) error
}

// DatabaseStore persists database definitions.
type DatabaseStore interface {
	SaveDatabase(domain.DatabaseDoc) error
	LoadDatabase(id string) (domain.DatabaseDoc, error)
	ListDatabases() ([]domain.DatabaseDoc, error)
	DeleteDatabase(id string) error
}

// SyncedStore persists canonical synced block documents.
type SyncedStore interface {
	SaveSyncedBlock(domain.SyncedBlockDoc) error
	LoadSyncedBlock(id string) (domain.SyncedBlockDoc, error)
	DeleteSyncedBlock(id string) error
}

// AssetStore stores content-addressed files such as pasted images.
type AssetStore interface {
	SaveAsset(filename string, content []byte) (string, error)
	AssetsDir() string
}

// AssetServer publishes the asset directory over loopback HTTP.
type AssetServer interface {
	BaseURL() string
	Close() error
}
