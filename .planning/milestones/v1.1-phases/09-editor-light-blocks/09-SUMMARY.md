# Phase 9 Summary: Schema 守卫与轻量节点

**Status:** Complete
**Plans:** 2/2
**Completed:** 2026-10-18

## Delivered
### Backend
- `PageDoc.schemaVersion` (absent = 1); `savePageContent(id, schemaVersion, blocks)` with validation.
- Index extraction covers bookmark/embed, pdf/video/audio, math, mermaid, mention, and recurses through columns/toggles/unknown raw.
- `page_links.kind` (`link|mention`) via `user_version` 3 migration; backlinks return `backlinkKind`.

### Frontend
- Schema guard: unknown blocks become read-only `unknownBlock{raw}` on load and are restored byte-identically on save; `CURRENT_SCHEMA_VERSION = 2`; newer-schema banner.
- `@` mentions for pages (navigate, backlinks) and dates.
- TOC node with stable heading anchors and smooth scroll.
- Bookmark/embed atoms with local-only metadata; embed renders sandboxed http(s) iframes, otherwise a link card.
- PDF/video/audio nodes upload to assets and stream from the local server.
- 2–5 column layouts with controls and <720px single-column collapse.
- Slash menu grouped Basic / Media / Advanced.

## Requirements
EDIT-11…EDIT-16 delivered.
