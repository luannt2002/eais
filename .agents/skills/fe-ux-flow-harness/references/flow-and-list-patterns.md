# EAIS UI/UX Flow — List Patterns, Canonical Journey & Pre-Ship Gate

## 1. Deterministic Collection & List Matrix
Every plural list in `ui/web/` MUST use one of these 3 patterns (unbounded vertical DOM growth is forbidden):

| List Category | Examples | Mandatory UX Pattern | Technical Rule |
|---|---|---|---|
| **1. Chat / Live Stream** | `Lịch sử phòng` (`/query`), Live Trace Timeline | Fixed-Height Bounded Scroll + Sticky Composer + Load Older (Cursor) | `h-[calc(100vh-14rem)] overflow-y-auto` (or `max-h-[520px]`), `user` right / `assistant` left with X-Ray trigger, `"Tải tin cũ hơn"` via `before_id`/`created_at`. |
| **2. Primary Entity Collections** | `Workspaces`, `Bots`, `Documents`, `Members`, `Approvals`, `Audit Chain` | Toolbar (Search + Status Filter) + Bounded Table/Grid + Pagination / Keyset Cursor | Show `Hiển thị X–Y / tổng N` + `Trang trước / Trang sau` (or `Tải thêm` cursor `(created_at, id)`). Never dump > 25 rows unpaginated. |
| **3. Embedded Child Lists** | `DataSources` on 1 Bot, `API Keys`, `Document Picker` | Bounded Scroll Container + Sticky Count Header | `max-h-72 overflow-y-auto divide-y divide-line` with count header (`Nguồn đã gắn (N)`). |

## 2. Canonical EAIS Product Flow Map
```text
[1. Đăng nhập SSO (/login)] → [2. Workspaces (/workspaces)] → [3. Chi tiết Workspace (/workspaces/:id)]
   ├── Tab 1: Danh sách Bot → [4. Bot Studio 4 Bước (/workspaces/:id/bots/:agent_id)]
   │     Step 1: Base Info & Prompt (draft) → Step 2: DataSources → Step 3: Harness & Activate → Step 4: Scoped API Key + Chat
   ├── Tab 2: Thành viên & Trần quyền CRUD
   └── Tab 3: Kho tài liệu

[5. Hỏi đáp & Thử nghiệm (/query)] — <SplitPane>: Chat cuộn nội bộ (trái) | Bằng chứng / SQL / X-Ray (phải)
[6. Quản trị Công ty (/governance & /access)] — Duyệt 4 mắt, Audit Chain (Keyset), RBAC, Org Tree, API Keys
```

## 3. Clean Semantic URLs
- `/workspaces` → Workspace directory
- `/workspaces/:workspaceId` → Workspace detail (`?tab=bots|members|documents`)
- `/bots` → Active Workspace Bot Studio
- `/query` → AI Chat & Evidence SplitPane
- `/governance` → 4-Eyes Approvals, Audit Chain & Analytics
- `/access` → Organization RBAC, Members, Org Tree, API Keys & IT Security

## 4. Pre-Ship Visual & Flow Gate
1. **Flow Clarity:** First-time user goes `Login → Workspace → Bot → Test Chat` without guessing.
2. **List Discipline:** Every plural list has bounded scroll or pagination/cursor controls.
3. **Zero Nested-Box Clutter:** Max 1 border depth; `p-6` / `gap-6`; primary text `>= 14px`.
4. **Light + Carbon Dark Verified:** Zero raw `bg-white` / `bg-slate-900` / `bg-rose-50`; live screenshot verified at `1440x900` with 0 console errors.
