---
phase: "04"
slug: "database-table"
status: approved
shadcn_initialized: false
preset: none
created: "2026-10-17"
reviewed_at: "2026-10-17T10:15:00Z"
---

# Phase 04 — UI Design Contract

> Visual and interaction contract for Phase 04: V1 简易多维表格数据库.

---

## Design System

| Property | Value |
|----------|-------|
| Tool | none |
| Preset | not applicable |
| Component library | @tanstack/react-table ^8.21.0 |
| Icon library | lucide-react ^1.16.0 |
| Font | -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, Helvetica, Arial, sans-serif |

---

## Spacing Scale

Declared values (multiples of 4):

| Token | Value | Usage |
|-------|-------|-------|
| xs | 4px | Cell padding horizontal, badge icon gap |
| sm | 8px | Table cell vertical padding, header element gap |
| md | 16px | Table margins, toolbar gap |
| lg | 24px | Database header padding |
| xl | 32px | Viewport padding |
| 2xl | 48px | Outer margins |
| 3xl | 64px | Page margins |

Exceptions: none

---

## Typography

| Role | Size | Weight | Line Height |
|------|------|--------|-------------|
| Body | 13px | 400 | 1.4 |
| Label | 11px | 500 | 1.3 |
| Heading | 16px | 600 | 1.35 |
| Display | 24px | 700 | 1.25 |

---

## Color

| Role | Value | Usage |
|------|-------|-------|
| Dominant (60%) | #ffffff (dark: #191919) | Canvas, table row background |
| Secondary (30%) | #f7f6f3 (dark: #202020) | Table headers, property sidebar, card |
| Accent (10%) | #2383e2 | Sort arrows, active filter badge, select tag border |
| Destructive | #dc2626 (dark: #ef4444) | Delete row button |

Accent reserved for: Active sort direction indicator, filter active state badge, selected row checkbox.

---

## Copywriting Contract

| Element | Copy |
|---------|------|
| Primary CTA | + New Row |
| Empty state heading | No records in this database |
| Empty state body | Click "+ New" to add your first record or adjust your filters. |
| Error state | Failed to save property. Please retry. |
| Destructive confirmation | Delete Row: Are you sure you want to delete this record? |

---

## UI Considerations

Applicable state considerations resolved: 3 covered, 0 backstop, 0 unresolved

| Category | Element(s) | Status | Resolution / Reason |
|----------|------------|--------|---------------------|
| empty | DatabaseView | ✅ covered | Empty database displays "+ New" action button with placeholder row |
| overflow | Table horizontal scroll | ✅ covered | Fixed title column with horizontal overflow scroll for property columns |
| loading | Database fetch | ✅ covered | Skeleton row loading state while fetching from SQLite |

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
