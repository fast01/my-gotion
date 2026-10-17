# MyGotion

## What This Is

一个基于 egoist/mygo 构建的纯本地、高响应度 Notion 克隆桌面应用。核心专注于 Block 树文档编辑与基础多维表格（Database）视图，数据完全存储在本地，并通过 WebDAV 协议进行安全、增量的跨设备多端同步。

## Core Value

离线可用、数据自主可控的块级文档与数据库体验，结合零冲突风险的 WebDAV 文件级无缝增量同步。

## Current Milestone: v1.1 能力补齐

**Goal:** 在已稳定的方案 4 基线上，补齐 Notion 克隆最常用的生产力能力：数据可携带、数据库多视图、进阶编辑块与组织效率。

**Target features:**
- 数据便携与备份：页面树 Markdown/HTML 导出、Markdown 导入为块、整库 zip 备份与恢复
- 数据库进阶视图：看板（按 Select 分组）、日历（按 Date）、画廊（卡片），每库多视图与视图内筛选/排序持久化
- 编辑器进阶块：嵌入/书签/PDF/音视频、目录（TOC）、分栏、同步块、@提及、公式（KaTeX）、Mermaid
- 组织效率：页面模板、收藏、最近访问、多工作区切换

## Requirements

### Validated

- v1.0 Core Release（2026-10-17）：MyGo 桌面骨架、原生 Block 编辑引擎与 Slash 菜单、无限层级页面树、方案 4 存储（JSON SSOT + SQLite 投影）、基础 Table 视图、WebDAV 增量同步与冲突副本
- 基线修复（2026-10-17，`5c0ee26`，不在 v1.0 归档指标内）：行属性落盘与索引重建、同步三方比对与可恢复删除传播、回收站、页面图标/封面、`[[双链]]`与反向链接、数据库排序/筛选/列管理、表格与折叠块、Toast 与冲突提示

### Active

- [ ] 数据便携与备份：页面树 Markdown/HTML 导出、Markdown 导入为块、整库 zip 备份与恢复
- [ ] 数据库进阶视图：看板、日历、画廊，多视图保存与筛选/排序持久化
- [ ] 编辑器进阶块：嵌入/书签/PDF/音视频、目录、分栏、同步块、@提及、公式、Mermaid
- [ ] 组织效率：页面模板、收藏、最近访问、多工作区切换

### Out of Scope

- 实时多光标多人协同（如在线多人协同房间）— 优先满足个人跨设备异步离线使用，降低服务器依赖
- 复杂 Database 高级计算（Rollup、Formula 公式引擎、Relation 关联属性）— 牵涉索引与求值模型，留待独立里程碑
- 强制在线账号系统 — 保持纯本地运行，不绑定任何专属云端服务
- 嵌入式 Git 裸仓库同步 — 避免非程序员用户的 Git 冲突心智负担与 WebDAV 对象损坏风险

## Context

- **技术生态**：`egoist/mygo` 是新兴的轻量级 Go 跨平台桌面框架，调用系统原生 Webview (macOS WKWebView, Linux WebKitGTK, Windows WebView2)，无须 cgo 即可实现跨平台交叉编译。
- **存储拓扑**：采用“独立文档存储 + 本地 SQLite 投影索引缓存（方案4）”，磁盘文件作为唯一真实数据源（Single Source of Truth），SQLite 作为高速查询与全文搜索投影层。
- **同步模型**：WebDAV 文件级增量同步，针对可能产生的多端并发写入，采用页面级冲突副本机制（`<id>.conflict-<device>.json`），绝不破坏整个数据库。

## Constraints

- **Tech Stack**: 后端使用 Go (mygo 框架，无 cgo，使用 pure Go 的 `modernc.org/sqlite`)；前端使用 React + TypeScript + Tailwind CSS + Vite，核心框架集成 TanStack 家族（Table、Query、Virtual）与 TipTap 2。
- **Compatibility**: 跨主流操作系统 (Linux GTK3, macOS, Windows 10/11)。
- **Network**: 完全离线优先，网络断开时不影响任何读写操作，恢复网络后自动增量同步。

## Key Decisions

| Decision | Rationale | Outcome |
|----------|-----------|---------|
| 桌面框架选用 egoist/mygo | 轻量原生 Webview、无 cgo 跨平台构建、Go 与前端强类型自动绑定 | — Pending |
| 存储架构选用方案4（独立文档文件 + SQLite 投影） | 保证 WebDAV 文件级同步稳健无锁，同时满足 Notion Database 毫秒级 SQL 过滤与查询需求 | — Pending |
| 首期同步协议以标准 WebDAV 为主 | 兼容坚果云、Nextcloud、自建 WebDAV 等主流私有云，且可抽象 StorageProvider 接口未来对接 GitHub | — Pending |
| 前端栈采用 React + Tailwind + Vite | 生态最成熟，富文本编辑器与 UI 组件库沉淀丰富，利于高质量交互快速交付 | — Pending |
| 附件独立存放于 assets 目录 | 避免富文本 JSON/数据库体积膨胀，保持同步切片轻量 | — Pending |
| 前端路线明确选用 Web (React) 坚决弃用 Go Native UI | Notion 级 Block 编辑、富文本排版、选区与复杂 CJK IME 输入法在 Go Native 缺乏成熟底层支持，自研成本极高；MyGo 原生系统 Webview 仅需 50-70MB 内存，兼顾高性能与完整现代生态 | — Pending |
| 前端核心集成 TanStack (Table / Query / Virtual) | 无头多维表格状态机（TanStack Table）与虚拟滚动（Virtual）原生支撑 Notion Database 视图；TanStack Query 配合 MyGo 事件总线实现毫秒级响应式缓存与自动失效重拉 | — Pending |

## Evolution

This document evolves at phase transitions and milestone boundaries.

**After each phase transition** (via `/gsd-transition`):
1. Requirements invalidated? → Move to Out of Scope with reason
2. Requirements validated? → Move to Validated with phase reference
3. New requirements emerged? → Add to Active
4. Decisions to log? → Add to Key Decisions
5. "What This Is" still accurate? → Update if drifted

**After each milestone** (via `/gsd:complete-milestone`):
1. Full review of all sections
2. Core Value check — still the right priority?
3. Audit Out of Scope — reasons still valid?
4. Update Context with current state

---
*Last updated: 2026-10-17 after starting milestone v1.1*
