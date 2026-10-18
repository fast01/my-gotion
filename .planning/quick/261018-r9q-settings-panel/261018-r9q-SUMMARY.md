---
quick_id: 261018-r9q
slug: settings-panel
status: complete
date: 2026-10-18
---

# Quick Task 261018-r9q Summary

## Outcome

Replaced the single-purpose `SyncSettingsModal` with one complete Settings panel
(`src/components/settings/SettingsModal.tsx`, 990 lines) opened by the sidebar gear, the sync
status badge, and `Ctrl/Cmd + ,`. Six sections, all backed by real state:

| Section | Delivered |
|---|---|
| Appearance | Light / Dark / System radio cards over a shared theme store; sidebar `ThemeToggle` and panel stay in sync |
| Editor | Body font size (14 / 15.5 / 17 px) applied through `--editor-font-size`; spell-check switch applied to the live ProseMirror DOM |
| Sync | WebDAV form migrated verbatim (load, test connection, sync now, save, reset); save toasts and keeps the panel open |
| Workspaces | List + active marker, switch (clears caches via `onWorkspaceSwitched` and closes), inline rename, create |
| Data | Rebuild index, two-step empty-trash confirm, five most recent tasks with cancel for running ones |
| About | `AppService.info()` platform/Go runtime, active workspace name/path, `data/pages/` sync note |

## Files

- Added: `src/lib/theme.ts`, `src/lib/editorPrefs.ts`, `src/components/settings/SettingsModal.tsx`
- Modified: `src/App.tsx`, `src/components/Sidebar.tsx`, `src/components/ThemeToggle.tsx`,
  `src/components/editor/Editor.tsx`, `src/components/editor/editor.css`
- Deleted: `src/components/sync/SyncSettingsModal.tsx` (no dangling references; `SyncStatusBadge.tsx` stays)

## Verification

- `bun run typecheck` — passes.
- `bun run build:web` — Vite production build passes (existing chunk-size warnings only).
- Live smoke on the GTK dev app (fresh `bun run dev`):
  - Settings opens from `Ctrl+,`; all six sections render.
  - Workspaces loaded the active workspace path; About showed `linux · amd64`, `go1.27.2`, and the
    workspace location; Data showed the empty task list — bindings respond.
  - Theme switched to Dark and applied to sidebar, header and dialog; `ThemeToggle` label followed.
  - Font size changed and `getComputedStyle(document.documentElement)` reported the expected
    `--editor-font-size` (17px → 14px → 15.5px); spell-check preference toggled.
  - Preferences were restored to `light / default / spellcheck on` and temporary smoke shortcuts
    removed before the final capture; `Escape` closes the panel.

## Deviations

- Sync footer's old "Cancel" is now "Reset" (reload saved config + clear the test banner), because
  saving no longer closes the dialog.
- Query failures for sync config, workspaces, tasks and system info render inline messages.
- Section resets to Appearance whenever the panel closes.
