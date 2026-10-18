# Phase 11: 组织效率与多工作区 - Context

**Gathered:** 2026-10-17
**Status:** Ready for planning

<domain>
## Phase Boundary

交付收藏、设备本地最近访问、页面模板，以及在运行期安全切换的多工作区。本阶段不改变同步协议，不引入协作。

</domain>

<decisions>
## Implementation Decisions

### 收藏
- `PageDoc.Starred bool`，随页面 JSON 同步；索引增加 `starred` 列；侧栏新增“收藏”分区，点击星标切换。

### 最近访问
- 仅本地：`cache.db` 新增 `recent_pages(page_id, accessed_at)`，上限 50，页面加载时记录；绝不写入页面 JSON 或 `sync_meta.json`。缓存丢失只是丢失历史，可接受。

### 模板
- `PageDoc.IsTemplate bool`；模板从页面树与全局搜索中排除，侧栏有“模板”分区。
- `SaveAsTemplate(pageID)`：深拷贝子树（页面 + 块），标题追加 “(template)”。
- `CreateFromTemplate(templateID, parentID)`：递归重建所有页面 ID、数据库行 ID、`pageLink` 目标（仅当目标在模板子树内则重映射，否则移除链接但保留文字）、`syncedBlock` 保留同一 syncId（共享内容是有意为之）。

### 多工作区
- 注册表 `~/.config/mygotion/workspaces.json`：`{activeId, items:[{id,name,path,createdAt}]}`；首次启动把现有 `./data` 以绝对路径注册为 “Default”，**不移动文件**（避免破坏已有 WebDAV 路径与同步基线）。
- 新工作区位于 `~/.local/share/mygotion/workspaces/<id>/`。
- `WorkspaceService.SwitchWorkspace(id)` 在全局锁内按固定顺序拆卸：暂停同步 → 关闭同步引擎 → 关闭 SQLite → 关闭资产服务 → 重设 store/dbStore/syncConfig/syncEngine/index/assetServer → 重建索引 → 广播 `workspace_switched`。失败则回滚到原工作区。
- 前端切换后清空 TanStack 缓存并回到空视图。

### Claude's Discretion
- 注册表文件结构细节、并发保护方式、模板命名。

</decisions>

<code_context>
- `WorkspaceService` 字段（store/index/assetServer/dbStore/syncEngine）目前构造后不再变化。
- `main.go` 传入 `./data`。
- 侧栏 `Sidebar.tsx` 已有分区与菜单模式。
- `internal/export/backup.go` 已有深拷贝/树遍历可参考。

### Integration Points
- 服务新增 `StarPage/ToggleStar`、`RecordPageAccess`、`ListRecentPages`、`SaveAsTemplate`、`CreateFromTemplate`、`ListTemplates`、`ListWorkspaces`、`CreateWorkspace`、`RenameWorkspace`、`SwitchWorkspace`。
- 前端：侧栏分区、页面头部星标按钮、模板菜单、工作区切换器。

</code_context>

<specifics>
## Specific Ideas

- 最近访问用相对时间显示（“刚刚 / 3 分钟前”）。
- 工作区切换器显示每个工作区所在路径，便于用户确认数据位置。

</specifics>

<deferred>
## Deferred Ideas

- 工作区级别的加密与配额。
- 跨工作区搜索。

</deferred>
