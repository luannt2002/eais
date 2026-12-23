# EAIS — Enterprise AI Integration & Control Layer

EAIS là **lớp kiểm soát tất định (deterministic control layer) cho AI doanh nghiệp**, xây dựng bằng **Go + PostgreSQL (`FORCE RLS`) + React/TypeScript** theo mô hình **1 Cái Khung + 3 Mũi nhọn**:

1. **Cái Khung (Enterprise Control Plane)**: Multi-Tenant, SSO OIDC/PKCE, RBAC, Postgres `FORCE RLS`, S5 DLP/PII Mask, S9 Numeric Fidelity (`*big.Rat`), BYOK Vault (AES-GCM), Model Failover, X-Ray Trace, Audit Chain SHA-256 & Quota.
2. **Mũi nhọn 1 — Chatbot Tri thức (Full-Text Prompt Cache / CAG)**: Zero-RAG, Zero-Vector, Zero-Chunk. Nạp thẳng văn bản thuần UTF-8 (≤ 800 KB / ~200K tokens Short-Tier) vào khối tĩnh KV-Cache (`0 ms` truy hồi, giảm đến 90% chi phí input cached).
3. **Mũi nhọn 2 — DB Analyst & Safe Action Agent**: Truy vấn Database thật read-only (`nl2sql` + `sqlguard`) và cổng **Duyệt 4 mắt (4-Eyes HITL Approvals)** cho hành động nhạy cảm.
4. **Mũi nhọn 3 — Enterprise Agent / MCP Server**: Cổng `/v1/mcp` + Scoped Agent API Keys để Claude, Cursor, n8n, Zalo/CRM kết nối an toàn vào dữ liệu & tool doanh nghiệp.

---

## 1. Kiến trúc thư mục chuẩn (Zero-RAG)

| Tầng | Thư mục | Trách nhiệm cốt lõi |
| :--- | :--- | :--- |
| **Shared Primitives** | `pkg/` | `guardrails` (S5 DLP + `rolemask`), `sqlguard`, `httpsec`, `safenet`, `keyvault`, `metrics`, `jsonrepair`, `mdtable`, `roomsummary`. |
| **Core Kernel** | `core/` | `contracts`, `auth` (SSO/OIDC), `policy` (Default-Deny RBAC), `decimal` (`*big.Rat`), `tenant`. |
| **Data & Documents** | `data/` | `documents/` + `documents/parse/` (bóc tách PDF/DOCX/XLSX/CSV/JSON/Google URL → chữ thuần UTF-8 + diệt prompt injection), `normalization`, `entityresolution`, `ingestion`, `sourceoftruth`. |
| **Intelligence** | `intelligence/` | `intent`, `router`, `models/` (LLM Chat/Stream + explicit KV-Cache `cache_control`, Failover, Vision, Audio). |
| **Reliability & Observability** | `reliability/`, `observability/` | Kiểm định số liệu S9 (`validation`), chấm điểm (`grader`), X-Ray Trace (`traces`), Telemetry (`telemetry`). |
| **Execution** | `execution/` | `pipeline`, `nl2sql`, `dataguard`, `approvals` (4-Eyes), `mcp`, `toolcalling`, `quota`. |
| **Storage** | `internal/store/` | Hợp đồng `contracts/` và adapter PostgreSQL `FORCE RLS` (`internal/store/pg/{auth,governance,knowledge,multidb,obs,org,pgtx,reports,sqlagent}`). |
| **API & Web Console** | `cmd/eais/`, `internal/httpapi/`, `ui/web/` | REST/SSE API, SSO Portal (`tools/sso-portal`), Web Console 4 màn hình lõi (`Workspaces & Bot Studio`, `Duyệt 4 mắt & Kiểm toán`, `Thống kê & Chi phí`, `Tổ chức, RBAC & Keys`). |

Xem chi tiết triết lý và quy chuẩn dữ liệu/prompt tại [docs/architecture/full-payload-caching-mindset.md](docs/architecture/full-payload-caching-mindset.md).

---

## 2. Quick Start & Audit Scripts

```bash
# 1. Cấu hình biến môi trường (PostgreSQL + EAIS_ANSWER_* + SSO)
cp .env.example .env.live

# 2. Khởi chạy đủ 3 dịch vụ (SSO :4174, API :8080, Web Console :5173)
./scripts/dev/lan_stack.sh restart

# 3. Bộ script Audit Full-Text Prompt Cache
./scripts/dev/audit_fulltext_corpus.sh   # $0 LLM: đo KB/tokens (trần 800 KB / 200K) & quét trùng lặp Context Rot
./scripts/dev/usage_report.sh            # Đo token & tỷ lệ KV-Cache Hit % từ PostgreSQL
./scripts/dev/audit_trace_perf.sh        # Phân tích latency waterfall S0→S10
```
