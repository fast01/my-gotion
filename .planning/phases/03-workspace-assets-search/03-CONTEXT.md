# Phase 3: 工作区组织、本地资产与全文检索 - Context

**Gathered:** 2026-10-17  
**Status:** Ready for planning  
**Mode:** Smart Discuss (Batch Acceptance)  

<domain>
## Phase Boundary

实现侧边栏页面拖拽排序与嵌套结构重组，建立 `data/assets/` 独立附件存储与本地流式协议，集成基于 SQLite FTS5 的全局毫秒级快速检索。满足 requirements WORK-03, WORK-04, EDIT-09。
</domain>

<decisions>
## Implementation Decisions

### 1. 侧边栏拖拽重组与排序交互 (Sidebar Drag-and-Drop & Nesting)
- **视觉反馈**: 拖拽时显示高亮指示线（同级插入）与半透明蓝色高亮框（移入成为子级节点）。
- **层级深度**: 理论无深度上限（采用递归组件渲染），在超过 6 层时增加适当横向缩进上限防文本过窄挤压。
- **更新策略**: 前端先行乐观更新页面树并重新计算 `sortOrder` 和 `parentId`，通过 `WorkspaceService.movePage(id, newParentId, newSortOrder)` 原子落盘 JSON 与 SQLite 投影索引，若失败自动回滚。
- **展开折叠**: 折叠状态持久化于本地存储，拖入页面成为子节点时目标父节点自动展开。

### 2. 本地资产存储与图片协议流式加载 (Local Assets & Custom Image Protocol)
- **存储与命名**: 附件以 `sha256(content).ext` 格式写入独立目录 `data/assets/`，避免重复存储与跨操作系统文件名编码问题。
- **Webview 加载通道**: Go 后端启动轻量安全 Loopback HTTP 流式服务（绑定 127.0.0.1 随机可用端口），通过 `http://127.0.0.1:<port>/assets/<hash>.<ext>` 提供本地流式预览并附带 CORS 标头，保证跨平台 WebKit/WebView2 兼容性。
- **插入交互**: 支持三种图片插入方式：Slash 指令菜单选择本地图片、直接将图片文件拖放至编辑器画布、剪贴板截图直接 Ctrl+V 粘贴。
- **资产留存**: V1 阶段资产采用只增不删策略，保留完整资产附件以利于离线安全性及后续 WebDAV 增量同步。

### 3. 基于 SQLite FTS5 的 Cmd+K 全局快速搜索 (FTS5 Quick Search & Cmd+K)
- **快捷键与弹窗**: 监听全局快捷键 `Cmd+K` (macOS) 与 `Ctrl+P` / `Ctrl+K` (Linux/Windows)，唤起居中 cmdk 模态弹窗，背景提供毛玻璃遮罩。
- **索引维护**: 在页面创建、重命名、正文保存（`SavePageContent`）时实时同步更新 SQLite `pages_fts` 全文索引表；`RebuildIndex` 时支持全量重建 FTS5 虚表。
- **排序与高亮**: 匹配结果按“标题匹配 > 正文段落匹配”权重排序，正文匹配截取命中关键词前后 40 字符上下文，并在前端加粗高亮关键词。
- **导航直达**: 键盘上下键选定按 Enter 或鼠标点击，即刻加载并切换至目标页面并关闭搜索面板。
</decisions>

<code_context>
## Existing Code Insights

- **SQLite Projection**: `internal/storage/index/sqlite_index.go` 管理 `pages_index` 表，具备事务与 WAL 并发模式。可在初始化时 `CREATE VIRTUAL TABLE IF NOT EXISTS pages_fts USING fts5(id UNINDEXED, title, content)`.
- **Atomic File Store**: `internal/storage/fs/page_store.go` 已经稳定运行，可在同级管理 `data/assets/` 附件目录与哈希写入。
- **TipTap Extensions**: `src/components/editor/extensions.ts` 可引入 `@tiptap/extension-image` 并结合自定义 ImageNode 或直接配置图片插入命令。
- **Sidebar Tree**: `src/components/Sidebar.tsx` 已有基础树状渲染，可引入 `@dnd-kit/core` 或原生拖拽事件处理同级与跨级拖拽。
- **Command Palette**: `src/components/editor/SlashCommandMenu.tsx` 已成功使用 `cmdk`，全局搜索模态框可直接复用成熟的 `cmdk` 体验。
</code_context>

<specifics>
## Specific Ideas

- 全局搜索弹窗 `GlobalSearchModal` 作为顶层模态框挂载于 `App.tsx`。
- 资产服务 `AssetService` 提供 `UploadAsset(name string, data []byte) (string, error)` 与 `GetAssetURL(hash string) string`。
- `WorkspaceService` 增加 `MovePage(id string, newParentID string, newSortOrder float64) error`。
</specifics>

<deferred>
## Deferred Ideas

- 资产垃圾回收（GC）：根据当前各页面 JSON 实际引用的资产列表扫描删除未引用孤儿文件（留待后续维护阶段或专有运维指令）。
</deferred>
