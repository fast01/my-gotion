<!-- GSD:project-start source:PROJECT.md -->

## Project

**MyGotion**

一个基于 egoist/mygo 构建的纯本地、高响应度 Notion 克隆桌面应用。核心专注于 Block 树文档编辑与基础多维表格（Database）视图，数据完全存储在本地，并通过 WebDAV 协议进行安全、增量的跨设备多端同步。

**Core Value:** 离线可用、数据自主可控的块级文档与数据库体验，结合零冲突风险的 WebDAV 文件级无缝增量同步。

### Constraints

- **Tech Stack**: 后端使用 Go (mygo 框架，无 cgo，使用 pure Go 的 `modernc.org/sqlite`)；前端使用 React + TypeScript + Tailwind CSS + Vite，核心框架集成 TanStack 家族（Table、Query、Virtual）与 TipTap 2。
- **Compatibility**: 跨主流操作系统 (Linux GTK3, macOS, Windows 10/11)。
- **Network**: 完全离线优先，网络断开时不影响任何读写操作，恢复网络后自动增量同步。

<!-- GSD:project-end -->

<!-- GSD:stack-start source:research/STACK.md -->

## Technology Stack

## Recommended Stack

### Core Technologies

| Technology | Version | Purpose | Why Recommended |
|------------|---------|---------|-----------------|
| **`egoist/mygo`** | `^0.3.3` | Desktop application shell, OS window management, native Webview embedding, Go ↔ TS IPC bridge | Ultra-lightweight native webview framework (WKWebView on macOS, WebView2 on Windows, WebKitGTK 4.1 on Linux). Achieves 50–70MB idle RAM (vs 400MB–1GB in Electron/Chromium). Zero-cgo architecture via `purego` allows effortless cross-compilation with `CGO_ENABLED=0`. Provides strongly typed Go-to-TypeScript code generation (`mygo generate`), synchronous main-thread event loops, and native window decoration handling. |
| **`modernc.org/sqlite`** | `^v1.59.0` | Local projection caching, multi-dimensional database table filtering/sorting, FTS5 full-text search index | 100% pure Go port of SQLite (via ccgo) with **zero cgo required** (`CGO_ENABLED=0`). Preserves MyGo's single-binary cross-compilation promise. FTS5 full-text search extension and JSON functions (`json_extract`) are compiled in by default. Excellent WAL (Write-Ahead Logging) concurrency for sub-millisecond query execution. |
| **`React` & `TypeScript`** | `^19.0.0` / `^5.8.0` | Frontend UI runtime and static type verification | Industry standard for complex desktop GUI engineering. Essential for rich-text block editors, reactive sidebar tree rendering, and high-performance virtualized database tables. Seamless integration with MyGo's generated `src/mygo.ts` client. |
| **`TipTap`** (`@tiptap/react`, `@tiptap/core`, `@tiptap/pm`) | `^2.27.0` | Headless, modular block editor core | Built on the battle-tested ProseMirror engine without ProseMirror's low-level boilerplate. Headless architecture allows 100% custom styling via Tailwind CSS. First-class support for custom React NodeViews (enabling custom blocks for Callouts, Code Blocks with syntax highlighting, and inline Database Table Views), Notion-like `/` slash command suggestion menus (`@tiptap/suggestion`), and reliable JSON tree serialization matching MyGotion's Scheme 4 document format. |
| **`github.com/studio-b12/gowebdav`** | `^v0.10.0` | WebDAV client engine for incremental remote synchronization | Actively maintained, battle-tested Go WebDAV client (used in enterprise storage tools and sync agents). Native support for standard RFC 4918 methods, `ReadDir`, streaming `ReadStream`/`WriteStream`, Basic and Digest authentication, and granular HTTP timeout configuration. Cleanly abstracts file operations to match Go's `os.FileInfo` interfaces. |
| **`Tailwind CSS v4`** (`@tailwindcss/vite`) | `^4.0.0` | Utility-first styling system | The latest generation of Tailwind CSS, natively integrated as a high-performance Vite plugin without separate PostCSS configuration. Instant build and HMR times, CSS variable theming for dark/light mode switching, and precise utility classes for Notion-grade typography and density. |
| **`Vite`** | `^6.0.0` | Frontend bundler and local development server | Sub-second HMR during development orchestrated by `mygo dev`. Produces optimized, tree-shaken static assets in `dist/` that `mygo build` embeds directly into the compiled Go binary. |

### Supporting Libraries

| Library | Version | Purpose | When to Use |
|---------|---------|---------|-------------|
| **`@tiptap/starter-kit`** | `^2.27.0` | Standard formatting suite | Powers standard rich text formatting: Bold, Italic, Strike, Code, Blockquote, BulletList, OrderedList, Heading (H1–H3), and HorizontalRule. |
| **`@tiptap/extension-task-list` & `@tiptap/extension-task-item`** | `^2.27.0` | Interactive Todo checkboxes | Provides Notion-style task items with toggleable checkbox state, nested indentation, and markdown shortcut `[] `. |
| **`@tiptap/extension-placeholder`** | `^2.27.0` | Contextual editor hints | Displays Notion-style placeholders (e.g., `"Press '/' for commands..."` or `"Untitled"`) on empty blocks and titles without polluting the data model. |
| **`@tiptap/suggestion`** | `^2.27.0` | Slash command (`/`) trigger utility | Hooks into character input to detect `/`, calculating popover anchor coordinates for the slash command menu. |
| **`@tiptap/extension-code-block-lowlight` & `lowlight`** | `^2.27.0` / `^3.3.0` | Syntax highlighted code blocks | Renders code blocks with automatic or manual syntax highlighting (JavaScript, Go, Python, JSON, CSS, Markdown, etc.) inside the editor. |
| **`@dnd-kit/core` & `@dnd-kit/sortable`** | `^6.3.0` / `^10.0.0` | Pointer-based drag-and-drop toolkit | Used for block drag handles (`:::`) reordering and sidebar page tree drag-and-drop nesting. Bypasses erratic native HTML5 drag-and-drop quirks in Linux WebKitGTK and macOS WKWebView. |
| **`cmdk`** | `^1.0.4` | Accessible, unstyled command palette | Powers the Slash Command menu (`/`) and Global Quick Search modal (`Cmd+K` / `Ctrl+P`) with instant fuzzy filtering and keyboard navigation. |
| **`@radix-ui/react-*`** (`dialog`, `dropdown-menu`, `popover`, `tooltip`, `select`) | `^1.1.0` | Headless accessible UI primitives | Provides unstyled, accessible UI components for Settings dialogs, Block handle context menus (Delete, Duplicate, Turn Into), Table column type selectors, and tooltips. |
| **`lucide-react`** | `^1.16.0` | Notion-style line icons | Clean, consistent, tree-shakeable SVG icon set for sidebar page icons, slash menu icons, database property indicators, and sync badges. |
| **`zustand`** | `^5.0.3` | Lightweight client-side reactive store | Manages client-only state: active document ID, sidebar expand/collapse, active theme (light/dark/system), multi-select states, and modal visibility. |
| **`@tanstack/react-query`** | `^5.66.0` | Async server/bridge state management | Coordinates data fetching from the Go backend (`mygo.ts`), caching document projections, handling database table queries, and invalidating caches on Go event emissions (`events.syncStatus.on`, `events.documentUpdated.on`). |
| **`@tanstack/react-table`** | `^8.21.0` | Headless Database Table engine | Powers the Notion-style multi-dimensional Database Table view. Provides a headless state machine for column definitions, cell renderers, multi-column sorting, row filtering, column resizing, and row selection without imposing HTML/CSS constraints. |
| **`@tanstack/react-virtual`** | `^3.13.0` | High-performance DOM virtualization | Virtualizes large database tables and infinite page lists so only rows visible in the viewport are rendered, maintaining 60fps scrolling and tiny memory overhead on large workspaces. |
| **`clsx` & `tailwind-merge`** | `^2.1.1` / `^3.0.0` | Safe dynamic className merging | Implements the standard `cn(...)` utility for conflict-free dynamic Tailwind styling. |
| **`date-fns`** | `^4.1.0` | Date manipulation and formatting | Formats dates in Database Table date columns, page timestamps, and WebDAV sync logs. |
| **`golang.org/x/text/unicode/norm`** | `^0.2.0` | Unicode NFC normalization in Go | Critical for cross-platform file paths and WebDAV URLs: normalizes macOS NFD filenames to NFC before sending to remote servers or saving locally. |
| **`golang.org/x/sync/errgroup`** | `^0.11.0` | Go structured concurrency | Coordinates parallel local file hashing, WebDAV remote file scans, and projection database batch indexing. |

### Development Tools

| Tool | Purpose | Notes |
|------|---------|-------|
| **`mygo` CLI** (`@egoist/mygo-cli`) | Development runner, TS binding generator, release packager | Run via `bunx mygo-cli dev` (starts Vite + Go watcher) or `bunx mygo-cli build` (embeds Vite dist and packages `.app`, `.exe`, or Linux binary). Regenerate typed clients via `mygo generate`. |
| **`Bun`** | High-performance JS package manager and script runner | Used for frontend dependency installation, running Vite, and running test/lint scripts. Never required at runtime by the packaged app. |
| **`golangci-lint`** | Static analysis and linting for Go | Configured with `govet`, `errcheck`, `staticcheck`, and concurrency checkers. Ensures code complies with `CGO_ENABLED=0`. |
| **`Biome`** | Lightning-fast TypeScript formatter and linter | Instant formatting and linting for frontend React and TypeScript source files. |

## Installation

### Frontend (React + TipTap + Tailwind + Radix)

# Core Frontend Packages

# TipTap Extensions

# UI, Drag-and-Drop & Accessibility Primitives

# State Management & Async Queries

# MyGo Frontend Runtime Bridge

# Development Dependencies

### Backend (Go Module Dependencies)

# Pure-Go SQLite Driver (Zero CGO)

# Dedicated WebDAV Client Library

# Unicode Normalization & Concurrency Utilities

# MyGo Desktop Framework

## Architecture Deep-Dive

### 1. `egoist/mygo` Binding & IPC Architecture

#### How Go Bindings Work (`mygo.Bind`)

- Services are defined as plain Go structs with exported methods:
- Running `mygo generate` (or during `mygo dev`) inspects bound structs using Go reflection and generates fully typed TypeScript functions in `src/mygo.ts`:
- Method arguments and return types are serialized over the bridge using Go's optimized `encoding/json/v2` wire protocol. Any panic inside a bound Go method is safely recovered and returned to the frontend as a rejected Promise error with a full stack trace.

#### Typed Event Bus (`mygo.NewEvent[T]`)

- Background workers (such as the WebDAV sync loop or file watcher) communicate asynchronously with the frontend via typed events:
- In the frontend, listeners subscribe via generated event wrappers:
- **Guaranteed Delivery:** MyGo queues events until the page fires `DOMContentLoaded`, guaranteeing that events emitted during app launch are never lost.

#### Native OS Webviews & Zero-cgo

- **macOS:** Purego loads `AppKit.framework` and `WebKit.framework` dynamically through the Objective-C runtime. WKWebView runs out-of-process.
- **Windows:** Windows syscalls and COM interfaces communicate directly with the Evergreen WebView2 Runtime (`msedgewebview2.exe`).
- **Linux:** Purego `dlopen`s GLib, GTK 3, and WebKitGTK 4.1.
- **Result:** Builds require no cross-compilers (`CGO_ENABLED=0`), creating a clean, standalone executable.

### 2. Pure-Go SQLite (`modernc.org/sqlite`) & Scheme 4 Storage

#### Connection Pooling & Concurrency Setup

#### FTS5 Full-Text Search Configuration

#### JSON Projection for Database Tables

### 3. Editor Core: TipTap as the Headless Block Engine

#### Why TipTap Wins for MyGotion

### 4. WebDAV Sync Engine: `studio-b12/gowebdav`

#### Why Not `golang.org/x/net/webdav`?

#### Why `studio-b12/gowebdav` Over `emersion/go-webdav`?

- Provides high-level file system abstractions (`ReadDir`, `ReadStream`, `WriteStream`, `MkdirAll`, `Stat`) that match standard Go `os` workflows.
- Has extensive field testing with diverse commercial WebDAV servers (Nutstore/坚果云, Nextcloud, Synology DSM, QNAP, InfiniCLOUD, and Nginx).
- Handles HTTP 301/302 redirects and Basic/Digest auth negotiation transparently.

#### Critical Sync Implementation Rules

## Alternatives Considered

| Recommended | Alternative | When to Use Alternative |
|-------------|-------------|-------------------------|
| **`egoist/mygo`** | **Tauri v2** | Choose Tauri v2 if you are already invested in Rust, require mobile targets (iOS/Android) immediately, or have complex multi-threaded Rust crates. For a Go-centric backend with zero-cgo compilation, MyGo is significantly faster to develop with simpler toolchains. |
| **`egoist/mygo`** | **Wails v2/v3** | Choose Wails if you need older, mature community plugins. However, Wails v2 requires cgo on Windows/Linux and has a heavier runtime footprint than MyGo's purego architecture. |
| **`egoist/mygo`** | **Electron** | Choose Electron only if you strictly require bundled Chromium parity across all platforms and do not care about 500MB+ memory usage or 150MB+ bundle downloads. |
| **`modernc.org/sqlite`** | **`mattn/go-sqlite3`** | Choose `mattn/go-sqlite3` only if you require maximum C-level raw execution speed in a Linux-only server environment where a local C compiler (gcc) is permanently available. Never use it in a cross-platform zero-cgo desktop app. |
| **`modernc.org/sqlite`** | **Flat JSON files without SQLite** | Suitable only for tiny toy projects (<10 pages). For a Notion clone with multi-dimensional database tables, parsing 500 JSON files to sort or filter by property takes seconds; SQLite executes it in <1ms. |
| **`TipTap`** | **`BlockSuite` (AFFiNE)** | Choose BlockSuite if you are building an exact AFFiNE clone and want their entire proprietary collaborative CRDT workspace engine (OctoBase + Yjs). Avoid for custom file-based Scheme 4 architectures due to high coupling and massive bundle size. |
| **`TipTap`** | **`Editor.js`** | Choose Editor.js only for simple blog post publishing forms. It has poor nested block capabilities (cannot nest lists/tables inside quotes or toggles), clumsy React lifecycle wrappers, and disruptive cursor jumps. |
| **`TipTap`** | **`Novel`** | Novel is an unmaintained reference package combining TipTap + Tailwind. It is better to use TipTap directly to retain full control over extension versions, schema definitions, and custom NodeViews. |
| **`studio-b12/gowebdav`** | **`emersion/go-webdav`** | `emersion/go-webdav` is an excellent alternative if you need both CalDAV/CardDAV support or want strict low-level control over RFC 4918 XML properties. |
| **`Tailwind CSS v4`** | **CSS Modules / SCSS** | Choose CSS Modules if you dislike utility classes. For rapid Notion-like UI reproduction with dark mode support, Tailwind CSS is unmatched in productivity. |
| **`Zustand`** | **Redux Toolkit** | Redux Toolkit is over-engineered for a desktop client whose primary server data is managed by TanStack Query and whose backend logic resides in Go. |

## What NOT to Use

| Avoid | Why | Use Instead |
|-------|-----|-------------|
| **`mattn/go-sqlite3`** | Strictly requires cgo (`CGO_ENABLED=1`). Requires installing MinGW-w64 on Windows and gcc on Linux, destroying MyGo's zero-cgo cross-compilation capability. | **`modernc.org/sqlite`** (100% pure Go, compiles cleanly on all platforms with zero toolchains). |
| **`golang.org/x/net/webdav`** (as client) | It is a WebDAV **server** implementation only. It provides `webdav.Handler` and `webdav.Dir` for serving files, but contains no client structs or HTTP sync methods. | **`github.com/studio-b12/gowebdav`** |
| **WebDAV `LOCK` / `UNLOCK` Verbs** | Many popular personal and commercial WebDAV providers (including Nutstore/坚果云 and custom Nginx setups) reject `LOCK` with `405 Method Not Allowed`, or lock tokens expire unpredictably, causing syncing deadlocks. | **Optimistic file-level version checks** with atomic `PUT` and deterministic conflict copy generation. |
| **WebDAV `Depth: infinity`** | Modern servers (Nextcloud, Apache, Synology) explicitly block `Depth: infinity` with `403 Forbidden` or `501 Not Implemented` to prevent DoS attacks. | Recursive directory traversal using **`Depth: 1`** exclusively. |
| **Monolithic `.sqlite` Sync over WebDAV** | Uploading/downloading an active `.sqlite` database file over WebDAV causes inevitable binary file corruption, sync locks, and catastrophic data loss if edits occur concurrently on two devices. | **Scheme 4 Storage:** Sync individual document JSON files (`/pages/<id>.json`); generate the SQLite projection locally per device. |
| **Raw `file://` URLs in Webview** | Loading local file attachments (e.g., `file:///path/to/asset.png`) is blocked by WKWebView (macOS) and WebKitGTK (Linux) security sandboxes, breaking image rendering. | **Serve assets via Go custom scheme handler** (e.g., `mygo://localhost/assets/...`) or loopback HTTP with CORS headers. |
| **Native HTML5 Drag & Drop (`dataTransfer`)** | HTML5 drag-and-drop behaves inconsistently across Linux WebKitGTK, Windows WebView2, and macOS WKWebView, often causing erratic drop cancellation or cursor freezing. | **`@dnd-kit/core`** (operates via synthetic pointer events, ensuring identical behavior across all webview engines). |
| **Real-Time CRDT Collaboration in V1** | Adding Yjs/Automerge CRDT WebSocket rooms for multi-cursor live collaboration introduces massive network complexity and split-brain risks over asynchronous WebDAV file storage. | **Document-level atomic JSON sync** with debounced background synchronization. |

## Stack Patterns by Variant

### If serving local image/file attachments:

- **Use:** A custom Go protocol handler (`Protocol.Handle("asset", ...)` in MyGo) or an internal loopback HTTP handler.
- **Because:** Modern webviews strictly isolate `file://` URLs, preventing web pages from displaying local filesystem files. Serving via `asset://localhost/...` with `Access-Control-Allow-Origin: *` works seamlessly across macOS, Linux, and Windows.

### If running database table filters & sorts:

- **Use:** SQL queries executed against the local `modernc.org/sqlite` projection database (`cache/projection.db`), streaming rows to the frontend via MyGo IPC.
- **Because:** Performing complex filtering, multi-column sorting, and pagination across thousands of records in JavaScript is memory-heavy and slow. SQLite projection queries execute in sub-millisecond time.

### If executing WebDAV sync against diverse servers (Nutstore, Nextcloud, Synology):

- **Use:** Path NFC normalization (`golang.org/x/text/unicode/norm`), `Depth: 1` collection traversal, compound change detection `(ETag, Content-Length, ModTime)`, and debounced auto-sync (2–3 seconds after editing stops).
- **Because:** Cloud providers diverge significantly in RFC compliance. Strict sanitization and defensive change detection prevent infinite upload loops and path encoding errors.

### If handling document editing state:

- **Use:** TipTap editor state inside React components, saving debounced document snapshots to Go via `DocumentService.SaveDocument(id, json)`.
- **Because:** Isolating rich text editing transactions inside TipTap keeps the UI responsive (60fps typing). Atomic file writes in Go (`.tmp` file followed by `os.Rename`) guarantee zero data corruption even if the power is cut mid-save.

## Version Compatibility

| Package A | Compatible With | Notes |
|-----------|-----------------|-------|
| `egoist/mygo@0.3.3` | `Go >= 1.27` | Requires modern Go toolchain for `CGO_ENABLED=0` purego support. |
| `egoist/mygo@0.3.3` | `WebKitGTK >= 4.1` (Linux) | Requires `libwebkit2gtk-4.1-0` on Debian/Ubuntu or equivalent GTK3 library. |
| `egoist/mygo@0.3.3` | `WebView2 Runtime` (Windows) | Pre-installed on Windows 11; auto-detected via Evergreen registry on Windows 10. |
| `modernc.org/sqlite@v1.59.0` | `Go >= 1.24` | Fully compatible with standard library `database/sql`. Driver name is `"sqlite"`. |
| `@tiptap/react@2.27.x` | `React ^19.0.0` or `^18.3.1` | Fully compatible with React 18 and React 19 concurrent features. |
| `@tailwindcss/vite@4.0.x` | `Vite ^6.0.0` | Native Vite plugin architecture; eliminates `postcss.config.js` and `tailwind.config.js`. |
| `@dnd-kit/core@6.3.x` | `React ^19.0.0` | Provides smooth drag-and-drop using PointerEvents across all OS webview engines. |
| `github.com/studio-b12/gowebdav@v0.10.0` | `Go >= 1.22` | Standard pure Go network library; no external dependencies. |

## Sources

- **egoist/mygo Architecture & AGENTS.md** (`https://github.com/egoist/mygo`) — Verified zero-cgo purego architecture, `mygo.Bind`, `mygo.NewEvent[T]`, webview integration, and CLI packaging.
- **modernc.org/sqlite Documentation & pkg.go.dev** (`https://pkg.go.dev/modernc.org/sqlite`) — Verified pure Go SQLite v1.59.0 compilation, FTS5 default compilation, and WAL mode connection pool best practices.
- **TipTap Core Documentation** (`https://tiptap.dev`) — Verified headless ProseMirror wrapper, custom React NodeViews, suggestion slash menus, and JSON tree schema serialization.
- **studio-b12/gowebdav Repository** (`https://github.com/studio-b12/gowebdav`) — Verified RFC 4918 client methods, `ReadDir`, streaming uploads, and compatibility across WebDAV providers.
- **Tailwind CSS v4 Documentation** (`https://tailwindcss.com/docs/installation/using-vite`) — Verified `@tailwindcss/vite` configuration and instant HMR bundling.
- **RFC 4918 (HTTP Extensions for WebDAV)** — Verified server constraints on `Depth: infinity` and locking semantics.

<!-- GSD:stack-end -->

<!-- GSD:conventions-start source:CONVENTIONS.md -->

## Conventions

Conventions not yet established. Will populate as patterns emerge during development.
<!-- GSD:conventions-end -->

<!-- GSD:architecture-start source:ARCHITECTURE.md -->

## Architecture

Architecture not yet mapped. Follow existing patterns found in the codebase.
<!-- GSD:architecture-end -->

<!-- GSD:skills-start source:skills/ -->

## Project Skills

No project skills found. Add skills to any of: `.claude/skills/`, `.agents/skills/`, `.cursor/skills/`, `.github/skills/`, or `.codex/skills/` with a `SKILL.md` index file.
<!-- GSD:skills-end -->

<!-- GSD:workflow-start source:GSD defaults -->

## GSD Workflow Enforcement

Before using Edit, Write, or other file-changing tools, start work through a GSD command so planning artifacts and execution context stay in sync.

Use these entry points:
- `/gsd-fast` for a trivial task inline, with no subagents and no PLAN.md
- `/gsd-quick` for small fixes, doc updates, and ad-hoc tasks
- `/gsd-debug` for investigation and bug fixing
- `/gsd-execute-phase` for planned phase work

Do not make direct repo edits outside a GSD workflow unless the user explicitly asks to bypass it.
<!-- GSD:workflow-end -->

<!-- GSD:profile-start -->

## Developer Profile

> Profile not yet configured. Run `/gsd-profile-user` to generate your developer profile.
> This section is managed by `generate-claude-profile` -- do not edit manually.
<!-- GSD:profile-end -->
