---
name: fe-unslop
description: Audit and refine frontend UI against AI-slop defaults using a 5-line creative direction and 9 ordered passes (Spacing, Color, Icons, Copy, Typography, Layout, Details, Visuals, Motion). Use whenever designing, reviewing, or polishing screens in ui/web.
---

# Unslop Frontend Design Workflow (Adapted from heydamir/unslop)

## 1. Anti-Slop Invariants for EAIS Control Console
- Zero decorative purple/indigo gradients, zero glowing neon shadows, zero emoji labels in UI chrome.
- Enterprise financial & control plane precision: ALWAYS use semantic tokens from `ui/web/src/index.css` (`bg-canvas`, `bg-surface`, `bg-surface-muted`, `border-line`, `text-ink`, `text-ink-muted`, `text-ink-subtle`) so Light and Dark themes stay synchronized — NEVER hardcode `slate-*` or `white` surfaces.
- Reserve chromatic accents strictly for semantic tokens:
  - `ok` / `ok-soft`: verified truth, `GREEN`, `completed`, `PASS`, `active`
  - `warn` / `warn-soft`: `YELLOW`, `CLARIFICATION`, `QUARANTINE`, `draft`, `NeedsReview`
  - `danger` / `danger-soft`: `RED`, `SOURCE_CONFLICT`, `403`, `failed`, policy violation, destructive actions
  - `accent` / `accent-soft`: active selection, `SQL_QUERY` / `RAG` route metadata
- Always use shared primitives from `src/components/ui/` (`Button`, `Field`/`Input`/`Select`, `InlineAlert`, `EmptyState`, `ConfirmDialog`, `SectionCard`) — never copy-paste `INPUT_CLS` or call `window.confirm`.
- All numbers, currency, durations (`ms`), tokens, and IDs MUST use `tabular-nums` (and `font-mono` for IDs, versions, hashes, and formulas).

## 2. 5-Line Creative Direction (EAIS Default)
1. **Tone:** Calm, high-trust financial/enterprise control room — zero marketing fluff.
2. **Hierarchy:** Primary action or answer left; verifiable evidence, conflicts, and trace metadata right.
3. **Density:** Compact, scannable tables and key-value inspectors modeled after Linear and Stripe Dashboard.
4. **Honesty:** Never hide empty states, `nil` values, `SOURCE_CONFLICT`, or `Quarantine` reasons behind vague summaries.
5. **Restraint:** One clear primary button per panel; subtle hover states; motion only for functional feedback.

## 3. 9 Ordered Refinement Passes
Always apply passes in strict order so later passes build on a solid structural foundation:
1. **Spacing** — Consistent 4px/8px rhythm (`p-4`, `p-6`, `gap-4`, `gap-6`); eliminate cramped or uneven padding.
2. **Color** — Neutral canvas + 1px borders; strip decorative color; keep accents semantic only.
3. **Icons** — Uniform `lucide-react` 16px/18px stroke icons; never mix icon weights or add emojis.
4. **Copy** — Direct, operational Vietnamese/technical labels; remove shouty hype and filler text.
5. **Typography** — Clear scale (`text-xs` labels uppercase tracking-wide, `text-sm` body, `text-lg` section titles, `font-mono tabular-nums` metrics).
6. **Layout** — Balanced 2-column inspection splits, sticky navigation rail, responsive collapse on narrow viewports.
7. **Details** — Crisp focus rings, copy-to-clipboard for `trace_id` / `job_id`, clear disabled & loading states.
8. **Visuals** — Clean data tables, structured diff/JSON viewers, explicit status pills.
9. **Motion** — Subtle 150ms transitions for interactive states and loading spinners only.
