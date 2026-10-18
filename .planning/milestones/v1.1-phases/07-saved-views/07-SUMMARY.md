# Phase 7 Summary: 数据库保存视图与视图管理

**Status:** Complete
**Plans:** 2/2
**Completed:** 2026-10-18

## Delivered
### Backend
- `DatabaseDoc` gains `views` and `defaultViewId` in the synced database JSON; `fs.DatabaseView` / `ViewFilter` / `ViewSort` with operators `equals|contains|is_empty|is_not_empty|gt|lt`.
- `ListViews/CreateView/UpdateView/DeleteView/SetDefaultView` with validation (types, duplicate names, last-view guard, column existence); default view promotion on delete.
- Synthetic in-memory default Table view for databases without views; never written on read.
- Column deletion cascades into view filters/sorts/group/date/cover/visible-column refs and option filters.
- SQLite `user_version` 2 migration with `database_views` projection, rebuild and delete-on-database-delete; `GetDatabaseViews`.

### Frontend
- `ViewTabs`: select/add/rename/default/delete with type icons and a Default badge.
- View filters/sorts hydrate TanStack state and write back (debounced) to the active view.
- Active view, per-view column widths, and temporary search persist in `localStorage` (`mygotion:db-ui:<db>`), never in JSON.
- Defensive normalization drops dangling conditions and surfaces a dismissible warning with Clear.
- `DatabaseView` remounts per database id.

## Requirements
DATA-07, DATA-11, DATA-12 delivered.
