# EAIS Project Agent — Kiến trúc Chuẩn & Phân tách Chung / Riêng

Tài liệu này tổng hợp toàn bộ kiến trúc, luồng xử lý, quy tắc phân tách giữa **Core Engine dùng chung** và **Cấu hình riêng theo Tenant / Workspace**, cùng quy trình kiểm chứng **High-Trust** cho Project Agent trong EAIS.

---

## 1. Nguyên tắc bất biến: 1 Core Engine, N Project Packs

Không bao giờ viết logic nghiệp vụ, tên bảng, tên tenant, hay thuật ngữ ngành của một dự án cụ thể vào mã nguồn Go dùng chung (`core/`, `execution/`, `intelligence/`, `platform/`, `internal/httpapi/`).

| Lớp | Thuộc về ai | Chứa gì | Ví dụ cụ thể |
|---|---|---|---|
| **1. Core Engine (Platform)** | Dùng chung toàn hệ thống (Go) | Auth/JWT, RBAC, Rate-limit, `sqlguard` Lexer/AST, `WritePolicy`, `SQLSessionStore`, `BreakdownSpec` formatter, Date Resolver (`Asia/Ho_Chi_Minh`), 4-Eyes Approval, Audit Chain, Generic UAT/Audit Harnesses. | [guard.go](execution/sqlguard/guard.go), [policy.go](execution/sqlguard/policy.go), [session.go](execution/sqlguard/session.go), [workflow.go](execution/sqlguard/workflow.go), [natural_language_to_sql.go](execution/sqlguard/natural_language_to_sql.go) |
| **2. Tenant Level (Tổ chức)** | Riêng từng Tenant (`tenant_id`) | Danh sách thành viên & vai trò (`admin`, `approver`, `auditor`, `staff`, `viewer`), khóa mã hóa BYOK, hạn mức/quota, chính sách bảo mật & DLP, lịch sử Audit Chain độc lập theo tenant (`FORCE RLS`). | Bảng `eais_tenants`, `eais_tenant_members`, `eais_audit_events`, cấu hình tenant pack |
| **3. Workspace / Bot / Project Pack** | Riêng từng Workspace / Dự án (`*_project_pack.json`) | `dsn_env` (tên biến ENV chứa DSN read-only), `write_policy`, `allowed_tables`, `entity_lookup`, `tables_semantic` (nghĩa từng bảng/cột), `relationships` (join key), `enum_values`, `business_rules`, `required_slots`, `breakdown`, `sql_templates`, `sql_smoke_queries`, `user_scenarios`, `multi_turn_session`. | [project_pack.example.json](scripts/uat/project_pack.example.json), `.uat/<project>_project_pack.json` (gitignored) |

---

## 2. Bốn lớp bảo vệ hành động DB (Chặn thêm / sửa / xóa ở đâu?)

Mọi yêu cầu truy vấn DB từ người dùng hoặc LLM đều phải đi qua đủ 4 chốt nối tiếp:

1. **Chốt 1 — HTTP Control Handler & RBAC** ([routes.go](internal/httpapi/routes.go), [handlers_tool_exec.go](internal/httpapi/handlers_tool_exec.go), [handlers_sql_workflow.go](internal/httpapi/handlers_sql_workflow.go)):
   - `POST /v1/tools/sql/introspect`, `POST /v1/tools/sql/generate`, `POST /v1/tools/sql/templates`: khóa `adminOnly`.
   - `POST /v1/tools/sql/plan`, `POST /v1/tools/sql/validate`, `GET /v1/tools/sql/templates`, `POST /v1/tools/sql/templates/{id}/run`: mở cho `authed` (user/chủ dự án dùng được tại runtime), qua `appFor(pr)` (khóa đúng tenant) và `limitPrincipal`.
   - Mọi thao tác hợp lệ hoặc bị chặn đều ghi vào Audit Chain (`sql.validate`, `sql.validate.blocked`, `sql.plan`, `sql.template.save`, `sql.template.run`).
2. **Chốt 2 — Policy & Whitelist Bảng** ([policy.go](execution/sqlguard/policy.go)):
   - `WritePolicy` chỉ nhận `read_only` hoặc `templated_with_approval` (giá trị lạ fail-closed).
   - `ValidateSQLWithPolicy` kiểm tra mọi bảng trong SQL phải nằm trong `allowed_tables` của Pack; mọi `INSERT` / `UPDATE` / `DELETE` / `DROP` / `ALTER` ở chế độ `read_only` bị chặn HTTP `422`.
   - Khi có thao tác ghi ở chế độ `templated_with_approval`, bắt buộc đi qua template có tham số + duyệt 4 mắt ([handlers_approvals.go](internal/httpapi/handlers_approvals.go)); `DELETE` luôn bị cấm.
3. **Chốt 3 — Lexer / AST SQLGuard** ([guard.go](execution/sqlguard/guard.go), [natural_language_to_sql.go](execution/sqlguard/natural_language_to_sql.go)):
   - Prompt LLM chỉ là gợi ý; đầu ra của LLM bắt buộc qua `validateCandidateSQL` + `CheckStarAgainstTables` (chặn `SELECT *` trên bảng có cột nhạy cảm) + `WrapReadOnlyLimit`.
   - Chặn multi-statement (`;`), `FOR UPDATE/SHARE`, `pg_catalog`, `information_schema`, cột nhạy cảm (`password`, `access_token`, `secret`, `cccd`, ...), và SQLi qua tham số template (`RenderTemplateSQL`).
4. **Chốt 4 — PostgreSQL Driver & Transaction** ([schema_introspect.go](platform/pgstore/schema_introspect.go)):
   - `connectSafeReadOnly` từ chối mọi role có `rolsuper` hoặc `rolbypassrls`.
   - Ép `pgx.TxOptions{AccessMode: pgx.ReadOnly}` và `statement_timeout = 10000`, sau đó lọc lại từng dòng qua `StripSensitiveRow`.

---

## 3. Luồng hội thoại Multi-Step tại Runtime (`PlanSQLWorkflow`)

Khi người dùng hỏi qua `POST /v1/tools/sql/plan` (kèm `session_id`):

1. **Kế thừa ngữ cảnh phiên (`SQLSessionStore`):** Nếu lượt hiện tại không truyền lại `entity_id`, `time_text`, hoặc `breakdown`, hệ thống tự lấy lại từ lượt trước của cùng `(tenant_id, session_id)`.
2. **Hỏi ngược thiếu thông tin (`needs_clarification`):**
   - Thiếu slot bắt buộc trong `required_slots` (`entity`, `time_range`) → trả về câu hỏi + lựa chọn đóng.
   - Có `breakdown` nhưng câu hỏi còn chung chung (ví dụ *"Tôi có bao nhiêu con bot?"*) → `BuildBreakdownClarification` tự sinh lựa chọn từ `enum_values` (`Tất cả phân nhóm`, hoặc lọc từng `channel_type` / `status`).
3. **Gỡ trùng tên (`needs_disambiguation`):** Nếu tên đối tượng khớp >= 2 bản ghi trên DB, trả danh sách `candidates` kèm cột phân biệt (`channel_type`, `domain`, `phone`).
4. **Xác nhận trước khi chạy (`needs_confirmation`):** Khi bật `require_confirmation: true` và chưa có `confirm: true`, trả về bảng dùng, bộ lọc, `human_logic`, và `sql` để người dùng xác nhận.
5. **Thực thi / Tổng hợp (`ready` / `executed`):** Sinh `SummaryText` từ kết quả `GROUP BY` qua `FormatBreakdownSummary` sử dụng nhãn tiếng Việt từ `enum_values`.

---

## 4. Quy trình Onboarding & Kiểm chứng cho 1 Dự án Mới

1. **Khởi tạo & Phỏng vấn:** Theo [SKILL.md](.agents/skills/eais-project-onboarding/SKILL.md), copy [project_pack.example.json](scripts/uat/project_pack.example.json) sang `.uat/<project>_project_pack.json` và điền thông tin từ chủ dự án (Q1–Q11 + `tables_semantic`, `relationships`, `breakdown`).
2. **Kiểm tra đủ thông tin:**
   ```bash
   python3 scripts/uat/project_pack_lint.py --pack .uat/<project>_project_pack.json
   ```
   Phải đạt `blockers=0 warnings=0`.
3. **Kiểm chứng Runtime vai Chủ dự án (High-Trust Audit):**
   - Chạy dry-run (khi chưa nối DB thật):
     ```bash
     python3 scripts/uat/project_owner_audit.py --pack .uat/<project>_project_pack.json --use-token-tenant
     ```
   - Chạy chạm DB thật (khi đã cấu hình biến ENV `dsn_env` trỏ tới role chỉ đọc `SELECT`):
     ```bash
     python3 scripts/uat/project_owner_audit.py --pack .uat/<project>_project_pack.json --execute-live-db
     ```
   - Harness xuất báo cáo chi tiết tại `.uat/project_owner_audit_report.json` và `.uat/project_owner_audit_report.md`, phân biệt rõ `PASS`, `FAIL`, và `BLOCKED_UNCONFIGURED` (không bao giờ giả lập pass khi thiếu DB hoặc LLM).
4. **Cổng chất lượng Go & Kiến trúc:**
   ```bash
   ./scripts/ci/verify.sh --fast
   go test -count=1 ./execution/sqlguard/... ./internal/httpapi/...
   ```
