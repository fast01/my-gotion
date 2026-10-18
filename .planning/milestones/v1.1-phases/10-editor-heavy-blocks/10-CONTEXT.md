# Phase 10: 编辑器进阶块 — 重型与同步块 - Context

**Gathered:** 2026-10-17
**Status:** Ready for planning

<domain>
## Phase Boundary

交付离线公式（KaTeX 行内/块级）、Mermaid 图表（严格安全模式 + SVG 净化 + 惰性加载）与同步块（独立规范文档、祖先环检测、编辑传播）。本阶段不新增其它块类型。

</domain>

<decisions>
## Implementation Decisions

### 公式
- 使用 `@tiptap/extension-mathematics` + `katex`；CSS 与字体本地打包，`throwOnError: false`；非法 TeX 显示行内错误状态，不抛异常。
- 行内 `$..$`、块级 `$$..$$` 输入规则；点击公式可编辑源码。

### Mermaid
- `mermaid` 通过动态 `import()` 加载，仅在页面含 mermaid 节点时拉取；`securityLevel: 'strict'`；渲染结果经 DOMPurify（SVG profile）净化后注入；渲染失败显示错误文本 + 源码，不破坏文档。

### 同步块
- 规范内容存 `data/synced/<id>.json`（`{id, blocks, updatedAt}`），作为第 4 个同步目录加入 WebDAV 同步集与备份。
- 页面中的 `syncedBlock` 节点只存 `{syncId}`；渲染时从 Go 读取规范内容；编辑任一实例保存后广播 `synced_block_updated`，其余实例重新拉取。
- 保存前做祖先检测：规范内容递归展开时若包含自身（直接或间接），拒绝并提示“检测到循环引用”。
- 只写规范文档，不改写引用页面，避免多页写入风暴。

### 性能
- KaTeX/Mermaid 均为懒加载 chunk；无对应节点时不加载。

### Claude's Discretion
- DOMPurify 配置、Mermaid 主题、同步块 NodeView 结构。

</decisions>

<code_context>
## Existing Code Insights

- `src/components/editor/extensions.ts`、`CodeBlockNode`、`editor.css` 提供节点与样式模式。
- `internal/sync/folder.go` 的 `syncedFolders` 是同步集定义；`internal/export/backup.go` 的包含/排除规则。
- `WorkspaceService` 事件与 `PageUpdated` 模式。
- `src/mygo.ts` 由生成器维护。

### Integration Points
- 新增 `fs.SyncedBlockStore`、服务方法、事件；同步集增加 `synced`。
- 编辑器新增 `MathInline/MathBlock/Mermaid/SyncedBlock` 节点与 NodeView。

</code_context>

<specifics>
## Specific Ideas

- Mermaid 块默认显示“图表”与“源码”切换。
- 同步块卡片显示“同步块”标识与跳转到规范内容所在页？

</specifics>

<deferred>
## Deferred Ideas

- 同步块嵌套展示多个实例的差异高亮。
- 图表导出 PNG/SVG。

</deferred>
