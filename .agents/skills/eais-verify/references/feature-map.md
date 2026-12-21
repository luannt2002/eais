# EAIS Materialized Feature Map

> Bản đồ rút gọn ("materialized memory") giúp agent định vị đúng package, hiểu trách nhiệm 1 dòng, biết vùng Core Codeowners và chạy đúng 1 lệnh CLI kiểm chứng mà không cần `grep` lan man.

| Tầng / Domain | Đường dẫn | Trách nhiệm chính | Lệnh Verify 1 Dòng | Core Codeowner |
|---|---|---|---|---|
| **Contracts** | `core/contracts/` | Hợp đồng DTO, typed enums (`ExecutionMode`, `RouteKind`, `Outcome`), `Principal` | `go test -count=1 ./core/contracts/...` | **YES** |
| **Auth** | `core/auth/` | Xác thực SSO/JWT, phiên, quyền truy cập | `go test -count=1 ./core/auth/...` | **YES** |
| **Policy** | `core/policy/` | RBAC, phạm vi tenant, `Compile()` & `SetRole()` | `go test -count=1 ./core/policy/...` | **YES** |
| **Decimal** | `core/decimal/` | Số học chính xác tuyệt đối `*big.Rat` | `go test -count=1 ./core/decimal/...` | No |
| **Tenant** | `core/tenant/` | Nạp pack tenant, runtime bất biến | `go test -count=1 ./core/tenant/...` | No |
| **Pipeline** | `execution/pipeline/` | Điều phối S0–S10 & `routeExecutors` | `go test -count=1 ./execution/pipeline/...` | No |
| **Ingestion** | `data/ingestion/` | Đọc/trích xuất tài liệu đầu vào | `go test -count=1 ./data/ingestion/...` | No |
| **Normalization** | `data/normalization/` | Chuẩn hóa Unicode, fold, làm sạch văn bản | `go test -count=1 ./data/normalization/...` | No |
| **Entity Resolution** | `data/entityresolution/` | Nhận diện & giải nhập nhằng thực thể | `go test -count=1 ./data/entityresolution/...` | No |
| **Source of Truth** | `data/sourceoftruth/` | Bảng chuẩn, tra cứu sự thật gốc | `go test -count=1 ./data/sourceoftruth/...` | No |
| **Intent** | `intelligence/intent/` | Phân loại ý định & khe tham số | `go test -count=1 ./intelligence/intent/...` | No |
| **Router** | `intelligence/router/` | Định tuyến câu hỏi tới đúng route | `go test -count=1 ./intelligence/router/...` | No |
| **RAG** | `intelligence/rag/` | Visibility, scoring, expansion truy hồi | `go test -count=1 ./intelligence/rag/...` | No |
| **Models & Vision Harness** | `intelligence/models/` | Cổng gọi LLM/Vision/Audio/Embed vendor-agnostic, 3-Tier Vision & Image-Gen Harness, ENV config loader | `go test -count=1 ./intelligence/models/...` | No |
| **Reliability (S9 & Guard)** | `reliability/{guard,validation,grader}` | Lá chắn DLP/Prompt-Leak (`guard`), S9 số liệu `*big.Rat` (`validation`), chấm điểm & chứng chỉ (`grader`) | `go test -count=1 ./reliability/...` | No |
| **Approvals** | `execution/approvals/` | State machine HITL duyệt hành động | `go test -count=1 ./execution/approvals/...` | No |
| **Discrepancy** | `plugins/discrepancy/` | Pipeline lập phiếu lệch số, idempotency, atomic TX, read-back verify | `go test -count=1 ./plugins/discrepancy/...` | No |
| **MCP / Quota / Reports / SQLGuard / Workflow** | `execution/{mcp,quota,reports,sqlguard,workflow}/` | Công cụ thực thi có kiểm soát & báo cáo | `go test -count=1 ./execution/...` | No |
| **Observability** | `observability/{traces,metrics}` | Chuỗi kiểm toán SHA-256, sanitize log, metrics P50/P95 & Prometheus | `go test -count=1 ./observability/...` | No |
| **HTTP Security** | `platform/httpsec/` | Middleware bảo mật HTTP, rate limit | `go test -count=1 ./platform/httpsec/...` | **YES** |
| **Key Vault** | `platform/keyvault/` | Quản lý khóa & mã hóa bí mật | `go test -count=1 ./platform/keyvault/...` | **YES** |
| **PG Store & RLS** | `platform/pgstore/`, `db/migrations/` | Lưu trữ PostgreSQL & Row-Level Security | `go test -count=1 ./platform/pgstore/...` | **YES** |
| **SafeNet** | `platform/safenet/` | Bảo vệ kết nối outbound / SSRF | `go test -count=1 ./platform/safenet/...` | No |
| **Composition Root** | `cmd/eais/` | Wiring DI, parse ENV/flags, HTTP/CLI thin adapters | `go test -count=1 ./cmd/...` | No |
| **Evals** | `evals/{baseline,mcnemar,rag,redteam}/` | Đánh giá hồi quy, thống kê McNemar, redteam | `go test -count=1 ./evals/...` | No |
| **Frontend Console** | `ui/web/` | React + Vite + TypeScript console | `cd ui/web && bun run typecheck && bun run build` | No |
| **Universal QA & Model Probe** | `scripts/uat/` | All-tenants RAGAS QA (`prod_suite.py`), Vision/Distill Harness, Model-Swap Probe (`model_swap_probe.py`) | `python3 -m py_compile scripts/uat/*.py` | No |
| **Internal Gates** | `internal/gates/`, `.repo-gates.json` | 4 cổng kiến trúc, slop, identity, vendor | `go test -count=1 ./internal/gates/...` | **YES** |
