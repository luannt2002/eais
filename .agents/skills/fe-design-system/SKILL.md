---
name: fe-design-system
description: Design tokens, Cobalt Blue & Crimson Red enterprise branding, primitive components, and page recipes for the EAIS console (ui/web). Use when building or restyling screens, adding themes, or extracting shared UI primitives. Pairs with fe-feature-builder (structure) and unslop (audit passes).
---

# EAIS Console Design System (Cobalt Blue & Crimson Red Control Plane)

Goal: a calm, high-trust enterprise AI control room with crisp **Cobalt Blue (`#1e40af`)** primary identity and restrained **Crimson Red (`#dc2626`)** brand accents — engineered for data density, Light/Dark WCAG AA contrast, and zero inline-style slop.

---

## 1. Brand & Semantic Tokens (Single Source: `ui/web/src/index.css`)

Never write raw hex, `slate-*` surfaces, inline `style={{ ... }}`, or `onMouseEnter` DOM mutations. Always use semantic Tailwind v4 utilities:

| Role | Utility | Light Mode | Dark Mode | Usage |
|---|---|---|---|---|
| **Page Canvas** | `bg-canvas` | `#f8fafc` | `#0b1220` | Outer viewport background |
| **Card / Panel** | `bg-surface` + `border border-line` + `rounded-card` | `#ffffff` | `#111a2e` | Primary elevated cards |
| **Subtle Fill** | `bg-surface-muted` | `#f1f5f9` | `#16213a` | Table heads, code blocks, sub-panels |
| **Ink Hierarchy** | `text-ink` / `text-ink-muted` / `text-ink-subtle` | `#0f172a` / `#475569` / `#64748b` | `#e6ecf5` / `#a8b5cc` / `#8494b0` | Headings, body, captions |
| **Brand Primary (Blue)** | `bg-brand` / `hover:bg-brand-hover` / `bg-brand-soft` | `#1e40af` / `#1e3a8a` / `#eff6ff` | `#3b82f6` / `#2563eb` / `#172554` | Solid primary buttons, active nav, focus rings |
| **Brand Accent (Red)** | `text-brand-accent` / `.brand-dot` | `#dc2626` | `#ef4444` | 6px title dot, thin 2px accent rules ONLY |
| **Brand Gradient** | `.bg-brand-gradient` / `.bg-brand-gradient-h` | `135deg #1e40af → #dc2626` | `135deg #2563eb → #dc2626` | Hero CTA (`Button variant="brand"`), PageHeader icon tile, progress bars |
| **Semantic Status** | `ok`/`ok-soft`, `warn`/`warn-soft`, `danger`/`danger-soft` | Emerald / Amber / Rose | Tuned dark tints | Verified, draft/warning, error/blocked/delete |

---

## 2. Component → Color Usage Matrix (Quick Reference)

| Component | Style Rule | Avoid |
|---|---|---|
| **Page CTA (1 per screen)** | `<Button variant="brand">` (Blue→Red gradient) for Login / Create Bot / Activate | Putting gradient on >1 button per card |
| **Form / Table Action** | `<Button variant="primary">` (Solid Cobalt Blue `bg-brand text-white`) | Dark `bg-slate-900` (invisible in Dark Mode) |
| **Secondary / Cancel** | `<Button variant="secondary">` (Surface + `border-line-strong`) | Low-contrast ghost buttons for important actions |
| **Destructive Action** | `<Button variant="danger">` + `<ConfirmDialog>` | `window.confirm()` or brand red gradient |
| **Page Header** | `PageHeader` with `.bg-brand-gradient` icon tile + `.brand-dot` after title | Full-width loud gradient banners on data tables |
| **Active Navigation** | `bg-accent-soft text-accent` + 2px left indicator | Heavy filled boxes or multi-color nav items |
| **Alerts & Feedback** | `<InlineAlert tone="info|success|warning|danger">` | Ad-hoc `rose-50` / `emerald-50` divs |
| **Form Controls** | `<Field>` + `<TextInput>` / `<SelectInput>` / `<TextArea>` (36px uniform height) | Copy-pasting `INPUT_CLS` or unlabeled cramped rows |
| **Empty States** | `<EmptyState icon={...} title="..." description="..." action={...} />` | Blank panels or empty `Workspace: ` headings |

---

## 3. Do's & Don'ts (Enterprise Control Plane Discipline)

### DO
1. **Reserve Blue→Red gradient for high-signal focal points only:** Login CTA, `PageHeader` icon tile, progress bars, and hero empty-state CTA.
2. **Keep Crimson Red brand accents visually distinct from `danger` errors:** Use `.brand-dot` (6px) and thin top rules for branding; use `InlineAlert tone="danger"` + `AlertCircle` icon for errors/blocks.
3. **Guarantee WCAG AA (≥ 4.5:1) in BOTH Light and Dark Mode:** Never use `#1e40af` text directly on `#0b1220` dark canvas — always use `text-accent` (`#60a5fa` in dark) or `text-white` on `bg-brand`.
4. **Use `tabular-nums` on every number/metric/duration** and `font-mono` on IDs, slugs, hashes, SQL, and API key prefixes.
5. **Confirm every destructive action** (delete workspace, delete bot, remove data source, revoke key) via `<ConfirmDialog>` supporting `Esc` and backdrop click.

### DON'T
1. **Never use inline `style={{ ... }}` or `onMouseEnter` JS hover mutations** — all hover/focus/theme transitions live in CSS tokens and Tailwind utilities.
2. **Never use `window.innerWidth` in JSX** — use responsive Tailwind breakpoints (`sm:`, `md:`, `lg:`).
3. **Never dump raw JSON** (`JSON.stringify(...)`) into end-user list rows — format concise human summaries.
4. **Never hardcode external company/vendor names** in code, labels, or skill files (enforced by `vendor_gate_test.go`).

---

## 4. Primitives in `ui/web/src/components/ui/`

- `Button.tsx` (`brand | primary | secondary | ghost | danger`)
- `Field.tsx` (`Field`, `TextInput`, `SelectInput`, `TextArea`)
- `InlineAlert.tsx` (`info | success | warning | danger`)
- `EmptyState.tsx`
- `ConfirmDialog.tsx`
- `SplitPane.tsx` (`useResizableWidth`, `ResizeHandle`, `SplitPane` — drag-to-resize panels with pointer capture, `localStorage` persistence, double-click reset, keyboard `ArrowLeft`/`ArrowRight`)
- `PageHeader.tsx`, `SectionCard.tsx`, `TabNav.tsx`, `StatCard.tsx`, `CommandPalette.tsx`

---

## 5. Enterprise UI/UX Architecture Patterns (Apply Proactively Everywhere)

1. **Resizable Split Layouts (`SplitPane` & `ResizeHandle`):**
   - Use `useResizableWidth` + `<ResizeHandle>` for persistent sidebars (`210px–380px`) and 2-column inspector workspaces (`SplitPane`: Chat + Evidence, List + Detail, SQL + Results).
   - Always use Pointer Events with `setPointerCapture`, `user-select: none` while dragging, `role="separator"` + `tabIndex={0}` keyboard support, double-click reset, and mobile stack collapse (`< lg`).
2. **Fail-Closed Permission-Filtered Navigation & Tabs:**
   - Filter BOTH top-level sidebar items AND in-page `<TabNav>` tabs against `me.capabilities` (never render tabs a user cannot access).
   - Never render orphan child panels when the parent selection is empty (e.g. hide Workspace Members when no Workspace exists/selected; render `<EmptyState>` with a direct CTA instead).
3. **Zero Hardcoded Silent Defaults:**
   - Initialize all meaningful `<select>` and permission-toggle states empty (`''` / `[]`) with an explicit `-- Chọn ... --` placeholder; disable submit until the user makes an intentional choice.
   - Auto-generate slugs from display names (`lib/slug.ts`) so users type human names first while still allowing manual slug override.
4. **Proactive Visual Self-Audit Checklist (Never Wait to Be Reminded):**
   - Check contrast in BOTH Light & Dark Mode (no `bg-slate-900` primary buttons, no `bg-white` / `bg-rose-50` raw light surfaces).
   - Check every destructive button is gated by `<ConfirmDialog>`.
   - Check zero truncated labels/placeholders, zero raw JSON dumps, zero dev-jargon badges (`ROLE_SCOPE_ALL`, `L100`).

---

## 6. Mandatory Verification Workflow

1. Read `fe-ux-flow-harness/SKILL.md`, this file, and `fe-unslop/SKILL.md` before building or restyling any screen.
2. Enforce bounded scroll / pagination / keyset cursor on every plural list and follow the canonical drill-down flow (`Workspaces → Workspace Detail → Bots → Bot Studio → Query`).
3. Reuse primitives from `src/components/ui/` (extract new ones if needed, `<= 220` lines).
4. Run `./scripts/ci/fe_gate.sh && cd ui/web && bun run typecheck && bun run build`.
5. Inspect live rendered screens in the browser (Desktop `1440×900`, Light & Dark, 0 console errors, 0 truncated text, 0 empty orphan cards) before declaring done.
