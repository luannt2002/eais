# EAIS v2 — Master Architecture Redesign & Autonomous Rewrite Workflow Plan

> **Ngày lập:** `2026-12-21` · **Baseline commit:** `7217030` (`881` tệp `.go`, `75` packages, `138` HTTP routes, `12` trang UI)
> **Nguồn tổng hợp:**
> 1. Audit thực tế 100% thư mục trên đĩa (`core/`, `data/`, `execution/`, `intelligence/`, `internal/`, `platform/`, `reliability/`, `observability/`, `ui/`, `db/`, `deploy/`, `evals/`, `scripts/`, `tools/`).
> 2. [eais_prod_readiness_and_fallback_audit.md](file:///home/luannt/application/opensource/eais/docs/eais_prod_readiness_and_fallback_audit.md) (11 điểm fallback Fail-Open + checklist Go-Live).
> 3. [next_gen_plan.md](file:///home/luannt/application/opensource/eais/docs/next_gen_plan.md), [eais_audit_findings_report.md](file:///home/luannt/application/opensource/eais/docs/eais_audit_findings_report.md), [audit_roadmap_and_flows.md](file:///home/luannt/application/opensource/eais/docs/audit_roadmap_and_flows.md), [eais_next_gen_plan.md](file:///home/luannt/application/opensource/eais/docs/eais_next_gen_plan.md).
>
> **Mục tiêu:** Thiết kế lại cấu trúc thư mục & module chuẩn **SOLID + Clean 1-Way DAG + Fail-Fast Production**, và đóng gói thành **Workflow Plan 8 Wave (Wave 0 → Wave 7)** để chạy ngầm / song song giải quyết dứt điểm toàn bộ vấn đề trong 1 phiên làm việc khép kín, có cổng kiểm nhị phân sau mỗi Wave.

---

## Phần 1. Chẩn Đoán Gốc Rễ Kiến Trúc Hiện Tại (Vì Sao Phải Viết Lại Cấu Trúc)

| # | Bệnh kiến trúc (Đã đo trực tiếp trên đĩa) | Bằng chứng | Hậu quả trên Production |
| :-: | :--- | :--- | :--- |
| 1 | **Đảo ngược tầng nghiêm trọng trong `core/`** | `core/pipeline` kéo **17 package tầng trên** (`data/*`, `intelligence/*`, `reliability/*`, `observability/*`); `core/qa` chứa `net/http` middleware; `core/telemetry` kéo `intelligence/models`; `core/brief` kéo `reliability/rolemask`; `core/tenant/pack.go` kéo `data/*` + `intelligence/*`. | `core/` không còn là lõi thuần; sửa 1 lớp hạ tầng kéo theo biên dịch và test lại cả hệ thống. |
| 2 | **3 God-Packages & 1 God-Struct** | `internal/httpapi.server` (**35 field**, **138 routes**, 25 file import thẳng `pgstore`); `platform/pgstore` (**50 file**, kéo **22 package**); `execution/sqlguard` (**19 file**, 3.8k LOC trộn bảo mật SQL với NL2SQL/session/pack/cost). | Khó bảo trì, không thể tái sử dụng thư viện lõi, dễ rò rỉ phụ thuộc vòng. |
| 3 | **11 điểm Fallback Fail-Open** | [bootstrap.go](file:///home/luannt/application/opensource/eais/internal/httpapi/bootstrap.go#L35-L81), [handlers_confirm.go](file:///home/luannt/application/opensource/eais/internal/httpapi/handlers_confirm.go#L21-L29), [sql_persistence.go](file:///home/luannt/application/opensource/eais/internal/httpapi/sql_persistence.go#L31-L90), [middleware.go](file:///home/luannt/application/opensource/eais/internal/httpapi/middleware.go#L327-L335), [model_wiring.go](file:///home/luannt/application/opensource/eais/internal/runtime/model_wiring.go#L168-L179). | DB lỗi vẫn trả `200 OK` rồi đẩy Approval/Audit Chain/Job xuống RAM; sai API key vẫn trả `200 OK`; lỗi PG rate-limit cho qua luôn. |
| 4 | **Cấu hình phân tán (72 chỗ `os.Getenv`)** | `27` trong `internal/runtime/`, `25` trong `internal/httpapi/`, `5` trong `internal/cli/`, `6` trong `platform/pgstore/`, `middleware.go:327` đọc env **mỗi request**. | Không có Single Source of Truth cho cấu hình; typo env không bị bắt lúc boot. |
| 5 | **Xung đột Migration DB & Trùng lặp Code** | `0001_schema.sql` (L1311–1443) và `0003_workspaces_and_agents.sql` khai báo **trùng 4 bảng với cột khác nhau**; `0001` có 3 bảng audit, 2 bảng vector, 3 bảng report; `core/normalizer` trùng `data/normalization`; `execution/workflow` trùng `core/planner`; `execution/confirmtoken` trùng vai `execution/approvals`. | Schema drift ngầm trên DB sạch; gánh nặng bảo trì tăng gấp đôi. |
| 6 | **Nghiệp vụ đặc thù & Eval Lab dính cứng vào Core Binary** | `execution/reconcile` (2.4k LOC), `execution/discrepancy` (1.5k LOC), `evals/` (14.6k LOC) bị `internal/httpapi` và `internal/cli` import thẳng; `scripts/uat/` phình thành 25 script; `ui/web` phình 12 trang. | Binary prod nặng nề, surface tấn công >138 endpoint, 1 người không thể duy trì. |
| 7 | **Lỗ hổng bảo mật & vận hành P0 còn treo** | `serve.go:114-130` embed đồng bộ lúc boot (CrashLoopBackOff); `documentsList`/`documentInspect`/`toolSQL*`/`ProjectDBExecutor` thiếu check `pr.Scopes` của Agent Key; `approvalsDecide` bỏ qua Vault DB khi chạy `sql.write:`; `ask.go:184` đẩy `StructuredQuery` làm fallback của `RouteReject` và bỏ qua `finalizeOutcome`. | Lộ quyền Agent Key, mất dữ liệu khi deploy, không chạy HA đa pod an toàn. |
| 8 | **Cổng kiến trúc `internal/gates` thiếu DAG check** | Không có test chặn import ngược tầng; `slop_gate_test.go` bỏ sót `internal/`. | Kiến trúc trôi dần về monolith rối mà CI vẫn xanh. |

---

## Phần 2. Thiết Kế Lại Cấu Trúc Thư Mục & Module (Target Architecture v2)

### 2.1. Quy Tắc Phụ Thuộc 1 Chiều Bất Biến (Ép Bằng dag_gate_test.go)

```text
Layer 0: pkg/*            (0 import nội bộ eais — thư viện Go thuần, tách go.mod riêng được)
            ▲
Layer 1: core/*           (chỉ import pkg/*, core/* — thuần domain, 0 HTTP, 0 PGX, 0 data/intel)
            ▲
Layer 2: data/*           (chỉ import pkg/*, core/*, data/*)
            ▲
Layer 3: intelligence/*   (chỉ import pkg/*, core/*, data/*, intelligence/*)
         reliability/*    (chỉ import pkg/*, core/*, data/*, reliability/*)
         observability/*  (chỉ import pkg/*, core/*, observability/*)
            ▲
Layer 4: execution/*      (điều phối nghiệp vụ: pipeline, brief, approvals, dataguard, nl2sql, mcp, quota)
            ▲
Layer 5: internal/*       (config, store/pg/*, runtime, httpapi/*, cli, gates)
            ▲
Layer 6: cmd/eais         (thin composition root <= 5 file)

Tách độc lập ngoài Core Binary:
- plugins/*   (reconcile, discrepancy — vertical business plugins)
- apps/*      (console, eval-lab, dev-sso — ứng dụng/công cụ độc lập)
```

### 2.2. Bảng Quy Hoạch Từng Thư Mục (Cái Nào Ở Đâu, Tách Module Nào, Xóa Cái Nào)

#### A. Tầng `pkg/` — 11 Thư Viện Thuần (0 Phụ Thuộc Domain EAIS, Tái Sử Dụng Đa Dự Án)
| Thư mục mới | Nguồn chuyển sang | Trách nhiệm duy nhất (SRP) |
| :--- | :--- | :--- |
| `pkg/safenet/` | `platform/safenet/` | SSRF-safe HTTP transport, IP allowlist/guard, window counter interface (100% stdlib). |
| `pkg/keyvault/` | `platform/keyvault/` | AES-GCM envelope encryption + key rotation (100% stdlib). |
| `pkg/httpsec/` | `platform/httpsec/` | Security/CORS headers, sliding rate limiter, trusted proxy (gỡ `os.Getenv` khỏi `EnvRPM`). |
| `pkg/metrics/` | `observability/metrics/` | Tenant latency/outcome aggregator + Prometheus formatter (100% stdlib). |
| `pkg/guardrails/` | `reliability/guard/` + `reliability/rolemask/` | Two-Stage DLP, `rolemask` (0 regex), prompt injection/leak, reasoning strip, tool-output mask. |
| `pkg/sqlguard/` | `execution/sqlguard/{lexer,guard,column_guard,policy,row_scope,write_preview}.go` | **Tách riêng lõi bảo mật SQL tất định** (Lexer/AST read-only, column/alias mask, row_scope, parameterized write_preview). |
| `pkg/docparse/` | `data/ingestion/{docx_*,xlsx_*,pptx_*,pdf_reader,readers}.go` + `intelligence/rag/parse/{convert,csv_table,json_doc,pdf,layout*}.go` | **Gom toàn bộ bộ phân tích tài liệu** (PDF/DOCX/XLSX/PPTX/CSV/JSON/Layout) về 1 nơi duy nhất. |
| `pkg/jsonrepair/` | `execution/toolcalling/jsonrepair.go` | Sửa JSON từ LLM (phá vỡ phụ thuộc ngược `intelligence -> execution`). |
| `pkg/toolcalling/` | `execution/toolcalling/dispatcher.go` + `catalog/` | Parallel tool dispatcher + tool catalog schema. |
| `pkg/mdtable/` | `intelligence/rag/retrieve/table_calc.go` | Tính toán bảng Markdown (phá vỡ phụ thuộc `execution/mcp -> intelligence/rag/retrieve`). |
| `pkg/pgxkit/` | `platform/pgstore/{tenanttx,pgerr,readonly_pool,vector_backend}.go` | 4 primitive Postgres thuần (`FORCE RLS` TX, lỗi PG, pool RO + `EXPLAIN` guard, `pgvector` backend). |

#### B. Tầng `core/` — Lõi Domain Thuần (Thu Gọn Từ 17 Xuống 5 Package)
| Thư mục mới | Nguồn | Hành động |
| :--- | :--- | :--- |
| `core/contracts/` | `core/contracts/` | **GIỮ** (chuyển `why_text.go` sang `observability/traces` nếu chứa chuỗi hiển thị). |
| `core/decimal/` | `core/decimal/` | **GIỮ** (`*big.Rat` exact math). |
| `core/auth/` | `core/auth/` | **GIỮ** (chuyển HTTP JWKS transport sang `internal/runtime` hoặc tiêm `http.Client`). |
| `core/policy/` | `core/policy/` | **GIỮ** (tách `AgentType`/`SourceType`/`CheckAgentReadiness` sang core/contracts/agent.go). |
| `core/tenant/` | `core/tenant/{meta,overlay}` + types | **GIỮ** schema/overlay/diff/lint; **CHUYỂN** `LoadFS` & `Runtime` compiler sang `internal/runtime/packloader`. |

#### C. Tầng `data/`, `intelligence/`, `reliability/`, `observability/`
| Thư mục mới | Nguồn | Hành động |
| :--- | :--- | :--- |
| `data/normalization/` | `data/normalization/` + **`core/normalizer/`** | **GỘP** `Clock`/`FindMoney`/range từ `core/normalizer/` vào đây rồi **XÓA `core/normalizer/`**. |
| `data/entityresolution/` | `data/entityresolution/` | **GIỮ**. |
| `data/sourceoftruth/` | `data/sourceoftruth/` | **GIỮ**. |
| `data/ingestion/` | `data/ingestion/{ingest,conformer,dedup,classifier,sources,bridge,attachment_extractor}.go` | **GIỮ** chỉ phần ETL có cấu trúc (bỏ phụ thuộc `*tenant.Runtime`, dùng interface hẹp). Chuyển `jobs*.go` sang `internal/jobs/`. |
| `intelligence/intent/` | `intelligence/intent/` | **GIỮ**. |
| `intelligence/router/` | `intelligence/router/` | **GIỮ** + nâng cấp thành **Unified S4 Router** (Docs / DB / Hybrid / Clarify / Reject). |
| `intelligence/models/` | `intelligence/models/` (bản sạch) | **GIỮ** gateway cốt lõi; **XÓA** dead code (`chat_stream.go`, `decide.go`, `image_gen_harness.go`, `vision_rubric.go`, phần chết của `prompt_cache.go` & `vision_harness_pipeline.go`). |
| `intelligence/rag/` | `intelligence/rag/{,audit,chunk,retrieve}` (bản sạch) | **GIỮ** phần live; **XÓA** `chunk/bitemporal.go`, `parse/{multimodal,google_url}.go`, `retrieve/cache_epoch.go`, các hàm unwired trong `fusion_rrf.go` & `diversity_context.go`. |
| `reliability/{validation,grader}/` | `reliability/{validation,grader}/` | **GIỮ** (S9 numeric/table/subject/claim verifier & answer grader). |
| `observability/{traces,telemetry}/` | `observability/traces/` + **`core/telemetry/`** | **CHUYỂN** `core/telemetry/` về `observability/telemetry/`; giữ `traces/`. |

#### D. Tầng `execution/` — Điều Phối Luồng Nghiệp Vụ
| Thư mục mới | Nguồn | Hành động |
| :--- | :--- | :--- |
| `execution/pipeline/` | `core/pipeline/{,evidence,rewrite}` | **CHUYỂN** từ `core/` lên `execution/` và tách nhỏ God-Object `Ask` thành subpackage: `media/`, `claims/`, `knowledge/`, `explain/`. **XÓA** `pre_llm_guards.go` nhánh `isCustomerLeadHandoff` (sales-bot) và `ingress/` (0 caller). |
| `execution/brief/` | `core/brief/` + `core/proactive/` | **GỘP & CHUYỂN** từ `core/` lên `execution/brief/`. |
| `execution/approvals/` | `execution/approvals/` + `execution/confirmtoken/` | **HỢP NHẤT** 1-Eyes (`ConfirmToken` + `ConfirmAndExecute`) và 4-Eyes (`Approvals`) dưới 1 mái nhà governance. |
| `execution/nl2sql/` | Phần còn lại của `execution/sqlguard/` (13 file) | **TÁCH** NL2SQL, `schema_link`, `workflow`, `session`, `templates`, `pack_*`, `plan_cache`, `diagnostic` khỏi `pkg/sqlguard`. |
| `execution/dataguard/` | `execution/dataguard/{driver,registry,metadata_generic}.go` + `{postgres,mysql,mongodb}/` | **GIỮ**; **XÓA** `write_guard.go` (0 caller) và `harness_composer.go` (0 caller). |
| `execution/mcp/` | `execution/mcp/` | **GIỮ** (tiêm `pkg/mdtable` từ runtime, bỏ import `intelligence/rag/retrieve`). |
| `execution/quota/` | `execution/quota/meter.go` (chỉ types) | **GIỮ** `QuotaConfig`/`ConsumeDecision`; **XÓA** in-memory `Meter` (0 caller); chuyển `coalescer.go` sang `internal/httpapi/middleware/`. |

#### E. Tầng `internal/` — Hạ Tầng Ứng Dụng & HTTP Transport (Đập Tan God-Struct & God-Store)
| Thư mục mới | Nguồn | Hành động |
| :--- | :--- | :--- |
| `internal/config/` | 72 chỗ `os.Getenv` rải rác | **TẠO MỚI:** 1 struct `Config` duy nhất, `Load(getenv)` parse + validate **Fail-Fast** lúc boot (sai cú pháp/thiếu secret → `exit 1`). |
| `internal/store/pg/` | `platform/pgstore/` (50 file) + `platform/multidb/` | **CHIA THEO BOUNDED CONTEXT:** `pg/auth`, `pg/org`, `pg/rag`, `pg/sqlagent`, `pg/governance`, `pg/trace`, `pg/jobs`, `pg/multidb`. Mọi lỗi khởi tạo DB → **Fail-Fast** (0 silent memory fallback). |
| `internal/runtime/` | `internal/runtime/` + `core/tenant/pack.go` + `internal/httpapi/bootstrap.go` | Composition root + background worker cho `Embed` (không chặn boot!) + `ProjectDBExecutor` (vá check `pr.Scopes` & bỏ nuốt `qerr`). |
| `internal/httpapi/` | `internal/httpapi/` (54 file, 138 route) | **ĐẬP TAN GOD-STRUCT `server` (35 field):** tách thành `middleware/` (gồm `core/qa` chuyển sang), `httpx/`, và 8 domain router độc lập: `authapi`, `orgapi`, `askapi`, `ingestapi`, `configapi`, `obsapi` (kèm `/livez`, `/readyz`, internal Prometheus port `:9090`), `govapi`, `toolsapi`. |
| `internal/cli/` | `internal/cli/` | **GIỮ** (dùng `internal/config`, bỏ import `evals/`). |
| `internal/gates/` | `internal/gates/` | **NÂNG CẤP:** thêm `dag_gate_test.go` ép 1-Way Layer DAG, mở rộng `slop_gate_test.go` phủ cả `internal/`, đọc luật từ `.repo-gates.json`, thêm gate chặn `NewMemory*Store` trong `internal/httpapi` & `internal/runtime`. |

#### F. Tách Độc Lập Ngoài Core Binary (`plugins/`, `apps/`) & Xóa Hẳn
- **Tách sang `plugins/` (không mặc định biên dịch vào core gateway, bật qua build tag hoặc binary riêng):**
  - `plugins/reconcile/` ← `execution/reconcile/` + `handlers_reconcile*.go` + `pgreport_*.go`.
  - `plugins/discrepancy/` ← `execution/discrepancy/` + `pgticket_store.go`.
- **Tách sang `apps/`:**
  - `apps/console/` ← `ui/web/` (rút gọn 12 trang → **4 luồng lõi**: 1. Workspaces & Access, 2. Bot Studio + Ingest + Project Pack Wizard, 3. Query Playground + Evidence/Brief/Confirm Drawer, 4. Governance & Audit).
  - `apps/eval-lab/` ← `evals/{rag,redteam,baseline,mcnemar,testdata}` + `ui/inspector/report.html` + các script nghiên cứu/train trong `scripts/uat/{distill_*,harness_*,vision_*,model_swap_*,golden_synth*,dynamic_qa*,agentic_*}`. (Chỉ giữ `evals/oracle_invariants.*` + `oracle_contract_test.go` ở core CI).
  - `apps/dev-sso/` ← `tools/sso-portal/` (đánh dấu rõ chỉ cho dev/E2E).
- **Xóa hẳn (Dead / Duplicate / Conflict):**
  - `execution/workflow/` (0 caller), `core/planner/` (0 caller — khôi phục từ git history nếu sau này cần), `core/pipeline/ingress/` (0 caller), `core/normalizer/` (đã gộp vào `data/normalization`), 0003_workspaces_and_agents.sql (xung đột schema với `0001`), legacy golden JSON (tên domain rác), `ui/inspector/inspector.html` (thay bằng `TraceXRayDrawer`).

---

## Phần 3. Thiết Kế Lại Các Luồng Lõi (Flow Redesign)

### 3.1. Luồng Khởi Động & Fail-Fast Boot (`cmd/eais` → `internal/config` → `internal/runtime`)
1. `config.Load(os.Getenv)` kiểm tra toàn bộ env (kiểu dữ liệu, miền giá trị, độ dài secret ≥ 32 byte, không chấp nhận giá trị rác rơi về default). **Sai 1 biến → `exit 2` ngay.**
2. Mở Postgres pool (có `EAIS_PG_MAX_CONNS`, `EAIS_PG_MIN_CONNS`, `EAIS_PG_CONN_MAX_LIFETIME`) → khởi tạo toàn bộ PG stores (`approvals`, `audit_chain`, `jobs`, `confirmtoken`, `sqlagent`). **Lỗi bất kỳ store nào → `exit 1` ngay (0 fallback RAM).**
3. Khởi tạo DLP (`guard.NewDLPGuard`) & `rolemask`. **Lỗi → `exit 1`.**
4. Mở HTTP server chính (`:8080`) + Internal Ops server (`:9090` cho `/livez`, `/readyz`, `/metrics` Prometheus không cần auth tenant).
5. Khởi chạy **Background Embed Worker** (có retry/backoff & semaphore) để embed tenant pending — **KHÔNG chặn boot, KHÔNG đánh sập server nếu LLM provider 502**.
6. `Graceful Shutdown`: chờ tối thiểu `max(30s, EAIS_SHUTDOWN_GRACE_SECONDS)` cho request đang chạy kết thúc gọn.

### 3.2. Luồng Hỏi Đáp Thống Nhất S0 → S10 (`POST /v1/ask` & `/v1/ask/stream`)
1. **S0–S1 (Auth, Scope, DLP, Rate-Limit):**
   - Agent Key fail-closed; kiểm tra chặt `pr.Scopes` (`knowledge.read`, `sql.read`, `sql.write`, `documents.read`).
   - `EAIS_DISTRIBUTED_RATELIMIT`: đọc đúng `cfg.AskRPM`, không nuốt lỗi DB (log + fail-closed hoặc circuit-breaker tường minh).
2. **S2–S3 (Normalize, Brief, Resolve):**
   - Dùng duy nhất `data/normalization` (đã gộp `core/normalizer`); `WorkingBrief` (tùy chọn) ghi `last_result_refs` từ cả RAG lẫn SQL.
3. **S4 (Unified Router — Xóa bỏ fallback chắp vá):**
   - Định tuyến tường minh sang 1 trong 5 nhánh: `RouteRAG`, `RouteSQL` (Template-First → `PlanSQLWorkflow`), `RouteHybrid` (DB + Docs fusion), `RouteTool`, `RouteClarify`/`RouteReject`.
   - **Mọi nhánh** (bao gồm `RouteSQL` và `RouteHybrid`) **bắt buộc đi qua S9 Validation + `finalizeOutcome` + Audit Chain**. Không còn đường tắt trả raw SQL ra chat.
4. **S8–S9 (LLM Gateway & Guardrails):**
   - `AnswerFallback`: lỗi `FaultCode` / `401` / `402` / `403` → **trả lỗi `502`/`503` ngay** để ops biết; chỉ fallback `Extractive` khi (a) chứa secret không được gửi ra ngoài, (b) provider lỗi tạm thời `429`/`5xx`/timeout, hoặc (c) S9 phát hiện bản nháp lệch số học `*big.Rat`.

### 3.3. Luồng Hành Động Có Kiểm Soát (Unified Action Gate)
- **Hành động 1-Eyes (user tự xác nhận):** Handler bọc trực tiếp `approvals.ConfirmAndExecute(ctx, token, binding, execFn)` — không thể gọi side-effect nếu chưa tiêu thụ token nguyên tử trên PG.
- **Hành động 4-Eyes (cần người thứ 2 duyệt — `sql.write:`, tool rủi ro cao):**
  - `write_preview.go` ép parameterized `$1, $2` (cấm `strings.ReplaceAll`), AST check `;`, ép `UPDATE ... WHERE` + `allowed_tables` + `RowScopeFilters`, kiểm `rolsuper=false` trên write connection.
  - `approvalsDecide` hỗ trợ cả `dsn_env` lẫn **Vault Encrypted DB Connection** khi thực thi `sql.write:`, luôn ghi SHA-256 Audit Chain.

---

## Phần 4. Autonomous Master Workflow Plan (Chạy Ngầm 8 Wave Trong 1 Ngày)

> **Quy tắc chạy ngầm (An toàn & Không đụng nhau):**
> - Tạo nhánh làm việc riêng: `git checkout -b refactor/eais-v2-prod-architecture` (tuyệt đối không commit/push thẳng `main`).
> - Mỗi Wave kết thúc bằng **Cổng Kiểm Nhị Phân (Binary Gate)** + `git commit` checkpoint. Nếu Gate ĐỎ → dừng sửa hết lỗi mới qua Wave sau.
> - Các tác vụ đánh dấu `[PAR-A]`, `[PAR-B]`, `[PAR-C]` có **tập file hoàn toàn rời nhau** → chạy song song bằng subagent/worktree (tối đa 3 worker cùng lúc theo luật tài nguyên box).

---

### WAVE 0 — Chốt Baseline, Dọn Rác & Siết Cổng Kiến Trúc (Ước lượng: 30 phút)
- **Mục tiêu:** Đảm bảo baseline xanh, xóa dead code không có caller, và dựng cổng `dag_gate_test.go` làm lan can cho mọi Wave sau.
- **Tác vụ:**
  1. `[SEQ]` Tạo nhánh `refactor/eais-v2-prod-architecture`; chạy `go test -count=1 ./...` xác nhận baseline xanh 100%.
  2. `[PAR-A]` Xóa dead code 0 caller:
     - Xóa `execution/workflow/`, `core/planner/`, `core/pipeline/ingress/`.
     - Xóa `execution/dataguard/{write_guard.go,harness_composer.go}`, `intelligence/models/{chat_stream.go,decide.go,image_gen_harness.go,vision_rubric.go}`, bitemporal.go, `intelligence/rag/parse/{multimodal.go,google_url.go}`, cache_epoch.go, legacy golden JSON.
     - Xóa nhánh sales-bot `isCustomerLeadHandoff` trong `core/pipeline/pre_llm_guards.go`.
     - Dọn hàm unwired trong `intelligence/models/{prompt_cache.go,vision_harness_pipeline.go}` và `intelligence/rag/retrieve/{fusion_rrf.go,diversity_context.go}`.
  3. `[PAR-B]` Sửa lỗi `scripts/uat/harness_library.py audit` (xử lý `qa_memory.jsonl` gitignored) và xóa 0003_workspaces_and_agents.sql (sau khi đối chiếu 100% cột/index đã có trong `0001_schema.sql`).
- **Cổng kiểm (Binary Gate 0):**
  ```bash
  go vet ./... && go test -count=1 ./... && bash scripts/ci/verify.sh --fast
  ```
- **Checkpoint:** `git commit -m "chore(wave0): dọn dead code 0-caller và xung đột migration 0003"`

---

### WAVE 1 — Tập Trung Cấu Hình (`internal/config`) & Gỡ Toàn Bộ 11 Fallback Fail-Open (Ước lượng: 60 phút)
- **Mục tiêu:** Đóng 100% lỗ hổng Fail-Open và thay 72 chỗ `os.Getenv` bằng 1 gói `internal/config` Fail-Fast.
- **Tác vụ:**
  1. `[SEQ]` Tạo `internal/config/` (`config.go`, `parse.go`, `validate.go`, `config_test.go`) gom toàn bộ `EAIS_*` env vars, kiểm tra cú pháp & miền giá trị nghiêm ngặt (**sai là trả error, chỉ dùng default khi rỗng**). Cập nhật `.env.example` khớp 100% (xóa trùng `EAIS_VISION_*`, thêm 5 biến mới).
  2. `[PAR-A]` Gỡ silent memory fallbacks (Nhóm 1 #1–#4, #9–#10):
     - `internal/httpapi/bootstrap.go`: `NewPGApprovalStore`, `NewPGAuditChainStore`, `NewPGJobStore`, `OpenFailureRecorderFromEnv` lỗi → trả `error` lên `Serve` để `exit 1`.
     - `internal/httpapi/handlers_confirm.go`: nếu `EAIS_CONFIRM_TOKEN_SECRET != ""` mà secret yếu hoặc thiếu PG store → trả `error` lúc boot.
     - `internal/httpapi/sql_persistence.go`: phân biệt `found == false` vs `err != nil`; có `err` từ PG → trả lỗi, không đọc fallback RAM.
     - `internal/httpapi/handlers_tool_exec.go`: bỏ `defaultToolDLP, _`; tiêm DLP đã khởi tạo Fail-Fast.
  3. `[PAR-B]` Vá Fail-Open runtime & boot crash (Nhóm 1 #5–#6 + P0 Boot):
     - `internal/httpapi/middleware.go:327`: đọc `cfg.AskRPM` (bỏ hardcode `120`), xử lý `err != nil` từ `IncrementWindow` tường minh (log + fail-closed theo config, không nuốt lỗi).
     - `internal/runtime/model_wiring.go:168`: tách `FaultCode` / `401` / `402` / `403` trả lỗi `502`/`503` (không che bằng `Extractive` `200 OK`).
     - `internal/httpapi/serve.go`: chuyển `ta.Embed()` sang background worker có retry/backoff; thêm internal ops server (`:9090` cho `/livez`, `/readyz`, `/metrics` Prometheus); nâng `Shutdown` grace period khớp `EAIS_SHUTDOWN_GRACE_SECONDS`; thêm env tuning PG pool (`MaxConns`, `MinConns`, `MaxConnLifetime`).
- **Cổng kiểm (Binary Gate 1):**
  ```bash
  go vet ./... && go test -count=1 ./internal/config/... ./internal/httpapi/... ./internal/runtime/...
  ```
- **Checkpoint:** `git commit -m "fix(wave1): tập trung internal/config Fail-Fast và gỡ 11 fallback Fail-Open"`

---

### WAVE 2 — Trích Xuất 11 Thư Viện Thuần Ra `pkg/` (Layer 0) (Ước lượng: 60 phút)
- **Mục tiêu:** Đưa toàn bộ thư viện 0-domain-dep ra `pkg/`, đập tan god-package `execution/sqlguard` và phá vỡ phụ thuộc chéo tầng.
- **Tác vụ (chạy tuần tự nhẹ hoặc 3 nhánh song song theo cụm độc lập):**
  1. `[PAR-A]` Di chuyển các package đã thuần 100% stdlib:
     - `platform/safenet` → `pkg/safenet`
     - `platform/keyvault` → `pkg/keyvault`
     - `platform/httpsec` → `pkg/httpsec` (gỡ `os.Getenv` khỏi `EnvRPM`)
     - `observability/metrics` → `pkg/metrics`
     - `reliability/guard` + `reliability/rolemask` → `pkg/guardrails` + `pkg/guardrails/rolemask`
  2. `[PAR-B]` Tách lõi bảo mật SQL & tiện ích chung:
     - Tách `execution/sqlguard/{lexer,guard,column_guard,policy,row_scope,write_preview}.go` → `pkg/sqlguard`.
     - Chuyển 13 file còn lại của `execution/sqlguard/` → `execution/nl2sql/`.
     - Chuyển `execution/toolcalling/jsonrepair.go` → `pkg/jsonrepair`; `dispatcher.go` + `catalog/` → `pkg/toolcalling`.
     - Chuyển `intelligence/rag/retrieve/table_calc.go` → `pkg/mdtable`.
  3. `[PAR-C]` Gom bộ parse tài liệu & PG primitives:
     - Gom `data/ingestion/{docx_*,xlsx_*,pptx_*,pdf_reader,readers}.go` + `intelligence/rag/parse/*` → `pkg/docparse` (kèm sửa `ParseDOCXFile` streaming `zip.OpenReader` & giới hạn đọc file từ audit findings).
     - Tách `platform/pgstore/{tenanttx,pgerr,readonly_pool,vector_backend}.go` → `pkg/pgxkit`.
- **Cổng kiểm (Binary Gate 2):**
  ```bash
  # Xác minh pkg/* KHÔNG import bất kỳ package nội bộ nào ngoài pkg/*
  go list -f '{{.ImportPath}} -> {{.Imports}}' ./pkg/... | grep -E 'eais/(core|data|intelligence|reliability|observability|execution|internal|platform)' && exit 1 || true
  go vet ./... && go test -count=1 ./...
  ```
- **Checkpoint:** `git commit -m "refactor(wave2): trích xuất 11 thư viện thuần ra pkg/ và tách pkg/sqlguard khỏi execution/nl2sql"`

---

### WAVE 3 — Làm Sạch `core/`, `data/`, `observability/`, `execution/` (Layer 1–4) (Ước lượng: 60 phút)
- **Mục tiêu:** Khôi phục hoàn toàn 1-Way DAG cho `core/` (0 phụ thuộc tầng trên).
- **Tác vụ:**
  1. `[PAR-A]` Làm sạch `core/` & `data/`:
     - Gộp `core/normalizer/` vào `data/normalization/`, xóa `core/normalizer/`.
     - Chuyển `core/telemetry/` → `observability/telemetry/`.
     - Chuyển `core/qa/` → internal/httpapi/middleware/qa.go.
     - Tách `AgentType`/`SourceType`/`CheckAgentReadiness` từ `core/policy/capabilities.go` sang core/contracts/agent.go; xóa alias thừa `type Meta = meta.Meta` trong `core/tenant/pack.go`.
     - Tách `core/tenant/pack.go` (`LoadFS`/`Runtime` compiler) sang `internal/runtime/packloader/`.
  2. `[PAR-B]` Đưa điều phối lên đúng tầng `execution/`:
     - Chuyển `core/pipeline/{,evidence,rewrite}` → `execution/pipeline/` và tách nhỏ thành `media/`, `claims/`, `knowledge/`, `explain/`.
     - Gộp `core/brief/` + `core/proactive/` → `execution/brief/`.
     - Gộp `execution/confirmtoken/` vào `execution/approvals/` (1 mái nhà 1-Eyes & 4-Eyes).
     - Tách `execution/quota/coalescer.go` → internal/httpapi/middleware/coalescer.go; xóa in-memory `Meter` không dùng.
     - Tiêm `pkg/mdtable` vào `execution/mcp` (bỏ import `intelligence/rag/retrieve`).
  3. `[PAR-C]` Đóng băng/tách vertical plugins ra `plugins/`:
     - Chuyển `execution/reconcile/` → `plugins/reconcile/`.
     - Chuyển `execution/discrepancy/` → `plugins/discrepancy/`.
- **Cổng kiểm (Binary Gate 3):**
  ```bash
  # Xác minh core/* KHÔNG import tầng trên
  go list -f '{{.ImportPath}} -> {{.Imports}}' ./core/... | grep -E 'eais/(data|intelligence|reliability|observability|execution|internal|platform)' && exit 1 || true
  go vet ./... && go test -count=1 ./...
  ```
- **Checkpoint:** `git commit -m "refactor(wave3): làm sạch core/ 1-way DAG, chuyển pipeline/brief lên execution/ và tách plugins/"`

---

### WAVE 4 — Đập Tan God-Store (`internal/store/pg/`) & God-Struct (`internal/httpapi/`) (Ước lượng: 75 phút)
- **Mục tiêu:** Chia nhỏ `platform/pgstore` (50 file) theo bounded context và tách `internal/httpapi.server` (35 field, 138 route) thành 8 domain router gọn sạch.
- **Tác vụ:**
  1. `[PAR-A]` Chia `platform/pgstore/` + `platform/multidb/` → `internal/store/pg/{auth,org,rag,sqlagent,governance,trace,jobs,multidb}` + tách `data/ingestion/jobs*.go` sang `internal/jobs/`.
     - Chuyển state còn nằm trong RAM/local disk (`blockMonitor`, `roomContext`, `revokedBefore`, `tenantIngestMu` dùng PG advisory lock) về Postgres để chạy HA đa pod.
     - Hợp nhất `SaveSQLPack` + `UpsertSQLTemplates` trong 1 PG transaction nguyên tử (audit finding P0).
  2. `[PAR-B]` Tách `internal/httpapi/`:
     - Tạo `internal/httpapi/middleware/` (auth, rate-limit, host-guard, logging, recovery, qa, coalescer) & `internal/httpapi/httpx/`.
     - Tách 8 sub-router nhận interface hẹp (bỏ toàn bộ 25 chỗ import trực tiếp `pgstore` trong `httpapi`): `authapi`, `orgapi`, `askapi`, `ingestapi`, `configapi`, `obsapi`, `govapi`, `toolsapi`.
     - Chuyển toàn bộ logic lắp ráp store từ `bootstrap.go` về `internal/runtime/`.
     - Loại bỏ hardcoded SQL token pricing (`"0.15"`, `"0.60"`) trong `handlers_natural_language_sql.go` (đọc từ pricing config/table).
- **Cổng kiểm (Binary Gate 4):**
  ```bash
  # Xác minh internal/httpapi KHÔNG import trực tiếp internal/store/pg
  go list -f '{{.ImportPath}} -> {{.Imports}}' ./internal/httpapi/... | grep 'internal/store/pg' && exit 1 || true
  go vet ./... && go test -count=1 ./...
  ```
- **Checkpoint:** `git commit -m "refactor(wave4): tách pgstore theo bounded context và đập tan god-struct httpapi.server"`

---

### WAVE 5 — Vá Triệt Để Luồng Lõi & Bảo Mật P0 (Từ `next_gen_plan` & `audit_findings`) (Ước lượng: 60 phút)
- **Mục tiêu:** Đóng toàn bộ lỗ hổng quyền Agent Key, viết lại Unified S4 Router, và khép kín Controlled Write + `ConfirmAndExecute`.
- **Tác vụ:**
  1. `[PAR-A]` **Khóa chặt phân quyền Agent Key (`pr.Scopes`) trên mọi cửa vào:**
     - `ingestapi` (`documentsList`, `documentInspect`): ép `requireDelegatedScope("documents.read", "knowledge.read")`; thống nhất quyền `uploadDocument`.
     - `toolsapi` (`toolSQLPlan`, `toolSQLValidate`, `toolSQLTemplatesRun`, `toolSQLWritePreview`): ép `sql.read`/`metrics.read` và `sql.write`/`sql.update` (trả `403` nếu thiếu).
     - `internal/runtime/project_db_executor.go`: ép check `pr.Scopes`, **không nuốt `qerr`**, không lộ raw `SQL:` ra chat; bọc `IntrospectSchemaFromEnv` bằng `singleflight` + TTL 5 phút.
  2. `[PAR-B]` **Viết lại Unified S4 Router (`Docs + DB + Hybrid`):**
     - Xóa `applyDocsOnlyFallback` và nhánh đẩy `StructuredQuery` làm fallback của `RouteReject`.
     - Đưa `RouteSQL` (Template-First → `PlanSQLWorkflow`) và `RouteHybrid` (DB + Docs fusion) thành nhánh chính thức ở S4.
     - Mọi kết quả từ `RouteSQL`/`RouteHybrid` bắt buộc đi qua S9 Validation + `finalizeOutcome` + Audit Chain + cập nhật `WorkingBrief.last_result_refs`.
  3. `[PAR-C]` **Khép kín Action Gate (1-Eyes `ConfirmAndExecute` + 4-Eyes `sql.write:`):**
     - Nối `approvals.ConfirmAndExecute` vào handler hành động cam kết 1-Eyes (bỏ endpoint `/v1/confirm/redeem` trơ không làm gì).
     - `pkg/sqlguard/write_preview.go`: chuyển sang parameterized `$1, $2` (cấm `strings.ReplaceAll`), AST check `;`, ép `UPDATE ... WHERE` + `allowed_tables` + `RowScopeFilters`, kiểm `rolsuper=false` trên write connection.
     - `govapi` (`approvalsDecide`): hỗ trợ cả `dsn_env` lẫn **Vault Encrypted DB Connection** khi chạy `sql.write:`.
- **Cổng kiểm (Binary Gate 5):**
  ```bash
  go vet ./... && go test -count=1 ./execution/... ./intelligence/router/... ./pkg/sqlguard/... ./internal/httpapi/... ./internal/runtime/...
  ```
- **Checkpoint:** `git commit -m "fix(wave5): thống nhất S4 Router Docs+DB, khóa Agent Key scopes và khép kín Action Gate"`

---

### WAVE 6 — Tách `apps/` (Console, Eval-Lab, Dev-SSO), Gộp DB Schema & Hạ Tầng Deploy (Ước lượng: 60 phút)
- **Mục tiêu:** Tách hoàn toàn ứng dụng phụ khỏi Core binary, dọn sạch DB schema & đóng gói Prod chạy được 1 lệnh.
- **Tác vụ:**
  1. `[PAR-A]` **Tách `apps/eval-lab/` & `apps/dev-sso/`:**
     - Chuyển `evals/{rag,redteam,baseline,mcnemar,testdata}` + `ui/inspector/report.html` + các script offline harness trong `scripts/uat/` sang `apps/eval-lab/` (riêng `go.mod` hoặc build profile tách biệt). Chỉ giữ `evals/oracle_invariants.*` + `oracle_contract_test.go` cho CI.
     - Gỡ import `evals/` khỏi `internal/httpapi` và `internal/cli` (hoặc đưa sau build tag `evallab`).
     - Chuyển `tools/sso-portal/` → `apps/dev-sso/`.
  2. `[PAR-B]` **Chuyển & rút gọn UI Console (`ui/web/` → `apps/console/`):**
     - Di chuyển `ui/web/` → `apps/console/`, cập nhật `scripts/ci/fe_gate.sh`.
     - Rút gọn điều hướng chính thành **4 màn hình cốt lõi** (`Workspaces & Access`, `Bot Studio + Ingest + Project Pack`, `Query + Evidence/Brief/Confirm`, `Governance & Audit`), ẩn/gắn cờ các thẻ Lab nội bộ (`ReleaseGate`, `BaselineCompare`, `InspectorLab`, `AnswerEvalLab`).
  3. `[PAR-C]` **Chuẩn hóa DB & Deploy Prod:**
     - Dọn bảng trùng/legacy trong `db/migrations/0001_schema.sql` (chỉ giữ 1 bảng audit, 1 bảng vector `pgvector`, đổi tên constraint tiếng Việt `*_tenant_khong_rong` sang tiếng Anh), đồng bộ `db/seeds/001_seed.sql` và `0002_seed_init.sql`.
     - Cập nhật `deploy/docker-compose.prod.yml` (pin digest `pgvector/pgvector:pg17`, thêm service `console` + Reverse Proxy/TLS, gỡ biến cũ `EAIS_PACK`/`EAIS_DATA`, gộp `docling` qua `profiles: ["docling"]`); cập nhật `deploy/docker-compose.yml` dùng chung `pgvector/pgvector:pg17`.
- **Cổng kiểm (Binary Gate 6):**
  ```bash
  go vet ./... && go test -count=1 ./... && bash scripts/ci/fe_gate.sh
  ```
- **Checkpoint:** `git commit -m "refactor(wave6): tách apps/{console,eval-lab,dev-sso}, chuẩn hóa DB schema và deploy prod"`

---

### WAVE 7 — Khóa Cổng Kiến Trúc (`internal/gates`) & Nghiệm Thu Toàn Hệ Thống (Ước lượng: 45 phút)
- **Mục tiêu:** Đảm bảo không ai (kể cả AI agent sau này) có thể phá vỡ lại kiến trúc v2, và chạy nghiệm thu toàn diện.
- **Tác vụ:**
  1. `[SEQ]` Nâng cấp `internal/gates/`:
     - Thêm `dag_gate_test.go`: khóa cứng 1-Way Dependency Matrix (Layer 0 → Layer 6).
     - Thêm `failfast_gate_test.go`: cấm `NewMemory*Store` và `os.Getenv` ngoài `internal/config/` & `*_test.go`.
     - Mở rộng `slop_gate_test.go` phủ cả `internal/`, dọn ~30 tên test tiếng Việt còn sót và đồng bộ `.repo-gates.json` làm nguồn duy nhất.
  2. `[SEQ]` Cập nhật `README.md` và `docs/repo_structure_blueprint.md` phản ánh đúng kiến trúc v2.
  3. `[SEQ]` Chạy bộ nghiệm thu đầy đủ:
     - Backend: `go vet ./... && go test -count=1 ./...` (+ `-race` nếu có `gcc`).
     - Architecture & CI Gates: `bash scripts/ci/verify.sh` + `bash scripts/ci/fe_gate.sh`.
     - Frontend (trên môi trường có mạng): `cd apps/console && bun install --frozen-lockfile && bun run typecheck && bun run build`.
     - Audit: `python3 scripts/uat/harness_library.py audit` (`ok: true`).
     - Smoke E2E trên `deploy/docker-compose.prod.yml`: Boot → `/livez` + `/readyz` + `:9090/metrics` → Login → Upload PDF → `/v1/ask` (Docs + DB + Hybrid) → `ConfirmAndExecute` + 4-Eyes `sql.write:` → `GET /v1/trace/{id}`.
- **Checkpoint:** `git commit -m "chore(wave7): khóa cổng DAG/Fail-Fast và hoàn tất nghiệm thu EAIS v2"`

---

## Phần 5. Tiêu Chí "Hoàn Thành (Definition of Done)" Cho Toàn Bộ Đợt Viết Lại

1. **0 vi phạm tầng:** `dag_gate_test.go` xanh 100% — `pkg/*` có 0 internal import, `core/*` có 0 import tầng trên, `internal/httpapi` có 0 import `internal/store/pg`.
2. **0 fallback Fail-Open:** Mọi lỗi cấu hình/DB/secret đều Fail-Fast lúc boot hoặc trả `502`/`503` tường minh; `failfast_gate_test.go` xanh 100%.
3. **0 lỗ hổng Scope/Write P0:** Agent Key bị chặn chặt ở mọi route Docs & SQL; `sql.write:` chạy được cả `dsn_env` lẫn Vault DB qua 4-Eyes với parameterized `$1, $2`.
4. **Sẵn sàng HA đa pod:** Không chặn boot vì `Embed`, có `/livez`, `/readyz`, `:9090/metrics`, không còn state quan trọng nằm chết trong RAM/local file.
5. **100% cổng kiểm xanh:** `go vet ./...`, `go test -count=1 ./...`, `scripts/ci/verify.sh`, `scripts/ci/fe_gate.sh`, và `apps/console` build sạch.
