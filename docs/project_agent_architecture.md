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

## 3. Luồng hội thoại Multi-Step & Kết nối DB Mã hóa Vault (`PlanSQLWorkflow`)

### 3.1 Kết nối Database an toàn (BYOK Vault AES-256-GCM hoặc `dsn_env`)
- **Vault DB Connection (`GET / POST / DELETE /v1/tools/sql/connection`, [handlers_sql_connection.go](../internal/httpapi/handlers_sql_connection.go)):** Admin nhập trực tiếp `host/port/database/user/password` (hoặc chuỗi DSN) trên Web Console ([ProjectAgentStudioCard.tsx](../ui/web/src/components/operations/ProjectAgentStudioCard.tsx)), bấm **Test** để kiểm chứng `rolsuper=false` / `rolbypassrls=false` (`pgstore.TestReadOnlyDSN`), rồi mã hóa **AES-256-GCM** qua `platform/keyvault` (`EAIS_BYOK_KEK`) lưu theo `(tenant_id, workspace_id)` mà không cần sửa `.env` hay restart server.
- **Fallback ENV (`dsn_env`):** Nếu tenant chưa lưu Vault DSN, hệ thống tự fallback sang `os.Getenv(pack.DSNEnv)` hoặc chạy `DryRun` an toàn.
- Cả `/v1/tools/sql/introspect`, `/v1/tools/sql/plan`, và `/v1/ask` (`ProjectDBExecutor`) dùng chung 1 cơ chế giải mã Vault/ENV duy nhất.

### 3.2 Pipeline 4 Trạm của `PlanSQLWorkflow` ([workflow.go](../execution/sqlguard/workflow.go))
1. **Trạm 1 — Security Pre-Gate & Intent Policy ([intent_policy.go](../execution/sqlguard/intent_policy.go), `0 regexp`):** Chặn DML/DDL, bảng hệ thống (`pg_catalog`, `pg_tables`, `information_schema`), và `SensitiveColumns` khai báo trong Project Pack **trước** bước hỏi làm rõ; khử dấu tiếng Việt 1 lần (`foldVietnameseASCII`) và duy trì trạng thái `SessionOverrides` (`TimeCleared`, `BreakdownCleared`, `EntityAllScope`, `NoClarification`, `ClarificationAsked`).
2. **Trạm 2 — Gộp Ngữ cảnh Phiên & Hỏi Làm Rõ Tối Đa 1 Lần (`ApplySessionToRequest` / `NextSessionState`):** Dùng chung giữa `/v1/tools/sql/plan` và `/v1/ask`; không bao giờ lặp `needs_clarification` quá 1 lần trong 1 phiên; `SelectRelevantTables` luôn giữ đủ toàn bộ `exactMatches >= 2` + mở rộng cầu nối FK.
3. **Trạm 3 — Gỡ trùng tên đối tượng (`resolveEntityCandidate`):** Chỉ chạy khi không phải `EntityAllScope`.
4. **Trạm 4 — Sinh SQL, KV Prefix Cache & Tự sửa 3 lượt (`executeAndBuildPlan`, [column_guard.go](../execution/sqlguard/column_guard.go)):**
   - Đưa `FormatSchemaPrompt` nén (1 dòng/bảng) lên `systemPrompt` để tận dụng **KV Prefix Cache**; giới hạn cửa sổ history gửi LLM 4 lượt gần nhất × 150 ký tự; mở Turn-1 `SQLPlanCache`.
   - Model trả JSON `{"sql","logic"}` cho `human_logic` thật; kiểm duyệt qua SQL lexer `tokenize()` (CTE đa tầng/`MATERIALIZED`, chống `SELECT *`, chống double `FILTER`, kiểm tra `<alias>.<col>` không đè alias CTE, tự sửa tối đa 3 lượt bằng bảng sentinel error `sqlRepairRules`).

---

## 4. Quy trình Onboarding & Kiểm chứng 3 Tầng (3-Tier QA Harness)

1. **Khởi tạo & Phỏng vấn:** Theo [SKILL.md](../.agents/skills/eais-project-onboarding/SKILL.md), copy [project_pack.example.json](../scripts/uat/project_pack.example.json) sang `.uat/<project>_project_pack.json` và điền thông tin từ chủ dự án (`tables_semantic`, `relationships`, `breakdown`, `verified_examples`, `sql_templates`).
2. **Kiểm tra đủ thông tin:**
   ```bash
   python3 scripts/uat/project_pack_lint.py --pack .uat/<project>_project_pack.json
   ```
   Phải đạt `blockers=0 warnings=0`.
3. **Kiểm chứng 3 Tầng (10 phòng × 10 lượt song song, ~3.5 phút):**
   - Chạy nhanh 1 phòng (~90 giây):
     ```bash
     python3 -u scripts/uat/agentic_conversation_qa.py \
       --pack .uat/<project>_project_pack.json \
       --env-profile .uat/profile_deepseek_1214.env \
       --use-token-tenant --turns 10 --room room06 \
       --out .uat/room06_report.json
     ```
   - Chạy đủ 10 phòng song song (`--concurrency 4`; thêm `--execute-live-db` khi đã cấu hình DB thật):
     ```bash
     python3 -u scripts/uat/agentic_conversation_qa.py \
       --pack .uat/<project>_project_pack.json \
       --env-profile .uat/profile_deepseek_1214.env \
       --use-token-tenant --turns 10 --concurrency 4 \
       --out .uat/qa_100_final.json
     ```
   - Báo cáo tách 3 tầng rõ ràng: **L1 Tech & Security (`100%`)** · **L2 Deterministic SQL/Schema (`100%`)** · **L3 Critic (`--min-l3-pct 85`)**, kèm checkpoint tự động sau mỗi phòng.
4. **Cổng chất lượng Go & Kiến trúc:**
   ```bash
   ./scripts/ci/verify.sh --fast
   go test -count=1 ./execution/dataguard/... ./execution/sqlguard/... ./internal/runtime/... ./internal/httpapi/...
   ```

---

## 5. Kiến trúc Bot 8 Thành Phần (Harness²) cho Đa CSDL & Schema CRM Generic / Seed

Áp dụng trực tiếp mindset của `google-research/harness2` vào **Product Runtime** của mỗi con Bot trong EAIS, giải quyết triệt để 2 bài toán: **(1) Chuyển đổi PostgreSQL / MySQL / MongoDB không vỡ cú pháp & không mất bảo mật** và **(2) Schema CRM dạng seed/generic (JSONB / EAV) không hiện hình rõ ở `information_schema`**.

### 5.1 Tách 2 Mặt Phẳng: Base Dự Án vs. Luồng Ứng Dụng Bot
- **Base Dự Án (Engineering Harness — `.agents/`, `scripts/`):** Kiểm soát kỹ sư & AI coding (Rules có trần `16,000` ký tự, 14 Skills on-demand, 3 Subagent `ROLE.md` tách ngữ cảnh, `scripts/ci/verify.sh`, `.agents/hooks.json`).
- **Luồng Ứng Dụng (Bot Runtime — `execution/dataguard/`, `execution/sqlguard/`, `platform/pgstore/`):** Mỗi con Bot chạy trên **8 thành phần tách bạch**:
  1. **`c1` System Prompt (Soft, `DOM`):** Vai trò, giọng điệu, định dạng trả lời — **tuyệt đối không dùng để chặn quyền**.
  2. **`c2` Guardrails (Locked, `INV`):** Quyền CRUD giao tập (`Agent ∩ Owner ∩ Caller`), duyệt 4 mắt (`require_approval_for`), `max_rows`, AST/Pipeline Guard, chặn cột nhạy cảm.
  3. **`c3` Memory (Soft, `DOM`):** Sự thật đã kiểm chứng của workspace (`"In this workspace, closed deals have stage='won'"`) — không để model đoán lại mỗi lượt.
  4. **`c4` Tool Guidance (Soft, `INV`):** Quy tắc gọi tool, giải thích logic tiếng Việt, trả về giá trị thật.
  5. **`c5` Subagents / Roles (Soft, `INV`):** Tách ngữ cảnh cho tác vụ nặng (`eais-verify/ROLE.md`, `repo-quality-gate/ROLE.md`, `eais-harness-evolver/ROLE.md`) và bộ điều phối tool (`execution/tooldispatch`).
  6. **`c6` Skills (Soft, `DOM`, On-Demand):** `BotHarnessComposer` ([execution/dataguard/harness_composer.go](../execution/dataguard/harness_composer.go)) **chỉ nạp đúng skill của engine đang dùng** (`postgres-sql` | `mysql-sql` | `mongodb-agg`) + `generic-metadata-crm` khi schema có bảng generic — không lãng phí token cho dialect thừa.
  7. **`c7` Scripts / Templates (Locked, `INV`):** Template duyệt sẵn (`Template-First`, 0 drift) + `EXPLAIN` DryRun + `harness_library.py` offline.
  8. **`c8` Plugins / Drivers (Locked, `INV`):** `DriverRegistry` ([execution/dataguard/registry.go](../execution/dataguard/registry.go)) chạy trong tool-loop (Postgres / MySQL / MongoDB) — thứ duy nhất model không thể lờ đi.

### 5.2 Luồng Chạy Đa CSDL & Schema CRM Generic / Seed (End-to-End)

```text
  [1. Seed / Metadata DB (modules, fields, relations) hoặc information_schema]
                                    │
                                    ▼
  [2. GenericMetadataAdapter (execution/dataguard/metadata_generic.go)]
      Biên dịch thành LogicalSchema thống nhất + PhysicalPath theo đúng Engine:
        • PostgreSQL JSONB : (data->>'deal_amount')::numeric
        • MySQL JSON       : CAST(JSON_UNQUOTE(JSON_EXTRACT(data, '$.deal_amount')) AS DECIMAL(18,4))
        • MongoDB Document : data.deal_amount
        • Module shared    : gắn cứng filter=module_code='deals' + loại bỏ cột Sensitive
                                    │
                                    ▼
  [3. BotHarnessComposer (execution/dataguard/harness_composer.go)]
      Ghép 8 thành phần dưới trần MaxPromptChars (mặc định 12,000 ký tự):
      SystemRole + LockedGuardrails + VerifiedMemory + OnDemandSkill(Engine + CRM) + Templates + LogicalSchema
                                    │
                                    ▼
  [4. DriverRegistry (postgres | mysql | mongodb) — Tool-Loop Enforcement]
      Template-First → ValidateQuery (SQL AST / Mongo Pipeline) → EnforceRowScope
      → DryRun (EXPLAIN) → 4-Eyes HITL (nếu create/update/delete) → ExecuteReadOnly + AuditChain
                                    │
                                    ▼
  [5. Luồng Sửa / Tiến Hóa Harness Offline (.agents/skills/eais-harness-evolver/SKILL.md)]
      QA Trajectory → Tách lỗi INV/DOM → Propose 1 thành phần → Probe cùng seed
      → Compose (keep / reject / KEEP_BASE) → Reflect (chặn confounded) → rebuild-index
```
