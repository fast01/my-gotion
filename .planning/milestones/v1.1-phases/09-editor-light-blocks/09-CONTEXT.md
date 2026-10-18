# Phase 9: 编辑器进阶块 — Schema 守卫与轻量节点 - Context

**Gathered:** 2026-10-17
**Status:** Ready for planning

<domain>
## Phase Boundary

先建立跨版本安全网（页面 schema 版本 + 未知节点原样保留），再交付轻量/容器节点：`@` 页面与日期提及、目录、书签/嵌入、PDF/视频/音频、2–5 分栏。重型节点（KaTeX、Mermaid、同步块）留给 Phase 10。

</domain>

<decisions>
## Implementation Decisions

### Schema 版本与未知节点
- `PageDoc` 增加 `schemaVersion`（缺失视为 1，当前版本 1）；保存时由前端显式上报。
- 编辑器加载前把不认识的节点替换为 `unknownBlock`（atom，`attrs.raw` 保存原始 JSON）；保存前再原样还原。这样老客户端保存不会丢数据，且无需动态 schema。
- 若文档 schemaVersion 高于当前客户端，顶部显示一次性只读提示，但仍允许编辑已知节点。

### 提及
- 使用 `@tiptap/extension-mention`，`@` 触发；页面提及 `{type:'page', id, label}`，日期提及 `{type:'date', date, label}`；复用现有 suggestion 基础设施。
- Go 侧把页面提及写入 `page_links`，反向链接可见。

### 目录
- 自定义 `tableOfContents` 节点；从当前文档标题生成条目，点击滚动到对应标题（标题节点加稳定 anchor id）。

### 书签与嵌入
- `bookmark` 与 `embed` atom 节点，属性 `{url, title, description, icon}`；插入弹窗由用户填写标题/描述，**不做后台抓取**；缺元数据时降级为普通链接。
- `embed` 仅允许 http(s)，渲染为沙箱 iframe；不支持的站点降级为链接卡片。

### 媒体
- `pdf`/`video`/`audio` atom 节点，`src` 为本地资产 URL；通过本地 asset server 流式播放，PDF 用 iframe 嵌入。
- 插入走现有 `uploadAsset`，成功后创建节点。

### 分栏
- 自定义 `columnList`/`column` 节点（`column+`），2–5 列；CSS flex 布局，窄窗口（<720px）折叠为单列；每列可放任意块。

### Claude's Discretion
- 节点属性命名、NodeView 拆分、TOC 滚动实现、iframe sandbox 属性细节。

</decisions>

<code_context>
## Existing Code Insights

### Reusable Assets
- `src/components/editor/extensions.ts`：扩展注册与 Slash 菜单数据源。
- `src/components/editor/PageLinkNode.tsx` + `pageLinkSuggestion.ts`：inline atom + suggestion 模式，可直接复用于 mention。
- `src/components/editor/SlashCommandMenu.tsx`、`Editor.tsx`、`hooks/useAutoSave.ts`。
- `internal/storage/index/sqlite_index.go`：`ExtractPlainText` 与 `page_links` 投影。

### Established Patterns
- 节点存 TipTap JSON；保存走 `savePageContent`。
- 上传资产：`WorkspaceService.uploadAsset(name, base64)` 返回资产 URL。

### Integration Points
- `Editor.tsx` 负责加载/保存时的 schema 转换。
- `service.go` 的 `SavePageContent` 增加 schemaVersion 形参；索引器扩展新节点文本与链接。
- `src/mygo.ts` 重新生成。

</code_context>

<specifics>
## Specific Ideas

- Slash 菜单分组：Basic / Media / Advanced。
- 未知块卡片显示原始节点类型名与“只读”标识。

</specifics>

<deferred>
## Deferred Ideas

- 自动抓取链接元数据（离线优先，不做）。
- 提及通知/未读（无协作模型）。

</deferred>
