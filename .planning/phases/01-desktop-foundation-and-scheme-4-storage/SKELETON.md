# Walking Skeleton — MyGotion

**Phase:** 1  
**Generated:** 2026-10-17  

## Capability Proven End-to-End

A user can launch the MyGotion desktop application, view the workspace page tree in the sidebar, create a new page that writes an atomic JSON file to disk and immediately updates the local SQLite projection cache, and toggle dark/light theme seamlessly.

## Architectural Decisions

| Decision | Choice | Rationale |
|---|---|---|
| Desktop Framework | `egoist/mygo` (^0.3.3) | Ultra-lightweight system webview runtime (WKWebView / WebView2 / WebKitGTK), zero-cgo cross-compilation, strongly-typed Go ↔ TS bridge. |
| Frontend Stack | React 19 + TypeScript 5.8 + Vite 6 + Tailwind CSS v4 | Industry-standard component ecosystem for complex GUIs with instant HMR and tree-shaken embedded assets. |
| Data Layer | Scheme 4 Hybrid: Independent JSON (`data/pages/<id>.json`) + pure-Go SQLite (`modernc.org/sqlite`) | Human-readable and sync-safe file storage as SSOT; SQLite WAL mode as high-performance projection index and FTS5 search engine. |
| Client Async State | TanStack Query (`@tanstack/react-query`) | Handles IPC caching, de-duplication, optimistic updates, and reactive cache invalidation triggered by Go event streams. |
| Styling & Theme | Tailwind CSS v4 + CSS variables / dark class | Instant light/dark/system theme switching with zero runtime CSS-in-JS overhead. |

## Stack Touched in Phase 1

- [ ] Project scaffold (MyGo desktop wrapper, Go module `my-gotion`, Vite 6 build, Tailwind CSS v4, Bun/npm tooling)
- [ ] IPC Bridge & Routing — Go service registration via `mygo.Bind`, TypeScript client generation (`src/mygo.ts`), TanStack Query hooks
- [ ] Database & Storage — Atomic file writer (`data/pages/`), pure-Go SQLite WAL initialization (`cache.db`), schema creation (`pages_index`), Rebuild Index RPC
- [ ] UI — Sidebar recursive page tree, "New Page" button, page title header, Light/Dark theme toggle button
- [ ] Deployment — Documented local desktop development command (`bun run dev` / `mygo dev`) and package build verification (`mygo build`)

## Out of Scope (Deferred to Later Slices)

- Rich text block editor & Slash command menu (Phase 2: TipTap)
- Page tree drag-and-drop reordering & FTS5 full-text search modal (Phase 3)
- Multi-dimensional Database Table view (Phase 4: TanStack Table)
- Remote WebDAV synchronization & conflict handling (Phase 5)

## Subsequent Slice Plan

Each later phase adds one vertical slice on top of this skeleton without altering its architectural decisions:

- Phase 2: Block 块级富文本编辑引擎 (TipTap 2, Slash Menu, Block Handle Dragging)
- Phase 3: 工作区组织、本地资产与全文检索 (Page Tree Reordering, Local Assets Protocol, Cmd+K FTS5 Search)
- Phase 4: V1 简易多维表格数据库 (TanStack Table, Custom Field Types, SQLite JSON Queries, Row-to-Page Expansion)
- Phase 5: WebDAV 增量同步与冲突隔离 (gowebdav Engine, Debounced Auto-sync, Non-destructive Conflict Copies)
