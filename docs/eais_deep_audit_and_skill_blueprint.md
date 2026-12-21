# Final Technical Audit & Architecture Flow: `luannt2002/eais`

> **Trạng thái hiện tại (sau 6 đợt harden `5a5afde` → `8f62507`):**
> Toàn bộ lỗ hổng **CRITICAL / HIGH** về bảo mật DB, phân quyền, upload OOM/DoS, cache poisoning, eval tự chấm đậu và hiệu năng nền tảng đã được vá, kiểm chứng bằng `go test -count=1 ./...`, `gatecheck`, `agents_gate.py`, và test **Live thật** trên PostgreSQL + `c1-database` + `openrouter/free`.

---

## 1. Luồng Xử Lý Thực Tế Của `eais` (Sau Khi Harden)

### A. Luồng Hỏi Đáp (`POST /v1/ask` & `POST /v1/ask/stream`)
```text
[Client / Scoped API Key / SSO JWT]
        │
        ▼
[Middleware Auth & Scope] (internal/httpapi/middleware.go)
  - Scoped Bot API Key khóa cứng `workspace_id` + `agent_id` (0004_scoped_agent_key_lookup.sql)
  - Chặn `X-Workspace-Hint` vượt rào workspace; hỗ trợ `ORG_HIERARCHY` qua `LookupMemberOrgPath`
  - `humanAdminOnly` chặn token AI Agent ủy quyền (`pr.IsDelegated()`) thao tác quản trị
        │
        ▼
[Pre-LLM Pipeline S0 → S7]
  - S0: Media capability gate + Base64 DecodedLen pre-check (chống Memory DoS) + Prompt Injection / DLP scrub
  - S1–S3: Normalize exact `*big.Rat` + Cached Entity `CompiledIndex` (fingerprint cache, max 64)
  - S4–S6: Exact RAG Cache kiểm tra TRƯỚC khi quét lexical/embedding (`intelligence/rag/semantic.go`)
           → Visibility/ACL + BiTemporal pre-filter → Hybrid BM25 + `pgvector` + RRF → CRAG
  - S7: Context Assembly + Delimiter XML escaping (`<bang_chung>`, fullwidth/zero-width)
        │
        ▼
[Tầng LLM S8] (intelligence/models/)
  - Zero heavy SDK (stdlib HTTP + `safenet` SSRF)
  - `TieredGateway` (Fast → Strong cascade khi S9 phát hiện lỗi), `FailoverGateway` (`BYOKStrict`),
    `AdaptiveLatencyRouter`, `HedgedGateway`, và `StreamGenerate` (SSE token streaming thật, `sharedStreamClient`)
        │
        ▼
[Post-LLM S9 → S10]
  - S9: Exact `*big.Rat` numeric fidelity + `CROSS_ROW_NUMBER_MISMATCH` + Two-Stage DLP
        (Luhn checksum cho thẻ 16 số + Shannon Entropy cho secret) + Prompt-leak check
  - S10: Fail-closed Trace persistence ("không lưu được trace thì không trả kết quả"),
         Deep recursive trace redaction, `BlockMonitor` scrub PII & ghi disk ngoài mutex,
         Bounded `TenantRegistry` (max 1000 tenants)
```

### B. Luồng Upload & Ingest (`POST /v1/ingest/upload`)
```text
[HTTP Request]
  1. Global Concurrency Semaphore (`upload_stream.go`, max 4 đồng thời → vượt ngưỡng trả 429 ngay)
  2. Per-Tenant Mutex (`tmu`, chuyển quyền `Unlock()` + `recover()` vào goroutine khi `?async=true`)
  3. Streaming Multipart (`r.MultipartReader()` + `io.CopyBuffer` 32KB thẳng ra temp file trên đĩa,
     tự xóa `Cleanup()`, chặn 413 ngay khi vượt 20MB — không còn double-buffer 40MB trong RAM)
  4. `PdfToText` giới hạn cả `stdout` (32MB) và `stderr` (`limitedBuffer` 64KB) + `QualityGate`
```

### C. Luồng Project DB Agent, SQLGuard & MCP (`POST /v1/tools/sql/plan`, `POST /v1/mcp`)
```text
[User / AI Agent]
  1. MCP `InputSchema` runtime validation (`execution/mcp/schema_validate.go`)
  2. Chặn `isForbiddenPlatformEnv` (`EAIS_PG_DSN`, `EAIS_PG_ADMIN_DSN`, `EAIS_BYOK_KEK*`...)
     + Non-admin không được ghi đè `pack.AllowedTables` / `pack.DSNEnv`
  3. `EAIS_BLOCK_PRIVATE_DB_DSN=true`: chặn kết nối DB nội bộ/metadata khi deploy Cloud
  4. `sqlPlanCache` chỉ bật khi `len(rowScopeFilters) == 0` (chống cache poisoning vượt row-scope)
  5. `VerifyRowScope` chặn synthetic `VALUES` CTE & nested subqueries; `templates.go` parse chặt date/timestamp
  6. `acquireReadOnlyPool` (`pgxpool` cache, eviction đóng pool ngoài lock, `maxReturnedReadOnlyRows=10000`)
     + kiểm `rolsuper`/`rolbypassrls` runtime + `ValidateExplainPlanJSON` (`Total Cost` & `Plan Rows` guard)
  7. Approval SQL ghi (`handlers_approvals.go`): đối chiếu chéo `SQLPack`, case-insensitive self-approval
     check (`approvals.ValidateDecision`), full UUID, luôn từ chối `BYPASSRLS`
```

---

## 2. Tổng Hợp 6 Đợt Harden Đã Hoàn Tất Trên `main`

| Commit | Trọng tâm đã giải quyết |
|---|---|
| `5a5afde` | Vá migration `0003` fresh DB, `pgxpool` read-only + `EXPLAIN` cost guard, `VerifyRowScope` CTE/subquery, `dataguard` write/MySQL/Mongo, 4-Eyes case-insensitive + UUID, `pre_llm_guards` PII, `dedup` eviction, `failover` provider collision, `verify.sh` path. |
| `3f2879e` | Chặn `semantic_verifier.go` tự chấm đậu khi `AnswerRunner == nil`, bỏ bare `\b0\d{11}\b` DLP, tách `compile_error` trong `mutation_check.py`, kiểm chứng Live thật với `openrouter/free` + `c1-database`. |
| `83af13e` | Thêm SSE Token Streaming thật (`chat_stream.go`), Live Adversarial LLM Redteam (`live_redteam.go`), cập nhật test fail-closed trung thực (`57/57` packages PASS). |
| `f321e28` | Thêm Two-Stage DLP (`isValidLuhn` + `hasSecretEntropy`), MCP `InputSchema` runtime validation (`schema_validate.go`), giới hạn `TenantRegistry` (max 1000). |
| `0486bc0` | Chặn `dsn_env` trỏ biến nội bộ, đối chiếu Approval với `SQLPack` + cấm `BYPASSRLS`, khóa `sqlPlanCache` theo `rowScope`, fail-closed `tenantProvision`, sửa async upload mutex race, Base64 pre-check, `BlockMonitor` scrub PII ngoài lock, `semantic_verifier` không nuốt lỗi retrieval, `shlex.quote` SSH `psql`, `sharedStreamClient`. |
| `f3215d5` & `8f62507` | Chuyển upload sang `MultipartReader` streaming + Global Semaphore `429` + giới hạn `stderr` `pdftotext`; khóa Scoped Bot API Key (`0004_scoped_agent_key_lookup.sql`), thêm `EAIS_BLOCK_PRIVATE_DB_DSN`, đẩy RAG Exact Cache lên đầu `hybrid()`, cache `CompiledIndex` cho Entity Resolution. |

---

## 3. Nợ Kiến Trúc Còn Lại (Phạm Vi Tái Cấu Trúc / Tách Skill)

1. **Nối `StreamGenerate` vào `POST /v1/ask/stream`:** `chat_stream.go` đã chạy live nhưng handler `/v1/ask/stream` vẫn đang trả kiểu batch rồi cắt chunk.
2. **Dọn Dead Code (0 production caller):** `platform/multidb`, `execution/workflow`, `reliability/guard/moderation.go`, `intelligence/models/prompt_cache.go`, `image_gen_harness.go`, `vision_harness_pipeline.go`, `evals/rag/ragas_metrics.go`, `evals/redteam/pairwise_judge.go`.
3. **Domain Leakage & Schema Trùng Lặp:**
   - [pre_llm_guards.go](file:///home/luannt/application/opensource/eais/core/pipeline/pre_llm_guards.go) vẫn gắn regex sales-bot theo cờ `DocsOnly`.
   - `0001_schema.sql` còn 3 bảng audit và 2 bảng vector song song.
   - `platform/httpsec/ratelimit.go` & `execution/quota/meter.go` vẫn lưu state trong RAM tiến trình (chưa đồng bộ đa replica).
4. **Rút Bộ Skill Public Gọn Nhẹ (`ai-prod-control-skill`):** Đóng gói 4 trụ giá trị đã kiểm chứng (`safenet`, `pgcheck` + `EXPLAIN` guard, `numericguard` `*big.Rat` + Luhn/Entropy DLP, `statgate` G7 Wilson/McNemar) thành `SKILL.md` + `references/` + `< 1.000` dòng Go mẫu để dùng cho mọi dự án AI mới.
