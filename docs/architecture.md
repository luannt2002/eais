# Kiến Trúc Hệ Thống EAIS

Tài liệu này mô tả cấu trúc mã nguồn thực tế, các luồng xử lý chính và quy tắc phụ thuộc một chiều (DAG) được khóa cứng bằng cổng kiểm tự động trong `internal/gates/`.

---

## 1. Bản Đồ Thư Mục Hiện Tại

```text
eais/
├── cmd/eais/                 # Entrypoint mỏng (main.go, version.go)
├── pkg/                      # Primitive thuần (0 internal import)
│   ├── guardrails/           # Input/Output DLP, prompt-injection guard, rolemask/
│   ├── httpsec/              # Host guard, CORS, trusted proxies, security headers
│   ├── jsonrepair/           # Phục hồi JSON từ đầu ra LLM
│   ├── keyvault/             # Mã hóa/giải mã AES-256-GCM cho BYOK & DB credentials
│   ├── mdtable/              # Chuẩn hóa và tách bảng Markdown
│   ├── metrics/              # Bộ đếm theo tenant & định dạng Prometheus
│   ├── safenet/              # SSRF guard (chặn loopback, private IP, metadata IP)
│   └── sqlguard/             # Lexer/AST kiểm tra SQL chỉ đọc & tham số hóa template
├── core/                     # Lõi bất biến (chỉ được import stdlib + pkg/)
│   ├── auth/                 # JWT/JWKS verifier, delegation, session revocation
│   ├── contracts/            # Principal, TenantID, RouteKind, Outcome, FaultClass
│   ├── decimal/              # Số học chính xác tuyệt đối trên *big.Rat
│   ├── policy/               # Default-Deny RBAC O(1), Scope, Capabilities
│   └── tenant/               # Pack metadata (meta/) & runtime overlay (overlay/)
├── data/                     # Xử lý dữ liệu đầu vào & nguồn sự thật
│   ├── entityresolution/     # Giải thực thể tất định & phát hiện mơ hồ
│   ├── ingestion/            # Nạp bảng/tài liệu & khử trùng lặp
│   ├── normalization/        # Chuẩn hóa Unicode NFC, số, ngày, đơn vị
│   └── sourceoftruth/        # Kho chỉ số số học chính xác (*big.Rat)
├── intelligence/             # Phân tích ngữ nghĩa & truy hồi
│   ├── intent/               # Phân loại ý định theo luật & slot
│   ├── models/               # Cổng LLM/Embed/Rerank/Vision/Audio, Tiered/Failover/Hedge
│   ├── rag/                  # parse/, chunk/, retrieve/ (BM25+pgvector+RRF+CRAG), audit/
│   └── router/               # Bộ định tuyến tất định (RAG/METRIC/TOOL/CLARIFICATION/REJECT)
├── reliability/              # Kiểm định & chấm điểm đầu ra
│   ├── grader/               # Chấm điểm chất lượng câu trả lời
│   └── validation/           # Cổng S9: *big.Rat numeric fidelity, cross-row, subject, DLP
├── observability/            # Quan sát hệ thống
│   ├── telemetry/            # Nhật ký thực thi & token (đã scrub DLP)
│   └── traces/               # Trace X-Ray 11 bước (S0→S10) & làm sạch bí mật
├── execution/                # Điều phối nghiệp vụ & thực thi hành động
│   ├── approvals/            # Quy trình duyệt 4 mắt (4-Eyes HITL)
│   ├── brief/                # WorkingBrief lưu ngữ cảnh tiêu chí theo phiên
│   ├── dataguard/            # Kiểm soát truy cập DB đa động cơ (postgres/, mysql/, mongodb/)
│   ├── mcp/                  # Máy chủ MCP JSON-RPC (tools/list, tools/call)
│   ├── nl2sql/               # Lập kế hoạch SQL đa bước & sửa lỗi 1 bước
│   ├── pipeline/             # Điều phối S0→S10, rewrite/, evidence/
│   ├── quota/                # Giới hạn hạn mức theo tenant
│   └── toolcalling/          # Danh mục tool (catalog/) & thực thi dry-run/live
├── plugins/                  # Mở rộng nghiệp vụ độc lập
│   ├── discrepancy/          # Quản lý phiếu lệch số liệu
│   └── reconcile/            # Đối soát sổ sách bằng *big.Rat
├── internal/                 # Lớp ứng dụng & lưu trữ nội bộ
│   ├── cli/                  # Lệnh CLI (serve, migrate, pack-apply, sync-pack, verify-release)
│   ├── config/               # Nạp & kiểm định biến môi trường Fail-Fast
│   ├── gates/                # Cổng kiến trúc tự động (DAG, Fail-Fast, Slop, Identity, Vendor)
│   ├── httpapi/              # HTTP server, single route table (routes.go), thin handlers
│   │   ├── httpx/            # Tiện ích giải mã & phản hồi JSON chuẩn
│   │   └── middleware/       # Transport middleware, coalescer & QA controls
│   ├── packloader/           # Nạp và kiểm định tenant pack
│   ├── runtime/              # Dependency injection & wiring runtime
│   ├── store/                # Lớp lưu trữ phân tách hợp đồng và adapter PostgreSQL
│   │   ├── contracts/        # Hợp đồng lưu trữ thuần (port interfaces, 0 pgx)
│   │   └── pg/               # Adapter PostgreSQL FORCE RLS + pgvector (auth, governance, multidb, obs, org, pgtx, rag, reports, sqlagent)
│   └── testkit/              # Fixture & bộ test tích hợp
├── db/migrations/            # SQL schema PostgreSQL FORCE RLS + pgvector
└── ui/web/                   # Web Console (React + TypeScript + Vite)
```

---

## 2. Luồng Xử Lý Câu Hỏi (`POST /v1/ask` & `/v1/ask/stream` — S0 → S10)

| Bước | Tên giai đoạn | Cơ chế thực thi |
|---|---|---|
| **S0** | Input & Media Pre-Processing | Kiểm tra năng lực bot (`input.*`/`output.*`), tiền xử lý ảnh/file/audio song song, chặn prompt injection văn bản & ảnh, Input DLP và che SĐT (`pkg/guardrails/rolemask`). |
| **S1** | Auth & Tenant Isolation | Xác thực JWT (OIDC/PKCE) hoặc Scoped Agent Key, gán `contracts.Principal` vào `context.Context`, kiểm tra `Default-Deny` RBAC, mở transaction PostgreSQL với `FORCE RLS`. |
| **S2** | Normalization & Rewrite | Chuẩn hóa Unicode NFC, tách số/ngày/đơn vị, tách câu hỏi đa ý, viết lại câu hỏi theo ngữ cảnh hội thoại (`execution/pipeline/rewrite`). |
| **S3** | Entity Resolution | Ánh xạ thực thể tất định theo từ điển tenant (`data/entityresolution`), phát hiện xung đột hoặc mơ hồ. |
| **S4** | Intent & Deterministic Router | Phân loại ý định (`intelligence/intent`) và định tuyến tất định (`intelligence/router`) sang `RAG`, `METRIC`, `TOOL`, `CLARIFICATION`, hoặc `REJECT`. |
| **S5–S6** | Hybrid Retrieval & Source of Truth | Kiểm tra cache chính xác → lọc ACL & BiTemporal (`valid_from`/`valid_to`) → Hybrid Search (**BM25** + **`pgvector`** + **RRF**) → Rerank / CRAG → mở rộng toàn bảng (`whole-table`). Nhánh `METRIC` tra thẳng `data/sourceoftruth` (`*big.Rat`). |
| **S7** | Context Builder | Ghép bằng chứng có nhãn nguồn (`execution/pipeline/evidence`), cắt theo ngân sách token, kiểm tra neo truy vấn và giữ prefix ổn định cho prompt cache. |
| **S8** | Model Gateway | Gọi mô hình qua `intelligence/models` (OpenAI-compatible / OpenRouter), hỗ trợ `TieredGateway` (fast → primary), `FailoverGateway`, hedged calls và SSE streaming. |
| **S9** | Output Validation | Hậu kiểm tất định (`reliability/validation`): đối chiếu số học `*big.Rat`, phát hiện lệch dòng bảng (`CROSS_ROW_NUMBER_MISMATCH`), kiểm tra chủ thể, kiểm duyệt đầu ra tool/MCP, Output DLP và chống lộ prompt hệ thống. |
| **S10** | Delivery & Observability | Ghi vết kiểm toán SHA-256 (fail-closed), lưu Trace X-Ray 11 bước (`observability/traces`), cập nhật chỉ số Prometheus (`pkg/metrics`) và trả kết quả kèm chẩn đoán. |

---

## 3. Luồng Nạp Tri Thức (Ingest Pipeline)

1. **Multipart Streaming Upload (`internal/httpapi/upload_stream.go`):** Đọc luồng trực tiếp với giới hạn dung lượng và semaphore chống quá tải (`429`), không nạp trùng toàn bộ tệp vào RAM.
2. **Tiered Parsing (`intelligence/rag/parse/`):** Phân tích PDF, DOCX, XLSX, PPTX, CSV, JSON, Markdown, TXT; tách tài liệu lỗi vào hàng đợi cách ly (`quarantine`).
3. **Sanitize & Prompt-Injection Defang:** Vô hiệu hóa chuỗi chỉ dẫn giả mạo nhúng trong tài liệu trước khi lưu chunk.
4. **BiTemporal Chunking & Audit (`intelligence/rag/chunk/`, `intelligence/rag/audit/`):** Gắn nhãn hiệu lực thời gian (`valid_from`/`valid_to`), giữ nguyên cấu trúc bảng và cấp chứng chỉ chất lượng chunk.
5. **Embedding & Persistence (`internal/store/pg/rag/`, `internal/store/pg/obs/`):** Tạo vector embedding theo batch (`EAIS_EMBED_BATCH`) và lưu xuống PostgreSQL (`pgvector` + `FORCE RLS`). Khi boot, `FailStaleIngestJobs` tự động đánh dấu thất bại các job treo quá 15 phút.

---

## 4. Luồng SQLGuard & Action Gate

- **4 lớp bảo vệ truy vấn DB (`pkg/sqlguard/`, `execution/nl2sql/`, `execution/dataguard/`):**
  1. Chính sách ghi (`read_only` hoặc `templated_with_approval`, cấm `DELETE` tuyệt đối).
  2. Khóa danh sách bảng cho phép (`allowed_tables`) và chặn cột nhạy cảm (`sensitive_columns`, kể cả bí danh `AS` và `SELECT *`).
  3. Phân tích Lexer/AST chỉ đọc và kiểm tra chi phí `EXPLAIN`.
  4. Thực thi trên kết nối `pgx.ReadOnly` với `statement_timeout`, từ chối tài khoản DB có quyền `rolsuper` hoặc `rolbypassrls`.
- **Hành động có kiểm soát (`execution/approvals/`, `internal/httpapi/handlers_confirm.go`):**
  - Mọi hành động thay đổi trạng thái đi qua **4-Eyes HITL Approval** (người tạo yêu cầu không thể tự duyệt) và/hoặc **One-Time Parameter-Bound ConfirmToken** ký HMAC-SHA256 gắn chặt bộ tham số thực thi.
  - Mọi webhook/HTTP outbound đi qua `pkg/safenet` chống SSRF.

---

## 5. Bảng Phụ Thuộc Một Chiều (DAG)

Được khóa tự động bởi `internal/gates/dag_gate_test.go` và `internal/gates/architecture_test.go`:

| Tầng | Được phép import | Cấm import |
|---|---|---|
| `pkg/*` | Go stdlib & thư viện bên thứ ba cần thiết | **Mọi package nội bộ** (`core/`, `data/`, `intelligence/`, `reliability/`, `observability/`, `execution/`, `plugins/`, `internal/` gồm `internal/store/`, `cmd/`, `evals/`) |
| `core/*` | Go stdlib, `pkg/*` | `data/`, `intelligence/`, `reliability/`, `observability/`, `execution/`, `plugins/`, `internal/` (gồm `internal/store/`), `cmd/`, `evals/` |
| Pure Domain (`core/contracts`, `core/decimal`, `core/policy`, `intelligence/router`, `intelligence/rag`, `data/sourceoftruth`) | Tầng dưới thuần | `github.com/jackc/pgx`, `database/sql`, `github.com/xuri/excelize`, `archive/zip` |
| `execution/*` | `pkg/*`, `core/*`, `data/*`, `intelligence/*`, `reliability/*`, `observability/*` | `github.com/jackc/pgx` trực tiếp (phải tiêm qua port interface, adapter nằm trong `internal/store/pg/`) |
| `internal/httpapi/` (gồm `httpx/`, `middleware/`) | `pkg/*`, `core/*`, domain layers & `internal/store/contracts/` | `github.com/jackc/pgx` và `internal/store/pg/*` trong mã production (khóa bởi `TestDAGHTTPAPIHasNoPGStoreImports`) |
| `cmd/eais/`, `internal/cli/`, `internal/runtime/` | Wiring & adapter CLI/runtime | `github.com/jackc/pgx` trực tiếp (SQL sống duy nhất trong `internal/store/pg/`) |
