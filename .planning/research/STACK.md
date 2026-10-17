# Stack Research

**Domain:** Local-First Notion Clone v1.1 Enhancements (Data Portability, Advanced Views, Advanced Blocks, Organization)
**Researched:** 2026-10-17
**Confidence:** HIGH

---

## Recommended Stack

### Core Technologies

| Technology | Version | Purpose | Why Recommended |
|------------|---------|---------|-----------------|
| **`@tiptap/markdown`** | `^3.32.0` | Bidirectional Markdown import & export for TipTap | Official TipTap v3 Markdown extension (released in TipTap 3.7+ and matching TipTap 3.32). Replaces legacy third-party `tiptap-markdown` and direct ProseMirror AST wrangling. Provides `editor.markdown.parse(md)` to convert markdown strings to TipTap JSON trees, and `editor.markdown.serialize(json)` or `editor.getMarkdown()` to produce clean CommonMark/GFM markdown with table and task list support. |
| **`@tiptap/html`** (or `@tiptap/core`'s `generateHTML`) | `^3.32.0` | Standalone HTML export without mounting headless DOM elements | Exports Scheme 4 page block trees to clean standalone HTML strings (`generateHTML(json, extensions)`). Zero DOM overhead; perfectly replicates editor rendering schema including custom callouts, code blocks, task lists, and tables. |
| **Go `archive/zip` + `os`** (Standard Library) | `go 1.27+` (std) | Whole-workspace ZIP backup creation and restore engine | Implemented in Go backend with zero additional dependencies and zero cgo. Packages `pages/*.json`, `databases/*.json`, `assets/*` (and skips temp files like `*.tmp`, `sync_meta.json`). Directly writes to local disk or streams via native OS file paths, avoiding browser webview memory exhaustion (WebKitGTK/WKWebView heap crashes when handling 500MB+ zip blobs in JS memory). |
| **`@tiptap/extension-mention`** | `^3.32.0` | Notion-style `@mention` inline node (pages, dates, users) | Official TipTap extension matching `@tiptap/core` 3.32. Reuses existing `@tiptap/suggestion` patterns (already working in `src/components/editor/pageLinkSuggestion.ts` and `slashCommandMenu`) for popovers with `@` trigger, producing inline atom mention nodes for pages, dates, or database rows. |
| **`@tiptap/extension-mathematics` & `katex`** | `^3.32.0` / `^0.16.21` | LaTeX math formula rendering (inline `$..$` and block `$$..$$`) | `@tiptap/extension-mathematics` provides native ProseMirror schema nodes for inline and block LaTeX formulas, input rules (`$...$`), and click-to-edit interaction. `katex` is bundled locally with static CSS (`katex/dist/katex.min.css`) and web fonts, delivering instantaneous, 100% offline TeX rendering without server or external CDN calls. |
| **`mermaid`** | `^11.4.1` (or `^11.0.0`) | Offline diagram rendering (flowcharts, sequence diagrams, mindmaps) in code/diagram blocks | Industry-standard diagram-as-code library. Supports client-side headless SVG generation via `await mermaid.render(id, code)` inside a custom React NodeView (`MermaidNode`). Configured with `startOnLoad: false` and lazy-imported via Vite `import('mermaid')` code-splitting so the 1MB bundle only loads when a Mermaid block is visible. 100% offline without network requests. |

---

### Supporting Libraries

| Library | Version | Purpose | When to Use |
|---------|---------|---------|-------------|
| **`@dnd-kit/core` & `@dnd-kit/sortable`** | `^6.3.1` / `^10.0.0` | Drag-and-drop orchestration for Kanban boards and block handles | Reuses existing `@dnd-kit` primitives already in `package.json` for multi-column drag-and-drop in Kanban views (moving cards between Select column status buckets) and editor block drag handles (`:::`) without native HTML5 DnD quirks on Linux/macOS webviews. |
| **`@tanstack/react-table`** | `^8.21.2` | Core data model, filtering, and sorting state for Kanban, Calendar, and Gallery | Reuses the existing TanStack Table instance (`useReactTable`). View modes (Table, Board/Kanban, Calendar, Gallery) are simply different visual renderers driven by the same reactive TanStack Table state machine (`columnFilters`, `sorting`, `globalFilter`). |
| **`date-fns`** | `^4.1.0` | Calendar grid math (days in month, start of week, week rows) | Lightweight date calculation functions (`startOfMonth`, `endOfMonth`, `startOfWeek`, `endOfWeek`, `eachDayOfInterval`, `isSameMonth`, `isSameDay`, `format`) for the offline custom Calendar grid view. |
| **Go Loopback Asset Server (`internal/storage/server`)** | Existing internal | Streaming PDF, video, and audio media blocks | No new library. The existing Go loopback HTTP server (`http://127.0.0.1:<port>/assets/<hash>.<ext>`) with `http.ServeFile` already handles Range requests, streaming video/audio buffering, and PDF display in HTML `<video>`, `<audio>`, and `<iframe>` / `<embed type="application/pdf">`. |

---

### Development Tools

| Tool | Purpose | Notes |
|------|---------|-------|
| **Vite Dynamic Import Chunking** | Splits heavy offline libraries (`mermaid`, `katex`) | Configured in `vite.config.ts` via standard dynamic `import('mermaid')` to keep initial webview load sub-50ms. |
| **`mygo generate`** | Go ↔ TS IPC bridge contract generation | Automatically exposes new Go methods (`ExportMarkdown`, `ExportHTML`, `CreateWorkspaceZip`, `RestoreWorkspaceZip`, `OpenNativeSaveDialog`, `OpenNativeOpenDialog`) to `src/mygo.ts`. |

---

## Installation

### Frontend Packages (React 19 + TipTap 3.32)

```bash
# TipTap Official v3 Extensions for v1.1
npm install @tiptap/markdown@^3.32.0 @tiptap/extension-mention@^3.32.0 @tiptap/extension-mathematics@^3.32.0

# Math & Diagram Rendering (Offline Bundled)
npm install katex@^0.16.21 mermaid@^11.4.1

# Date Utilities for Calendar View
npm install date-fns@^4.1.0

# Type Definitions
npm install -D @types/katex@^0.16.7
```

### Backend (Go Module)

No new Go module dependencies required (`go 1.27.2` standard library `archive/zip`, `compress/flate`, `io`, `path/filepath`, `net/http` provides all required capabilities).

---

## Alternatives Considered

| Recommended | Alternative | When to Use Alternative |
|-------------|-------------|-------------------------|
| **`@tiptap/markdown`** | `unified` / `remark` / `rehype` | Unified pipeline is superior for generic AST transformations across different markup targets (e.g. AsciiDoc, MDX), but introduces massive overhead and impedance mismatch when serializing/deserializing TipTap's ProseMirror JSON documents. `@tiptap/markdown` operates directly on TipTap extension schemas. |
| **`@tiptap/markdown`** | `tiptap-markdown` (aguingand) | Legacy community package used in TipTap v2. The author officially deprecated it in favor of TipTap 3's official `@tiptap/markdown`. |
| **`@tiptap/markdown`** | `prosemirror-markdown` | Requires manually writing custom ProseMirror `MarkdownParser` and `MarkdownSerializer` specs for every custom node (callouts, toggles, task lists, page links). `@tiptap/markdown` already handles standard and custom TipTap nodes. |
| **Go-side `archive/zip` + Native Dialog** | Client-side `JSZip` + `FileSaver.js` | JSZip forces the webview to buffer entire workspaces (including hundreds of megabytes of media assets) into WebKit/V8 ArrayBuffers, triggering out-of-memory crashes in embedded desktop webviews. Go standard library streams directly from filesystem to zip file on disk with zero memory overhead. |
| **TanStack Table + `@dnd-kit`** | Dedicated Kanban/Calendar libraries (e.g., `@hello-pangea/dnd`, `react-big-calendar`, `FullCalendar`) | External view-specific libraries impose rigid DOM structures, bulky dependencies (FullCalendar is >300KB and requires commercial licenses or legacy styling), and diverge data models. TanStack Table already holds filtered/sorted row state; custom React components for Board, Calendar, and Gallery render that exact state. |
| **`@tiptap/extension-mathematics`** | Direct custom KaTeX NodeView | The official extension already wires ProseMirror input rules (`$...$`), decorations, and inline/block node schemas. Building from scratch is reinventing tested AST logic. |
| **Custom Synced Block Node (Reference by UUID)** | TipTap Collaboration / Yjs (`y-tiptap`) | Yjs is designed for real-time multiplayer WebRTC/WebSocket editing. For local Notion-style synced blocks, an atom block holding a referenced `syncedBlockId` (stored in Scheme 4 `data/pages/<id>.json` or `data/blocks/<id>.json`) rendered reactively via TanStack Query is vastly simpler and syncs cleanly via WebDAV without CRDT vector clock drift. |

---

## What NOT to Use

| Avoid | Why | Use Instead |
|-------|-----|-------------|
| **`tiptap-markdown` (aguingand)** | Deprecated by author after TipTap 3.7+ introduced official `@tiptap/markdown`. Lacks compatibility with TipTap 3.32 custom node schemas. | `@tiptap/markdown` (`^3.32.0`). |
| **`JSZip` / `jszip`** | Creating multi-megabyte or gigabyte workspace zip backups in the JavaScript thread locks the UI and crashes webview processes (`WKWebView` WebContent process crash, `WebKitGTK` OOM). | Go backend `archive/zip` streaming directly on disk. |
| **`FullCalendar` / `react-big-calendar`** | Massive bundle size (>400KB), incompatible theming with Tailwind v4, heavyweight date engines (moment/luxon), unnecessary scheduling features. | Lightweight offline date grid (`date-fns` + 100-line React grid mapping TanStack Table rows by date property). |
| **`react-kanban` / `react-beautiful-dnd`** | `react-beautiful-dnd` is abandoned and broken on React 19. Standalone kanban packages force separate data stores. | `@dnd-kit/core` + TanStack Table (already in project stack). |
| **`MathJax`** | 10x slower render time than KaTeX, massive font/asset payload, complex DOM rendering. | `katex` + `@tiptap/extension-mathematics`. |
| **Remote Mermaid CDN (`cdn.jsdelivr.net`)** | Violates local-first, offline-first architectural requirements. Fails when user is offline. | Bundled `mermaid` package compiled into local Vite assets. |
| **External PDF Readers (`pdfjs-dist` / `react-pdf`)** | Adds 2MB+ worker scripts and canvas rendering overhead for simple document embedding. | Native webview PDF rendering via `<embed src="http://127.0.0.1:<port>/assets/<hash>.pdf" type="application/pdf" />` or `<iframe>`. |
| **Hosted Workspace Services** | Contradicts single-binary zero-cgo local-first mandate. | Scheme 4 multi-workspace directory routing (`~/.config/my-gotion/workspaces/<name>/`). |

---

## Stack Patterns by Variant

### Theme 1: Data Portability (Markdown, HTML, ZIP)
- **Markdown Export:** Call `@tiptap/markdown`'s `MarkdownManager` or `editor.markdown.serialize(page.blocks)` in frontend, or pass blocks to Go to write directly to a user-chosen `.md` file path via Go file dialog.
- **Markdown Import:** Read markdown file via Go, send text to frontend, invoke `editor.markdown.parse(markdownText)` to generate TipTap JSON, then insert into Scheme 4 storage.
- **HTML Export:** Use `generateHTML(blocks, getEditorExtensions())` from `@tiptap/core` / `@tiptap/html`, wrap with a styled boilerplate HTML template (including embedded Tailwind CSS styles or inline classes), and write to disk via Go.
- **Whole-Workspace Backup/Restore:** 
  1. Frontend clicks "Export Workspace Backup".
  2. Frontend asks Go: `mygo.call("CreateWorkspaceZip", targetPath)`.
  3. Go traverses `data/pages`, `data/databases`, `data/assets`, writes zip entries with standard deflation, skipping cache/lock files.
  4. Restore: Go unzips into a target directory, triggers SQLite index rebuild (`rebuildIndex()`), and emits a refresh event to the frontend.

### Theme 2: Database Advanced Views (Kanban, Calendar, Gallery)
- **Unified State Machine:** All views consume `useReactTable({ data: rows, columns, state: { columnFilters, sorting } })`.
- **Kanban Board:** Groups `table.getRowModel().rows` by a target `select` property. Columns represent select options. Dragging a card between columns uses `@dnd-kit/core` to update the row's property value and persist via Scheme 4 `UpdateRow`.
- **Calendar Grid:** `date-fns` generates the 35 or 42 grid cells (weeks x days) for the selected month. Rows with matching `date` property appear inside day cells. Drag-and-drop or click changes the date property.
- **Gallery Cards:** Grid layout (`grid grid-cols-1 sm:grid-cols-2 md:grid-cols-3 lg:grid-cols-4`) rendering row title, cover/preview image (from asset store or page content), and selected visible properties.
- **View Configuration Storage:** Persisted in `DatabaseDoc.views` array inside Scheme 4 JSON:
  ```ts
  interface DatabaseViewDef {
    id: string;
    name: string;
    type: "table" | "board" | "calendar" | "gallery";
    filter: ColumnFilter[];
    sort: ColumnSort[];
    groupByColumnId?: string; // for Kanban
    dateColumnId?: string;    // for Calendar
    visibleColumnIds: string[];
  }
  ```

### Theme 3: Advanced Editor Blocks
- **@Mentions:** `@tiptap/extension-mention` configured with suggestion dropdown (using existing `cmdk` or popup pattern) supporting `@Page`, `@Date`, and `@Database`.
- **Math Formulas:** `@tiptap/extension-mathematics` with `katex/dist/katex.min.css`. When cursor enters math node, shows raw LaTeX input popover; when blurred, KaTeX renders crisp mathematical typography.
- **Mermaid Diagrams:** Custom TipTap block node `MermaidBlock`. In edit mode: text area for Mermaid syntax. In preview mode: `mermaid.render()` outputs SVG directly into the node view.
- **Media Blocks (PDF, Video, Audio):** 
  - File uploaded via existing `WorkspaceService.UploadAsset`.
  - Media block node stores asset URL `http://127.0.0.1:<port>/assets/<hash>.<ext>`.
  - Video uses standard HTML5 `<video controls src="...">`.
  - Audio uses HTML5 `<audio controls src="...">`.
  - PDF uses `<iframe src="..." class="w-full h-[600px] border rounded" />`.
- **Synced Blocks:**
  - Storage: Scheme 4 stores reusable block trees in `data/synced_blocks/<id>.json` (or inside a dedicated page).
  - TipTap Node: `SyncedBlockNode` with attribute `syncedBlockId`.
  - NodeView fetches content via TanStack Query and renders the inner block editor. Editing updates the master synced block and invalidates queries across open views.

### Theme 4: Workspace Organization (Templates, Favorites, Recent, Multi-Workspace)
- **Storage-Level Design (Zero New Libraries):**
  - **Templates:** Stored as ordinary `PageDoc` with `isTemplate: true` under `data/pages/`. When creating a page "From Template", the backend deep-copies the template's `blocks` tree with new UUIDs.
  - **Favorites & Recents:** Stored in a lightweight local config file `workspace_meta.json` (or cached in SQLite `meta` table):
    - `favoritePageIds: string[]`
    - `recentPages: { id: string; viewedAt: number }[]` (capped at 20 entries)
  - **Multi-Workspace:** Go `WorkspaceService` takes active workspace directory as configuration. Switching workspaces closes the current SQLite index, mounts the new directory, starts the asset server for the new directory, and notifies the frontend.

---

## Version Compatibility

| Package A | Compatible With | Notes |
|-----------|-----------------|-------|
| `@tiptap/markdown@^3.32.0` | `@tiptap/core@^3.32.0` | Official first-party extension matching exact TipTap minor version. |
| `@tiptap/extension-mention@^3.32.0` | `@tiptap/react@^3.32.0` | Fully compatible with React 19 and `@tiptap/suggestion`. |
| `@tiptap/extension-mathematics@^3.32.0` | `katex@^0.16.21` | Requires peer dependency `katex` and CSS import. |
| `mermaid@^11.4.1` | `vite@^6.2.0` / `react@^19.0.0` | Must be code-split / dynamic-imported to avoid inflating main editor bundle. |
| `@tanstack/react-table@^8.21.2` | `@dnd-kit/core@^6.3.1` | Clean separation between table data models and drag-and-drop pointer events. |
| `date-fns@^4.1.0` | `react@^19.0.0` | Tree-shakeable pure functions, zero bundle bloat. |

---

## Integration Notes

1. **TipTap v3 Markdown Pipeline:**
   `@tiptap/markdown` in TipTap 3 uses the unified `MarkdownManager`. Import directly:
   ```ts
   import { Markdown } from "@tiptap/markdown";
   // In getEditorExtensions:
   Markdown.configure({
     html: false, // keep clean markdown
     transformPastedText: true,
   })
   ```
2. **Offline Bundling for Fonts & Styles:**
   KaTeX requires its font files (`.woff2`). Vite automatically assets-bundles fonts referenced from `katex/dist/katex.min.css` into `dist/assets/`, ensuring 100% offline rendering without internet access.
3. **Go Zero-cgo Zip Streamer:**
   Use Go's `archive/zip` with `filepath.Walk`:
   ```go
   func (s *WorkspaceService) CreateWorkspaceZip(destPath string) error {
       zipFile, err := os.Create(destPath)
       if err != nil { return err }
       defer zipFile.Close()
       w := zip.NewWriter(zipFile)
       defer w.Close()
       // Walk pages/, databases/, assets/ and write to zip
   }
   ```
   This guarantees native filesystem performance, instant creation, and zero IPC buffer limit issues.

---

## Sources

- Context7 `/ueberdosis/tiptap-docs` — Verified `@tiptap/markdown`, `@tiptap/extension-mention`, `@tiptap/extension-mathematics`, `@tiptap/static-renderer`, and `generateHTML` APIs for TipTap v3.
- Context7 `/aguingand/tiptap-markdown` — Verified deprecation notice for legacy community package in favor of official `@tiptap/markdown`.
- Context7 `/katex/katex` — Verified KaTeX standalone offline rendering and stylesheet requirements.
- Context7 `/mermaid-js/mermaid` — Verified `mermaid.render` client-side API, headless SVG injection, and dynamic import feasibility.
- Project Source Codebase (`package.json`, `go.mod`, `internal/storage/*`, `src/components/editor/*`) — Ground-truth verified existing React 19, TipTap 3.32, Tailwind v4, TanStack Table, dnd-kit, and Go asset loopback server architecture.

---
*Stack research for: Local-First Notion Clone (my-gotion v1.1)*
*Researched: 2026-10-17*
