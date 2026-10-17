# Architecture Research — v1.1 Multi-Theme Capabilities

**Domain:** Local-First Notion Clone (Go + System Webview + Pure-Go SQLite + WebDAV Sync)  
**Researched:** 2026-10-17  
**Confidence:** HIGH  

---

## Standard Architecture

### System Overview

MyGotion adheres strictly to **Scheme 4 (Hybrid Storage Architecture)**:
1. **JSON Files on Disk (Single Source of Truth / SSOT):** All documents, databases, row records, and metadata reside under `data/` as human-readable, sync-friendly JSON files.
2. **SQLite (`cache.db` via pure-Go `modernc.org/sqlite`):** Purely a derived, disposable, fast projection cache and query accelerator (WAL mode, single writer, FTS5). If `cache.db` is deleted, it is 100% rebuilt from disk on next startup (`hydrate()` / `RebuildIndex()`).
3. **WebDAV Sync Engine:** Background debounced synchronizer (3s debounce, 60s poll) treating disk files as the sync baseline. Synchronizes `pages/`, `databases/`, and `assets/`.
4. **Desktop Host & UI Boundary:** Native host via `egoist/mygo` (zero cgo), exposing RPC bindings on `WorkspaceService` and events over an in-process JSON bridge to React 19 + TipTap 3.32 frontend.

```
┌────────────────────────────────────────────────────────────────────────────────────────┐
│                                 React Frontend (Webview)                               │
├────────────────────────────────────────────────────────────────────────────────────────┤
│  ┌───────────────────────┐  ┌───────────────────────┐  ┌────────────────────────────┐  │
│  │ PageTree / Favorites  │  │ TipTap Block Editor   │  │ Database Multi-Views       │  │
│  │ Recent / WorkspaceNav │  │ (11 new v1.1 nodes)   │  │ (Kanban, Calendar, Gallery)│  │
│  └───────────┬───────────┘  └───────────┬───────────┘  └─────────────┬──────────────┘  │
│              │                          │                            │                 │
│              └──────────────────────────┼────────────────────────────┘                 │
│                                         ▼                                              │
│                      Export / Import UI Modals & Progress Monitors                     │
├────────────────────────────────────────────────────────────────────────────────────────┤
│                     MyGo RPC Bridge & Event Bus (`src/mygo.ts`)                        │
├────────────────────────────────────────────────────────────────────────────────────────┤
│                                 Go WorkspaceService                                    │
│  ┌──────────────────┐  ┌──────────────────┐  ┌─────────────────┐  ┌──────────────────┐ │
│  │ Document Manager │  │ Database Manager │  │ Export / Import │  │ Workspace Engine │ │
│  │ (Pages / Links)  │  │ (Multi-Views)    │  │ (Stream/Zip/MD) │  │ (Multi-Root SSOT)│ │
│  └────────┬─────────┘  └────────┬─────────┘  └────────┬────────┘  └────────┬─────────┘ │
│           │                     │                     │                    │           │
│           └─────────────────────┴──────────┬──────────┴────────────────────┘           │
│                                            ▼                                           │
│                       Single Mutex Lock (`s.mu`) & Hydrate Pipeline                    │
├────────────────────────────────────────────┬───────────────────────────────────────────┤
│                                            ▼                                           │
│               ┌────────────────────────────────────────────────────────┐               │
│               │             Projection Cache (`cache.db`)              │               │
│               │     (pure-Go `modernc.org/sqlite` WAL, FTS5)           │               │
│               │  - pages_index (starred, workspace_id, is_template)    │               │
│               │  - database_views (persisted sorts/filters/groupings)  │               │
│               │  - page_links (mentions, syncedBlock links, pageLinks) │               │
│               │  - recent_pages (local LRU access history)             │               │
│               │  - pages_fts (FTS5 tokenizer across 11 node types)     │               │
│               └────────────────────────────────────────────────────────┘               │
├────────────────────────────────────────────────────────────────────────────────────────┤
│                                            ▼                                           │
│                        Local Storage Layer (SSOT on Filesystem)                        │
│   ~/.config/my-gotion/workspaces/<workspace-id>/ (or data/)                            │
│   ├── pages/<page-id>.json           (TipTap block JSON + row properties)              │
│   ├── databases/<db-id>.json         (Columns + Views array)                           │
│   ├── assets/<sha256>.<ext>          (Content-addressed images, PDF, video, audio)     │
│   └── sync_config.json               (Per-workspace WebDAV config)                     │
└────────────────────────────────────────────┬───────────────────────────────────────────┘
                                             ↕ WebDAV HTTP (PROPFIND / PUT / GET)
                                ┌─────────────────────────┐
                                │   Remote WebDAV Server  │
                                └─────────────────────────┘
```

---

### Component Responsibilities

| Component | Responsibility | Status | Implementation Details |
|---|---|---|---|
| **Database Store (`fs.DatabaseStore`)** | Atomic persistence of database schemas and views in `data/databases/<id>.json`. | MODIFIED | Extend `DatabaseDoc` to store `Views []DatabaseView`. |
| **Page Store (`fs.PageStore`)** | Atomic persistence of page docs, database rows, and templates in `data/pages/<id>.json`. | MODIFIED | Extend `PageDoc` with `Starred`, `IsTemplate`, `WorkspaceID`. |
| **SQLite Projection (`index.SQLiteIndex`)** | Rebuildable index for fast tree lookups, FTS5 search, backlinks, view filtering, and recent history. | MODIFIED | Add `database_views`, `recent_pages`, update `pages_index` columns and `ExtractContent`. |
| **Workspace Service (`storage.WorkspaceService`)** | Concurrency control (`s.mu`), RPC endpoints, coordinate index rebuilding and WebDAV touch triggers. | MODIFIED | Add methods for Views CRUD, Export/Import, Favorites, Workspaces. |
| **Export/Import Engine (`internal/export`)** | Markdown/HTML tree exports, markdown ingestion into TipTap AST, workspace zip backup/restore. | NEW | Go-side streaming processing in background goroutines to prevent UI freezing. |
| **Workspace Manager (`internal/workspace`)** | Multi-workspace switcher, config registry, and path resolution for independent data roots. | NEW | Registry of workspaces; switches active root and reinits `WorkspaceService`. |
| **TipTap Extension Suite** | Node schemas, renderers, keyboard shortcuts, and serializers for 11 new node types. | NEW | React/TipTap extensions registered in `src/components/editor/extensions.ts`. |
| **Database Multi-View Components** | Kanban (drag-and-drop grouped cards), Calendar (month/week grid), Gallery (visual cards). | NEW | Rendered in `src/components/database/views/` driven by TanStack Query + TanStack Table core models. |

---

## 1. Database Advanced Views & Saved Views

### 1.1 Where Saved Views Live in JSON SSOT
Saved database views **MUST live inside `DatabaseDoc`** (`data/databases/<id>.json`), NOT in separate files:
- **Atomicity & Sync Safety:** A database view is intrinsically coupled to the database's schema (referencing specific column IDs for grouping, sorting, filtering, and visibility). If views were stored in separate files, WebDAV sync could pull a view referencing a column that does not exist or was deleted, leading to partial-state synchronization bugs.
- **Simplicity:** A database document is small (<50 KB even with hundreds of views). Saving views directly inside `data/databases/<id>.json` guarantees atomic writes via temp-file rename (`atomic.WriteFile`).

```go
// internal/storage/fs/database_store.go

type ViewType string

const (
    ViewTypeTable    ViewType = "table"
    ViewTypeKanban   ViewType = "kanban"
    ViewTypeCalendar ViewType = "calendar"
    ViewTypeGallery  ViewType = "gallery"
)

type ViewSort struct {
    ColumnID  string `json:"columnId"`
    Desc      bool   `json:"desc"`
}

type ViewFilter struct {
    ColumnID  string `json:"columnId"`
    Operator  string `json:"operator"` // "equals", "contains", "is_empty", "is_not_empty", "gt", "lt"
    Value     any    `json:"value"`
}

type DatabaseView struct {
    ID             string       `json:"id"`
    Name           string       `json:"name"`
    Type           ViewType     `json:"type"`
    Sorts          []ViewSort   `json:"sorts"`
    Filters        []ViewFilter `json:"filters"`
    GroupByColumnID string       `json:"groupByColumnId,omitempty"` // Required for Kanban (Select col)
    DateColumnID    string       `json:"dateColumnId,omitempty"`    // Required for Calendar (Date col)
    CoverColumnID   string       `json:"coverColumnId,omitempty"`   // Optional for Gallery card preview
    VisibleColumns []string     `json:"visibleColumns,omitempty"`  // Column IDs to display
}

type DatabaseDoc struct {
    ID        string         `json:"id"`
    Title     string         `json:"title"`
    Columns   []ColumnDef    `json:"columns"`
    Views     []DatabaseView `json:"views"` // NEW in v1.1
    RowIDs    []string       `json:"rowIds"`
    CreatedAt int64          `json:"createdAt"`
    UpdatedAt int64          `json:"updatedAt"`
}
```

### 1.2 Modeling, Indexing, and Querying
- **SQLite Projection Schema:**
  ```sql
  CREATE TABLE IF NOT EXISTS database_views (
      id TEXT PRIMARY KEY,
      database_id TEXT NOT NULL,
      name TEXT NOT NULL,
      type TEXT NOT NULL,
      config_json TEXT NOT NULL,
      sort_order REAL NOT NULL DEFAULT 0,
      updated_at INTEGER NOT NULL,
      FOREIGN KEY(database_id) REFERENCES databases_index(id) ON DELETE CASCADE
  );
  CREATE INDEX IF NOT EXISTS idx_db_views ON database_views(database_id);
  ```
- **Indexing on Rebuild:** During `RebuildIndexFromDisk`, after inserting into `databases_index`, the indexer iterates over `db.Views` and populates `database_views`. If `len(db.Views) == 0`, a default "Default Table" view is synthesized and persisted.
- **Frontend vs Backend Querying:**
  - Filtering and sorting for small to medium databases (< 5,000 rows) can execute client-side via TanStack Table models.
  - To maintain instant performance with large databases, `WorkspaceService.GetDatabaseRowsFiltered(databaseID string, viewID string)` evaluates filters and sorts dynamically inside SQLite using json extraction (`json_extract(properties_json, '$.' || ?)`), falling back to raw row sets if viewID is empty.

---

## 2. Export, Import, and Workspace Zip Backups

### 2.1 Non-Blocking Architecture (Go Streaming vs Frontend)
Exporting hundreds of pages to Markdown/HTML, parsing large Markdown files, or packaging workspace zip archives **MUST execute on the Go backend**, never on the frontend Webview thread:
1. **Webview Memory & UI Thread Isolation:** A webview running in an OS browser process (WebKitGTK, WKWebView, WebView2) will drop frames or crash under memory pressure if tasked with reading hundreds of megabytes of attachments and generating a zip.
2. **Go Concurrency:** Go handles filesystem I/O, zip compression (`archive/zip`), and AST transformation with zero UI overhead via goroutines.
3. **Progress Reporting:** Operations stream progress events through `mygo.NewEvent[ProgressPayload]("task_progress")`, enabling smooth progress bars and cancellation in React.

```
Frontend                           Go Backend (WorkspaceService)
   │                                       │
   ├── StartExport(opts) ─────────────────►│ Spawn goroutine
   │◄── "task_started" (taskID) ───────────┤ Return immediately
   │                                       │
   │◄── Event: "task_progress" (45%) ──────┼── Iterate pages / stream zip
   │◄── Event: "task_progress" (90%) ──────┼── Write to disk
   │◄── Event: "task_completed" (path) ────┤ Close writer
   │                                       │
```

### 2.2 Storage Locations & Sync Interaction
- **Zip Backup Destination:**
  - Backups must **NEVER be written into `data/pages`, `data/databases`, or `data/assets`**.
  - Writing zip files inside synced folders triggers false positives in the WebDAV sync engine, wasting bandwidth and triggering mass-deletion alarms.
  - **Location:** The user selects a target via native OS save dialog, or the system defaults to `~/.config/my-gotion/backups/workspace-backup-<timestamp>.zip` (outside the synced root).
- **Importing Markdown / Zip:**
  - **Zip Restore:**
    1. Pauses the sync engine (`s.syncEngine.Stop()`).
    2. Acquires `s.mu.Lock()`.
    3. Extracts pages, databases, and assets directly to disk temp folders, validates UUIDs, and atomically swaps.
    4. Calls `s.hydrate()` / `s.RebuildIndex()`.
    5. Calls `s.touch()` to schedule a WebDAV sync reconciliation.
    6. Releases lock and restarts sync.
  - **Markdown Import:** Go parses Markdown AST, translates headings/lists/tables/callouts into TipTap JSON nodes, writes `<new-uuid>.json` into `data/pages/`, indexes via `s.indexPage(doc)`, and emits `TreeUpdated`.

---

## 3. Advanced TipTap Node Types & Projection Indexing

### 3.1 Node Specifications (TipTap JSON Schema)
All new nodes follow existing TipTap conventions (`group: "block"`, `draggable: true`, unique UUID in attrs).

| Node Type | Category | Schema Attributes (`attrs`) | Content Model |
|---|---|---|---|
| `embed` | Block | `{ src: string, service: "generic"\|"youtube"\|"codepen", caption?: string }` | Leaf (none) |
| `bookmark` | Block | `{ url: string, title?: string, description?: string, icon?: string, cover?: string }` | Leaf (none) |
| `pdf` | Block | `{ src: string, name: string, size: number }` | Leaf (none) |
| `video` | Block | `{ src: string, caption?: string, controls: boolean }` | Leaf (none) |
| `audio` | Block | `{ src: string, title?: string, duration?: number }` | Leaf (none) |
| `tableOfContents` | Block | `{ maxDepth: number }` | Dynamic (rendered on client from headings) |
| `columnList` | Layout | `{}` | `column+` |
| `column` | Layout | `{ width: number }` | `block+` |
| `syncedBlock` | Container | `{ syncId: string }` | `block+` |
| `mention` | Inline | `{ id: string, label: string, type: "user"\|"date"\|"page" }` | Inline leaf |
| `mathBlock` | Block | `{ latex: string }` | Leaf (text editing in node view) |
| `mathInline` | Inline | `{ latex: string }` | Inline leaf |
| `mermaid` | Block | `{ code: string, caption?: string }` | Leaf (text editing in node view) |

### 3.2 Plain-Text Extraction for FTS (`ExtractContent`)
The Go tokenizer in `internal/storage/index/sqlite_index.go` (`ExtractContent(blocks json.RawMessage)`) MUST be extended so full-text search indexes the human-meaningful text within these nodes:
- `bookmark`: Index `title`, `description`, and `url`.
- `pdf`, `video`, `audio`: Index `name`, `title`, and `caption`.
- `mathBlock`, `mathInline`: Index the `latex` source formula.
- `mermaid`: Index the raw `code` and `caption`.
- `mention`: Index the `label`.
- `columnList`, `column`, `syncedBlock`: Transparently recurse into child `content` blocks.

```go
// Extracted additions to internal/storage/index/sqlite_index.go
case "bookmark":
    appendAttrText("title", "description", "url")
case "mathBlock", "mathInline":
    appendAttrText("latex")
case "mermaid":
    appendAttrText("code", "caption")
case "mention":
    appendAttrText("label")
case "pdf", "video", "audio":
    appendAttrText("name", "title", "caption")
```

### 3.3 Page Links & Graph Projection Changes
The `page_links` table currently tracks wiki-style `[[Page Links]]` via `type: "pageLink"`.
In v1.1, two new node types establish relational links:
1. `mention` (where `attrs.type == "page"`): Must be extracted as a target link in `ExtractContent` and recorded in `page_links`.
2. `syncedBlock`: References content shared across pages.
   - We extend `page_links` with a `kind` column to differentiate direct links, mentions, and synced block transclusions:
   ```sql
   ALTER TABLE page_links ADD COLUMN kind TEXT NOT NULL DEFAULT 'link';
   -- kind IN ('link', 'mention', 'synced_block')
   ```
   - This ensures `GetBacklinks(pageID)` returns both direct page links and mention/transclusion contexts with appropriate visual badges.

---

## 4. Organization: Templates, Favorites, Recent, Multi-Workspace

### 4.1 Schema & Storage Layout

#### A. Templates & Favorites
- **Single Source of Truth (Disk):** Must reside in `PageDoc` (`data/pages/<id>.json`), ensuring they sync seamlessly across devices via existing WebDAV sync:
  ```go
  type PageDoc struct {
      // Existing fields
      ID          string          `json:"id"`
      ParentID    string          `json:"parentId,omitempty"`
      Title       string          `json:"title"`
      SortOrder   float64         `json:"sortOrder"`
      DatabaseID  string          `json:"databaseId,omitempty"`
      Properties  json.RawMessage `json:"properties,omitempty"`
      Blocks      json.RawMessage `json:"blocks,omitempty"`
      TrashedAt   int64           `json:"trashedAt,omitempty"`
      CreatedAt   int64           `json:"createdAt"`
      UpdatedAt   int64           `json:"updatedAt"`

      // v1.1 Additions
      Starred     bool            `json:"starred,omitempty"`
      IsTemplate  bool            `json:"isTemplate,omitempty"`
  }
  ```
- **Projection (`pages_index`):**
  Add columns to `pages_index`: `starred INTEGER DEFAULT 0`, `is_template INTEGER DEFAULT 0`.
  Fast queries: `GetStarredPages()`, `GetTemplates()`.

#### B. Recent Pages (Local History)
- **Local-Only Distinction:** Recent access history is inherently **device-local** and session-dependent. Storing recent timestamps inside `PageDoc` would trigger constant WebDAV syncing, merge conflicts, and dirty timestamps across machines.
- **SQLite Storage:**
  ```sql
  CREATE TABLE IF NOT EXISTS recent_pages (
      page_id TEXT PRIMARY KEY,
      accessed_at INTEGER NOT NULL,
      FOREIGN KEY(page_id) REFERENCES pages_index(id) ON DELETE CASCADE
  );
  CREATE INDEX IF NOT EXISTS idx_recent_pages_accessed ON recent_pages(accessed_at DESC);
  ```
- **Lifecycle:** Updated when a user loads a page (`RecordPageAccess(id)`). Trimmed to the 50 most recent pages. Not included in WebDAV sync.

#### C. Multi-Workspace Architecture
- **Directory Layout:**
  Instead of hardcoding a single `data/` directory, each workspace is an isolated root directory containing its own SSOT and projection:
  ```
  ~/.config/my-gotion/
  ├── workspaces.json               # Registry of workspaces (id, name, path, active)
  └── workspaces/
      ├── default/
      │   ├── pages/
      │   ├── databases/
      │   ├── assets/
      │   ├── cache.db              # Isolated SQLite projection
      │   ├── sync_config.json      # Isolated WebDAV credentials
      │   └── sync_meta.json
      └── workspace-work/
          ├── pages/
          ├── ...
  ```
- **Switching Workspaces:**
  `WorkspaceService.SwitchWorkspace(workspaceID string)`:
  1. Closes current service (`s.Close()`), stopping sync engine and closing SQLite handle.
  2. Reinitializes `NewWorkspaceService(workspacePath, dbPath)`.
  3. Re-hydrates index and starts isolated sync engine.
  4. Emits `WorkspaceSwitched` event to frontend; React queries invalidate all cache.

### 4.2 Migration Path for Existing Data
1. **Zero Data Loss:** On startup, if `~/.config/my-gotion/workspaces.json` is missing, the system automatically creates a "Personal" workspace pointing to the existing working directory (`./data`).
2. **Backward Compatibility:** All new fields on `PageDoc` and `DatabaseDoc` use `omitempty`. Existing files without these fields parse without error.
3. **Cache Version Migration:** Increment `PRAGMA user_version` to `2`.
   - `migrateUserVersion2`: Runs `ALTER TABLE pages_index ADD COLUMN starred INTEGER DEFAULT 0;` and `ALTER TABLE pages_index ADD COLUMN is_template INTEGER DEFAULT 0;`.

---

## 5. API Additions & Database Schema

### 5.1 New Bound Methods on WorkspaceService

```go
// --- Database Views ---
func (s *WorkspaceService) CreateDatabaseView(dbID string, view fs.DatabaseView) error
func (s *WorkspaceService) UpdateDatabaseView(dbID string, view fs.DatabaseView) error
func (s *WorkspaceService) DeleteDatabaseView(dbID, viewID string) error

// --- Organization: Favorites & Templates ---
func (s *WorkspaceService) SetPageStarred(id string, starred bool) error
func (s *WorkspaceService) GetStarredPages() ([]index.PageNode, error)
func (s *WorkspaceService) SetPageAsTemplate(id string, isTemplate bool) error
func (s *WorkspaceService) GetTemplates() ([]index.PageNode, error)
func (s *WorkspaceService) CreatePageFromTemplate(templateID, parentID, title string) (fs.PageDoc, error)

// --- Organization: Recent Pages ---
func (s *WorkspaceService) RecordPageAccess(id string) error
func (s *WorkspaceService) GetRecentPages(limit int) ([]index.SearchResult, error)

// --- Multi-Workspace ---
func (s *WorkspaceService) ListWorkspaces() ([]WorkspaceInfo, error)
func (s *WorkspaceService) CreateWorkspace(name, path string) (WorkspaceInfo, error)
func (s *WorkspaceService) SwitchWorkspace(workspaceID string) error

// --- Export & Import ---
func (s *WorkspaceService) ExportPageTree(pageID, format string, targetPath string) error // format: "markdown" | "html"
func (s *WorkspaceService) ExportWorkspaceZip(targetPath string) error
func (s *WorkspaceService) ImportMarkdown(parentID string, filePath string) (fs.PageDoc, error)
func (s *WorkspaceService) ImportWorkspaceZip(zipPath string) error
```

### 5.2 New Events
- `DatabaseViewUpdated = mygo.NewEvent[string]("database_view_updated")`
- `FavoritesUpdated = mygo.NewEvent[bool]("favorites_updated")`
- `WorkspaceSwitched = mygo.NewEvent[string]("workspace_switched")`
- `TaskProgress = mygo.NewEvent[TaskProgressPayload]("task_progress")`

### 5.3 Complete SQLite Schema Additions

```sql
-- Migration check via PRAGMA user_version

-- 1. Database Views
CREATE TABLE IF NOT EXISTS database_views (
    id TEXT PRIMARY KEY,
    database_id TEXT NOT NULL,
    name TEXT NOT NULL,
    type TEXT NOT NULL,
    config_json TEXT NOT NULL,
    sort_order REAL NOT NULL DEFAULT 0,
    updated_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_db_views ON database_views(database_id);

-- 2. Page Index Flags
ALTER TABLE pages_index ADD COLUMN starred INTEGER NOT NULL DEFAULT 0;
ALTER TABLE pages_index ADD COLUMN is_template INTEGER NOT NULL DEFAULT 0;
CREATE INDEX IF NOT EXISTS idx_pages_starred ON pages_index(starred) WHERE starred = 1;
CREATE INDEX IF NOT EXISTS idx_pages_template ON pages_index(is_template) WHERE is_template = 1;

-- 3. Recent Pages (Local-only cache)
CREATE TABLE IF NOT EXISTS recent_pages (
    page_id TEXT PRIMARY KEY,
    accessed_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_recent_pages_accessed ON recent_pages(accessed_at DESC);

-- 4. Page Links Kind
ALTER TABLE page_links ADD COLUMN kind TEXT NOT NULL DEFAULT 'link';
```

---

## 6. Recommended Project Structure Changes

```
my-gotion/
├── internal/
│   ├── export/                      # NEW: Non-blocking export/import & zip handlers
│   │   ├── markdown_export.go       # Page tree to Markdown files & asset bundling
│   │   ├── markdown_import.go       # Markdown parsing to TipTap JSON AST
│   │   ├── html_export.go           # Static HTML site generator with embedded CSS
│   │   └── zip_backup.go            # Streaming archive/zip backup and restore
│   ├── storage/
│   │   ├── fs/
│   │   │   ├── database_store.go    # MODIFIED: DatabaseView schemas
│   │   │   ├── page_store.go        # MODIFIED: Starred & IsTemplate attributes
│   │   │   └── workspace_store.go   # NEW: Multi-workspace registry
│   │   ├── index/
│   │   │   └── sqlite_index.go      # MODIFIED: views table, recent_pages, extractContent
│   │   ├── service.go               # MODIFIED: Service lifecycle & multi-workspace
│   │   ├── views.go                 # NEW: Database view CRUD bindings
│   │   └── organization.go          # NEW: Favorites, templates, recent bindings
│   └── sync/
│       └── folder.go                # Sync rules (remains pages, databases, assets)
├── src/
│   ├── components/
│   │   ├── database/
│   │   │   ├── DatabaseView.tsx     # MODIFIED: View tab switcher
│   │   │   └── views/               # NEW: Advanced view implementations
│   │   │       ├── KanbanView.tsx   # Drag-and-drop grouped cards (@dnd-kit)
│   │   │       ├── CalendarView.tsx # Month / week grid based on Date column
│   │   │       ├── GalleryView.tsx  # Grid cards with image/cover previews
│   │   │       └── ViewSettings.tsx # Filter, Sort, Group-By configuration popover
│   │   ├── editor/
│   │   │   ├── extensions.ts        # MODIFIED: Registration of 11 new extensions
│   │   │   └── nodes/               # NEW: TipTap React node views
│   │   │       ├── EmbedNode.tsx
│   │   │       ├── BookmarkNode.tsx
│   │   │       ├── MediaNode.tsx    # PDF, Audio, Video with native playback
│   │   │       ├── ColumnsNode.tsx  # 2/3 column layout container
│   │   │       ├── SyncedBlock.tsx  # Shared block transclusion renderer
│   │   │       ├── MathNode.tsx     # KaTeX math formula block & inline
│   │   │       └── MermaidNode.tsx  # Mermaid diagram live renderer
│   │   ├── navigation/
│   │   │   ├── FavoritesSection.tsx # NEW: Pinned starred pages in sidebar
│   │   │   ├── WorkspaceSelect.tsx  # NEW: Workspace switcher dropdown
│   │   │   └── RecentModal.tsx      # NEW: Quick navigation over recent pages
│   │   └── modals/
│   │       ├── ExportModal.tsx      # NEW: Progress dialog for HTML/MD/Zip export
│   │       └── ImportModal.tsx      # NEW: Drag-and-drop Markdown/Zip importer
│   └── mygo.ts                      # Generated RPC bindings
```

---

## 7. Migration & Sync-Safety Analysis

### 7.1 WebDAV Sync Safety Guardrails
1. **SSOT File Integrity:**
   - Saved views in `DatabaseDoc` and flags (`starred`, `isTemplate`) in `PageDoc` stay 100% inside `databases/<id>.json` and `pages/<id>.json`.
   - No new folders are added to the WebDAV sync list. The existing sync engine rules in `internal/sync/folder.go` (`syncedFolders = []folderSpec{ pages, databases, assets }`) remain completely untouched and stable.
2. **Conflict Resolution Resilience:**
   - If two devices simultaneously edit views in a database or change page properties, the existing conflict mechanism (`<id>.conflict-<device>.json`) preserves both copies without data loss.
   - The conflict copy is not pushed to the server and alerts the user via the `SyncConflict` event.
3. **Index Disposable Guarantee:**
   - Any client machine pulling updated `databases/` or `pages/` files through WebDAV triggers `s.onSyncPulled(changed)`, invoking `RebuildIndex()`.
   - The rebuild parses the updated view definitions and flags, updating `database_views` and `pages_index` automatically.

### 7.2 Cache Wipe & Rebuild Integrity
- Wiping `cache.db` at any time results in a clean recreation.
- `hydrate()` invokes `RebuildIndexFromDisk()`.
- Views are re-projected from `DatabaseDoc.Views`.
- `starred` and `is_template` are re-projected from `PageDoc`.
- `recent_pages` is cleared (acceptable since it is non-critical ephemeral navigation state).

---

## 8. Suggested Build Order & Dependencies

```
Wave 1: Foundation & Core Storage Extensions (Storage & Schema Layer)
   │
   ├── Phase 1.1: Storage Schema & Index Migrations
   │   - Update fs.PageDoc (Starred, IsTemplate) and fs.DatabaseDoc (Views)
   │   - Run SQLite schema migrations in index/sqlite_index.go (user_version 2)
   │   - Update ExtractContent for all 11 new node types and mention links
   │   - Tests: Round-trip persistence and RebuildIndex verification
   │
Wave 2: Organization & Editor Extensions (Parallel Tracks)
   │
   ├── Phase 1.2: Organization Core
   │   - Favorites & Templates Go endpoints and sidebar UI sections
   │   - Recent pages tracking (RecordPageAccess & RecentModal)
   │   - Multi-workspace root isolation and workspace switcher
   │
   ├── Phase 1.3: Advanced TipTap Editor Nodes
   │   - Add KaTeX math, Mermaid diagrams, Embed, Bookmark, Media (PDF/Video/Audio)
   │   - Add Column layout (columnList, column) and Synced Blocks
   │   - Page mentions integration with backlinks projection
   │
Wave 3: Database Advanced Views
   │
   ├── Phase 1.4: Multi-View System
   │   - View model CRUD endpoints on WorkspaceService
   │   - Kanban View: Group-by select column, drag-and-drop state updates
   │   - Calendar View: Date column mapping, monthly/weekly view
   │   - Gallery View: Grid layout with cover previews
   │   - View switcher bar with saved filter and sort persistence
   │
Wave 4: Data Portability & Polish
   │
   └── Phase 1.5: Export, Import & Backup
       - Go streaming Markdown and HTML tree exporter
       - Markdown to TipTap AST parser and page importer
       - Full workspace zip backup & restore engine
       - Progress events and frontend status modals
```

---

## Sources
- `internal/storage/fs/page_store.go`, `database_store.go` (SSOT disk file schemas)
- `internal/storage/index/sqlite_index.go` (SQLite projection & FTS5 indexing)
- `internal/storage/service.go`, `pages.go`, `databases.go`, `rebuild.go` (Workspace service locking & rebuild pipeline)
- `internal/sync/engine.go`, `folder.go` (WebDAV sync engine & folder specs)
- `src/components/database/DatabaseView.tsx` (TanStack Table & view state patterns)
- `src/components/editor/extensions.ts` (TipTap node registration & schema definitions)
- TipTap Documentation: Node Views, Content Expressions, and Attributes (TipTap v3)
- TanStack Table Documentation: Multi-model sorting, filtering, and grouping
