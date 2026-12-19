# EAIS — Enterprise AI Integration & Control Layer

EAIS là **lớp kiểm soát tất định cho AI doanh nghiệp** viết bằng Go + PostgreSQL (`FORCE RLS`), xây trên 3 trụ cột **DATA — DECISION — ACTION**. Mọi tính toán tài chính (`*big.Rat`), phân quyền (`Default-Deny O(1)`), bảo vệ egress/SSRF/SQL/prompt, quyền đa phương thức 2 đầu và kiểm định đầu ra S9 chạy bằng **code tất định**; LLM chỉ chạy sau khi đi qua phễu tiền xử lý.

---

## 1. Luồng Xử Lý Câu Hỏi (`POST /v1/ask` — Pipeline S0 → S10)

| Phase | Thành phần kỹ thuật |
|---|---|
| **S0 — Input & Media Pre-Processing** | Capability Gate 2 đầu (`input.*` / `output.*`), Output Intent Inference, Parallel Multimodal Pre-Processor (Vision/OCR, File, Audio), Input Guard, Visual & Text Prompt Injection Guard, Input DLP |
| **S1 — Auth & Tenant Isolation** | OIDC/PKCE SSO, RBAC Default-Deny, Platform Admin Fail-Closed, PostgreSQL `FORCE RLS`, Scope Redaction, Security Boundary |
| **S2 — Normalization & Query Rewrite** | Text Normalization (NFC/Fold), Number/Date/Unit Parser, Question Splitting, Conversational History Rewrite |
| **S3 — Entity Resolution** | Deterministic Entity Resolver, Ambiguity Detection |
| **S4 — Intent & Router** | Rule + Slot Intent Classifier, Deterministic Router (`RAG` / `METRIC` / `TOOL` / `CLARIFICATION` / `REJECT`) |
| **S5–S6 — Retrieval** | Hybrid Search (**BM25** + **Semantic Search `pgvector`** + **RRF Fusion**), Rerank Thresholds, **CRAG**, Whole-Table Expansion, BiTemporal Filter (`valid_from`/`valid_to`), Singleflight Cache, Exact Source-of-Truth (`*big.Rat`) |
| **S7 — Context Builder** | Context Assembly, Token Budget Trimming, Labeled Attachment Evidence (`Ảnh đính kèm:` / `Tệp đính kèm:`), Query Anchor Check, Prompt-Cache-Friendly Prefix Ordering |
| **S8 — LLM Generation** | Vendor-Agnostic Model Gateway (OpenAI-compatible / OpenRouter), **Tiered Model Routing (`Fast` → `Strong` FrugalGPT S9-Driven Cascade)**, Adaptive Latency Router, Failover, Hedged Calls, Prompt Caching, Strict Grounded Prompt, SSE Streaming |
| **S9 — Output Validation (Guardrails)** | Exact `*big.Rat` Numeric Fidelity, **Table-Row Cross-Binding (`CROSS_ROW_NUMBER_MISMATCH`)**, Subject Check, **Tool/MCP Output Indirect Prompt Injection Guard**, Output DLP, Prompt-Leak Detector, Reasoning Strip, Moderation |
| **S10 — Delivery & Observability** | Trace X-Ray (11 steps + stage spans), Block Monitor, AnswerEvalLab (6-dim Grader), SHA-256 Audit Chain, 1-Click ISO/NĐ13 Compliance Bundle |

---

## 2. Luồng Ingest & Luồng Tool Calling / Execution

- **Ingest Pipeline:** Tiered Layout Parser (PDF/DOCX/XLSX/CSV/MD/TXT) → Sanitize & Prompt-Injection Defang → AutoContextualizer → BiTemporal Chunker → Quality Gate & Chunk Audit Certificate (`Self-Recall@3`) → Embedding (`pgvector`).
- **Tool Calling, MCP & Sandboxed Execution:**
  - Deterministic `TOOL` Route & Tool Catalog (Template + Tenant Binding + Dry-Run)
  - **MCP Server** (JSON-RPC `tools/list`, `tools/call`)
  - **SSRF Guard** (`safenet`) cho toàn bộ Webhook/HTTP & URL Sync
  - **SQLGuard & Project DB Agent** (`execution/sqlguard/`):
    - 4 lớp chặn DB: `WritePolicy` (`read_only` / `templated_with_approval`, cấm `DELETE` tuyệt đối) + `allowed_tables` + `sensitive_columns` (kể cả alias `AS ...` và `SELECT *`) + Lexer/AST read-only + DB-level `rolsuper`/`rolbypassrls` reject & `pgx.ReadOnly` (`statement_timeout=10000`).
    - Multi-Step Session (`session_id`): `needs_clarification` (hỏi ngược theo `slot_specs` & `BreakdownSpec`) → `needs_disambiguation` (`entity_lookups`) → `needs_confirmation` → `follow-up`, kèm `row_scope_rules` theo JWT và `SQLDiagnostic` + Promote thành Template trên UI (`ProjectAgentStudioCard`).
    - Lưu bền vững theo `(tenant_id, workspace_id)` xuống PostgreSQL (`FORCE RLS` — `0002_sql_agent_persistence.sql`) qua `POST /v1/tools/sql/pack`.
  - **4-Eyes HITL Approval** & **Durable Workflow Runs** (`paused_approval` → auto-`resumed`)

---

## 3. Quick Start (Clone → Điền Key → Chạy)

**Yêu cầu:** Go, Bun, PostgreSQL 17 kèm `pgvector`, Python 3 (cho harness UAT).

```bash
# 1. Clone repo & cấu hình môi trường (điền EAIS_PG_DSN, EAIS_PG_ADMIN_DSN và API key OpenRouter)
git clone https://github.com/luannt2002/eais.git && cd eais
cp .env.example .env

# 2. Khởi tạo DB (0001_schema.sql + 001_seed.sql), SSO Portal (:4174), Backend (:8080) & seed bot
cp scripts/uat/bot.example.json .uat/bot.json
./scripts/uat/live_up.sh --config .uat/bot.json

# 3. Khởi động Web Console (:5173)
cd ui/web && bun install --frozen-lockfile && bun run dev --host 127.0.0.1 --port 5173
```

---

## 4. Chứng Minh Giá Trị & Cổng Kiểm Định Chuẩn Production

```bash
# 1. Chứng minh tất định 4 trụ cột giá trị doanh nghiệp (0 cần API key ngoài, < 1s):
go test -v -count=1 -run TestEnterpriseValueProof ./internal/httpapi

# 2. Cổng kiến trúc, AST slop/naming, identity, vendor & structural gate
./scripts/ci/verify.sh --fast

# 3. Toàn bộ unit/integration test Go (57 packages)
go test -count=1 ./...

# 4. Enterprise Production QA Suite trên server sống (Workflow E2E + Golden Eval pass^k + Load SLO)
python3 scripts/uat/prod_suite.py --suite all --golden scripts/uat/golden.example.json --pass-k 3 --concurrency 30 --p95-ms 800

# 5. Harness API 7 phase + Frontend build & Playwright E2E
python3 scripts/uat/api_flow.py --config .uat/bot.json --pass-k 3
cd ui/web && bun run typecheck && bun run typecheck:e2e && bun run build

# 6. Project DB Agent Lint & High-Trust Runtime Audit (đóng vai Chủ dự án)
python3 scripts/uat/project_pack_lint.py --pack .uat/<project>_project_pack.json
python3 scripts/uat/project_owner_audit.py --pack .uat/<project>_project_pack.json --use-token-tenant
```

---

## 5. Next-Gen Plan (Lộ Trình Mở Rộng Sau Lõi Hiện Tại)

| Hạng mục | Trạng thái | Mục tiêu nâng cấp |
|---|---|---|
| Cô lập `tenant_id + workspace_id`, `0002_sql_agent_persistence.sql` (`FORCE RLS`), `slot_specs`, `row_scope_rules`, `SQLDiagnostic` & Promote Template UI | **Đã hoàn thành** | Đa workspace độc lập, không mất pack/template/session khi restart |
| **Unified API (`/v1/ask` ↔ Project DB ↔ 4-Eyes)** | **Tiếp theo (P0)** | Gộp `Template-First + PlanSQLWorkflow` vào `/v1/ask` để các ứng dụng ngoài gọi chung 1 API |
| **Controlled Write (`templated_with_approval` + Preview Diff)** | **Kế hoạch (P1)** | Preview giá trị cũ → mới + tạo ticket duyệt 4 mắt trước khi chạy SQL cập nhật |
| **Vision-to-DB & Proactive Ops** | **Kế hoạch (P1)** | Nối OCR ảnh đối chiếu DB thật; chạy `sql_templates` định kỳ gửi cảnh báo |
| **DB Golden Oracle (`--execute-live-db`) & Semantic Cache** | **Kế hoạch (P1)** | Chấm điểm số học 1-1 trên DB thật & cache câu hỏi lặp lại (`<10ms`, `0` token) |
| **Ingress Burst Debounce & Dedup (`core/pipeline/ingress`)** | **Đã tách vào Core** | Gom tin nhắn dồn dập (`BurstBuffer`), chống trùng (`MessageDeduper`) & chống giả mạo nhãn người nói (`DefuseFakeSpeakerLabel`) |

---

## 6. Tài Liệu Sống Trong Repo

- [docs/next_gen_plan.md](docs/next_gen_plan.md) — **EAIS Next-Gen Plan** (tổng hợp năng lực hiện tại, khoảng trống cần bổ sung và lộ trình Wave 1 → Wave 3).
- [docs/project_agent_architecture.md](docs/project_agent_architecture.md) — Kiến trúc chuẩn Project Agent (phân tách Core / Tenant / Workspace, 4 lớp chặn DB, Multi-Step & High-Trust Audit).
- [docs/repo_structure_blueprint.md](docs/repo_structure_blueprint.md) — Bản đồ 7 tầng & DAG phụ thuộc 1 chiều.
- [docs/vision_and_qa_harness_blueprint.md](docs/vision_and_qa_harness_blueprint.md) — Kiến trúc **3-Tier Vision & Image-Gen Harness**, **Universal Multi-Tenant RAGAS QA Suite** (`scripts/uat/prod_suite.py`), **Offline Train-Harness** (`scripts/uat/harness_train_loop.py`), và **Model-Swap Calibration Probe** (`scripts/uat/model_swap_probe.py`).
- [docs/uat/PLAYBOOK.md](docs/uat/PLAYBOOK.md) — Bảng ánh xạ 7 Phase UAT.
- [docs/uat/browser_agent_brief.md](docs/uat/browser_agent_brief.md) — Brief chạy smoke UI cho browser agent.
- [db/migrations/0001_schema.sql](db/migrations/0001_schema.sql), [db/migrations/0002_sql_agent_persistence.sql](db/migrations/0002_sql_agent_persistence.sql) & [db/seeds/001_seed.sql](db/seeds/001_seed.sql) — Schema PostgreSQL (`FORCE RLS` + `pgvector`) & dữ liệu seed test.
