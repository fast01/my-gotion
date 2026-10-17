# Requirements: MyGotion

**Defined:** 2026-10-15  
**Core Value:** 离线可用、数据自主可控的块级文档与数据库体验，结合零冲突风险的 WebDAV 文件级无缝增量同步。

---

## v1 Requirements

### Core Foundation & Storage

- [x] **CORE-01**: User can launch the desktop application window with native styling and fast startup (<100ms) on Linux, macOS, and Windows.
- [x] **CORE-02**: System stores pages and databases as individual, human-inspectable JSON files in `data/pages/<id>.json` and `data/databases/<id>.json` using atomic writes.
- [x] **CORE-03**: System automatically indexes document metadata and block content into a local pure-Go SQLite database (`cache.db`) for high-speed projection queries.
- [x] **CORE-04**: User can trigger a "Rebuild Index" action to completely regenerate the SQLite cache from the disk JSON files in the event of cache corruption.

### Document & Block Editor

- [x] **EDIT-01**: User can create and format standard blocks: Paragraph, Heading 1, Heading 2, Heading 3, and Divider.
- [x] **EDIT-02**: User can create interactive Todo items with checkboxes that toggle completion state and persist to document JSON.
- [x] **EDIT-03**: User can create Bulleted and Numbered lists with automatic indentation and list continuation on Enter.
- [x] **EDIT-04**: User can insert Code blocks with syntax highlighting and a quick-copy button.
- [x] **EDIT-05**: User can insert Blockquote and Callout blocks with customizable icon/color highlights.
- [x] **EDIT-06**: User can apply inline text formatting: Bold, Italic, Strikethrough, Inline Code, Link, and Text Highlight.
- [x] **EDIT-07**: User can type `/` to open a fuzzy-searchable Slash Command menu to insert any block type using keyboard or mouse.
- [x] **EDIT-08**: User can hover over any block to reveal a 6-dot drag handle (`:::`) to drag-and-drop reorder blocks.
- [x] **EDIT-09**: User can insert local images into documents, which are automatically copied into the local `data/assets/` directory and referenced via asset IDs.
- [x] **EDIT-10**: Editor preserves keystrokes during CJK IME composition without prematurely committing or jumping the caret.

### Workspace & Search

- [x] **WORK-01**: User can view a collapsible sidebar displaying an infinite recursive tree of pages in the workspace.
- [x] **WORK-02**: User can create new root pages and nested sub-pages, rename page titles, and delete pages.
- [x] **WORK-03**: User can drag and drop pages in the sidebar to reorder them or nest them under other pages.
- [x] **WORK-04**: User can press `Cmd+K` / `Ctrl+P` to open a Quick Search dialog to perform instant full-text search across all page titles and block contents using SQLite FTS5.
- [x] **WORK-05**: User can switch between Light, Dark, and System color themes with consistent styling across sidebar, editor, and dialogs.

### Database Table

- [x] **DATA-01**: User can create inline and full-page Database Table views within the workspace.
- [x] **DATA-02**: User can define and configure columns with types: Text, Number, Select (single-tag), Date, and Checkbox.
- [x] **DATA-03**: User can add new rows, edit cell values inline, and delete rows in the Table view.
- [x] **DATA-04**: User can sort table rows by any column in ascending or descending order powered by SQLite JSON queries.
- [x] **DATA-05**: User can filter table rows using basic condition filters (equals, contains, is checked, date range).
- [x] **DATA-06**: User can open any database row as an independent sub-page containing a full block editor.

### Sync & Assets

- [x] **SYNC-01**: User can configure WebDAV connection parameters (Server URL, Username, Password/Token) and run a connection test.
- [x] **SYNC-02**: System performs debounced auto-synchronization (3–5 seconds after local edit) to upload modified JSON files and assets to WebDAV.
- [x] **SYNC-03**: User can click a manual "Sync Now" button in the status bar to immediately pull remote updates and push local changes.
- [x] **SYNC-04**: User can view the current sync status in the application header/status bar (`Synced`, `Syncing`, `Offline`, `Error`).
- [x] **SYNC-05**: System detects concurrent multi-device conflicting edits and forks the remote version into `<id>.conflict-<device>-<timestamp>.json` without destroying local edits.
- [x] **SYNC-06**: System synchronizes binary attachments in `data/assets/` via a dedicated queue with content-hash deduplication.

---

## v2 Requirements

### Advanced Editor & Linking

- **EDIT-v2-01**: Bi-directional page linking (`[[Page Name]]`) with an automated backlinks section at the bottom of pages.
- **EDIT-v2-02**: Math equation blocks ($$ and inline $) powered by KaTeX.

### Advanced Database

- **DATA-v2-01**: Multi-view database support: Kanban Board, Calendar, and Gallery views.
- **DATA-v2-02**: Calculated Rollup and Formula properties across related databases.

### Extended Storage & Export

- **SYNC-v2-01**: Native GitHub repository storage provider backend (using GitHub Contents API or git commit/push).
- **EXP-v2-01**: Markdown and HTML bulk export/import for complete data portability.

---

## Out of Scope

| Feature | Reason |
|---------|--------|
| Real-time multi-cursor collaboration rooms | High server & networking complexity; contradicts offline-first single-user desktop focus. |
| Complex formula engine & cross-table rollups | Premature optimization in V1; adds excessive schema complexity before core table UX stabilizes. |
| Mandatory cloud account login / auth | Violates pure local-first zero-cloud lock-in philosophy. |
| Raw embedded Git repository engine (`libgit2`) | High risk of file-level merge conflicts and WebDAV repository corruption for non-technical users. |

---

## Traceability

Which phases cover which requirements. Populated during roadmap creation.

| Requirement | Phase | Status |
|-------------|-------|--------|
| CORE-01 | Phase 1 | Complete |
| CORE-02 | Phase 1 | Complete |
| CORE-03 | Phase 1 | Complete |
| CORE-04 | Phase 1 | Complete |
| EDIT-01 | Phase 2 | Complete |
| EDIT-02 | Phase 2 | Complete |
| EDIT-03 | Phase 2 | Complete |
| EDIT-04 | Phase 2 | Complete |
| EDIT-05 | Phase 2 | Complete |
| EDIT-06 | Phase 2 | Complete |
| EDIT-07 | Phase 2 | Complete |
| EDIT-08 | Phase 2 | Complete |
| EDIT-09 | Phase 3 | Complete |
| EDIT-10 | Phase 2 | Complete |
| WORK-01 | Phase 1 | Complete |
| WORK-02 | Phase 1 | Complete |
| WORK-03 | Phase 3 | Complete |
| WORK-04 | Phase 3 | Complete |
| WORK-05 | Phase 1 | Complete |
| DATA-01 | Phase 4 | Complete |
| DATA-02 | Phase 4 | Complete |
| DATA-03 | Phase 4 | Complete |
| DATA-04 | Phase 4 | Complete |
| DATA-05 | Phase 4 | Complete |
| DATA-06 | Phase 4 | Complete |
| SYNC-01 | Phase 5 | Complete |
| SYNC-02 | Phase 5 | Complete |
| SYNC-03 | Phase 5 | Complete |
| SYNC-04 | Phase 5 | Complete |
| SYNC-05 | Phase 5 | Complete |
| SYNC-06 | Phase 5 | Complete |

**Coverage:**
- v1 requirements: 31 total
- Mapped to phases: 31
- Unmapped: 0 ✓

---
*Requirements defined: 2026-10-15*  
*Last updated: 2026-10-15 after initial definition*
