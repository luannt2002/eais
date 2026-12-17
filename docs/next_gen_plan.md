# EAIS Next-Gen Plan — Hiện Trạng Hệ Thống & Lộ Trình Mở Rộng

Tài liệu này tổng hợp **những năng lực cốt lõi EAIS đã xây dựng hoàn chỉnh**, **những khoảng trống thực tế khi vận hành đa dự án**, và **kế hoạch Next-Gen (Wave 1 → Wave 3)** kèm tiêu chí nghiệm thu.

---

## 1. Audit Chuyên Sâu Theo 3 Trụ Cột: DATA — DECISION — ACTION

### Bảng Kiểm Toán Hiện Trạng vs Khoảng Trống Next-Gen

| Trụ cột | Đã có trong EAIS (Đã kiểm chứng) | Còn thiếu (Đưa vào Next-Gen) |
|---|---|---|
| **DATA**<br>*(Tài liệu, DB thật, Ngữ nghĩa & Cô lập)* | • **Unstructured Docs:** Layout parser (PDF/DOCX/XLSX/CSV/MD/TXT), Sanitize & Prompt-Injection Defang, AutoContextualizer, BiTemporal Chunker, `Self-Recall@3`, `pgvector` + BM25 + RRF + CRAG, Exact Source-of-Truth (`*big.Rat`).<br>• **Structured DB:** Live `introspect` (chặn `rolsuper`/`rolbypassrls`, `pgx.ReadOnly`), Pack khai báo (`tables_semantic`, `relationships`, `enum_values`, `business_rules`, `sensitive_columns`, `row_scope_rules`), PostgreSQL persistence (`0002_sql_agent_persistence.sql` + `FORCE RLS` theo `tenant_id, workspace_id`). | • **Vision-to-DB Link:** Tự nối thực thể rút từ ảnh/PDF (OCR) sang truy vấn đối chiếu DB thật.<br>• **Schema Drift Monitor:** Tự phát hiện khi DB thật đổi tên cột/bảng làm lệch Pack.<br>• **Semantic Cache:** Cache kết quả SQL/Template lặp lại theo `(tenant_id, workspace_id)`. |
| **DECISION**<br>*(Auth, Định tuyến, Multi-Step & S9 Gate)* | • **Auth & Policy:** Enterprise SSO (OIDC/PKCE + JWT), Agent Keys (`eais_ak_...`), RBAC Default-Deny `O(1)`, `WritePolicy` (`read_only` / `templated_with_approval`).<br>• **Pipeline S0–S4 & S9:** Capability Gate 2 đầu, Normalization, Entity Resolution, Intent Router, `CLAIM_UNBOUND`, `CROSS_ROW_NUMBER_MISMATCH`, `*big.Rat` fidelity, `sqlguard` Lexer/AST (`CheckStarAgainstTables`, `StripSensitiveRowWithExtra`).<br>• **Multi-Step Session:** `SQLSessionStore` (`slot_specs`, `BreakdownSpec`, `entity_lookups`, `needs_confirmation`, `follow-up`), `SQLDiagnostic`, `MatchTemplateForQuestion`. | • **Unified Router (`/v1/ask` ↔ RAG ↔ DB ↔ Action):** Hợp nhất `/v1/ask` và `/v1/tools/sql/*` thành 1 cửa vào duy nhất, phân giải nhập nhằng tài liệu vs DB.<br>• **Multi-Intent SQL Splitting:** Tách nhiều câu hỏi số liệu trong cùng 1 lượt chat.<br>• **DB Golden Oracle:** Chấm điểm độ chính xác số học 1-1 trên live DB (bổ sung cho `evals/` RAG). |
| **ACTION**<br>*(Thực thi, 4-Eyes, Kênh Chat & Chủ động)* | • **Controlled Execution:** `CatalogToolExecutor` + SSRF Guard (`safenet`), MCP Server, `RenderTemplateSQL`, **4-Eyes HITL Approval**, Durable Workflow Runs, Discrepancy Tickets, SHA-256 Audit Chain.<br>• **Channels & UI:** `ChatBridge` (webhook, anti-dup, media OCR), Web Console (`QueryPage`, `AgentKeysPanel`, `ProjectAgentStudioCard` kèm nút Promote Template). | • **Controlled Write End-to-End:** Preview Giá trị cũ → Giá trị mới + Approval Ticket + thực thi SQL cập nhật có tham số (`DELETE` luôn cấm).<br>• **Proactive Digest & Alert:** Chạy `sql_templates` theo lịch/ngưỡng cảnh báo đẩy qua Zalo/Email.<br>• **ChatBridge Burst Debounce & Ack:** Gom tin dồn dập 1.5s, báo *"Đang tra cứu..."* khi query lâu, hiểu teencode/không dấu. |

### Hình Dạng Sản Phẩm Sau Khi Hoàn Thiện Next-Gen
Khi khép kín 3 trụ cột trên, EAIS trở thành **Enterprise AI Control & Operations OS** với 3 mặt tiền rõ ràng:
1. **Cho End-User / Nhân viên:** **1 khung chat duy nhất** (Web `QueryPage` hoặc Zalo `ChatBridge`) hỏi được cả tài liệu, số liệu DB, gửi ảnh chứng từ đối chiếu DB, và ra lệnh tác vụ có duyệt.
2. **Cho Admin / Chủ dự án:** **No-Code Project Studio trên UI** — tạo Agent Key xem Scope, Import Pack, kiểm tra DB thật, xem `SQLDiagnostic`, Promote câu hỏi hay thành Template, và duyệt 4 mắt.
3. **Cho Ops / Kiểm toán:** **High-Trust Control Plane** — cô lập `FORCE RLS`, Audit Chain chống sửa đổi, đo token/cost từng lượt, và DB Golden Oracle kiểm chứng số học.

---

## 2. Chi Tiết Nền Tảng Đã Xây Dựng Theo Từng Module

### A. Control Plane, Danh tính & Cô lập Đa Tenant/Workspace
- **Enterprise SSO (OIDC/PKCE + JWT)** và **Agent API Keys (`eais_ak_...`)** lưu hash SHA-256, hiển thị bản rõ 1 lần, thu hồi tức thì, gắn badge phạm vi DB trên UI ([AgentKeysPanel.tsx](../ui/web/src/components/AgentKeysPanel.tsx)).
- **PostgreSQL `FORCE RLS` & Scope Isolation:** Khóa `tenant_id` từ JWT, tách `ScopeKey = tenant_id + ":" + workspace_id` cho Pack, Template, và Session ([0002_sql_agent_persistence.sql](../db/migrations/0002_sql_agent_persistence.sql), [sql_store.go](../platform/pgstore/sql_store.go)).
- **BYOK, DLP & SSRF Guard:** Che bí mật đầu vào/ra/log, bảo vệ mọi webhook/URL egress qua `safenet`.

### B. Tri thức Tài liệu & Chính xác Số học (RAG S0 → S10)
- **Hybrid Search (BM25 + `pgvector` + RRF Fusion + Rerank + CRAG + BiTemporal Filter)** trong [core/pipeline/](../core/pipeline/).
- **Exact Math (`*big.Rat`) & S9 Gate:** Chặn bịa đặt (`CLAIM_UNBOUND`), kiểm tra chéo số liệu theo hàng bảng (`CROSS_ROW_NUMBER_MISMATCH`), và Model-Config ENV Parity.

### C. Project DB Agent & SQLGuard (Zero-Trust Database Agent)
- **4 lớp chặn hành động DB:** `WritePolicy` (`read_only` / `templated_with_approval`, cấm `DELETE`) + `allowed_tables` + `sensitive_columns` tùy biến (kể cả alias `AS ...` và `SELECT *`) → Lexer/AST `sqlguard` → `RenderTemplateSQL` (`Asia/Ho_Chi_Minh`) → `pgx.ReadOnly` + từ chối `rolsuper`/`rolbypassrls`.
- **Tổng quát hóa đa ngành (Pack-Driven):** `slot_specs[]`, `entity_lookups[]`, `row_scope_rules[]`, `breakdown`, `SQLDiagnostic`, `StripSensitiveRowWithExtra`.
- **Multi-Step Session & UI Studio:** `needs_clarification` → `needs_disambiguation` → `needs_confirmation` → `follow-up`; UI hỗ trợ Import Pack, Introspect DB, hỏi thử Runtime, và nút **Lưu thành Template chuẩn** ([ProjectAgentStudioCard.tsx](../ui/web/src/components/operations/ProjectAgentStudioCard.tsx)).

### D. Kênh Chat, Phê Duyệt, Đối Soát & QA Harnesses
- **ChatBridge:** Webhook Zalo/Webchat, chống trùng, queue, tách câu hỏi, xử lý ảnh/tệp (`media_pipeline.go`).
- **4-Eyes HITL Approval & Discrepancy Tickets:** Duyệt 2 người và theo dõi sai lệch số liệu.
- **Audit Chain & QA:** Chuỗi audit SHA-256 tamper-evident, `prod_suite.py`, `discover_db_ro.py`, `project_pack_lint.py`, `project_owner_audit.py`, và `verify.sh` / `gatecheck`.

---

## 2. Những gì EAIS CẦN THÊM để lên Next-Gen Production

1. **Hợp nhất 1 Cửa sổ Chat (`/v1/ask` ↔ RAG ↔ Project DB):** Hiện Chat chính (`QueryPage`) và `ChatBridge` chưa tự điều hướng sang Project DB Agent.
2. **Giảm chi phí & độ trễ LLM cho câu hỏi lặp lại:** Tự động khớp `sql_templates` (Template-First) và Semantic Cache trước khi gọi LLM.
3. **Hành động Ghi Có Kiểm Soát (`templated_with_approval` End-to-End):** Chưa có luồng Preview Giá trị cũ → mới nối thẳng vào `Approvals` và thực thi SQL cập nhật.
4. **Kênh Chat Tự Nhiên (`ChatBridge`):** Chưa gom tin nhắn burst (2–3 tin liên tiếp trong 1.5s), chưa báo `typing`/`ack` khi query lâu, chưa chuẩn hóa gõ không dấu/teencode.
5. **Vận hành Chủ động & Kiểm chứng Số học Live DB:** Chưa có lịch chạy báo cáo định kỳ, nối ảnh OCR với DB thật, và bộ **DB Golden Oracle** so sánh 1-1 trên dữ liệu thật.

---

## 3. Lộ Trình EAIS Next-Gen (Wave 1 → Wave 3)

### Wave 1 — Trải Nghiệm 1 Cửa Sổ & Tối Ưu Chi Phí (`P0`)
| Hạng mục | Phạm vi kỹ thuật | Tiêu chí nghiệm thu (Acceptance) |
|---|---|---|
| **1. Unified Chat Router (`/v1/ask`)** | Thêm nhánh thực thi Project DB (Template-First → `PlanSQLWorkflow`) trong `core/pipeline/` & `internal/runtime/`, dùng chung `session_id` với `ConversationHistory`. | User mở `QueryPage` hoặc nhắn qua `ChatBridge` hỏi được cả tài liệu PDF lẫn số liệu DB trên cùng 1 hội thoại; câu nhập nhằng tự hỏi `needs_clarification`. |
| **2. Template-First Auto-Match & Semantic Cache** | Chuẩn hóa câu hỏi → khớp `eais_sql_templates` hoặc cache theo `(tenant_id, workspace_id)` trước khi gọi LLM. | Câu hỏi đã có template hoặc lặp lại chạy `<10ms`, `0` token LLM, vẫn ghi Audit Chain. |
| **3. ChatBridge Burst Debounce & Ack** | Gom tin nhắn cùng `(tenant, conversation_id, sender_id)` trong 1.5s ở `internal/chatbridge/`; gửi callback `ack` nếu xử lý `>3s`; chuẩn hóa gõ không dấu. | Gửi 3 tin liên tiếp trong 1s chỉ kích hoạt 1 lượt `/v1/ask` gộp đủ ý; gõ không dấu vẫn nhận diện đúng ngày & breakdown. |

### Wave 2 — Hành Động An Toàn & Đa Phương Thức (`P1`)
| Hạng mục | Phạm vi kỹ thuật | Tiêu chí nghiệm thu (Acceptance) |
|---|---|---|
| **4. Controlled Write End-to-End** | Hỗ trợ `write_templates[]` trong `SQLPack`: đọc giá trị hiện tại → dựng bảng **Preview (Cũ → Mới)** → tạo `Approval Ticket` → sau khi duyệt 4 mắt mới thực thi SQL cập nhật. | Mọi cập nhật đều phải qua duyệt 4 mắt và ghi Audit Chain; `DELETE` và raw write SQL vẫn bị chặn 100%. |
| **5. Vision-to-DB Reconciliation** | Nối kết quả OCR từ `media_pipeline.go` (mã đơn, số tiền, mã lỗi) vào `PlanSQLWorkflow` / `sql_templates` để đối chiếu DB thật; tự mở `DiscrepancyTicket` nếu lệch. | Gửi ảnh chứng từ qua ChatBridge trả về trạng thái khớp/lệch từ DB thật trong `<10s`. |

### Wave 3 — Vận Hành Chủ Động & Kiểm Chứng Số Học (`P1`–`P2`)
| Hạng mục | Phạm vi kỹ thuật | Tiêu chí nghiệm thu (Acceptance) |
|---|---|---|
| **6. Proactive Digest & Anomaly Alert** | Scheduler chạy `sql_templates` chỉ đọc theo cron + ngưỡng cảnh báo khai báo trong Pack → đẩy tóm tắt qua `ChatBridge` / Email. | Báo cáo định kỳ chạy đúng giờ, chỉ dùng template đã duyệt và có Audit ID. |
| **7. DB Golden Oracle (`--execute-live-db`)** | Mở rộng `project_owner_audit.py` so sánh số học 1-1 giữa kết quả của `PlanSQLWorkflow` và SQL chuẩn của chủ dự án trên DB thật. | 100% câu hỏi golden khớp số liệu tuyệt đối (không lệch do fan-out 1-N hay múi giờ). |
| **8. UI-First Workspace Onboarding** | Hoàn thiện wizard tạo Workspace, gắn Pack, kiểm tra `dsn_env`, xem `SQLDiagnostic`, và Promote Template trực tiếp trên `ui/web`. | Admin onboard 1 dự án mới hoàn toàn trên UI đạt `blockers=0` không cần sửa code. |

---

## 4. Các Phát Hiện Audit Cần Vá (Technical Debt & Integration Gaps)

| Mức | Phát hiện từ Audit Code Thực Tế | Bằng chứng | Hướng xử lý tối giản |
|---|---|---|---|
| **P0** | **`documentsList` / `documentInspect` thiếu check `Scopes` & `uploadDocument` khóa cứng `fullAccess`** | `handlers_upload.go:85,305` & `handlers_doc_inspect.go:21`: Agent Key không có `documents.read` vẫn gọi được `GET /v1/documents` và `/inspect`; Agent Key có `documents.create` lại bị `s.fullAccess` chặn ở `/v1/ingest/upload`. | Thêm `requireDelegatedScope(w, pr, "documents.read", "knowledge.read")` cho `documentsList`/`documentInspect`; cho phép Agent Key có `documents.create` gọi `uploadDocument` (hoặc gỡ `documents.create` khỏi UI nếu chỉ cho Admin người thật nạp). |
| **P0** | **`approvalsDecide` chưa chạy `sql.write:`** | `toolSQLWritePreview` tạo ticket `sql.write:<id>`, nhưng `handlers_approvals.go` mới bắt `tool.execute:`. | Thêm nhánh `sql.write:` trong `approvalsDecide` để thực thi câu ghi đã tham số hóa (cấm `DELETE`) + ghi Audit Chain. |
| **P0** | **`ProjectDBExecutor` thiếu check `Scopes` & nuốt lỗi DB / lộ raw SQL** | `internal/runtime/project_db_executor.go:68-104` không kiểm tra `pr.Scopes` (`sql.read`/`metrics.read`) của Agent Key; khi `runner.QueryReadOnly` lỗi (`qerr != nil`) lại nuốt lỗi và trả raw `SQL: ...` ra chat người dùng. | Kiểm tra `pr.Scopes` khi `pr.IsDelegated()`; trả thông báo lỗi an toàn (không nuốt `qerr`) và không lộ raw SQL khi `FormatBreakdownSummary` rỗng. |
| **P0** | **Các route SQL chưa kiểm tra `Scopes` của Agent Key** | `routes.go:132-143` (`toolSQLPlan`, `toolSQLValidate`, `toolSQLTemplatesRun`, `toolSQLWritePreview`) chỉ bọc `s.authed(...)`, chưa gọi `Policy.Allows(pr, ...)` nên Agent Key chỉ có `knowledge.read` vẫn gọi được `plan` và `write-preview`. | Khi `pr.IsDelegated()`, ép `sql.read`/`metrics.read` cho `plan`/`validate`/`templates/run`, ép `sql.write`/`sql.update` cho `write-preview` (trả `403` nếu thiếu); đồng bộ UI `AgentKeysPanel` chỉ hiện đúng quyền Agent thực dùng (bỏ `delete` vì `DELETE` luôn bị chặn). |
| **P0** | **`ask.go` nhánh `TryStructuredQuery` bỏ qua `finalizeOutcome` & thiếu Hybrid DB+Docs** | `core/pipeline/ask.go:173-191` chỉ chạy `TryStructuredQuery` sau `RouteReject` và trả thẳng (chỉ qua `InspectToolOutput`), chưa kết hợp ngữ cảnh `Live DB + Docs` cho câu chẩn đoán vận hành. | Đưa mọi kết quả `TryStructuredQuery` qua `finalizeOutcome` & Audit chuẩn; bổ sung **Hybrid Context Fusion** (đọc trạng thái DB → truy xuất Docs xử lý tương ứng → qua S9). |
| **P0** | **`approvalsDecide` chưa chạy `sql.write:` khi dùng Vault DB Connection** | `handlers_approvals.go:131-136` đã có Maker-Checker (`Creator != Approver`) & `$1, $2` args, nhưng dòng 135 chỉ chạy `ExecApprovedWriteSQL` khi `dsnEnv != ""`, bỏ qua Vault Encrypted DB Connection (`dsn_env` rỗng). | Giải mã Vault DB Connection nếu `dsnEnv == ""` trước khi chạy `ExecApprovedWriteSQL`; bổ sung Preview giá trị cũ → mới trên UI. |
| **P1** | **Thiếu luồng Upload `schema.sql` → Draft Pack & Schema Drift Diff** | Hiện chỉ có `introspect` DB sống và `Import Pack JSON`; chưa có upload DDL `schema.sql` + Docs dự án để AI sinh `Draft Pack` và diff khi DB đổi cột/bảng. | Cho phép upload `schema.sql` (DDL) + Docs dự án → sinh `Draft Pack`, auto-flag `sensitive_columns`, lint `0% LLM`, và diff cảnh báo Schema Drift. |
| **P1** | **Onboarding Project Agent còn rải rác 3 trang** | Nối DB/Pack ở `/operations`, nạp Docs ở `/ingest`, cấp `eais_ak_...` ở `/access`. | Gom thành 1 Wizard liên thông 4 bước trong `ProjectAgentStudioCard` (Nối DB/Schema → Nạp Docs → Lint/Test/Publish Pack → Cấp `eais_ak_...`). |
| **P1** | **`IntrospectSchemaFromEnv` gọi lại mỗi lượt** | `handlers_sql_workflow.go` & `handlers_natural_language_sql.go` mở kết nối PG kiểm tra `information_schema` ở mỗi request. | Bọc `IntrospectSchemaFromEnv` bằng `singleflight` + cache TTL 5 phút theo `(dsnEnv, allowedTables)`. |
| **P1** | **Telemetry SQL & `SQLDiagnostic`** | `ShouldUseFast` đã hỗ trợ `RawPrompt` (`tiered_gateway.go:35-37`), cần đảm bảo `toolSQLPlan` luôn ghi đủ `llm_ms`, `db_ms`, `model`. | Ghi đủ `llm_ms`, `db_ms`, `model` vào `SQLDiagnostic` cho mọi nhánh NL2SQL & Template-First. |
| **P2** | **Thiếu CLI bootstrap 1 chạm `eais pack apply`** | Triển khai cho 5 doanh nghiệp mới hiện vẫn phải gọi lẻ nhiều bước cấu hình. | Thêm subcommand `eais pack apply --pack ...` để tạo tenant + workspace + kiểm tra `dsn_env` + nạp pack. |

---

## 5. Ranh Giới Bất Biến Khi Lên Next-Gen (Anti-Bloat Rules)
1. **Không bao giờ bỏ qua 4 lớp chặn DB** hoặc cho LLM tự sinh raw `INSERT`/`UPDATE`/`DELETE`.
2. **Không lưu mật khẩu DB/SSH trong UI hay Pack JSON** (chỉ dùng biến ENV `dsn_env` / KeyVault).
3. **Không hardcode logic riêng của bất kỳ khách hàng/ngành nào vào Go** — mọi biến thể ngành nghề phải đi qua Pack (`slot_specs`, `entity_lookups`, `row_scope_rules`, `breakdown`, `business_rules`).

---

## 6. Rủi Ro Thực Tế Cần Cảnh Giác (Operational & Architectural Watchouts)
1. **Độ phức tạp & nguy cơ phân mảnh luồng:** Pipeline `S0 → S10`, SQL Agent, ChatBridge và UI Console đang có nhiều mảnh ghép. Nếu không dứt điểm hợp nhất ở P0 (**Unified Chat Router**) mà tiếp tục đắp thêm nhánh riêng, chi phí bảo trì và test hồi quy sẽ tăng nhanh.
2. **Chi phí cấu hình khi mở rộng nhiều dự án (Pack vs. Thực tế DB):** Cách tiếp cận Pack-driven giúp không hardcode theo tenant, nhưng phụ thuộc vào chất lượng Pack khai báo. Khi DB thật đổi cột/bảng, nếu chưa có **Schema Drift Monitor** thì rất dễ lỗi ngầm lúc vận hành.
3. **Đánh đổi giữa An toàn và Trải nghiệm (Latency/UX):** Kiểm soát chặt (`S9`, clarification nhiều bước, 4-Eyes) giúp an toàn cao, nhưng dễ tạo cảm giác chậm hoặc hỏi vặn nhiều với người dùng cuối. Vì vậy các hạng mục giảm ma sát như **Semantic Cache** và **Ack/Debounce trên ChatBridge** cần đi sớm cùng P0/P1.
