# Phase 6 Verification

**Verified:** 2026-10-18
**Result:** PASS

## Automated
- `go vet ./...` — clean.
- `go test ./...` — 125 passed in 7 packages (includes export/import/backup/task tests).

## Independent smoke
- Exported a subtree ZIP from a temp workspace via `StartExport`: task completed, archive contained `pages/Guide.md` and `pages/Guide/Child.md`.
- Exported a single page to Markdown: frontmatter present; heading, callout (`> [!NOTE] 💡`), GFM table with escaped `|`, and `$$` math block all rendered.
- `bun run build:web` — tsc clean, vite built.

## Requirement checks
| Requirement | Evidence |
|---|---|
| PORT-01 | Markdown smoke output above; frontmatter + relative asset rewrite tests |
| PORT-02 | Subtree ZIP smoke; tree/dedupe/asset tests |
| PORT-03 | HTML export tests incl. inline data URIs |
| PORT-04 | `import_test.go`, service import test (fresh IDs, parent, unknown syntax) |
| PORT-05 | Backup destination rejection outside data root; backup zip test |
| PORT-06 | Traversal/absolute/symlink rejection tests; backup→restore round trip |
| PORT-07 | Task progress tests; UI progress bar; background goroutines |
