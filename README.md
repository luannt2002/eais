# EAIS — Enterprise AI Integration & Control Layer

EAIS là **lớp kiểm soát tất định (deterministic control layer) cho AI doanh nghiệp**, xây dựng bằng **Go + PostgreSQL (`FORCE RLS`) + React/TypeScript** theo triết lý **"1 Locked Engine — N Declarative Harnesses"** và tập trung đúng **4 Mũi nhọn cốt lõi**:

1. **Full-Text Prompt Caching (CAG) — Multi-Provider**: Zero-RAG, Zero-Vector, Zero-Chunk. Nạp thẳng văn bản thuần UTF-8 vào khối tĩnh KV-Cache bất biến byte-for-byte; cấu hình tách biệt theo Multi-Provider Profile (`EAIS_<ROLE>_CACHE_MODE`, `EAIS_<ROLE>_CACHE_TTL`, `EAIS_<ROLE>_REASONING_FORMAT`, `RegisterProviderAdapter`) — không hardcode vendor trong logic lõi.
2. **Generic Agent-Server & NL2SQL + CRUD Có Kiểm Soát (Cho mọi DB/ORM)**: Tự sinh PostgreSQL `SELECT` chuẩn trực tiếp từ schema từng dự án (tự bọc ngoặc kép `"..."` cho cột camelCase/PascalCase, `COUNT(DISTINCT)`, soft-delete, múi giờ `+07:00`). Mọi thao tác ghi (`INSERT`/`UPDATE`) bắt buộc qua Parameterized Write-Preview (`POST /v1/tools/sql/write-preview`) + **Duyệt 4 mắt (`/v1/approvals`)**; cấm tuyệt đối `DELETE/DROP/TRUNCATE/ALTER`.
3. **Lá chắn Bảo mật, DLP & Cách ly Đa Tenant / Đa Bot**: SSO OIDC/PKCE, Default-Deny RBAC, PostgreSQL `FORCE RLS`, cách ly `ws:`/`bot:` fail-closed, S5 DLP/PII Mask (đầu vào + đầu ra + outbound secret guard), chặn Prompt Injection pre-LLM & cổng cách ly upload `HTTP 422`, `safenet` SSRF guard, BYOK Vault (AES-GCM).
4. **Observability & Kiểm soát Chất lượng Khép kín**: X-Ray Trace Waterfall S1→S10, kiểm định số liệu S9 (`*big.Rat` + `TableRowBinding` chống đảo dòng & chống bịa số), Telemetry (`GET /v1/telemetry`), thống kê token & KV-Cache hit, QA Feedback gắn `trace_id`, và Quality Gate tự động (`go vet`, `gatecheck`, `project_pack_lint.py`).

---

## Cấu trúc thư mục chuẩn (Core Only)

| Tầng | Thư mục | Trách nhiệm cốt lõi |
| :--- | :--- | :--- |
| **Shared Primitives** | `pkg/` | `guardrails` (S5 DLP + `rolemask`), `sqlguard` (Read-Only + Write-Preview + RowScope), `httpsec`, `safenet` (SSRF), `keyvault` (AES-GCM), `metrics`, `jsonrepair`, `mdtable`, `roomsummary`. |
| **Core Kernel** | `core/` | `contracts`, `auth` (SSO/OIDC), `policy` (Default-Deny RBAC), `decimal` (`*big.Rat`), `tenant`. |
| **Data & Documents** | `data/` | `documents/` + `documents/parse/` (bóc tách PDF/DOCX/XLSX/CSV/JSON/URL → UTF-8 + chặn prompt injection `422`), `normalization`, `entityresolution`, `ingestion`, `sourceoftruth`. |
| **Intelligence (Multi-Provider)** | `intelligence/` | `intent`, `router`, `models/` (`provider_profile.go`, `prompt_cache.go`, `reasoning_strategy.go`, `chat.go`, `stream.go`, `failover.go`, `caller.go` với jittered backoff). |
| **Reliability & Observability** | `reliability/`, `observability/` | S9 Numeric & Table Row-Binding Validation (`validation`), Grader (`grader`), X-Ray Trace (`traces`), Telemetry (`telemetry`). |
| **Execution** | `execution/` | `pipeline` (Full-Text CAG + memoized pre-LLM guards + bounded history compaction), `nl2sql` (Generic NL2SQL + auto-quote camelCase + plan cache), `dataguard` (PG/MySQL/Mongo), `approvals` (4-Eyes), `mcp`, `toolcalling`, `quota`. |
| **Storage** | `internal/store/` | Hợp đồng `contracts/` và adapter PostgreSQL `FORCE RLS` (`internal/store/pg/{auth,governance,knowledge,multidb,obs,org,pgtx,reports,sqlagent}`). |
| **API & Web Console** | `cmd/eais/`, `internal/httpapi/`, `ui/web/` | REST/SSE API, Agent-Server endpoints, SSO Portal (`tools/sso-portal`), Web Console React/TS (`Workspaces & Bot Studio`, `4-Eyes Approvals`, `Analytics`, `RBAC & Keys`). |

Xem kiến trúc chi tiết tại [docs/architecture.md](docs/architecture.md) và triết lý Prompt Caching tại [docs/architecture/full-payload-caching-mindset.md](docs/architecture/full-payload-caching-mindset.md).

---

## Quick Start & Quality Gates

```bash
# 1. Khởi chạy đủ 3 dịch vụ LAN (SSO :4174, API :8080, UI :5173)
cp .env.example .env.live
./scripts/dev/lan_stack.sh restart

# 2. Cấu hình Multi-Provider Prompt Cache (tùy gateway/model, không hardcode trong code)
# EAIS_ANSWER_CACHE_MODE=explicit        # explicit | prefix
# EAIS_ANSWER_CACHE_TTL=1h               # tùy chọn TTL cho provider hỗ trợ
# EAIS_ANSWER_REASONING_FORMAT=standard  # standard | nested

# 3. Kiểm chứng chất lượng & vận hành
go vet ./...
go run ./.agents/skills/repo-quality-gate/scripts/gatecheck -config .repo-gates.json
./scripts/dev/audit_fulltext_corpus.sh
./scripts/dev/audit_trace_perf.sh enterprise-prod 10
```
