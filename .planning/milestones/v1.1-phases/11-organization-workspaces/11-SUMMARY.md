# Phase 11 Summary: 组织效率与多工作区

**Status:** Complete
**Plans:** 2/2
**Completed:** 2026-10-18

## Delivered
### Backend
- `PageDoc.Starred` / `IsTemplate` with index columns (`user_version` 4); templates and their subtrees are excluded from tree, search, backlinks, favorites, recents and trash listing.
- `SetPageStarred`, `ListStarredPages`, `SaveAsTemplate`, `CreateFromTemplate`, `ListTemplates` with deep copy, fresh IDs, pageLink/mention remapping and synced-block ID preservation (database records rejected as templates).
- Local-only `recent_pages` table with `RecordPageAccess`/`ListRecentPages` (50-entry cap, no page JSON writes, no sync triggers).
- Workspace registry at `<config>/mygotion/workspaces.json`; the existing `./data` registers as Default without moving files; new workspaces under `<data>/mygotion/workspaces/<id>/`.
- `ListWorkspaces/CreateWorkspace/RenameWorkspace/SwitchWorkspace` with pause → close → swap → hydrate/rebuild → start ordering, rollback on failure, read-lock guarding, idempotent `Close`, and a `workspace_switched` event.

### Frontend
- Sidebar sections: Favorites, Recent (≤8, relative time), Templates (with "New from template…"), plus star toggles on page rows and in the page header.
- Workspace switcher in the sidebar header: active check, path, create, inline rename, switch; switching clears the query cache, resets the view and remounts the sidebar.
- Page access recorded on navigation (pages, search rows, database rows, recents) with recents invalidation.
- "Save as template" in the page menu (disabled for templates/records).

## Requirements
WORK-06, WORK-07, WORK-08, WORK-09 delivered.
