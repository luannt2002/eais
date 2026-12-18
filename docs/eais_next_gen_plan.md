# EAIS NEXT-GEN ARCHITECTURE PLAN
*(Lộ trình nâng cấp kiến trúc: Workspace & Agent CRUD · Harness vs System Prompt · Multi-DB Driver Registry · Semantic Metadata Adapter)*

> **Trạng thái:** Đã chốt hướng kiến trúc (2026-12-18). Lưu lại để triển khai từng giai đoạn có kiểm chứng, tránh quên và tránh vá chắp nối.

---

## 1. Đối chiếu Thực trạng vs. Mục tiêu Next-Gen

| Hạng mục | Thực trạng EAIS hiện tại | Mục tiêu Next-Gen |
|---|---|---|
| **Workspace** | Chuỗi `workspace_id` rời rạc, chưa có bảng riêng và chưa có CRUD. | Thực thể độc lập `eais_workspaces` + `eais_workspace_members` thuộc Tenant; 1 user có thể thuộc nhiều Workspace với vai trò khác nhau. |
| **Agent / Worker** | Chỉ có `agent_keys` & `delegations` chung theo token. | Thực thể độc lập `eais_agents` thuộc `(Workspace, Owner)`, mỗi nhân viên tạo được nhiều Agent với ma trận CRUD riêng, nguồn dữ liệu riêng và Harness riêng. |
| **Nguồn dữ liệu (DataSource)** | Rời rạc giữa upload file, sync-url và SQL Pack. | Trừu tượng hóa `DataSource` (`file` / `url` / `database` / `api`), gắn trực tiếp vào từng Agent (Agent chuyên DB chạy độc lập không cần kho file RAG). |
| **Đa hệ quản trị CSDL** | Khóa cứng 100% vào PostgreSQL (`pgx`, cú pháp Postgres). | Kiến trúc `QueryEngineDriver` Registry tách lõi khỏi DB cụ thể; hỗ trợ cắm độc lập `drivers/postgres/`, `drivers/mysql/`, `drivers/mongodb/`. |
| **DB Schema động / Generic (kiểu ABMS CRM)** | Chỉ đọc bảng vật lý (`information_schema.columns`), mù với bảng JSONB/EAV. | Pluggable `MetadataAdapter` đọc định nghĩa nghiệp vụ (modules/fields/relations) thành `LogicalSchema` thống nhất. |

---

## 2. Bốn Trụ Cột Kiến Trúc Bắt Buộc

### Trụ cột 1 — Phân cấp Tài nguyên 4 Tầng (`Tenant → Workspace → Members & Agents`)
- **SSO** tuyệt đối chỉ xác thực danh tính (`sub`), **không** chứa Workspace hay quyền dự án.
- **Tenant (`eais_tenants`):** Ranh giới cách ly tuyệt đối (`FORCE RLS`).
- **Workspace (`eais_workspaces` + `eais_workspace_members`):**
  - Admin (hoặc role có `workspaces.manage`) có đủ CRUD Workspace cho Tenant.
  - Phân quyền thành viên độc lập trên từng Workspace.
- **Agent (`eais_agents`):**
  - Thuộc `(tenant_id, workspace_id, owner_sub)`.
  - Khai báo rõ: `data_sources[]`, `crud_policy` (`create | read | update | delete | export` + cờ yêu cầu Duyệt 4 mắt), `system_prompt`, `harness_config`.
  - **Chặn trần quyền ngay lúc Tạo/Sửa Agent (Creation-Time Ceiling):**
    - Quyền CRUD được gán cho Agent **không bao giờ vượt quá quyền của thành viên (con người) tạo ra nó**.
    - Ví dụ: Admin có full `CRUD` → được tạo Agent full `CRUD` (hoặc hẹp hơn); Nhân viên chỉ có `Read + Create` (không có `Update/Delete`) → giao diện khóa sẵn và API chặn `403` nếu cố cấp `Update/Delete` cho Agent.
  - **Phụ thuộc động vào quyền hiện tại của Member lúc chạy (Runtime Intersection Rule):**
    - `Quyền thực tế của Agent = Quyền cấp cho Agent ∩ Quyền hiện tại của Chủ sở hữu (Member) ∩ Quyền của Người đang gọi`.
    - Nếu chủ sở hữu sau này bị hạ quyền (vd từ full `CRUD` xuống chỉ `Read`) hoặc bị **Tạm khóa (`suspended`)** → toàn bộ Agent của người đó **tự động bị thu hẹp quyền hoặc ngừng hoạt động ngay lập tức**.
  - **Ghi nhật ký kiểm toán 100% hành động (`AuditChain`):**
    - Mọi thao tác (tạo/sửa/xóa Agent, truy vấn đọc, thao tác ghi, và cả các lệnh bị chặn `403`) đều bắt buộc ghi `AuditChain` kèm đủ 2 danh tính: `agent_id` (tác nhân thực hiện) + `owner_sub` / `caller_sub` (con người chịu trách nhiệm) + `workspace_id` + `action` + `decision`.

### Trụ cột 2 — Tách bạch tuyệt đối `System Prompt` vs. `Harness`
- **System Prompt (Không tất định):** Chỉ định vai trò, giọng văn, định dạng trả lời, gợi ý tư duy cho LLM. **Không dùng để bảo mật hay chặn quyền.**
- **Harness (Bộ khung thực thi tất định — Code chạy ngoài LLM):** Kiểm soát cứng 5 khâu:
  1. **DataSource Router:** Chỉ nạp đúng nguồn dữ liệu (`file` / `url` / `database` / `api`) được gắn cho Agent.
  2. **CRUD & Guardrail Gate:** Chặn lệnh vượt quyền trước khi chạy (AST / Pipeline Validator).
  3. **Execution Sandbox:** Timeout, row limit, tài khoản DB chỉ đọc (`ReadOnly`), chống SSRF.
  4. **Verification Gate (High-Trust):** `EXPLAIN` dry-run, `*big.Rat` đối chiếu số liệu, `VerifyRowScope`.
  5. **Approval & Audit:** Hành động ghi đi qua Duyệt 4 mắt (HITL) + ghi `AuditChain`.

### Trụ cột 3 — Driver Registry Đa CSDL (`QueryEngineDriver`)
Tách lõi `execution/dataguard/` khỏi mọi phụ thuộc vào PostgreSQL. Core chỉ gọi qua 1 interface duy nhất:
1. `Introspect(ctx, conn, allowed) -> LogicalSchema`
2. `ValidateQuery(rawQuery, policy) -> GuardResult`
   - PostgreSQL / MySQL: kiểm duyệt **SQL AST** (whitelist bảng/cột, chặn `DROP/DELETE/UNION` lén).
   - MongoDB: kiểm duyệt **Aggregation Pipeline** (chỉ cho `$match/$group/$project/$lookup`, cấm `$where/$out/$merge/$function`).
3. `EnforceRowScope(query, scopeFilters)` — ép khóa phạm vi dữ liệu vào AST/Pipeline (chống `OR 1=1`).
4. `DryRun(ctx, query)` — chạy `EXPLAIN` / `explain()` kiểm tra cú pháp và chặn quét bảng quá tải.
5. `ExecuteReadOnly(ctx, query, limits)` — thực thi có timeout, giới hạn dòng và che cột nhạy cảm.

Cấu trúc driver cắm nóng:
- `drivers/postgres/`
- `drivers/mysql/`
- `drivers/mongodb/`
*(Thêm DB mới chỉ viết thêm driver và đăng ký vào Registry — 0 sửa code Core.)*

### Trụ cột 4 — High-Trust & Hỗ trợ DB Generic / Schema rỗng (ABMS CRM / JSONB / EAV)
Giải quyết bằng 3 tầng tách khỏi code lõi:
1. **Metadata Adapter (Pluggable Schema Source):**
   - DB chuẩn: đọc từ `information_schema` + Foreign Keys.
   - DB Generic (như ABMS): cắm adapter đọc trực tiếp bảng định nghĩa nghiệp vụ (`modules`, `custom_fields`, `relations`) để biên dịch thành `LogicalSchema` kèm ánh xạ vật lý (vd `(data->>'gia_tri')::numeric`).
2. **Business Semantic Pack (theo từng Workspace):**
   - Từ điển thuật ngữ nghiệp vụ, quan hệ join chuẩn, cột nhạy cảm, và **Template duyệt sẵn (Template-First)** xử lý 70–80% câu hỏi lặp lại với độ tin cậy 100%.
3. **Vòng lặp High-Trust 4 chốt chặn:**
   - `Template-First` → `AST + Row-Scope Guard` → `Dry-Run (EXPLAIN) + tự sửa tối đa 1 vòng` → `Explainable Output` (trả số liệu kèm diễn giải logic tiếng Việt + câu truy vấn đã chạy + số dòng).

---

## 3. Lộ trình Triển khai (3 Giai đoạn Có Kiểm Chứng)

### Giai đoạn A — Nền móng Workspace & Agent CRUD
- **DB Migration (`0004_workspaces_and_agents.sql`):** Tạo `eais_workspaces`, `eais_workspace_members`, `eais_agents`, `eais_data_sources` (toàn bộ bật `FORCE ROW LEVEL SECURITY`).
- **Backend API:**
  - CRUD Workspace (`/v1/workspaces`, `/v1/workspaces/{id}/members`) bọc `requireCap("workspaces.manage")`.
  - CRUD Agent (`/v1/workspaces/{id}/agents`) kèm ma trận CRUD + kiểm tra luật Giao tập quyền.
  - CRUD DataSource (`/v1/workspaces/{id}/data-sources`) phân loại `file | url | database | api`.
- **Frontend UI:** Màn hình quản lý Workspace, Thành viên theo Workspace, và Agent Studio (tách rõ tab *System Prompt* vs *Harness & Quyền CRUD* vs *Nguồn dữ liệu*).
- **Tiêu chí đạt:**
  - 1 user thuộc 2 Workspace có quyền khác nhau hoạt động độc lập.
  - Member chỉ được cấp tối đa tập quyền CRUD mình đang có khi tạo/sửa Agent (cố vượt trần → chặn `403`).
  - Chủ sở hữu bị hạ quyền hoặc bị khóa → Agent tự động bị thu hẹp quyền / ngừng chạy tức thì lúc thực thi.
  - 100% hành động của Agent (kể cả lệnh bị chặn `403`) được ghi đầy đủ `agent_id` + `owner_sub`/`caller_sub` vào `AuditChain`.
  - 100% test + CI gate PASS.

### Giai đoạn B — Driver Registry Đa CSDL (`QueryEngineDriver`)
- **Core Refactor:** Định nghĩa `QueryEngineDriver` interface & `DriverRegistry` trong `execution/dataguard/`.
- **Drivers:**
  - Chuyển logic PostgreSQL hiện tại vào `drivers/postgres/` (giữ 100% tương thích test cũ).
  - Thêm `drivers/mysql/` (SQL AST dialect MySQL + ReadOnly).
  - Thêm `drivers/mongodb/` (Aggregation Pipeline validator + ReadOnly).
- **Tiêu chí đạt:** Cùng 1 luồng Harness chạy được trên Postgres, MySQL và MongoDB mà không có nhánh `if/switch` theo tên DB ở tầng Core.

### Giai đoạn C — Semantic Metadata Adapter (Hỗ trợ DB Generic như ABMS)
- **Adapter Contract:** Định nghĩa `MetadataAdapter` sinh `LogicalSchema` (bao gồm JSONB path mapping & virtual relations).
- **Tích hợp Harness:** Nạp `LogicalSchema` vào bộ sinh truy vấn + AST Guard + Dry-Run `EXPLAIN`.
- **Tiêu chí đạt:** Truy vấn chính xác trên schema generic JSONB/EAV có join nhiều module, không hardcode tên bảng/cột của bất kỳ dự án khách hàng nào trong Go.
