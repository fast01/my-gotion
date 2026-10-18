# Phase 8 Summary: 进阶数据库视图渲染

**Status:** Complete
**Plans:** 2/2
**Completed:** 2026-10-18

## Delivered
### Backend
- `UpdateDatabaseRowOrder(databaseID, rowID, sortOrder)` writes only the moved row page, rejects NaN/Inf, verified ownership and non-trashed state, broadcasts `DatabaseUpdated`.
- `GetDatabaseRows` orders by `sort_order, updated_at, id` for deterministic tie-breaks.

### Frontend
- `KANBAN`: select-option groups + trailing "No status", dnd-kit cross-group drag writes the option property, within-group drag writes a fractional `sortOrder`; memoized cards and empty grouping-column guidance.
- `CALENDAR`: Monday-first month grid, prev/next/today, date-column picker, undated panel, click-to-create dated row, component-based date parsing (timezone-safe).
- `GALLERY`: virtualized card grid, cover column with gradient fallback, up to 3 badges, click opens the row.
- Table markup extracted to `TableRenderer`; all renderers consume the same filtered/sorted row model.
- Dependencies added: `@dnd-kit/core`, `@dnd-kit/sortable`, `@tanstack/react-virtual`.

## Requirements
DATA-08, DATA-09, DATA-10 delivered.
