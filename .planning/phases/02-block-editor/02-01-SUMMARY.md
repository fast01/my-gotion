---
phase: 02-block-editor
plan: 01
subsystem: editor
tags: [tiptap, prosemirror, react19, lowlight, codeblock, callout, scheme-4]

# Dependency graph
requires:
  - 01-desktop-foundation-and-scheme-4-storage
provides:
  - TipTap 2 ProseMirror headless rich text block engine
  - Go WorkspaceService.SavePageContent IPC endpoint with PageUpdated broadcast
  - Notion core block suite (Paragraph, H1-H3, Todo checkboxes, Bullet/Numbered lists, Quote, Divider)
  - Custom React NodeView for syntax-highlighted CodeBlock with copy-to-clipboard
  - Custom React NodeView for Callout block with emoji icon selector and alert styles
  - Inline marks suite (Bold, Italic, Strikethrough, Code, Highlight, Link with XSS protection)
affects:
  - 02-02-PLAN.md
  - Phase 3 Search and Workspace organization

actuals:
  tokens: 28500
  tasks: 2
  commits: 1

tech-stack:
  added:
    - "@tiptap/core": "^3.32.0"
    - "@tiptap/react": "^3.32.0"
    - "@tiptap/pm": "^3.32.0"
    - "@tiptap/starter-kit": "^3.32.0"
    - "@tiptap/extension-task-list": "^3.32.0"
    - "@tiptap/extension-task-item": "^3.32.0"
    - "@tiptap/extension-placeholder": "^3.32.0"
    - "@tiptap/extension-code-block-lowlight": "^3.32.0"
    - "@tiptap/extension-highlight": "^3.32.0"
    - "@tiptap/extension-link": "^3.32.0"
    - "lowlight": "^3.3.0"
  patterns:
    - Headless ProseMirror block editing integrated into React 19 canvas
    - Atomic JSON persistence of editor blocks via Go WorkspaceService.SavePageContent
    - Custom React NodeViews for rich interactive blocks (CodeBlock, Callout)

key-files:
  created:
    - src/components/editor/Editor.tsx
    - src/components/editor/extensions.ts
    - src/components/editor/CodeBlockNode.tsx
    - src/components/editor/CalloutNode.tsx
    - src/components/editor/editor.css
  modified:
    - internal/storage/service.go
    - internal/storage/service_test.go
    - src/mygo.ts
    - src/App.tsx
    - package.json

key-decisions:
  - "Decided to implement SavePageContent in WorkspaceService to update doc.Blocks directly without altering page title or metadata."
  - "Configured CodeBlockLowlight with React NodeView providing instant clipboard copying and language dropdown."
  - "Configured Callout extension with custom React NodeView supporting emoji selection and color presets."

verification:
  automated: "go test -v ./... && bun run build"
  manual: "TipTap editor mounts in active page canvas, serializes block structure to disk JSON, and renders custom NodeViews cleanly."
---

# Plan Summary: 02-01 TipTap Core Block Editor Engine

Delivered the primary writing experience for MyGotion by integrating the TipTap 2 headless ProseMirror engine and connecting it to Phase 1's Scheme 4 storage.

## Accomplishments
1. **Go Backend Persistence**: Added `WorkspaceService.SavePageContent(id, blocks)` with atomic file writes and unit test coverage in `service_test.go`. Regenerated strongly typed bindings in `src/mygo.ts`.
2. **Core Block Suite**: Integrated StarterKit (H1-H3, Paragraph, Bullet/Numbered Lists, Blockquote, Divider), TaskList with nested TaskItems, Placeholder, Highlight, and sanitized Link extensions.
3. **Custom NodeViews**:
   - `CodeBlockNode`: Built with `lowlight` syntax highlighting across 30+ languages and a one-click copy button.
   - `CalloutNode`: Built with customizable emoji icons and color variations.
4. **Editor Integration**: Embedded `Editor` inside `src/App.tsx` replacing the Phase 1 placeholder.
