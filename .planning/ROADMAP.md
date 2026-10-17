# Roadmap: MyGotion

## Overview

MyGotion 是一个基于 `egoist/mygo` 构建的纯本地、高响应度 Notion 克隆桌面应用。路线图从建立桌面底座与方案4（独立文件+SQLite投影）存储核心开始，逐层推进至 Block 富文本编辑交互、工作区组织与 FTS5 全文搜索、多维表格 Database 视图，最终闭环交付 WebDAV 增量同步引擎与冲突隔离机制。每个阶段均以垂直 MVP 模式切片演进，确保每个阶段均产出可测试、可感知的端到端功能。

## Phases

- [x] **Phase 1: 桌面骨架与方案4存储底座** - 搭建 MyGo 桌面底座、IPC 桥接、方案4独立 JSON 存储与 SQLite WAL 投影索引层、无限页面树 CRUD 与主题。 (completed 2026-10-17)
- [x] **Phase 2: Block 块级富文本编辑引擎** - 集成 TipTap 2 无头核心，交付核心 Block 套件、`/` 指令菜单、Block 悬浮手柄拖拽与 IME 防抖持久化。 (completed 2026-10-17)
- [x] **Phase 3: 工作区组织、本地资产与全文检索** - 页面树拖拽重构、`data/assets/` 附件流式协议、基于 SQLite FTS5 的 `Cmd+K` 全局秒级搜索。 (completed 2026-10-17)
- [x] **Phase 4: V1 简易多维表格数据库** - 多维表格 Table 视图组件、常用字段类型、基于 SQLite 的毫秒级排序与条件筛选、行记录展开独立页面。 (completed 2026-10-17)
- [x] **Phase 5: WebDAV 增量同步与冲突隔离** - WebDAV 服务配置自测、防抖自动增量同步、双优先级资产同步、页面级冲突副本隔离机制。 (completed 2026-10-17)

---

## Phase Details

### Phase 1: 桌面骨架与方案4存储底座

**Goal**: 搭建 MyGo 桌面框架与 Vite+React 前端工程骨架，建立零 cgo 编译环境；实现方案4文件持久化（原子写入）与 SQLite WAL 投影索引层（`pages_index` 拓扑树），交付基础页面树管理。
**Mode:** mvp
**Depends on**: Nothing (first phase)
**Requirements**: CORE-01, CORE-02, CORE-03, CORE-04, WORK-01, WORK-02, WORK-05
**Success Criteria** (what must be TRUE):
  1. 应用在桌面成功启动，原生窗口渲染正常，内存占用低于 100MB，Go ↔ React 强类型 IPC 通信正常。
  2. 新建、重命名、删除页面均以原子方式写入独立 JSON 文件（`data/pages/<id>.json`），并同步投影至本地 SQLite `cache.db`。
  3. 侧边栏可浏览无限递归层级页面树，并支持明亮/暗黑/跟随系统主题切换。
  4. 触发“重建索引”可从磁盘独立 JSON 文件完整还原 SQLite 投影数据，保证容灾可靠性。

**Plans**: 2/2 plans complete

Plans:
**Wave 1**
- [x] 01-01: 搭建 MyGo 桌面基础框架、Vite + React 19 + Tailwind CSS v4 模板与 Go ↔ TS 类型生成，配置 TanStack Query 响应式缓存桥接。

**Wave 2** *(blocked on Wave 1 completion)*
- [x] 01-02: 实现方案4存储引擎（原子 JSON 读写器、SQLite 投影索引器、页面树 CRUD RPC 与侧边栏 UI）。

### Phase 2: Block 块级富文本编辑引擎

**Goal**: 基于 TipTap 2 搭建 ProseMirror 无头块级富文本编辑环境，交付标准 Block 套件、Notion 级 Slash 指令菜单与块手柄拖拽重排。
**Mode:** mvp
**Depends on**: Phase 1
**Requirements**: EDIT-01, EDIT-02, EDIT-03, EDIT-04, EDIT-05, EDIT-06, EDIT-07, EDIT-08, EDIT-10
**Success Criteria** (what must be TRUE):
  1. 用户可流畅编辑段落、各级标题（H1-H3）、待办复选框、无序/有序列表、代码块（语法高亮+一键复制代码）、引用块与 Callout 高亮块。
  2. 用户输入 `/` 可弹出模糊搜索指令面板并可通过键盘上下键及 Enter 快速插入目标 Block。
  3. 用户悬浮任意 Block 左侧显示 6 点操作手柄（`:::`），支持拖拽调整上下顺序及呼出删除/转换菜单。
  4. 中文输入法（IME）输入流畅，无跳字、断字或未保存丢失问题，编辑内容自动防抖持久化至当前页面 JSON。

**Plans**: 2/2 plans complete

Plans:
**Wave 1**
- [x] 02-01: 集成 TipTap 编辑器内核与核心 Block 扩展组件（段落、标题、列表、代码高亮、Callout、行内格式）。

**Wave 2** *(blocked on Wave 1 completion)*
- [x] 02-02: 实现 Notion 交互质感（`/` 指令弹窗、6点手柄悬浮与指针拖拽重排、IME 保护与防抖保存）。

### Phase 3: 工作区组织、本地资产与全文检索

**Goal**: 实现侧边栏页面拖拽排序与嵌套结构重组，建立 `data/assets/` 独立附件存储与本地流式协议，集成基于 SQLite FTS5 的全局毫秒级快速检索。
**Mode:** mvp
**Depends on**: Phase 2
**Requirements**: WORK-03, WORK-04, EDIT-09
**Success Criteria** (what must be TRUE):
  1. 用户可在侧边栏自由拖拽调整页面顺序与层级树状嵌套，更新自动同步至 JSON 结构与 SQLite 索引。
  2. 用户可在文档中插入本地图片，图片自动哈希化存入 `data/assets/` 并以独立流式协议正常渲染。
  3. 用户按下 `Cmd+K` 或 `Ctrl+P` 唤出全局检索框，输入关键词即可在 50ms 内搜出包含该关键词的所有页面标题与 Block 正文段落并点击直达。

**Plans**: 2/2 plans complete

Plans:
- [x] 03-01: 侧边栏页面树拖拽排序与嵌套（@dnd-kit）及本地资产独立管理（图片插入与流式加载）。
- [x] 03-02: SQLite FTS5 全文搜索索引管道构建与 `Cmd+K` 快速检索弹窗 UI。

### Phase 4: V1 简易多维表格数据库

**Goal**: 交付 Notion 风格的 Database Table 视图，支持文本、数字、单选、日期、复选框多字段类型，基于 SQLite 投影实现毫秒级排序与条件筛选，并支持行记录展开为独立子页面。
**Mode:** mvp
**Depends on**: Phase 3
**Requirements**: DATA-01, DATA-02, DATA-03, DATA-04, DATA-05, DATA-06
**Success Criteria** (what must be TRUE):
  1. 用户可在工作区创建内嵌或全页 Database Table，并能新增与配置不同类型字段（Text, Number, Select, Date, Checkbox）。
  2. 用户可在表格中行内直接新增与编辑记录，数据持久化于 `data/databases/<id>.json` 并投射至 SQLite。
  3. 用户可点击表头进行升降序排序，以及添加复合条件进行即时行级过滤。
  4. 用户可将任意一行记录作为独立子页面打开，在其中使用完整的 Block 编辑器编写详细内容。

**Plans**: 2/2 plans complete

Plans:
- [x] 04-01: Database 核心数据结构、SQLite JSON 投影表与前端 TanStack Table + TanStack Virtual 视图组件开发（无头列定义、行编辑与万行虚拟滚动）。
- [x] 04-02: 表格排序、过滤算法对接与行记录作为独立子页面打开功能。

### Phase 5: WebDAV 增量同步与冲突隔离

**Goal**: 集成 WebDAV 同步引擎，支持服务配置与鉴权测试，基于防抖队列与三元组增量比对实现文件自动与手动双向同步，并提供页面级冲突副本隔离与资产队列同步。
**Mode:** mvp
**Depends on**: Phase 4
**Requirements**: SYNC-01, SYNC-02, SYNC-03, SYNC-04, SYNC-05, SYNC-06
**Success Criteria** (what must be TRUE):
  1. 用户可在设置弹窗中配置 WebDAV 地址、账号密码并点击测试连接成功。
  2. 文档编辑后 3–5 秒自动防抖上传，或点击“立即同步”按钮完成与远程 WebDAV 服务器的双向增量拉取与推送。
  3. 状态栏实时显示同步状态（已同步、同步中、离线、错误），网络断开时本地正常读写且无报错卡死。
  4. 两个设备离线各自编辑同一页面后同步，自动生成 `<id>.conflict-<device>-<timestamp>.json` 冲突副本，双方修改均完整保留无数据丢失。
  5. 图片等二进制附件通过独立通道增量同步至 WebDAV 的 `assets/` 目录，不阻塞普通 JSON 文档的快速同步。

**Plans**: 2/2 plans complete

Plans:
- [x] 05-01: 基于 `gowebdav` 构建 WebDAV 客户端引擎、配置管理界面与连通性自测。
- [x] 05-02: 增量比对与自动防抖同步器、冲突副本隔离机制、双优先级资产同步队列与状态徽标。

---

## Progress

**Execution Order:**
Phases execute in numeric order: 1 → 2 → 3 → 4 → 5

| Phase | Plans Complete | Status | Completed |
|-------|----------------|--------|-----------|
| 1. 桌面骨架与方案4存储底座 | 2/2 | Complete    | 2026-10-17 |
| 2. Block 块级富文本编辑引擎 | 2/2 | Complete    | 2026-10-17 |
| 3. 工作区组织、本地资产与全文检索 | 2/2 | Complete    | 2026-10-17 |
| 4. V1 简易多维表格数据库 | 2/2 | Complete    | 2026-10-17 |
| 5. WebDAV 增量同步与冲突隔离 | 2/2 | Complete    | 2026-10-17 |
