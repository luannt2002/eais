# EAIS Frontend Rules (`ui/web/` — Progressive Disclosure Layer 0)

Deterministic enforcement lives in `scripts/ci/fe_gate.sh` and TypeScript. Load on-demand FE skills only when triggered:
1. Product flow, IA, drill-down, bounded lists, clean URLs → `fe-ux-flow-harness`
2. Brand tokens, Light/Dark modes, primitives, `<SplitPane>` → `fe-design-system`
3. 4-tier SOLID feature implementation & API contracts → `fe-feature-builder`
4. 9-pass visual polish & anti-slop audit → `fe-unslop`
5. Real-user browser / Playwright UI & E2E flow QA → `eais-ui-flow-qa`
6. SheetOps / GovTech financial workbench & audit tables → `govtech-financial-workbench-ui`

## Non-Negotiable Invariants
- **SRP & Placement (`<= 350` lines/module):** `src/api/<domain>.ts` (0 `any`), `src/components/ui/` (primitives), `src/components/<domain>/`, `src/pages/<Name>Page.tsx` (lazy-loaded), `src/store/{session,theme}.ts`.
- **Clean URLs & Fail-Closed Auth:** NEVER put `?tenant=` in URLs (keep tenant in `session.ts` + `X-Tenant-Hint`). Redirect `401`/`403` to `/login`; guard routes/menus by real `/v1/auth/me` capabilities; handle `Loading`, `Empty`, `Error`, `Success` on every async panel.
- **Tokens & Dialogs:** 100% EAIS semantic tokens (ZERO `bg-white`, `slate-*`, `rose-*`, `amber-*`, `emerald-*`); ZERO `window.confirm`/`window.alert` (use `<ConfirmDialog>`/`<InlineAlert>`); single `variant="brand"` CTA per screen.
- **Lists & Forms:** Paginate/search every plural list; bound embedded lists (`max-h-72`/`max-h-96`); start domain creation fields empty (`useState('')`/`useState([])`); never re-display raw secrets after creation.

## Mandatory Verification
```bash
./scripts/ci/fe_gate.sh && (cd ui/web && bun run typecheck && bun run build)
```
