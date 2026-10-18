# Phase 6 Summary: 数据便携与备份

**Status:** Complete
**Plans:** 2/2
**Completed:** 2026-10-18

## Delivered

### Backend (`internal/export`, `internal/storage/export_service.go`)
- Markdown renderer covering all existing node types (headings, lists, tasks, code fences, blockquote, callout, table, toggle, pageLink, math, mermaid, columns, media) plus YAML frontmatter and database Markdown.
- Standalone HTML renderer with inline CSS; assets inlined as data URIs when requested.
- Streaming ZIP export of a page subtree or the whole workspace, mirroring the page tree with relative asset links; assets bundled once.
- Markdown import via `goldmark` into native TipTap blocks with fresh UUIDs; unknown syntax degrades to text/code.
- Whole-workspace backup (pages, databases, assets, sync config; excludes cache, sync state, trash, conflict copies) and validated restore (absolute/`..`/symlink/non-UUID rejection, staging + atomic swap + index rebuild, sync paused).
- Task registry with `task_progress` events, cancellation, and a `Close()` drain.

### Frontend (`src/components/portability/`)
- Page actions menu: Markdown, HTML, subtree ZIP, workspace ZIP, Import Markdown.
- Sidebar workspace menu: Back up workspace… / Restore from backup…
- Shared dialogs: destination path, live progress, cancel, result path with Copy, destructive restore confirmation, error toasts.

## Requirements
PORT-01…PORT-07 delivered.

## Notes
- `mygo` has no native file dialog, so destinations are absolute paths (default `~/Downloads/MyGotion/<timestamp>`); Markdown import uses the webview file picker.
- Restore is path-based to keep large archives off the IPC bridge.
