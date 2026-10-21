package ports

import "my-gotion/internal/domain"

// Index is the rebuildable query projection over the JSON files on disk. It
// answers tree, search, backlink and database-table queries; the files stay the
// source of truth, so the whole projection can be discarded and rebuilt.
type Index interface {
	UpsertPage(domain.PageDoc) error
	DeletePages(ids []string) error
	UpsertFTS(id, title, content string) error
	ReplacePageLinks(sourceID string, links []domain.PageLink) error
	GetBacklinks(pageID string) ([]domain.SearchResult, error)
	UpsertDatabase(domain.DatabaseDoc) error
	GetDatabaseViews(databaseID string) ([]domain.DatabaseView, error)
	DeleteDatabase(id string) error
	UpsertDatabaseRow(domain.DatabaseRow) error
	AllDatabaseRows() ([]domain.DatabaseRow, error)
	GetDatabaseRows(databaseID string, sortCol string, sortAsc bool) ([]domain.DatabaseRow, error)
	SearchPages(rawQuery string) ([]domain.SearchResult, error)
	GetPageTree() ([]domain.PageNode, error)
	ListTrash() ([]domain.PageNode, error)
	ListStarredPages() ([]domain.PageNode, error)
	ListTemplates() ([]domain.PageNode, error)
	RecordRecentPage(pageID string, accessedAt int64) error
	ListRecentPages(limit int) ([]domain.RecentPage, error)
	DescendantIDs(id string, liveOnly bool) ([]string, error)
	NextSiblingSortOrder(parentID string, after float64) (float64, bool, error)
	RebuildIndexFromDisk(pages []domain.PageDoc, databases []domain.DatabaseDoc) error
	MigrateSchema() error
	UserVersion() (int, error)
	SetUserVersion(v int) error
	Close() error
}
