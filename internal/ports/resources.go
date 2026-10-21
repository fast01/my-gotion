package ports

// Resources is the live adapter set one workspace root owns. Switching
// workspaces opens a fresh set and swaps it in.
type Resources struct {
	BaseDir     string
	Pages       PageStore
	Databases   DatabaseStore
	Synced      SyncedStore
	Assets      AssetStore
	AssetServer AssetServer
	Index       Index
	Sync        SyncController
	Config      ConfigStore
	Renderer    Renderer
}

// Close releases the resources shared by every bound call.
func (r Resources) Close() {
	r.Sync.Close()
	_ = r.AssetServer.Close()
	_ = r.Index.Close()
}

// ResourcesFactory opens the adapter set rooted at a workspace directory. It
// is the seam the core uses to switch workspaces without knowing an adapter.
type ResourcesFactory interface {
	Open(baseDir, dbPath string) (Resources, error)
}
