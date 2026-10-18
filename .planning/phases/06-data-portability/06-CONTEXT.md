# Phase 6: 数据便携与备份 - Context

**Gathered:** 2026-10-17
**Status:** Ready for planning

<domain>
## Phase Boundary

新增 Go 后端 `internal/export` 子系统，交付单页/子树/整库的 Markdown 与独立 HTML 导出、Markdown 导入为新页面，以及整库 ZIP 备份与校验恢复。所有批量操作在后台 goroutine 中执行并上报进度。本阶段不涉及数据库视图、编辑器新节点与多工作区。

</domain>

<decisions>
## Implementation Decisions

### 导出目标位置
- 生成物写入 `<用户主目录>/Downloads/MyGotion/` 下的时间戳目录；`mygo` 无原生文件对话框，UI 提供可编辑的绝对路径输入作为覆盖项，并在完成后显示实际路径。

### Markdown 映射
- 使用 GFM：标题/列表/任务列表/代码围栏/引用/表格/分割线/图片；Callout → `> [!NOTE]` 块引用；Toggle → `<details><summary>`；pageLink → `[[标题]]`；公式 → `$$`；Mermaid → ```mermaid 围栏。
- 每页 YAML frontmatter 写入 `id/title/created/updated/icon`；文件名去重采用 `Title.md`、`Title (1).md`。
- 资产在 ZIP 导出中统一放 `assets/<hash>.<ext>`，正文引用改写为相对路径；单文件 HTML 导出把图片内联为 data URI。

### 导入语义
- 使用 `github.com/yuin/goldmark` 解析，映射到原生块；未知语法降级为文本或代码围栏，绝不丢内容。
- 导入一律生成新 UUID，标题取首个 H1 或文件名；导入为选中页面（或根）的子页面。
- 图片保持原始链接（http(s) 或 data），不自动下载，避免离线语义被破坏。

### 备份与恢复
- 备份内容：`pages/`、`databases/`、`assets/`、`sync_config.json`；排除 `cache.db*`、`sync_meta.json`、`.sync-trash/`、冲突副本。
- 恢复：先解压到同级 staging 目录并校验（拒绝绝对路径、`..`、符号链接、非法 UUID 文件名），再暂停同步 → 原子替换三个目录 → 重建索引 → 恢复同步。
- 恢复入口接受用户输入的 zip 绝对路径（默认指向 Downloads），不做 base64 上传，避免大文件走 IPC。

### 进度与取消
- 单个 `TaskProgress` 事件 `{id, kind, percent, message}`；`StartExport/StartBackup/RestoreBackup` 返回 task id，后台执行；`CancelTask(id)` 尽力中断。

### Claude's Discretion
- 具体渲染器与解析器内部结构、HTML 内联样式细节、错误文案由实现决定。

</decisions>

<code_context>
## Existing Code Insights

### Reusable Assets
- `internal/storage/fs.PageStore` / `DatabaseStore`：读页面与数据库 JSON。
- `internal/storage/index.SQLiteIndex.ExtractPlainText`：纯文本抽取，可用于摘要。
- `internal/storage/server.AssetServer`：资产 URL 形如 `http://127.0.0.1:<port>/assets/<hash>.<ext>`。
- `internal/sync.SyncEngine`：`Start/Close` 生命周期；备份恢复时需要暂停。
- 前端 `src/components/sync/SyncSettingsModal.tsx`：模态框与表单模式参考。

### Established Patterns
- 所有服务方法在 `WorkspaceService` 上绑定，写路径先落盘再更新索引并广播事件。
- 前端数据访问全部走 TanStack Query，通知走 `events.*`。
- Go 测试使用 `t.TempDir()` + 真实 store/index。

### Integration Points
- `src/App.tsx` 顶部页面菜单与 `src/components/Sidebar.tsx` 工作区菜单新增导出/导入入口。
- `src/mygo.ts` 由 `bun run generate` 生成，需新增 ExportService 类型与方法。
- 备份/恢复直接影响同步引擎，须在恢复前排空进行中的同步。

</code_context>

<specifics>
## Specific Ideas

- 导出结果路径要可复制（只读文本框 + Copy 按钮）。
- 恢复前必须二次确认，明确“替换当前工作区数据”。

</specifics>

<deferred>
## Deferred Ideas

- 原生文件对话框（需 mygo 上游支持）。
- 逐页选择导出、PDF 导出。
- 评论与历史版本（后续里程碑）。

</deferred>
