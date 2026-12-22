---
name: fe-ux-flow-harness
description: >-
  Product-flow, Information Architecture, and Collection/List UX Harness for EAIS (ui/web).
  Distills Don't Make Me Think (Steve Krug), The Design of Everyday Things (Don Norman),
  Refactoring UI (Wathan & Schoger), and About Face (Alan Cooper) into deterministic
  screen-flow, drill-down, bounded-scroll, and keyset-cursor pagination rules.
  MUST be read before designing or rebuilding any page or list in ui/web.
---

# EAIS UI/UX Flow & Collection Harness — Progressive Disclosure Router

Read BEFORE building or refactoring any React page or list in `ui/web/`. A bug-free feature with a confusing flow or unbounded list is still a failed UI.

## Core UX Invariants (Always-On)
1. **Self-Evident Orientation (Krug):** Every screen answers within 2s: *Where am I?* (Breadcrumb + `PageHeader`), *What can I do?* (1 primary CTA), *Where next?* (clear drill-down). Replace dev jargon (`ROLE_SCOPE_ALL`, `L100`, raw JSON) with concise Vietnamese labels.
2. **Drill-Down Hierarchy & Constraints (Norman):** Follow `Organization → Workspaces → (Bots | Members | Documents) → Bot Studio → Query`. Hide/lock unauthorized actions (fail-closed nav/tabs), never render orphan child panels when no parent is selected, never silently pre-select high-impact dropdowns, and gate destructive actions behind `<ConfirmDialog>`.
3. **Visual Restraint (Refactoring UI):** Max **1 card border depth** (no nested boxes inside boxes; use `divide-y divide-line` or `bg-surface-muted`), `p-6` / `gap-6`, `14px` (`text-sm`) primary text, 1 `variant="brand"` CTA per view.
4. **Goal-Directed Layouts (Cooper):** Search/Filter + Table/Grid for collections; Locked Stepper for Bot Create (free tabs for Edit); resizable `<SplitPane>` with independent internal scroll for Chat+Evidence / SQL+Results.
5. **Clean Semantic URLs:** Never append `?tenant=...` to browser URLs; carry tenant via session + `X-Tenant-Hint`.
6. **Mandatory List Discipline (Zero Unbounded Lists):** Every plural list MUST declare one of 3 patterns:
   - *Chat/Stream:* fixed-height scroll + sticky composer + cursor `"Tải tin cũ hơn"`.
   - *Entity Collections:* toolbar + bounded table/grid + pagination/keyset cursor (`<= 25` rows/page).
   - *Embedded Child Lists:* `max-h-72 overflow-y-auto` + sticky count header.

## On-Demand Deep Reference
Load `.agents/skills/fe-ux-flow-harness/references/flow-and-list-patterns.md` ONLY when implementing list pagination/scroll details, mapping exact URL routes, or running the Pre-Ship Visual & Flow Gate.
