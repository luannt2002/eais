# Báo Cáo Audit Toàn Diện `eais`: Production Readiness, Kế Hoạch Viết Lại & Kiểm Toán Logic Fallback

> **Ngày lập báo cáo:** `2026-12-21` · **Commit đối chiếu:** `7217030`
> **Quy mô đo trực tiếp trên đĩa:** `881` tệp `.go` (`472` prod / `409` test) · `75` Go packages · `>110` HTTP endpoints ([routes.go](file:///home/luannt/application/opensource/eais/internal/httpapi/routes.go)) · `12` trang UI Console (`ui/web/src/pages`) · `52` điểm đọc `os.Getenv` trong `internal/{httpapi,runtime}`.
> **Nguyên tắc đánh giá:** Nếp nghĩ gốc (First Principles) — mọi kết luận đều gắn đường dẫn tệp và số dòng thực tế; tách rõ **đã chứng minh trên đĩa** với **chưa đo**.

---

## Phần 1. Đánh Giá Toàn Bộ Logic, Flow và Tính Năng Hiện Tại

### 1.1. Lõi Giá Trị Đã Làm Rất Tốt (Giữ Lại Khi Viết Lại)

| Nhóm | Bằng chứng trên đĩa | Đánh giá |
| :--- | :--- | :--- |
| **Cách ly dữ liệu Multi-Tenant & Workspace** | [0001_schema.sql](file:///home/luannt/application/opensource/eais/db/migrations/0001_schema.sql), [0003_workspaces_and_agents.sql](file:///home/luannt/application/opensource/eais/db/migrations/0003_workspaces_and_agents.sql), [0005_working_briefs_and_confirm_tokens.sql](file:///home/luannt/application/opensource/eais/db/migrations/0005_working_briefs_and_confirm_tokens.sql) | Rất vững: PostgreSQL `FORCE RLS`, Default-Deny RBAC `O(1)`, tách `requireHumanCap` / `humanAdminOnly` ([routes.go](file:///home/luannt/application/opensource/eais/internal/httpapi/routes.go#L43-L72)). |
| **Bảo vệ truy vấn DB (`SQLGuard`)** | `execution/sqlguard/`, [readonly_pool.go](file:///home/luannt/application/opensource/eais/platform/pgstore/readonly_pool.go) | Rất vững: `pgx.ReadOnly`, chặn `rolsuper`/`rolbypassrls`, chặn private DB DSN SSRF (`safenet`), `EXPLAIN` cost guard, lưu bền `SQLPack`/`SQLTemplate`/`SQLSession` xuống PG ([sql_persistence.go](file:///home/luannt/application/opensource/eais/internal/httpapi/sql_persistence.go)). |
| **Bảo vệ PII & Chống rò rỉ** | `reliability/guard/`, `reliability/rolemask/` | Rất vững: Two-Stage DLP (Luhn + entropy) + `rolemask` (0 regex) che SĐT VN ở ranh giới LLM/tool/brief/telemetry. |
| **Kiểm định số học & Audit** | `core/decimal/`, `reliability/validation/`, `observability/traces/` | Rất vững: `*big.Rat` không sai số float, `table_binding.go` chống ghép nhầm hàng-cột, Audit Chain SHA-256 + Trace X-Ray. |
| **Đồng bộ đa pod cơ bản** | [handlers_config.go](file:///home/luannt/application/opensource/eais/internal/httpapi/handlers_config.go#L296-L337) | Đã có Postgres `LISTEN/NOTIFY` (`startCrossPodSync`) để invalidate `answerCache`, `draftCache`, `sqlPlanCache` và hot-reload cấu hình tenant. |

### 1.2. Những Flow Bị Lệch, Trùng Lặp hoặc Nối Nửa Vời

1. **Định tuyến `/v1/ask` ↔ Project DB (`StructuredQuery`) bị đặt ngược:**
   - Ở [ask.go](file:///home/luannt/application/opensource/eais/execution/pipeline/ask.go#L173-L185), `StructuredQuery.TryStructuredQuery` chỉ chạy khi `plan.Route == RouteReject && plan.Outcome == OutcomeOutOfScope` (làm fallback cuối).
   - Vì `applyDocsOnlyFallback(&plan)` chạy ở dòng 173 *trước* dòng 184, nếu `DocsOnly` bật hoặc câu hỏi DB vô tình chạm rule RAG/Metric thì **nhánh DB không bao giờ chạy**.
2. **2 Cơ chế xác nhận hành động song song, nhưng `ConfirmToken` chưa bảo vệ hành động nào:**
   - [handlers_confirm.go](file:///home/luannt/application/opensource/eais/internal/httpapi/handlers_confirm.go#L71-L99) chỉ xác minh/tiêu thụ token và trả `{"confirmed": true}`. Nó **chưa nối** vào `/v1/tools/execute/{tool_name}`, `/v1/tools/sql/write-preview`, hay `/v1/approvals/{id}/decide`.
   - Cùng lúc tồn tại `execution/approvals` (4-Eyes HITL) và `execution/confirmtoken` (1-Eyes parameter-bound).
3. **2 Engine DAG trùng vai:** `execution/workflow/` (0 caller prod) vs `core/planner/` (chưa nối vào flow prod).
4. **Nhiều khối chưa nối prod (Unwired Building Blocks):** `core/planner`, `intelligence/models/prompt_cache.go`, chat_stream ([handlers_stream.go](file:///home/luannt/application/opensource/eais/internal/httpapi/handlers_stream.go) chỉ stream stage-event), `intelligence/rag/retrieve/` (fusion/cliff-filter), `core/proactive` (chỉ mới dùng cho conflict của Brief).
5. **Nghiệp vụ đặc thù bị nhét vào lõi chung:** `execution/reconcile/`, `execution/discrepancy/`, `/v1/reports/*`, `/v1/commands/*`, và nhánh sales-bot `isCustomerLeadHandoff` trong `execution/pipeline/pre_llm_guards.go`.

---

## Phần 2. Checklist Ra Production (Go-Live) — Giải Quyết vs Loại Bỏ

### 2.1. P0 — Các Vấn Đề CHẶN PRODUCTION (Bắt Buộc Sửa Trước Khi Chạy Live)

- [ ] **Gỡ lỗi CrashLoopBackOff lúc boot:** [serve.go](file:///home/luannt/application/opensource/eais/internal/httpapi/serve.go#L114-L130) gọi `ta.Embed(ectx)` đồng bộ cho mọi tenant trước khi mở HTTP và **exit code 1** nếu 1 tenant lỗi. Phải chuyển sang background worker có retry/backoff.
- [ ] **Xóa toàn bộ silent in-memory fallback khi Postgres lỗi** (chi tiết ở Phần 4): [bootstrap.go](file:///home/luannt/application/opensource/eais/internal/httpapi/bootstrap.go#L35-L81), [handlers_confirm.go](file:///home/luannt/application/opensource/eais/internal/httpapi/handlers_confirm.go#L21-L29), [sql_persistence.go](file:///home/luannt/application/opensource/eais/internal/httpapi/sql_persistence.go#L31-L90), [middleware.go](file:///home/luannt/application/opensource/eais/internal/httpapi/middleware.go#L327-L335).
- [ ] **Tách `/livez` và `/readyz`, mở kênh Prometheus chuẩn:**
  - `/healthz` ([handlers_query.go](file:///home/luannt/application/opensource/eais/internal/httpapi/handlers_query.go#L24-L34)) đang ping PG trực tiếp; nếu dùng làm liveness probe sẽ gây restart hàng loạt khi DB chập chờn.
  - `/v1/metrics?format=prometheus` ([handlers_query.go](file:///home/luannt/application/opensource/eais/internal/httpapi/handlers_query.go#L36-L50)) bắt auth theo 1 tenant và chỉ đọc RAM 1 pod → cần port nội bộ riêng (vd `:9090/metrics`) hoặc OTel exporter.
- [ ] **Loại bỏ state cục bộ khi chạy nhiều replica (HA):** `blockMonitor` (local file), `roomContext`, `revokedBefore`, `tenantIngestMu`, `coalescer`, và `quota/meter` trong [server.go](file:///home/luannt/application/opensource/eais/internal/httpapi/server.go#L107-L128) cần đưa về Postgres/Redis hoặc bỏ nếu không cần.
- [ ] **Đồng bộ Timeout, Pool & Graceful Shutdown:**
  - `askTimeout = 660s` nhưng `hs.Shutdown` chỉ chờ `15s` ([serve.go](file:///home/luannt/application/opensource/eais/internal/httpapi/serve.go#L152-L156)) → mỗi lần rolling deploy sẽ cắt ngang request dài.
  - Pool Postgres chính chưa có env cấu hình `MaxConns`/`MinConns`/`MaxConnLifetime`.
- [ ] **Hoàn thiện gói Deploy & Env:**
  - [docker-compose.prod.yml](file:///home/luannt/application/opensource/eais/deploy/docker-compose.prod.yml) thiếu `ui/web` + Reverse Proxy/TLS, đồng thời còn giữ `EAIS_PACK`/`EAIS_DATA` không khớp mô hình DB tenant.
  - [.env.example](file:///home/luannt/application/opensource/eais/.env.example) thiếu 5 biến mới (`EAIS_ENABLE_WORKING_BRIEF`, `EAIS_BRIEF_HISTORY_TURNS`, `EAIS_CONFIRM_TOKEN_SECRET`, `EAIS_ENABLE_TELEMETRY`, `EAIS_QA_CONTROLS`) và khai báo trùng `EAIS_VISION_*` (dòng 25-28 & 72-75).
- [ ] **Build & kiểm chứng UI thật:** Chạy `cd ui/web && bun install --frozen-lockfile && bun run typecheck && bun run build` và 1 luồng E2E đầu-cuối.

### 2.2. P1 — Cần Chốt Kiến Trúc Trước Khi Viết Lại / Triển Khai

1. **Router thống nhất Docs + DB:** Đưa `StructuredQuery` lên thành quyết định định tuyến chính thức ở S4 (không làm fallback của `RouteReject`).
2. **Hợp nhất luồng xác nhận:** Tách rạch ròi **1-Eyes (`ConfirmToken` bọc `ConfirmAndExecute`)** cho hành động user tự xác nhận và **4-Eyes (`Approvals`)** cho hành động cần người thứ 2 duyệt.
3. **Tích hợp SSO doanh nghiệp thật:** Kiểm chứng `EAIS_SSO_JWKS_URL` với IdP thật (Microsoft Entra ID / Google Workspace / Keycloak), chỉ giữ `tools/sso-portal` cho dev.
4. **Đo chất lượng thật cho `WorkingBrief`:** Chưa có benchmark accuracy khi giảm `EAIS_BRIEF_HISTORY_TURNS=1` — chỉ bật mặc định khi chứng minh không tụt chất lượng.

### 2.3. Danh Sách Loại Bỏ & Đóng Băng (Giảm 158k Dòng Xuống Lõi Gọn)

| Hạng mục | Quyết định | Lý do |
| :--- | :---: | :--- |
| `execution/workflow/` | **Xóa** | 0 caller prod, trùng lặp với `core/planner/`. |
| `isCustomerLeadHandoff` (`execution/pipeline/pre_llm_guards.go`) | **Xóa khỏi core** | Logic sales-bot lạc chỗ trong nền tảng dữ liệu nội bộ. |
| `execution/reconcile/`, `execution/discrepancy/`, `/v1/reports/*` | **Tách repo / Cắt khỏi Core** | Nghiệp vụ đối soát đặc thù, làm phình API surface. |
| `core/planner/`, `prompt_cache.go`, `chat_stream.go`, `retrieve/` fusion | **Đóng băng (Freeze)** | Chưa nối prod, chưa có số đo ROI thật. |
| API/UI Lab nội bộ (`mcnemar`, `redteam`, `inspector`, `qa`) | **Tách khỏi Prod build mặc định** | Chỉ chạy ở staging/eval profile. |

---

## Phần 3. Phân Tích Thị Trường: Môi Trường Prod Doanh Nghiệp Có Cần `eais` Không?

### 3.1. Doanh nghiệp CÓ CẦN bài toán mà `eais` giải không? → **CÓ, RẤT CẦN**
Trong môi trường doanh nghiệp thật (Ngân hàng, Tài chính/Kế toán, Bảo hiểm, Y tế, B2B Enterprise, SME VN chịu Nghị định 13/2023), 80% dự án GenAI nội bộ dừng ở PoC vì 3 rủi ro mà lõi `eais` đánh trúng:
1. **Sai số liệu / bịa số / nhầm hàng cột bảng** → `*big.Rat` + `table_binding` + `SQLGuard` là điểm khác biệt thật.
2. **Lộ dữ liệu chéo phòng ban & lộ PII ra LLM bên ngoài** → `FORCE RLS` + RBAC + DLP/`rolemask` là yêu cầu bắt buộc (compliance blocker).
3. **Không có Audit Trail & Kiểm soát hành động** → Trace X-Ray + SHA-256 Audit Chain + 4-Eyes/ConfirmToken giải đúng bài toán thanh tra/pháp chế.

### 3.2. Doanh nghiệp CÓ CẦN toàn bộ `eais` hiện tại (`158k` dòng, `110+` endpoint, `12` trang UI) không? → **KHÔNG**
- **Enterprise lớn:** Đã có SSO, BI, Approval (Jira/ERP), Observability (Datadog/Prometheus). Họ cần một **AI Control Gateway mỏng** cắm vào hệ thống sẵn có, không muốn gánh 1 nền tảng tự chế khổng lồ do 1 người duy trì.
- **SME (đặc biệt tại VN):** Cần **cài xong chạy trong 30 phút** (upload PDF/Excel + nối 1 DB read-only là hỏi được qua Web/Zalo/Teams). Họ không có đội DevOps/MLOps để chỉnh 52 biến env hay `pack.yaml`.

### 3.3. Hai Hướng Định Vị Khi Viết Lại (Chọn Đúng 1)
1. **Hướng A — Enterprise AI Control Gateway (Bán cho đội IT/Tech):** 1 binary Go gọn + Postgres; chỉ giữ **Auth/RLS + SQLGuard RO + RAG/DLP/`rolemask` + `*big.Rat` + Audit Trace**; 1 API thống nhất (`/v1/ask`, `/v1/mcp`).
2. **Hướng B — Trusted Internal Copilot đóng gói (Bán cho SME/phòng ban):** Giữ tối đa 4 màn hình UI (`Chat + Bằng chứng`, `Tài liệu & DB`, `Phân quyền & Duyệt`, `Nhật ký kiểm toán`), đóng gói 1 lệnh `docker compose up` với cấu hình mặc định thông minh, ẩn toàn bộ độ phức tạp kỹ thuật.

---

## Phần 4. Kiểm Toán Toàn Bộ Logic Fallback (Fail-Fast vs Hậu Thuẫn)

### Nguyên tắc phân loại (First Principles)
- **ĐÁ LỖI LUÔN (Fail-Fast / Fail-Closed):** Mọi lỗi **cấu hình sai, thiếu secret, lỗi kết nối/schema DB, lỗi khởi tạo bảo mật (DLP/RLS/Audit/Approval/RateLimit), hoặc sai hợp đồng dữ liệu nội bộ**. Tuyệt đối **KHÔNG** fallback âm thầm sang RAM, giá trị mặc định, hay `200 OK` giả — vì che giấu bug trên prod, phá hỏng HA đa pod và tạo lỗ hổng bảo mật (Fail-Open).
- **GIỮ FALLBACK (Hậu thuẫn / Resilience thật sự):** Chỉ áp dụng cho **lỗi tạm thời từ bên thứ 3 ngoài tầm kiểm soát** (LLM provider 429/5xx/timeout) hoặc **cơ chế an toàn UX đã thiết kế rõ ràng** (S9 phát hiện LLM bịa số → từ chối hoặc rơi về trích xuất nguyên văn đã qua kiểm định S9).

### 4.1. Bảng Kiểm Toán Chi Tiết Từng Điểm Fallback Trong Codebase

#### Nhóm 1 — NGUY HIỂM: Phải GỠ & ĐÁ LỖI LUÔN (Fail-Fast / Fail-Closed)

| # | Vị trí (`file:line`) | Logic Fallback hiện tại | Vấn đề trên Production | Cách sửa khi viết lại |
| :-: | :--- | :--- | :--- | :--- |
| 1 | [bootstrap.go:64-81](file:///home/luannt/application/opensource/eais/internal/httpapi/bootstrap.go#L64-L81) | `NewPGApprovalStore` / `NewPGAuditChainStore` lỗi → chỉ `log.Error` rồi **fallback sang `NewMemoryStore` / `NewMemoryAuditChainStore`** | **Nghiêm trọng (Fail-Open):** Lỗi DB/migration khiến toàn bộ phê duyệt 4-Eyes và Audit Chain SHA-256 rơi vào RAM, mất sạch khi restart, lệch giữa các pod nhưng server vẫn chạy `200 OK`. | **Đá lỗi boot (`exit 1`)** nếu đang chạy Postgres mà không khởi tạo được store. Chỉ cho phép `MemoryStore` trong unit test. |
| 2 | [bootstrap.go:35-62](file:///home/luannt/application/opensource/eais/internal/httpapi/bootstrap.go#L35-L62) | `NewPGJobStore` / `NewFileJobStore` lỗi → chỉ `log.Error` rồi **fallback sang `NewJobRegistry(1024)` trong RAM** | Trạng thái job ingest biến mất khi restart hoặc khi user hỏi `/v1/jobs/{id}` trúng pod khác. | **Đá lỗi boot (`exit 1`)** nếu bật PG/file store mà mở thất bại. |
| 3 | [handlers_confirm.go:21-29](file:///home/luannt/application/opensource/eais/internal/httpapi/handlers_confirm.go#L21-L29) | `ConfirmTokenStore()` không có → fallback `NewMemoryStore()`; `NewWithStore` lỗi (vd secret yếu) → **trả `nil` và âm thầm tắt route `/v1/confirm/*`** | Đặt `EAIS_CONFIRM_TOKEN_SECRET` sai định dạng trên prod nhưng server vẫn boot bình thường rồi trả `404` lúc chạy thật; hoặc chạy RAM phá vỡ single-use trên đa pod. | Nếu `EAIS_CONFIRM_TOKEN_SECRET != ""`: **bắt buộc dùng PG store và đá lỗi boot ngay** nếu secret không hợp lệ. |
| 4 | [sql_persistence.go:31-40](file:///home/luannt/application/opensource/eais/internal/httpapi/sql_persistence.go#L31-L40), [82-90](file:///home/luannt/application/opensource/eais/internal/httpapi/sql_persistence.go#L82-L90) | `ps.GetSQLPack` / `ps.GetSQLSession` trả `err != nil` → **nuốt lỗi và fallback sang cache RAM (`s.sqlPacks` / `s.sqlSessions`)** | Khi PG lỗi quyền/kết nối, hệ thống âm thầm trả `SQLPack` cũ trong RAM (có thể chứa `allowed_tables` / `row_scope_rules` đã bị thu hồi!). | **Phân biệt `not found` với `err != nil`:** có `err` từ DB thì **trả lỗi 503 ngay**, không đọc fallback RAM. |
| 5 | [middleware.go:327-335](file:///home/luannt/application/opensource/eais/internal/httpapi/middleware.go#L327-L335) | `EAIS_DISTRIBUTED_RATELIMIT=true`: `ws.IncrementWindow(...)` lỗi → **nuốt `err` (Fail-Open)** và còn **hardcode `120` RPM** thay vì đọc `EAIS_ASK_RPM` | Khi PG rate-limit lỗi, request vượt hạn mức vẫn lọt qua không một dòng log; cấu hình `EAIS_ASK_RPM` bị bỏ qua ở tầng phân tán. | Đọc đúng cấu hình RPM; nếu `IncrementWindow` lỗi thì log cảnh báo rõ và quyết định fail-closed hoặc circuit-breaker tường minh (không nuốt lỗi câm). |
| 6 | [model_wiring.go:168-179](file:///home/luannt/application/opensource/eais/internal/runtime/model_wiring.go#L168-L179) | `AnswerFallback.unusable`: ngay cả khi lỗi là **`FaultCode` (sai API key / sai model / sai URL)** hoặc **hết tiền tài khoản nhà cung cấp (`!Retryable`)**, vẫn **fallback về `Extractive` và trả HTTP `200 OK`** | Che giấu hoàn toàn lỗi cấu hình/hết tiền trên prod! Monitoring thấy HTTP 200 xanh rì trong khi AI đã chết và chỉ trả đoạn văn thô. | **Tách đôi:** `FaultCode` / `401` / `402` / `403` → **đá lỗi `502`/`503` ngay** (và bật alert). Chỉ fallback `Extractive` cho lỗi tạm thời (`429`/`5xx`/timeout) hoặc bảo mật (chứa secret). |
| 7 | [server.go:94-97](file:///home/luannt/application/opensource/eais/internal/httpapi/server.go#L94-L97) | `LoadEnterpriseRAGConfig` lỗi → chỉ `log.Error` rồi **"using safe defaults"** | Admin cấu hình sai env trên prod nhưng server vẫn chạy với giá trị mặc định khác ý định. | **Đá lỗi boot (`exit 1`)** khi bất kỳ biến cấu hình env nào sai cú pháp/miền giá trị. |
| 8 | [ratelimit.go:172-180](file:///home/luannt/application/opensource/eais/platform/httpsec/ratelimit.go#L172-L180), [enterprise_wiring.go:275](file:///home/luannt/application/opensource/eais/internal/runtime/enterprise_wiring.go#L275), [tool_executor.go:114](file:///home/luannt/application/opensource/eais/internal/runtime/tool_executor.go#L114) | `EnvRPM`, `ParseBoolEnvDefault`, `configTimeout`: gặp giá trị rác (vd `EAIS_ASK_RPM=abc`, `EAIS_CRAG_ENABLED=yes1`) → **âm thầm dùng giá trị fallback** | Typo trong file `.env` / Helm chart không bao giờ bị phát hiện lúc deploy. | **Chỉ dùng default khi biến RỖNG (`""`)**. Nếu biến có giá trị mà parse lỗi → **đá lỗi boot ngay**. |
| 9 | [handlers_tool_exec.go:23](file:///home/luannt/application/opensource/eais/internal/httpapi/handlers_tool_exec.go#L23) | `var defaultToolDLP, _ = guard.NewDLPGuard("vn_standard", nil)` — **bỏ qua lỗi `_`** | Nếu profile DLP hỏng, `defaultToolDLP` thành `nil` và tool output không được lọc PII. | Dùng `must` / khởi tạo trả lỗi ở `Serve` và **fail-fast** nếu DLP không khởi tạo được. |
| 10 | [bootstrap.go:27-34](file:///home/luannt/application/opensource/eais/internal/httpapi/bootstrap.go#L27-L34) | `EAIS_FAILURE_FLYWHEEL_PATH` được đặt nhưng mở file lỗi → nuốt lỗi, `failures = nil` | Cấu hình ghi nhận lỗi thất bại âm thầm không hoạt động. | Nếu đã đặt env mà không mở được file → **đá lỗi boot**. |
| 11 | [ask.go:173-185](file:///home/luannt/application/opensource/eais/execution/pipeline/ask.go#L173-L185) & [grounded_fallback.go:91-105](file:///home/luannt/application/opensource/eais/core/pipeline/grounded_fallback.go#L91-L105) | `applyDocsOnlyFallback` ép `RouteClarification` → `RouteRAG`; còn `StructuredQuery` bị đẩy làm fallback của `RouteReject` | Hai nhánh fallback đè lên nhau làm rối định tuyến Docs vs DB, khó debug khi tenant có cả tài liệu lẫn DB. | **Gỡ 2 fallback chắp vá này**; thay bằng 1 bộ định tuyến S4 tường minh (Docs / DB / Hybrid / Clarify / Reject). |

---

#### Nhóm 2 — ĐÁNG XEM XÉT / CẦN SIẾT LẠI (Đang Đứng Giữa Ranh Giới)

| # | Vị trí (`file:line`) | Logic hiện tại | Nhận xét & Hướng xử lý |
| :-: | :--- | :--- | :--- |
| 12 | [intent_fallback.go:45-230](file:///home/luannt/application/opensource/eais/core/pipeline/intent_fallback.go#L45) (`KnowledgeProbe`) | Khi rule-based intent không khớp, thăm dò kho RAG (`knowledge_fallback`) nếu `cover >= min_cover`. | **Hợp lý cho RAG tự do**, nhưng cần tách rõ khỏi nhánh DB và ghi rõ lý do vào Trace. Nếu không cấu hình `knowledge_fallback` thì trả rõ `out_of_scope` (hiện đã làm đúng). |
| 13 | [vision.go:222](file:///home/luannt/application/opensource/eais/intelligence/models/vision.go#L222) (`raw_fallback`) | Khi model Vision không trả JSON chuẩn, rơi về `fields["_parse_mode"] = "raw_fallback"` giữ text thô. | **Giữ được cho OCR tài liệu**, nhưng nếu dùng cho luồng trích xuất hóa đơn/số liệu tự động (cần schema chặt) thì phải **đá lỗi** thay vì dùng text thô. |
| 14 | [headers.go:54-60](file:///home/luannt/application/opensource/eais/platform/httpsec/headers.go#L54-L60) (`ParseStrictACL`) | Nếu `raw == ""` dùng `fallbackRoles`. | Kiểm tra kỹ caller: chỉ chấp nhận fallback sang quyền tối thiểu (least privilege), **cấm** fallback sang quyền rộng hơn khi header/cấu hình trống. |
| 15 | [contextualizer.go:58-96](file:///home/luannt/application/opensource/eais/intelligence/rag/contextualizer.go#L58) & [diversity_context.go:35-38](file:///home/luannt/application/opensource/eais/intelligence/rag/retrieve/diversity_context.go#L35) | Khi không có tóm tắt LLM thì cắt tiêu đề cấu trúc (`structuralFallbackSummary`); khi MMR vượt ngưỡng tương đồng thì lấy `fallbackIdx` tốt nhất còn lại. | **Hợp lý (thuật toán thuần túy, tất định)** — không che giấu lỗi hạ tầng. |

---

#### Nhóm 3 — HẬU THUẪN CHUẨN: NÊN GIỮ (Resilience & Safety Thực Sự)

| # | Vị trí (`file:line`) | Logic Fallback hiện tại | Vì sao NÊN GIỮ |
| :-: | :--- | :--- | :--- |
| 16 | [app_bundle.go:188-193](file:///home/luannt/application/opensource/eais/internal/runtime/app_bundle.go#L188-L193) & [model_wiring.go:106-113](file:///home/luannt/application/opensource/eais/internal/runtime/model_wiring.go#L106-L113) | `EAIS_ANSWER_FALLBACK_*` (Failover / HedgedGateway sang model/provider dự phòng) | **Hậu thuẫn chuẩn mực:** Provider LLM bên ngoài hay gặp 429/502/timeout. Lưu ý: nếu cấu hình `EAIS_ANSWER_FALLBACK_*` sai thì hiện tại đã trả lỗi boot ngay (dòng 191) — rất tốt! |
| 17 | [model_wiring.go:132-140](file:///home/luannt/application/opensource/eais/internal/runtime/model_wiring.go#L132-L140) | Phát hiện câu hỏi hoặc bằng chứng chứa chuỗi bí mật (secret) → **không gửi ra LLM ngoài**, rơi về `Extractive` cục bộ | **Hậu thuẫn bảo mật tuyệt vời:** Bảo vệ tuyệt đối secret không rời khỏi hạ tầng nội bộ. |
| 18 | [grounded_fallback.go:64-89](file:///home/luannt/application/opensource/eais/core/pipeline/grounded_fallback.go#L64-L89) (`tryExtractiveFallback`) | S9 phát hiện bản nháp LLM lệch số liệu (chỉ lỗi fidelity, không phải lỗi DLP/prompt leak) → rơi về trích xuất nguyên văn đã qua S9; nếu vẫn không đạt → trả template từ chối `fallback_unverified` (`ActionFallback`) | **Hậu thuẫn UX + An toàn dữ liệu:** Không bao giờ bịa số ra cho user, vẫn giúp user đọc được đoạn bằng chứng gốc đã kiểm định. |
| 19 | [handlers_agent_keys.go:36-41](file:///home/luannt/application/opensource/eais/internal/httpapi/handlers_agent_keys.go#L36-L41) & [authenticator.go:61-79](file:///home/luannt/application/opensource/eais/core/auth/authenticator.go#L61-L79) | Multi-scheme auth router: có prefix `AgentKeyPrefix` thì đi thẳng `AuthenticateAgentKey` (không rơi xuống JWT); không có prefix thì mới sang JWT. | **Đúng thiết kế (Fail-Closed):** Agent key sai/thu hồi bị từ chối ngay, không bao giờ lọt xuống tầng auth sau. |
| 20 | [planner.go:277-280](file:///home/luannt/application/opensource/eais/core/planner/planner.go#L277-L280) | `OnFailure.FallbackExecutor` khi 1 step trong DAG thất bại (trừ khi hết budget hoặc hủy ctx) | **Hợp lý ở tầng điều phối** (hiện đang đóng băng chờ nối prod; khi dùng lại cần log/trace rõ nhánh fallback). |

---

## Phần 5. Lộ Trình Viết Lại Gọn & Chuẩn Production (Đề Xuất 4 Giai Đoạn)

1. **Giai đoạn 0 — Chốt phạm vi sản phẩm (1 ngày):**
   - Chọn dứt khoát **Hướng A (AI Control Gateway)** hay **Hướng B (Copilot đóng gói)**.
   - Cắt bỏ `execution/workflow/`, `isCustomerLeadHandoff`, tách `reconcile`/`discrepancy`/lab endpoints khỏi bản build Production.
2. **Giai đoạn 1 — Khóa chặt kỷ luật Fail-Fast & Nền Hạ Tầng (3–5 ngày):**
   - Viết 1 gói `internal/config` tập trung (thay cho 52 chỗ gọi `os.Getenv` rải rác): validate toàn bộ env lúc boot, **sai là `exit 1` ngay**.
   - Gỡ toàn bộ 11 điểm fallback nguy hiểm ở **Nhóm 1** (không còn silent in-memory fallback khi PG lỗi; tách `FaultCode`/`401`/`402` khỏi `AnswerFallback`).
   - Gỡ `ta.Embed()` đồng bộ lúc boot ở `serve.go`; tách `/livez`, `/readyz`, port Prometheus nội bộ; đồng bộ `Shutdown` timeout với `askTimeout`; thêm env tuning cho PG pool.
3. **Giai đoạn 2 — Thiết kế lại 2 luồng lõi sạch sẽ (5–7 ngày):**
   - **Unified S4 Router:** Định tuyến rõ Docs / DB (`StructuredQuery`) / Hybrid / Reject, không dùng fallback chắp vá.
   - **Unified Action Gate:** Gắn `ConfirmAndExecute` vào các hành động 1-Eyes và tách rõ luồng 4-Eyes (`Approvals`).
   - Đưa state còn nằm trong RAM/local disk (`blockMonitor`, `roomContext`, `revokedBefore`, `quota`) về Postgres hoặc bỏ nếu ngoài phạm vi.
4. **Giai đoạn 3 — Đóng gói Prod & Kiểm Chứng Đầu-Cuối (3–5 ngày):**
   - Hoàn thiện `docker-compose.prod.yml` (Backend + `ui/web` + Reverse Proxy/TLS + Migrations) và `.env.example`.
   - Test tích hợp OIDC/JWKS thật, chạy full gate (`go test -race ./...`, `fe_gate.sh`, `bun run build`, Playwright E2E, load test đa replica 2 pod).
