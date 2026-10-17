# Project Research Summary

**Project:** MyGotion — Milestone v1.1 能力补齐
**Domain:** Local-first desktop knowledge workspace (Go + native webview, Scheme 4 JSON SSOT + disposable SQLite projection, WebDAV file sync)
**Researched:** 2026-10-17
**Confidence:** HIGH (package-specific claims marked where unverified)

## Executive Summary

MyGotion is a local-first Notion clone whose stability comes from one rule: disk JSON is the
single source of truth, while SQLite (`cache.db`) is a disposable projection that can be deleted
and rebuilt. Experts build this class of product by keeping every new capability expressible as
additive fields inside the existing synced documents (`pages/<id>.json`, `databases/<id>.json`,
`assets/`), never as a new synced entity with its own lifecycle. All four v1.1 themes respect
that boundary: export/import/backup are read/write operations over the same files; saved views
are schema data inside the database document; new editor blocks are new TipTap nodes inside the
existing page block tree; templates and favorites are flags plus local index rows. The one
capability that breaks the pattern — multi-workspace — is therefore sequenced last.

The recommended approach has four pillars. (1) The Go backend owns all bulk I/O, archive work,
and workspace lifecycle, because a webview that buffers hundreds of megabytes in JS will crash
or freeze the IPC loop; React owns presentation, editor schema, and ephemeral UI state.
(2) Saved view definitions live in `DatabaseDoc.Views`, while the active tab, column widths, and
temporary search stay device-local — a two-tier split that prevents WebDAV sync churn.
(3) New editor nodes ship behind an unknown-node fallback and are split into a light wave and a
heavy, code-split wave, so KaTeX/Mermaid/synced blocks never gate TOC, media, embeds, mentions,
or columns. (4) Multi-workspace is an atomic teardown/re-root of the service, SQLite handle, asset
server, and sync engine, not a path variable.

The main risks are export fidelity and asset path breakage, zip restore path traversal and
partial restores, view-state sync churn and orphaned filters, timezone drift in date-only
columns, unknown-node data loss across client versions, Mermaid SVG XSS plus bundle bloat,
synced-block recursion, and workspace teardown leaks. Each has a named mitigation and a phase
that owns it (see Implications for Roadmap).

**Baseline already verified in code (commit `5c0ee26`, not part of v1.1 scope):** trash and
restore (`EmptyTrash`), backlinks (`GetBacklinks`), page icon/cover (`PageDoc.Icon`, `.Cover`),
database table sorting/filtering/column management (TanStack state in `DatabaseView.tsx`), and
three-way sync reconciliation (`internal/sync/folder.go`, `meta.go`). v1.1 extends this base;
none of the four themes should re-implement it.

## Key Findings

### Recommended Stack

The stack is overwhelmingly "reuse what exists, add only four frontend packages and zero Go
modules." Markdown export/import should use the official `@tiptap/markdown` (TipTap 3.x), not the
deprecated community `tiptap-markdown`, and standalone HTML should use `generateHTML` from
`@tiptap/core`/`@tiptap/html` so export never mounts a DOM. Backup/restore and all bulk file
writing belong to Go's `archive/zip` and `os`, streamed to a user-chosen path outside the synced
data root. Kanban, Calendar, and Gallery reuse the existing TanStack Table instance and render
the same filtered/sorted row model, avoiding heavyweight view libraries.

**Core technologies:**
- `@tiptap/markdown` — Markdown parse/serialize for import and export — first-party v3 package, aligned with the repo's TipTap 3.32; API surface (`editor.markdown.parse/serialize`) is documented but **unverified in this repo** until Phase 1 installs it.
- `@tiptap/html` / `generateHTML` — standalone HTML export — no headless DOM, reuses editor schema.
- Go `archive/zip` + `os` — workspace backup/restore and streamed file writes — zero cgo, zero new modules, keeps large buffers out of the webview.
- `@tiptap/extension-mention` — `@` picker for pages/dates — reuses the existing suggestion/popover pattern.
- `@tiptap/extension-mathematics` + `katex` — inline `$..$` and block `$$..$$` — offline CSS/fonts, `throwOnError: false`.
- `mermaid` — diagram rendering — must be dynamically imported, initialized with `securityLevel: 'strict'`, output sanitized.
- `date-fns` — calendar grid math — date-only parsing without `new Date(str)` timezone traps.
- Existing: `@tanstack/react-table`, TanStack Query, `cmdk`, Go loopback asset server with Range support.

**Corrections to STACK.md (verified against `package.json`):**
- `@dnd-kit` is **not** currently installed. Kanban/card and column-resize dragging must add it explicitly, or use an equivalent pointer-based implementation; the "already in project stack" claim is wrong.
- `@tanstack/react-virtual` is likewise absent; Kanban virtualization beyond ~200 rows needs it added (unverified need until benchmarked).
- `DOMPurify` is required by PITFALLS.md for Mermaid output but is not in the stack table; treat as an additional dependency.

### Expected Features

v1.1 is four requirement areas. Everything below is additive; none replaces a baseline capability.

**Must have (table stakes):**
- Export scope selection: single page, page subtree, whole workspace — with assets and clean filenames.
- High-fidelity Markdown export (GFM tables, blockquote callouts, `<details>` toggles, relative asset links) and Markdown import into native blocks with graceful fallback.
- Whole-workspace zip backup and restore with validation, confirmation, and index rebuild.
- Saved database views: multiple tabs per database with persisted filters, sorts, visible columns, and layout type.
- Kanban (group by Select, "No Status" column, drag updates property), Calendar (month grid, date ranges, undated drawer), Gallery (cards, cover source, property badges).
- TOC, Media (PDF/video/audio), Embeds/Bookmarks, @mentions, columns, synced blocks, KaTeX, Mermaid.
- Favorites, recents, page templates, multi-workspace switching.

**Should have (competitive):**
- Deterministic, human-readable filenames and YAML frontmatter (`id`, `created`, `updated`, `icon`) for lossless round-trips.
- Self-contained offline HTML export with embedded CSS and relative assets.
- Cached OpenGraph bookmark metadata (offline fallback to a plain link card with retry).
- Instant view switching from cached rows; offline-safe drag-and-drop writes.
- Per-workspace WebDAV endpoint and credentials.

**Defer (v2+):**
- Multi-property Kanban swimlanes, Calendar week/time-slot views, custom per-workspace CSS.
- Timeline/Gantt with dependency routing.
- Formula/Rollup engine, cross-database relations, live two-way Markdown-on-disk sync, headless-Chromium PDF export.

### Architecture Approach

The architecture is a three-tier extension of the existing Scheme 4 pipeline: React renders
editor/view surfaces, `WorkspaceService` owns concurrency, persistence, and lifecycle, and the
SQLite projection is rebuilt from disk at any time. Two new Go packages (`internal/export`,
`internal/workspace`) carry the only genuinely new subsystems; everything else is additive
fields, RPC methods, index tables, and TipTap extensions. Saved views are stored atomically in
`DatabaseDoc` so a view can never reference a column from a different sync generation; recents
are local-only SQLite rows so reading a page never touches a synced file.

**Major components:**
1. `internal/export` — streamed Markdown/HTML/tree export, Markdown ingestion with fresh UUIDs, zip backup/restore with staging + atomic swap and progress events.
2. `fs.DatabaseDoc.Views` + view CRUD — saved view definitions (`table|kanban|calendar|gallery`, filters, sorts, grouping/date/cover column, visible columns).
3. View renderers — `KanbanView`, `CalendarView`, `GalleryView`, `ViewSettings`, all driven by one TanStack Table model.
4. TipTap extension suite — 11 new nodes plus an `unknownBlock` fallback and `schemaVersion` guard.
5. Index projection changes — `database_views`, `recent_pages`, `pages_index.starred/is_template`, `page_links.kind`, and `ExtractContent` recursion into new nodes.
6. Organization layer — `PageDoc.Starred/IsTemplate`, deep-clone-with-new-UUID template instantiation, workspace registry and lifecycle controller.
7. Robustness layer — zip path sanitization, DOMPurify SVG sanitization, cycle detection for synced blocks, view normalization after schema edits.

### Critical Pitfalls

1. **Zip slip and blocked IPC on backup/restore** — clean and prefix-check every archive entry, reject `..` and absolute paths, extract to a staging directory, validate, swap atomically under the workspace lock, rebuild the index, and run the whole job in a goroutine with progress events. Never write backups inside the synced root.
2. **Markdown/HTML fidelity loss and broken asset paths** — define an explicit TipTap-to-GFM mapping (including callouts and toggles), export page bundles with relative `./assets/`, mint fresh UUIDs on import, and never silently drop unknown syntax.
3. **View state stored as one blob → sync churn and false conflicts** — persist only saved definitions; keep active tab, widths, collapsed groups, and transient search device-local. Persist on explicit save, not on tab clicks.
4. **Orphaned filters/sorts and timezone drift** — cascade-clean views when a column/option is deleted, normalize views defensively before render, always render an "Uncategorized" bucket, and store date-only columns strictly as `YYYY-MM-DD` parsed by components, never `new Date(str)`.
5. **Unknown TipTap nodes destroying data across versions** — ship `unknownBlock` and `schemaVersion` before any new node; older clients must round-trip unknown JSON untouched.
6. **Heavy node bloat/XSS and synced-block recursion** — lazy-load Mermaid/KaTeX, sanitize SVG, set `securityLevel: 'strict'`, detect cycles with an ancestor-ID set, and save only the canonical synced block, not referring pages.
7. **Workspace teardown leaks** — switching must close sync, flush/close SQLite, re-root stores and the asset server, then clear the React Query cache; otherwise writes land in the wrong workspace.

## Implications for Roadmap

Based on research, six phases. Ordering principles: additive and low-risk first, saved-view
schema before any new renderer, editor nodes split so heavy nodes cannot block the rest, and
multi-workspace last because it changes the data root and sync lifecycle.

### Phase 1: Data Portability & Backup
**Rationale:** Lowest-risk, purely additive work (new `internal/export` package, no schema or sync change) and it creates the round-trip export harness every later phase reuses. Shipping export/backup first also gives users a safety net before any schema migration.
**Delivers:** Markdown/HTML export for page, subtree, and workspace; Markdown import to native blocks with fresh UUIDs; streaming zip backup/restore with staging, validation, atomic swap, index rebuild, and progress events; export/import modals.
**Requirements area:** 数据便携与备份 (Theme 1).
**Avoids:** Pitfall 1 (fidelity loss, asset path breakage, import collisions) and Pitfall 2 (zip slip, main-thread freeze, partial restore).
**Uses:** `@tiptap/markdown`, `generateHTML`, Go `archive/zip`, native save/open dialogs, existing asset server.

### Phase 2: Saved Views Schema & View Management
**Rationale:** Saved views are the prerequisite for every new renderer, and schema/index migration must land before renderers consume it. The existing Table view becomes the first saved view, so the phase is visible without building a new view type.
**Delivers:** `DatabaseDoc.Views` and view CRUD RPCs; `pages_index.starred/is_template`, `database_views`, `recent_pages`, `page_links.kind`; `PRAGMA user_version = 2` migration; `ExtractContent` coverage for new node types (forward-compatible); view tab switcher, save/rename/delete, persisted filter/sort/visible columns; two-tier state split.
**Requirements area:** 数据库进阶视图 (multi-view persistence foundation), with the metadata fields organization later needs.
**Avoids:** Pitfall 3 (view-state sync churn and false conflicts), groundwork for Pitfall 4 (cascade cleanup hooks) and Pitfall 11 (local-only recents).
**Uses:** existing TanStack Table model, atomic JSON writes, SQLite projection rebuild.

### Phase 3: Advanced View Renderers
**Rationale:** With definitions persisted and the table renderer already consuming them, Kanban, Gallery, and Calendar are presentation work over one row model. Gallery is cheapest and validates card rendering; Kanban next; Calendar last within the phase because date semantics need the most edge-case testing.
**Delivers:** Kanban (Select grouping, "No Status", drag updates and fractional `sortOrder`), Gallery (cover resolution, card sizes, property badges), Calendar (month grid, date ranges, undated drawer), and view config UI.
**Requirements area:** 数据库进阶视图 (Kanban/Calendar/Gallery).
**Avoids:** Pitfall 4 (orphaned filters, defensive normalization), Pitfall 5 (date-only timezone drift), Pitfall 6 (dense rank rewrites, sync conflict storms); also the perf traps (virtualized columns, memoized cells).
**Uses:** `@dnd-kit` (must be added), `date-fns`, TanStack Table.

### Phase 4: Editor Blocks — Core Nodes & Schema Guard
**Rationale:** The unknown-node fallback and schema version must exist before any new node ships, or v1.0 clients can strip content. Light nodes then land together because they share the same suggestion/popover and asset plumbing, and none require heavy renderers.
**Delivers:** `unknownBlock` + `schemaVersion` guard; `@mention` (pages/dates), TOC with immutable heading anchors, PDF/video/audio blocks over the loopback asset server, bookmark/embed with OpenGraph cache and offline fallback, and 2–5 column layouts with narrow-window collapse.
**Requirements area:** 编辑器进阶块 (light and container nodes).
**Avoids:** Pitfall 7 (unknown-node data loss across versions), plus TOC anchor drift, unsandboxed iframe XSS, and asset-server traversal.
**Uses:** `@tiptap/extension-mention`, existing asset server and suggestion patterns, DOMPurify where HTML surfaces exist.

### Phase 5: Editor Blocks — Rich & Synced Nodes
**Rationale:** KaTeX, Mermaid, and synced blocks are the heavy, risk-dense nodes (bundle size, XSS, recursion, event loops). Isolating them keeps their complexity from delaying Phase 4 and lets bundle/sanitization tests be written once for the whole set.
**Delivers:** Inline/block math with graceful syntax errors, Mermaid code/preview with theme reaction, synced block master/ref storage with cycle detection and query-invalidation propagation, both lazy-loaded and code-split.
**Requirements area:** 编辑器进阶块 (KaTeX, Mermaid, synced blocks).
**Avoids:** Pitfall 8 (bundle bloat, SVG XSS, KaTeX crashes) and Pitfall 9 (infinite recursion, cascading updates), plus markdown-serializer extensions for these nodes.
**Uses:** `@tiptap/extension-mathematics`, `katex`, `mermaid` (dynamic import), DOMPurify, MyGo event bus.

### Phase 6: Organization & Multi-Workspace
**Rationale:** Favorites and recents are cheap and depend only on Phase 2 fields; templates must deep-clone any block tree, so doing them after the full node suite avoids revisiting the cloner. Multi-workspace is deliberately the final wave: it re-roots the data directory, SQLite file, asset server, and sync engine, and therefore invalidates assumptions every earlier phase makes.
**Delivers:** Favorites section with reordering, local-only recents (LRU, quick switcher, trashed-page purge), builtin templates plus "save page as template" and UUID-regenerating instantiation, then workspace registry, create/switch, per-workspace sync config, and migration of existing `./data` into a default workspace.
**Requirements area:** 组织效率 (templates, favorites, recents, multi-workspace).
**Avoids:** Pitfall 10 (workspace path desynchronization), Pitfall 11 (navigation sync churn), Pitfall 12 (template identifier collisions and leaked asset links).
**Uses:** `PageDoc.Starred/IsTemplate`, `recent_pages`, `WorkspaceService.Close()/rehydrate`, `queryClient.clear()`.

### Phase Ordering Rationale

- Data portability first: it is additive, needs no migration, and produces the round-trip fixture set that later editor phases extend and re-run.
- Saved-view schema before renderers: renderers must never negotiate a moving document shape; one migration (user_version 2) serves views, favorites, templates, and recents.
- Editor split: the schema guard plus light nodes ship before KaTeX/Mermaid/synced blocks, so a hard problem in one heavy renderer cannot block mentions, media, columns, or TOC.
- Organization before workspace: templates need the final node vocabulary, and workspace switching must not be built on a service that still has features landing in it.
- Each phase owns the pitfalls it can verify in isolation (round-trip, malicious zip, multi-client view switching, timezone simulation, v1.0-schema deserialization, nested synced blocks), keeping regression tests close to the change.

### Research Flags

Phases likely needing deeper research during planning:
- **Phase 1:** Custom-node Markdown serializers and the exact `@tiptap/markdown` v3 API (including tables/task lists) are documented but not exercised here; also decide frontend-vs-Go parser ownership and how databases appear in a Markdown workspace export.
- **Phase 3:** Calendar drag/resize and date-range interactions, plus the `@dnd-kit` integration shape, need a short spike; the date-only contract itself is settled.
- **Phase 5:** Synced-block propagation through the MyGo event bus and query invalidation needs validation against the actual `mygo` event API; DOMPurify's SVG profile behavior should be tested, not assumed.
- **Phase 6:** Workspace teardown ordering (sync stop, SQLite close, asset server re-root) must be validated against current service internals before planning the switch UX.

Phases with standard patterns (skip research-phase):
- **Phase 2:** Additive struct fields, SQLite migrations, and CRUD RPCs follow the repo's existing store/index conventions.
- **Phase 4:** TipTap node views, suggestion popovers, and HTML5 media over the asset server are well-documented, established patterns.

## Confidence Assessment

| Area | Confidence | Notes |
|------|------------|-------|
| Stack | HIGH | Versions align with the repo (TipTap 3.32, React 19, TanStack Table 8.21); official-package choices verified via Context7. `@dnd-kit` presence claim corrected against `package.json`; new package APIs unverified until installed. |
| Features | HIGH | Grounded in Notion/AppFlowy/AFFiNE behavior and the repo's existing schema; scope and anti-features are explicit. |
| Architecture | HIGH | Every proposed change maps to a real file (`database_store.go`, `sqlite_index.go`, `service.go`, `sync/folder.go`) and preserves sync folder rules. |
| Pitfalls | HIGH | Each pitfall has a concrete failure mode, warning sign, and verification strategy; several are backed by upstream advisories. |

**Overall confidence:** HIGH, with package-level claims at MEDIUM until Phase 1/3/5 prove them in this codebase.

### Gaps to Address

- **Database rows in Markdown/zip export:** FEATURES requires workspace export but Markdown cannot carry typed properties. Decide (frontmatter + GFM table, or database JSON sidecar) during Phase 1 planning.
- **`@dnd-kit` and `@tanstack/react-virtual` absent:** add explicitly or choose alternatives; do not plan drag/virtualization as if already installed.
- **`@tiptap/markdown` custom-node coverage:** unknown until tested with callouts, toggles, page links, and the new v1.1 nodes; fallback is a hand-written serializer for custom nodes.
- **Mermaid bundle size:** PITFALLS cites ~3 MB, STACK cites ~1 MB; both unverified. Measure in Phase 5 and keep dynamic import mandatory regardless.
- **People mentions:** the app is single-user; `@user` remains decorative metadata with no notification semantics — confirm this is acceptable product behavior.
- **Recents durability:** stored in disposable `cache.db`; a cache wipe loses history. Accepted trade-off for zero sync churn, but document it.
- **Multi-workspace migration:** the automatic creation of a default workspace from existing `./data` is designed but unimplemented; needs a rollback path and a test with real v1.0 data.

## Sources

### Primary (HIGH confidence)
- `.planning/research/STACK.md` — package selection, versions, alternatives, and rejected approaches.
- `.planning/research/FEATURES.md` — feature landscape, dependencies, prioritization, anti-features.
- `.planning/research/ARCHITECTURE.md` — Scheme 4 boundaries, schemas, RPC/event additions, build order.
- `.planning/research/PITFALLS.md` — failure modes, verification strategies, security and performance traps.
- Context7 `/ueberdosis/tiptap-docs` — `@tiptap/markdown`, mention, mathematics, `generateHTML` APIs.
- Context7 `/katex/katex`, `/mermaid-js/mermaid` — offline rendering and client-side `mermaid.render` behavior.
- Repo ground truth: `internal/storage/fs/page_store.go`, `database_store.go`, `internal/storage/index/sqlite_index.go`, `internal/sync/folder.go`, `meta.go`, `src/components/database/DatabaseView.tsx`, `package.json`, commit `5c0ee26`.

### Secondary (MEDIUM confidence)
- Notion help center (views, boards, calendars, galleries, synced blocks, columns) — expected interaction semantics.
- AppFlowy and AFFiNE documentation/source — competitor behavior for views, covers, and templates.
- ProseMirror schema guide, Snyk zip-slip research, Mermaid security docs, MDN `Date.parse` notes — pitfall mechanics and mitigations.

### Tertiary (LOW confidence)
- Version-specific claims for `mermaid@^11.4.1`, `katex@^0.16.21`, `date-fns@^4.1.0` — from research, not yet installed or built here.
- `@tiptap/markdown` custom-node serialization behavior — documented, not exercised in this repo.

---
*Research completed: 2026-10-17*
*Ready for roadmap: yes*
