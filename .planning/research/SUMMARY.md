# Project Research Summary

**Project:** MyGotion  
**Domain:** Local-First Block-Based Workspace & Database System (Notion Alternative)  
**Researched:** 2026-10-15  
**Confidence:** HIGH  

---

## Executive Summary

MyGotion 是一个以纯本地优先（Local-First）、极低资源占用、零供应商锁定为核心的 Notion 克隆桌面应用。技术底座选定为 **`egoist/mygo`**（利用各操作系统原生 Webview：macOS WKWebView、Linux WebKitGTK 4.1、Windows WebView2，辅以 `purego` 实现全平台 `CGO_ENABLED=0` 交叉编译），内存开销仅为 50–70MB（较传统 Electron 动辄 500MB–1.5GB 降低近一个数量级），启动近乎毫秒级。

在存储与同步机制上，项目采纳经过深度权衡的**方案 4（独立文档存储 + 本地 SQLite 投影索引缓存）**：磁盘上的独立 JSON 文件（`data/pages/<id>.json`、`data/databases/<id>.json`）构成不可变、防锁定的单一数据真实源（SSOT）；Go 后端内置纯 Go 版 **`modernc.org/sqlite`** 作为只读/加速投影引擎，负责工作区页面拓扑树、多维表格（Database）属性毫秒级过滤排序与 FTS5 全文搜索。数据同步采用成熟的文件级 **WebDAV** 协议（基于 `github.com/studio-b12/gowebdav`），结合三元组（ETag、Content-Length、ModTime）增量检测与页面级非破坏性冲突副本隔离，彻底杜绝单库锁死与数据损坏风险。

前端采用 **React 19 + TypeScript + Tailwind CSS v4 + Vite 6**，富文本编辑引擎选型为基于 ProseMirror 的无头框架 **TipTap 2**，实现 Notion 级 Block 块结构、`/` 快捷指令菜单、块级拖拽重排与内嵌表格组件。

---

## Key Findings

### Recommended Stack

- **桌面底座**: `egoist/mygo` (^0.3.3) — 原生 Webview 渲染，全平台零 cgo 编译，强类型 Go ↔ TS 双向通信与事件总线。
- **存储与索引**: 独立 JSON 文件（持久化 SSOT）+ `modernc.org/sqlite` (^v1.59.0，纯 Go，WAL 模式，内置 FTS5 与 JSON1 扩展）。
- **编辑内核**: `TipTap` (`@tiptap/react` ^2.27.0) — 无头 ProseMirror 封装，原生支持自定义 React NodeView（Callout、代码高亮、内嵌 Database Table）、`@tiptap/suggestion` 快捷指令。
- **WebDAV 同步**: `github.com/studio-b12/gowebdav` (^v0.10.0) — 支持标准 RFC 4918、流式传输、Basic/Digest 认证；预留 `StorageProvider` 接口供未来扩展。
- **前端 UI 与交互**: Tailwind CSS v4、Radix UI 无头组件、`cmdk` 指令面板、`@dnd-kit` 指针拖拽、`zustand` 客户端瞬态状态，以及 **TanStack 全家桶**（`@tanstack/react-table` 提供无头多维表格状态机，`@tanstack/react-query` 桥接 Go IPC 缓存与自动失效重拉，`@tanstack/react-virtual` 保证万行表格 60fps 虚拟滚动）。

### Expected Features

**必备基线 (Table Stakes):**
- **无限层级页面树**: 侧边栏无限嵌套、创建子页面、拖拽重命名与删除。
- **核心 Block 块套件**: 段落、H1-H3 标题、Todo 待办复选框、无序/有序列表、代码块（高亮+复制）、引用、高亮 Callout、分割线、本地图片。
- **Notion 交互质感**: `/` Slash 快捷指令弹窗、Block 悬浮操作手柄（`:::`）及拖拽重排、快捷键（`Cmd+B`、`Cmd+K`、`Cmd+Shift+L`）。
- **V1 Database Table 视图**: 基础多维表格、自定义列字段类型（文本、数字、单选标签、日期、复选框）、行内编辑、单列排序与简单多条件过滤。
- **WebDAV 增量同步**: 服务器配置与连通性自测、3-5 秒防抖自动同步、手动立即同步、常驻状态徽标（已同步/同步中/离线/错误）。
- **本地独立资产管理**: 附件统一收拢至 `data/assets/<sha256>.<ext>`，由专用轻量级协议直接流式加载。

**差异化亮点 (Differentiators):**
- 50MB 级轻量冷启动与原生丝滑度。
- 磁盘明文 JSON 结构，任何时刻均可迁移或备份，不锁死在黑盒二进制中。
- 纯 Go 零 cgo 单二进制打包分发，单机部署零外部依赖。

**明确排除反特性 (Anti-Features V1):**
- 复杂的在线多人实时协同光标房间（网络门槛高，背离离线个人工具定位）。
- 复杂公式（Formula）与跨库 Rollup 汇总（增加阶段风险，排入 V2）。
- 强制在线注册与云端账号体系。

### Architecture Approach

- **分层拓扑**:
  1. `Storage Layer`: `data/pages/*.json` 与 `data/assets/*` 真实文件存储。
  2. `Projection Layer`: `cache.db` (SQLite)，单协程工作通道监听文件写入，更新 `pages_index`、`database_rows` 与 `fts_blocks`。
  3. `Sync Engine`: `gowebdav` 增量比对，双优先级队列（文档 JSON 优先，二进制 Asset 次级），写抑制表避免监听乒乓循环。
  4. `RPC & Event Bus`: `mygo.Bind` 暴露 `WorkspaceService`、`DocumentService`、`DatabaseService`、`SyncService`、`AssetService`。
  5. `React Frontend`: Zustand 驱动 UI 状态，TipTap 托管编辑视图，TanStack Query 处理异步数据投影。

### Critical Pitfalls

1. **WebDAV 服务端异构与协议黑洞**:
   - 坚果云、Nextcloud、Nginx 对 `Depth: infinity`、尾随斜杠及 ETag 响应各异。
   - **防范**: 严格只使用 `Depth: 1` 目录遍历，统一 URL 规范化，采用 `(ETag, Content-Length, ModTime)` 三元联合比对，绝不依赖远程文件锁（LOCK）。
2. **多端并发与文件监听乒乓风暴**:
   - WebDAV 同步落盘触发本地 `fsnotify`，误当本地编辑再次回传，陷入死循环。
   - **防范**: 引入内存 `SyncSuppressionSet` 写入抑制标记；冲突采用终端重命名 `<id>.conflict-<device>-<timestamp>.json`，杜绝递归冲突。
3. **SQLite WAL 锁与并发冲突**:
   - `modernc.org/sqlite` 并发读写容易触发 `SQLITE_BUSY`。
   - **防范**: 开启 `PRAGMA journal_mode = WAL;`，写操作由单 Worker 串行执行，设置 `busy_timeout = 5000`，提供一键“重建索引”保底机制。
4. **Block 编辑器 IME 与光标跳变**:
   - React 重新渲染或 ProseMirror 外部受控更新导致中文输入法（IME）断字、光标跳跃。
   - **防范**: 编辑器采用非受控状态管理，挂载 IME `isComposing` 状态锁，页面卸载与窗口关闭时强制同步 `flush()` 待存缓冲区。
5. **Webview 资源加载跨域限制**:
   - Linux WebKitGTK 拦截 `file://` 访问。
   - **防范**: Go 侧注册自定义协议或本地 Loopback 端口提供图片流。

---

## Implications for Roadmap

建议采用 6 个循序渐进的阶段：

### Phase 1: 桌面骨架与存储核心 (Foundation & Scheme 4 Core)
- **目标**: 搭建 MyGo 桌面框架与 Vite+React 前端工程骨架，建立零 cgo 编译环境；实现 Scheme 4 文件持久化（原子写入）与 SQLite WAL 投影索引层（`pages_index` 拓扑树）。
- **产出**: 具备窗口管理、Go ↔ TS 强类型 IPC、基本页面树 CRUD 的本地桌面应用。
- **规避坑点**: 解决 SQLite 并发锁与原子文件写入防损坏。

### Phase 2: Block 块级富文本编辑引擎 (Editor Core & Interaction)
- **目标**: 集成 TipTap 与 Tailwind CSS，实现段落、H1-H3、Todo 列表、代码块（语法高亮）、引用、Callout、图片等常用 Block；实现 `/` Slash 快捷指令弹窗与 Block 拖拽手柄。
- **产出**: 高保真 Notion 级文档编辑体验，文档实时保存至对应页面 JSON。
- **规避坑点**: 防范 IME 中文输入法断字、光标跳变与导航未保存丢失。

### Phase 3: 工作区组织、资产协议与全文检索 (Workspace, Assets & Search)
- **目标**: 完善无限层级页面树拖拽排序与嵌套，注册 Go 端本地 Assets 资产流式加载协议，集成 SQLite FTS5 全文搜索（`Cmd+K` 快速检索页面与块正文）。
- **产出**: 支持图文混排、快速页面跳转与全局搜索的高效工作区。
- **规避坑点**: 解决 Linux Webview 跨域加载本地图片失败问题。

### Phase 4: V1 简易多维表格数据库 (Table Database View)
- **目标**: 实现基础 Table 数据库视图，支持自定义列属性（Text、Number、Select、Date、Checkbox），利用 SQLite JSON1 扩展实现毫秒级排序与条件筛选。
- **产出**: Notion 标志性 Database Table 体验，数据持久化于 `data/databases/<id>.json`。
- **规避坑点**: 杜绝全表扫描性能陷阱，利用 SQLite 索引加速属性聚合。

### Phase 5: WebDAV 增量同步引擎与冲突隔离 (WebDAV Sync Engine)
- **目标**: 接入 `gowebdav`，实现服务器配置与鉴权测试，建立 3-5 秒防抖自动同步机制，实现三元增量检测与双优先级队列；处理页面级冲突副本生成与状态指示。
- **产出**: 稳健的跨设备数据同步，离线可用、联网自愈。
- **规避坑点**: 杜绝 WebDAV 服务器差异断连、监听乒乓风暴与大附件阻塞文本同步。

### Phase 6: 跨平台适配、端到端验证与发布打包 (Cross-Platform Polish & Packaging)
- **目标**: 在 Linux、macOS、Windows 三大平台上验证 Webview 兼容性（字体、快捷键、菜单、拖拽）；测试异常断网、强制退出等容灾恢复；配置 `mygo build` 打包发布脚本。
- **产出**: 全平台可分发应用包（Linux 归档包、macOS DMG、Windows EXE 安装包）。
- **规避坑点**: 解决跨平台路径与 Unicode NFC 编码差异。

---

## Confidence Assessment

| Area | Confidence | Notes |
|------|------------|-------|
| **Stack** | HIGH | `egoist/mygo`、`modernc.org/sqlite`、`TipTap` 与 `gowebdav` 均经过深入代码与官方文档验证，零 cgo 与原生 Webview 可行性确凿。 |
| **Features** | HIGH | 需求边界清晰，V1 明确聚焦单人本地块编辑、基础多维表格与 WebDAV 同步，排除了高风险协同和公式。 |
| **Architecture** | HIGH | 方案 4（文件 SSOT + SQLite 投影）经架构推演，完美兼顾 WebDAV 文件增量同步与数据库 SQL 算力。 |
| **Pitfalls** | HIGH | 涵盖了 WebDAV 服务端差异、Webview 平台怪癖、并发锁、输入法光标等核心难点，均给出落地对策。 |

**Overall confidence:** HIGH

---

## Sources

### Primary (HIGH confidence)
- `https://github.com/egoist/mygo` — MyGo 官方文档、绑定规范与架构源码
- `https://tiptap.dev/docs/editor/introduction` — TipTap 2 核心指南与 NodeView 规范
- `https://modernc.org/sqlite` — 纯 Go SQLite 实现文档与 FTS5 支持
- `https://github.com/studio-b12/gowebdav` — Go WebDAV 客户端 RFC 4918 接口规范

---
*Research completed: 2026-10-15*  
*Ready for roadmap: yes*
