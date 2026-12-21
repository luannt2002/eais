# Final Technical Audit `luannt2002/eais` & Roadmap Tăng Value

> **Bản báo cáo FINAL (sau các đợt vá `5a5afde`, `3f2879e` và đợt nối Streaming + Live Redteam).**
> Mọi lỗi CRITICAL / HIGH / MEDIUM đã vá và kiểm chứng (migration `0003`, `VerifyRowScope` CTE bypass, `ExplainReadOnly` cost guard, `pgxpool` read-only runner, `dataguard` write/MySQL/Mongo, `PGApprovalStore` case-insensitive + UUID, `pre_llm_guards` PII scrubbing, `dedup` eviction, `failover` provider collision, `semantic_verifier` fail-closed no-LLM, `dlp` false-positive, `mutation_check.py`, `verify.sh`) đã được **gỡ khỏi danh sách lỗi mở**.

---

## 1. Toàn Bộ Giá Trị THẬT Của `eais` (Đáng Giữ & Rút Thành Skill)

1. **LLM Gateway Không SDK Nặng (`intelligence/models/`):**
   - `TieredGateway` (FrugalGPT cascade leo thang theo lỗi hậu kiểm S9), `FailoverGateway` (Circuit Breaker + `BYOKStrict`), `AdaptiveLatencyRouter` (EWMA), `HedgedGateway`, và `StreamGenerate` (SSE token streaming thật trên `safenet`).
2. **Bảo Mật Hệ Thống & DB 3 Lớp (`platform/safenet/`, `platform/pgstore/`, `execution/sqlguard/`):**
   - SSRF `net.Dialer.Control` chống DNS rebinding + IPv4-mapped IPv6 + redirect re-check.
   - `acquireReadOnlyPool` & `connectSafeDSN`: kiểm `rolsuper`/`rolbypassrls` runtime, `pgx.ReadOnly`, `statement_timeout=10s`, và `ValidateExplainPlanJSON` kiểm ngưỡng `Total Cost` & `Plan Rows`.
   - PostgreSQL `FORCE ROW LEVEL SECURITY` theo từng transaction + migration lock & checksum.
   - `keyvault/envelope.go`: AES-256-GCM xoay key theo version + tenant-bound AAD.
   - `humanAdminOnly` chặn token AI Agent ủy quyền (`pr.IsDelegated()`) thao tác quản trị.
3. **Hậu Kiểm Tất Định S9 & RAG Chất Lượng Cao (`reliability/validation/`, `intelligence/rag/`):**
   - `*big.Rat` Numeric Fidelity + kiểm phép tính có quy đổi đơn vị + bắt ghép nhầm dòng bảng (`CROSS_ROW_NUMBER_MISMATCH`).
   - Prompt-leak defense (canary + sliding window + 12-word verbatim inverted index + clause-level secret extraction).
   - Visibility-scoped Vietnamese diacritic restoration (0-LLM, không rò rỉ từ vựng tài liệu mật) + ingest quality gate (chặn PDF scan chưa OCR, bảng vỡ, mất cột).
4. **Statistical Evals, Trace Redaction & Structural CI Gates (`evals/`, `observability/`, `.repo-gates.json`):**
   - G7 Statistical Release Gate (`k >= 3` lẻ, all-pass cho nhóm an toàn, Wilson 95% CI, McNemar chính xác), Position-bias-free pairwise judge, `RunLiveAdversarialSuite` (Live Redteam).
   - Deep trace redaction (lọc cả JSON lồng trong string) + budget degradation + luật fail-closed *"không lưu được trace thì không trả lời"*.
   - AST structural gates (cấm `tenant`/`Principal` trong HTTP request DTO, cấm `os.Getenv` trong domain, chặn `t.Skip()` không phép).

---

## 2. Những Vấn Đề TỒI TỆ CÒN LẠI Cần Fix (Open Debt)

1. **Phụ thuộc `regexp` quá nhiều (156 regex trong code production):**
   - Các file dùng regex dày đặc cho bài toán ngữ nghĩa (`prompt_leak.go` 16, `release_gate_eval.go` 10, `pre_llm_guards.go`, `prompt_injection.go`, `sqlguard/guard.go` 7) dễ gặp dương tính giả/âm tính giả khi đổi cách diễn đạt.
   - *Hướng sửa:* Giữ regex (Go RE2) **chỉ** cho định dạng cố định kèm validator bước 2 (thẻ 16 số + **Luhn checksum**, secret + **Shannon entropy**, email + `net/mail`); thay regex phân loại ý định bằng **Lexer/AST** (cho SQL) hoặc **Structured LLM Classifier**.
2. **Code "chết" / chưa nối vào luồng chạy thật:**
   - `intelligence/models/prompt_cache.go` (chưa có nơi phát marker `<<<EAIS_CACHE_BREAK>>>` và `messages_http.go` chưa gửi `cache_control`).
   - `intelligence/rag/retrieve/fusion_rrf.go` (`RRFRoundRobin`, `ConvexFusion`), `CliffDetectFilter` chưa được nối vào `semantic.go`.
3. **Domain Leakage & Heuristic Tiếng Việt Cứng:**
   - [pre_llm_guards.go](file:///home/luannt/application/opensource/eais/core/pipeline/pre_llm_guards.go): vẫn chứa cứng luồng chốt đơn bán hàng theo cờ `DocsOnly` (làm hỏng bot HR/IT/nội bộ nếu dùng `DocsOnly`).
   - `question_split.go` và `intent/classify.go`: nhúng cứng nhiều luật ngữ pháp tiếng Việt và từ lóng chat vào tầng core.
   - `sqlguard/schema_link.go`: nhúng cứng teencode `hnay`/`hqua` và múi giờ `+07` trong gói bảo mật.
4. **Hiệu năng & Ranh giới Đa Replica:**
   - `core/pipeline/ask.go:147`: build lại toàn bộ Entity Index (`Compile(entities)`) trên mỗi request thay vì tái sử dụng `CompiledIndex`.
   - `observability/metrics/aggregator.go`: `TenantRegistry.byTenant` map chưa có giới hạn số tenant tối đa.
   - `platform/httpsec/ratelimit.go` & `execution/quota/meter.go`: lưu state trong RAM tiến trình thay vì dùng bảng distributed đã có trong DB.
5. **Trùng lặp Schema & Độ Phình Scope:**
   - `0001_schema.sql` còn 3 bảng audit (`eais_audit_log`, `eais_audit_chain`, `eais_audit_logs`) và 2 bảng vector (`eais_document_vectors`, `eais_document_vectors_pgv`).
   - Repo nặng `153k+` dòng Go với 36 handler file trong khi giá trị cốt lõi chỉ nằm ở ~20% luồng chính.

---

## 3. Những Gì THẬT SỰ Cần Viết Thêm Để Tăng Value (Ưu Tiên Cao)

1. **Two-Stage DLP Validators (`reliability/guard/dlp.go`):** Thêm **Luhn check** cho thẻ tín dụng 16 số và **Shannon Entropy check** cho secret token để giảm dương tính giả xuống gần 0%.
2. **Schema Drift Sync & Check CLI (`db-agent sync` / `pack check`):** Tự động so sánh `schema_snapshot` trong DB với `Saved Templates` và `SQLPack` sau mỗi lần migrate DB, tự tạm khóa (`broken_drift`) template bị gãy thay vì đợi lỗi âm thầm.
3. **MCP `InputSchema` Runtime Validation (`execution/mcp/jsonrpc.go`):** Kiểm định chặt `args` đầu vào theo `InputSchema` trước khi dispatch tool thay vì chỉ quảng bá schema trong `tools/list`.
4. **Rút Bộ Skill Public Gọn Nhẹ (`ai-prod-control-skill`):** Đóng gói 4 trụ giá trị ở Mục 1 thành `SKILL.md` + `references/` (5 file) + `audit/checklist-ai-prod.md` + `examples/go-primitives/` (`< 1.000` dòng Go: `safenet`, `pgcheck`, `numericguard`, `statgate`) để áp dụng cho mọi dự án AI mới.
