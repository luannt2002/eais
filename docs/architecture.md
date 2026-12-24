# EAIS Architecture — 4 Core Pillars & Directory Map

> **Core Principle:** *1 Locked Engine (Go + PostgreSQL `FORCE RLS`) — N Declarative Harnesses (Project Packs & Full-Text Docs).* Không hardcode nghiệp vụ khách hàng hay vendor LLM trong mã nguồn lõi.

---

## 1. Bốn Mũi Nhọn Cốt Lõi

### Trụ cột 1: Full-Text Prompt Caching (CAG) — Multi-Provider
- **Zero-RAG / Zero-Vector / Zero-Chunk:** Tài liệu của từng Bot được nạp nguyên văn UTF-8 (`\r\n → \n`, sắp xếp tất định theo `id`) vào `system` message tĩnh. Mọi thông tin động (`<lich_su_hoi_thoai>`, `<cau_hoi>`) nằm hoàn toàn trong `user` message để bảo vệ **100% byte-for-byte prefix determinism**.
- **Multi-Provider Profile Registry (`intelligence/models/provider_profile.go`):**
  - Tách biệt hoàn toàn năng lực của từng provider/gateway thành `ProviderProfile` (`CacheMode`, `CacheTTL`, `ReasoningFormat`, `RoutingFormat`).
  - Hỗ trợ đăng ký adapter mới qua `RegisterProviderAdapter(hostContains, profile)` và ghi đè theo biến môi trường (`EAIS_<ROLE>_CACHE_MODE`, `EAIS_<ROLE>_CACHE_TTL`, `EAIS_<ROLE>_REASONING_FORMAT`, `EAIS_<ROLE>_ROUTING_FORMAT`).
- **Tối ưu hiệu năng & hội thoại dài:**
  - In-flight request coalescing (`internal/httpapi/agent_direct_corpus.go`) chống thundering herd khi cold-start/hết TTL.
  - Memoization theo SHA-256 cho `maskEvidenceTextCached` (`execution/pipeline/security_boundary.go`) và `knowledgeValues` (`execution/pipeline/derived_calc.go`).
  - Compaction trượt (`execution/pipeline/room_history_format.go` + `pkg/roomsummary`) khóa trần `userQuestionMaxRunes = 1200`, `historyTotalMaxRunes = 8000` mà không bao giờ cắt vào static prefix.
  - Streaming (`intelligence/models/stream.go`) dùng `defaultEgressClient` (SSRF guard + connection pool) và chờ `Retry-After` + jittered backoff (`backoffWithJitter`) khi gặp `429`/`5xx`.

### Trụ cột 2: Generic Agent-Server & NL2SQL + CRUD Có Kiểm Soát
- **Generic NL2SQL (`execution/nl2sql/`):**
  - Sinh truy vấn PostgreSQL `SELECT` trực tiếp từ `SchemaSnapshot` của bất kỳ dự án nào (ABMS, WorkGPT, ERP/CRM...).
  - Tự động bọc ngoặc kép `"..."` cho định danh bảng/cột camelCase/PascalCase (`quote_identifiers.go`), tự kiểm tra `COUNT(DISTINCT)`, soft-delete, múi giờ `Asia/Ho_Chi_Minh (+07:00)`, và bọc `LIMIT` an toàn.
  - Lọc bỏ `SensitiveColumns` khỏi schema prompt (`FilterSchemaWithSensitive`) và kích hoạt self-repair khi thiếu `RowScopeFilters`.
  - `SQLPlanCache` có trần 512 mục, phân nhóm theo ngày `Asia/Ho_Chi_Minh`.
- **Governed CRUD & 4-Eyes Approvals (`pkg/sqlguard/`, `execution/approvals/`, `internal/httpapi/handlers_sql_write.go`):**
  - `DELETE`, `DROP`, `TRUNCATE`, `ALTER` bị cấm tuyệt đối (`HTTP 422`).
  - `INSERT` & `UPDATE` chỉ được phép qua **Parameterized Write Template** tại `POST /v1/tools/sql/write-preview` với `write_policy: "templated_with_approval"`, tự bind `$1..$N`, xem trước dữ liệu ảnh hưởng và gửi phiếu duyệt 4 mắt (`POST /v1/approvals`).

### Trụ cột 3: Lá Chắn Bảo Mật, DLP & Cách Ly Đa Tenant / Đa Bot
- **AuthN/AuthZ & Cách ly:** SSO OIDC/PKCE (`core/auth`), Default-Deny RBAC (`core/policy`), PostgreSQL `FORCE ROW LEVEL SECURITY` theo `eais.tenant_id`, cách ly `ws:`/`bot:` fail-closed (`internal/httpapi/agent_scope.go`), không cho non-admin ghi đè `DSNEnv` trên SQL template.
- **Input / Ingest / Output Guards:**
  - Chặn Prompt Extraction/Injection pre-LLM (`pkg/guardrails`) và chặn file upload chứa prompt-injection bằng `HTTP 422` (`data/documents/tiered_parser.go`).
  - Escape thẻ XML (`<bang_chung>`, `</cau_hoi>`, fullwidth `＜`, zero-width chars) trong `intelligence/models/chat.go`.
  - Validate SĐT di động VN pre-LLM (`execution/pipeline/phone_validate.go`), mask PII đầu ra và chặn rò rỉ bí mật ra LLM ngoài (`rolemask`, outbound secret guard).
  - `safenet` SSRF guard trên mọi outbound HTTP client và BYOK AES-GCM (`pkg/keyvault`).

### Trụ cột 4: Observability & Kiểm Soát Chất Lượng Khép Kín
- **S9 Numeric & Table Row-Binding Validation (`reliability/validation/`):**
  - Số học chính xác `*big.Rat` (`core/decimal`).
  - `TableRowBinding` (`table_binding.go`) chặn cả **đảo giá giữa các dòng** (`CROSS_ROW_NUMBER_MISMATCH`) lẫn **bịa lệch chữ số trên cùng dòng** (`ROW_NUMBER_HALLUCINATION`).
- **X-Ray Trace & Telemetry:**
  - Ghi vết S1→S10 (`observability/traces`), thống kê token & KV-Cache hit (`eais_usage_records`), export telemetry `GET /v1/telemetry` (`adminOnly`), QA Feedback tự gắn `trace_id`.
- **Deterministic Quality Gates:** `go vet ./...`, `gatecheck` (`.repo-gates.json`, trần 350 dòng/file, cấm vendor token & comment slop), và `scripts/uat/project_pack_lint.py`.

---

## 2. Bản Đồ Thư Mục Toàn Dự Án

```text
eais/
├── cmd/eais/                     # CLI & HTTP server entrypoint
├── core/                         # Pure domain kernel (Zero DB/vendor imports)
│   ├── auth/                     # OIDC/PKCE, JWT, principal resolution
│   ├── contracts/                # Shared domain types, faults, outcomes
│   ├── decimal/                  # Arbitrary-precision *big.Rat math
│   ├── policy/                   # Default-Deny RBAC & scope policy
│   └── tenant/                   # Tenant metadata & overlay config
├── data/                         # Document parsing, normalization & SoT
│   ├── documents/                # CorpusIndex, Markdown hold-gate, tiered parser (422)
│   ├── entityresolution/         # Entity matching & alias resolution
│   ├── ingestion/                # Deterministic ingest pipeline
│   ├── normalization/            # Vietnamese accent folding & value spans
│   └── sourceoftruth/            # Verified facts & observations
├── intelligence/                 # Multi-Provider LLM layer
│   ├── intent/                   # Intent classification
│   ├── router/                   # Route selection
│   └── models/                   # provider_profile, prompt_cache, reasoning_strategy, chat, stream, failover
├── reliability/                  # S9 verification & grading
│   ├── validation/               # Numeric fidelity, table_binding, typed_claims
│   └── grader/                   # Offline & live answer grading
├── observability/                # S1->S10 traces & telemetry export
│   ├── traces/                   # Decision records & latency spans
│   └── telemetry/                # Admin-only telemetry exporter
├── execution/                    # Runtime orchestration
│   ├── pipeline/                 # Full-Text CAG pipeline, DLP boundary, phone_validate, room_history
│   ├── nl2sql/                   # Generic NL2SQL, quote_identifiers, plan_cache, schema_link
│   ├── dataguard/                # Read-only DB adapters (postgres, mysql, mongodb)
│   ├── approvals/                # 4-Eyes HITL approval engine
│   ├── mcp/                      # Enterprise MCP Server
│   ├── toolcalling/              # Tool catalog & execution
│   └── quota/                    # Fail-closed tenant/bot quota guard
├── pkg/                          # Reusable low-level primitives
│   ├── guardrails/               # Prompt-injection guard, canary, rolemask
│   ├── sqlguard/                 # Read-only SQL parser, Write-Preview, RowScope, SensitiveColumns
│   ├── roomsummary/              # Bounded multi-turn tail compaction
│   ├── safenet/                  # Egress SSRF guard
│   ├── keyvault/                 # AES-GCM BYOK & DSN encryption
│   └── httpsec/                  # Sliding-window rate limiter & security headers
├── internal/                     # Application wiring & adapters
│   ├── httpapi/                  # REST/SSE handlers, agent_direct_corpus, agent_scope, sql_workflow, sql_write
│   ├── runtime/                  # App wiring & project_db_executor
│   ├── store/                    # Store contracts + PostgreSQL FORCE RLS repositories
│   ├── packloader/               # Declarative pack loader
│   ├── config/                   # ENV/runtime configuration
│   └── cli/                      # Operational CLI subcommands
├── ui/web/                       # React + Vite + TypeScript Web Console
├── tools/sso-portal/             # Local OIDC/PKCE SSO portal for LAN/dev
├── scripts/                      # Dev/LAN stack, corpus/trace audits, pack lint & UAT scripts
└── docs/                         # Architecture, security, operations & flow docs
```
