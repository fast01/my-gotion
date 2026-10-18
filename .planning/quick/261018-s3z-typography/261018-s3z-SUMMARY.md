---
quick_id: 261018-s3z
slug: typography
status: complete
date: 2026-10-18
---

# Quick Task 261018-s3z Summary

## Outcome

Five Magpie design iterations produced a typography system that is now implemented in the app.

**Chosen spec**

| Role | Size / line-height / weight | Tracking |
|------|-----------------------------|----------|
| Page title / Display | 32 / 1.2 / 650 | -0.022em |
| Heading | 24 / 1.3 / 650 | -0.018em |
| Subhead | 18 / 1.4 / 600 | -0.012em |
| Body | 16 / 1.7 / 400 | -0.003em |
| UI | 13 / 1.4 / 400–500 | default |
| Caption | 12 / 1.5 / 400 | default |
| Metadata | 10.5 / 1.4 / 400 tabular | default |
| Mono | 12–13 / 1.5 | default |

Fonts: Inter Variable (bundled, 100–900, optical sizing) with Noto Sans SC / PingFang SC / Microsoft
YaHei CJK fallback; system mono stack for code.

## Files

- Added: `src/assets/fonts/InterVariable.woff2`, `src/assets/fonts/InterVariable-Italic.woff2`
- Modified: `src/index.css`, `src/components/editor/editor.css`, `src/components/editor/Editor.tsx`,
  `src/lib/editorPrefs.ts`, `src/components/settings/SettingsModal.tsx`,
  `src/components/Sidebar.tsx`, `src/App.tsx`, `src/components/portability/DialogShell.tsx`

## Verification

- `bun run typecheck` — passes.
- `bun run build:web` — passes; dist contains `InterVariable-*.woff2` and the `@font-face` rules.
- Live GTK smoke (fresh `bun run dev`):
  - Sidebar items at 13px, section labels 11px uppercase at 0.08em.
  - `Seed page` title renders 32px semibold; body at 16/1.7.
  - Settings panel: 15px dialog/section titles, 13px nav and card labels, 12px captions, 11px hints.
  - Light theme and the bundled Inter face are active (glyph shapes and fallback-free rendering).

## Design artifacts

Iteration images live under `generated-images/typography/` (gitignored by project convention):
`iter-01` baseline, `iter-02` compact UI scale, `iter-03` reading page + CJK, `iter-04` dark theme,
`iter-05` final bilingual spec board.
