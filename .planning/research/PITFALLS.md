# Pitfalls Research: v1.1 Capabilities Milestone

**Domain:** Local-first Notion Clone (`egoist/mygo`, TipTap 3.32, React 19, Scheme 4 JSON SSOT + SQLite projection index, WebDAV 3-way reconciliation)
**Researched:** 2026-10-17
**Confidence:** HIGH

---

## Critical Pitfalls

### Pitfall 1: Markdown / HTML Import & Export Fidelity Loss & Asset Reference Breakage

**What goes wrong:**
- **Block Hierarchy Flattening:** Exporting complex nested TipTap blocks (toggles, callouts with nested bullet lists, multi-column layouts, database embeds) to standard CommonMark or HTML strips container hierarchy or creates lossy, irreversible structural approximations.
- **Asset Path Invalidation:** Exported Markdown documents contain hardcoded internal asset URLs (e.g. `http://localhost:port/assets/uuid.png` or `assets/uuid.png`). When exported outside the workspace directory or viewed in third-party Markdown readers (Obsidian, VS Code, Typora), images break. Conversely, importing Markdown files referencing relative external images or online URLs causes broken links when offline, or bloats the workspace if remote images are not downloaded.
- **ID Collisions & Parent Orphanage on Import:** Importing Markdown files with frontmatter IDs or importing a folder hierarchy can collide with existing page UUIDs, or construct circular parent-child relationships, corrupting the page tree.

**Why it happens:**
Markdown was designed for flat prose documentation, not arbitrary multi-dimensional block structures with component-level metadata. Developers often treat Markdown export as a simple string concatenation and import as standard `marked`/`remark` parsing without mapping custom Node specs (`callout`, `toggle`, `codeBlock`, `pageLink`).

**How to avoid:**
1. **Deterministic Bi-directional AST Mapping:** Create a dedicated conversion layer between TipTap JSON Schema and GitHub Flavored Markdown (GFM). Use GFM Callout syntax (`> [!NOTE]`), HTML comment block markers (`<!-- block-type: toggle id:... -->`), or explicit frontmatter for lossless or graceful degradation.
2. **Asset Packaging in Export:** When exporting a single page or page tree, export as a bundle (folder containing `page.md` and a co-located `./assets/` directory with rewrote relative paths), or an embedded self-contained HTML file (with inline base64/object URLs for small exports).
3. **Sanitized ID Minting on Import:** Always generate fresh UUID v4 identifiers for all imported pages and nested blocks upon import. Store original IDs in temporary import mapping tables solely to resolve cross-document `[[page links]]`.

**Warning signs:**
- Exporting a page with a callout and re-importing it results in a plain blockquote without icon or formatting.
- Broken image icons when opening exported markdown files in standard markdown editors.
- Infinite loops in `getPageTree()` due to cyclic parent links after importing a folder tree.

**Phase to address:**
Phase: Data Portability & Backup (Theme 1).

---

### Pitfall 2: Whole-Workspace Zip Path Traversal & Unbounded Resource Exhaustion on Go Main Thread

**What goes wrong:**
- **Zip Slip (Arbitrary File Overwrite):** Malicious or malformed backup zip archives containing relative paths like `../../../../etc/cron.d/malicious` or `..\..\Windows\System32\calc.exe` escape the target workspace folder during decompression, potentially overwriting host system files.
- **Main Thread / Webview Event Loop Freezing:** Exporting or restoring a 500MB workspace with thousands of pages and binary assets inside a synchronous Go RPC handler freezes the `egoist/mygo` native webview message loop, triggering OS "Application Not Responding" (ANR) dialogs.
- **Partial Restore Inconsistency:** A restore fails halfway through (e.g., disk full, permission error), leaving half the files restored, the old `sync_meta.json` corrupted, and the SQLite projection out of sync with disk.

**Why it happens:**
The Go standard `archive/zip` library does not sanitize file header names by default (`f.Name` can contain relative path traversal sequences). Decompressing and re-indexing thousands of files on the main thread blocks the Webview IPC pipe.

**How to avoid:**
1. **Strict Zip Path Sanitization:** For every file entry in `zip.Reader`, enforce `filepath.Clean()`, reject any entry containing `..`, ensure the target path has `filepath.HasPrefix(targetPath, filepath.Clean(destDir) + string(filepath.Separator))`, and ignore absolute paths.
2. **Staged Atomic Extraction:** Never extract directly into `data/pages`, `data/databases`, or `data/assets`. Extract into a temporary directory (`<workspace>/.restore-staging-<uuid>`), validate schema integrity of JSON docs, then atomically swap directories or copy under a workspace lock, followed by a full `rebuildIndex()`.
3. **Background Worker with Progress Events:** Run zip operations in a separate Go goroutine. Send progress events over `mygo` event bus (`events.restoreProgress.emit({ current, total, stage })`) so the frontend displays a responsive progress bar.

**Warning signs:**
- `mygo` desktop window beachballs/hangs during backup export of workspaces > 100MB.
- Extracted files appear outside the intended `data/` root directory.
- Crashes during restore leave the workspace empty or corrupt.

**Phase to address:**
Phase: Data Portability & Backup (Theme 1).

---

### Pitfall 3: Database View State Stored Inside Synced Document (Sync Churn & False Conflict Storms)

**What goes wrong:**
- Saving ephemeral view states—such as current active tab (Table vs Kanban vs Calendar), temporary search queries, expanded/collapsed Kanban column groups, or column sorting—into the shared `database.json` file triggers a file write on every mouse click.
- When multiple devices have the database open, switching tabs on Device A triggers a WebDAV sync write. Device B pulls the change, causing Device B's UI to unexpectedly switch views or re-sort while the user is editing.
- Two devices viewing different tabs simultaneously produce `<database-id>.conflict-<device>.json` files and conflict toasts.

**Why it happens:**
Conflating "Database Schema & Saved View Definitions" (shared business logic) with "Ephemeral UI Workspace State" (local device presentation). Storing everything in `data/databases/<id>.json` seems convenient because it travels with the file.

**How to avoid:**
1. **Two-Tier State Separation:**
   - **Shared/Synced in `data/databases/<id>.json`:** Canonical saved view configurations (e.g. View ID, name, layout type `kanban|calendar|table|gallery`, saved filter criteria, saved sort rules, visible column lists).
   - **Local-Only in `localStorage` or `data/ui_state.json` (git/sync ignored):** Active selected view ID per database, column widths, collapsed group states, temporary view search filters.
2. **Debounced View Mutation:** Only persist saved view definitions when explicitly modified via view configuration menus ("Save changes to view"), not on passive UI navigation.

**Warning signs:**
- `sync_meta.json` shows `databases/<id>.json` uploading every few seconds simply from clicking between tabs.
- Unexplained conflict files generated for databases where no data rows were modified.

**Phase to address:**
Phase: Database Advanced Views (Theme 2).

---

### Pitfall 4: Orphaned Filters/Sorts on Deleted Columns & Options

**What goes wrong:**
- A user configures a Kanban view grouped by Select column "Status" (options: "Todo", "In Progress", "Done"). Later, in Table view, another user (or the same user) deletes the "Status" column or deletes the "In Progress" option.
- Opening the Kanban view throws unhandled runtime errors in React (`TypeError: Cannot read properties of undefined (reading 'color')`), or crashes TanStack Table sorting algorithms with `NaN`/`undefined` comparisons, leading to a blank screen ("White Screen of Death").
- In SQLite projection queries, queries fail or return empty rows because filter criteria reference non-existent column IDs.

**Why it happens:**
Database views maintain references to column IDs and option IDs as string identifiers. When schema mutations occur, views are not cascades-cleaned, or views lack defensive fallbacks for missing columns/options.

**How to avoid:**
1. **Cascading Schema Cleanup in Go Service:** When deleting a column in `DeleteColumn(databaseID, columnID)`, iterate over all saved views in the database doc and remove any filter, sort, or grouping rule referencing `columnID`.
2. **Defensive View Normalization in Frontend:** In `KanbanView`, `CalendarView`, and `GalleryView`, run a view sanitizer before rendering. If `view.groupByColumnId` does not exist in `database.columns`, fall back gracefully to the first valid Select column or display an inline prompt: *"Group column was deleted. Please select a new group column."*
3. **Uncategorized / No-Option Grouping:** Always render a fallback "No Status / Uncategorized" column in Kanban for cards whose option ID was removed or is null.

**Warning signs:**
- Console errors like `Cannot read property 'name' of undefined` when switching to Kanban after modifying columns.
- Kanban cards vanish when an option is renamed or deleted.

**Phase to address:**
Phase: Database Advanced Views (Theme 2).

---

### Pitfall 5: Calendar Timezone Drift & Date-Only ISO Misinterpretation

**What goes wrong:**
- A user assigns a deadline of `2026-10-25` to a task in Tokyo (`UTC+9`). When opening the Calendar view in London (`UTC+0`) or New York (`UTC-5`), the date renders as `2026-10-24`.
- Date-only properties formatted as `2026-10-25` are parsed by JavaScript's `new Date("2026-10-25")`, which standard ECMAScript specifies as UTC midnight (`2026-10-25T00:00:00.000Z`). In timezones west of Greenwich, `date.getDate()` returns the previous day.
- Editing a date on the calendar shifts the saved date forward or backward by one day each time it is saved across different devices.

**Why it happens:**
JavaScript's `Date` object conflates "Wall Clock / Date-only" concepts with "Instant in Time (Timestamp)". Storing pure dates without explicit formatting conventions causes timezone offset conversions during parsing.

**How to avoid:**
1. **Strict Date Format Contract:**
   - Pure Date columns MUST be stored strictly as date-only ISO strings: `YYYY-MM-DD` (e.g. `2026-10-25`), never as millisecond timestamps or UTC zero-hour timestamps.
   - Date + Time columns (if added) MUST store explicit ISO 8601 with offset: `YYYY-MM-DDTHH:mm:ssZ`.
2. **Timezone-Agnostic Parsing in Calendar View:** Never parse date-only strings with `new Date(str)` directly. Use split parsing (`const [year, month, day] = str.split('-').map(Number)`) or a lightweight utility (such as `date-fns` with `parseISO`) and format using local components (`getYear()`, `getMonth()`, `getDate()`).

**Warning signs:**
- Tasks jumping between adjacent days when viewing the calendar in different time zones or after daylight saving adjustments.
- Date cells showing one day behind what was chosen in the date picker.

**Phase to address:**
Phase: Database Advanced Views (Theme 2).

---

### Pitfall 6: Kanban Drag-and-Drop Ordering Instability Across Sync

**What goes wrong:**
- Two devices drag cards in the same Kanban column. If cards use array index positions (0, 1, 2, 3...) or consecutive integer ranks, moving a card from position 10 to position 1 requires rewriting and syncing the sort order of all 9 intervening cards in the database.
- This massive mutation creates huge diffs, causes sync conflicts on multiple cards, and if two devices reorder cards concurrently, cards interleave erratically or jump positions.

**Why it happens:**
Using dense integer ranks or relying on `DatabaseDoc.RowIDs` array sequence. In a multi-device local-first sync architecture, dense ordering requires $O(N)$ writes per reorder.

**How to avoid:**
1. **Fractional Indexing / Midpoint Float Ranks:** Maintain the existing `sortOrder: float64` pattern used in `DatabaseRow`. Moving a card between items with sort orders $A$ and $B$ assigns the moved card `(A + B) / 2.0`. Only the moved card's file is modified and synced ($O(1)$ write).
2. **Re-indexing on Collision:** If precision runs out (difference $< 1e-9$), trigger a local re-spacing of the column's cards (spaced out by 1000.0) during an idle period.
3. **Deterministic Tie-Breaking:** If two devices assign identical sort orders to different cards during offline edits, sort by `(sortOrder ASC, updatedAt DESC, id ASC)` deterministically in both frontend and SQLite projection.

**Warning signs:**
- Moving one card in Kanban touches 20 different row JSON files in `data/pages/`.
- Cards randomly swapping places after a WebDAV pull.

**Phase to address:**
Phase: Database Advanced Views (Theme 2).

---

### Pitfall 7: TipTap Schema Incompatibility & Node Crashes Across Client Versions

**What goes wrong:**
- Device A updates to v1.1 and adds new block types (`syncedBlock`, `columnLayout`, `mermaidBlock`, `mathBlock`). Device B is still running v1.0.
- When Device B pulls the page via WebDAV and opens it in TipTap, TipTap encounters unknown node types in the document JSON. By default, ProseMirror throws a syntax/schema error (`Unknown node type: columnLayout`), refusing to open the document, or completely strips the unrecognized nodes from the document upon auto-save, permanently destroying content on Device A.

**Why it happens:**
ProseMirror schemas are closed, strict validation systems. Any node type present in document JSON that is not registered in the schema causes deserialization failure unless fallback handlers are configured.

**How to avoid:**
1. **Unknown Node Fallback Extension:** Register an `UnknownBlockNode` extension in TipTap. Any block whose type is not recognized by the current editor version is parsed into an `unknownBlock` node preserving the raw JSON attributes and children, rendered as a read-only card: *"Unsupported block type: [type]. Please update MyGotion to edit."*
2. **Non-destructive Serialization:** Ensure `unknownBlock` re-serializes back to disk with its original `type`, `attrs`, and `content` intact so older clients never wipe newer features.
3. **Document Schema Versioning:** Include a `schemaVersion: number` in `PageDoc`. If `schemaVersion > CURRENT_VERSION`, display a non-destructive warning banner offering read-only mode.

**Warning signs:**
- Editor displays a blank page with console error: `RangeError: Unknown node type: 'columnLayout'`.
- Advanced blocks created on one computer vanish after opening the document on another computer.

**Phase to address:**
Phase: Advanced Editor Blocks (Theme 3).

---

### Pitfall 8: KaTeX & Mermaid Bundle Bloat & XSS Execution via Raw HTML/SVG Injection

**What goes wrong:**
- **Bundle Bloat:** Importing full `mermaid` (~3MB minified) and `katex` (~300KB JS + fonts) into the main editor bundle triples initial app load time, causing visible stutter on app launch in native webview.
- **Stored XSS via SVG Injection:** Mermaid diagrams compile text diagrams into SVG DOM elements. If user-generated diagram syntax or synced markdown content injects malicious JavaScript via `<svg onload=...>`, `<script>`, or SVG `<a>` tags with `javascript:` URIs, malicious code executes within the Webview context. In an `egoist/mygo` app with RPC bindings, this could allow arbitrary local file reads.
- **KaTeX Crash on Malformed Formula:** Invalid LaTeX syntax (`\frac{1}{`) throws unhandled exceptions during typing, unmounting the entire editor component.

**Why it happens:**
Mermaid produces rich SVGs that can contain embedded HTML and hyperlinks. Dynamic mathematical rendering runs synchronously during document edits.

**How to avoid:**
1. **Dynamic Code Splitting (`React.lazy` / Dynamic Imports):** Never bundle Mermaid and KaTeX into `extensions.ts` or the initial page bundle. Dynamically import them only when a document actually contains a `mermaid` or `math` block.
2. **Strict SVG Sanitization with DOMPurify:** Run all SVG outputs from `mermaid.render()` through `DOMPurify.sanitize(svg, { USE_PROFILES: { svg: true, svgFilters: true } })` with scripts and external protocols disabled before mounting to the DOM.
3. **Safe Rendering Fallbacks:** Wrap KaTeX rendering in `try...catch` and configure KaTeX with `throwOnError: false`. For malformed LaTeX, render the raw formula string in a subtle error styling rather than throwing.

**Warning signs:**
- Initial app bundle exceeds 5MB and takes > 1.5s to mount.
- Typing `\badmacro` in an equation crashes the editor window.
- SVG output contains `<script>` or event handlers.

**Phase to address:**
Phase: Advanced Editor Blocks (Theme 3).

---

### Pitfall 9: Synced Blocks Infinite Cycles & Cascading Update Loops

**What goes wrong:**
- A user creates a Synced Block (Block A) and embeds it inside Page 1 and Page 2. If the user then embeds Synced Block B inside Synced Block A, and Synced Block A inside Synced Block B (or embeds Synced Block A inside itself), the editor enters an infinite recursive render loop, crashing the browser tab with `Maximum call stack size exceeded`.
- When editing Synced Block A on Page 1, an auto-save triggers an update. If the sync listener on Page 2 immediately broadcasts another update, an infinite reactive cycle ensues.

**Why it happens:**
Synced blocks are pointers to a canonical shared block tree. Without cycle detection in the tree traversal and strict provenance tracking in the event system, self-referential graphs deadlock the renderer and sync engine.

**How to avoid:**
1. **Canonical Storage as Independent Documents:** Store synced block content in dedicated files under `data/synced_blocks/<id>.json` or as special headless `PageDoc` records (`isSyncedBlock: true`). Pages only store an embed pointer: `{ type: 'syncedBlockRef', attrs: { blockId: 'xyz' } }`.
2. **Cycle Detection on Mount:** When rendering a `syncedBlockRef`, pass down an `ancestorBlockIds: Set<string>` via React Context or TipTap node view props. If `ancestorBlockIds.has(currentBlockId)`, render a warning card: *"Recursive synced block detected"* and halt further child recursion.
3. **Save Provenance Guard:** When saving a synced block edit, update only the target block file; never mutate referring pages. Referring pages re-render via TanStack Query invalidation (`queryKey: ['syncedBlock', id]`).

**Warning signs:**
- Browser tab CPU jumps to 100% and crashes with call stack overflow when pasting a synced block.
- Infinite loop of `PageUpdated` events broadcast in the Go console.

**Phase to address:**
Phase: Advanced Editor Blocks (Theme 3).

---

### Pitfall 10: Multi-Workspace Switching Inconsistencies & Path Desynchronization

**What goes wrong:**
- The user switches from "Workspace A" (Personal) to "Workspace B" (Work). If background sync routines, asset file servers, or SQLite index connections hold open handles to Workspace A's directory:
  - Background WebDAV sync for Workspace A continues running in the background, but writes files into Workspace B's active folder, corrupting both workspaces.
  - SQLite projection database locks or queries execute against the wrong workspace file.
  - Assets for Workspace B fail to load because the Go local asset HTTP server is still rooted at Workspace A's `data/assets` folder.

**Why it happens:**
Global singletons and long-lived background goroutines. If `WorkspaceService`, `SyncEngine`, and `AssetServer` are not cleanly torn down, flushed, and recreated upon workspace transition, shared state leaks across workspaces.

**How to avoid:**
1. **Atomic Workspace Teardown & Lifecycle Controller:**
   - Implement `WorkspaceManager.SwitchWorkspace(newPath string)` in Go that:
     1. Suspends active auto-save timers and cancels the active `SyncEngine` context (`engine.Close()`).
     2. Flushes and closes the SQLite index database connection.
     3. Swaps the `baseDir` of the `PageStore`, `DatabaseStore`, `AssetStore`, and re-roots the `AssetServer`.
     4. Opens or initializes the new workspace's SQLite database.
     5. Starts a new `SyncEngine` instance rooted at the new workspace.
2. **Frontend Cache Flush:** Upon workspace switch, call `queryClient.clear()` to invalidate all React Query caches, reset navigation history, and redirect to the default root page.

**Warning signs:**
- Pages from Workspace A appear in the sidebar or search results of Workspace B.
- `sqlite_index.go` returns `SQLITE_BUSY` or table schema mismatch errors immediately after switching workspaces.
- Assets from Workspace A show up in Workspace B.

**Phase to address:**
Phase: Organization & Workspaces (Theme 4).

---

### Pitfall 11: Recent & Favorite Pages Sync Churn (High-Frequency Metadata Writes)

**What goes wrong:**
- Every time the user navigates between pages, the application updates `lastViewedAt` or appends to a `recentPages` list.
- If this recent/favorite list is stored inside `data/pages/<id>.json` or a synced `workspace_settings.json` file, every page navigation triggers a file modification on disk.
- This causes:
  1. WebDAV sync triggers every 3 seconds (debounced) continuously while browsing.
  2. Remote sync pulls and conflict files generated simply by reading notes on two devices.
  3. SSD write amplification and unnecessary disk I/O.

**Why it happens:**
Confusing navigation history (ephemeral local activity) with core document state (synced data model).

**How to avoid:**
1. **Local-Only SQLite Table for Recents:** Keep `recent_views` in a dedicated, local-only SQLite table (`cache.db: CREATE TABLE recent_pages (page_id TEXT PRIMARY KEY, viewed_at INTEGER)`). Since `cache.db` is never synced over WebDAV, navigation never triggers sync churn.
2. **Explicit Favorite Toggles:** Favorites represent an explicit user bookmark. Store `isFavorite: boolean` in the page's metadata or in a local-first synced `favorites.json` only updated upon an intentional user star/unstar action (not on page visit).

**Warning signs:**
- `sync_hook.go` logs trigger notifications every time a user clicks a page in the sidebar.
- Sync status badge stays constantly in "Syncing..." state during passive reading.

**Phase to address:**
Phase: Organization & Workspaces (Theme 4).

---

### Pitfall 12: Template Instantiation Re-using Identifiers & Leaking Asset Links

**What goes wrong:**
- A user creates a "Meeting Notes" template containing checkboxes, callouts, and an embedded template image.
- When instantiating a new page from this template:
  - If the template instantiation performs a shallow copy of the JSON blocks, internal block IDs and child node identifiers are duplicated across pages. If any sub-feature relies on unique block IDs (e.g. block anchors, comments, TOC), modifying the new page corrupts the template or original page.
  - If database templates include row templates, the rows can share duplicate `rowId`s.
  - If the template is exported and imported into another workspace, asset links pointing to external or deleted asset paths fail silently.

**Why it happens:**
Using `structuredClone()` or naive JSON serialization of template docs without an ID-regeneration recursion pass.

**How to avoid:**
1. **Deep Clone with Recursive UUID Regeneration:** When instantiating a page or database from a template, traverse the TipTap block tree and property schema, generating fresh UUIDs for every node, row, and select option ID.
2. **Explicit Template Storage:** Store templates in a dedicated `templates/` directory or mark `isTemplate: true` in `PageDoc`, excluding them from search indexing and standard page tree navigation.

**Warning signs:**
- Editing a newly created page from a template mutates the template definition.
- Multiple rows in a database share the exact same ID.

**Phase to address:**
Phase: Organization & Workspaces (Theme 4).

---

## Technical Debt Patterns

Shortcuts that seem reasonable but create long-term problems.

| Shortcut | Immediate Benefit | Long-term Cost | When Acceptable | Correct Alternative |
|:---|:---|:---|:---|:---|
| Storing view filter/sort state in `DatabaseDoc` root JSON | Quick to implement; view persists immediately without extra state models | High-frequency sync churn; multi-device view jumping; false merge conflicts | Never | Split saved views into canonical definitions in `DatabaseDoc` and active view selection in local device storage |
| Relying on `Date.parse()` for Calendar view dates | Native JS date parsing with zero dependencies | 1-day shifts across timezones and UTC daylight saving boundaries | Never | Parse date-only properties strictly as `YYYY-MM-DD` strings without timezone conversion |
| Bundling KaTeX and Mermaid statically in the main bundle | Simple imports; no asynchronous loader or suspense boundary logic | App bundle size explodes by 4MB; slow cold start in native desktop webview | Only in quick throwaway prototyping | Lazy load via `React.lazy()` / dynamic `import()` on block mount |
| Decompressing restore zip files directly over active `data/` folder | Simple extraction code without temp directory management | Corrupted workspace if extraction fails halfway; zero rollback capability | Never | Extract into staging directory, validate schema, atomic swap under lock |
| Storing recent page visits in synced `workspace.json` | Easy to sync recents across devices | Constant sync trigger on every page click; sync loop between devices | Never | Store recents in local SQLite `cache.db` only; never sync navigation timestamps |
| Using raw integer positions (0, 1, 2) for Kanban cards | Simple array index sorting | $O(N)$ row file updates when dragging one card; massive WebDAV sync conflict storms | Never | Fractional floating-point indexing (`(A + B) / 2.0`) with deterministic tie-breakers |

---

## Integration Gotchas

Common mistakes when connecting editor extensions and external libraries.

| Integration | Common Mistake | Correct Approach |
|:---|:---|:---|
| **TipTap & Custom Node Views** (Callouts, Synced Blocks, Columns) | Mutating node attributes directly in React state rather than dispatching ProseMirror transactions (`editor.commands.updateAttributes`) | Always update block attributes via ProseMirror commands so undo/redo history, collaborative diffs, and change events remain synchronized. |
| **Mermaid Diagram Rendering** | Directly inserting Mermaid SVG output into innerHTML without sanitization | Sanitize SVG with `DOMPurify` allowing only safe SVG tags and attributes, blocking `<script>` and `javascript:` URLs. |
| **KaTeX Math Rendering** | Calling `katex.renderToString` without `throwOnError: false` | Set `throwOnError: false` and wrap inside a React Error Boundary to prevent malformed LaTeX from crashing the editor. |
| **TipTap Table of Contents (TOC)** | Generating anchor hashes from editable heading text (e.g. `#my-heading-1`) which drift when text changes | Assign a permanent, immutable `data-toc-id` (UUID) to heading nodes upon creation and link TOC items to that ID. |
| **External WebDAV Cloud Providers** | Sending rapid PUT requests during zip restore or bulk import | Batch bulk operations locally first, pause sync during import, and commit a single reconciled sync pass once import finishes. |

---

## Performance Traps

Patterns that work at small scale but fail as usage grows.

| Trap | Symptoms | Prevention | When It Breaks |
|:---|:---|:---|:---|
| **Synchronous Zip Compression in Go RPC** | Desktop window freezes; OS displays "App Not Responding"; IPC timeouts | Run zip export/import in background goroutine with streaming chunks and progress events | Workspaces $> 50\text{ MB}$ or $> 500$ asset files |
| **Full Page Tree Markdown Export in Memory** | Memory spikes to $> 1\text{ GB}$; webview crashes with out-of-memory | Stream exported markdown files directly to disk / zip writer file-by-file | Workspaces $> 1{,}000$ pages |
| **Un-virtualized Kanban Board Columns** | Significant scroll lag and dropped frames when dragging cards | Virtualize Kanban column card lists using `@tanstack/react-virtual` or windowing | Databases with $> 200$ rows or large card contents |
| **Re-rendering all Database Views on Row Edit** | Typing in a table cell or Kanban card causes 100ms keypress latency | Memoize individual card and cell components; isolate row query invalidations | Databases with $> 500$ rows |
| **Full Index Rebuild on Every Sync Pass** | Disk thrashing; high CPU usage; UI query freezes every 60 seconds | Perform incremental index updates for only changed files identified by `sync_meta.json` | Workspaces $> 2{,}000$ documents |

---

## Security Mistakes

Domain-specific security issues beyond general web security.

| Mistake | Risk | Prevention |
|:---|:---|:---|
| **Zip Path Traversal ("Zip Slip") on Restore** | Remote code execution or arbitrary file overwrite on host filesystem | Verify that `filepath.Clean(target)` starts with `filepath.Clean(destDir) + os.PathSeparator`; reject entries with `..`. |
| **Unsanitized Mermaid SVG Injection** | XSS executing in desktop webview context with access to Go IPC bindings | Sanitize Mermaid output with DOMPurify; configure `mermaid.initialize({ securityLevel: 'strict' })`. |
| **Local Asset Server Directory Traversal** | Unauthorized reading of sensitive user files outside `data/assets` | Validate that requested asset paths in Go HTTP handler strictly match `^[a-fA-F0-9\-]+\.[a-z0-9]+$` and reside inside `data/assets`. |
| **Personal Data Leakage in @Mentions / Backlinks** | Leaking sensitive user paths or system usernames into exported or synced notes | Ensure user mentions use application-internal user or page IDs, never OS-level usernames or absolute filesystem paths. |

---

## UX Pitfalls

Common user experience mistakes in this domain.

| Pitfall | User Impact | Better Approach |
|:---|:---|:---|
| **Silent Content Stripping on Paste** | User pastes rich content or nested tables from external web pages, and TipTap silently discards it without notice | Implement a paste rule or toast notification indicating which unsupported elements were converted to plain text. |
| **Destructive Import Overwrite** | Importing a Markdown folder silently replaces existing pages with matching titles | Offer an import resolution modal: "Create duplicates", "Merge", or "Cancel"; default to creating non-destructive copies. |
| **TOC Anchor Jumping During Typing** | As headings are edited, TOC links jump or break scroll position | Decouple TOC view updates from active heading typing with debouncing (300ms). |
| **Flickering Kanban Board on External Sync** | Remote changes cause cards to snap back or re-animate while the user is dragging | Suppress real-time layout updates while a drag interaction is active; apply pending changes upon drag release. |
| **Hidden Corrupted Pages in Multiple Views** | A row with malformed JSON causes the entire Kanban or Calendar board to crash | Wrap each card and cell in a React Error Boundary that displays a fallback badge (*"Failed to render row"*). |

---

## "Looks Done But Isn't" Checklist

Things that appear complete in simple happy-path demos but fail in real-world usage.

- [ ] **Markdown Export:** Often missing nested callouts, toggles, or task list statuses — verify round-trip export and re-import preserves block structure.
- [ ] **Markdown Import:** Often breaks relative image paths — verify importing markdown with local `./images/pic.png` correctly imports the image into `data/assets/` and updates the block reference.
- [ ] **Zip Restore:** Often leaves old deleted files intact — verify that restoring a backup cleanly replaces the active workspace and triggers a full SQLite index rebuild.
- [ ] **Kanban View:** Often crashes when a row's select option is deleted — verify deleting an option moves affected cards to an "Unassigned / No Value" column without runtime exceptions.
- [ ] **Calendar View:** Often displays dates one day off in different timezones — verify a date created in UTC+8 displays on the identical calendar day in UTC-5.
- [ ] **Synced Blocks:** Often trigger infinite render loops when nested — verify cycle detection stops self-referencing blocks.
- [ ] **KaTeX Formulas:** Often crash the page on syntax errors — verify typing invalid LaTeX like `\frac{1}{` displays an inline error indicator without crashing the editor.
- [ ] **Workspace Switch:** Often leaves old workspace sync engine running — verify switching workspaces cancels previous sync goroutines and connects to the new directory cleanly.
- [ ] **Recent Pages:** Often trigger WebDAV sync on every page click — verify navigating pages does not touch `sync_meta.json` or create remote sync requests.

---

## Recovery Strategies

When pitfalls occur despite prevention, how to recover cleanly.

| Pitfall | Recovery Cost | Recovery Steps |
|:---|:---|:---|
| **Zip Traversal or Incomplete Restore** | HIGH | Stop file operations immediately; restore from the pre-restore backup created in staging; trigger index rebuild. |
| **Database View Crash from Missing Column** | LOW | Reset view configuration to default Table view; prune invalid column IDs from `database.json`; reload view. |
| **Kanban Rank Precision Exhaustion** | LOW | Run Go-side re-indexing routine to re-space all row `sortOrder` floats evenly (1000, 2000, 3000...). |
| **TipTap Unknown Node Schema Crash** | MEDIUM | Fallback to `UnknownBlockNode` renderer; if file is damaged, restore page from `data/pages/<id>.conflict-*.json` or `.sync-trash`. |
| **Synced Block Infinite Loop** | MEDIUM | Open page in safe mode (disabling dynamic block expansion); delete or un-sync the cyclical block reference. |
| **Multi-Workspace Path Desynchronization** | HIGH | Close app; restart workspace manager; verify SQLite file handles; run `WorkspaceService.RebuildIndex()` on both workspaces. |

---

## Pitfall-to-Phase Mapping

How roadmap phases must address these pitfalls.

| Pitfall | Prevention Phase | Verification Strategy |
|:---|:---|:---|
| **Import/Export Fidelity & Broken Asset Paths** | Phase: Data Portability & Backup | Automated round-trip test: Export page tree to Markdown/HTML, re-import into clean workspace, verify block tree and asset checksums match. |
| **Zip Slip & Main Thread Freezing** | Phase: Data Portability & Backup | Security unit test with malicious zip containing `../` paths; benchmark test restoring 500MB zip in background goroutine with progress callbacks. |
| **Database View Sync Churn & False Conflicts** | Phase: Database Advanced Views | Multi-client sync test: Switch views and change temporary sorts on Client A; verify zero WebDAV network traffic and no conflict files on Client B. |
| **Orphaned Filters/Sorts on Column Deletion** | Phase: Database Advanced Views | Test deleting a grouped select column in Table view; verify Kanban view gracefully degrades to default grouping without React crashes. |
| **Calendar Timezone 1-Day Drift** | Phase: Database Advanced Views | Unit test verifying ISO date string `2026-10-25` renders on October 25 across simulated timezones (UTC+9, UTC, UTC-8). |
| **Kanban Ordering Instability & Dense Rewrites** | Phase: Database Advanced Views | Test dragging a card between two existing cards; assert that only the single moved card's file is modified on disk. |
| **TipTap Unknown Node Crashes Across Versions** | Phase: Advanced Editor Blocks | Deserialization test feeding v1.1 block JSON into v1.0 schema; verify unknown block fallback renders read-only banner without data loss. |
| **KaTeX / Mermaid Bundle Bloat & XSS** | Phase: Advanced Editor Blocks | Bundle analyzer check verifying lazy loading; security test passing `<script>` inside Mermaid code and asserting DOMPurify sanitizes output. |
| **Synced Blocks Recursion Loop** | Phase: Advanced Editor Blocks | Unit test embedding Synced Block A inside Block B and B inside A; verify cycle detection intercepts loop and renders warning card. |
| **Multi-Workspace Desynchronization & Leaks** | Phase: Organization & Workspaces | Test switching between Workspace A and B under active sync; verify file writes and SQLite queries strictly isolate to target directory. |
| **Recent & Favorite Navigation Sync Churn** | Phase: Organization & Workspaces | Monitor file modification events while clicking through 20 pages; assert zero changes in `data/pages/` and `sync_meta.json`. |
| **Template Deep Copy Identifier Collision** | Phase: Organization & Workspaces | Instantiate page from template; assert all block UUIDs, row IDs, and option IDs are distinct from the template source. |

---

## Sources

- **TipTap / ProseMirror Schema Specification:** [ProseMirror Guide on Schemas & Data Integrity](https://prosemirror.net/docs/guide/#schema) — Strict document model rules, node validation, and migration fallbacks.
- **Snyk Zip Slip Vulnerability Research:** [Snyk Zip Slip Directory Traversal](https://snyk.io/research/zip-slip-vulnerability) — Path sanitization requirements when decompressing untrusted zip archives in Go.
- **Mermaid Security Advisories:** [Mermaid Security Considerations](https://mermaid.js.org/config/schema-docs/config.html) — SVG XSS sanitization and `securityLevel: 'strict'` configuration.
- **ECMAScript Date Specification:** [MDN Date.parse() timezone quirks](https://developer.mozilla.org/en-US/docs/Web/JavaScript/Reference/Global_Objects/Date/parse) — ISO date-only format vs. local timezone conversion caveats.
- **MyGotion Codebase & Sync Engine:** `internal/sync/doc.go`, `internal/sync/engine.go`, `internal/storage/fs/page_store.go`, `internal/storage/fs/database_store.go`.

---
*Pitfalls research for: Local-first Block Editor & WebDAV Sync Application (v1.1 Capabilities)*  
*Researched: 2026-10-17*