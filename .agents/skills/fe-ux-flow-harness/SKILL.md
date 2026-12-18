---
name: fe-ux-flow-harness
description: >-
  Product-flow, Information Architecture, and Collection/List UX Harness for EAIS (ui/web).
  Distills Don't Make Me Think (Steve Krug), The Design of Everyday Things (Don Norman),
  Refactoring UI (Wathan & Schoger), and About Face (Alan Cooper) into deterministic
  screen-flow, drill-down, bounded-scroll, and keyset-cursor pagination rules.
  MUST be read before designing or rebuilding any page or list in ui/web.
---

# EAIS UI/UX Flow & Collection Harness

Use this harness BEFORE writing any React screen or list component. A bug-free feature with a confusing flow or unbounded list is still a **failed UI**.

---

## 1. Core UX Mindset (Distilled from 4 Foundational Books)

### A. *Don't Make Me Think* (Steve Krug) — Self-Evident Navigation
- **Zero-guesswork entry:** Every screen must answer 3 questions within 2 seconds: *Where am I?* (Breadcrumb + `PageHeader`), *What can I do here?* (1 obvious primary CTA), *Where do I go next?* (Clear row click / next-step button).
- **Omit needless words & dev jargon:** Replace technical dumps (`ROLE_SCOPE_ALL`, `L100`, raw JSON strings) with concise operational Vietnamese labels.
- **Persistent spatial orientation:** Always show Breadcrumbs on drill-down screens (`Workspaces / Kinh doanh 2026 / Bot: Trợ lý Chính sách`).

### B. *The Design of Everyday Things* (Don Norman) — Signifiers, Constraints & Feedback
- **Clear Conceptual Model (Drill-Down Hierarchy):** Never scatter parent and child resources across unrelated menus. Follow the real business tree:
  `Organization → Workspaces → (Bots | Members | Documents) → Bot 4-Step Studio → Run / Test Chat`.
- **Forcing Functions & Constraints:**
  - Hide or lock actions the user lacks permission for (Fail-Closed Tabs & Nav).
  - Never render orphan child panels when no parent is selected (no empty `Workspace: ` cards).
  - Never silently pre-select high-impact choices (`agent_type`, `sslmode`, `crud_rights`, `scopes`) — start empty with `-- Chọn ... --`.
  - Gate every destructive action behind `<ConfirmDialog>`.
- **Immediate, Honest Feedback:** Every async action shows loading spinner + semantic `<InlineAlert>` result; every async list shows Skeleton / Empty with CTA / Error with Retry / Success.

### C. *Refactoring UI* (Adam Wathan & Steve Schoger) — Hierarchy, Whitespace & Restraint
- **Hierarchy via Size + Weight + Contrast (not boxes inside boxes):**
  - **Max 1 card border depth:** Never nest `card > bordered-box > bordered-list-item > bordered-badge`. Use subtle `divide-y divide-line` or `bg-surface-muted` instead of stacked borders.
  - **Generous breathing room:** Use `p-6` on main cards, `gap-6` between major sections, `14px` (`text-sm`) for primary content (reserve `12px` `text-xs` strictly for metadata/captions).
  - **One primary action per view:** 1 `variant="brand"` CTA for the main screen goal; `variant="primary"` (Cobalt Blue) for form submit; `variant="secondary"` for cancel/edit; `variant="danger"` for destructive actions.

### D. *About Face* (Alan Cooper) — Goal-Directed Layouts & Resizable Panes
- **Match Layout Pattern to User Goal:**
  - **Collection Management (`Workspaces`, `Bots`, `Members`, `Documents`):** Search/Filter bar → Scannable Grid or Table → Click row to Drill Down.
  - **Sequential Creation (`Create Bot`):** Locked Stepper Wizard (Step 1 creates `draft` → unlocks Steps 2–4); **Edit Mode** unlocks free tab jumping.
  - **Dual-Context Inspection (`Chat + Evidence/Trace`, `SQL + Results`):** Resizable 2-column `<SplitPane>` with independent internal scrollbars (`h-[calc(100vh-...)]`) so neither side pushes the other off-screen.

---

## 2. Deterministic Collection & List Rules (Scroll vs. Cursor vs. Pagination)

**FORBIDDEN:** Rendering an unbounded vertical list that grows the entire browser document endlessly (e.g. raw chat history walls or 200-row tables without scroll bounds or pagination).

Every plural list in `ui/web/` MUST declare which of these **3 patterns** it uses:

| List Category | Examples in EAIS | Mandatory UX Pattern | Technical Rule |
|---|---|---|---|
| **1. Chat / Conversation / Live Stream** | `Lịch sử phòng` (`/query`), Live Trace Timeline | **Fixed-Height Bounded Scroll + Sticky Composer + Load Older (Cursor)** | Container `h-[calc(100vh-14rem)] overflow-y-auto` (or `max-h-[520px]`), chat bubbles (`user` right-aligned subtle blue tint, `assistant` left-aligned surface card with X-Ray trigger), `"Tải tin cũ hơn"` button via keyset cursor (`before_id` / `created_at`). |
| **2. Primary Entity Collections** | `Workspaces`, `Bots`, `Documents`, `Members`, `Approvals`, `Audit Chain` | **Toolbar (Search + Status Filter) + Bounded Table/Grid + Pagination / Keyset Cursor Footer** | Show `Hiển thị X–Y / tổng N` + `Trang trước / Trang sau` (or `Tải thêm` cursor `(created_at, id)`). Never dump > 25 rows unpaginated into the DOM. |
| **3. Embedded Child Lists (Inside a Form/Step)** | `DataSources` on 1 Bot, `API Keys` on 1 Bot, `Document Picker` checkboxes | **Bounded Scroll Container + Sticky Count Header** | `max-h-72 overflow-y-auto divide-y divide-line` with count header (`Nguồn đã gắn (N)`) so adding 20 items never pushes the step navigation buttons off-screen. |

---

## 3. Canonical EAIS Product Flow Map (Single Unambiguous Journey)

```text
[1. Đăng nhập SSO (/login)]
        │  (OIDC/PKCE → Verify eais_tenant_members → Load RBAC)
        ▼
[2. Workspaces (/workspaces)]   ◄── Danh sách Workspace (Search + Filter + Pagination + "+ Tạo Workspace")
        │  (Click 1 Workspace → Breadcrumb: Workspaces / <Tên WS>)
        ▼
[3. Chi tiết Workspace (/workspaces/:id)]
        ├── Tab 1: Danh sách Bot  ──► Click "+ Tạo Bot" / Click 1 Bot
        │                                    │
        │                                    ▼
        │                             [4. Bot Studio 4 Bước (/workspaces/:id/bots/:agent_id)]
        │                                 Step 1: Base Info & Prompt (draft)
        │                                 Step 2: DataSources (Upload/Docs/URL | DB Test + Tables)
        │                                 Step 3: Harness, CRUD Ceiling & Activate (Readiness Gate)
        │                                 Step 4: Scoped API Key + cURL + "Mở thử nghiệm Chat →"
        ├── Tab 2: Thành viên & Trần quyền CRUD (của đúng Workspace này)
        └── Tab 3: Kho tài liệu (của đúng Workspace này)

[5. Hỏi đáp & Thử nghiệm (/query)]
        └── <SplitPane> (Kéo co giãn 2 cột độc lập):
              Trái: Chọn Bot + Khung Chat cuộn nội bộ + Ô nhập dính đáy
              Phải: Bằng chứng / SQL / X-Ray Trace (cuộn độc lập)

[6. Quản trị Công ty (/governance & /access)]
        ├── Duyệt 4 mắt, Nhật ký kiểm toán (Keyset Cursor), Thống kê & Chi phí
        └── Thành viên tổ chức, Cây phân cấp, Chia sẻ tay, Bảo mật & IT
```

---

## 4. Clean Semantic URLs (Zero Internal Parameter Leaks)
- **NEVER** append `?tenant=...` or internal auth/session hints to browser URLs. Tenant context is carried strictly via authenticated session + `X-Tenant-Hint` HTTP header.
- Use clean, resource-identifying RESTful UI paths:
  - `/workspaces` → Workspace directory
  - `/workspaces/:workspaceId` → Workspace detail (`?tab=bots|members|documents`)
  - `/bots` → Active Workspace Bot Studio
  - `/query` → AI Chat & Evidence SplitPane
  - `/governance` → 4-Eyes Approvals, Audit Chain & Analytics
  - `/access` → Organization RBAC, Members, Org Tree, API Keys & IT Security

---

## 5. Pre-Ship Visual & Flow Gate (Mandatory Before Declaring Any UI Done)

1. **Flow Clarity:** Can a first-time user go `Login → Workspace → Bot → Test Chat` without guessing which sidebar item to click?
2. **List Discipline:** Does EVERY plural list have a bounded scroll height OR pagination/cursor controls?
3. **Zero Nested-Box Clutter:** No 3-level nested borders; generous spacing (`p-6`, `gap-6`); primary text ≥ `14px`.
4. **Light + Carbon Dark Verified:** Zero raw `bg-white` / `bg-slate-900` / `bg-rose-50`; live browser screenshot verified at `1440×900` with 0 console errors.
