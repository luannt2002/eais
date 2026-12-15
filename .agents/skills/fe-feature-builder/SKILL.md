---
name: fe-feature-builder
description: 4-tier anti-slop SOLID workflow for building and modifying features in the EAIS React + Vite + TypeScript frontend console (ui/web).
---

# FE Feature Builder — 4-Tier SOLID & Anti-Slop Workflow

Follow these 4 sequential steps on every frontend task in `ui/web/` (enforcing `.agents/rules/eais-frontend.md` and `.agents/skills/fe-unslop/SKILL.md`):

## Step 1 — Grounded Impact Map & Backend Contract Check
- Read `src/api/types.ts`, the relevant domain module in `src/api/{http,query,documents,governance,org}.ts`, `src/store/session.ts`, and the target page/component BEFORE editing.
- Verify exact JSON field names against the Go backend handler in `internal/httpapi/` (never guess field names).
- Restate the user-facing **Goal** in plain language if ambiguous.

## Step 2 — Code-First Contract & SOLID Placement
- Place API calls strictly in their domain module (`api/query.ts`, `api/documents.ts`, `api/governance.ts`, `api/org.ts`) and re-export from `api/client.ts` (never let `client.ts` grow into a monolith).
- Extract reusable UI widgets/drawers into `src/components/` (`<= 350` lines target) so route pages in `src/pages/` remain clean orchestrators.
- Classify state cleanly:
  - Server state → `@tanstack/react-query`
  - URL state → `URLSearchParams`
  - Client session state → `src/store/session.ts`
- Account for all 4 UI states: `Loading`, `Empty`, `Error`, `Success`.

## Step 3 — Responsive & Accessible Implementation
- Keep route pages lazy-loaded via `React.lazy()` in `src/App.tsx`.
- Apply responsive Tailwind v4 layout (`p-4 sm:p-6`, `min-h-14 flex-wrap`, wrapping tab bars, `grid-cols-1 sm:grid-cols-2`, sticky desktop panels with `overflow-x: clip`).
- Every slide-over drawer/modal MUST support `Esc` key + backdrop click to close.
- Use `tabular-nums` for numbers/durations/metrics, semantic badges only, zero hardcode/mock presets, zero external project names.

## Step 4 — 2-Layer Self-Verify Loop (Build Gate + Runtime Proof)
1. **Build & Type Gate** (from `ui/web/`):
```bash
bun run typecheck && bun run build
```
2. **Runtime Visual & Interaction Proof:**
   - Verify live on both Desktop (`1440x900`) and Mobile (`390x844`): 0 horizontal overflow, 0 console errors, 0 unexpected HTTP 4xx/5xx errors, and capture screenshot evidence for major UI changes.
