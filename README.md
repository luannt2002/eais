# EAIS — Enterprise AI Integration & Control Layer

EAIS là **lớp kiểm soát tất định cho AI doanh nghiệp** viết bằng Go + PostgreSQL (`FORCE RLS`), xây trên 3 trụ cột **DATA — DECISION — ACTION**. Mọi tính toán tài chính (`*big.Rat`), phân quyền (`Default-Deny O(1)`), bảo vệ egress/SSRF/SQL/prompt, quyền đa phương thức 2 đầu và kiểm định đầu ra S9 chạy bằng **code tất định**; LLM chỉ chạy sau khi đi qua phễu tiền xử lý.

---

## 1. Luồng Xử Lý Câu Hỏi (`POST /v1/ask` — Pipeline S0 → S10)

| Phase | Thành phần kỹ thuật |
|---|---|
| **S0 — Input & Media Pre-Processing** | Capability Gate 2 đầu (`input.*` / `output.*`), Output Intent Inference, Multimodal Pre-Processor (Vision/OCR, File, Audio), Input Guard, Visual & Text Prompt Injection Guard, Input DLP |
| **S1 — Auth & Tenant Isolation** | OIDC/PKCE SSO, RBAC, PostgreSQL `FORCE RLS`, Scope Redaction, Security Boundary |
| **S2 — Normalization & Query Rewrite** | Text Normalization (NFC/Fold), Number/Date/Unit Parser, Question Splitting, Conversational History Rewrite |
| **S3 — Entity Resolution** | Deterministic Entity Resolver, Ambiguity Detection |
| **S4 — Intent & Router** | Rule + Slot Intent Classifier, Deterministic Router (`RAG` / `METRIC` / `TOOL` / `CLARIFICATION` / `REJECT`) |
| **S5–S6 — Retrieval** | Hybrid Search (**BM25** + **Semantic Search `pgvector`** + **RRF Fusion**), Rerank Thresholds, **CRAG**, Whole-Table Expansion, BiTemporal Filter (`valid_from`/`valid_to`), Singleflight Cache, Exact Source-of-Truth (`*big.Rat`) |
| **S7 — Context Builder** | Context Assembly, Token Budget Trimming, Labeled Attachment Evidence (`Ảnh đính kèm:` / `Tệp đính kèm:`), Query Anchor Check |
| **S8 — LLM Generation** | Vendor-Agnostic Model Gateway (OpenAI-compatible / OpenRouter), Adaptive Latency Router, Failover, Hedged Calls, Prompt Caching, Strict Grounded Prompt, SSE Streaming |
| **S9 — Output Validation (Guardrails)** | Exact `*big.Rat` Numeric Fidelity, Cross-Row / Subject Check, Output DLP, Prompt-Leak Detector, Reasoning Strip, Moderation |
| **S10 — Delivery & Observability** | Trace X-Ray (11 steps + stage spans), Block Monitor, AnswerEvalLab (6-dim Grader), SHA-256 Audit Chain, 1-Click ISO/NĐ13 Compliance Bundle |

---

## 2. Luồng Ingest & Luồng Tool Calling / Execution

- **Ingest Pipeline:** Tiered Layout Parser (PDF/DOCX/XLSX/CSV/MD/TXT) → Sanitize & Prompt-Injection Defang → AutoContextualizer → BiTemporal Chunker → Quality Gate & Chunk Audit Certificate (`Self-Recall@3`) → Embedding (`pgvector`).
- **Tool Calling, MCP & Sandboxed Execution:**
  - Deterministic `TOOL` Route & Tool Catalog (Template + Tenant Binding + Dry-Run)
  - **MCP Server** (JSON-RPC `tools/list`, `tools/call`)
  - **SSRF Guard** (`safenet`) cho toàn bộ Webhook/HTTP & URL Sync
  - **SQLGuard** (read-only AST/Lexer chặn `DROP`/`UPDATE`/`DELETE`)
  - **4-Eyes HITL Approval** & **Durable Workflow Runs** (`paused_approval` → auto-`resumed`)

---

## 3. Quick Start (Clone → Điền Key → Chạy)

**Yêu cầu:** Go, Bun, PostgreSQL 16+ kèm `pgvector`, Python 3 (cho harness UAT).

```bash
# 1. Clone repo & cấu hình môi trường (điền EAIS_DATABASE_URL và API key OpenRouter)
git clone https://github.com/luannt2002/eais.git && cd eais
cp .env.example .env

# 2. Khởi tạo DB (0001_schema.sql + 001_seed.sql), SSO Portal (:4174), Backend (:8080) & seed bot
cp scripts/uat/bot.example.json .uat/bot.json
./scripts/uat/live_up.sh --config .uat/bot.json

# 3. Khởi động Web Console (:5173)
cd ui/web && bun install --frozen-lockfile && bun run dev --host 127.0.0.1 --port 5173
```

---

## 4. Kiểm Định & Cổng Chất Lượng

```bash
# 1. Cổng kiến trúc, AST slop/naming, identity, vendor & structural gate
./scripts/ci/verify.sh --fast

# 2. Toàn bộ unit/integration test Go
go test -count=1 ./...

# 3. Harness API 7 phase + bộ câu hỏi vàng L1–L6 (~89 checks, 0 hardcode)
python3 scripts/uat/api_flow.py --config .uat/bot.json

# 4. Frontend typecheck, build & Playwright E2E
cd ui/web && bun run typecheck && bun run typecheck:e2e && bun run build
set -a && source ../.env && set +a && bunx playwright test --reporter=list
```

---

## 5. Tài Liệu Sống Trong Repo

- [docs/repo_structure_blueprint.md](docs/repo_structure_blueprint.md) — Bản đồ 7 tầng & DAG phụ thuộc 1 chiều.
- [docs/uat/PLAYBOOK.md](docs/uat/PLAYBOOK.md) — Bảng ánh xạ 7 Phase UAT.
- [docs/uat/browser_agent_brief.md](docs/uat/browser_agent_brief.md) — Brief chạy smoke UI cho browser agent.
- [db/migrations/0001_schema.sql](db/migrations/0001_schema.sql) & [db/seeds/001_seed.sql](db/seeds/001_seed.sql) — Schema PostgreSQL (`FORCE RLS` + `pgvector`) & dữ liệu seed test.
