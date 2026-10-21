# MyGotion

一个纯本地优先的 Notion 克隆桌面应用：块级文档编辑 + 多维表格数据库，数据以普通 JSON 文件存储在磁盘上，通过 WebDAV 或 GitHub 做增量同步。

基于 [`egoist/mygo`](https://github.com/egoist/mygo)（系统原生 Webview，无 cgo）构建，单个可执行文件，离线完全可用。

## 特性

- **块编辑器**：TipTap/ProseMirror 内核，Slash 菜单、块拖拽手柄、`[[页面链接]]` 与反向链接、Callout、折叠、分栏、同步块、目录、表格、代码块（语法高亮）、KaTeX 公式、Mermaid、书签/嵌入/PDF/音视频。
- **多维表格**：Table / Kanban / Calendar / Gallery 多视图，每视图独立筛选与排序并持久化，多属性类型（文本、数字、选项、日期、人员、复选框等）。
- **本地优先存储（方案 4）**：`pages/`、`databases/` 下的独立 JSON 文件是唯一真实数据源，SQLite 仅作投影索引与 FTS5 全文搜索缓存，可随时重建。
- **增量同步**：标准 WebDAV（坚果云、Nextcloud、Synology、自建）或 GitHub 仓库；三方比对（本地 / 远端 / 已同步状态），页面级冲突副本 `<id>.conflict-<device>-<ts>.json`，删除进回收站而非直接销毁，批量误删有防护。
- **数据可携带**：页面树 Markdown / HTML 导出、Markdown 导入为块、整库 zip 备份与恢复。
- **组织效率**：无限层级页面树、收藏、最近访问、多工作区切换、回收站、全局快速搜索。
- **跨平台**：Linux (GTK3 + WebKitGTK 4.1)、macOS (WKWebView)、Windows 10/11 (WebView2)；`CGO_ENABLED=0` 即可交叉编译。

## 技术栈

| 层 | 选型 |
|---|---|
| 桌面壳 / IPC | `egoist/mygo`（`mygo.Bind` 强类型绑定、`mygo.NewEvent` 事件总线） |
| 后端 | Go 1.27，六边形架构：`internal/domain`（实体、纯逻辑）+ `internal/ports` + `internal/adapters`（fs / sqlite / sync / export / asset）+ `internal/app`（用例） |
| 存储 | JSON 文件（SSOT）+ `modernc.org/sqlite`（纯 Go，FTS5 投影索引） |
| 同步 | `studio-b12/gowebdav` + GitHub Contents API |
| 前端 | React 19 + TypeScript + Tailwind CSS v4 + Vite 6，TipTap 3，TanStack Table / Query / Virtual，Radix UI，Zustand |

## 快速开始

前置：Go ≥ 1.27、[Bun](https://bun.sh)、Linux 需 `webkit2gtk-4.1` 开发库。

```sh
bun install          # 安装前端依赖
bun run dev          # mygo dev：Go 后端 + Vite HMR + 原生窗口
bun run build        # mygo build：嵌入前端产物，打包当前平台应用
bun run typecheck    # tsc --noEmit
go test ./...        # 后端测试
```

## 数据存放位置

- 工作区：默认 `~/.config/mygotion/workspaces.json` 记录，数据目录内含 `pages/`、`databases/`、`assets/`、`sync_meta.json`。
- 日志：`~/.local/share/mygotion/logs/`（轮转，不参与同步），可用 `MYGOTION_LOG_LEVEL` / `MYGOTION_LOG_FORMAT` 调整。

## 目录结构

```
main.go                 mygo 绑定与窗口启动
internal/domain         实体、值对象、纯业务规则
internal/ports          端口接口（存储、同步、导出、事件）
internal/adapters       fs / sqlite / sync / export / asset / mygoevents
internal/app            用例编排（页面、数据库、搜索、同步）
internal/bootstrap      依赖装配
src/components          编辑器、数据库视图、侧栏、设置、可携带性对话框
src/lib                 api / 主题 / 编辑器偏好 / 日志
```

## 已知边界

实时多人协同、Rollup/Formula/Relation 之类的高级数据库计算不在当前范围内——目标是个人的跨设备离线使用。

## 协议

MIT，见 [LICENSE](LICENSE)。
