# Roadmap: MyGotion — Milestone v1.1 能力补齐

**Milestone:** v1.1 能力补齐
**Phases:** 6–11（延续 v1.0 的 1–5）
**Baseline:** commit `5c0ee26`（回收站、反向链接、页面图标/封面、表格排序/筛选/列管理、三方同步对账已具备，本里程碑不重复实现）

## Overview

v1.1 在已稳定的方案 4 基线上补齐 Notion 克隆最常用的生产力能力：数据可携带、数据库多视图、进阶编辑块与组织效率。所有能力都必须保持同一条架构红线——磁盘 JSON 是唯一真实数据源，SQLite 只是可丢弃、可重建的投影；新能力只能是既有同步文档中的增量字段、TipTap 节点与本地索引行，绝不引入带独立生命周期的同步实体。

阶段顺序遵循四条依赖原则：**数据便携先行**（纯增量、无迁移，并为后续阶段提供往返测试夹具与安全网）；**保存视图 schema 先于任何新视图渲染器**（一次 `user_version = 2` 迁移同时服务视图、收藏、模板与最近访问）；**未知节点守卫先于任何新编辑器节点**，且轻量节点先于 KaTeX/Mermaid/同步块这一批重型节点；**多工作区放最后**，因为它会重定数据根、SQLite 句柄、资产服务与同步引擎，使前面所有阶段的路径假设失效。

## Phases

- [x] **Phase 6: 数据便携与备份** - Go 后端流式 Markdown/HTML 导出、Markdown 导入为新页面、整库 ZIP 备份与校验恢复，全程后台进度。
- [x] **Phase 7: 数据库保存视图与视图管理** - 数据库文档内的命名视图定义、视图 CRUD 与标签页、设备本地 UI 状态分层、失效条件清理。
- [x] **Phase 8: 进阶数据库视图渲染** - 看板、日历、画廊三种渲染器共用同一行模型，含分数排序、日期契约与未分组兜底。
- [x] **Phase 9: 编辑器进阶块 — Schema 守卫与轻量节点** - 未知块保留与 schema 版本、@提及、目录、书签/嵌入、PDF/音视频、分栏。
- [x] **Phase 10: 编辑器进阶块 — 重型与同步块** - 离线 KaTeX、惰性加载且净化的 Mermaid、带环检测的同步块。
- [x] **Phase 11: 组织效率与多工作区** - 收藏、最近访问、页面模板，以及带原子拆解的多工作区创建与切换。

---

## Phase Details

### Phase 6: 数据便携与备份

**Goal**: 新增 Go 后端 `internal/export` 子系统，以流式方式交付单页/子树/整库的 Markdown 与独立 HTML 导出、Markdown 导入为新页面（全新 UUID）、以及写入同步数据根之外的整库 ZIP 备份与校验恢复（staging → 校验 → 原子替换 → 重建索引），所有批量任务在后台执行并上报进度。
**Mode:** mvp
**Depends on**: Nothing（v1.0 Phase 5 已完成）
**Requirements**: PORT-01, PORT-02, PORT-03, PORT-04, PORT-05, PORT-06, PORT-07
**Success Criteria** (what must be TRUE):
  1. 导出单页 Markdown 在外部编辑器（Obsidian/VS Code）中打开时，YAML frontmatter 字段完整，正文图片通过相对 `./assets/<hash>.<ext>` 正常显示。
  2. 导出页面子树或整个工作区为 ZIP，目录结构镜像页面层级且每个资产只打包一次；将该 ZIP 重新导入后块结构与图片内容仍等价（往返夹具通过）。
  3. 导出单页 HTML 可在浏览器中独立打开并完整呈现块内容，无需启动编辑器或网络。
  4. 工作区备份写入同步数据根之外；恢复时含 `../` 或绝对路径的恶意 ZIP 被拒绝并给出明确错误，合法 ZIP 原子替换现有数据、重建索引后应用可正常使用。
  5. 大工作区导出/导入/备份/恢复期间窗口保持可交互并显示阶段进度，不出现“无响应”，导入不会静默覆盖同标题页面。
**Pitfalls to avoid**（`.planning/research/PITFALLS.md`）:
  - Pitfall 1：Markdown/HTML 保真度损失、资产相对路径失效、导入 ID 冲突与父链成环 → 显式 GFM 映射、资产随包导出、导入一律铸造新 UUID。
  - Pitfall 2：Zip Slip 与主线程阻塞、恢复中途失败 → 路径清洗与前缀校验、staging + 原子交换、goroutine 进度事件；备份绝不写入同步根。
  - 性能陷阱：整棵树读入内存 → 逐文件流式写入 zip；安全陷阱：资产服务目录穿越。
**Research flag**: `@tiptap/markdown` v3 自定义节点序列化、数据库在工作区导出中的表示（frontmatter+GFM 表或 JSON sidecar）需在计划期确认。
**Plans**: 2/2 plans complete

### Phase 7: 数据库保存视图与视图管理

**Goal**: 在 `DatabaseDoc` 内引入命名视图定义（类型、筛选、排序、分组、可见列）与视图 CRUD RPC，落地 `PRAGMA user_version = 2` 投影迁移（`database_views` 等）；前端提供视图标签页、保存/重命名/删除、默认视图，并把当前活动视图、列宽与临时搜索严格留在设备本地；删除列或选项时级联清理失效条件并在渲染前防御性归一化。
**Mode:** mvp
**Depends on**: Phase 6
**Requirements**: DATA-07, DATA-11, DATA-12
**Success Criteria** (what must be TRUE):
  1. 同一数据库可保存多个命名视图，各自保留筛选、排序与可见列；重启应用后定义仍在，同步到另一设备后视图定义一致。
  2. 切换视图标签、调整列宽、输入临时搜索不会修改数据库 JSON，也不产生同步流量或冲突副本。
  3. 删除被某个保存视图引用的列或选项后，该视图仍能打开：失效条件被清空或以可见提示标出，用户可一键清除，页面不白屏。
  4. 可设置默认视图，打开数据库时自动进入；当前选中的视图与列宽只在当前设备生效。
**Pitfalls to avoid**:
  - Pitfall 3：把临时 UI 状态写进同步文档 → 双层状态分离，仅在显式保存视图配置时落盘。
  - Pitfall 4：删除列/选项后遗留孤儿筛选与排序 → Go 侧级联清理 + 前端防御性归一化。
  - 性能/安全：视图归一化不得每次击键全量重算；迁移必须能由 JSON 全量重建验证。
**Plans**: 2/2 plans complete

### Phase 8: 进阶数据库视图渲染

**Goal**: 在已持久化的视图定义之上交付看板（按 Select 分组、拖拽改值）、日历（按 Date 列、月份导航、无日期区）与画廊（封面卡片）三种渲染器，全部复用同一 TanStack Table 行模型；看板排序使用分数 `sortOrder` 实现单行 O(1) 写入。
**Mode:** mvp
**Depends on**: Phase 7
**Requirements**: DATA-08, DATA-09, DATA-10
**Success Criteria** (what must be TRUE):
  1. 看板按 Select 列分组成列，卡片跨列拖拽即修改该行属性，组内拖拽仅重写被移动的那一行，其他行文件不变；空值或已删除选项的卡片稳定落在“未分组/无状态”列。
  2. 日历按月导航并展示落在当天的行；同一 `YYYY-MM-DD` 日期值在不同时区打开都显示同一天，无日期的行出现在独立区域。
  3. 画廊以卡片展示行，可选封面列与属性徽标正常呈现，行编辑后卡片即时更新。
  4. 在三种视图与 Table 之间切换保持各自配置与滚动位置可用，大数据量下拖拽与编辑不产生明显卡顿或整表重渲染。
**Pitfalls to avoid**:
  - Pitfall 4：缺失分组列/选项导致运行时异常 → 始终渲染兜底分组与逐卡片错误边界。
  - Pitfall 5：`new Date("YYYY-MM-DD")` 造成时区偏移 → 严格按日期分量解析，永不使用时间戳语义。
  - Pitfall 6：稠密整数排序导致 O(N) 写入与同步冲突 → 分数排序 + 精度耗尽时的空闲重排 + 确定性 tie-break。
  - UX/性能：拖拽期间抑制远端刷新、看板列虚拟化、卡片与单元格 memo 化。
**Research flag**: 日历拖拽/改期交互与 `@dnd-kit` 集成形态需短 spike；`@dnd-kit`、`@tanstack/react-virtual` 当前未安装，须显式加入。
**Plans**: 2/2 plans complete

### Phase 9: 编辑器进阶块 — Schema 守卫与轻量节点

**Goal**: 先落地 `PageDoc.schemaVersion` 与 `unknownBlock` 兜底节点（未知节点只读呈现且原样回写；schema 更高时给出只读提示），再交付轻量/容器节点：`@` 页面与日期提及、目录、书签/嵌入、PDF/视频/音频、2–5 分栏。
**Mode:** mvp
**Depends on**: Phase 8
**Requirements**: EDIT-11, EDIT-12, EDIT-13, EDIT-14, EDIT-15, EDIT-16
**Success Criteria** (what must be TRUE):
  1. 含 v1.1 新节点的页面在缺少这些节点的旧客户端中打开时不崩溃、不丢内容：未知块显示“不支持，请升级”只读卡片，保存后原始 JSON 完整保留；遇到更高 schema 版本时出现非破坏性提示。
  2. 输入 `@` 可检索并插入页面或日期提及，页面提及渲染为行内 chip、点击可跳转，并在目标页反向链接中出现。
  3. 目录块列出当前页面标题并可点击滚动定位，标题改名后锚点仍有效。
  4. 从 URL 插入书签/嵌入块时展示本地保存的标题/描述/图标，无元数据时降级为普通链接且不发起后台抓取；PDF、视频、音频从本地资产服务流式播放并可拖动进度。
  5. 分栏块支持 2–5 列并保存布局，窗口变窄时自动折叠为单列且内容不丢失。
**Pitfalls to avoid**:
  - Pitfall 7：旧客户端剥离未知节点 → 守卫与兜底节点必须先于任何新节点合入，且非破坏性序列化经过 v1.0 schema 反序列化测试。
  - TOC 锚点漂移、iframe 未沙箱化、资产服务目录穿越、粘贴时静默丢内容。
**Plans**: 2/2 plans complete

### Phase 10: 编辑器进阶块 — 重型与同步块

**Goal**: 以代码分割与惰性加载交付离线 KaTeX 行内/块公式与 Mermaid 图表（`securityLevel: 'strict'` + DOMPurify SVG 净化），并实现以独立规范文档存储、带祖先环检测与查询失效传播的同步块。
**Mode:** mvp
**Depends on**: Phase 9
**Requirements**: EDIT-17, EDIT-18, EDIT-19
**Success Criteria** (what must be TRUE):
  1. 行内 `$..$` 与块级 `$$..$$` 公式离线渲染；输入非法 TeX（如 `\frac{1}{`）显示行内错误状态，文档仍可继续编辑且编辑器不崩溃。
  2. Mermaid 块在本地渲染，禁用脚本与 `javascript:` 链接；无图表的页面不加载 Mermaid/KaTeX 代码，应用冷启动体积与 v1.1 前无明显膨胀。
  3. 编辑任意一个同步块实例，其余引用实例随之更新；把同步块嵌入其自身祖先链时给出“检测到循环引用”提示并停止递归；保存只写规范块文档，不改写引用页面。
**Pitfalls to avoid**:
  - Pitfall 8：KaTeX/Mermaid 打包膨胀、SVG 注入 XSS、公式语法错误拖垮编辑器 → 动态 `import()`、严格模式 + DOMPurify、`throwOnError: false` + Error Boundary。
  - Pitfall 9：同步块无限递归与级联更新风暴 → 规范化存储、祖先 ID 集合检测、保存来源守卫与定向查询失效。
**Research flag**: 同步块传播需对照 `mygo` 事件总线与 TanStack Query 失效机制验证；DOMPurify SVG profile 行为需实测。
**Plans**: 2/2 plans complete

### Phase 11: 组织效率与多工作区

**Goal**: 交付收藏（同步字段 + 侧栏置顶区）、设备本地最近访问（`cache.db` LRU，绝不写入同步文件）、页面模板（深拷贝并递归重铸 UUID），最后以原子拆卸/重建顺序实现多工作区注册表、创建/重命名/切换、每工作区独立数据根/索引/资产/WebDAV 配置，并把既有 `./data` 迁移为默认工作区。
**Mode:** mvp
**Depends on**: Phase 10
**Requirements**: WORK-06, WORK-07, WORK-08, WORK-09
**Success Criteria** (what must be TRUE):
  1. 用户可星标页面，星标页出现在侧栏置顶区并在重启后保留；取消星标即移出。
  2. “最近访问”按访问时间列出页面，仅存于本机；连续浏览 20 个页面不会修改任何页面 JSON 或 `sync_meta.json`，也不触发同步。
  3. 可将页面保存为模板并从模板新建页面：新页面的每个块、行与资产引用都获得新标识，编辑新页面不会影响模板。
  4. 可创建、重命名并切换多个工作区，各自拥有独立数据根、索引、资产与 WebDAV 配置；切换后旧工作区的同步、写入与资产请求完全停止，界面不出现跨工作区的页面、搜索结果或图片。
  5. 升级后既有 `./data` 自动迁入默认工作区，页面、数据库、资产与同步配置无丢失。
**Pitfalls to avoid**:
  - Pitfall 10：工作区切换时同步引擎/SQLite/资产服务句柄泄漏到新工作区 → 严格按“停止同步 → 关闭并 flush SQLite → 重定各 store 与资产服务 → 打开新索引 → 启动新同步 → 清空 React Query 缓存”的顺序原子切换。
  - Pitfall 11：导航写入同步元数据造成同步抖动 → 最近访问只落本地 `cache.db`，收藏仅在显式星标时写页面字段。
  - Pitfall 12：模板浅拷贝导致标识冲突与资产链接泄漏 → 递归重铸 UUID，显式标记模板并从常规树/搜索中隔离。
**Research flag**: 拆卸顺序需对照当前 `WorkspaceService.Close()`/rehydrate 与同步引擎内部实现验证；默认工作区迁移需要可回滚路径与真实 v1.0 数据演练。
**Plans**: 2/2 plans complete

---

## Progress

**Execution Order:**
Phases execute in numeric order: 6 → 7 → 8 → 9 → 10 → 11

| Phase | Plans Complete | Status | Completed |
|-------|----------------|--------|-----------|
| 6. 数据便携与备份 | 2/2 | Complete | 2026-10-18 |
| 7. 数据库保存视图与视图管理 | 2/2 | Complete | 2026-10-18 |
| 8. 进阶数据库视图渲染 | 2/2 | Complete | 2026-10-18 |
| 9. 编辑器进阶块 — Schema 守卫与轻量节点 | 2/2 | Complete | 2026-10-18 |
| 10. 编辑器进阶块 — 重型与同步块 | 2/2 | Complete | 2026-10-18 |
| 11. 组织效率与多工作区 | 2/2 | Complete | 2026-10-18 |
