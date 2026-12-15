# EAIS Web Console — Frontend Engineering Constitution (`ui/web/AGENTS.md`)

Keep this console fast, lean, and zero-slop on every change. Rules are enforced by deterministic tooling, not prose.

## 1. Directory Boundaries
- `src/api/` — Typed HTTP client (`client.ts`) & backend contract DTOs (`types.ts`). Never duplicate request types inside pages.
- `src/store/` — Minimal client session state (`session.ts`: baseUrl, ssoPortalUrl, token, tenantHint, recent turns). Never store server cache here.
- `src/components/` — Reusable UI primitives (`AppShell`, `StatusBadge`).
- `src/pages/` — Route-level views (`AccessPage`, `AuthCallbackPage`, `EvidencePage`, `IngestPage`, `QueryPage`). Every route MUST be lazy-loaded via `React.lazy()`.

## 2. 4-Tier Frontend Harness Invariants
1. **Contract & Type Gate:** `strict: true` + `noUncheckedIndexedAccess: true` in `tsconfig.json`. Zero `any`, zero unverified field assumptions.
2. **Anti-Slop Gate:** Zero dead code, zero unused imports/exports, zero `fetch()` inside `useEffect` (use TanStack Query `useQuery` / `useMutation`).
3. **Performance & Bundle Gate:**
   - Route-level code splitting (`React.lazy` + `Suspense`).
   - Vendor chunk splitting via `manualChunks` in `vite.config.ts` (`react`, `router`, `query`, `icons`).
   - Prefer native HTML/CSS (`<dialog>`, `<details>`, CSS transitions) over heavy JS libraries.
4. **Runtime & UX Gate:** Every data-driven view MUST handle all 4 states explicitly: `Loading`, `Empty`, `Error` (with actionable retry), and `Success`. Never leak bearer tokens into URL query strings (use URL fragment `#` on OAuth callback and clear history immediately).

## 3. Mandatory Verify Gate (Run Before Finishing Any Task)
```bash
bun run typecheck && bun run build
```
