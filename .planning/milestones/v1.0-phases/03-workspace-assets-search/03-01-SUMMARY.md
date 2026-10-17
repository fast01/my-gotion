---
phase: 03-workspace-assets-search
plan: 01
subsystem: storage-ui
tags: [drag-and-drop, asset-store, loopback-http, tiptap-image, sidebar]

# Dependency graph
requires:
  - 02-block-editor
provides:
  - Sidebar hierarchical drag-and-drop page reordering and parent-child nesting
  - Local content-addressed asset storage in data/assets/<sha256>.<ext>
  - Loopback HTTP streaming server with CORS headers on 127.0.0.1
  - TipTap Image extension with file upload, drag-and-drop, and clipboard paste support
affects:
  - 03-02-PLAN.md
  - Phase 4 Database View
  - Phase 5 WebDAV Sync

actuals:
  tokens: 28500
  tasks: 2
  commits: 1

tech-stack:
  added:
    - "@tiptap/extension-image": "^3.32.0"
  patterns:
    - Content-addressed SHA-256 asset storage ensuring zero file naming collisions
    - Loopback HTTP server on ephemeral local port providing CORS-enabled streaming to native webview
    - Sidebar tree drag-and-drop with optimistic reordering and atomic parentId/sortOrder persistence

key-files:
  created:
    - internal/storage/fs/asset_store.go
    - internal/storage/fs/asset_store_test.go
    - internal/storage/server/asset_server.go
    - internal/storage/server/asset_server_test.go
  modified:
    - internal/storage/service.go
    - internal/storage/service_test.go
    - src/mygo.ts
    - src/components/Sidebar.tsx
    - src/components/editor/extensions.ts
    - src/components/editor/Editor.tsx
    - src/components/editor/SlashCommandMenu.tsx
    - package.json

key-decisions:
  - "Decided to serve assets via a loopback HTTP server with CORS headers rather than raw file:// paths to bypass macOS/Linux WebKit sandboxing."
  - "Integrated drag-and-drop on Sidebar tree items to update sortOrder and parentId atomically in disk JSON and SQLite index."
  - "Configured TipTap Image extension with paste and drop handlers that upload to AssetStore and insert loopback URLs."

verification:
  automated: "go test -v ./internal/storage/... && bun run build"
  manual: "Dragging pages in sidebar reorders hierarchy, and dropping or pasting images inserts and displays them cleanly."
---

# Plan Summary: 03-01 Workspace Reordering & Local Asset Streaming

Delivered sidebar drag-and-drop reordering and the local asset streaming pipeline.

## Accomplishments
1. **Local Asset Storage**: Created `AssetStore` writing content-addressed `sha256(content).ext` files to `data/assets/` atomically.
2. **Loopback HTTP Server**: Implemented `AssetServer` on `127.0.0.1` with CORS headers (`Access-Control-Allow-Origin: *`) to stream local assets to the OS Webview safely.
3. **Sidebar Drag-and-Drop**: Added full drag-and-drop reordering and nesting in `Sidebar.tsx` with visual drop targets (before, inside, after).
4. **TipTap Image Support**: Added `@tiptap/extension-image`, Slash Command "Image", clipboard paste, and canvas drag-and-drop upload.
