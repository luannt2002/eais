# EAIS — Repo Structure Blueprint & Single Source of Truth

> Bản đồ kiến trúc & luồng vận hành duy nhất của `eais` (cập nhật ngày `2026-12-21` tại commit `2b3e1cb`, đối chiếu trực tiếp từ đĩa thật).
> Chi tiết từng tệp (tất cả `881` tệp `.go`, số dòng, số hàm và tóm tắt nội dung) xem tại [repo_file_inventory.md](file:///home/luannt/application/opensource/eais/docs/repo_file_inventory.md).
> **Triết lý thiết kế (`project-audit-mentor`):** Tách bạch tuyệt đối **Luồng Sản Phẩm** (Phần 1–2) khỏi **Engineering Harness 8 thành phần** (Phần 4).

---

## Phần 1 — 8 Luồng Sản Phẩm End-to-End (Góc Nhìn Người Dùng & Hệ Thống)

| Phase / Luồng Sản Phẩm | Ai dùng & Kết quả nhận được | Package Cốt Lõi | UI Console (`ui/web/src/pages/` — 12 trang) | Lệnh Verify 1 Dòng |
| :--- | :--- | :--- | :--- | :--- |
| **Phase 1 — Danh tính, SSO & Phân quyền (RBAC)** | Nhân viên/Agent đăng nhập qua SSO PKCE hoặc Scoped API Key khóa cứng `workspace_id` + `agent_id` (`0004_scoped_agent_key_lookup.sql`); xác thực `Principal`, nạp quyền `Default-Deny O(1)`, thu hồi phiên trên PG. | `core/{contracts,auth,policy,decimal}`, `core/tenant/{,meta,overlay}`, `tools/sso-portal/`, `data/normalization/` | `LoginPage.tsx`, `AuthCallbackPage.tsx`, `AccessPage.tsx`, `WorkspacesPage.tsx`, `WorkspaceDetailPage.tsx`, `BotsPage.tsx` | `go test -count=1 ./core/auth ./core/contracts ./core/policy ./core/decimal ./core/tenant/... ./tools/sso-portal ./data/normalization` |
| **Phase 2 — Nạp Tri Thức BiTemporal & Streaming Upload** | Quản trị viên upload PDF/DOCX/XLSX/PPTX/CSV/JSON/MD qua **multipart streaming** + semaphore `429` (không double-buffer RAM), tách `quarantine`, `pdftotext` chặn `stderr` 64KB, dọn job ingest treo > 15 phút lúc boot (`FailStaleIngestJobs`). | `data/{ingestion,entityresolution,sourceoftruth}`, `intelligence/rag/parse/`, `internal/httpapi/upload_stream.go` | `IngestPage.tsx` | `go test -count=1 ./data/... ./intelligence/rag/parse` |
| **Phase 3 — Hỏi Đáp Đa Phương Thức & Bộ Nhớ Ngữ Cảnh** | Người dùng gửi câu hỏi qua `POST /v1/ask` hoặc `/v1/ask/stream`; kiểm soát quyền bot, chặn prompt injection, **tùy chọn `WorkingBrief`** (`EAIS_ENABLE_WORKING_BRIEF=true`) để nhớ tiêu chí xuyên phiên, hỏi lại 1 câu khi conflict. | `core/pipeline/{,rewrite,evidence}`, `core/{brief,normalizer,proactive}`, `intelligence/{intent,router}` | `QueryPage.tsx` | `go test -count=1 ./core/pipeline/... ./core/brief ./core/normalizer ./core/proactive ./intelligence/intent ./intelligence/router` |
| **Phase 4 — Truy Hồi Lai BiTemporal & Cổng LLM BYOK** | RAG exact cache kiểm trước lexical/embedding → ACL + BiTemporal → BM25 + `pgvector` + RRF → CRAG. **Ranh giới LLM bắt buộc qua `rolemask.Mask`** (che SĐT VN trong câu hỏi + bằng chứng sao chép). Gọi LLM qua `TieredGateway`, `FailoverGateway`, `StreamGenerate`. | `intelligence/rag/{,parse,chunk,retrieve,audit}`, `intelligence/models/`, `platform/keyvault/`, `reliability/rolemask/` | `EvidencePage.tsx` | `go test -count=1 ./intelligence/rag/... ./intelligence/models ./platform/keyvault ./reliability/rolemask` |
| **Phase 5 — Kiểm Định S9, Vết Kiểm Toán, Hints & Telemetry** | Cổng S9 hậu kiểm số học `*big.Rat`, cross-row mismatch, Two-Stage DLP (`Luhn` + `Shannon entropy`), `InspectToolOutput` kèm `rolemask`. Ghi vết SHA-256 fail-closed, `GET /v1/trace/{id}` trả kèm **`hints`** chẩn đoán, `GET /v1/telemetry` (flag `EAIS_ENABLE_TELEMETRY`). | `reliability/{guard,validation,grader,rolemask}`, `observability/{traces,metrics}`, `core/telemetry`, `evals/...` | `EvidencePage.tsx`, `AnalyticsPage.tsx`, `GovernancePage.tsx` | `go test -count=1 ./reliability/... ./observability/... ./core/telemetry ./evals/...` |
| **Phase 6 — Hành Động Có Kiểm Soát, ConfirmToken, 4-Eyes & MCP** | `SQLGuard` 4 lớp + `EXPLAIN` cost guard + `pgxpool` read-only + chặn `BYPASSRLS`; MCP `InputSchema` runtime validation; **4-Eyes** (`approvals`) + **One-Time Parameter-Bound `ConfirmToken`** (`/v1/confirm/issue`, `/v1/confirm/redeem`); đối soát `*big.Rat` (`reconcile`), phiếu lệch số (`discrepancy`). | `execution/{approvals,confirmtoken,dataguard,discrepancy,mcp,quota,reconcile,sqlguard,toolcalling,workflow}`, `core/pipeline/ingress/` | `OperationsPage.tsx`, `GovernancePage.tsx` | `go test -count=1 ./execution/... ./core/pipeline/ingress` |
| **Phase 7 — Hạ Tầng Đa Tenant & PostgreSQL FORCE RLS** | `5` migrations SQL (`0001_schema.sql` → `0005_working_briefs_and_confirm_tokens.sql`) với `FORCE RLS` trên các bảng tenant-scoped; `EAIS_BLOCK_PRIVATE_DB_DSN` chống SSRF DB; `TenantRegistry` có trần `1000` tenant. | `platform/{pgstore,httpsec,safenet,multidb}`, `db/`, `cmd/eais`, `internal/{cli,httpapi,runtime}` | `GovernancePage.tsx` | `go test -count=1 ./platform/... ./internal/... ./cmd/...` |
| **Phase 8 — QA Tất Định (Ngoài Prod)** | Header `X-EAIS-Now` (`+07:00`) và `X-EAIS-Task-ID` (tắt cứng ở `prod`/`production`), fixture adversarial chứa SĐT lắt léo, dữ liệu cũ `> 30 ngày`, và 3 mẫu Prompt Injection. | `core/qa/`, `internal/httpapi/qa_controls.go` | — | `go test -count=1 ./core/qa` |

---

## Phần 2 — Thống Kê Tổng Repo (Đo Trực Tiếp Trên Đĩa, Commit `2b3e1cb`)

- **Tổng tệp `.go`:** `881` (`472` prod / `409` test)
- **Tổng dòng mã Go:** `158,865`
- **Tổng số hàm (`func`):** `6,026`
- **Số thư mục chứa `.go`:** `77` (`75` Go packages từ `go list ./...`)
- **Tệp prod vượt trần `350` dòng:** **`0`**
- **SQL migrations:** `5` (`0001_schema.sql`, `0002_seed_init.sql`, `0003_workspaces_and_agents.sql`, `0004_scoped_agent_key_lookup.sql`, `0005_working_briefs_and_confirm_tokens.sql`)
- **UI Console:** `12` trang React/TS trong `ui/web/src/pages/`
- **Agent skills:** `16` thư mục trong `.agents/skills/`

### Các package mới thêm từ đợt đồng bộ GoFind → `eais` (`13f6429` → `2b3e1cb`)

| Package | Vai trò | Trạng thái nối |
| :--- | :--- | :--- |
| `core/brief/` | `WorkingBrief` state machine, caps (50 slot, 200 ký tự), TTL, conflict, ordinal, PII guard | **LIVE (sau flag `EAIS_ENABLE_WORKING_BRIEF`)** + PG RLS + `/v1/brief*` |
| `core/normalizer/` | Chuẩn hóa tiền VN, khoảng số, ngày tương đối theo `Clock` `+07:00` (0 regex) | **LIVE** (được gọi qua `execution/brief/service.go`) |
| `core/proactive/` | 4 tầng rủi ro, 5 loại mơ hồ, ma trận `Risk×Certainty` (tối đa 1 câu hỏi/lượt) | **PARTIAL** (dùng cho conflict trong `core/brief`, chưa dùng cho tool exec) |
| `core/telemetry/` | Nhật ký thực thi & token JSON theo schema GoFind, bắt buộc scrubber DLP | **LIVE (sau flag `EAIS_ENABLE_TELEMETRY`)** + `GET /v1/telemetry` |
| `core/qa/` | QA controls (`X-EAIS-Now`, `X-EAIS-Task-ID`) + adversarial fixture | **LIVE (sau flag `EAIS_QA_CONTROLS`, tắt cứng ở `prod`)** |
| `execution/confirmtoken/` | One-time confirmation token HMAC-SHA256 gắn chặt bộ tham số | **LIVE (khi có `EAIS_CONFIRM_TOKEN_SECRET`)** + PG RLS + `/v1/confirm/*` |
| `reliability/rolemask/` | Che SĐT VN theo vai trong văn bản tự do (0 regexp, fuzz 26M execs) | **LIVE mặc định** (LLM boundary, `InspectToolOutput`, brief PII, telemetry scrub) |
| `core/planner/` | DAG code-first (`Executor: "code"`, budget, retry/fallback/replan) | **UNWIRED BUILDING BLOCK** (đủ unit test `-race`, chờ tác vụ đa bước thật) |

Xem bảng đầy đủ từng thư mục & từng tệp tại [repo_file_inventory.md](file:///home/luannt/application/opensource/eais/docs/repo_file_inventory.md).

---

## Phần 3 — Bất Biến Kiến Trúc & Engineering Harness (Chuẩn `harness2`)

Cấu hình nằm 100% trong Git tại `.agents/harness_manifest.json` (Schema v2), tách thành 8 thành phần (`c1..c8`):

1. **Always-On (có trần `always_on_max_chars: 16000`):**
   - `c2` **Guardrails (`INV`, Locked):** `.agents/rules/eais-architecture.md`, `.agents/rules/eais-frontend.md`, `core/{auth,policy}`, `reliability/{guard,validation}`, `execution/{dataguard,sqlguard}`, `platform/{httpsec,safenet}`.
   - `c1` **System Prompt (`DOM`, Soft)** & `c4` **Tool Guidance (`INV`, Soft):** tách khỏi luật bảo mật, chỉ tinh chỉnh offline qua `Propose → Probe → Compose`.
2. **On-Demand & Cách ly ngữ cảnh:**
   - `c6` **Skills (`DOM`, Soft):** 16 skill trong `.agents/skills/` (bao gồm `project-audit-mentor`, `eais-harness-evolver`, `repo-quality-gate`, `eais-verify`, ...).
   - `c3` **Memory (`DOM`, Soft):** `feature-map.md`, `docs/harness_engineering_guide.md`, `qa_memory.jsonl` (chặn lưu `keep` từ bằng chứng `confounded`).
   - `c5` **Subagents (`INV`, Soft):** làn cô lập ngữ cảnh cho tác vụ đầu vào lớn → kết luận gọn.
3. **Tất định 0-token & Tool-loop (`Locked` — 4-Eyes):**
   - `c7` **Scripts (`INV`, Locked):** `scripts/ci/verify.sh`, `internal/gates` (cấm comment slop, cấm tên tiếng Việt trong Go, cấm file prod > 350 dòng, cấm rẽ nhánh `dev`/`prod` trong domain, cấm trường `Tenant` trong `*Request*`).
   - `c8` **Plugins / Hooks (`INV`, Locked):** `.agents/hooks.json`, `execution/mcp`, `platform`.
