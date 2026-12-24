---
name: govtech-financial-workbench-ui
description: Design and implement clean, high-trust, responsive GovTech and public-finance workbench interfaces (React/TypeScript/Tailwind) for Vietnamese administrative officers and multi-tenant EAIS workbenches. Use whenever building, refactoring, or auditing `/sheetops` screens, audit tables, What-If budget rebalancers, or tenant settings.
---

# GovTech Financial Workbench UI Skill (High-Trust Public Finance)

## 1. Core Design Philosophy (GOV.UK + Financial Workbench)
- **Task-First, Zero Friction:** Organize screens around real administrative jobs (Tenant-driven Workflow Handlers + 1 Universal Dropzone), never around internal engineering concepts.
- **Plain Administrative Copy:** Name every button, tab, and field in the user's real vocabulary (*Cài đặt đơn vị*, *Người ký*, *Mốc khóa sổ*, *Báo lỗi gửi Zalo*). Never expose engineering jargon (`Harness`, `Playbook`, `SKILL-01`, `ROLE-01`, `org_name`, `dept_name`, `JSON`) on default officer-facing screens — hide technical configuration behind an explicit `Nâng cao (IT)` toggle.
- **Data-Driven Multi-Tenant UI:** Never hardcode tenant names, unit codes, or task lists in React or Go. Render task cards, deadlines, pinned sources, and rules dynamically from the active tenant's PostgreSQL config/harness.

## 2. Visual Tokens (EAIS Semantic Tokens — Strict Anti-Slop)
- **Forbidden:** Multi-color gradients on buttons/icons, decorative pulsing dots next to titles, heavy drop shadows, raw Tailwind palette classes (`bg-white`, `bg-slate-*` — always use EAIS semantic tokens `bg-canvas`, `bg-surface`, `border-line`, `text-ink`, `text-ink-muted`, `bg-brand`, `bg-ok-soft`, `text-ok`, `bg-danger-soft`, `text-danger`, `bg-warn-soft`, `text-warn`).
- **Typography:** Clean Vietnamese-ready sans-serif. Every monetary figure, percentage, diff, and row count MUST use `tabular-nums` and `text-right`.

## 3. Enterprise Financial Table & Responsive Invariants
- **Alignment:** Left-align text columns and their headers; right-align numeric/currency columns and their headers.
- **Wide Tables:** Wrap in `overflow-x-auto` with `sticky left-0 bg-surface` on the identifier column.
- **Target Viewports:** Zero horizontal page overflow at `1440x900`, `1366x768`, `1024x768`, and `390x844`.
- **Smart Sidebar Collapse:** Default sidebar to a `64px` icon rail when the tenant exposes only 1 module; below `1024px` use a drawer.
- **Zero Nested Vertical Scrollbars:** Never trap settings cards or form sections inside fixed `max-h-[...] overflow-y-auto` boxes. Paginate long result tables instead.
- **No Dead Buttons:** Every visible button must be wired to a live backend endpoint or cleanly omitted.
