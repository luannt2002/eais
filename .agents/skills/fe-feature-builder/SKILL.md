---
name: fe-feature-builder
description: 4-tier anti-slop SOLID workflow for building and modifying features in the EAIS React + Vite + TypeScript frontend console (ui/web).
---

# FE Feature Builder — 4-Tier SOLID & UI/UX Flow Workflow

Follow these 4 sequential steps on every frontend task in `ui/web/` (enforcing `.agents/rules/eais-frontend.md`, `.agents/skills/fe-ux-flow-harness/SKILL.md`, `.agents/skills/fe-design-system/SKILL.md`, and `.agents/skills/fe-unslop/SKILL.md`):

## Step 1 — Grounded Impact Map, Flow & Backend Contract Check
- Read `src/api/types.ts`, the relevant domain module in `src/api/{http,query,documents,governance,org,workspaces,agents,rbac}.ts`, `src/store/session.ts`, and the target page/component BEFORE editing.
- Verify exact JSON field names against the Go backend handler in `internal/httpapi/` (never guess field names).
- Check the user's entry point → drill-down → action → feedback flow (e.g., `/workspaces` → `/workspaces/:workspaceId` with Breadcrumb, clean URLs with ZERO `?tenant=...`).

## Step 2 — Code-First Contract, Primitives & SOLID Placement
- Place API calls strictly in their domain module and re-export from `src/api/client.ts`.
- Use shared UI primitives from `src/components/ui/`: `PageHeader`, `SectionCard`, `Button`, `Field`/`TextInput`/`SelectInput`/`TextArea`, `InlineAlert`, `EmptyState`, `ConfirmDialog`, `SplitPane`, `ListSearchBar` + `PaginationBar` (`useClientPagination`).
- Extract reusable widgets/drawers into `src/components/` (`<= 350` lines target) so route pages in `src/pages/` remain clean orchestrators.
- Classify state cleanly:
  - Server state → `@tanstack/react-query`
  - View/tab/trace navigation → clean routes + minimal `URLSearchParams` (NEVER `?tenant=...`)
  - Auth token, `tenantHint`, `workspaceHint` → `src/store/session.ts`
- Account for all 4 UI states: `Loading`, `Empty`, `Error`, `Success`.

## Step 3 — Semantic Tokens, Bounded Lists & Accessible Implementation
- Keep route pages lazy-loaded via `React.lazy()` in `src/App.tsx`.
- Use **100% EAIS semantic tokens** (`bg-canvas`, `bg-surface`, `bg-surface-muted`, `border-line`, `text-ink`, `text-ink-muted`, `text-ink-subtle`, `ok`/`warn`/`danger`/`accent`/`brand`) — zero raw `bg-white` or `slate-*`/`rose-*`/`amber-*`/`emerald-*`/`blue-*`.
- Bound every plural list: `ListSearchBar` + `PaginationBar` on entity tables/grids, cursor `"Tải thêm"` + fixed-height scroll on chat feeds, `max-h-72 overflow-y-auto` on embedded lists.
- Never use `window.confirm()` / `window.alert()` — always `<ConfirmDialog>` / `<InlineAlert>`.
- Never silently pre-fill domain form choices (`useState('')` / `useState([])`).
- Keep `overflow-x: clip` on root, `Esc` + backdrop close on modals/drawers, `tabular-nums` on numbers/durations/metrics.

## Step 4 — 2-Layer Self-Verify Loop (Automated Gate + Visual Proof)
1. **Structural Gate, Typecheck & Build:**
```bash
./scripts/ci/fe_gate.sh && cd ui/web && bun run typecheck && bun run build
```
2. **Runtime Visual & Interaction Proof:**
   - Verify live on Desktop (`1440x900`) and Mobile (`390x844`) in Light Mode (and Dark Mode for themed changes): 0 console errors, 0 `?tenant=` URL leaks, 0 horizontal overflow, and inspect screenshot evidence via `read_file`.
