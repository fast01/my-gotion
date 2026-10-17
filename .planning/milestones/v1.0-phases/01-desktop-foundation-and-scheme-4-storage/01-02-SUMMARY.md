---
phase: 01-desktop-foundation-and-scheme-4-storage
plan: 02
subsystem: database
tags: [sqlite, json-storage, atomic-writes, page-tree, sidebar, tanstack-query]

# Dependency graph
requires:
  - plan: 01-01
    provides: MyGo desktop shell with Vite React 19, Tailwind CSS v4, and TanStack Query
provides:
  - Scheme 4 atomic file storage in data/pages/<id>.json
  - Pure-Go SQLite projection cache in data/cache.db (pages_index) in WAL mode
  - WorkspaceService RPC with CreatePage, GetPage, RenamePage, DeletePage, and RebuildIndex
  - Recursive sidebar tree UI with create/rename/delete and Rebuild Index actions
affects:
  - Phase 2 TipTap block editor
  - Phase 3 Workspace organization and FTS5 search
  - Phase 5 WebDAV sync engine

actuals:
  tokens: 28000
  tasks: 2
  commits: 1

tech-stack:
  added:
    - modernc.org/sqlite ^v1.36.0
    - github.com/google/uuid ^v1.6.0
  patterns:
    - Scheme 4 Hybrid: Independent JSON files as SSOT + SQLite projection indexer
    - Atomic file writes using temporary file and atomic rename
    - Event-driven React cache invalidation using MyGo Event broadcast

key-files:
  created:
    - internal/storage/fs/page_store.go
    - internal/storage/fs/page_store_test.go
    - internal/storage/index/sqlite_index.go
    - internal/storage/index/sqlite_index_test.go
    - internal/storage/service.go
    - internal/storage/service_test.go
    - src/hooks/useWorkspace.ts
    - src/components/Sidebar.tsx
  modified:
    - main.go
    - src/mygo.ts
    - src/App.tsx

key-decisions:
  - "Enforced UUID v4 validation on all page IDs to eliminate path traversal vulnerabilities"
  - "Configured SQLite with PRAGMA journal_mode = WAL and single writer connection (SetMaxOpenConns(1)) to prevent lock contention"
  - "Integrated RebuildIndex capability on service startup and via UI button for zero-data-loss SQLite reconstruction from disk JSON"

patterns-established:
  - "Disk JSON file is the sole ground truth; SQLite is an ephemeral, rebuildable projection view"
  - "TreeUpdated event triggers TanStack Query cache invalidation across the frontend"

requirements-completed:
  - CORE-02
  - CORE-03
  - CORE-04
  - WORK-01
  - WORK-02

coverage:
  - id: D1
    description: "Atomic file storage for pages in data/pages/<id>.json"
    requirement: CORE-02
    verification:
      - kind: unit
        ref: "internal/storage/fs/page_store_test.go#TestPageStoreAtomicSaveAndLoad"
        status: pass
    human_judgment: false
  - id: D2
    description: "SQLite projection cache with WAL mode indexing page hierarchy"
    requirement: CORE-03
    verification:
      - kind: unit
        ref: "internal/storage/index/sqlite_index_test.go#TestSQLiteIndexTreeAndRebuild"
        status: pass
    human_judgment: false
  - id: D3
    description: "RebuildIndex reconstructs entire SQLite cache from disk files"
    requirement: CORE-04
    verification:
      - kind: unit
        ref: "internal/storage/service_test.go#TestWorkspaceService"
        status: pass
    human_judgment: false
  - id: D4
    description: "Recursive sidebar page tree rendering and expansion"
    requirement: WORK-01
    verification:
      - kind: automated_ui
        ref: "bun run build:web"
        status: pass
    human_judgment: false
  - id: D5
    description: "Page creation, title renaming, and deletion in workspace"
    requirement: WORK-02
    verification:
      - kind: unit
        ref: "internal/storage/service_test.go#TestWorkspaceService"
        status: pass
    human_judgment: false

duration: 18min
completed: 2026-10-17
status: complete
---

# Phase 1: Plan 02 Summary

**Delivered Scheme 4 storage engine (atomic PageStore + SQLite WAL projection cache) and recursive sidebar page tree in React**

## Performance

- **Duration:** 18 min
- **Started:** 2026-10-17T08:15:00Z
- **Completed:** 2026-10-17T08:33:00Z
- **Tasks:** 2
- **Files modified:** 11

## Accomplishments

- Implemented `PageStore` with UUID path sanitization and atomic `.tmp` + rename disk writes (`data/pages/<id>.json`).
- Implemented `SQLiteIndex` in pure-Go SQLite with WAL mode, single writer connection pool, and `pages_index` table.
- Implemented `WorkspaceService` binding `CreatePage`, `GetPageTree`, `RenamePage`, `DeletePage`, and `RebuildIndex`.
- Generated typed TypeScript client and hooked up TanStack Query reactive hooks (`usePageTree`, `useWorkspaceMutations`).
- Built Notion-style recursive sidebar with expandable child pages, inline renaming, sub-page creation, and index rebuild trigger.

## Task Commits

1. **Task 1 & Task 2: Scheme 4 PageStore, SQLite projection, and sidebar tree UI** - `d46b8bd` (feat)

## Files Created/Modified

- `internal/storage/fs/page_store.go` - Atomic JSON page file persistence
- `internal/storage/fs/page_store_test.go` - Unit test for atomic writes and path traversal defense
- `internal/storage/index/sqlite_index.go` - Pure-Go SQLite WAL projection index
- `internal/storage/index/sqlite_index_test.go` - Unit test for tree construction and rebuild
- `internal/storage/service.go` - WorkspaceService with Go IPC and event broadcasting
- `internal/storage/service_test.go` - End-to-end integration test for storage service
- `src/hooks/useWorkspace.ts` - TanStack Query hooks for page tree operations
- `src/components/Sidebar.tsx` - Notion-styled recursive sidebar component
- `main.go` - Registered WorkspaceService in MyGo
- `src/mygo.ts` - Generated TypeScript bindings
- `src/App.tsx` - Integrated sidebar with active document canvas

## Decisions Made

- Enforced UUID v4 validation across all page IDs to eliminate path traversal vulnerabilities.
- Set `db.SetMaxOpenConns(1)` and `PRAGMA busy_timeout = 5000` to prevent lock contention with pure Go SQLite.
- Used `TreeUpdated.Broadcast(true)` event to trigger instant TanStack Query cache invalidation.

## Next Phase Readiness

- Phase 1 goals fully achieved. Storage, IPC, and workspace navigation are ready for Phase 2 (TipTap Block Editor).
