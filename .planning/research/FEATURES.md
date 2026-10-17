# Feature Research: Milestone v1.1

**Domain:** Local-First Block-Based Document & Database Workspace (Notion Alternative) — Milestone v1.1 Capabilities  
**Researched:** 2026-10-17  
**Confidence:** HIGH  

---

## Executive Summary

Milestone v1.1 extends MyGotion's stable Scheme 4 foundation (JSON SSOT per page/database, rebuildable SQLite projection, WebDAV sync, core block editor, and single table view) across four productivity pillars:
1. **Data Portability**: Page / Subtree / Workspace Markdown & HTML export, Markdown import to TipTap blocks, and full-workspace zip backup/restore.
2. **Database Advanced Views**: Kanban board (grouped by Select), Calendar (by Date), and Gallery (cards with covers); multi-view tabs with persistent per-view filters, sorts, and layout state.
3. **Advanced Editor Blocks**: Embeds/Bookmarks, Media (PDF/Video/Audio), Table of Contents (TOC), Multi-column layouts, Synced Blocks, @Mentions, Math (KaTeX inline/block), and Mermaid diagrams.
4. **Organization**: Page templates (builtin & from page), Favorites pinning, Recents LRU list, and multi-workspace switching and storage isolation.

All capabilities adhere strictly to MyGotion's architectural constraints: pure offline-first execution, no cgo, single-binary distribution (`egoist/mygo`), human-readable JSON files on disk as the Single Source of Truth (SSOT), and conflict-resilient WebDAV file sync.

---

## Feature Landscape (By Theme)

### Theme 1: Data Portability & Backup

#### Table Stakes (Users Expect These)

| Feature | Why Expected | Complexity | Notes & Behaviors |
|---------|--------------|------------|-------------------|
| **Export Scope Selection** | Users expect to export just the current single page, an entire branch (page + all descendants), or the full workspace. | MEDIUM | - **Single Page**: Exports `<title>.md` or `<title>.html` + local `./assets/` folder containing referenced attachments.<br>- **Subtree / Branch**: Recursively traverses `parentId` relationships. Builds a folder hierarchy matching the page tree, output as a `.zip` archive containing nested folders/files.<br>- **Workspace**: Dumps all non-trashed pages, databases, and global `assets/` into a structured archive. |
| **High-Fidelity Markdown Export** | Markdown is the universal lingua franca of PKM tools (Obsidian, Logseq, GitHub). Users expect their headings, lists, tables, code, and basic blocks to preserve formatting. | MEDIUM | - Standard blocks map 1:1 to CommonMark / GFM.<br>- **Tables**: Serialized to GFM pipe tables (`| col | col |`).<br>- **Callouts**: Standardized as GitHub-flavored Markdown blockquotes (`> [!NOTE]` / `> [!TIP]`) with emoji/icon preserved.<br>- **Toggles**: Exported as HTML5 `<details><summary>Title</summary>Content</details>` (matching Notion Enhanced Markdown format).<br>- **Images/Assets**: Relative local paths (`./assets/<hash>.png`), bundled inside the exported zip.<br>- **Page Links**: Internal `[[Page Title]]` or `[Page Title](./page-uuid.md)`. |
| **Markdown Import into TipTap Blocks** | Migrating notes from Obsidian, Bear, or Notion export into MyGotion must not degrade to raw text blocks. | HIGH | - Parses CommonMark/GFM AST (via `markdown-it` or `marked` on frontend / Go parser backend).<br>- Maps headers (`#`-`###`), blockquotes, code fences, task lists (`- [ ]`), and pipe tables to native TipTap block nodes.<br>- **Unsupported / Unknown Syntax**: Graceful fallback: complex HTML tags, custom shortcodes, or raw LaTeX environments fall back to standard text blocks or fenced code blocks with language annotations—**never** drop user data or crash the parser. |
| **Full-Workspace Zip Backup & Restore** | Disaster recovery and cold backups are paramount for local-first software where users own their data. | MEDIUM | - **Backup**: Atomically bundles `data/pages/*.json`, `data/databases/*.json`, `data/assets/*`, and `workspace.json` into a timestamped `.zip` archive (`gotion-backup-YYYYMMDD-HHMMSS.zip`).<br>- **Restore**: Validates archive structure and JSON schema, prompts user for confirmation (Replace vs Merge into new workspace), unpacks to data directory, and triggers a full SQLite projection rebuild (`RebuildIndex()`). |

#### Differentiators (Competitive Advantage)

| Feature | Value Proposition | Complexity | Notes |
|---------|-------------------|------------|-------|
| **Deterministic Clean Markdown Export** | Unlike Notion's messy export (which injects non-standard UUID hashes into filenames like `Page%20Title%20ab38c4...`), MyGotion exports human-clean filenames with duplicate resolution (`Title.md`, `Title (1).md`). | LOW | Preserves human readability in filesystem tools, VSCode, and Obsidian. |
| **Zero-Loss Frontmatter Metadata** | Injects YAML frontmatter (`id`, `created`, `updated`, `icon`, `tags`) during Markdown export, allowing lossless re-import into MyGotion or Obsidian. | LOW | Standardizes note metadata without proprietary lock-in. |
| **Self-Contained Offline HTML Export** | Exports pages as fully offline HTML documents with embedded CSS and relative assets, viewable in any browser without internet or localhost server. | MEDIUM | Ideal for sharing notes or read-only documentation with non-MyGotion users. |

#### Anti-Features (Commonly Requested, Often Problematic)

| Feature | Why Requested | Why Problematic | Alternative |
|---------|---------------|-----------------|-------------|
| **Direct Live 2-Way Markdown Sync with Disk** | Obsidian users want MyGotion to directly edit `.md` files on disk instead of Scheme 4 JSON. | Markdown cannot losslessly represent Notion-grade database schemas, typed properties, cell-level relations, multi-column layouts, and synced blocks without ugly hacks or data loss. | **Explicit On-Demand Import/Export**: Scheme 4 JSON remains the immutable SSOT; import and export are clean, deterministic operations. |
| **PDF Export via Headless Chromium in Desktop** | Users request "Export to PDF" with custom CSS page breaks. | Bundling Puppeteer/Playwright or invoking system headless Chrome adds 300MB+ bloat or fragile external system dependencies. | **Native Print-to-PDF**: Use the native webview's `window.print()` with a dedicated `@media print` stylesheet. Zero binary overhead. |

---

### Theme 2: Database Advanced Views & View State Persistence

#### Table Stakes (Users Expect These)

| Feature | Why Expected | Complexity | Notes & Behaviors |
|---------|--------------|------------|-------------------|
| **Multi-View Tabs & Persistence** | Users expect to create multiple views on the same database (e.g. "All Tasks" [Table], "Sprint Board" [Kanban], "Editorial Calendar" [Calendar]). | MEDIUM | - Database schema holds a `views: DatabaseViewDef[]` array in `data/databases/<id>.json`.<br>- Each view persists: `id`, `name`, `type` (`table` \| `board` \| `calendar` \| `gallery`), `filterTree`, `sortCriteria`, `layoutConfig` (grouping column, visible properties, card size).<br>- Switching tabs instantly switches presentation without re-fetching raw data from disk. |
| **Kanban Board View** | Essential for task management, sprint tracking, and stage-gate pipelines. | HIGH | - **Grouping Column**: Grouped by a `Select` property (or `Checkbox`). Columns correspond to select options + a mandatory **"No Status" / Uncategorized** column for empty cells.<br>- **Card Drag-and-Drop**: Dragging a card between columns atomically updates that row's Select property value.<br>- **Vertical Reordering**: Dragging within a column updates a local `sortOrder` for deterministic positioning.<br>- **Column Operations**: Ability to collapse/hide empty columns. |
| **Calendar View** | Vital for event planning, editorial schedules, and deadline tracking. | HIGH | - **Date Field Binding**: Must bind to a `Date` column.<br>- **Month Grid**: Standard 7-day grid (Monday or Sunday start based on locale).<br>- **Date Ranges**: Rows with both `startDate` and `endDate` render as continuous spanning event bars across days.<br>- **Undated Items Drawer**: Essential UX: an expandable "No Date" drawer/sidebar allowing users to drag undated records directly onto a calendar day cell to assign dates. |
| **Gallery View** | Visual-first showcase for moodboards, recipe collections, book lists, and project portfolios. | MEDIUM | - **Card Grid**: Responsive CSS grid with configurable card sizes: `Small`, `Medium`, `Large`.<br>- **Cover Image Selection**: Configurable preview source: (1) `Page Cover`, (2) `First Image Block in Page Content`, or (3) `None` (shows title and properties only).<br>- **Property Badges**: Toggle visibility of selected properties on the card face. |

#### Differentiators (Competitive Advantage)

| Feature | Value Proposition | Complexity | Notes |
|---------|-------------------|------------|-------|
| **Instant Client-Side View Switching** | All rows for a database are already cached in TanStack Query; switching from Table to Kanban to Gallery has 0ms latency and 0 network overhead. | LOW | Leverages client-side TanStack state machine without round-tripping to backend. |
| **Offline Drag-Drop Safety** | Dragging cards in Kanban or Calendar modifies local row properties and writes immediately to the row's `<id>.json` file, with automatic debounced SQLite index update. | MEDIUM | Fully resilient to network interruptions. |

#### Anti-Features (Commonly Requested, Often Problematic)

| Feature | Why Requested | Why Problematic | Alternative |
|---------|---------------|-----------------|-------------|
| **Multi-Property 2D Subgroup Matrix (Swimlanes by 2 Selects)** | Notion allows grouping by Status horizontally and Priority vertically (swimlanes). | Dramatically increases drag-and-drop state matrix complexity (2D coordinate calculation, dragging across dual-axis properties) and clutters small laptop screens. | **Single-property Kanban grouping** with multi-level sorting and filtering within columns. |
| **Timeline / Gantt View with Dependency Lines in v1.1** | Project managers request interactive Gantt dependency arrows (`A -> B`). | Requires canvas-based Bezier curve routing, critical path scheduling algorithms, circular dependency detection, and complex zoom/pan virtualization. | **Calendar Month/Week view** in v1.1. Gantt/Timeline deferred to v2. |

---

### Theme 3: Advanced Editor Blocks

#### Table Stakes (Users Expect These)

| Feature | Why Expected | Complexity | Notes & Behaviors |
|---------|--------------|------------|-------------------|
| **Embeds & Bookmarks** | Pasting a web link should allow displaying a rich preview card or embedded interactive iframe. | MEDIUM | - **Bookmark Block**: Fetches OpenGraph metadata (`title`, `description`, `favicon`, `og:image`).<br>- **Embed Block**: Embeds approved iframes (YouTube, Bilibili, CodePen, Google Maps, Figma).<br>- **Failure States**: If offline, target blocked by CORS, or metadata scrape fails: gracefully falls back to a clean plain hyperlink card with URL and retry button—**never** show a blank broken box. |
| **Media Blocks (PDF, Video, Audio)** | Storing lectures, recordings, and PDF documents directly in notes. | MEDIUM | - **PDF Block**: Embedded native PDF viewer using the webview's built-in PDF engine (`<iframe src="...">` or PDF.js) with page navigation, zoom, and download button.<br>- **Video / Audio Blocks**: Native HTML5 `<video controls>` / `<audio controls>` pointing to local `/assets/<hash>.<ext>`.<br>- **Failure States**: Missing asset or unsupported codec displays a fallback card with file size, filename, and "Open in System App" button. |
| **Table of Contents (TOC)** | Quick navigation in long-form technical documentation or essays. | LOW | - Automatically scans the current document for `heading` nodes (H1, H2, H3).<br>- Renders an indented list matching heading levels.<br>- **Anchor Behavior**: Clicks generate URL-safe slugs (`#heading-text-hash`), smoothly scrolling the editor viewport to the target block and briefly flashing a highlight ring.<br>- **Live Spy**: Optional active state highlighting the heading currently in viewport. |
| **Multi-Column Layout** | Side-by-side text, comparison tables, and dashboard-style page layouts. | HIGH | - Structured as a `column_list` containing 2 to 5 `column` child containers in TipTap.<br>- **Responsive Rules**: On desktop, renders as a CSS Flexbox/Grid with draggable separator handles to adjust column widths (percentages summing to 100%). On narrow windows or mobile (<768px), gracefully collapses to a single vertical stack. |
| **Synced Blocks** | Reusing navigation headers, callout warnings, or contact cards across multiple pages. | HIGH | - **Pointers**: The original synced block has `isOriginal: true` and a unique `syncId`. Transcluded copies store `refId: <syncId>`.<br>- **Edit Semantics**: Editing any instance broadcasts changes via MyGo event bus (`SyncedBlockUpdated`) to all open views, re-rendering instances simultaneously.<br>- **Cycle & Nesting Guard**: Synced blocks cannot contain themselves (recursive nesting detected and prohibited).<br>- **Unsync Behavior**: User can "Unsync" an instance to detach it into independent local blocks, or "Unsync All" to convert all instances to static blocks. |
| **@Mentions** | Contextual inline references to pages, dates, and people. | MEDIUM | - Typing `@` triggers a popover menu with tabbed / categorized results: (1) Pages, (2) Dates (e.g. `@Today`, `@Tomorrow`, `@2026-10-18`), (3) People.<br>- **Local / Notification-Free Semantics**: In a single-user local-first app, `@User` is purely decorative/metadata (assignee tracking); it does **not** send push notifications or emails.<br>- Clicking an `@Page` mention navigates to that page; `@Date` opens a calendar popover. |
| **Math Equations (KaTeX)** | Essential for STEM students, researchers, and engineers. | MEDIUM | - **Inline Math**: Triggered via `$formula$`. Renders inline alongside text spans.<br>- **Block Math**: Fenced `$$ ... $$` block with centered layout.<br>- **Error Handling**: Malformed LaTeX syntax renders invalid tokens in red with an inline tooltip explaining the syntax error (using KaTeX's `throwOnError: false`), without crashing TipTap. |
| **Mermaid Diagrams** | Architectural diagrams, flowcharts, sequence charts, and state machines. | MEDIUM | - Code block with language set to `mermaid`.<br>- Switches between Code editor tab and Live Rendered SVG tab.<br>- **Error Handling**: Syntax errors display an inline error banner with line numbers while preserving the raw code for editing.<br>- **Theme Integration**: Diagram styles dynamically react to Dark/Light mode toggle. |

#### Differentiators (Competitive Advantage)

| Feature | Value Proposition | Complexity | Notes |
|---------|-------------------|------------|-------|
| **100% Offline Asset-Backed Media** | Media files and PDFs are stored in local `/assets/` and streamed over local Go asset server (`http://127.0.0.1:<port>/assets/...`). | LOW | Zero buffering lag, no cloud bandwidth costs, completely functional on airplanes. |
| **Local Metadata Scraping with Cache** | OpenGraph bookmark metadata scraped via Go backend and cached in `data/assets/meta-<hash>.json`. | MEDIUM | Subsequent loads require zero network requests and render instantly. |

#### Anti-Features (Commonly Requested, Often Problematic)

| Feature | Why Requested | Why Problematic | Alternative |
|---------|---------------|-----------------|-------------|
| **Arbitrary Unsandboxed Third-Party Iframe Embeds** | Users want to embed arbitrary arbitrary web apps and widgets. | Cross-site scripting (XSS), webview security bypass, unexpected autoplay audio, and battery drain. | **Curated Whitelist** (YouTube, Bilibili, CodePen, Figma, Maps) + generic OpenGraph Bookmark cards. |
| **Decentralized Multi-User P2P Synced Blocks** | Collaborative multi-user editing inside synced blocks over P2P. | Enormous CRDT overhead, network partition reconciliation nightmares over WebDAV. | **Deterministic Local Master/Ref Synced Blocks**: Master block saved in Scheme 4 storage; references dynamically render master content. |

---

### Theme 4: Workspace Organization & Efficiency

#### Table Stakes (Users Expect These)

| Feature | Why Expected | Complexity | Notes & Behaviors |
|---------|--------------|------------|-------------------|
| **Page Templates** | Eliminates repetitive setup for meeting notes, weekly reviews, and bug trackers. | MEDIUM | - **Create from Existing Page**: "Save as Template" duplicates the page's block tree and properties into `data/templates/<id>.json`.<br>- **Builtin Templates**: Ships with 4–6 clean builtin templates (Meeting Notes, Task Sprint, Reading List, Cornell Notes, Daily Journal).<br>- **Instantiation**: Applying a template generates fresh UUIDs for the new page and all child blocks, replacing dynamic tokens (e.g. `{{date}}` -> `2026-10-17`). |
| **Favorites Pinning** | Fast access to the top 5–10 active pages without hunting through a deep tree. | LOW | - Dedicated collapsible **"Favorites"** section pinned at the top of the sidebar.<br>- Toggle via page menu or header star button (`★`).<br>- Stored as an ordered list of page IDs in `workspace.json` (`favorites: string[]`).<br>- Drag-and-drop reordering within Favorites. Unstarring immediately removes from list without affecting page tree position. |
| **Recent Pages (Recents)** | Effortless hopping between recently edited or viewed pages. | LOW | - Global LRU (Least Recently Used) cache stored in `localStorage` or `workspace.json` (capped at 20 items).<br>- Updates timestamp on page open.<br>- Exposed in Quick Switcher (`Cmd/Ctrl + P`) as top suggestions before typing, and in a sidebar "Recent" popover/list.<br>- Automatically purges entries if a page is trashed. |
| **Multi-Workspace Switching & Isolation** | Users manage distinct contexts (e.g. "Work", "Personal", "Research") that must never cross-pollinate. | MEDIUM | - **Directory Isolation**: Each workspace has its own root directory containing its own `data/pages/`, `data/databases/`, `data/assets/`, and `cache.db`.<br>- **Sync Isolation**: Each workspace maintains independent WebDAV sync credentials and endpoints.<br>- **Switcher UX**: Clean dropdown in top-left sidebar showing workspace name, icon, and switch action. Switching restarts or re-points the Go `WorkspaceService` cleanly. |

#### Differentiators (Competitive Advantage)

| Feature | Value Proposition | Complexity | Notes |
|---------|-------------------|------------|-------|
| **Instant Workspace Context Switching** | In Electron apps, multi-workspace often means loading multiple multi-hundred-megabyte webviews. In MyGotion, switching workspaces simply updates the Go backend's active directory pointer and resets TanStack Query cache. | LOW | Instantaneous switch (<200ms) with zero memory inflation. |
| **Per-Workspace WebDAV Target** | Allows syncing "Work" workspace to corporate Nextcloud and "Personal" to personal WebDAV/NAS. | LOW | Complete privacy and network separation. |

#### Anti-Features (Commonly Requested, Often Problematic)

| Feature | Why Requested | Why Problematic | Alternative |
|---------|---------------|-----------------|-------------|
| **Cross-Workspace Page Transclusion / Synced Blocks** | Users want to transclude a block from "Work" into "Personal". | Creates cross-directory dependency chains; breaks WebDAV sync when only one workspace is synced; creates dangling pointers if one directory is moved. | **Workspaces are strictly isolated boundaries**. Moving content between workspaces is handled via explicit "Copy to Workspace" or Export/Import. |
| **Global Unified Multi-Workspace Search Index** | Searching across all workspaces simultaneously. | Requires keeping multiple SQLite databases open and queried in parallel, complicating file locking and background indexing. | **Scoped Search**: Search operates within the currently active workspace. |

---

## Feature Dependencies

The following diagram maps the structural relationships and prerequisites between v1.0 baseline components and v1.1 capabilities:

```
[v1.0 Baseline: Scheme 4 JSON SSOT + SQLite Index + TipTap Core]
    │
    ├──powers──> [Theme 1: Data Portability]
    │                ├── [Page / Subtree / Workspace Exporter]
    │                │        └──requires──> [Scheme 4 Traversal & Asset Bundler]
    │                ├── [Markdown Parser & Importer]
    │                │        └──requires──> [TipTap Block Schema Mapping]
    │                └── [Zip Backup & Restore]
    │                         └──requires──> [Atomic Directory Archive & RebuildIndex()]
    │
    ├──powers──> [Theme 2: Database Advanced Views]
    │                ├── [Database Views Persistence (data/databases/*.json)]
    │                │        └──powers──> [View Tab Switcher & Filter/Sort State]
    │                │                         ├──powers──> [Kanban Board View]
    │                │                         │                └──requires──> [Select Column + dnd-kit]
    │                │                         ├──powers──> [Calendar View]
    │                │                         │                └──requires──> [Date Column + Month Grid]
    │                │                         └──powers──> [Gallery View]
    │                │                                          └──requires──> [Cover Resolution (Asset / Content)]
    │
    ├──powers──> [Theme 3: Advanced Editor Blocks]
    │                ├── [TipTap Node Extensions]
    │                │        ├── [Columns Layout Node] (CSS Grid + drag handles)
    │                │        ├── [TOC Node] (Heading AST scan + viewport spy)
    │                │        ├── [Math Node] (KaTeX integration)
    │                │        ├── [Mermaid Code Node] (Mermaid runtime SVG render)
    │                │        ├── [Media Nodes (PDF/Video/Audio)] ──requires──> [Go Asset Server]
    │                │        ├── [Bookmark / Embed Node] ──requires──> [OpenGraph Scraper]
    │                │        └── [Synced Block Node] ──requires──> [MyGo Broadcast Event Bus]
    │                └── [@Mentions Extension] ──requires──> [SQLite Page Title FTS Index]
    │
    └──powers──> [Theme 4: Workspace Organization]
                     ├── [Page Templates] ──requires──> [Block Tree Deep Clone + UUID Re-gen]
                     ├── [Favorites Pinning] ──requires──> [workspace.json Metadata]
                     ├── [Recent Pages LRU] ──requires──> [Local Navigation History]
                     └── [Multi-Workspace Switching] ──requires──> [WorkspaceService Directory Re-pointing]
```

### Dependency Notes

1. **Kanban & Calendar require Typed Column Primitives**: Kanban depends on existing `fs.ColumnTypeSelect` (and Checkbox) columns; Calendar strictly depends on `fs.ColumnTypeDate`. View persistence depends on adding a `views` array to `fs.DatabaseDoc`.
2. **Media Blocks depend on the Go Local Asset Server**: Direct file path access inside WKWebView/WebView2 is restricted by browser sandbox policies. PDF, video, and audio must stream through the internal asset HTTP server (`asset_server.go`).
3. **Synced Blocks depend on the MyGo Event Bus**: When a synced block is modified on Page A, an event must notify any open instance of Page B to re-render without disk thrashing.
4. **Templates require Deep Cloning with UUID Regeneration**: Direct copying of block trees creates duplicate block IDs, which corrupts block handles and drag-and-drop state. The cloner must recursively allocate fresh UUIDs.
5. **Multi-Workspace Isolation precludes Cross-Workspace Links**: Workspaces must remain self-contained islands to guarantee that WebDAV sync does not produce broken asset or transclusion links.

---

## Competitor Feature Analysis

| Feature | Notion (Cloud SaaS) | AppFlowy / AFFiNE (Local-first / Open Source) | MyGotion v1.1 Approach |
|---------|---------------------|-----------------------------------------------|------------------------|
| **Export Scope & Formats** | Single page, subpages (paid tier only), workspace HTML/Markdown. Filenames polluted with 32-char UUID hashes. | AppFlowy exports single pages to Markdown/PDF. AFFiNE exports doc/edgeless to HTML/PNG. | **Free, unlimited export**: Single page, subtree, or full workspace. Clean filenames, relative assets, YAML frontmatter, and lossless whole-workspace Zip backup. |
| **Markdown Fidelity & Callouts** | Exports callouts as indented text or HTML `<callout>` tags. Toggles export as `<details>`. Tables as GFM. | AppFlowy maps callouts to custom JSON nodes; Markdown export flattens callouts into blockquotes. | **Standardized GFM Blockquotes (`> [!NOTE]`)** and HTML5 `<details>` for toggles, ensuring maximum interoperability with Obsidian and GitHub. |
| **Kanban Grouping & Drag Rules** | Supports grouping by Status, Select, Multi-select, Date, Person. Dragging updates property; supports column collapse. | AppFlowy Kanban groups by single Select column. AFFiNE supports board view with drag-and-drop. | **Group by Select column + "No Status" column**. Drag-and-drop updates row JSON atomically. No complex multi-select grouping in v1.1 to prevent invalid states. |
| **Calendar Undated Items & Spans** | Shows multi-day continuous span bars. Undated items accessible via right-hand drawer to drag onto dates. | AppFlowy has basic single-date calendar. AFFiNE calendar integration in progress. | **Multi-day spans (`startDate` .. `endDate`)** + bottom/side **Undated Items Drawer** for drag-to-schedule workflows. |
| **Gallery Card Covers** | Card preview source: Page cover, Page content, or Files & Media property. Card sizes: Small, Medium, Large. | AppFlowy card view supports cover images from media column. | **Card preview: Page cover, first content image, or None**. 3 card sizes (`sm`, `md`, `lg`) using CSS grid with aspect-ratio preservation. |
| **View Persistence UX** | Views saved in database model. Each view stores filter tree, sort rules, hidden columns, and layout properties. | AppFlowy stores views in database schema. AFFiNE stores views in doc state. | **Persisted in `data/databases/<id>.json`**: `views` array containing filter/sort/layout settings. Default view is first tab. |
| **Embeds & Bookmarks** | Rich OpenGraph unfurl, video player embeds, interactive iframes. Offline shows cached data. | AppFlowy has URL bookmark and basic media embeds. | **Cached OpenGraph cards**: Go backend fetches and caches metadata locally. Offline fallback to clean link badge with retry. |
| **Synced Blocks** | Global blocks transcluded by ID. Editing one updates all. Red border indicator during editing. | AppFlowy has basic block copying. AFFiNE relies on block reference links. | **Master/Ref Synced Block**: Distinct `syncId`, reactive broadcast across open tabs, red indicator ring, recursive loop guard. |
| **Multi-Column Layout** | Drag block to edge of another to create 2–5 columns. Draggable column divider lines. | AppFlowy added multi-column blocks. AFFiNE supports doc & whiteboard canvases. | **TipTap `column_list` / `column` nodes** with draggable resize dividers; responsive auto-collapse to 1 column below 768px. |
| **Page Templates** | Builtin template gallery + custom database page templates with auto-fill. | AppFlowy provides template library. | **Builtin starter templates + "Save Page as Template"**. Deep clones block tree with fresh UUID allocation. |
| **Multi-Workspace** | Switch via sidebar dropdown. Requires cloud account authentication. | AppFlowy supports local workspaces via folder selection. | **100% Local Multi-Workspace**: Instant folder switching, distinct SQLite indices, independent WebDAV sync configs. |

---

## Feature Prioritization Matrix (Milestone v1.1)

| Feature | User Value | Implementation Cost | Priority | Scope Justification |
|---------|------------|---------------------|----------|----------------------|
| **Markdown / Subtree / Workspace Export** | HIGH | MEDIUM | **P1** | Fundamental for data sovereignty and trust; unlocks migration safety. |
| **Markdown Import into TipTap Blocks** | HIGH | HIGH | **P1** | Primary onboarding funnel for users switching from Obsidian/Notion. |
| **Full-Workspace Zip Backup & Restore** | HIGH | LOW | **P1** | Disaster recovery; essential before users store production notes. |
| **Database Multi-View Persistence** | HIGH | MEDIUM | **P1** | Required foundation before implementing Kanban, Calendar, and Gallery views. |
| **Kanban Board View** | HIGH | HIGH | **P1** | Top-requested view for task and project management. |
| **Table of Contents (TOC) Block** | HIGH | LOW | **P1** | High-utility, low-cost block for long documents. |
| **Math Equations (KaTeX)** | HIGH | LOW | **P1** | Critical for technical/STEM users; mature TipTap/KaTeX packages exist. |
| **Mermaid Diagrams** | HIGH | MEDIUM | **P1** | Essential developer block; standardized syntax. |
| **Favorites Pinning & Recents List** | HIGH | LOW | **P1** | Instant navigation boost; low complexity. |
| **Gallery View** | MEDIUM | MEDIUM | **P2** | Great visual appeal for note collections and moodboards. |
| **Calendar View (with Undated Drawer)** | MEDIUM | HIGH | **P2** | Important for scheduling, but higher complexity around date edge cases. |
| **Multi-Column Layout** | MEDIUM | HIGH | **P2** | Highly desired visually, but requires careful drag-and-drop boundary tuning. |
| **Media Blocks (PDF, Video, Audio)** | MEDIUM | MEDIUM | **P2** | Broadens note types; relies on existing local asset server. |
| **Embeds & Bookmarks (OpenGraph Scraper)** | MEDIUM | MEDIUM | **P2** | Makes web links rich and aesthetic; needs clean offline fallback. |
| **Synced Blocks** | MEDIUM | HIGH | **P2** | High power-user utility; requires robust event propagation and loop prevention. |
| **@Mentions (Pages & Dates)** | MEDIUM | MEDIUM | **P2** | Greatly improves cross-linking fluidity. |
| **Page Templates (Builtin & From Page)** | MEDIUM | MEDIUM | **P2** | Productive scaffolding for repetitive workflows. |
| **Multi-Workspace Switching** | MEDIUM | MEDIUM | **P2** | Isolates work vs personal notes and separate sync endpoints. |

---

## MVP Definition for Milestone v1.1

### Launch With (v1.1 Core Release)

- [ ] **Data Portability Core**:
  - Export: Single page to Markdown (`.md` + `./assets/`), Subtree to zipped Markdown hierarchy, Whole workspace to `.zip`.
  - Import: Single `.md` and folder of `.md` files parsed to TipTap block trees.
  - Backup/Restore: Full workspace snapshot zip creation and clean restoration with index rebuild.
- [ ] **Database Advanced Views**:
  - View management: Add/rename/delete view tabs, default view, persisted filter/sort states.
  - Kanban View: Group by Select, "No Status" column, drag-and-drop card reordering and status updates.
  - Gallery View: Card grid, cover image resolution (page cover or first image), property pill toggles.
  - Calendar View: Month grid, single-date and date-range spanning bars, undated items drawer.
- [ ] **Advanced Editor Blocks**:
  - Table of Contents: Dynamic heading tree with anchor scrolling.
  - Math: Inline `$..$` and block `$$..$$` KaTeX rendering with graceful syntax error display.
  - Mermaid: Live SVG diagram rendering with code/preview toggle and theme reaction.
  - Multi-Column: 2-column and 3-column layouts with responsive collapse on narrow viewports.
  - Media & Embeds: Local PDF viewer, HTML5 video/audio blocks, and OpenGraph bookmark cards.
  - Synced Blocks: Master/reference block transclusion with local broadcast updates.
  - @Mentions: `@page` and `@date` interactive pills.
- [ ] **Workspace Organization**:
  - Favorites: Sidebar pinned section with drag reordering.
  - Recents: LRU list in Quick Switcher and navigation history.
  - Templates: 4 builtin templates + "Save current page as template".
  - Multi-Workspace: Local workspace switcher with clean directory switching.

### Add After Validation (v1.2)

- [ ] Multi-property Kanban swimlanes (horizontal Status + vertical Priority).
- [ ] Calendar Week / Multi-week views and time-of-day event slots.
- [ ] Custom CSS styling / themes per workspace.
- [ ] Database Template buttons (pre-filled new rows with default page bodies).

### Future Consideration (v2+)

- [ ] Interactive Timeline / Gantt chart view with dependency connections.
- [ ] Advanced Database Formula (`prop()`) and Rollup calculation engine.
- [ ] Bi-directional database relations (linking rows across separate databases).

---

## Sources & Evidence

- **Notion Official Documentation**:
  - [Enhanced Markdown format & syntax specifications](https://developers.notion.com/guides/data-apis/enhanced-markdown.md) (Retrieved 2026-10-17)
  - [Database views, filters, sorts & groups](https://www.notion.so/help/views-filters-and-sorts)
  - [Board view (Kanban) interactions](https://www.notion.so/help/boards)
  - [Calendar view databases & date ranges](https://www.notion.so/help/calendars)
  - [Gallery view card preview sources](https://www.notion.so/help/galleries)
  - [Synced blocks behavior & unsync rules](https://www.notion.so/help/synced-blocks)
  - [Columns, headings & dividers](https://www.notion.so/help/columns-headings-and-dividers)
- **AppFlowy Architecture & User Guide**:
  - [AppFlowy Data Model and View Engine](https://docs.appflowy.io/docs/documentation/appflowy)
  - [AppFlowy Editor Node Extensions & Callout/Grid Architecture](https://github.com/AppFlowy-IO/appflowy-editor)
- **AFFiNE Design Principles**:
  - [AFFiNE BlockSuite & Edgeless/Doc Dual Engine](https://github.com/toeverything/blocksuite)
- **CommonMark & GitHub Flavored Markdown (GFM)**:
  - GFM Task Lists, Pipe Tables, and Blockquote Alert (`> [!NOTE]`) Specifications.
- **MyGotion Codebase Analysis**:
  - `internal/storage/fs/page_store.go` & `database_store.go` (Scheme 4 JSON schema)
  - `internal/storage/service.go` (WorkspaceService transaction boundaries)
  - `src/components/editor/extensions.ts` (TipTap 2 extension registry)

---
*Feature research for: MyGotion Milestone v1.1*  
*Researched: 2026-10-17*
