# Deep Audit & Feature Evaluation: `luannt2002/eais` (Mentor + Harness² Edition)

> **Ngày cập nhật:** `2026-12-21` · **Commit:** `2b3e1cb` · **Kiểm chứng:** `go vet ./... && go test -count=1 ./...` PASS (exit code `0`).
> **Số liệu đo trực tiếp trên đĩa:** `881` tệp `.go` (`472` prod / `409` test) · `158,865` dòng · `6,026` hàm (`func`) · `77` thư mục (`75` Go packages) · `0` tệp prod > 350 dòng · `5` SQL migrations · `12` trang UI Console · `16` skills.
> **Tài liệu liên quan:** [repo_structure_blueprint.md](file:///home/luannt/application/opensource/eais/docs/repo_structure_blueprint.md) · [repo_file_inventory.md](file:///home/luannt/application/opensource/eais/docs/repo_file_inventory.md) · [roadmap_sync_gofind_to_eais.md](file:///home/luannt/application/opensource/eais/docs/roadmap_sync_gofind_to_eais.md).

---

## 1. Đánh Giá Tổng Thể Qua Hai Lăng Kính

### A. Theo `project-audit-mentor` (Sản phẩm & Kiến trúc)
- **Điểm mạnh cốt lõi:** Ranh giới phụ thuộc 1 chiều được khóa cứng bằng AST (`internal/gates`), không có file production nào phình quá `350` dòng, không có comment rác trong Go, và toàn bộ lớp bảo mật hạ tầng (DB `FORCE RLS`, SSRF, `SQLGuard`, streaming upload, Two-Stage DLP, `*big.Rat`) là **thật và đã có test**.
- **Điểm yếu chiến lược:** Scope vẫn quá rộng đối với 1 người duy trì (`158,865` dòng, `75` packages). Sau khi đồng bộ thêm giá trị từ GoFind, `eais` đã mạnh hơn hẳn về **bộ nhớ ngữ cảnh (`WorkingBrief`)**, **đo lường token (`telemetry`)**, **che SĐT không regex (`rolemask`)**, và **one-time parameter-bound token (`confirmtoken`)**, nhưng nhiều phần mới vẫn còn sau feature flag hoặc chưa có eval chất lượng đầy đủ.

### B. Theo `eais-harness-evolver` (Harness² — 8 Thành Phần, `INV` vs `DOM`)
- **`INV` (Cách hệ thống vận hành — 🔒 Locked):** Rất vững. `guardrails` (`c2`), `scripts` (`c7`), `plugins` (`c8`) đều có gate tất định. Đã bổ sung thêm `rolemask` vào ranh giới LLM/tool và `FailStaleIngestJobs` lúc boot.
- **`DOM` (Tri thức nghiệp vụ & ngữ cảnh — Soft):** Đã có bước tiến lớn nhờ `core/brief` (tách `WorkingBrief` khỏi lịch sử thô) và `core/telemetry` (đo được `prompt_tokens` giảm `-29.6%` với `brief + 1 turn` và `-44.0%` với `brief-only` trên `openrouter/free`, dù **chưa chấm được chất lượng câu viết lại**).

---

## 2. Đánh Giá Chi Tiết Từng Tính Năng (Live vs Unwired vs Duplicate)

| Nhóm Tính Năng | Trạng Thái | Đánh Giá Giá Trị Thật | Rủi Ro / Thiếu Sót |
| :--- | :---: | :--- | :--- |
| **Auth, Scoped Bot API Key & RBAC (`core/auth`, `core/policy`, `0004`)** | **Live** | **Rất cao.** Default-Deny `O(1)`, khóa `workspace_id` + `agent_id`, chặn delegated agent làm admin. | Cần kiểm định thêm khi scale nhiều replica (rate limit/session cache). |
| **Streaming Upload & PDF Safety (`upload_stream.go`, `data/ingestion`)** | **Live** | **Rất cao.** Multipart streaming + semaphore `429` + giới hạn `stderr` 64KB + tự dọn job ingest treo > 15p lúc boot. | — |
| **SQLGuard, `pgxpool` RO, `EXPLAIN` Guard & DB SSRF (`execution/sqlguard`, `pgstore`)** | **Live** | **Rất cao.** Chặn CTE/subquery vượt `rowScope`, chặn `BYPASSRLS`, chặn `dsn_env` nội bộ, cache `sqlPlanCache` khóa theo `rowScope`. | `ValidateWritePlan` & `WithinUnitCostCeiling` chưa nối vào mọi luồng ghi đa engine. |
| **MCP Runtime Schema Validation (`execution/mcp`)** | **Live** | **Cao.** Kiểm tra `InputSchema` lúc chạy trước khi gọi tool. | — |
| **Two-Stage DLP & `rolemask` (`reliability/{guard,rolemask}`)** | **Live** | **Rất cao.** Luhn + entropy giảm dương tính giả; `rolemask` (0 regexp, fuzz 26M execs) che SĐT VN ở ranh giới LLM, tool output, brief và telemetry. | Cần kiểm tra thêm số bàn / định dạng hiếm nếu khách hàng dùng ngoài di động VN. |
| **S9 Numeric Fidelity (`*big.Rat`) & Trace Audit SHA-256** | **Live** | **Rất cao.** Không sai số float, fail-closed trace, `GET /v1/trace/{id}` đã trả thêm `hints` chẩn đoán. | `0001_schema.sql` vẫn còn lịch sử bảng audit/vector trùng lặp (chưa dọn để giữ checksum). |
| **WorkingBrief + Normalizer VN + Proactive Conflict (`core/{brief,normalizer,proactive}`, `0005`)** | **Live (Flag)** | **Cao.** Cắt token lịch sử, chống ghi đè ngầm, chặn PII, bền qua phiên trên PG `FORCE RLS`. | Pipeline chung chưa ghi `last_result_refs` (nên ordinal `"căn thứ 2"` chưa chạy end-to-end); `proactive` mới dùng cho conflict. |
| **Parameter-Bound ConfirmToken (`execution/confirmtoken`, `0005`)** | **Live (Flag)** | **Cao.** HMAC-SHA256 + tiêu thụ nguyên tử trong PG, 20 goroutine đồng thời chỉ 1 thành công. | `/v1/confirm/redeem` mới xác minh & tiêu thụ token; bên gọi tự chịu trách nhiệm thực thi đúng tham số. |
| **Telemetry JSON (`core/telemetry`) & QA Controls (`core/qa`)** | **Live (Flag)** | **Cao.** Đúng schema GoFind, bắt buộc scrubber DLP, trần 20k call, QA tắt cứng ở `prod`. | Chưa đo chất lượng câu viết lại khi giảm lịch sử còn 1 lượt. |
| **Code-First DAG Planner (`core/planner`)** | **Unwired Building Block** | **Tiềm năng cao.** Đủ unit test `-race`, có `code` executor (0 token), budget, fallback, replan. | Chưa nối vào tác vụ đa bước thật nên chưa chứng minh ROI sản xuất. |
| **Prompt Caching (`intelligence/models/prompt_cache.go`)** | **Unwired Building Block** | **Trung bình–Cao.** Giúp giảm chi phí prefix dài trên Anthropic/OpenAI. | Chưa đo `cached_tokens` trên provider thật. |
| **Token-by-Token SSE (`chat_stream.go` → `/v1/ask/stream`)** | **Unwired Building Block** | **Trung bình.** Đã viết live stream nhưng handler HTTP vẫn stream theo stage (`status` → `result`). | Đổi sang token-by-token cần giữ cổng hậu kiểm số liệu trước khi giao. |
| **RAG Fusion & Cliff Filter (`intelligence/rag/retrieve/`)** | **Unwired Building Block** | **Cần eval.** Không nên bật mò khi chưa có bài đo recall/precision. | Chưa có benchmark chứng minh hơn cấu hình hiện tại. |
| **`execution/workflow` cũ** | **Duplicate / Obsolete Candidate** | Thấp hơn `core/planner` mới vì không có `code` executor và budget theo subtask. | Chưa xóa (giữ nguyên cho tới khi hoàn tất Phase dọn dẹp). |

---

## 3. Phân Loại 4 Rổ Phát Hiện (`project-audit-mentor`)

1. **Đã tốt (Keep):**
   - Toàn bộ bất biến bảo mật: `FORCE RLS`, `rolsuper`/`rolbypassrls` guard, `safenet` SSRF, `EAIS_BLOCK_PRIVATE_DB_DSN`, streaming upload + semaphore `429`, Two-Stage DLP + `rolemask`, `*big.Rat` fidelity, fail-closed traces.
   - Kỷ luật repo cực sạch: `0` file prod > 350 dòng, `0` comment slop trong Go, 75 packages xanh 100% với `go vet ./... && go test -count=1 ./...`.
2. **Logic / Architecture Issues còn lại:**
   - `/v1/confirm/redeem` chưa bọc chung với hàm thực thi hành động (dễ xảy ra caller quên kiểm `redeem` trước khi chạy side-effect).
   - `WorkingBrief` chưa tự ghi `last_result_refs` từ kết quả truy hồi/SQL.
   - `platform/httpsec/ratelimit.go` và `execution/quota/meter.go` còn state in-memory cục bộ khi chạy nhiều replica.
   - `core/pipeline/pre_llm_guards.go` còn chứa heuristic sales-bot gắn với cờ `DocsOnly`.
3. **Slop, SOLID & Big-O Radar:**
   - Có `165` symbol exported xuất hiện <= 1 lần trong prod (nhiều mục là wrapper đã có caller gián tiếp như `VerifyAuditChain`, `BuildWritePreview`, `ParsePPTXFile`). Đã ghi chi tiết tại [roadmap_sync_gofind_to_eais.md](file:///home/luannt/application/opensource/eais/docs/roadmap_sync_gofind_to_eais.md#L219-L246).
   - Không có vi phạm file > 350 dòng (`OVER_350=0`).
4. **Inverse Pyramid of Corrections (Prose → Gate):**
   - **Đã ép thành Gate (Tier 2):** Cấm comment slop, cấm tên tiếng Việt trong Go, trần 350 dòng, cấm `Tenant` trong `*Request*`, cấm rẽ nhánh `dev`/`prod` trong domain, fuzz `rolemask` (26M execs).
   - **Nên đẩy lên Tier 2 tiếp theo:** Gate kiểm tra mọi route thực thi action cam kết phải nhận `confirm_token` hoặc `approval_id`; benchmark chất lượng tự động (offline) cho `EAIS_BRIEF_HISTORY_TURNS=1` trước khi bật mặc định.

---

## 4. Lộ Trình Ưu Tiên Tiếp Theo (Theo Chuẩn Harness² `Propose → Probe → Compose`)

1. **Khóa chặt luồng xác nhận:** Chuyển `/v1/confirm/redeem` thành wrapper `ConfirmAndExecute(ctx, token, binding, fn)` để không caller nào thực thi trước khi tiêu thụ token.
2. **Đo chất lượng `WorkingBrief` (`KEEP_BASE` discipline):** Chạy eval so sánh `3 lượt lịch sử` vs `brief + 1 lượt lịch sử` trên model có độ trễ ổn định (tránh timeout của `openrouter/free`), chỉ bật mặc định nếu không tụt độ chính xác viết lại câu hỏi.
3. **Nối `core/planner` vào 1 tác vụ đa bước thật** (vd: hỏi + so sánh + tạo nháp + chờ `ConfirmToken`) để chứng minh giá trị `Executor: "code"` 0-token.
4. **Rút bộ Skill Public gọn nhẹ (`ai-prod-control-skill`):** Tách 4 viên gạch vàng (`safenet`, `pgcheck` + `EXPLAIN` guard, `numericguard` `*big.Rat` + Luhn/Entropy/`rolemask`, `statgate` G7) để tái sử dụng cho mọi dự án AI khác mà không phải bê cả 158k dòng `eais`.
