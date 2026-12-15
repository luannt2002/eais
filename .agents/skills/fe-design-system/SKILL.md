---
name: fe-design-system
description: Design tokens, primitive components, and page recipes for polishing the EAIS console (ui/web). Use when building or restyling screens, adding themes, or extracting shared UI primitives. Pairs with fe-feature-builder (structure) and unslop (audit passes).
---

# EAIS Console Design System

Goal: a calm, high-trust control room that looks deliberate. Soft surfaces, clear hierarchy, semantic color only.

## 1. Tokens (single source: `ui/web/src/index.css`)

Never write raw hex or `slate-*` for surfaces in new code. Use semantic utilities:

| Role | Utility | Notes |
|---|---|---|
| Page background | `bg-canvas` | |
| Card / panel | `bg-surface` + `border border-line` + `rounded-card` + `shadow-card` | |
| Subtle fill (table head, code, chip) | `bg-surface-muted` | |
| Text | `text-ink` / `text-ink-muted` / `text-ink-subtle` | Body, secondary, captions |
| Selection / active nav | `bg-accent-soft text-accent` | The only chromatic non-semantic color |
| Radius | `rounded-control` (inputs, buttons) / `rounded-card` / `rounded-pop` (drawers, dialogs) | |
| Elevation | `shadow-card` resting, `shadow-pop` for popovers and drawers only | |

Semantic status colors stay `emerald | amber | rose | sky` via `StatusBadge`. Dark theme is `data-theme="dark"` on `<html>`; tokens flip automatically, so components that use only tokens need no dark variants.

## 2. Rules inherited from `eais-frontend.md` (do not break)

- No decorative gradients, no glow, no emoji in chrome.
- `tabular-nums` on every number, duration, id; `font-mono` on ids, versions, hashes.
- Every async panel renders Loading (skeleton), Empty, Error (with retry), Success.
- `overflow-x: clip`, mobile 390px and desktop 1440px, 0 console errors.
- One primary button per panel (`bg-ink text-surface`). Secondary is outlined.

## 3. Primitives to extract into `src/components/ui/` (each <= 120 lines)

1. `Card`, `CardHeader` (title, description, right-side actions).
2. `PageHeader` (icon tile, title, subtitle, actions, breadcrumb slot).
3. `StatCard` (label, big tabular number, delta, optional 2px semantic top rule, small icon chip).
4. `DataTable` (sticky head, row hover, sortable header, density toggle, built-in 4 states, keyboard row focus, footer with "x–y of N" and page size).
5. `Tabs` (underline style, wraps on mobile, overflow "More" menu past 7 items, URL-synced).
6. `Toggle` (labelled, `role=switch`, used for inline row switches).
7. `Chip` / `StatusBadge` (existing) plus `ExpiryPill` (rose expired, amber within 14 days).
8. `EmptyState` (icon, one sentence, one action), `Skeleton`, `ErrorState`.
9. `Drawer` and `Dialog` (Esc, backdrop, focus trap, return focus).
10. `CommandPalette` (`Ctrl K`, filters nav items and entities, arrow keys, grouped results).
11. `RowsPreview` (progressive render 50 rows per step, Table/JSON switch, copy, download).
12. `KeyValueList` (dense inspector rows, copy-on-click for ids).
13. `ThemeToggle` (light / dark / system, persisted in the session store, no flash on load).

## 4. Page recipes

- **List page**: `PageHeader` → filter bar (search, 2-3 selects, refresh) → `DataTable`. Triage signals live in the row (expired, missing token, failing), not behind a click.
- **Detail workspace**: breadcrumb → `PageHeader` → `Tabs` → panel. Panel header carries version state: `Draft` chip, `Save draft`, `Publish`, `History`.
- **Observability**: KPI strip (4 `StatCard`) → time chart → table. Chart bars are clickable and drill to hour, then run, then step. Custom tooltip: surface card, tabular numbers, no default grey hover band.
- **Test console**: split layout, chat on the left, trace and payload on the right, `Debug` toggle, `New conversation` reset, ephemeral badge when nothing is persisted.
- **Inspector drawer**: sticky header with id (mono, copy), sections as `KeyValueList`, raw payload in `RowsPreview`.

## 5. Visual spec

- Canvas `#f8fafc`, surface `#fff`, line `#e2e8f0`, ink `#0f172a`. Dark: see tokens.
- Type scale: page title 20/28 semibold, card title 14/20 semibold, body 14/20, caption 12/16, KPI 28/32 semibold tabular.
- Spacing: 4px grid; card padding `p-4 sm:p-5`; gap between cards 16px; table cell `px-3 py-2` (compact) or `py-3` (comfortable).
- Sidebar 256px: section labels uppercase 11px `text-ink-subtle`; active item `bg-accent-soft text-accent` with a 2px left rule; footer shows build version (mono) and theme toggle.
- Header: breadcrumb left, search/`Ctrl K` hint, notifications, user menu right.
- Motion: 120-160ms `ease-ui` on color, shadow, transform only; respect `prefers-reduced-motion`.
- Icons: `lucide-react`, 16px in controls, 20px in headers, stroke 1.75.

## 6. Workflow & Folder Placement

- `src/components/ui/`: reusable domain-agnostic primitives (`<= 220` lines).
- `src/components/<domain>/`: cohesive tab/feature panels (`<= 300` lines).
- `src/pages/<Name>Page.tsx`: thin route orchestrator ONLY (`<= 250` lines).
- `src/api/<domain>.ts`: typed API clients, zero `any` (enforced by `./scripts/ci/fe_gate.sh`).

1. Read `eais-frontend.md`, then this file. Reuse a primitive; if missing, add it to `components/ui/` first.
2. Replace raw `slate-*` surfaces with tokens in the files you touch (do not mass-rewrite unrelated files).
3. Run unslop passes, then `./scripts/ci/fe_gate.sh && cd ui/web && bun run typecheck && bun run build`.
4. Verify in the live console at 1440x900 and 390x844, light and dark, with 0 console errors. Attach screenshots.
