# Phase 5: WebDAV 增量同步与冲突隔离 - Context

**Gathered:** 2026-10-17  
**Status:** Ready for planning  
**Mode:** Smart Discuss (Batch Acceptance)  

<domain>
## Phase Boundary

集成 WebDAV 同步引擎，支持服务配置与鉴权测试，基于防抖队列与三元组增量比对实现文件自动与手动双向同步，并提供页面级冲突副本隔离与资产队列同步。满足 requirements SYNC-01, SYNC-02, SYNC-03, SYNC-04, SYNC-05, SYNC-06。
</domain>

<decisions>
## Implementation Decisions

### 1. WebDAV 鉴权配置与连接诊断 (WebDAV Config & Connection Testing)
- **配置持久化**: WebDAV 访问地址（URL）、用户名（Username）、密码（Password）、远端根目录（Remote Path）保存在 `data/sync_config.json`。
- **自动初始化目录**: 连接建立后，客户端自动在远端根目录创建并核验 `pages/`、`databases/`、`assets/` 目录结构。
- **离线与重试策略**: 网络请求超时（默认 10s）或失败时，静默将状态切为 `offline` / `error`，不中断本地任何读写；采用指数退避重试（3s, 6s, 12s, 24s, 48s），网络恢复后自动恢复同步队列。
- **连通性测试**: 设置面板中提供 "Test Connection" 按钮，发送带有 5s 超时的 PROPFIND 请求，立即向用户反馈连通状态与延迟。

### 2. 双向增量同步与防抖机制 (Bidirectional Incremental Sync & Debouncing)
- **增量比对三元组**: 本地维护 `data/sync_meta.json` 记录每个文件的 `(hash, modTime, remoteETag)`，同步时比对远端文件列表，区分本地待上传、远端待拉取、冲突文件。
- **防抖触发**: 本地发生页面或数据库编辑保存后，防抖 3 秒触发自动后台同步；同时侧边栏和设置中提供 "Sync Now" 按钮随时触发立即同步。
- **双通道调度**:
  - 高优先级通道：JSON 页面文件（`pages/`）与数据库文件（`databases/`）单次请求毫秒级完成同步。
  - 低优先级通道：图片等二进制资产（`assets/`）通过后台单独协程队列并发上传下载，避免阻滞文档交互。
- **状态指示器**: 侧边栏底部提供状态指示 Pill：
  - `synced`: 绿色小圆点，展示上次同步成功时间。
  - `syncing`: 蓝色旋转加载图标。
  - `offline`: 灰色小圆点，离线状态。
  - `error`: 红色叹号，点击可查看错误详情并重试。

### 3. 页面级冲突副本隔离机制 (Conflict Copy Generation & Isolation)
- **冲突判定**: 当本地文件自上次同步后已被修改（本地修改时间 > 上次同步时间），而远端该文件的 ETag 或修改时间也已被其他设备更新时，判定为双向冲突。
- **副本隔离策略**: 零破坏性保护原则：
  1. 将远端最新版本拉取并更新为主文件 `data/pages/<id>.json`，同步刷新 SQLite 索引与编辑器。
  2. 将本地未同步版本复制为独立冲突文件 `data/pages/<id>.conflict-<device>-<timestamp>.json`，更新本地 SQLite 树并作为冲突副本挂载在侧边栏。
- **设备标识**: 设备标识采用 `os.Hostname()` 配合 4 位哈希码（如 `mbp-a1b2` 或 `linux-omarchy`）。
- **用户通知**: 触发冲突后，向前端广播 `sync_conflict` 事件，弹出通知提示用户产生了冲突副本，用户可在侧边栏对比两者并按需整理。
</decisions>

<code_context>
## Existing Code Insights

- **WebDAV Client**: 技术栈已选定 `github.com/studio-b12/gowebdav`，具备成熟的 RFC 4918 支持与 Digest/Basic 鉴权。
- **Storage Subsystems**:
  - `internal/storage/fs/page_store.go`: 页面原子文件写入。
  - `internal/storage/fs/database_store.go`: 数据库原子文件写入。
  - `internal/storage/fs/asset_store.go`: 本地附件存储。
- **Sync Engine Architecture**: 可在 `internal/sync/` 包中实现 `SyncEngine`、`SyncConfig`、`SyncState`，并集成进 `WorkspaceService`。
- **Frontend IPC**: `WorkspaceService` 暴露 `GetSyncConfig`, `SaveSyncConfig`, `TestWebDAVConnection`, `TriggerSync`, `GetSyncStatus`。
</code_context>

<specifics>
## Specific Ideas

- 设置模态框 `SyncSettingsModal.tsx` 用于输入 WebDAV 配置、执行连接测试与手动同步。
- 侧边栏底部集成同步状态指示器组件 `SyncStatusBadge.tsx`。
</specifics>

<deferred>
## Deferred Ideas

- 实时 WebSocket 多人协同（留待后续团队版里程碑，V1 专注于端到端 WebDAV 增量同步）。
</deferred>
