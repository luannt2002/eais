# EAIS — Enterprise AI Integration & Control Layer

EAIS là **lớp kiểm soát tất định (deterministic control layer) cho AI doanh nghiệp**, xây dựng bằng Go + PostgreSQL (`FORCE RLS` + `pgvector`) trên 3 trụ cột **DATA — DECISION — ACTION**. Mọi phép tính số học chính xác (`*big.Rat`), phân quyền (`Default-Deny O(1)`), bảo vệ egress/SSRF/SQL/prompt, che giấu PII (`rolemask` + Two-Stage DLP) và hậu kiểm đầu ra S9 chạy bằng **code tất định**; LLM chỉ được gọi sau khi đã qua đầy đủ các lớp kiểm soát đầu vào.

---

## 1. Kiến Trúc Các Tầng (One-Way DAG)

| Tầng | Thư mục | Trách nhiệm cốt lõi |
|---|---|---|
| **Shared Primitives** | `pkg/` | Thư viện thuần không phụ thuộc domain nội bộ: `guardrails` (+ `rolemask`), `sqlguard`, `httpsec`, `safenet`, `keyvault`, `metrics`, `jsonrepair`, `mdtable`. |
| **Core Kernel** | `core/` | Hợp đồng lõi (`contracts`), xác thực (`auth`), phân quyền `Default-Deny` (`policy`), số học chính xác `*big.Rat` (`decimal`), cấu hình tenant (`tenant`). |
| **Data** | `data/` | Chuẩn hóa tiếng Việt & số/ngày (`normalization`), giải thực thể (`entityresolution`), nạp dữ liệu & khử trùng lặp (`ingestion`), nguồn sự thật số học (`sourceoftruth`). |
| **Intelligence** | `intelligence/` | Phân loại ý định (`intent`), định tuyến tất định (`router`), truy hồi lai BM25 + `pgvector` + RRF + CRAG (`rag`), cổng mô hình LLM/Embedding/Rerank/Vision/Audio (`models`). |
| **Reliability** | `reliability/` | Kiểm định đầu ra S9 (`validation`), chấm điểm chất lượng (`grader`). |
| **Observability** | `observability/` | Vết thực thi S0→S10 (`traces`) và nhật ký thực thi (`telemetry`). |
| **Execution** | `execution/` | Điều phối pipeline S0→S10 (`pipeline`), `nl2sql`, `dataguard` (Postgres/MySQL/MongoDB), `approvals` (4-Eyes), `mcp` (JSON-RPC), `toolcalling`, `quota`, `brief`. |
| **Plugins** | `plugins/` | Tiện ích mở rộng nghiệp vụ độc lập (`discrepancy`, `reconcile`). |
| **Storage & Persistence** | `internal/store/` | Hợp đồng lưu trữ thuần (`internal/store/contracts/`) và adapter PostgreSQL `FORCE RLS` + `pgvector` (`internal/store/pg/{auth,governance,multidb,obs,org,pgtx,rag,reports,sqlagent}`). |
| **Entrypoints & Internal** | `cmd/eais/`, `internal/` | Composition root mỏng (`cmd/eais`), nạp cấu hình Fail-Fast (`internal/config`), HTTP API (`internal/httpapi/`, `internal/httpapi/{httpx,middleware}`), wiring runtime (`internal/runtime`), CLI (`internal/cli`), cổng kiến trúc (`internal/gates`). |

Chi tiết kiến trúc & luồng xử lý xem tại [docs/architecture.md](docs/architecture.md).

---

## 2. Quick Start

**Yêu cầu:** Go, Bun (cho Web Console), PostgreSQL 17 kèm `pgvector`, Python 3 (cho harness kiểm định).

```bash
# 1. Sao chép mẫu biến môi trường và điền DSN PostgreSQL + khóa API LLM
cp .env.example .env

# 2. Khởi động PostgreSQL pgvector cho môi trường dev/test
docker compose -f deploy/docker-compose.yml up -d --wait

# 3. Chạy migration & khởi động server EAIS (:8080)
go run ./cmd/eais migrate
go run ./cmd/eais serve

# 4. (Tùy chọn) Khởi động Web Console (:5173)
cd ui/web && bun install --frozen-lockfile && bun run dev --host 127.0.0.1 --port 5173
```

Hoặc dùng script tự động dựng đủ PostgreSQL + SSO Portal (`:4174`) + Backend (`:8080`) + seed bot:

```bash
cp scripts/uat/bot.example.json .uat/bot.json
./scripts/uat/live_up.sh --config .uat/bot.json
```

---

## 3. Lệnh Kiểm Chứng & Cổng Chất Lượng

```bash
# 1. Bộ cổng kiểm nhanh (gofmt, AST gatecheck, DAG/Fail-Fast/Slop/Identity/Vendor gates, FE structural gate, docs/harness hygiene)
./scripts/ci/verify.sh --fast

# 2. Kiểm định đầy đủ (thêm go vet, go test -race, skip-gate, mutation testing lõi bảo mật, UI typecheck + build)
./scripts/ci/verify.sh --full

# 3. Chạy toàn bộ unit & integration test Go
go vet ./...
go test -count=1 ./...

# 4. Chứng minh tất định các trụ cột doanh nghiệp (không cần API key ngoài)
go test -v -count=1 -run TestEnterpriseValueProof ./internal/httpapi
```

---

## 4. Tài Liệu Chuẩn

- [docs/architecture.md](docs/architecture.md) — Bản đồ thư mục hiện tại, pipeline S0→S10, luồng ingest, SQLGuard & Action Gate, bảng phụ thuộc 1 chiều.
- [docs/operations.md](docs/operations.md) — Triển khai Production, cấu hình biến môi trường, `/livez`, `/readyz`, `/metrics`, vận hành HA đa replica và nguyên tắc Fail-Fast.
- [docs/security.md](docs/security.md) — Mô hình bảo mật (`FORCE RLS`, Default-Deny RBAC, Scoped Agent Keys, `SQLGuard`, Two-Stage DLP + `rolemask`, `*big.Rat` S9, Audit Chain SHA-256).
- [docs/project_agent_architecture.md](docs/project_agent_architecture.md) — Kiến trúc Project DB Agent & cô lập theo `(tenant_id, workspace_id)`.
- [docs/harness_engineering_guide.md](docs/harness_engineering_guide.md) — Thiết kế & quản trị Engineering Harness 8 thành phần.
- [docs/vision_and_qa_harness_blueprint.md](docs/vision_and_qa_harness_blueprint.md) — Kiến trúc Vision Harness, QA Suite và hiệu chuẩn model.
- [docs/flows/README.md](docs/flows/README.md) — Tài liệu luồng nghiệp vụ cho người dùng & vận hành.
- [docs/uat/PLAYBOOK.md](docs/uat/PLAYBOOK.md) & [docs/uat/browser_agent_brief.md](docs/uat/browser_agent_brief.md) — Hướng dẫn kiểm thử chấp nhận (UAT).
