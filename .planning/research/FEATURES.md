# Feature Research

**Domain:** Local-First Block-Based Document & Database Workspace (Notion Alternative)  
**Researched:** 2026-10-15  
**Confidence:** HIGH

---

## Feature Landscape

### Table Stakes (Users Expect These)

Features users assume exist in any modern Notion-like productivity environment. Missing any of these means the product feels incomplete or broken for daily note-taking and knowledge management.

| Feature | Why Expected | Complexity | Notes |
|---------|--------------|------------|-------|
| **Core Block Tree Architecture** | Notion popularized content as independent, modular blocks rather than a monolithic HTML/Markdown string. Users expect Paragraph, Headings (H1, H2, H3), Todo Checkbox, Bulleted List, Numbered List, Code Block, Quote Block, Divider, Callout Block, and Image Block. | HIGH | Core editor data structure. Must represent documents as an ordered tree of typed blocks with unique IDs (`id`, `type`, `properties`, `content`, `children`). |
| **Inline Rich Text Formatting** | Standard WYSIWYG formatting without breaking block context: Bold (`**`), Italic (`*`), Strikethrough (`~~`), Inline Code (`` ` ``), Hyperlinks (`[text](url)`), and Text/Background Color highlights. | MEDIUM | Handled via editor inline mark schema (e.g. TipTap / Slate / Lexical marks) serializing into structured JSON rich text spans. |
| **Slash Command Menu (`/`)** | Fast keyboard-driven block insertion without touching the mouse is the signature Notion interaction pattern. | MEDIUM | Triggered on typing `/` at block start or empty position. Floating popover with instant fuzzy search, keyboard up/down navigation, Enter to insert, and Escape to dismiss. |
| **Block Hover Handle & Drag Reorder** | Visual cues indicating blocks are modular units. Users expect a 6-dot handle (`:::`) on block hover to drag-and-drop reorder blocks vertically or nest them. | MEDIUM | Left-gutter handle. Click opens block context menu (Delete, Duplicate, Turn Into, Copy Link). Drag initiates vertical reordering. |
| **Workspace Nested Page Tree** | Personal knowledge management requires hierarchical organization. Users expect an expandable sidebar tree with infinite page nesting, inline renaming, sub-page creation, and deletion. | MEDIUM | Sidebar page navigation tree. Each page is a node that can hold sub-pages. Persisted in workspace metadata and synchronized. |
| **V1 Database Table View** | Notion's breakthrough was combining documents with structured relational databases. Users expect at least a clean tabular view (inline within a page or fullpage). | HIGH | Table view rendering rows (records/pages) and typed columns (properties). Must support inline cell editing, adding new rows, and resizing column widths. |
| **Core Property Types (Table Columns)** | Structured data requires distinct primitive property types: Text, Number, Select (tags/options with color pills), Date (with datepicker), and Checkbox. | MEDIUM | Column schema defined at the database level; cell values stored per row. Fast type validation and serialization. |
| **Table Sorting & Basic Filtering** | Tables are useless without the ability to order and filter records. Users expect ascending/descending sorting by column, and filtering by condition (e.g., Checkbox is true, Select equals X, Text contains Y). | MEDIUM | Handled in V1 via SQL queries against the local pure-Go SQLite projection table for instant sub-millisecond execution. |
| **Dark / Light Theme Toggle** | Standard desktop expectation for readability across varying ambient lighting conditions. | LOW | Tailwind CSS `class="dark"` toggle supporting System Default, Light, and Dark modes with persistent user preference. |
| **Quick Switcher / Global Search (`Cmd/Ctrl + P`)** | Fast navigation across hundreds of nested pages without manually traversing the sidebar tree. | MEDIUM | Modal dialog with fuzzy title matching and instant full-text search powered by SQLite FTS5 index. |
| **Local Assets Storage & Embedding** | Images and file attachments must load instantly offline and persist without external broken image links. | MEDIUM | Attached files saved to a dedicated local `/assets/` directory (named by content hash / UUID), referenced in JSON, and served via local webview protocol. |
| **WebDAV Connection & Sync Controls** | In a private local-first app, users need transparent sync configuration: server URL, credentials/token, connection test button, manual sync button, and auto-sync toggle. | MEDIUM | Settings modal for WebDAV endpoints (Nextcloud, Nutstore/坚果云, Synology, Alist, VPS Nginx/Apache). Encrypted or secure local credential storage. |
| **Sync Status Indicator Badge** | Users need clear feedback on whether their local notes are safe and synced before closing their laptop. | LOW | Persistent status icon in sidebar/header: `Synced` (green check), `Syncing` (spinning loop), `Offline` (grey cloud), `Error / Conflict` (amber/red alert). |

---

### Differentiators (Competitive Advantage)

Features that set MyGotion distinctly apart from Notion, Obsidian, Anytype, AppFlowy, and AFFiNE. These directly reinforce the core value: **high-performance local-first privacy, zero vendor lock-in, and reliable zero-conflict WebDAV sync.**

| Feature | Value Proposition | Complexity | Notes |
|---------|-------------------|------------|-------|
| **Native OS Webview Architecture (`mygo`)** | Drastically lower memory footprint (~50-80MB RAM vs 400MB-1.5GB in Electron-based Notion/AFFiNE/Obsidian) and instant cold-launch (<100ms). Native OS rendering (WKWebView on macOS, WebView2 on Windows, WebKitGTK on Linux). | HIGH | Powered by `egoist/mygo`. Direct IPC binding between Go backend and React frontend with strong typing and zero HTTP daemon overhead. |
| **Scheme 4 Storage Architecture (Human-Readable JSON + SQLite Projection)** | Best of both worlds: individual document JSON files (`/pages/<id>.json`) act as the immutable Single Source of Truth (human-readable, git-friendly, easily inspected, zero binary lock-in), while pure-Go SQLite (`modernc.org/sqlite`) acts as a disposable, rebuildable high-speed query/FTS5 projection cache. | HIGH | Solves the dual challenge of WebDAV file-level sync (which corrupts monolithic `.sqlite` files) and database query performance (which is painfully slow if parsing hundreds of Markdown files on the fly). |
| **Zero-cgo Single Binary Distribution** | Painless cross-platform builds and deployment. Unlike AppFlowy (heavy Flutter/Rust build steps) or SQLite-based Go apps using `mattn/go-sqlite3` requiring native C compilers, MyGotion compiles cleanly to a single standalone binary. | MEDIUM | Go backend uses `modernc.org/sqlite`. Zero external C dependencies. |
| **Deterministic Page-Level WebDAV Conflict Isolation** | If edits occur concurrently on two offline devices, MyGotion isolates the conflict strictly to the specific page `<id>.conflict-<device>-<timestamp>.json` without locking, crashing, or corrupting the workspace or database. Users never lose data. | MEDIUM | WebDAV sync client compares remote and local ETags/mtimes. If conflict detected during upload, saves local copy as conflict file and pulls remote, notifying user in UI. |
| **Zero Mandatory Account / 100% Data Sovereignty** | Absolute privacy. No mandatory registration, no phone number or email required, no analytics or telemetry pinging commercial cloud servers. Fully functional in air-gapped environments. | LOW | Eliminates SaaS cloud lock-in. Works directly with user-owned WebDAV storage (self-hosted Nextcloud, private NAS, or encrypted WebDAV). |
| **Pluggable `StorageProvider` Interface** | While WebDAV is the default V1 sync engine, the Go backend abstracts storage through a clean interface (`Upload`, `Download`, `List`, `GetMetadata`), making future backends (GitHub git sync, S3/Cloudflare R2, local folder pairing) trivial to add without altering frontend or schema. | MEDIUM | Clean separation of concerns between sync transport and storage format. |

---

### Anti-Features (Commonly Requested, Often Problematic)

Features that are frequently requested by users moving from cloud SaaS or developer tools, but introduce severe complexity, stability risks, or architectural compromises that derail a V1 local-first product.

| Feature | Why Requested | Why Problematic | Alternative |
|---------|---------------|-----------------|-------------|
| **Real-Time Multi-Cursor Collaboration (CRDT WebSocket Rooms)** | Users ask for "Google Docs / Figma style live typing with other people". | Requires persistent WebSocket servers, presence servers, complex CRDT peer routing (Yjs/Automerge), and huge bandwidth. Fundamentally conflicts with asynchronous, serverless file-level WebDAV sync. Multi-user CRDT over WebDAV is brittle and prone to split-brain states. | **Single-user multi-device asynchronous sync.** Optimize for personal productivity across laptop + desktop. If concurrent edits happen, handle via deterministic page conflict copies. |
| **Complex Database Formulas & Rollups** | Power users want Notion-style relational formulas (`prop("Price") * prop("Tax")`) and cross-table rollups. | Demands a complete expression parser, type inference engine, cyclic dependency graph resolver (DAG), and reactive update cascade. High implementation cost, easy source of calculation bugs, and heavy performance overhead on large tables in early architecture. | **Focus on core primitive columns in V1** (Text, Number, Select, Date, Checkbox) with instant SQL-backed sorting and filtering. Introduce formula/rollup engines in V2 once table schema is mature. |
| **Multi-View Database Switching in V1 (Kanban, Calendar, Timeline, Gallery)** | Users want full visual parity with Notion's view switcher tabs. | Multiplies frontend UI complexity by 5x before the underlying database data model and Table view are proven. Kanban requires complex drag-and-drop state machines; Calendar/Timeline introduce date-range edge cases, timezones, and responsive layout headaches. | **Deliver a rock-solid, responsive Table view in V1.** Add Kanban board view in V1.x as the first secondary view, then Calendar in V2. |
| **Embedded Git Bare Repository Sync (`libgit2` / CLI git)** | Developers ask for native Git synchronization (like Obsidian Git plugin) for version history. | Git index locking (`index.lock`), binary asset bloat, merge conflict markers inserting into JSON/Markdown breaking parser state, mobile incompatibility, and steep recovery curve for non-technical users. | **Clean file-based JSON storage over standard WebDAV.** Power users who want git can simply initialize a git repository in their local workspace directory externally. |
| **Mandatory Cloud Account & SaaS Backend** | Typical SaaS pattern for identity, licensing, and remote notifications. | Breaks local-first offline availability, introduces server maintenance costs, creates privacy liabilities, and violates the "pure local desktop" principle. | **100% anonymous local execution.** Settings and credentials stored only on the user's local machine in user config directory. |
| **Block-Level Fine-Grained CRDT Sync over Network** | Academic fascination with syncing every single keystroke as an individual CRDT operation over decentralized networks. | Immense metadata overhead (document history and deletion tombstones can balloon a 10KB note to 50MB), high memory usage in Webview, and high sync traffic over standard WebDAV HTTP calls. | **Document-level atomic JSON sync with debounced auto-sync** (e.g. 2s idle). Lightweight, fast, transparent, and perfectly aligned with standard WebDAV REST methods (`PUT`, `GET`, `PROPFIND`). |

---

## Feature Dependencies

The following dependency graph illustrates the structural prerequisites between storage, backend services, the editor, and sync capabilities:

```
[Local Workspace Dir & Assets Manager]
    │
    ├──requires──> [Scheme 4 Document JSON Schema (/pages/<id>.json)]
    │                   │
    │                   ├──requires──> [Pure-Go SQLite Projection Indexer]
    │                   │                   │
    │                   │                   ├──powers──> [V1 Database Table View]
    │                   │                   │                 └──features──> [Column Sort & Filters]
    │                   │                   │
    │                   │                   └──powers──> [Quick Switcher / FTS5 Search]
    │                   │
    │                   ├──powers──> [Block Tree Document Editor]
    │                   │                 │
    │                   │                 ├──enhances──> [Slash Command Menu (/)]
    │                   │                 ├──enhances──> [Block Drag Reorder & Hover Handle]
    │                   │                 └──enhances──> [Image Block (Local Assets)]
    │                   │
    │                   └──powers──> [Sidebar Page Tree Hierarchy]
    │
    └──requires──> [WebDAV Sync Engine (StorageProvider)]
                        │
                        ├──powers──> [Debounced Auto-Sync & Manual Trigger]
                        ├──powers──> [Sync Status Badge & Error Reporting]
                        └──powers──> [Page-Level Conflict Isolation (<id>.conflict.json)]

[Dark/Light Theme] ──enhances──> [Block Tree Document Editor]
[Dark/Light Theme] ──enhances──> [V1 Database Table View]

[Pure Local WebDAV Sync] ──conflicts──> [Centralized Cloud Accounts & Live Multi-Cursor WebSocket]
[Scheme 4 File-Level Sync] ──conflicts──> [Monolithic Single-File SQLite Sync over WebDAV]
```

### Dependency Notes

- **[Pure-Go SQLite Projection Indexer] requires [Scheme 4 Document JSON Schema]:** SQLite never acts as the source of truth; it acts as a derived read-cache. Any page JSON change on disk automatically triggers an upsert or deletion in SQLite tables (`pages`, `blocks`, `database_rows`, `fts_pages`).
- **[V1 Database Table View] requires [Pure-Go SQLite Projection Indexer]:** To achieve instant multi-column sorting, filtering, and rapid scrolling without re-parsing hundreds of individual JSON files in memory, the Table view queries the local SQLite projection.
- **[Quick Switcher / FTS5 Search] requires [Pure-Go SQLite Projection Indexer]:** Instant title and body text search leverages SQLite FTS5 virtual tables populated by the projection indexer.
- **[Block Tree Document Editor] requires [Scheme 4 Document JSON Schema]:** The editor loads and emits structured JSON representing the page metadata and block list.
- **[Slash Command Menu] and [Block Drag Reorder] enhance [Block Tree Document Editor]:** They are interactive layers built directly on top of the block editor engine.
- **[WebDAV Sync Engine] requires [Local Workspace Dir & Assets Manager]:** The sync engine synchronizes the `/pages/` JSON files and `/assets/` directory with the remote WebDAV collection.
- **[Page-Level Conflict Isolation] requires [WebDAV Sync Engine]:** Conflict detection occurs when remote ETag/mtime differs from the last synced base while local modifications exist.
- **[Scheme 4 File-Level Sync] conflicts with [Monolithic Single-File SQLite Sync over WebDAV]:** Storing the whole workspace in a single `.sqlite` file causes massive WebDAV re-uploads on every keystroke and guaranteed database file corruption upon multi-device sync collisions. Scheme 4 prevents this.

---

## MVP Definition

### Launch With (v1)

Minimum viable product — what is strictly required to deliver a delightful, high-performance, private, and fully functional daily driver workspace:

- [ ] **Cross-Platform MyGo Desktop Shell:** Go backend paired with React + TypeScript + Tailwind CSS running in native OS webview (macOS, Linux, Windows) with sub-100ms startup.
- [ ] **Native Block Tree Editor:** 
  - Standard block types: Paragraph, Heading 1, Heading 2, Heading 3, Todo checkbox (with checked toggle), Bulleted list, Numbered list, Code block (with copy button & syntax language tag), Blockquote, Divider, Callout (icon + colored container), and Image block.
  - Inline marks: Bold, Italic, Strikethrough, Inline Code, Hyperlinks.
- [ ] **Slash Command Popover (`/`):** Triggered on typing `/`, keyboard navigation (up/down/Enter/Escape), fuzzy search filtering to insert any block type.
- [ ] **Block Hover Handle & Drag Reordering:** 6-dot drag handle on block hover, vertical drag reorder, block deletion and duplication.
- [ ] **Sidebar Page Tree Navigation:** Recursive page hierarchy, create page / sub-page, inline rename, delete page, page icon picker (standard emoji).
- [ ] **Scheme 4 Storage Engine:**
  - Workspace directory structured with `/pages/<id>.json`, `/assets/`, and `/cache/index.db`.
  - Pure-Go embedded SQLite (`modernc.org/sqlite`) maintaining projection index for pages, database records, and FTS5 full-text search.
- [ ] **V1 Database Table View:**
  - Create database as inline block or full page.
  - Property column types: Text, Number, Select (tags), Date, Checkbox.
  - Add new rows inline; edit cell values.
  - Column sorting (ascending / descending).
  - Basic column filtering (contains, equals, checked).
- [ ] **WebDAV Sync Engine:**
  - Settings UI for Server URL, Username, Password/Token, and connection validation test.
  - Debounced auto-sync (e.g. 2 seconds after user stops editing) plus explicit "Sync Now" button.
  - Status indicator badge in UI (`Synced`, `Syncing`, `Offline`, `Error`).
  - Page-level conflict handling: automatically create `<id>.conflict-<device>-<timestamp>.json` when remote and local versions collide.
- [ ] **Local Asset Management:** Pasted or uploaded images stored in `/assets/<hash>.<ext>` and synchronized to WebDAV `/assets/`.
- [ ] **Global Quick Search (`Cmd/Ctrl + P`):** Fast popup searching page titles and full-text content via SQLite FTS5.
- [ ] **Theme Switching:** Dark, Light, and System preference matching via Tailwind CSS.

### Add After Validation (v1.x)

Features to add once core editor stability, table reliability, and WebDAV sync are proven in active daily use:

- [ ] **Database Board (Kanban) View:** Render database rows grouped by Select/Tag columns with drag-and-drop card movement across columns.
- [ ] **Bi-directional Page Linking (`[[Page Name]]`):** Link to existing pages with autocomplete and auto-updating page title references.
- [ ] **Backlinks Panel:** Footer or sidebar section showing pages linking into the current page.
- [ ] **Markdown Import & Export:** Export single page or full workspace to clean Markdown files with `/assets/`; import existing Markdown folders.
- [ ] **Trash Bin & Page Restore UI:** Dedicated "Trash" view in sidebar to restore deleted pages or permanently purge them.
- [ ] **Block Multi-Select & Batch Actions:** Shift-click or drag-to-select multiple blocks for bulk move, delete, or indent.
- [ ] **Visual Conflict Diff & Merge UI:** Side-by-side visual diff tool allowing users to merge changes from `<id>.conflict.json` into the main document.

### Future Consideration (v2+)

Advanced features to evaluate after product-market fit and a solid user base are established:

- [ ] **Database Formulas & Rollups:** Lightweight expression engine for mathematical and string operations on record properties, plus relational rollups across databases.
- [ ] **Calendar & Timeline (Gantt) Views:** Date-driven views for project tracking, task management, and event planning.
- [ ] **Alternative Sync Providers (via `StorageProvider`):** GitHub Git repository sync backend, Amazon S3 / Cloudflare R2 object storage sync.
- [ ] **Multi-Workspace Support:** Switch between distinct independent workspace vaults (e.g. Personal vs Work) with isolated SQLite indexes.
- [ ] **Lightweight Mobile Companion App:** Read/quick-capture mobile client sharing the same WebDAV sync folder.
- [ ] **Plugin & Custom Block API:** Safe iframe or WebAssembly plugin hooks for custom block types and themes.

---

## Feature Prioritization Matrix

| Feature | User Value | Implementation Cost | Priority |
|---------|------------|---------------------|----------|
| Native Block Tree Editor (Core Block Types) | HIGH | HIGH | P1 |
| Slash Command Menu (`/`) | HIGH | MEDIUM | P1 |
| Block Hover Handle & Drag Reordering | HIGH | MEDIUM | P1 |
| Sidebar Page Tree & Nested Hierarchy | HIGH | MEDIUM | P1 |
| Scheme 4 Storage (JSON files + Pure-Go SQLite Cache) | HIGH | HIGH | P1 |
| V1 Database Table View (Text, Number, Select, Date, Checkbox) | HIGH | HIGH | P1 |
| Database Table Sort & Filter | HIGH | MEDIUM | P1 |
| WebDAV Sync Engine (Auto + Manual + Test) | HIGH | HIGH | P1 |
| Page-Level Conflict Copy Generation | HIGH | MEDIUM | P1 |
| Local Assets Manager (`/assets/` storage & sync) | HIGH | MEDIUM | P1 |
| Quick Switcher & FTS5 Full-Text Search (`Cmd/Ctrl+P`) | HIGH | MEDIUM | P1 |
| Dark / Light Theme Toggle | MEDIUM | LOW | P1 |
| Database Board (Kanban) View | HIGH | MEDIUM | P2 |
| Bi-directional Page Links (`[[Page]]`) & Backlinks | MEDIUM | MEDIUM | P2 |
| Markdown Import / Export | HIGH | MEDIUM | P2 |
| Trash Bin & Page Restoration | MEDIUM | LOW | P2 |
| Block Multi-Select & Batch Drag/Delete | MEDIUM | MEDIUM | P2 |
| Visual Conflict Resolver UI | MEDIUM | MEDIUM | P2 |
| Database Gallery View | MEDIUM | LOW | P2 |
| Database Formula & Rollup Engine | HIGH | HIGH | P3 |
| Database Calendar & Timeline Views | MEDIUM | HIGH | P3 |
| Alternative Storage Providers (GitHub / S3 / R2) | MEDIUM | MEDIUM | P3 |
| Multi-Workspace Vault Switching | MEDIUM | MEDIUM | P3 |
| Mobile Companion App | HIGH | HIGH | P3 |

**Priority Key:**
- **P1:** Must have for launch (V1). Core to defining MyGotion.
- **P2:** Should have, add in V1.x fast iterations once core stabilizes.
- **P3:** Nice to have, defer to V2+ after validation.

---

## Competitor Feature Analysis

| Dimension | Notion | Obsidian | AppFlowy | Anytype | AFFiNE | **MyGotion (Our Approach)** |
|-----------|--------|----------|----------|---------|--------|-----------------------------|
| **Core Architecture & Runtime** | Closed-source SaaS; Electron desktop shell (~600MB+ RAM); Cloud-first. | Closed-source core; Electron desktop (~400MB RAM); Local-first Markdown files. | Open-source; Flutter desktop shell + Rust backend; Heavy build pipeline. | Open-source; Electron shell + Go/Any-sync daemon; Local-first CRDT. | Open-source; Electron shell + Rust octo-base; BlockSuite CRDT. | **Open-source; Native OS Webview (`mygo`) + Go backend; Zero cgo; Ultra-light (~60MB RAM); Instant startup.** |
| **Document Storage Format** | Proprietary cloud JSON / PostgreSQL blocks. Zero local files. | Plain Markdown (`.md`) files. Clean, but lacks native block metadata & databases. | Monolithic local SQLite database or cloud sync. | Binary Protobuf + CRDT transaction log. Opaque to user tools. | Binary CRDT Yjs doc collections. Opaque blob storage. | **Scheme 4: Human-readable `/pages/<id>.json` + local assets + pure-Go SQLite projection index. Zero lock-in.** |
| **Database Capabilities** | Industry benchmark: Table, Board, Calendar, Timeline, Gallery, Formulas, Rollups. | No native DB. Relies on community plugins (Dataview / Projects) parsing Markdown frontmatter. | Native Table, Board, Calendar backed by local DB or AppFlowy Cloud. | Native Sets and Collections with multiple views, relations. | Native Database block with Table and Board views. | **V1 focused on fast, responsive Table view with core types (Text, Number, Select, Date, Checkbox), SQL sorting & filtering.** |
| **Sync Mechanism** | Proprietary AWS cloud sync. Requires account & internet connection. | Proprietary paid Obsidian Sync, or 3rd-party community plugins (Remotely Save). | AppFlowy Cloud or self-hosted Supabase/AppFlowy Server. | Decentralized Any-sync p2p network or local backup. | AFFiNE Cloud or self-hosted Docker server. | **Standard WebDAV protocol (Nextcloud, Nutstore, Synology, Alist, VPS). Page-level conflict isolation (`<id>.conflict.json`).** |
| **Offline Stance & Privacy** | Poor offline support. Requires online check-in. Zero data privacy from Notion Inc. | Complete offline support. High privacy. Local Markdown files. | Offline-first. Local SQLite. Optional cloud. | Offline-first. Strong cryptographic encryption. | Offline-first. Local workspace. Optional cloud. | **100% offline-first. No accounts, no telemetry, no tracking. Total data sovereignty over WebDAV.** |
| **Cross-Platform Compilation** | Web/Electron wrapper packaged by corporate CI. | Electron binary distributions. | Complex Flutter + Rust toolchain; challenging cross-compilation. | Complex Go + C-bindings + Electron toolchain. | Complex Rust native node-gyp bindings + Electron. | **Single Go binary with zero-cgo pure-Go SQLite (`modernc.org/sqlite`); compiles cleanly across macOS, Linux, Windows.** |

---

## Sources

- **Competitor Products Analyzed:**
  - *Notion* (v2.40+ Desktop client and block data specifications).
  - *Obsidian* (v1.6+ local storage mechanics, Dataview plugin query performance limits, Remotely Save WebDAV behavior).
  - *AppFlowy* (v0.6+ Flutter/Rust architecture, SQLite storage schema, AppFlowy-Server sync model).
  - *Anytype* (Any-sync protocol, local protobuf block tree representation, CRDT storage limitations).
  - *AFFiNE* (BlockSuite block tree engine, OctoBase local-first sync model).
- **Technical & Community Sources:**
  - Local-First Software Foundations: Kleppmann et al., *"Local-first software: you own your data, in spite of the cloud"* (Ink & Switch).
  - WebDAV RFC 4918 specification (HTTP Extensions for Web Distributed Authoring and Versioning).
  - `egoist/mygo` documentation and IPC architecture.
  - `modernc.org/sqlite` pure Go SQLite implementation benchmarks and FTS5 capabilities.
  - User feedback from Notion and Obsidian communities regarding Electron memory bloat, cloud sync lock-in, and sync conflict data loss.

---
*Feature research for: Local-First Block-Based Document & Database Workspace (MyGotion)*  
*Researched: 2026-10-15*