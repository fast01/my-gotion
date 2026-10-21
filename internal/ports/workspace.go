package ports

// WorkspaceInfo describes one registered workspace as the UI sees it.
type WorkspaceInfo struct {
	ID string `json:"id"`
	// Name is the display name shown in the workspace switcher.
	Name string `json:"name"`
	// Path is the absolute workspace root that holds pages/, databases/,
	// assets/ and its own cache.db and sync configuration.
	Path string `json:"path"`
	// Active marks the workspace the service currently serves.
	Active    bool  `json:"active"`
	CreatedAt int64 `json:"createdAt"`
}

// WorkspaceEntry is one persisted row of workspaces.json. Active is derived
// from the registry's activeId, so it is not stored per entry.
type WorkspaceEntry struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Path      string `json:"path"`
	CreatedAt int64  `json:"createdAt"`
}

// WorkspaceRegistry is the persisted list of workspaces and the active one.
type WorkspaceRegistry struct {
	ActiveID string           `json:"activeId"`
	Items    []WorkspaceEntry `json:"items"`
}

// WorkspaceStore persists the workspace registry, which lives in the user's
// config directory rather than in any workspace.
type WorkspaceStore interface {
	Load() (WorkspaceRegistry, error)
	Save(WorkspaceRegistry) error
	CreateDir(id string) (string, error)
	SamePath(a, b string) bool
}
