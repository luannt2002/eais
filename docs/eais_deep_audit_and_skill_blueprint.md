# Deep Code Audit `luannt2002/eais` & Blueprint Rút Giá Trị Thành Public Skill

Báo cáo này được tổng hợp từ **3 subagent đọc trực tiếp mã nguồn `.go`, `.sql`, `.py`, `.sh`, `.json`** trên toàn bộ repo [/home/luannt/application/opensource/eais](file:///home/luannt/application/opensource/eais) (không dựa vào README).

> [!IMPORTANT]
> **Kết luận tổng quan:** `eais` có **nhiều viên ngọc kỹ thuật (production engineering patterns) rất giá trị** — xứng đáng rút ra làm bộ Skill & Reference Kit dùng cho mọi dự án AI. Tuy nhiên, do dự án phình quá nhanh (`153,697` dòng Go), nó đồng thời chứa **các lỗ hổng bảo mật thật**, **code "sân khấu" (viết xong có unit test nhưng 0 caller trên production)**, và **eval tự khen mình**.

---

## Phần 1: Toàn Bộ Giá Trị THẬT & Đáng Rút Ra Của `eais`

### 1. LLM Gateway & Resilience (Không kéo SDK nặng, stdlib Go thuần)
- **Validator-Driven FrugalGPT Cascade** ([tiered_gateway.go](file:///home/luannt/application/opensource/eais/intelligence/models/tiered_gateway.go#L24-L78), [execute_knowledge.go](file:///home/luannt/application/opensource/eais/core/pipeline/execute_knowledge.go#L131-L164)): Định tuyến câu hỏi đơn giản sang model `Fast`; nếu **hậu kiểm S9** phát hiện vi phạm grounding/citation/leak thì tự động leo thang (`ForceStrong = true`) sang model mạnh rồi kiểm lại, cuối cùng mới fallback sang trích xuất nguyên văn.
- **Composable Resilience Stack** ([failover.go](file:///home/luannt/application/opensource/eais/intelligence/models/failover.go#L40-L179), [adaptive_router.go](file:///home/luannt/application/opensource/eais/intelligence/models/adaptive_router.go#L16-L110), [hedged.go](file:///home/luannt/application/opensource/eais/intelligence/models/hedged.go#L10-L82)):
  - `ProviderCircuitBreaker` có cờ `BYOKStrict` (tenant mang key riêng không bao giờ bị failover nhầm sang key hệ thống).
  - `AdaptiveLatencyRouter` dùng EWMA (`alpha=0.25`) kết hợp trọng số và trạng thái breaker.
  - `HedgedGateway` bắn request dự phòng sau `HedgeDelay`, hủy bên thua bằng child context, dùng channel buffer cap 2 chống leak goroutine.
- **Hardened HTTP Caller & Delimiter Escaping** ([caller.go](file:///home/luannt/application/opensource/eais/intelligence/models/caller.go#L37-L176), [chat.go](file:///home/luannt/application/opensource/eais/intelligence/models/chat.go#L79-L90)): Gắn SSRF client mặc định (`MaxRedirects: 0`), giới hạn `io.LimitReader`, xóa credential trên `*url.Error`, parse `Retry-After` + Gemini `retryDelay`, và escape thẻ XML `<bang_chung>` kèm ký tự fullwidth (`\uFF1C`) & zero-width (`\u200B-\u200D`).

### 2. Bảo Mật Hệ Thống, DB Least-Privilege & Workflow Bền Vững
- **SSRF Defense-in-Depth chống DNS Rebinding (TOCTOU)** ([transport.go](file:///home/luannt/application/opensource/eais/platform/safenet/transport.go#L34-L40), [ipguard.go](file:///home/luannt/application/opensource/eais/platform/safenet/ipguard.go#L19-L49)): Hook thẳng `net.Dialer.Control` để kiểm tra IP ngay trước syscall `connect()`, chuẩn hóa `Unmap()` (chặn `::ffff:127.0.0.1`), chặn userinfo `user:pass@host`, re-validate mọi redirect hop và bóc `Authorization`/`Cookie` khi đổi host.
- **Anti-Superuser / Anti-BYPASSRLS Runtime Gate** ([schema_introspect.go](file:///home/luannt/application/opensource/eais/platform/pgstore/schema_introspect.go#L96-L119)): Khi mở kết nối DB, tự truy vấn `pg_catalog.pg_roles` và **từ chối chạy ngay lập tức** nếu DB user có quyền `rolsuper` hoặc `rolbypassrls`. Mọi truy vấn đọc đều bọc `pgx.TxOptions{AccessMode: pgx.ReadOnly}` + `statement_timeout=10000`.
- **Transaction-Scoped RLS + Migration Lock** ([tenanttx.go](file:///home/luannt/application/opensource/eais/platform/pgstore/tenanttx.go#L10-L24), [migrate.go](file:///home/luannt/application/opensource/eais/platform/pgstore/migrate.go#L28-L115)): Gắn `set_config('eais.tenant_id', $1, true)` trong từng transaction kèm `FORCE ROW LEVEL SECURITY`; migration khóa bằng `pg_advisory_lock` + kiểm checksum SHA-256 chống sửa/đổi tên file đã chạy.
- **Versioned Envelope Encryption + Secret Scrubbing** ([envelope.go](file:///home/luannt/application/opensource/eais/platform/keyvault/envelope.go#L27-L144)): AES-256-GCM định dạng `v<ver>:<nonce>:<ct>:<tag>` hỗ trợ xoay key không downtime, gắn `tenantID|keyID|provider` vào AAD chống tráo ciphertext giữa các tenant, và lọc secret khỏi chuỗi lỗi upstream.
- **Durable DAG Pause/Resume + Idempotency + Panic-Safe Tool Dispatch** ([checkpoint.go](file:///home/luannt/application/opensource/eais/execution/workflow/checkpoint.go#L8-L46), [idempotency.go](file:///home/luannt/application/opensource/eais/execution/discrepancy/idempotency.go#L11-L44), [dispatcher.go](file:///home/luannt/application/opensource/eais/execution/toolcalling/dispatcher.go#L57-L139)): Tạm dừng workflow tại nút cần duyệt và serialize checkpoint xuống DB; idempotency ledger từ chối nếu trùng `command_id` nhưng lệch payload fingerprint; tool dispatcher chạy song song có `recover()` + `jsonrepair.go` sửa JSON lỗi của LLM.
- **Delegated AI Agent vs Human Privilege Boundary** ([middleware.go](file:///home/luannt/application/opensource/eais/internal/httpapi/middleware.go#L152-L160)): `humanAdminOnly` / `requireHumanCap` chặn cứng token ủy quyền của AI Agent (`pr.IsDelegated()`) không được thực hiện các thao tác quản trị (tạo/xóa key, sửa workspace).

### 3. RAG Chất Lượng Cao & Hậu Kiểm Đầu Ra Tất Định (S9)
- **Exact `*big.Rat` Numeric Fidelity & Dimensional Equation Check** ([numeric.go](file:///home/luannt/application/opensource/eais/reliability/validation/numeric.go#L19-L54), [kinds_calc.go](file:///home/luannt/application/opensource/eais/reliability/validation/kinds_calc.go#L51-L97)): Đối chiếu mọi con số trong câu trả lời với bằng chứng bằng số hữu tỷ chính xác `*big.Rat` (không lỗi làm tròn float64), kiểm lại phép tính inline `A * B = C` kể cả quy đổi đơn vị.
- **Table Cross-Row Misattribution & Typed Claims** ([table_binding.go](file:///home/luannt/application/opensource/eais/reliability/validation/table_binding.go#L26-L74), [typed_claims.go](file:///home/luannt/application/opensource/eais/reliability/validation/typed_claims.go#L15-L43)): Phát hiện LLM lấy tên dòng A ghép với số tiền của dòng B trong bảng Markdown (`CROSS_ROW_NUMBER_MISMATCH`); tách `ClaimEvidence` và `ClaimExpert` (cấm chuyên gia tự bịa con số).
- **Visibility-Scoped Vietnamese Diacritics & Ingest Quality Gate** ([diacritics.go](file:///home/luannt/application/opensource/eais/intelligence/rag/diacritics.go#L40-L153), [quality_gate.go](file:///home/luannt/application/opensource/eais/intelligence/rag/quality_gate.go#L19-L231)): Khôi phục dấu tiếng Việt 0-LLM chỉ dựa trên bigram của **tài liệu mà user có quyền xem** (không rò rỉ từ vựng tài liệu mật); chặn nạp PDF scan chưa OCR, bảng Markdown vỡ, và phát hiện mất cột so với bản tài liệu cũ.
- **Prompt-Leak Defense & Anti-Spoofing Ingress** ([prompt_leak.go](file:///home/luannt/application/opensource/eais/reliability/guard/prompt_leak.go#L64-L267), [speaker.go](file:///home/luannt/application/opensource/eais/core/pipeline/ingress/speaker.go#L8-L98)): Kết hợp canary token + phát hiện trích xuất + đối chiếu verbatim `>=12` từ bằng inverted index; bóc thẻ `[người N]` giả mạo trong chat nhóm.

### 4. Statistical Evals, Trace Redaction & Structural CI Gates
- **G7 Statistical Release Gate & Position-Bias-Free Judge** ([release_gate.go](file:///home/luannt/application/opensource/eais/evals/release_gate.go#L105-L203), [pairwise_judge.go](file:///home/luannt/application/opensource/eais/evals/redteam/pairwise_judge.go#L12-L23)): Bắt buộc `k >= 3` lẻ, nhóm an toàn phải pass `100%` tất cả các lần chạy (không lấy trung vị), tính Wilson 95% CI + McNemar chính xác (`min_discordant=10`), và chấm A/B đảo chiều chống thiên vị vị trí.
- **Deep Trace Redaction + Budget Degradation + Fail-Closed Audit** ([redact.go](file:///home/luannt/application/opensource/eais/observability/traces/redact.go#L13-L265), [handlers_query.go](file:///home/luannt/application/opensource/eais/internal/httpapi/handlers_query.go#L273-L296)): Tự mở JSON lồng trong string để che secret, cắt gọn trace theo thứ tự ưu tiên khi vượt ngân sách (`_degraded: true`), và áp dụng luật **"không lưu được trace thì không trả kết quả"** (`context.WithoutCancel` + 3 lần retry).
- **Structural AST & Anti-Greenwash CI Gates** ([.repo-gates.json](file:///home/luannt/application/opensource/eais/.repo-gates.json#L42-L98), [check_skip_tests.py](file:///home/luannt/application/opensource/eais/scripts/ci/check_skip_tests.py#L103-L122), [agents_gate.py](file:///home/luannt/application/opensource/eais/scripts/ci/agents_gate.py#L45-L52)): Cấm field `tenant` / `Principal` trong HTTP request DTO (chống spoofing ngay lúc compile), cấm `os.Getenv` trong domain, chặn `t.Skip()` không phép + chặn allowlist cũ thối, kiểm mọi đường dẫn file trong docs có tồn tại thật không.

---

## Phần 2: Phản Biện Ngược — Toàn Bộ Lỗ Hổng, Bug Thật & Code "Sân Khấu"

### 1. `[CRITICAL / HIGH]` Lỗ hổng bảo mật & Bug chết người

| Mức độ | Vị trí | Vấn đề thực tế trong code |
|---|---|---|
| **CRITICAL** | [0003_workspaces_and_agents.sql](file:///home/luannt/application/opensource/eais/db/migrations/0003_workspaces_and_agents.sql#L1-L83) vs `0001_schema.sql` | **Crash ngay khi migrate DB mới:** `0001` đã tạo 4 bảng workspace/agent với cột `sso_sub`, `source_type`; `0003` chạy `CREATE TABLE IF NOT EXISTS` (no-op) rồi tạo index trên cột `subject` và `kind` **không tồn tại**. |
| **HIGH** | [row_scope.go](file:///home/luannt/application/opensource/eais/execution/sqlguard/row_scope.go#L23-L64) | **Vượt rào `VerifyRowScope` bằng CTE/Alias:** Chỉ kiểm tra `WHERE` tầng ngoài và cắt bỏ alias bảng (`lhs[idx+1:]`). Một CTE `WITH fake(tenant_id) AS (VALUES ('t1')) SELECT o.* FROM orders o, fake f WHERE f.tenant_id = 't1'` lọt qua kiểm duyệt và đọc toàn bộ bảng `orders`. |
| **HIGH** | [schema_introspect.go](file:///home/luannt/application/opensource/eais/platform/pgstore/schema_introspect.go#L273-L283) | **Thiếu Cost Guard thật:** `ExplainReadOnly` chạy `EXPLAIN (FORMAT JSON)` nhưng **vứt bỏ kết quả** (`_, err := tx.Exec(...)`), không hề kiểm `Total Cost` hay `Seq Scan`. |
| **HIGH** | [templates.go](file:///home/luannt/application/opensource/eais/execution/sqlguard/templates.go#L58-L88), [workflow_helpers.go](file:///home/luannt/application/opensource/eais/execution/sqlguard/workflow_helpers.go#L130-L132) | **Bề mặt SQL Injection:** `RenderTemplateSQL` dùng `strings.ReplaceAll` thay vì bind param; `date` chỉ kiểm tra 10 ký tự đầu (`val[:10]`); `lookupEntityCandidates` nối trực tiếp chuỗi vào `ILIKE '%%%s%%'`. |
| **HIGH** | [write_guard.go](file:///home/luannt/application/opensource/eais/execution/dataguard/write_guard.go#L73-L111), [mysql/driver.go](file:///home/luannt/application/opensource/eais/execution/dataguard/mysql/driver.go#L85-L96), [mongodb/driver.go](file:///home/luannt/application/opensource/eais/execution/dataguard/mongodb/driver.go#L25-L173) | **`dataguard` đa DB có lỗ hổng lớn:** Write guard chỉ kiểm `strings.Contains(low, " where ")` (lọt `WHERE 1=1`); MySQL dùng chung lexer Postgres (không hiểu comment `#` và `/*!50000 */`); MongoDB cho phép `$lookup` ở stage sau vượt qua `$match` ở stage 0. |
| **MEDIUM** | [governance_store.go](file:///home/luannt/application/opensource/eais/platform/pgstore/governance_store.go#L129) | **Vượt rào 4-Eyes Approval:** Bản Postgres so sánh `approverID == rec.RequestedBy` phân biệt hoa/thường (`"Alice"` tự duyệt được yêu cầu của `"alice"`), và cắt ngắn approval ID còn 8 ký tự hex (32-bit, dễ trùng). |
| **MEDIUM** | [schema_introspect.go](file:///home/luannt/application/opensource/eais/platform/pgstore/schema_introspect.go#L266-L332), [ask.go](file:///home/luannt/application/opensource/eais/core/pipeline/ask.go#L147-L149), [dedup.go](file:///home/luannt/application/opensource/eais/core/pipeline/ingress/dedup.go#L43-L52) | **Lỗi hiệu năng & vận hành:** `ReadOnlySQLRunner` mở/đóng kết nối `pgx.ConnectConfig` mới cho **mỗi câu query** (không pool); `Ask.Handle` build lại toàn bộ Entity Index mỗi request; `Deduper` gọi `clear(d.seen)` xóa sạch 100% cache khi đầy; `pre_llm_guards.go:36` ghi raw text chưa che PII vào decision log; `FailoverGateway` ghi đè backend nếu trùng tên `Provider`. |

### 2. `[THEATER]` Code "Sân Khấu" & Eval Tự Khen Mình
- **0 production callers (viết xong để đó):**
  - Toàn bộ hệ thống Prompt Caching ([prompt_cache.go](file:///home/luannt/application/opensource/eais/intelligence/models/prompt_cache.go#L10-L159)) — không có bất kỳ nơi nào gọi trên production.
  - `intelligence/models/` **không hề có token streaming** (`chat.go:215` & `messages_http.go:67` đều chặn bằng `io.ReadAll`).
  - `RRFRoundRobin`, `ConvexFusion`, `RetrievalFlight` (`singleflight` cho RAG cache), `CliffDetectFilter` đều có **0 caller** trong luồng chạy thật.
- **Eval & Redteam giả / tự chấm đậu:**
  - [redteam.go](file:///home/luannt/application/opensource/eais/evals/redteam/redteam.go#L29-L85): Không gọi LLM hay HTTP nào — chỉ là 6 unit test gọi thẳng hàm nội bộ trên chuỗi tiếng Anh cố định.
  - [semantic_verifier.go](file:///home/luannt/application/opensource/eais/evals/rag/semantic_verifier.go#L158-L247): Khi không nối LLM (`AnswerRunner == nil`), code **tự bịa ra `outcome = "ANSWERED"`**, tự băm SHA-256 không khóa rồi tự kiểm chứng lại chính hash đó, và báo **`ReadyForProd = true`**.
  - [failure_probes.go](file:///home/luannt/application/opensource/eais/evals/rag/failure_probes.go#L39-L42): Để trống `ExpectedSubstrings = nil` nên mọi probe đều tự động PASS miễn là có bất kỳ chunk nào trả về.
- **CI script bị gãy sẵn:** [verify.sh](file:///home/luannt/application/opensource/eais/scripts/ci/verify.sh#L65) trỏ nhầm vào đường dẫn không tồn tại reliability/validation/dlp.go (file thật ở [dlp.go](file:///home/luannt/application/opensource/eais/reliability/guard/dlp.go)), khiến `--full` chắc chắn fail; `mutation_check.py` dùng `str.replace` thay vì AST nên lỗi biên dịch cũng bị tính thành "mutant bị tiêu diệt" (thổi phồng kill rate).

### 3. `[OVER-ENGINEERING]` Hardcode & Bảo Trì Nặng
- **Sales-bot hardcode ngay trong `core/pipeline`:** [pre_llm_guards.go](file:///home/luannt/application/opensource/eais/core/pipeline/pre_llm_guards.go#L13-L60) chứa cứng câu trả lời bán hàng tiếng Việt (`"Dạ, em đã ghi nhận..."`) và regex SĐT/chốt đơn — phá hỏng các bot HR/IT/Nội bộ.
- **DLP dương tính giả cao:** [dlp.go](file:///home/luannt/application/opensource/eais/reliability/guard/dlp.go#L28) dùng `\b0\d{11}\b` sẽ che nhầm mọi mã đơn hàng / mã vận đơn 12 số bắt đầu bằng `0`.
- **Heuristic tiếng Việt quá cứng & dễ gãy:** `question_split.go` cắt trên mọi dấu `,` và chữ `"và"`; `intent/classify.go` hardcode hàng chục luật ngữ pháp riêng của 1 bài toán cụ thể; `sqlguard` nhúng cứng teencode `hnay`/`hqua` và múi giờ `+07` ngay trong gói bảo mật.
- **Trùng lặp schema:** 3 bảng audit chồng chéo (`eais_audit_log`, `eais_audit_chain`, `eais_audit_logs`) và 2 bảng vector song song.

---

## Phần 3: Blueprint Rút Toàn Bộ Giá Trị Thành 1 Repo Skill Public

Mục tiêu: Biến **toàn bộ tinh hoa Phần 1** (đã vá sạch các lỗ hổng ở Phần 2) thành **1 repo Skill công khai** (vd: `ai-prod-control-skill`) mà bất kỳ dev nào cũng có thể cài vào Claude Code / Cursor / Codex / Antigravity để **áp dụng vào dự án AI của họ** hoặc **audit dự án AI đang chạy**.

### Cấu trúc thư mục đề xuất (Gọn, Sạch, Không Bloat)

```text
ai-prod-control-skill/
├── SKILL.md                          # Luật định tuyến & quy trình 4 bước (Audit / Design / Harden / Verify)
├── references/
│   ├── 01-llm-gateway-resilience.md  # Zero-SDK HTTP caller, Tiered Cascade + Validator Escalation, Circuit Breaker + BYOKStrict, Hedged calls
│   ├── 02-db-and-ssrf-safety.md      # Defense-in-depth 3 lớp (DB role check chống rolsuper/BYPASSRLS, AST/Prepared Statement, EXPLAIN Cost Guard, SSRF Dialer.Control)
│   ├── 03-post-llm-guardrails.md     # Exact decimal verification, Cross-row table check, Prompt-leak canary/verbatim, Reasoning-tag strip, Safe DLP
│   ├── 04-rag-and-context.md         # Pre-filter visibility/RLS trước khi score, Scoped semantic cache, Ingest quality gate, Corpus-grounded diacritics
│   └── 05-evals-and-audit.md         # G7 Statistical Gate (k>=3, all-pass safety, Wilson CI, McNemar), Position-bias-free judge, Fail-closed trace redaction, Anti-greenwash CI
├── audit/
│   └── checklist-ai-prod.md          # Checklist 20 điểm soi nhanh mọi repo AI (phát hiện fake evals, raw SQL inlining, missing EXPLAIN, superuser DSN, unwired dead code...)
└── examples/
    └── go-primitives/                # < 1.000 dòng Go sạch, 0 external AI SDK, chạy `go test ./...` xanh 100%:
        ├── safenet/                  # Rút sạch từ platform/safenet (SSRF Dialer.Control)
        ├── pgcheck/                  # Rút sạch anti-rolsuper/rolbypassrls + ReadOnly tx + EXPLAIN cost check (đã fix!)
        ├── numericguard/             # Rút sạch *big.Rat numeric fidelity + table cross-row check
        └── statgate/                 # Rút sạch G7 Wilson/McNemar + pairwise judge
```

### Quy tắc "Vàng" khi viết Skill này (tránh lặp lại vết xe đổ của `eais`)
1. **Không bê code sân khấu sang:** Chỉ đưa vào `examples/` những primitive **chạy thật, ngắn gọn, có unit test chứng minh** — bỏ sạch `prompt_cache.go` chưa nối, bỏ sạch fake redteam, bỏ sạch hardcode tiếng Việt.
2. **Mỗi nguyên lý đều đi kèm 1 "Anti-Pattern cảnh báo":** Ví dụ khi dạy về `RowScope` hoặc `EXPLAIN`, ghi rõ ngay bài học xương máu đã audit được từ `eais` (chặn CTE alias bypass, phải parse JSON output của `EXPLAIN` chứ không `_, err := tx.Exec`, cấm `strings.ReplaceAll` cho SQL template).
3. **Làm chậm mà chắc — mỗi tuần rút đúng 1 file reference + 1 gói `examples/` nhỏ** song song với việc học **Stanford CS329Z**.

---

## Phần 4: Kết Quả Re-Audit Sau Khi Vá & Kiểm Chứng Live (2026-12-21)

### 1. Các hạng mục đã vá xong & kiểm chứng thực tế
- **CRITICAL / HIGH / MEDIUM (commit `5a5afde`):**
  - Migration `0003_workspaces_and_agents.sql`: đã chạy thực tế `0001` → `0003` trên PostgreSQL 16 + `pgvector` sạch (`eais_live_test`) → **PASS (`ON_ERROR_STOP=1`)**.
  - `pgstore`: `ReadOnlySQLRunner` chuyển sang `pgxpool` cache; `ExplainReadOnly` parse JSON thật (`ValidateExplainPlanJSON`) kiểm ngưỡng `Total Cost` & `Plan Rows`; `PGApprovalStore` dùng `approvals.ValidateDecision` + full UUID.
  - `sqlguard` & `dataguard`: chặn `VALUES` CTE và nested subquery với `row_scope`; siết `validateParamValue` + escape `ILIKE`; kiểm khớp `plan.Target` & chặn `WHERE 1=1`; chặn `#`/`/*!` ở MySQL và `$lookup` ở MongoDB có `row_scope`.
  - `pipeline`, `ingress/dedup`, `failover`, `verify.sh`: che PII trong decision log, eviction phần tử cũ nhất, chống ghi đè provider trùng tên, sửa đường dẫn `reliability/guard/dlp.go`.
- **THEATER / OVER-ENGINEERING (đợt vá tiếp theo):**
  - [semantic_verifier.go](file:///home/luannt/application/opensource/eais/evals/rag/semantic_verifier.go): **cấm tự bịa `ReadyForProd = true`** khi `AnswerRunner == nil`; sửa `matchesAllSubstrings` không auto-pass khi `ExpectedSubstrings` rỗng.
  - [dlp.go](file:///home/luannt/application/opensource/eais/reliability/guard/dlp.go): bỏ rule trần gây dương tính giả lên mã đơn hàng 12 số, giữ rule CCCD có ngữ cảnh.
  - [mutation_check.py](file:///home/luannt/application/opensource/eais/scripts/ci/mutation_check.py): tách `compile_error` ra khỏi `killed` để không thổi phồng kill rate (kiểm chứng trên `dlp.go`: `killed=8/9 (88.9%)`, `compile_errors=0`).

### 2. Bằng chứng chạy Live thật (0 Mock — OpenRouter Free + PostgreSQL `c1-database`)
- Môi trường: PostgreSQL 16 + `pgvector` (khôi phục dump thật `adapchunk_dev.dump` từ `luannt2002/c1-database` vào `c1_adapchunk_test` với user `c1_ro` chỉ có `GRANT SELECT`), model miễn phí `openrouter/free`.
- Kết quả thực tế:
  1. `pgstore.TestReadOnlyDSN` với superuser DSN → **Bị từ chối đúng thiết kế** (`vai superuser / BYPASSRLS bị từ chối`).
  2. `pgstore.IntrospectSchemaFromDSN` với `c1_ro` → **Đọc thành công 3 bảng thật** (`19 cols` mỗi bảng).
  3. `sqlguard.PlanSQLWorkflow` gọi `openrouter/free` → sinh câu `SELECT COUNT(*) AS total_records FROM adapchunk_chunks`, qua `SQLGuard` + `ExplainReadOnly` (parse JSON thật) + `QueryReadOnly` → trả về **`total_records: 4`** từ DB thật.
  4. `sqlguard.VerifyRowScope` với `WITH fake(tenant_id) AS (VALUES ('t1')) ...` → **Bị chặn**.
  5. `ragcases.RunSemanticReleaseGateWithDeps` khi `AnswerRunner == nil` → **`ReadyForProd=false`** (từ chối tự chấm đậu).
- *Lưu ý minh bạch:* OpenRouter hiện không có model Embedding/Rerank giá `$0` nên `.env` chỉ bật `EAIS_ANSWER_MODEL=openrouter/free`, để trống model Embed/Rerank để không phát sinh phí.

### 3. Nợ kiến trúc còn lại (Chưa đụng — để dành cho đợt tái cấu trúc hoặc rút Skill)
- **Dead / unwired code:** `prompt_cache.go`, `fusion_rrf.go`, `cache_flight.go`, `CliffDetectFilter` chưa nối vào luồng chính; `intelligence/models/` chưa có SSE token streaming thật (vẫn dùng `io.ReadAll`).
- **Domain leakage & schema trùng lặp:** `pre_llm_guards.go` vẫn gắn regex sales-bot theo `DocsOnly`; `question_split.go` & `intent/classify.go` còn heuristic tiếng Việt cứng; `0001_schema.sql` còn 3 bảng audit và 2 bảng vector song song.
- **Redteam thật:** `evals/redteam/redteam.go` vẫn là 6 unit test deterministic (chưa gọi LLM adversarial thật).
