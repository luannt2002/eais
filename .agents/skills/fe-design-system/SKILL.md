---
name: fe-design-system
description: Design tokens, Cobalt Blue & Crimson Red enterprise branding, primitive components, and page recipes for the EAIS console (ui/web). Use when building or restyling screens, adding themes, or extracting shared UI primitives. Pairs with fe-feature-builder (structure) and unslop (audit passes).
---

# EAIS Console Design System — Progressive Disclosure Router

Calm, high-trust enterprise AI control room: **Cobalt Blue (`#1e40af`)** primary identity + restrained **Crimson Red (`#dc2626`)** brand accents, Light/Dark WCAG AA (`>= 4.5:1`), zero inline-style slop.

## Non-Negotiable Visual Rules
1. **Semantic Tokens Only (`ui/web/src/index.css`):** Never write raw hex, `bg-white`, `bg-slate-900`, `bg-rose-50`, inline `style={{ ... }}`, `onMouseEnter` DOM mutations, or `window.innerWidth` in JSX.
2. **Restrained Brand Hierarchy:** 1 `<Button variant="brand">` (Blue→Red gradient) per view; `<Button variant="primary">` (`bg-brand text-white`) for form submits; `<Button variant="secondary">` for cancel; `<Button variant="danger">` + `<ConfirmDialog>` for destructive actions. Keep `.brand-dot` distinct from `InlineAlert tone="danger"`.
3. **Data Density & Typography:** `tabular-nums` on every number/metric/duration; `font-mono` on IDs, slugs, hashes, SQL, API key prefixes. Never dump raw `JSON.stringify(...)` into user list rows.
4. **Fail-Closed UI & Zero Silent Defaults:** Filter sidebar AND `<TabNav>` by `me.capabilities`; never render orphan child panels without a parent; initialize meaningful `<select>` / permission toggles empty (`-- Chọn ... --`); auto-slugify via `ui/web/src/lib/slug.ts`.
5. **Reuse Primitives (`ui/web/src/components/ui/`):** `Button`, `Field` (`TextInput`/`SelectInput`/`TextArea`), `InlineAlert`, `EmptyState`, `ConfirmDialog`, `SplitPane`, `PageHeader`, `SectionCard`, `TabNav`, `StatCard`, `CommandPalette`.

## Mandatory Verification
`./scripts/ci/fe_gate.sh && cd ui/web && bun run typecheck && bun run build`
*(Inspect rendered screens at `1440x900` Light & Dark with 0 console errors.)*

## On-Demand Deep Reference
Load `.agents/skills/fe-design-system/references/tokens-and-components.md` ONLY when looking up exact Light/Dark token hex tables, component color rules, or `SplitPane` pointer-capture specs.
