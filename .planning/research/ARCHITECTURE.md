# Architecture Research

**Domain:** Local-First Notion Clone (Go + System Webview + Pure-Go SQLite + WebDAV Sync)
**Researched:** 2026-10-15
**Confidence:** HIGH

---

## Standard Architecture

MyGotion follows **Scheme 4 (Hybrid Storage Architecture)**: an independent human-readable file storage layer acts as the single source of truth (SSOT), while a pure-Go embedded SQLite database (`modernc.org/sqlite`) serves as a derived projection, query accelerator, and full-text search (FTS5) index.

The application spans two execution boundaries:
1. **Desktop Host (Go Runtime via `egoist/mygo`)**: Manages the local filesystem SSOT, pure-Go SQLite projections, file change watchers, WebDAV sync orchestration, and native OS assets/dialogs.
2. **Frontend UI (System Webview via React + Tailwind + Vite)**: Renders the block editor workspace, page hierarchy sidebar, database table views, and sync status indicators, communicating with Go over typed RPC and event streams (`src/mygo.ts`).

### System Overview

```
┌────────────────────────────────────────────────────────────────────────────────────────┐
│                                 React Frontend (Webview)                               │
├────────────────────────────────────────────────────────────────────────────────────────┤
│  ┌──────────────────┐  ┌──────────────────┐  ┌──────────────────┐  ┌────────────────┐  │
│  │ PageTree Sidebar │  │ BlockTree Editor │  │ Table View (Grid)│  │ Sync Status Bar│  │
│  └────────┬─────────┘  └────────┬─────────┘  └────────┬─────────┘  └───────┬────────┘  │
│           │                     │                     │                    │           │
│  ┌────────┴─────────────────────┴─────────────────────┴────────────────────┴────────┐  │
│  │                    Zustand Application State Stores                              │  │
│  │         (workspaceStore, documentStore, databaseStore, syncStore)                │  │
│  └───────────────────────────────────┬──────────────────────────────────────────────┘  │
│                                      │                                                 │
├──────────────────────────────────────┼─────────────────────────────────────────────────┤
│            MyGo RPC Bridge (mygo-runtime / JSON-RPC + Event Bus)                       │
│                   Typed generated client: `src/mygo.ts`                                │
├──────────────────────────────────────┼─────────────────────────────────────────────────┤
│                                      ▼                                                 │
│  ┌──────────────────────────────────────────────────────────────────────────────────┐  │
│  │                           Go Service Layer (`egoist/mygo`)                       │  │
│  │  ┌──────────────────┐ ┌──────────────────┐ ┌──────────────────┐ ┌─────────────┐  │  │
│  │  │ WorkspaceService │ │ DocumentService  │ │ DatabaseService  │ │ SyncService │  │  │
│  │  └────────┬─────────┘ └────────┬─────────┘ └────────┬─────────┘ └──────┬──────┘  │  │
│  │           │                    │                    │                  │         │  │
│  │  ┌────────┴────────────────────┴────────────────────┴──────────────────┴──────┐  │  │
│  │  │           Projection Indexer Pipeline & Event Dispatcher                   │  │  │
│  │  └─────────────────────────────┬───────────────────────────────┬──────────────┘  │  │
│  └────────────────────────────────┼───────────────────────────────┼─────────────────┘  │
├───────────────────────────────────┼───────────────────────────────┼────────────────────┤
│                                   ▼                               ▼                    │
│  ┌──────────────────────────────────────────────┐  ┌────────────────────────────────┐  │
│  │       Projection Cache (`cache.db`)          │  │ WebDAV Incremental Sync Engine │  │
│  │     (pure-Go `modernc.org/sqlite`)           │  │ (Debounced Queue 3-5s, ETags,  │  │
│  │  - Pages Index & Tree Hierarchy              │  │  StorageProvider interface)    │  │
│  │  - Database Row/Column Virtual Index         │  └───────────────┬────────────────┘  │
│  │  - FTS5 Full-Text Search Tokenizer           │                  │                   │
│  └──────────────────────────────────────────────┘                  │                   │
├────────────────────────────────────────────────────────────────────┼───────────────────┤
│                                                                    ▼                   │
│  ┌──────────────────────────────────────────────────────────────────────────────────┐  │
│  │               Local Storage Layer (Single Source of Truth - SSOT)                │  │
│  │   data/                                                                          │  │
│  │   ├── pages/<page-id>.json           (Block tree document files)                 │  │
│  │   ├── databases/<db-id>.json         (Database schemas and records)              │  │
│  │   └── assets/<hash>.<ext>            (Images and binary attachments)             │  │
│  └──────────────────────────────────────────────────────────────────────────────────┘  │
└────────────────────────────────────────────────────────────────────────────────────────┘
                                      ↕ (HTTP/WebDAV PROPFIND / PUT / GET)
                         ┌───────────────────────────┐
                         │   Remote WebDAV Server    │
                         │ (Nextcloud / Jianguoyun)  │
                         └───────────────────────────┘
```

---

### Component Responsibilities

| Component | Responsibility | Typical Implementation |
|-----------|----------------|------------------------|
| **Document File Storage (SSOT)** | Persists page hierarchy, block tree nodes, and database schemas as individual JSON files on disk. Zero corruption propagation; Git/WebDAV-friendly. | Formatted JSON files with atomic temp-file write + rename (`atomic.WriteFile`). |
| **Asset Storage** | Stores binary files, pictures, and attachments decoupled from page JSON to keep document files lightweight. | Content-addressable or UUID file paths (`data/assets/<hash>.<ext>`) served via custom MyGo scheme (`mygo-asset://`). |
| **Projection & Query Layer** | Fast read cache for tree navigation, breadcrumbs, multi-column database filtering/sorting, and cross-workspace search. Disposable and re-buildable from SSOT at any time. | Embedded SQLite via pure-Go `modernc.org/sqlite` with WAL mode and FTS5 enabled. |
| **Projection Indexer** | Consumes disk write notifications and remote sync download events to incrementally update the SQLite projection tables. | In-process Go worker pool subscribing to local write hooks and WebDAV ingestion events. |
| **WebDAV Sync Engine** | Debounced upload of modified local files, remote change detection via `PROPFIND` (ETag / mtime), download of new files, and branching conflict copies (`<id>.conflict-<device>.json`). | Go background engine using `golang.org/x/net/webdav` client abstraction behind a pluggable `StorageProvider` interface. |
| **MyGo IPC & Event Bridge** | Exposes Go domain services to the React frontend with end-to-end TypeScript types and pushes real-time system events (sync status, remote edits). | `mygo.Bind(...)` services + `mygo.NewEvent[T](...)` event channels with generated client `src/mygo.ts`. |
| **Frontend Application State** | Client-side reactive state management handling optimistic UI updates, block navigation, active page context, and modal states. | Zustand stores (`workspaceStore`, `documentStore`, `databaseStore`, `syncStore`). |
| **Block Editor Workspace** | Block-level rich-text editor supporting slash command (`/`), block-level drag handle, indentation/nesting, and block type transformations. | TipTap / ProseMirror or BlockSuite customized block tree rendered with React & Tailwind CSS. |
| **Table View Component** | Multi-attribute relational database view with custom column types (text, select, date, checkbox) and instant SQL-accelerated sorting and filtering. | Virtualized table grid (TanStack Table or custom virtual list) querying Go `DatabaseService`. |

---

## Recommended Project Structure

```
my-gotion/
├── main.go                       # MyGo desktop app entry: window creation, service bindings, event loop
├── go.mod                        # Go module dependencies (modernc.org/sqlite, etc.)
├── go.sum
├── mygo.config.ts                # MyGo application metadata, build config, window settings
├── package.json                  # Frontend scripts, UI dependencies (React, Zustand, Tailwind)
├── vite.config.ts                # Vite bundler configuration
├── tsconfig.json                 # TypeScript compiler options
├── index.html                    # Root HTML document loaded by system webview
│
├── cmd/                          # CLI tooling and standalone index rebuild tools
│   └── reindex/                  # Diagnostic tool to wipe & rebuild cache.db from data/
│       └── main.go
│
├── internal/                     # Go internal backend packages
│   ├── app/                      # Application lifecycle, config paths, directories bootstrap
│   │   ├── app.go
│   │   └── paths.go              # OS-dependent data paths (~/.config/my-gotion or portable data/)
│   ├── model/                    # Core domain structs (Block, Page, Database, Column, Row)
│   │   ├── block.go              # Block tree schema with JSON serialization tags
│   │   ├── document.go           # Page metadata and block list
│   │   ├── database.go           # Database schema, Column types, Row properties
│   │   └── sync.go               # SyncState, FileManifest, ConflictInfo
│   ├── storage/                  # Single Source of Truth (SSOT) disk operations
│   │   ├── fs_storage.go         # Read/write pages/<id>.json, databases/<id>.json safely
│   │   ├── atomic.go             # Safe atomic writes (temp file + rename + sync)
│   │   └── asset_store.go        # Asset persistence, hashing, and mime-type detection
│   ├── projection/               # SQLite derived cache and query engine
│   │   ├── db.go                 # modernc.org/sqlite initialization, migrations, WAL mode
│   │   ├── indexer.go            # Pipeline parsing JSON and updating SQLite tables
│   │   ├── schema.sql            # Table definitions (pages_index, db_rows, fts_blocks)
│   │   ├── query_page.go         # Fast hierarchical page tree & breadcrumb queries
│   │   ├── query_database.go     # SQL filter/sort builder for database table views
│   │   └── query_search.go       # FTS5 full-text search across all blocks
│   ├── sync/                     # Cloud synchronization engine
│   │   ├── engine.go             # Debounce loop (3-5s), sync queue, scheduler
│   │   ├── provider.go           # StorageProvider interface (WebDAV, future GitHub/S3)
│   │   ├── webdav_provider.go    # WebDAV client implementation (PROPFIND, PUT, GET)
│   │   ├── state_tracker.go      # Tracks local/remote hashes, ETags, timestamps
│   │   └── conflict.go           # Conflict detection and branching copy creation
│   └── services/                 # MyGo-bound services (RPC endpoints called by frontend)
│       ├── workspace_service.go  # Page tree hierarchy, create/move/delete pages
│       ├── document_service.go   # Page loading, saving, export
│       ├── database_service.go   # Database definitions, filtered row queries, row mutations
│       ├── sync_service.go       # Sync configuration, status inquiry, manual trigger
│       └── asset_service.go      # Local asset URL resolution and attachment handling
│
├── src/                          # React + TypeScript Frontend
│   ├── main.tsx                  # React entry point, store initialization, global error boundary
│   ├── mygo.ts                   # Generated typed client from MyGo RPC bindings (DO NOT EDIT)
│   ├── App.tsx                   # Master app layout (Sidebar + Main Workspace + Status Bar)
│   ├── assets/                   # Frontend static UI assets (icons, splash graphics)
│   ├── components/               # Reusable UI components
│   │   ├── common/               # Buttons, modals, dropdowns, tooltips
│   │   ├── sidebar/              # Workspace page tree, drag-and-drop hierarchy, search modal
│   │   ├── editor/               # Notion-like block editor workspace
│   │   │   ├── BlockRenderer.tsx # Recursive or flat block renderer by type
│   │   │   ├── SlashMenu.tsx     # "/" Command popup menu
│   │   │   ├── BlockHandle.tsx   # Drag handle, plus button, block options menu
│   │   │   └── blocks/           # Individual block components (Paragraph, Heading, Todo, Code)
│   │   ├── database/             # Database Table views
│   │   │   ├── TableView.tsx     # Virtualized grid table
│   │   │   ├── TableHeader.tsx   # Sort, filter, column reorder controls
│   │   │   ├── cells/            # Cell editors (TextCell, SelectCell, DateCell, CheckboxCell)
│   │   │   └── ColumnMenu.tsx    # Column property configuration modal
│   │   └── sync/                 # Sync status indicator, settings dialog, conflict resolver
│   │       ├── SyncIndicator.tsx
│   │       └── SyncSettingsModal.tsx
│   ├── stores/                   # Zustand client state stores
│   │   ├── workspaceStore.ts     # Page tree structure, current page ID, navigation history
│   │   ├── documentStore.ts      # Active document block tree, selection, dirty state, undo/redo
│   │   ├── databaseStore.ts      # Current database schema, filters, sorts, cached rows
│   │   └── syncStore.ts          # Sync status (idle/syncing/error), conflict alerts
│   ├── hooks/                    # Custom React hooks (useHotkeys, useAutoSave, useMyGoEvent)
│   └── lib/                      # Frontend utilities (id generation, formatters, diff helpers)
│
└── data/                         # Runtime user data folder (SSOT + cache)
    ├── pages/                    # <page-id>.json documents
    ├── databases/                # <db-id>.json database schemas & records
    ├── assets/                   # Binary image/attachment storage
    └── cache.db                  # Derived SQLite projection (gitignored & auto-rebuilt)
```

### Structure Rationale

- **`internal/storage/` vs `internal/projection/` Separation:** Strictly enforces the Scheme 4 boundary. All authoritative disk writes hit `storage/` first. `projection/` only reads and indexes files into `cache.db`. If `cache.db` is deleted or corrupted, the system boots without data loss and triggers a background re-index.
- **`internal/sync/provider.go` Abstraction:** Defines a generic `StorageProvider` interface (`Connect`, `List`, `Get`, `Put`, `Delete`). Initial implementation targets WebDAV, while leaving clean extension points for Git, S3, or local directory sync without modifying the sync queue engine.
- **`src/mygo.ts` Co-location:** Located directly under `src/` to match MyGo's default codegen location. It imports `mygo-runtime` and provides statically typed methods (`DocumentService.savePage(...)`) and event listeners (`events.syncStatus.on(...)`), eliminating manual JSON parsing or REST boilerplate.
- **`src/stores/` Boundary:** Keeps business logic and optimistic local changes in Zustand stores before dispatching over the MyGo RPC bridge. This ensures 60 FPS typing responsiveness in the editor without awaiting disk or RPC acknowledgments on every keystroke.

---

## Architectural Patterns

### Pattern 1: Scheme 4 Hybrid SSOT (File-First Single Source of Truth + Projection Indexing Cache)

**What:** Every document and database is stored as a standalone, human-readable JSON file (`data/pages/<id>.json`, `data/databases/<id>.json`). A local SQLite database (`cache.db`) is derived from these JSON files to provide high-speed relational queries, recursive tree lookups, and FTS5 search.
**When to use:** Local-first productivity tools requiring file-based sync (WebDAV/Git/Cloud Drives) alongside instant multi-property filtering, sorting, and full-text search across thousands of blocks.
**Trade-offs:** Requires an indexer pipeline to synchronize JSON changes into SQLite. Dual writes must be strictly ordered: disk file write MUST succeed before updating SQLite cache.

**Example:**
```go
// internal/storage/fs_storage.go
package storage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"my-gotion/internal/model"
)

type Storage struct {
	dataDir string
}

func (s *Storage) SavePage(doc *model.Document) error {
	filePath := filepath.Join(s.dataDir, "pages", doc.ID+".json")
	tmpPath := filePath + ".tmp"

	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}

	// Atomic write: write to temp file then rename to avoid partially written JSON
	if err := os.WriteFile(tmpPath, data, 0644); err != nil {
		return err
	}
	return os.Rename(tmpPath, filePath)
}
```

```go
// internal/projection/indexer.go
package projection

import (
	"database/sql"
	"my-gotion/internal/model"
)

type Indexer struct {
	db *sql.DB
}

func (idx *Indexer) IndexPage(doc *model.Document) error {
	tx, err := idx.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// 1. Update pages projection table
	_, err = tx.Exec(`
		INSERT INTO pages_index (id, parent_id, title, icon, updated_at, is_deleted)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			parent_id = excluded.parent_id,
			title = excluded.title,
			icon = excluded.icon,
			updated_at = excluded.updated_at,
			is_deleted = excluded.is_deleted;
	`, doc.ID, doc.ParentID, doc.Title, doc.Icon, doc.UpdatedAt, doc.IsDeleted)
	if err != nil {
		return err
	}

	// 2. Re-index FTS5 full-text search entries for all blocks
	_, _ = tx.Exec(`DELETE FROM fts_blocks WHERE page_id = ?`, doc.ID)
	stmt, err := tx.Prepare(`INSERT INTO fts_blocks (page_id, block_id, content_text) VALUES (?, ?, ?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, b := range doc.Blocks {
		if b.ContentText != "" {
			if _, err := stmt.Exec(doc.ID, b.ID, b.ContentText); err != nil {
				return err
			}
		}
	}

	return tx.Commit()
}
```

---

### Pattern 2: Debounced WebDAV Incremental Sync Engine with Conflict Branching

**What:** An autonomous Go background worker that syncs modified JSON files to a remote WebDAV server. Local modifications enter a debounced queue (3–5 seconds delay) to prevent constant HTTP requests during active typing. When both local and remote copies diverge, the engine forks a conflict copy (`<id>.conflict-<device-or-timestamp>.json`), guaranteeing that no user edits are ever silently overwritten.
**When to use:** Multi-device synchronization over standard protocols (Nextcloud, Nutstore/Jianguoyun, Apache/Nginx WebDAV) where file locks are unavailable or network connectivity is intermittent.
**Trade-offs:** Eventual consistency instead of real-time operational transformation (OT) / CRDT. Single-user multi-device workflows remain conflict-free under normal operation; concurrent edits on two offline devices produce clean branching copies rather than data loss.

**Example:**
```go
// internal/sync/engine.go
package sync

import (
	"context"
	"fmt"
	"path/filepath"
	"sync"
	"time"
)

type SyncEngine struct {
	provider   StorageProvider
	state      *StateTracker
	dirtyQueue map[string]time.Time // path -> last modified time
	mu         sync.Mutex
	debounce   time.Duration
}

func (e *SyncEngine) MarkDirty(relPath string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.dirtyQueue[relPath] = time.Now()
}

// Background loop running every 1s, checking for files whose debounce has expired
func (e *SyncEngine) loop(ctx context.Context) {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			e.flushExpired(ctx)
		}
	}
}

func (e *SyncEngine) handleConflict(relPath string, remoteReader []byte, localTime, remoteTime time.Time) error {
	ext := filepath.Ext(relPath)
	base := relPath[:len(relPath)-len(ext)]
	timestamp := time.Now().Format("20060102-150405")
	conflictPath := fmt.Sprintf("%s.conflict-%s%s", base, timestamp, ext)

	// Persist the conflicting remote version as a sidecar copy
	return e.saveLocalFile(conflictPath, remoteReader)
}
```

---

### Pattern 3: Reactive Event-Driven Projection Pipeline

**What:** Decouples storage writes from UI updates and queries. When local services or the WebDAV sync engine write files to `data/`, the `ProjectionIndexer` parses the updated JSON, updates SQLite, and emits strongly typed events (`events.pageUpdated`, `events.syncStatus`) across the MyGo bridge to the React frontend.
**When to use:** When background file sync, external edits, or disk modifications must automatically refresh the user interface without requiring polling.
**Trade-offs:** Slightly more event orchestration plumbing in Go; requires frontend components to subscribe to event listeners and selectively invalidate Zustand store caches.

**Example:**
```go
// main.go / services/
package main

import (
	"github.com/egoist/mygo"
)

type PageUpdateEvent struct {
	PageID    string `json:"pageId"`
	ParentID  string `json:"parentId"`
	Title     string `json:"title"`
	UpdatedAt int64  `json:"updatedAt"`
}

var (
	PageUpdatedEvent = mygo.NewEvent[PageUpdateEvent]("pageUpdated")
	SyncStatusEvent  = mygo.NewEvent[SyncStatusPayload]("syncStatus")
)
```

```typescript
// src/hooks/useMyGoEvent.ts
import { useEffect } from "react";
import { events } from "../mygo";
import { useWorkspaceStore } from "../stores/workspaceStore";

export function useSyncEventListeners() {
  const updatePageInTree = useWorkspaceStore((s) => s.updatePageMetadata);

  useEffect(() => {
    // Listen for real-time page changes emitted by Go backend
    const unbind = events.pageUpdated.on((evt) => {
      updatePageInTree(evt.pageId, {
        title: evt.title,
        parentId: evt.parentId,
        updatedAt: evt.updatedAt,
      });
    });

    return () => unbind();
  }, [updatePageInTree]);
}
```

---

### Pattern 4: MyGo Typed RPC & Custom Protocol Asset Bridge

**What:** Communicates between the React Webview and the Go backend using MyGo's native Go method bindings (`mygo.Bind`) with auto-generated TypeScript signatures (`src/mygo.ts`). Local file attachments (images, audio, PDFs) are served to the webview using a custom HTTP protocol handler registered with MyGo (`Protocol.Handle("mygo-asset", handler)`), ensuring secure, sandbox-compliant local media loading.
**When to use:** Connecting a browser frontend to a local Go runtime without running a vulnerable open TCP HTTP port.
**Trade-offs:** Webview CSP must allow the custom scheme (`mygo-asset://*`).

**Example:**
```go
// internal/services/asset_service.go
package services

import (
	"net/http"
	"path/filepath"
	"github.com/egoist/mygo"
)

type AssetService struct {
	assetDir string
}

func RegisterAssetProtocol(assetDir string) {
	// Exposes mygo-asset://localhost/<filename> to the webview
	mygo.Protocol.Handle("mygo-asset", http.StripPrefix("/", http.FileServer(http.Dir(assetDir))))
}
```

```typescript
// In React component:
// <img src="mygo-asset://localhost/a1b2c3d4.png" alt="Embedded document asset" />
```

---

## Data Flow

### Request Flow

```
[User Action: Edit Block / Title / Row]
         │
         ▼
[React Component (Editor / Table)]
         │
         ▼ (Instant optimistic update)
[Zustand Store (documentStore / databaseStore)]
         │
         ▼ (Debounced RPC Call via `src/mygo.ts`)
[DocumentService.SavePage(doc)]
         │
         ▼
[Storage Layer: Atomic Write `data/pages/<id>.json`]
         │
         ├─────────────────────────────────────────┐
         ▼                                         ▼
[Projection Indexer]                      [Sync Engine: MarkDirty]
         │                                         │
         ▼                                         ▼ (Debounce 3-5s)
[SQLite `cache.db` Updated]              [WebDAV Provider: PUT Remote]
         │                                         │
         ▼                                         ▼
[Emit `events.pageUpdated`]              [Emit `events.syncStatus`]
         │                                         │
         ▼ (Realtime Event via MyGo Bridge)        ▼
[React UI: Sync Badge / Tree Refresh]    [React UI: Sync Status Updated]
```

---

### State Management

```
┌────────────────────────────────────────────────────────────────────────┐
│                        React Application State                         │
│                                                                        │
│  ┌──────────────────────┐              ┌────────────────────────────┐  │
│  │   workspaceStore     │              │       documentStore        │  │
│  │ - pageTree: PageNode │              │ - activeDoc: Document      │  │
│  │ - activePageId: string│              │ - blocks: Block[]          │  │
│  │ - isSidebarOpen: bool│              │ - isDirty: boolean         │  │
│  └──────────┬───────────┘              │ - history: UndoRedoStack   │  │
│             │                          └─────────────┬──────────────┘  │
│             │                                        │                 │
│             ▼                                        ▼                 │
│  ┌──────────────────────┐              ┌────────────────────────────┐  │
│  │   databaseStore      │              │         syncStore          │  │
│  │ - activeDb: Database │              │ - status: idle/sync/error  │  │
│  │ - rows: Row[]        │              │ - lastSyncTime: Date       │  │
│  │ - filters / sorts    │              │ - conflicts: ConflictItem[]│  │
│  └──────────────────────┘              └────────────────────────────┘  │
└───────────────────────────────────┬────────────────────────────────────┘
                                    │ Subscribe / Dispatch
                                    ▼
                ┌───────────────────────────────────────┐
                │        MyGo RPC Client Wrapper        │
                │             `src/mygo.ts`             │
                └───────────────────┬───────────────────┘
                                    │ JSON-RPC / IPC
                                    ▼
                ┌───────────────────────────────────────┐
                │          Go Services Runtime          │
                └───────────────────────────────────────┘
```

---

### Key Data Flows

#### 1. User Edits Document / Block Tree
1. The user types in a block in the editor.
2. `documentStore` mutates the in-memory block tree immediately, updating cursor position and editor state with zero lag.
3. An auto-save hook debounces changes (e.g., 500ms after the user stops typing).
4. The hook invokes `DocumentService.SavePage(doc)` via `src/mygo.ts`.
5. Go's `DocumentService` serializes the document to JSON and writes it atomically to `data/pages/<id>.json.tmp`, then renames it to `data/pages/<id>.json`.
6. Go triggers `Indexer.IndexPage(doc)` asynchronously in a worker goroutine, updating `pages_index` and `fts_blocks` in `cache.db`.
7. Go marks `pages/<id>.json` as dirty in `SyncEngine`.

#### 2. WebDAV Remote Sync Ingestion & Conflict Handling
1. The background sync loop issues a `PROPFIND` request to the WebDAV server for `/pages/`.
2. For each remote file, the sync engine compares the remote `ETag` and modification timestamp against local records in SQLite's `sync_state` table.
3. If a remote file is newer and the local file has no uncommitted edits:
   - The engine downloads the remote JSON via `GET`.
   - The engine writes it to `data/pages/<id>.json`.
   - It notifies `ProjectionIndexer` to refresh SQLite projections.
   - It fires `events.pageUpdated` so the active editor reloads if the user is currently viewing that page.
4. If **both** local and remote files were modified since the last sync:
   - The engine downloads the remote content.
   - The engine writes the remote content to `data/pages/<id>.conflict-<timestamp>.json`.
   - The engine indexes the conflict document as an adjacent page in the tree or records a conflict alert.
   - It emits `events.conflictDetected` to trigger a non-destructive conflict notification banner in the UI.

#### 3. Database Table Query, Filter, and Sort
1. The user navigates to a Database page and applies a filter (`Status == "In Progress"` and `Priority == "High"`).
2. The frontend calls `DatabaseService.QueryRows(dbId, filterCriteria, sortCriteria)`.
3. Go receives the structured filter criteria and translates it into an optimized SQL query over `cache.db`:
   ```sql
   SELECT r.id, r.properties_json
   FROM database_rows r
   WHERE r.database_id = ?
     AND json_extract(r.properties_json, '$.status') = 'In Progress'
     AND json_extract(r.properties_json, '$.priority') = 'High'
   ORDER BY json_extract(r.properties_json, '$.created_at') DESC;
   ```
4. Pure-Go SQLite executes the query in sub-millisecond time.
5. Go returns the structured rows to React; `databaseStore` updates and renders the virtualized grid.

#### 4. Asset Drag-and-Drop & Storage
1. The user drags an image (`screenshot.png`) into the block editor.
2. React sends the raw file bytes or initiates an RPC upload via `AssetService.UploadAsset(fileName, fileBytes)`.
3. Go calculates the SHA-256 hash of the content (e.g., `e3b0c442...`).
4. Go saves the file to `data/assets/e3b0c442.png`.
5. Go returns an internal URL (`mygo-asset://localhost/e3b0c442.png`) and marks `assets/e3b0c442.png` dirty for the WebDAV upload queue.
6. The editor inserts an ImageBlock containing the URL.

---

## Scaling Considerations

| Scale | Architecture Adjustments |
|-------|--------------------------|
| **0–1,000 blocks / <50 pages** | Default architecture works flawlessly. In-memory JSON parsing in Go is virtually instantaneous (<2ms). Direct SQLite transactions take <1ms. Entire page tree loads in memory on startup. |
| **1,000–50,000 blocks / 500 pages** | Enable SQLite WAL mode (`PRAGMA journal_mode=WAL; PRAGMA synchronous=NORMAL;`). Debounce file indexing queue into batches (e.g. 50 documents per SQLite transaction). Paginate Table View rows in the UI using SQL `LIMIT` / `OFFSET` or cursor pagination. |
| **50,000+ blocks / 5,000+ pages** | Implement virtualized rendering for the editor (render only visible blocks in viewport). Use SQLite FTS5 contentless/external tables to keep `cache.db` compact. Chunk WebDAV sync runs with max batch sizes (e.g. 20 files per sync cycle) to prevent HTTP connection timeouts. |

### Scaling Priorities

1. **First bottleneck — WebDAV Network Latency & Roundtrips:**
   - *What breaks first:* WebDAV `PROPFIND` and individual file `PUT` operations over high-latency networks (e.g. 200ms latency to a home Nextcloud server) become slow if executed sequentially.
   - *How to fix:* Batch `PROPFIND` on directory levels rather than per-file stats. Use a persistent HTTP connection pool (`http.Transport` with keep-alives) and limit concurrent sync uploads to 3–4 workers to prevent saturating WebDAV servers.
2. **Second bottleneck — SQLite Indexing Contention:**
   - *What breaks next:* If hundreds of JSON files arrive during initial sync from WebDAV, writing each document to SQLite in individual single-statement transactions causes lock contention in `modernc.org/sqlite`.
   - *How to fix:* Group incoming sync files into chunked transactions (`BEGIN TRANSACTION; ... 100 inserts ... COMMIT;`). Run pure-Go SQLite with `_pragma=busy_timeout(5000)` and WAL mode.
3. **Third bottleneck — Frontend DOM Overload in Large Documents:**
   - *What breaks next:* Rendering a single page containing 2,000+ nested blocks causes React reconciliation lag and input latency.
   - *How to fix:* Implement block virtualization or windowed rendering for off-screen blocks, and ensure Zustand stores update granular block selectors (`useDocumentStore(s => s.blocks[blockId])`) rather than re-rendering the whole tree.

---

## Anti-Patterns

### Anti-Pattern 1: Dual-Write Divergence (Treating SQLite as Co-Primary Storage)

**What people do:** Writing new blocks or page metadata to SQLite first or writing to both SQLite and disk JSON independently without transactional ordering.
**Why it's wrong:** If the application crashes, disk files and SQLite fall out of sync. WebDAV syncs the disk files, while local queries read SQLite, causing phantom edits and data divergence across devices.
**Do this instead:** Strictly adhere to the **Scheme 4 Single Source of Truth rule**:
1. All mutations write to disk JSON files first.
2. Disk write success is the only precondition for data durability.
3. SQLite is treated as an ephemeral projection index that can be deleted and reconstructed from `data/` at any moment.

### Anti-Pattern 2: Monolithic Vault File / Syncing SQLite Database over WebDAV

**What people do:** Storing the entire workspace in a single large SQLite file (`my-workspace.db`) or one monolithic JSON file and syncing that file over WebDAV.
**Why it's wrong:**
- SQLite database files open in WAL mode cannot be safely synced over WebDAV without file corruption or locks.
- Two devices modifying different pages simultaneously will produce a whole-database conflict, forcing the user to pick one entire database copy and lose the other device's work.
**Do this instead:** Fragment data into independent per-page JSON files (`data/pages/<id>.json`). Concurrent edits to different pages sync cleanly without conflict; concurrent edits to the same page only conflict on that single page file.

### Anti-Pattern 3: In-Memory Full Page Tree in Go Runtime

**What people do:** Keeping the entire workspace's block trees loaded in Go memory and attempting to synchronize Go memory with React Zustand state.
**Why it's wrong:** Doubles memory consumption, introduces two separate cache invalidation layers, and creates complex sync race conditions between Go structs and React store state.
**Do this instead:** Go remains stateless with respect to editor keystrokes. Go only loads a page from disk when requested (`DocumentService.LoadPage(id)`) and writes it back when saved (`DocumentService.SavePage(doc)`). React Zustand manages the active document's working memory.

### Anti-Pattern 4: Direct Webview File System Access without Path Sanitization

**What people do:** Allowing the frontend to pass arbitrary file paths to Go for reading/writing.
**Why it's wrong:** Security vulnerability. Malicious input or misconfigured links could traverse directories (`../../etc/passwd` or `../../.ssh`).
**Do this instead:** Go services must restrict all storage operations to the root `data/` directory using `filepath.Clean` and verify that the target path begins with the canonical workspace data path:
```go
func (s *Storage) sanitizePath(subDir, id string) (string, error) {
	rel := filepath.Clean(filepath.Join(subDir, id+".json"))
	full := filepath.Join(s.dataDir, rel)
	if !strings.HasPrefix(full, s.dataDir) {
		return "", errors.New("access denied: path escapes data directory")
	}
	return full, nil
}
```

---

## Integration Points

### External Services

| Service | Integration Pattern | Notes |
|---------|---------------------|-------|
| **WebDAV Server** (Nextcloud, Nutstore / Jianguoyun, Apache mod_dav, rclone) | HTTP/1.1 or HTTP/2 WebDAV protocol (`PROPFIND`, `MKCOL`, `GET`, `PUT`, `DELETE`). | Must handle HTTP Basic Auth and Bearer Tokens. Different servers format directory XML responses differently; use `golang.org/x/net/webdav` client with strict XML decoder fallbacks. |
| **OS Native Webview** (macOS WKWebView, Linux WebKitGTK 4.1, Windows WebView2) | Embedded natively by `egoist/mygo` without cgo. | On Linux, requires `libwebkit2gtk-4.1-0`; on Windows, requires Microsoft Edge WebView2 Runtime. Communications stay strictly on IPC pipes. |
| **Future Storage Providers** (GitHub Git repo, AWS S3 / MinIO) | `StorageProvider` Go interface abstraction. | Designed to swap out `webdav_provider.go` for `s3_provider.go` or `git_provider.go` without changing the dirty queue debounce engine. |

### Internal Boundaries

| Boundary | Communication | Notes |
|----------|---------------|-------|
| **Frontend UI ↔ Go Services** | MyGo typed RPC bridge (`call("DocumentService.SavePage", ...)`) and typed event streams (`events.pageUpdated.on(...)`). | Code generated into `src/mygo.ts`. Arguments and return values are serialized via JSON v2 rules. |
| **Go Services ↔ File Storage Layer (SSOT)** | Direct OS filesystem calls (`os.WriteFile`, `os.Rename`, `os.ReadFile`). | Atomic file writes with `.tmp` staging to prevent file corruption during power failures or application termination. |
| **Go Services ↔ Projection Cache (`cache.db`)** | Go database driver `database/sql` using `modernc.org/sqlite`. | No cgo required. Runs in WAL mode with connection pooling configured for concurrency (`SetMaxOpenConns(1)` for writes, multiple readers). |
| **WebDAV Engine ↔ Local File Storage** | Reads dirty files, writes incoming sync files, detects conflict states. | Interacts via `Storage` interface to ensure temp file safety and triggers indexer on completion. |
| **Webview ↔ Local Asset Media** | Custom protocol scheme `mygo-asset://localhost/<filename>`. | Registered via `mygo.Protocol.Handle`. Serves image/video/binary attachments directly from `data/assets/` without base64 serialization overhead. |

---

## Sources

- [egoist/mygo Official Documentation & Architecture Guide](https://github.com/egoist/mygo) - Native webview lifecycle, Go-to-TypeScript typed bindings, and custom protocol handlers.
- [RFC 4918: HTTP Extensions for Web Distributed Authoring and Versioning (WebDAV)](https://datatracker.ietf.org/doc/html/rfc4918) - Specification for `PROPFIND`, `GET`, `PUT`, `MKCOL`, and ETags.
- [modernc.org/sqlite Documentation](https://gitlab.com/cznic/sqlite) - Pure-Go SQLite implementation without cgo, supporting cross-compilation on Windows, Linux, and macOS.
- [Local-First Software: You own your data, in spite of the cloud](https://www.inkandswitch.com/local-first/) (Martin Kleppmann, Adam Wiggins, Peter van Hardenberg, Mark McGranaghan) - Core principles for local storage SSOT and asynchronous sync.
- [SQLite Full-Text Search (FTS5) Extension Guide](https://www.sqlite.org/fts5.html) - Inverted index architecture for ultra-fast document search.

---
*Architecture research for: MyGotion Local-First Notion Clone*
*Researched: 2026-10-15*
