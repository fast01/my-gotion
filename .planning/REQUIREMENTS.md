# Requirements: MyGotion

**Defined:** 2026-10-17
**Milestone:** v1.1 能力补齐
**Core Value:** 离线可用、数据自主可控的块级文档与数据库体验，结合零冲突风险的 WebDAV 文件级无缝增量同步。

---

## v1.1 Requirements

### Data Portability & Backup

- [ ] **PORT-01**: User can export a single page as Markdown, including YAML frontmatter (`id`, `title`, `created`, `updated`, `icon`) and asset references rewritten to relative `./assets/<hash>.<ext>` paths.
- [ ] **PORT-02**: User can export a page subtree or the whole workspace as a ZIP of Markdown files that mirrors the page hierarchy, with every referenced asset bundled once under `assets/`.
- [ ] **PORT-03**: User can export a single page or subtree as standalone HTML rendered from the block JSON with the editor schema, without mounting a headless editor.
- [ ] **PORT-04**: User can import one or more Markdown files as new pages; headings, lists, task lists, code fences, blockquotes, tables, and images map to native blocks, and unsupported syntax degrades to text or a fenced code block without losing content.
- [ ] **PORT-05**: User can write a whole-workspace ZIP backup (pages, databases, assets) to a location outside the synced data root, so backup files never enter WebDAV sync.
- [ ] **PORT-06**: User can restore a workspace from a backup ZIP; the archive is validated, path traversal is rejected, existing data is replaced atomically, and the SQLite projection is rebuilt.
- [ ] **PORT-07**: Export, import, backup, and restore run in the Go backend with progress reporting and run off the UI thread; a large workspace never freezes the window.

### Database Views

- [ ] **DATA-07**: User can save multiple named views per database (type, filters, sorts, grouping, visible columns) inside the database document so views sync with the database.
- [ ] **DATA-08**: User can add a Kanban view grouped by a Select column, drag cards between groups to change their value, and reorder cards within a group without rewriting every row's sort order.
- [ ] **DATA-09**: User can add a Calendar view keyed on a Date column, navigate months, and see rows without a date in a separate area; date-only values never shift by timezone.
- [ ] **DATA-10**: User can add a Gallery view showing row cards with an optional cover column.
- [ ] **DATA-11**: User can switch between a database's views via tabs and set a default view; the active view, column widths, and transient search stay device-local and are not written to synced JSON.
- [ ] **DATA-12**: A view whose filter, sort, or grouping references a deleted column or option degrades safely instead of erroring, and the UI can clear the dangling condition.

### Advanced Editor Blocks

- [ ] **EDIT-11**: Unknown block types are preserved rather than dropped: pages carry a schema version, and an older client keeps unknown nodes intact when it saves the page.
- [ ] **EDIT-12**: User can type `@` to mention a page or a date; page mentions render as inline chips, navigate on click, and count as backlinks.
- [ ] **EDIT-13**: User can insert a Table of Contents block that lists the page's headings and scrolls to them on click.
- [ ] **EDIT-14**: User can insert bookmark and embed blocks from a URL; the block stores title/description/icon locally (no background network fetch) and degrades to a plain link when metadata is absent.
- [ ] **EDIT-15**: User can insert PDF, video, and audio blocks that stream from the local asset server, including seeking within media.
- [ ] **EDIT-16**: User can lay blocks out in columns; the layout collapses to a single column on narrow windows.
- [ ] **EDIT-17**: User can write inline and block math with KaTeX rendered offline; invalid TeX shows an error state without breaking the document.
- [ ] **EDIT-18**: User can insert a Mermaid diagram block that renders locally in strict security mode, with the rendered SVG sanitized and the library loaded lazily.
- [ ] **EDIT-19**: User can create a synced block whose content is shared by reference; editing one instance updates the others, and circular references are rejected.

### Organization & Workspaces

- [ ] **WORK-06**: User can star pages; starred pages appear in a pinned sidebar section and survive restarts.
- [ ] **WORK-07**: User can open a "Recent" list of recently visited pages; it is stored device-locally and never written into synced page files.
- [ ] **WORK-08**: User can save a page as a template and create a new page from a template; every page, block, row, and asset reference is re-created with fresh identifiers.
- [ ] **WORK-09**: User can create, rename, and switch between multiple workspaces, each with its own data root, index, assets, and WebDAV configuration; switching tears down and re-initializes those subsystems safely.

---

## Future Requirements

Deferred to a later milestone:

- **DATA-v2-02**: Relation, Rollup, and Formula properties across databases.
- **ORG-v2-01**: Page comments and discussion threads.
- **ORG-v2-02**: Page version history and snapshot restore.
- **SYNC-v2-01**: GitHub repository storage provider via the StorageProvider interface.
- **PLAT-v2-01**: Windows/macOS packaging verification and auto-update.

---

## Out of Scope

| Feature | Reason |
|---------|--------|
| Real-time multi-cursor collaboration rooms | High server & networking complexity; contradicts offline-first single-user desktop focus. |
| Mandatory cloud account login / auth | Violates pure local-first zero-cloud lock-in philosophy. |
| Raw embedded Git repository engine (`libgit2`) | High risk of file-level merge conflicts and WebDAV repository corruption for non-technical users. |
| Background link-preview fetching | Requires network calls the offline-first model does not guarantee; bookmarks keep user-supplied metadata instead. |

---

## Traceability

Which phases cover which requirements. Populated during roadmap creation.

| Requirement | Phase | Status |
|-------------|-------|--------|
| PORT-01 | Phase 6 | Complete |
| PORT-02 | Phase 6 | Complete |
| PORT-03 | Phase 6 | Complete |
| PORT-04 | Phase 6 | Complete |
| PORT-05 | Phase 6 | Complete |
| PORT-06 | Phase 6 | Complete |
| PORT-07 | Phase 6 | Complete |
| DATA-07 | Phase 7 | Complete |
| DATA-08 | Phase 8 | Complete |
| DATA-09 | Phase 8 | Complete |
| DATA-10 | Phase 8 | Complete |
| DATA-11 | Phase 7 | Complete |
| DATA-12 | Phase 7 | Complete |
| EDIT-11 | Phase 9 | Complete |
| EDIT-12 | Phase 9 | Complete |
| EDIT-13 | Phase 9 | Complete |
| EDIT-14 | Phase 9 | Complete |
| EDIT-15 | Phase 9 | Complete |
| EDIT-16 | Phase 9 | Complete |
| EDIT-17 | Phase 10 | Complete |
| EDIT-18 | Phase 10 | Complete |
| EDIT-19 | Phase 10 | Complete |
| WORK-06 | Phase 11 | Complete |
| WORK-07 | Phase 11 | Complete |
| WORK-08 | Phase 11 | Complete |
| WORK-09 | Phase 11 | Complete |
