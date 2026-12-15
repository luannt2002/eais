# EAIS Frontend Architecture, SOLID & UI/UX Rules (`ui/web/`)

Follow these non-negotiable invariants on every change in `ui/web/`. Pair with `.agents/skills/fe-feature-builder/SKILL.md` and `.agents/skills/fe-unslop/SKILL.md`.

## 1. SOLID & Module Boundaries
- **Single Responsibility (SRP) & Exact File Placement (`ui/web/src/`):** Target `<= 350` lines per module (route pages `<= 250` lines). Place every piece of code strictly by role:
  - `src/api/<domain>.ts`: Typed fetch clients & DTOs for ONE domain, re-exported via `src/api/client.ts` (zero `any` casts — enforced by `scripts/ci/fe_gate.sh`).
  - `src/components/ui/`: Domain-agnostic reusable primitives (`PageHeader`, `StatCard`, `CommandPalette`, `ConfigDiffDrawer`, `HourlyTimelineChart`, `StageLatencyPanel`, `KnowledgeGapsPanel`).
  - `src/components/<domain>/`: Cohesive tab/feature panels owned by one page (e.g. `components/governance/`, `components/operations/`).
  - `src/pages/<Name>Page.tsx`: Thin route orchestrator ONLY (reads `URLSearchParams`, renders `PageHeader` + tab switcher + delegates body to domain panels).
  - `src/store/`: Client session & UI preference stores (`session.ts`, `theme.ts`).
- **Explicit State Separation:**
  - Server data & caching → `@tanstack/react-query`
  - Tab/filter/trace navigation → `URLSearchParams`
  - Auth token & active tenant (`tenantHint`) → `src/store/session.ts`
- **Lazy Routes:** Keep all route pages lazy-loaded via `React.lazy()` in `src/App.tsx`.

## 2. Fail-Closed Security & Multi-Tenant Parity
- **100% Fail-Closed Auth:** Unauthenticated, `401`, `403`, or unreachable `/v1/auth/me` MUST redirect to `/login`; never render `<AppShell />` without verified identity.
- **Zero Hardcode / Zero Mock:** Never hardcode URLs, credentials, sample presets, or tenant/company/external-project names. All tenant lists, commands, documents, and configs come live from EAIS APIs.
- **Zero Readback Secrets:** Never persist or display raw BYOK keys or long-lived Agent API keys after creation.

## 3. Responsive, Accessible & Anti-Slop UI/UX
- **Mobile-First Responsive:**
  - Mobile/tablet (`< lg`): sticky top header + slide-over navigation drawer (auto-close on navigation, backdrop click, or `Esc`).
  - Desktop (`>= lg`): sticky full-height sidebar (`lg:sticky lg:top-0 lg:h-screen`) + 2-column inspection splits (`xl:grid-cols-12` or `xl:grid-cols-2`).
  - **CSS Sticky Rule:** Always use `overflow-x: clip` (NEVER `overflow-x: hidden`) on `html, body` so `position: sticky` works on all descendants with zero horizontal overflow at `390px` and `1440px`.
  - Flexible headers (`min-h-14 flex-wrap gap-2`), wrapping tab bars, responsive padding (`p-4 sm:p-6`).
- **Accessibility & Enterprise Precision:** Crisp `focus-visible` rings, `Esc` + backdrop close on all drawers/modals, `tabular-nums` on all metrics/IDs/durations, semantic status badges only (`emerald`, `amber`, `rose`, `sky`), zero decorative gradients or emoji chrome.
- **4 Mandatory UI States:** Every async panel MUST handle `Loading`, `Empty`, `Error`, and `Success` explicitly.

## 4. Mandatory Verification Gate
```bash
./scripts/ci/fe_gate.sh
cd ui/web && bun run typecheck && bun run build
```
Verify live interaction across desktop (`1440x900`) and mobile (`390x844`) with **0 console errors** and **0 unexpected HTTP 4xx/5xx errors**.
