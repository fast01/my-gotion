# Phase 8: 进阶数据库视图渲染 - Context

**Gathered:** 2026-10-17
**Status:** Ready for planning

<domain>
## Phase Boundary

在 Phase 7 的保存视图之上交付看板、日历、画廊三种渲染器，全部复用同一 TanStack Table 行模型与该视图的筛选/排序。看板拖拽改值并写入分数排序；日历按日期分量解析；画廊展示卡片。本阶段不做新字段类型、关联或公式。

</domain>

<decisions>
## Implementation Decisions

### 共享行模型
- 三种视图共用 `DatabaseView` 的筛选/排序结果；不各自复制查询逻辑。
- 视图渲染器通过 `ViewTabs` 的 `view.type` 选择；切换不改变数据。

### 看板
- 按 Select 列分组；列顺序 = 选项顺序，末尾附“无状态”列（含空值与已删除选项）。
- 跨列拖拽调用 `UpdateDatabaseRowProperty` 改值；列内排序使用行页面已有的 `SortOrder` 作为分数索引（新方法 `UpdateDatabaseRowOrder`），仅改写被拖动行。
- 使用 `@dnd-kit/core` + `@dnd-kit/sortable`；拖拽期间暂停该视图的远端刷新。

### 日历
- 月网格（周一为首日），按 Date 列取值；`YYYY-MM-DD` 一律按日期分量解析，禁止 `new Date(string)` 的 UTC 语义。
- 无日期行进入独立区域；点击某天可创建带该日期的新行；拖拽改期在本阶段可选，若实现必须走同一日期解析。

### 画廊
- 卡片展示标题 + 封面 + 可见属性徽标；封面优先取 `coverColumnId` 指定列的文本 URL/资产路径，缺失时使用令牌渐变。

### 依赖
- 安装 `@dnd-kit/core`、`@dnd-kit/sortable`、`@tanstack/react-virtual`（仅看板列与画廊使用虚拟化）。

### Claude's Discretion
- 组件拆分、虚拟化阈值、拖拽视觉反馈由实现决定。

</decisions>

<code_context>
## Existing Code Insights

### Reusable Assets
- `src/components/database/DatabaseView.tsx`：TanStack 表格、筛选、排序、列管理。
- `src/components/database/PropertyCell.tsx`：属性渲染。
- Phase 7 的 `ViewTabs` 与 `viewState.ts`。

### Established Patterns
- 服务写盘 → 索引 → 事件；前端 Query 失效重拉。

### Integration Points
- `DatabaseView` 根据 `view.type` 分派到 `views/KanbanView.tsx`、`CalendarView.tsx`、`GalleryView.tsx`。
- `WorkspaceService` 增加 `UpdateDatabaseRowOrder`。

</code_context>

<specifics>
## Specific Ideas

- 看板卡片拖拽后保持滚动位置与筛选状态。
- 日历当天高亮，月份切换有明确按钮。

</specifics>

<deferred>
## Deferred Ideas

- 日历周视图、时间轴视图。
- 卡片封面自定义上传。
- 看板泳道（二级分组）。

</deferred>
