---
phase: "03"
slug: "workspace-assets-search"
status: approved
shadcn_initialized: false
preset: none
created: "2026-10-17"
reviewed_at: "2026-10-17T09:30:00Z"
---

# Phase 03 — UI Design Contract

> Visual and interaction contract for Phase 03: 工作区组织、本地资产与全文检索.

---

## Design System

| Property | Value |
|----------|-------|
| Tool | none |
| Preset | not applicable |
| Component library | cmdk ^1.1.1, @dnd-kit/core ^6.3.0 |
| Icon library | lucide-react ^1.16.0 |
| Font | -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, Helvetica, Arial, sans-serif |

---

## Spacing Scale

Declared values (multiples of 4):

| Token | Value | Usage |
|-------|-------|-------|
| xs | 4px | Icon gaps, inline padding |
| sm | 8px | Compact element spacing, tree node gaps |
| md | 16px | Default padding, list margins |
| lg | 24px | Section padding, modal header padding |
| xl | 32px | Layout gaps |
| 2xl | 48px | Major section breaks |
| 3xl | 64px | Page-level spacing |

Exceptions: none

---

## Typography

| Role | Size | Weight | Line Height |
|------|------|--------|-------------|
| Body | 14px | 400 | 1.5 |
| Label | 12px | 500 | 1.3 |
| Heading | 18px | 600 | 1.35 |
| Display | 24px | 700 | 1.25 |

---

## Color

| Role | Value | Usage |
|------|-------|-------|
| Dominant (60%) | #ffffff (dark: #191919) | Background, canvas surfaces |
| Secondary (30%) | #f7f6f3 (dark: #202020) | Sidebar, modal body, cards |
| Accent (10%) | #2383e2 | Drag indicator line, focused item highlight, search match match highlight |
| Destructive | #dc2626 (dark: #ef4444) | Delete confirmation |

Accent reserved for: Drag target drop indicator, search keyboard selection highlight, active page marker.

---

## Copywriting Contract

| Element | Copy |
|---------|------|
| Primary CTA | Search Pages or Insert Image |
| Empty state heading | No pages found |
| Empty state body | Try searching with another keyword or create a new page. |
| Error state | Failed to upload image. Please try again. |
| Destructive confirmation | Move Page: Are you sure you want to nest this page under {Title}? |

---

## UI Considerations

Applicable state considerations resolved: 3 covered, 0 backstop, 0 unresolved

| Category | Element(s) | Status | Resolution / Reason |
|----------|------------|--------|---------------------|
| empty | QuickSearchModal | ✅ covered | Empty results render "No pages found" with hint |
| overflow | Sidebar tree | ✅ covered | Max indentation capped at 6 levels with horizontal scroll safety |
| loading | Asset upload | ✅ covered | Image upload displays inline progress spinner |

---

## Registry Safety

| Registry | Blocks Used | Safety Gate |
|----------|-------------|-------------|
| shadcn official | none | not required |

---

## Checker Sign-Off

- [x] Dimension 1 Copywriting: PASS
- [x] Dimension 2 Visuals: PASS
- [x] Dimension 3 Color: PASS
- [x] Dimension 4 Typography: PASS
- [x] Dimension 5 Spacing: PASS
- [x] Dimension 6 Registry Safety: PASS
- [x] Dimension 7 Inventory Provenance: PASS

**Approval:** approved 2026-10-17
