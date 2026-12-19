# EAIS — Repo Structure Blueprint & Single Source of Truth

> Bản đồ kiến trúc & luồng vận hành duy nhất của `eais` (đối chiếu 100% với mã nguồn thực tế).
> **Triết lý thiết kế:** Tách bạch tuyệt đối **Luồng Sản Phẩm** (Phần 1–2) khỏi **Engineering Harness** (Phần 4); nén thành **Materialized Memory** mật độ thông tin cao để người và AI định vị ngay trong vài giây.

---

## Phần 1 — 7 Luồng Sản Phẩm End-to-End (Góc Nhìn Người Dùng & Hệ Thống)

| Phase / Luồng Sản Phẩm | Ai dùng & Kết quả nhận được | Package Cốt Lõi | UI Console (`ui/web/src/pages/`) | Lệnh Verify 1 Dòng |
| :--- | :--- | :--- | :--- | :--- |
| **Phase 1 — Danh tính, SSO & Phân quyền (RBAC)** | Nhân viên đăng nhập qua SSO PKCE (`tools/sso-portal`, chọn tài khoản theo tenant) hoặc ủy quyền (`delegation`); hệ thống xác thực `Principal`, nạp quyền theo tenant (`Default-Deny O(1)`), thu hồi phiên trên PG (`Force Logout`) và khóa `s.fullAccess(pr)` trên 100% route ghi/quản trị. | `core/{contracts,auth,policy,decimal}`, `core/tenant/{,meta,overlay}`, `tools/sso-portal/`, `data/normalization/` | `LoginPage.tsx`, `AuthCallbackPage.tsx`, `AccessPage.tsx` (`/access`) | `go test -count=1 ./core/auth ./core/contracts ./core/policy ./core/decimal ./core/tenant/... ./tools/sso-portal ./data/normalization` |
| **Phase 2 — Nạp Tri Thức BiTemporal & Nguồn Sự Thật** | Quản trị viên tải lên PDF, DOCX, XLSX, PPTX, CSV, JSON, Markdown hoặc URL (`valid_from`/`valid_to`); hệ thống tách lỗi (`quarantine`), tự chèn frontmatter BiTemporal hợp lệ, định danh thực thể, soi kiểm định từng chunk (`?doc=`) và lưu bảng sự thật chính xác (`*big.Rat`). | `data/{ingestion,entityresolution,sourceoftruth}`, `intelligence/rag/parse/` | `IngestPage.tsx` (`/ingest?doc=`) | `go test -count=1 ./data/... ./intelligence/rag/parse` |
| **Phase 3 — Hỏi Đáp Đa Phương Thức & Phễu Quyết Định (S0–S5)** | Người dùng gửi văn bản/ảnh/tệp/âm thanh qua `POST /v1/ask` (hoặc SSE streaming); kiểm soát **Quyền Bot 2 Đầu (`BotCapabilities`)**, chạy Node Vision/OCR + File/Audio Pre-Processor + chặn `VISUAL_PROMPT_INJECTION`, định tuyến tất định 8 tuyến (gồm `RouteTool`), lưu ngữ cảnh phòng & Deep-Link (`?tenant=&room=&trace=`). | `core/pipeline/{,rewrite,evidence}`, `intelligence/{intent,router}`, `platform/pgstore/history_store.go` | `QueryPage.tsx` (`/query` — Admin Bot Playground) | `go test -count=1 ./core/pipeline/... ./intelligence/intent ./intelligence/router` |
| **Phase 4 — Truy Hồi Lai BiTemporal (Hybrid RAG) & Cổng LLM BYOK** | Chạy chuỗi 1 chiều `parse → chunk → retrieve → audit ← rag` (BM25 + Vector `pgvector` + RRF + Rerank + MMR + CRAG + BiTemporal lọc bản hết hạn), gọi LLM vendor-agnostic với khóa BYOK AES-256-GCM giải mã runtime (`v1/v2` KEK). | `intelligence/rag/{,parse,chunk,retrieve,audit}`, `intelligence/models/`, `platform/keyvault/` | `EvidencePage.tsx` (`/evidence`) | `go test -count=1 ./intelligence/rag/... ./intelligence/models ./platform/keyvault` |
| **Phase 5 — Kiểm Định S9, Vết Kiểm Toán, Compliance & Eval** | Mọi câu trả lời đi qua cổng S9 (*Exact Fidelity*, DLP, chống rò prompt), ghi chuỗi kiểm toán SHA-256 (`VALID CHAIN`), Block Monitor, xuất 1-click **Gói ISO/NĐ13** (`bundle_sha256`), bảng giá model động (`eais_model_pricing`) và Analytics chi phí VND. | `reliability/validation/`, `observability/traces/`, `evals/{,baseline,mcnemar,rag,redteam}` | `EvidencePage.tsx`, `AnalyticsPage.tsx` (`/analytics`), `GovernancePage.tsx` (`/governance?tab=audit&metrics`) | `go test -count=1 ./reliability/... ./observability/... ./evals/...` |
| **Phase 6 — Hành Động Có Kiểm Soát, HITL 4 Mắt, Đối Soát & MCP** | Lập phiếu lệch số C0–C7 (`execution/discrepancy`), đối soát `*big.Rat` (`execution/reconcile`), SQLGuard 4 lớp, Multi-DB DataGuard, MCP JSON-RPC `/v1/mcp`, Tool Catalog sandboxed (`execution/toolcalling/catalog`) qua `safenet` SSRF Guard (`dry_run: true/false`), duyệt 4 mắt HITL (`/v1/approvals`), và chuẩn hóa ingress (`core/pipeline/ingress`). | `execution/{approvals,dataguard,discrepancy,mcp,quota,reconcile,sqlguard,toolcalling,workflow}`, `core/pipeline/ingress/`, `internal/runtime/tool_executor.go` | `OperationsPage.tsx` (`/operations`), `GovernancePage.tsx` (`/governance?tab=approvals`) | `go test -count=1 ./execution/... ./core/pipeline/ingress` |
| **Phase 7 — Hạ Tầng Đa Tenant, Multi-Replica & PostgreSQL FORCE RLS** | 100% DB-First trên PostgreSQL 17 `FORCE RLS` (41 bảng `eais_*`: 38 bảng tenant-scoped `FORCE RLS` + 3 bảng toàn cục `eais_model_pricing`, `eais_rate_limits`, `eais_tool_templates` trong `db/migrations/0001_schema.sql` + `db/seeds/001_seed.sql`), đồng bộ đa pod qua `PG LISTEN/NOTIFY`, rate limit phân tán (`eais_rate_limits`), bảo vệ HTTP/SSRF (`httpsec`, `safenet`). | `platform/{pgstore,httpsec,safenet,multidb}`, `db/{migrations,seeds}`, `cmd/eais`, `internal/{cli,httpapi,runtime}` | `GovernancePage.tsx` (`/governance?tab=config`) | `go test -count=1 ./platform/... ./internal/... ./cmd/...` |

---

## Phần 2 — Sơ Đồ Luồng Chạy Request End-to-End (DAG 1 Chiều + Multi-Stage Funnel)

```text
  [Console UI (ui/web/) / SSO Portal (:4174) / HTTP Client / Chat Channel]
                                │
                                ▼
  cmd/eais/                         (Thin Composition Root — ≤11 dòng, 0 business logic)
          │
          ▼
  internal/cli/ ──▶ internal/httpapi/ ──▶ internal/runtime/     (DAG 1 chiều, 0 import ngược)
                                                  │
   ┌──────────────────────────────────────────────┴──────────────────────────────────────────────┐
   │  MULTI-STAGE FUNNEL (S0 → S10 — Rẻ trước, Đắt sau; Reduce Cardinality Early)                │
   │                                                                                             │
   │  Tầng 1 (ns–ms / 0đ): core/auth (JWT + Revocations) → core/policy (RBAC O(1))               │
   │                       → BotCapabilities 2 đầu → Multimodal Pre-Processor (Vision/File/Audio)│
   │                       → data/normalization → intelligence/{intent,router} → sourceoftruth   │
   │  Tầng 2 (ms / rẻ):    intelligence/rag (BiTemporal + BM25 + pgvector + RRF + CRAG)          │
   │  Tầng 3 (s / đắt):    intelligence/models (BYOK LLM) hoặc RouteTool / execution/discrepancy │
   │  Chốt cuối (Bắt buộc): reliability/validation (S9 Fidelity/DLP) → observability/traces (SHA)│
   └─────────────────────────────────────────────────────────────────────────────────────────────┘
                                │
                                ▼
  platform/{pgstore,httpsec,keyvault,safenet} + db/{migrations/0001_schema.sql, seeds/001_seed.sql}
  (PostgreSQL 17 FORCE RLS + PG LISTEN/NOTIFY Multi-Replica + Distributed Rate Limits)
```

**Bất biến phụ thuộc đã khóa cứng bằng AST gate:**
- `cmd/eais`: Thin Composition Root, **0 `pgx`**.
- `execution/`: Pure ports (`discrepancy.Store`, `reconcile.Backend`), **0 `pgx`** (concrete adapters nằm 100% ở `platform/pgstore/`).
- `core/{contracts,decimal,policy}`, `intelligence/{router,rag}`, `data/sourceoftruth`: Pure domain, **0 concrete infra imports** (DIP).
- `core/` · `data/` · `intelligence/` · `reliability/` · `execution/`: **1 luồng production duy nhất** (0 `os.Getenv`, 0 rẽ nhánh `"dev"`/`"prod"`).

---

## Phần 3 — Kiểm Kê Package Thực Tế Khớp 100% Đĩa Thật

> **Tổng toàn repo (đo trên đĩa):** `0` file Go prod `> 350` dòng · `1` SQL schema (`db/migrations/0001_schema.sql` — 41 bảng `eais_*`: 38 `FORCE RLS` + 3 toàn cục) · `1` SQL seed (`db/seeds/001_seed.sql`) · `0` vi phạm AST qua `gatecheck`.

| Tầng / Package | Prod / Test | Max Lines | Trách Nhiệm Duy Nhất (Single Responsibility) | Core Codeowner |
| :--- | :---: | :---: | :--- | :---: |
| `cmd/eais` | 2 / 0 | 11 | Entrypoint siêu mỏng, ủy quyền thẳng vào `internal/cli` | No |
| `tools/sso-portal` | 3 / 1 | 257 | Cổng SSO PKCE cục bộ có account picker theo tenant (`SSO_USERS_FILE` / quick-login) | No |
| `internal/cli` | 7 / 2 | 291 | Điều phối lệnh CLI (`serve`, `ingest`, `sync-pack`, `migrate`, `trace`, `eval-report`, `verify-release`) | No |
| `internal/httpapi` | 35 / 47 | 344 | Thuần HTTP transport: Single Route Table (`routes.go`), RBAC `fullAccess`, SSE, upload BiTemporal, approvals, compliance export, pricing, workflows | No |
| `internal/runtime` | 11 / 8 | 330 | Container `App`, DI wiring PG/model/RAG, BYOK runtime decrypt (`byok.go`), `CatalogToolExecutor` (`RouteTool`), `DriverRegistry`, `pg_open` | No |
| `core/pipeline/ingress` | 3 / 1 | 95 | Primitives đầu vào kênh chat: `BurstBuffer`, `MessageDeduper`, `FormatSpeakerMessage` / `DefuseFakeSpeakerLabel` (0 regex) | No |
| `internal/gates` | 0 / 5 | — | Cổng kiến trúc, định danh EAIS, vendor-free, slop & cấu trúc dự án | **YES** |
| `core/contracts` | 10 / 7 | 234 | Hợp đồng DTO, typed enums (`ExecutionMode`, `RouteKind`, `Outcome`), `BotCapabilities`, `Attachment`, `Principal`, `Fault` | **YES** |
| `core/auth` | 6 / 2 | 281 | Xác thực JWT/JWKS (`singleflight`, OIDC multi-`aud`, `X-Tenant-Hint`, revocation), delegation | **YES** |
| `core/policy` | 1 / 3 | 252 | Chính sách RBAC Default-Deny, scope tenant, `Compile()` & `SetRole()` | **YES** |
| `core/decimal` | 1 / 1 | 132 | Số học phân số chính xác tuyệt đối `*big.Rat` (không sai số float) | No |
| `core/tenant/{,meta,overlay}` | 11 / 16 | 338 | Nạp pack tenant bất biến từ DB bundle, `BotCapabilitiesConfig`, overlay bản nháp + lint 0% LLM | No |
| `core/pipeline/{,rewrite,evidence}` | 32 / 35 | 345 | Điều phối S0–S10 (`ask`, `media_preprocess`, `route_tool`, `claim`, `confirm`, `render`, `replay`, `why`), subpackages `rewrite` & `evidence` | No |
| `data/ingestion` | 14 / 13 | 333 | Đọc/chuẩn hóa PDF, DOCX, XLSX, PPTX, TXT, attachment extractor, dedup, quarantine & job store | No |
| `data/normalization` | 16 / 15 | 284 | Chuẩn hóa Unicode, lexicon biên dịch sẵn, ngày/giờ, số chữ tiếng Việt, tách câu | No |
| `data/entityresolution` | 1 / 3 | 276 | Nhận diện & giải nhập nhằng thực thể theo tenant pack | No |
| `data/sourceoftruth` | 3 / 5 | 250 | Danh mục sự thật gốc, tính toán suy dẫn (`derive`) & truy vấn chính xác | No |
| `intelligence/intent` | 8 / 7 | 341 | Phân loại ý định tất định, tín hiệu câu & trích xuất khe tham số | No |
| `intelligence/router` | 2 / 4 | 278 | Định tuyến câu hỏi tới đúng 8 `RouteKind` & thu hẹp phạm vi | No |
| `intelligence/models` | 16 / 14 | 313 | Cổng LLM vendor-agnostic: chat (`SetAPIKey` BYOK), `TieredGateway` (`Fast` → `Strong` FrugalGPT cascade), vision, audio, embed, failover, hedged, prompt cache, adaptive router | No |
| `intelligence/rag/{,parse,chunk,retrieve,audit}` | 37 / 40 | 345 | Facade + lõi RAG BiTemporal: BM25, semantic, unified RRF (`DefaultRRFK`), visibility, scoring, CRAG, table calc + 4 subpackages 1 chiều | No |
| `reliability/{guard,validation,grader}` | 20 / 16 | 303 | `guard`: DLP, Prompt Injection, Prompt Leak, `<think>` strip; `validation`: S9 số liệu `*big.Rat`, `TableRowBinding`, typed claims; `grader`: chấm điểm & chứng chỉ 5 bước pipeline | No |
| `observability/{traces,metrics}` | 17 / 24 | 265 | `traces`: chuỗi kiểm toán SHA-256, `RedactDeep`, Block Monitor, `WireTap`, truy vết S0–S10; `metrics`: thống kê P50/P95 & xuất Prometheus | No |
| `execution/{approvals,dataguard,discrepancy,mcp,quota,reconcile,sqlguard,toolcalling,workflow}` | 43 / 41 | 316 | State machine HITL 4 mắt, phiếu lệch số C0–C7 (`discrepancy`), Multi-DB DataGuard, Deterministic Reconciliation (`*big.Rat`), MCP JSON-RPC, Tool Catalog, quota, SQLGuard (0 `pgx`) | No |
| `platform/pgstore` + `db/` | 39 / 22 | 347 | Adapter PostgreSQL 17 `FORCE RLS`, `LISTEN/NOTIFY`, `eais_workflow_runs`, `eais_model_pricing`, `eais_rate_limits`, `eais_subject_revocations`, `eais_document_vectors_pgv` + 1 unified schema & 1 seed | **YES** |
| `platform/{httpsec,keyvault,safenet}` | 9 / 6 | 213 | Security headers, rate limit fail-closed, BYOK AES-256-GCM multi-version KEK (`v1/v2`), bảo vệ SSRF outbound | **YES** *(httpsec, keyvault)* |
| `evals/{,baseline,mcnemar,rag,redteam}` | 16 / 23 | 310 | Đánh giá hồi quy, kiểm định thống kê McNemar, bộ redteam 6/6, baseline compare & release gate | No |
| `ui/web/` | 10 Pages | — | React + Vite + TS Console: `Home`, `Query`, `Ingest`, `Evidence`, `Operations`, `Governance` (gồm `WorkflowRunsCard` & `ModelPricingCard`), `Analytics`, `Access`, `Login`, `AuthCallback` | No |

---

## Phần 4 — Engineering Harness 8 Thành Phần (Chuẩn `harness2` — Tách Riêng Khỏi Sản Phẩm)

Toàn bộ cấu hình nằm **100% trong Git** (0 phụ thuộc local), được khai báo chuẩn hóa tại `.agents/harness_manifest.json` (Schema v2) và kiểm định tự động trên mọi lần chạy `./scripts/ci/verify.sh --fast`:

1. **Tầng Always-On có trần ngân sách (`always_on_max_chars: 16000`):**
   - **Guardrails (`c2`, Locked, `INV`):** `.agents/rules/eais-architecture.md` và `.agents/rules/eais-frontend.md` khóa 7-layer topology, trần `350` dòng/file Go, SOLID, hệ thống hiệu năng, Runtime Proof, và bảng kích hoạt hẹp cho 100% skill.
   - **System Prompt (`c1`, Soft, `DOM`) & Tool Guidance (`c4`, Soft, `INV`):** tách khỏi luật bảo mật; chỉ điều chỉnh offline qua `Propose → Probe → Compose` và duyệt tay.
2. **Tầng On-Demand & Cách Ly Ngữ Cảnh (Ưu tiên chọn trước Always-On):**
   - **Skills (`c6`, Soft, `DOM`):** 13 quy trình trong `.agents/skills/` bắt buộc khớp `name == dir_slug`, có `description:` và có dòng kích hoạt nguyên văn trong `.agents/rules/`.
   - **Memory (`c3`, Soft, `DOM`):** `.agents/skills/eais-verify/references/feature-map.md` (Materialized Feature Map 27 domain), `docs/harness_engineering_guide.md`, và kho kinh nghiệm nhân quả `qa_memory.jsonl` (chặn lưu `keep` từ bằng chứng `confounded`).
   - **Subagents (`c5`, Soft, `INV`):** `.agents/skills/eais-verify/ROLE.md` và `.agents/skills/repo-quality-gate/ROLE.md` chuyên tách ngữ cảnh cho tác vụ đầu vào lớn → kết luận gọn.
3. **Tầng Tất Định 0-Token & Tool-Loop (🔒 Locked — 4-Eyes):**
   - **Scripts (`c7`, Locked, `INV`):** `./scripts/ci/verify.sh` (`gofmt` + `gatecheck` AST + `verify_diff` + `internal/gates` + `fe_gate.sh` + `agents_gate.py` + `harness_library.py audit` + `project_pack_lint.py` + Sealed Oracle + ENV contract).
   - **Plugins / Hooks (`c8`, Locked, `INV`):** `.agents/hooks.json` → `.agents/hooks/session-open.sh` (`SessionStart`) và `.agents/hooks/session-budget.sh` (`PreInvocation` nhắc `500K`, `Stop` chốt `750K`) chạy trực tiếp trong vòng lặp, cùng `.github/CODEOWNERS` khóa duyệt tay tầng lõi.
