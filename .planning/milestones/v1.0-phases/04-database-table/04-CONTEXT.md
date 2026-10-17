# Phase 4: V1 简易多维表格数据库 - Context

**Gathered:** 2026-10-17  
**Status:** Ready for planning  
**Mode:** Smart Discuss (Batch Acceptance)  

<domain>
## Phase Boundary

交付 Notion 风格的 Database Table 视图，支持文本、数字、单选、日期、复选框多字段类型，基于 SQLite 投影实现毫秒级排序与条件筛选，并支持行记录展开为独立子页面。满足 requirements DATA-01, DATA-02, DATA-03, DATA-04, DATA-05, DATA-06。
</domain>

<decisions>
## Implementation Decisions

### 1. 数据持久化与 SQLite 投影模型 (Database Persistence & SQLite Projection)
- **存储模型**: Database 实体存储在 `data/databases/<id>.json`（包含 id, title, columns schema, rowIds 拓扑），行记录作为带有 `databaseId` 的 PageDoc（包含 properties 和 blocks）存储在 `data/pages/<id>.json`。
- **SQLite 投影结构**: `databases_index`（id, title, columns_json, updated_at）与 `database_rows`（id, database_id, properties_json, sort_order, updated_at），使用 SQLite `json_extract` 支持多列高效排序与条件筛选。
- **字段类型支持**: V1 阶段支持五种基础字段类型：
  - `text`: 单行/多行文本
  - `number`: 数值输入
  - `select`: 单选下拉（带预设颜色标签）
  - `date`: 日期时间选择
  - `checkbox`: 布尔勾选框
- **Schema 维护**: 在数据库元数据中动态管理 Column Definitions，新增列、列改名、删除列时原子写盘并同步更新 SQLite 投影。

### 2. Table 表格视图渲染与交互 (Table View UX & Interactions)
- **表格渲染引擎**: 采用 `@tanstack/react-table` 提供无头状态机，自定义 Tailwind CSS 单元格渲染器，支持水平滚动、表头点击排序及行高自适应。
- **行内编辑交互**: 点击或双击单元格直接激活行内编辑（文本输入框、数字输入框、选择器、日期选择器、复选框），失去焦点（blur）或回车自动防抖保存调用 Go IPC。
- **新建与删除行**: 表格最底部常驻 `+ New` 快捷建行按钮，每行末尾提供操作菜单（删除行、复制行）。
- **复合过滤**: 工具栏提供 "Filter" 控件，支持基于字段类型配置规则（如 `Contains`, `Equals`, `Is Checked`），即时筛选可见行。

### 3. 行记录展开为独立子页面 (Row-to-Page Details & Navigation)
- **展开触发**: 悬浮或聚焦行第一列（Title 列）时显示 `Open` 按钮，点击在全页视图中打开该行记录。
- **属性面板与正文**: 展开的记录页面上方渲染键值对属性编辑器（Properties Panel），下方嵌入 TipTap 块级富文本编辑器，正文与表格字段独立保存。
- **第一列双向同步**: 记录的第一列与对应 PageDoc 的 title 字段完全双向绑定。
- **导航返回**: 顶部面包屑显示 `< [Database Name] / [Row Title]`，点击数据库名称一键返回主表格。
</decisions>

<code_context>
## Existing Code Insights

- **SQLite WAL Pool**: `internal/storage/index/sqlite_index.go` 支持扩展新表结构 `databases_index` 与 `database_rows`。
- **TanStack Suite**: 项目已依赖 `@tanstack/react-query`，可无缝安装引入 `@tanstack/react-table`。
- **TipTap Block Editor**: `src/components/editor/Editor.tsx` 可直接复用于展开后的单条记录页面正文编辑。
- **Navigation State**: `src/App.tsx` 的 `selectedPageId` 可根据打开的是标准 Page 还是 Database 视图切换主画布视图渲染。
</code_context>

<specifics>
## Specific Ideas

- 创建 `src/components/database/DatabaseView.tsx` 作为全页数据库 Table 视图。
- 创建 `src/components/database/PropertyCell.tsx` 封装不同字段类型（text, number, select, date, checkbox）的展示与行内编辑。
- 在 `internal/storage/service.go` 中提供 `CreateDatabase`, `GetDatabase`, `UpdateDatabaseColumns`, `CreateDatabaseRow`, `UpdateRowProperty`, `GetDatabaseRows`。
</specifics>

<deferred>
## Deferred Ideas

- 关联属性（Relation / Rollup）：多表关联留待 V2 阶段。
- 看板视图（Board/Kanban）与日历视图（Calendar）：留待后续里程碑。
</deferred>
