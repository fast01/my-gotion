# Phase 7: 数据库保存视图与视图管理 - Context

**Gathered:** 2026-10-17
**Status:** Ready for planning

<domain>
## Phase Boundary

在 `DatabaseDoc` 内引入命名视图定义与 CRUD，落地 SQLite 投影迁移（`PRAGMA user_version = 2`），前端提供视图标签页与默认视图，并把活动视图、列宽、临时搜索严格留在设备本地。本阶段不实现看板/日历/画廊渲染器（Phase 8）。

</domain>

<decisions>
## Implementation Decisions

### 视图定义存储
- `DatabaseDoc` 增加 `views []DatabaseView` 与 `defaultViewId string`，随 `data/databases/<id>.json` 同步。
- 视图字段：`id/name/type/filters/sorts/groupByColumnId/dateColumnId/coverColumnId/visibleColumns`。筛选运算符限定 `equals/contains/is_empty/is_not_empty/gt/lt`。
- 空数据库首次打开时在内存合成默认 Table 视图，并在首次保存时落盘，避免打开即写盘。

### 双层状态
- 活动视图 id、列宽、临时搜索、滚动位置只存 `localStorage`（键 `mygotion:db-ui:<databaseId>`），绝不写入 JSON。
- 视图配置（筛选/排序/分组/可见列）只在用户显式操作视图时写盘。

### 索引与迁移
- `PRAGMA user_version` 升到 2；新增 `database_views(id, database_id, name, type, config_json, sort_order, updated_at)` 与索引；重建索引时从 `databases/` 全量投影。
- 旧库（user_version<2）启动时幂等建表，不删除既有表。

### 失效条件
- 删除列或选项时，Go 侧逐个视图清理引用该列/选项的 filter/sort/group/visibleColumns；前端渲染前再做一次防御性归一化，并在视图标签上显示可清除的提示。

### Claude's Discretion
- RPC 命名、标签页交互细节、迁移实现方式由实现决定。

</decisions>

<code_context>
## Existing Code Insights

### Reusable Assets
- `internal/storage/fs/database_store.go`：`DatabaseDoc` 原子读写。
- `internal/storage/index/sqlite_index.go`：`RebuildIndexFromDisk` 已投影 `databases_index` 与行。
- `src/components/database/DatabaseView.tsx`：现有 Table 渲染、TanStack 状态与列管理。
- `src/hooks/useWorkspace.ts`：事件订阅与查询失效模式。

### Established Patterns
- 服务方法写盘 → 更新索引 → 广播事件。
- 前端状态用 TanStack Query + 本地 useState。

### Integration Points
- `WorkspaceService` 新增视图方法；`src/mygo.ts` 重新生成。
- `DatabaseView` 顶部增加视图标签栏；`src/App.tsx` 传入当前数据库。

</code_context>

<specifics>
## Specific Ideas

- 视图标签右端提供“+ 添加视图”与视图设置的省略菜单。
- 删除只剩一个视图时应被拒绝（至少保留一个）。

</specifics>

<deferred>
## Deferred Ideas

- 视图共享/权限、跨库视图（后续）。
- 看板/日历/画廊渲染（Phase 8）。

</deferred>
