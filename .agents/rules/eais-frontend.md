# EAIS Frontend Architecture, UI/UX Flow & Design System Rules (`ui/web/`)

Follow these non-negotiable invariants on every change in `ui/web/`. Pair with the 5 FE skills in order:
1. `.agents/skills/fe-ux-flow-harness/SKILL.md` (Product Flow, IA, Drill-Down, Bounded Lists, Clean URLs)
2. `.agents/skills/fe-design-system/SKILL.md` (EAIS Brand Tokens, Light/Dark Modes, Primitives, Resizable `<SplitPane>`)
3. `.agents/skills/fe-feature-builder/SKILL.md` (4-Tier SOLID & Backend Contract Workflow)
4. `.agents/skills/fe-unslop/SKILL.md` (9-Pass Visual Polish Audit)
5. `.agents/skills/eais-ui-flow-qa/SKILL.md` (Real-User Browser & Flow QA Harness)

## 1. SOLID & Module Boundaries
- **Single Responsibility (SRP) & Exact Placement (`ui/web/src/`):** Target `<= 350` lines per module.
  - `src/api/<domain>.ts`: Typed fetch clients & DTOs for ONE domain, re-exported via `src/api/client.ts` (**zero `any` casts**).
  - `src/components/ui/`: Domain-agnostic primitives (`PageHeader`, `SectionCard`, `Button`, `Field`, `InlineAlert`, `EmptyState`, `ConfirmDialog`, `Modal`, `TabNav`, `StatCard`, `SplitPane`, `PaginationBar`).
  - `src/components/<domain>/`: Cohesive panels owned by one page (`governance/`, `operations/`, `query/`).
  - `src/pages/<Name>Page.tsx`: Route orchestrator (`PageHeader` + tabs/split layout + domain panels), lazy-loaded via `React.lazy()` in `src/App.tsx`.
  - `src/store/`: Client session (`session.ts`) & theme (`theme.ts`, defaults to `'light'`).
- **Explicit State Separation:**
  - Server data & caching → `@tanstack/react-query`
  - Resource/view navigation (tabs, trace, doc) → Clean semantic paths + minimal `URLSearchParams`
  - Auth token, active tenant (`tenantHint`), active workspace (`workspaceHint`) → `src/store/session.ts`

## 2. Clean Semantic URLs & Navigation Flow (Zero `?tenant=...`)
- **NEVER** append `?tenant=...` to browser URLs or `NavLink` targets. Active tenant context stays in `session.ts` and is sent via `X-Tenant-Hint` header.
- **Canonical Drill-Down IA:**
  - `/workspaces` (searchable/paginated list) → click card → `/workspaces/:workspaceId` (Breadcrumb `Workspaces › <Name>` + tabs: `Danh sách Bot` | `Thành viên & Trần quyền` | `Kho tài liệu`).
  - Never duplicate the same management screen in two different top-level tabs.
- **Sidebar Grouping:** Follow user workflow (`Không gian làm việc` → `Giám sát` → `Quản trị`), filtered strictly by real capabilities from `/v1/auth/me`.

## 3. Semantic Design Tokens & Theme Parity (Zero Raw `bg-white` / `slate-*`)
- **100% Semantic Tokens:** Always use EAIS CSS variables (`bg-canvas`, `bg-surface`, `bg-surface-muted`, `border-line`, `border-line-strong`, `text-ink`, `text-ink-muted`, `text-ink-subtle`, `bg-ok-soft`/`text-ok`, `bg-warn-soft`/`text-warn`, `bg-danger-soft`/`text-danger`, `bg-accent-soft`/`text-accent`, `bg-brand-gradient`, `.brand-dot`).
- **Forbidden Raw Palette Classes:** NEVER write `bg-white`, `bg-slate-*`, `border-slate-*`, `text-slate-*`, `bg-rose-*`, `bg-amber-*`, `bg-emerald-*`, or `bg-blue-*` in pages/components (deterministically blocked by `scripts/ci/fe_gate.sh`) so both **Light Mode** and **Carbon Zinc Dark Mode** stay 100% consistent.
- **Brand Accent Restraint:** Use `variant="brand"` (`bg-brand-gradient`) ONLY for the single primary CTA per screen/card; secondary actions use `secondary` or `ghost`.
- **Zero Native Browser Dialogs:** NEVER call `window.confirm()` or `window.alert()` — always use `<ConfirmDialog>` or `<InlineAlert>` (enforced by `scripts/ci/fe_gate.sh`).

## 4. Collection/List, Resizable Layout & Zero-Hardcode Rules
- **No Unbounded Plural Lists:** Every plural entity list (`Workspaces`, `Bots`, `Documents`, `Members`, `Audit Chain`) MUST include `ListSearchBar` + `PaginationBar` (or cursor `"Tải thêm"` for chat feeds). Every embedded/modal/wizard list MUST be height-bounded (`max-h-72 overflow-y-auto` or `max-h-96 overflow-y-auto`).
- **Resizable Split Workspaces:** Use `<SplitPane>` / `ResizeHandle` (`src/components/ui/SplitPane.tsx`) with `lg:w-auto` flex sizing, pointer capture, keyboard resize (`ArrowLeft`/`ArrowRight`), double-click reset, and `localStorage` persistence for side-by-side chat/inspector views.
- **Zero Silent Hardcoded Defaults:** Creation forms MUST start empty (`useState('')` / `useState([])`) for domain choices (`agent_type`, `port`, `sslmode`, `scopes`, `crud_rights`, `subordinate_access`, `resource_type`, `access_level`) and require explicit user selection.
- **Fail-Closed Auth & 4 UI States:** Unauthenticated/`401`/`403` redirects to `/login`. Every async panel MUST handle `Loading`, `Empty` (`<EmptyState>`), `Error` (`<InlineAlert>`), and `Success`.
- **Zero External Vendor Names & Zero Readback Secrets:** Keep all UI copy/tokens strictly EAIS-branded; never persist/re-display raw API keys after creation.

## 5. Mandatory Verification Gate
```bash
./scripts/ci/fe_gate.sh
cd ui/web && bun run typecheck && bun run build
```
Verify live across desktop (`1440x900`) and mobile (`390x844`) in Light & Dark modes with **0 console errors**, **0 `?tenant=` URLs**, and **0 horizontal overflow**.
