# Phase 9 Verification

**Verified:** 2026-10-18
**Result:** PASS

## Automated
- `go vet ./...` clean; `go test ./...` 150 passed.
- `bun run build:web` clean.

## Harness checks
- Unknown `futureBlock` renders read-only, saves back as the original node with `schemaVersion: 2`.
- `@` inserts page and date mentions; page click navigates; date picker inserts `@Dec 25`.
- TOC lists headings and scrolls to the anchor.
- Bookmark with URL only renders a card; embed stores URL and renders an iframe with sandbox/referrerpolicy.
- PDF/video/audio insert via uploadAsset and render iframe/native controls.
- Columns: 2 → 3 → 5 max, 2 min; flex row at 1100px, column at 600px.

## Requirement checks
| Requirement | Evidence |
|---|---|
| EDIT-11 | Guard round-trip + schema version persistence (Go tests + harness) |
| EDIT-12 | Mention insert + backlink tests (storage) |
| EDIT-13 | TOC harness check |
| EDIT-14 | Bookmark/embed harness + sandbox attrs |
| EDIT-15 | Media insert harness |
| EDIT-16 | Columns min/max + responsive collapse |
