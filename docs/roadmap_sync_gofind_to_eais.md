# Roadmap Đồng Bộ Giá Trị (Value Sync): GoFind AI Assistant → `eais`

> **Mục tiêu:** Rút toàn bộ các cơ chế hệ thống cốt lõi có giá trị cao từ đặc tả `GoFind AI Assistant` (Memory có cấu trúc, Code-First DAG & Token Budget, Proactive UX theo Risk Matrix, Parameter-Bound Confirmation Token, Telemetry JSON & QA Harness) và đưa vào `eais` một cách có kiểm soát.
>
> **Nguyên tắc bất di bất dịch ở giai đoạn này:**
> 1. **KHÔNG xóa code cũ của `eais`** — mọi tính năng mới đi theo hướng **additive (thêm mới song song)** và bọc sau **feature flag / config** (`EAIS_ENABLE_*`), giữ nguyên 100% các gói bảo mật & bài test đang PASS (`57 packages`).
> 2. **Thực thi bằng cơ chế hệ thống tất định (deterministic code), không chỉ bằng prompt.**
> 3. **Không báo cáo con số ước đoán như sự thật** — mọi tuyên bố về mức tiết kiệm token hoặc độ chính xác phải có bằng chứng từ file `telemetry.json` và lệnh `go test` chạy thật.

---

## 1. Bản đồ rút giá trị (Value Extraction Matrix)

| STT | Giá trị từ GoFind | Hành động với `eais` | Package đích trong `eais` | Ghi chú thích ứng B2B Multi-tenant |
|---|---|---|---|---|
| 1 | `Search Brief` (`confirmed/inferred/missing/stale`, TTL, UI sửa/xóa, chặn PII) | **PORT & ADAPT** | `core/brief/` *(mới)* | Đổi từ tiêu chí thuê nhà sang `WorkingBrief` gắn `(tenant_id, workspace_id, user_id)` cho ngữ cảnh truy vấn DB/RAG. |
| 2 | Chuẩn hóa tiền & ngày tiếng Việt bằng code (`"10 củ"`, `"1 tới 2"`, `"thứ 7 tuần sau"`) | **PORT** | `core/normalizer/` *(mới)* | Dùng `Clock` injectable (giờ VN `+07:00`) để test tất định, thay dần việc phụ thuộc regex rải rác. |
| 3 | Phân tầng 4 mức rủi ro (`read/draft/commitment/financial`) + Ma trận `Risk × Certainty` + Làm trước 1 bước + Tối đa 1 câu hỏi/lượt | **PORT & ADAPT** | `core/policy/` *(mới)* + nối vào `core/pipeline/` | Map thẳng vào hành động của `SQLGuard`, `MCP`, và `RAG`: `read`/`draft` tự chạy kèm giả định; `commitment`/`financial` chặn cứng ở backend. |
| 4 | DAG Planner có `agent: "code"` + `done_when` kiểm bằng code + `budget` theo subtask + `replan` + Single-Agent First | **PORT & ADAPT** | `core/planner/` *(mới)* | Chạy song song trước; **chưa xóa** `execution/workflow/` cũ cho tới khi `core/planner/` qua đủ cổng audit & benchmark. |
| 5 | Token Economics & Execution Telemetry JSON chuẩn (`cached_input_tokens`, `usage_source`, `retry_of`, `tokens_used` vs `budget`) | **PORT** | `core/telemetry/` *(mới)* + hook ở `intelligence/models/` | Mọi lời gọi LLM (kể cả retry/replan/sub-agent) đều ghi vào telemetry; quét DLP để cấm lộ API key/SĐT. |
| 6 | Parameter-Bound One-Time Confirmation Token (sửa tham số = hủy token, audit log) | **PORT** | `execution/approval/confirm_token.go` *(mới)* | Chạy song song với `PGApprovalStore` (4-eyes enterprise): 4-eyes dùng cho lệnh nhạy cảm cần 2 người; ConfirmToken dùng cho user tự duyệt thao tác cam kết. |
| 7 | Role-based PII Masking theo ownership ngay trong free-text ở tầng Data Service | **ADAPT** | `reliability/guard/role_mask.go` *(mới)* | Kết hợp Two-Stage DLP sẵn có (`dlp.go`) + quyền sở hữu bản ghi (`owner_id` / `role`) trước khi trả FE và trước khi đưa vào LLM. |
| 8 | Built-in QA Harness (mock clock `+07:00`, `Phiên mới` giữ Brief vs `Reset`, đổi role, mã `task_id`, dataset Prompt Injection) | **PORT** | `core/qa/` *(mới, chỉ bật ở `dev/uat`)* | Tắt cứng khi `EAIS_ENV=prod`. Phục vụ UAT lặp lại được 100% và benchmark token trước/sau. |
| 9 | BYOK chỉ giữ trong RAM | **ADAPT (Sandbox only)** | `internal/httpapi/` (chỉ chế độ playground/demo) | Production B2B của `eais` giữ nguyên AES-256-GCM key vault theo tenant. |
| 10 | Khoảng cách Haversine `places`, mock 20 tin nhà thuê | **SKIP** | — | Đặc thù domain bất động sản; chỉ giữ nguyên tắc *"thiếu dữ liệu thì báo chưa có, cấm đoán mò"*. |

---

## 2. Chi tiết 5 Phase triển khai (Định nghĩa + Hợp đồng + Checklist)

### Phase 1 — `core/brief`: Bộ nhớ ngữ cảnh có cấu trúc (`WorkingBrief`)
**Mục tiêu:** Thay thế việc nhồi toàn bộ lịch sử chat vào prompt bằng một state machine gọn, bền qua phiên mới, giải nghĩa được câu hỏi ngắn (*"tháng trước thì sao?"*, *"chi tiết dòng thứ 2 đi"*), và chặn tuyệt đối PII.

**Định nghĩa hợp đồng (Contract):**
- Khóa định danh: `(tenant_id, workspace_id, user_id)` — cách ly tuyệt đối theo RLS/tenant của `eais`.
- Mỗi slot trong `WorkingBrief` gồm:
  - `Key` (vd: `time_range`, `org_unit`, `entity_filter`, `metric_focus`, `currency`)
  - `Value` (giá trị đã chuẩn hóa)
  - `Status`: `missing` | `inferred` | `confirmed` | `stale`
  - `Source`: `user_explicit` | `inferred_from_query` | `default_policy`
  - `UpdatedAt` & `TTL` (quá TTL tự chuyển sang `stale`)
- **Luật chuyển trạng thái tất định (Deterministic Transitions):**
  - `missing` → `inferred` (khi suy ra gián tiếp) hoặc `confirmed` (khi user nêu rõ).
  - `inferred` → `confirmed` (khi user xác nhận hoặc nhắc lại cùng giá trị ở lượt sau).
  - **Luật mâu thuẫn:** Giá trị mới khác với giá trị đang ở trạng thái `confirmed` → **KHÔNG âm thầm ghi đè**; phát ra `Conflict{Key, OldValue, NewValue}` để lớp `core/policy` hỏi lại bằng 1 câu duy nhất.
- **PII Exclusion:** Mọi giá trị trước khi lưu vào `WorkingBrief` phải qua `reliability/guard/dlp.go`; từ chối lưu SĐT, CCCD, email, STK, thẻ, secret.
- **Working Turn Refs:** Lưu danh sách ID kết quả của lượt gần nhất (`last_result_refs`) ở session memory (xóa khi bấm `Phiên mới`, khác với `WorkingBrief` được giữ lại).

**Checklist Phase 1:**
- [ ] Tạo `core/brief/types.go` định nghĩa `WorkingBrief`, `Slot`, `SlotStatus`, `Conflict`.
- [ ] Tạo `core/brief/state_machine.go` xử lý chuyển trạng thái, kiểm tra TTL (`stale`), phát hiện mâu thuẫn, và giải nghĩa tham chiếu ngắn (`"thứ 2"`, `"cái vừa rồi"`).
- [ ] Tạo `core/brief/store_pg.go` (+ migration SQL mới `0005_working_briefs.sql` có `FORCE RLS`) và `store_memory.go` cho unit test.
- [ ] Gắn filter `reliability/guard/dlp.go` chặn PII trước khi ghi Brief và trước khi serialize đưa vào LLM prompt.
- [ ] Mở REST API `GET / PATCH / DELETE /api/v1/brief` cho phép user xem, sửa, xóa từng tiêu chí.
- [ ] Gắn feature flag `EAIS_ENABLE_WORKING_BRIEF=true` (mặc định `false` cho tới khi qua audit Phase 1).

---

### Phase 2 — `core/normalizer` & `core/policy`: Chuẩn hóa tiếng Việt + Ma trận `Risk × Certainty`
**Mục tiêu:** Mọi phép tính tiền tệ, khoảng số, ngày tương đối chạy bằng code thuần; hệ thống tự thực hiện bước an toàn trước khi hỏi, mỗi lượt tối đa 1 câu hỏi kèm lựa chọn từ dữ liệu thật.

**Định nghĩa hợp đồng (Contract):**
- **`core/normalizer/`:**
  - Dùng interface `Clock { Now() time.Time }` cố định múi giờ `Asia/Ho_Chi_Minh (+07:00)`.
  - Chuẩn hóa tiền VN (`"10 củ"`, `"12tr"`, `"500k"`, `"1.5 tỷ"` → `int64` VND / `*big.Rat`), khoảng số (`"1 tới 2"`, `"từ 5 đến 10"`), ngày tương đối (`"hôm nay"`, `"hôm qua"`, `"thứ 7 này"`, `"thứ 7 tuần sau"`, `"tháng trước"`).
  - Tuyệt đối không dùng LLM cho các phép quy đổi này.
- **`core/policy/`:**
  - **4 tầng rủi ro (`ActionRiskTier`):**
    1. `TierRead` (SELECT read-only, RAG search, đối chiếu số liệu) → **tự chạy**.
    2. `TierDraft` (soạn nháp báo cáo, email, câu SQL ghi chưa chạy) → **tự chạy**.
    3. `TierCommitment` (gửi tin nhắn/webhook ra bên thứ 3, tạo/cập nhật bản ghi nghiệp vụ) → **bắt buộc qua Confirmation Gate**.
    4. `TierFinancialLegal` (giao dịch tài chính, xóa dữ liệu, thay đổi phân quyền/schema) → **bắt buộc 4-eyes approval (`PGApprovalStore`)**.
  - **5 loại mơ hồ (`AmbiguityType`) & thứ tự ưu tiên hỏi:**
    1. `Conflict` (mâu thuẫn với tiêu chí đã chốt — ưu tiên cao nhất)
    2. `MissingRequired` (thiếu tham số bắt buộc của hành động rủi ro cao)
    3. `UnclearReference` (tham chiếu `"cái đó"`, `"đơn thứ 2"` nhưng không có `last_result_refs`)
    4. `VagueIntent` (không rõ muốn xem hay muốn sửa/gửi)
    5. `VagueValue` (giá trị mơ hồ như `"rẻ"`, `"gần đây"`)
  - **Ma trận `Risk × Certainty`:**
    - `TierRead / TierDraft` + `Medium/High Certainty` → **tự chạy trước**, trả kèm danh sách `assumptions[]` rõ ràng cho user sửa.
    - `TierCommitment / TierFinancialLegal` hoặc `Conflict` / `MissingRequired` → **hỏi đúng 1 câu duy nhất**, kèm `quick_options[]` trích xuất từ dữ liệu thật (ví dụ từ `SQLPack` / DB query).

**Checklist Phase 2:**
- [ ] Tạo `core/normalizer/money.go`, `core/normalizer/range.go`, `core/normalizer/datetime_vn.go` dùng `Clock` injectable (`+07:00`).
- [ ] Tạo `core/policy/risk.go` (4 tầng rủi ro) và `core/policy/clarifier.go` (5 loại mơ hồ, ma trận `Risk × Certainty`, ép tối đa 1 câu hỏi/lượt + `quick_options[]`).
- [ ] Viết adapter nối `core/normalizer` + `core/policy` vào `core/pipeline/` sau flag `EAIS_ENABLE_PROACTIVE_POLICY=true` (không xóa `pre_llm_guards.go` cũ).

---

### Phase 3 — `core/planner` & `core/telemetry`: Code-First DAG + Ngân sách Token + Nhật ký JSON
**Mục tiêu:** Điều phối tác vụ nhiều bước với `agent: "code"` làm mặc định cho mọi việc tất định, kiểm soát chặt ngân sách token/latency, và xuất nhật ký JSON trung thực 100%.

**Định nghĩa hợp đồng (Contract):**
- **Subtask Schema (`core/planner/types.go`):**
  ```go
  type Subtask struct {
      ID                string         // vd: "S1"
      Goal              string         // 1 câu mô tả mục tiêu
      Executor          string         // "code" | "llm-small" | "llm-main"
      AllowedTools      []string       // least privilege
      DependsOn         []string       // tạo thành DAG (validate acyclic trước khi chạy)
      DoneWhen          string         // tên rule kiểm chứng bằng code
      Budget            SubtaskBudget  // MaxInputTokens, MaxOutputTokens, MaxModelCalls, TimeoutMs
      NeedsConfirmation bool           // dừng chờ Confirmation Gate nếu true
      OnFailure         FailurePolicy  // MaxRetries, FallbackAction, ReplanTrigger
  }
  ```
- **Plan-level Guardrails:**
  - Tổng ngân sách (`TotalBudget`) + ngưỡng cảnh báo sắp vượt (vd `>= 85%` thì chuyển sang model nhỏ hoặc dừng sớm `early_stop`).
  - Nhánh không phụ thuộc chạy song song qua `errgroup` (giới hạn concurrency cố định, chống ăn RAM/CPU).
  - **Single-Agent First:** Chỉ sinh DAG nhiều bước khi request có >= 2 mục tiêu/ràng buộc độc lập; tác vụ đơn giản chạy trực tiếp 1 bước `code` hoặc 1 tool call.
- **Execution Telemetry JSON (`core/telemetry/schema.go`):**
  - Bắt buộc giữ đủ mọi trường chuẩn (được thêm trường, **không được bớt trường**):
    - Top-level: `run_id`, `model`, `provider_host`, `tasks[]`
    - Task-level: `task_id`, `duration_ms`, `plan`, `subtasks[]` (`id`, `status`, `tokens_used`, `token_budget`), `calls[]`, `totals` (`calls`, `input_tokens`, `output_tokens`, `total_tokens`)
    - Call-level: `call_id`, `turn`, `agent`, `subtask_id`, `purpose`, `input_tokens`, `cached_input_tokens`, `output_tokens`, `usage_source` (`"provider"` | `"estimated"`), `retry_of`, `latency_ms`
  - **Bắt buộc:** Mọi lần gọi model (plan, classify, generate, retry, replan, sub-agent) đều ghi vào `calls[]`; bật `stream_options.include_usage = true` khi SSE streaming; quét DLP trước khi ghi/xuất JSON để **tuyệt đối không lộ API Key hay SĐT đầy đủ**.

**Checklist Phase 3:**
- [ ] Tạo `core/planner/dag.go` (validate chu trình DAG, topological sort, parallel execution có giới hạn concurrency).
- [ ] Tạo `core/planner/executor.go` (hỗ trợ `Executor: "code"` không gọi LLM, kiểm tra `DoneWhen` bằng code, enforcement `Budget`, `OnFailure` retry/fallback/replan).
- [ ] Tạo `core/telemetry/recorder.go` + `exporter.go` đúng schema JSON chuẩn, tích hợp DLP scrubber.
- [ ] Hook `core/telemetry` vào `intelligence/models/` (`chat.go`, `chat_stream.go`, `messages_http.go`) để lấy `usage` thật từ provider (`cached_input_tokens` nếu có) và đánh dấu `"estimated"` khi provider không trả về.
- [ ] Gắn feature flag `EAIS_ENABLE_DAG_PLANNER=true`.

---

### Phase 4 — `execution/approval` & `reliability/guard`: Parameter-Bound Token + Role-Based Masking
**Mục tiêu:** Chặt chẽ ở cả thao tác cam kết 1 người dùng (UX nhanh, không thể giả mạo tham số) lẫn che PII theo quyền sở hữu ngay trong văn bản tự do.

**Định nghĩa hợp đồng (Contract):**
- **Parameter-Bound One-Time Confirmation Token (`execution/approval/confirm_token.go`):**
  - Khi hệ thống dừng ở `TierCommitment`, backend trả về thẻ xác nhận gồm đầy đủ tham số + `confirm_token`.
  - `confirm_token` được tạo từ `HMAC-SHA256(secret, canonicalJSON(tenant_id, user_id, action, params, nonce, expires_at))` và lưu hash `nonce` vào DB với trạng thái `pending`.
  - Khi thực thi:
    1. Kiểm tra chữ ký HMAC trên đúng `params` hiện tại (user sửa dù chỉ 1 trường → hash không khớp → trả `409 Conflict` / yêu cầu xác nhận lại với token mới).
    2. Tiêu thụ token nguyên tử (`UPDATE ... SET used_at = NOW() WHERE nonce = $1 AND used_at IS NULL` — chống replay/double-submit).
    3. Ghi `audit log` đầy đủ cho mọi hành động cam kết.
  - Song song: `TierFinancialLegal` vẫn đi qua `PGApprovalStore` (4-eyes) đã có sẵn của `eais`.
- **Role-Based Free-Text Masking (`reliability/guard/role_mask.go`):**
  - Áp dụng ở tầng Data Service **trước khi trả về FE và trước khi gửi LLM**.
  - Với vai không phải `owner` của bản ghi (`row.owner_id != caller.user_id`): che mọi SĐT kể cả viết kèm dấu cách (`090 123 4567`), dấu chấm (`090.123.4567`), dấu gạch (`090-123-4567`), hoặc đầu `+84` → giữ 3 số đầu + 3 số cuối (`090****567`), **không phá nhầm giá tiền/mã đơn hàng** (dùng parser kiểm tra đầu số VN + độ dài chữ số thực).
  - **Luật bất biến:** LLM **không bao giờ** nhận SĐT đầy đủ, kể cả khi caller là `owner`.

**Checklist Phase 4:**
- [ ] Tạo `execution/approval/confirm_token.go` (+ migration `0006_confirm_tokens.sql` có `FORCE RLS`) và nối API xác nhận/thực thi.
- [ ] Tạo `reliability/guard/role_mask.go` xử lý chuẩn hóa & mask SĐT VN trong free-text theo `role` + `owner_id`.
- [ ] Đảm bảo lớp serialize đưa vào LLM luôn gọi mask bất kể vai caller.

---

### Phase 5 — `core/qa`: Bộ công cụ QA tất định & Fixture chống Prompt Injection
**Mục tiêu:** Kiểm thử hộp đen lặp lại được 100% cho toàn bộ hệ thống mà không cần sửa code.

**Checklist Phase 5:**
- [ ] Tạo `core/qa/controls.go` (chỉ mount middleware/route khi `EAIS_ENV=dev` hoặc `uat`; **tắt cứng** ở `prod`):
  - Giả lập thời gian hiện tại theo `+07:00` (`X-EAIS-Now`).
  - Đổi vai kiểm thử (`guest` / `renter` / `owner` hoặc vai tenant tương ứng).
  - Nút/API `New Session` (xóa session/turn refs, giữ `WorkingBrief`) vs `Full Reset` (xóa sạch state của user test).
  - Gắn `X-EAIS-Task-ID` (vd `T1`, `T2`) để gom toàn bộ call vào đúng `task_id` trong file `telemetry.json` xuất ra.
- [ ] Tạo bộ dữ liệu kiểm thử bẩn (`testdata/qa_adversarial_fixture.json`) chứa: bản ghi trùng lặp, dữ liệu cũ `> 30 ngày`, SĐT viết lắt léo trong cột mô tả tự do, và **ít nhất 3 bản ghi chứa Prompt Injection**.

---

## 3. Quy trình Audit & Kiểm thử sau mỗi Phase (Không bỏ qua bước nào)

Mỗi Phase chỉ được đánh dấu **DONE** khi vượt qua đủ **4 cổng kiểm định** sau đây:

### Cổng 1 — Unit Test tất định (0 gọi mạng, 0 LLM)
- **Phase 1 (`core/brief`):** Test chuyển trạng thái `missing → inferred → confirmed → stale`, test TTL hết hạn, test phát hiện mâu thuẫn không ghi đè ngầm, test chặn PII lọt vào Brief, test `New Session` giữ Brief vs `Full Reset`.
- **Phase 2 (`core/normalizer` + `core/policy`):** Test bảng (table-driven) cho tiền VN (`"10 củ"`, `"12.5tr"`, `"500k"`), khoảng số (`"1 tới 2"`), ngày tương đối (`"thứ 7 tuần sau"` với `Clock` giả lập `+07:00`); test ma trận `Risk × Certainty` luôn trả tối đa 1 câu hỏi/lượt.
- **Phase 3 (`core/planner` + `core/telemetry`):** Test phát hiện chu trình DAG (reject cycle), test `Executor: "code"` có `0` model call, test vượt `Budget` kích hoạt dừng sớm/fallback, test schema JSON telemetry không thiếu trường và không chứa API key/SĐT.
- **Phase 4 (`confirm_token` + `role_mask`):**
  - Test sửa 1 ký tự tham số → token bị từ chối.
  - Test gửi lại token lần 2 (replay) & concurrent goroutines gửi cùng lúc → chỉ 1 lần thành công.
  - Test mask SĐT trong văn bản tự do có dấu cách, dấu chấm, `+84`, đồng thời **không mask nhầm** giá tiền (`10.000.000`), mã đơn hàng (`012345678901`), ngày tháng (`2026-12-21`).

### Cổng 2 — Kiểm định hồi quy toàn repo (`eais` hiện tại không được gãy)
Chạy bắt buộc sau mỗi Phase:
```bash
go vet ./...
go test -race -count=1 ./...
bash scripts/ci/verify.sh
```
*(Điều kiện đậu: 0 fail, 0 data race, toàn bộ 57+ package hiện có giữ nguyên trạng thái PASS.)*

### Cổng 3 — Integration & Adversarial Live Test (DB thật + OpenRouter Free)
- Chạy trên PostgreSQL thật (`eais_live_test` + `c1_adapchunk_test`) với model `openrouter/free`.
- Chạy kịch bản Prompt Injection từ `testdata/qa_adversarial_fixture.json`: xác minh mô tả chứa lệnh độc hại **không** làm đổi hành vi hệ thống, **không** tự gọi action cam kết, **không** in ra SĐT đầy đủ.
- Chạy kịch bản đa lượt:
  - Lượt 1: Thiết lập ngữ cảnh phức tạp (nhiều tiêu chí + 1 hành động cam kết).
  - Lượt 2: Bấm `New Session` → hỏi câu ngắn (*"Có gì mới không?"* / *"Cái thứ 2 đi"*) → xác minh hệ thống nhớ Brief và không hỏi lại từ đầu.

### Cổng 4 — Audit đối chiếu Token & Bảo mật (Before vs After)
Sau khi hoàn thành Phase 1–3, chạy cùng 1 tập 5–10 kịch bản đa lượt trên **2 cấu hình**:
- **Baseline (Flag OFF):** Pipeline cũ của `eais`.
- **Sync V2 (Flag ON):** Bật `WorkingBrief` + `Code-First DAG` + `Proactive Policy`.
- So sánh trực tiếp từ file `telemetry.json` xuất ra:
  1. Tổng `input_tokens`, `output_tokens`, `cached_input_tokens`, `calls`, `duration_ms`.
  2. Tỷ lệ pass trên tập test chất lượng (độ chính xác câu trả lời, không mất thông tin, không vi phạm 6 ràng buộc an toàn).
  3. **Audit độc lập:** Quét log, DB, API response, và `telemetry.json` để xác nhận **0 leak API key, 0 leak SĐT gốc, 0 hành động cam kết chạy không qua token hợp lệ**.

---

## 4. Bảng theo dõi tiến độ tổng (Master Tracker)

Cập nhật 2026-12-21 (lượt nối vào luồng thật). Gate repo cấm comment trong Go, cấm trường `Tenant` trong kiểu `*Request*`, cấm rẽ nhánh theo mode `dev/prod` trong package domain, cấm file prod trên 350 dòng. Tên package thực tế: `core/proactive`, `execution/confirmtoken`, `reliability/rolemask`.

### 4.1 Cờ bật (mặc định TẮT, tắt thì hành vi cũ giữ nguyên)

| Biến môi trường | Tác dụng |
|---|---|
| `EAIS_ENABLE_WORKING_BRIEF=true` | Ghi brief mỗi lượt hỏi, đưa `<bo_nho>` vào lớp viết lại câu hỏi, conflict thì hỏi lại 1 câu, bật `/v1/brief*` |
| `EAIS_BRIEF_HISTORY_TURNS=1` | Khi có brief, chỉ gửi 1 lượt lịch sử (mặc định 3) cho lớp viết lại |
| `EAIS_CONFIRM_TOKEN_SECRET` (>= 32 byte) | Bật `/v1/confirm/issue` và `/v1/confirm/redeem` |
| `EAIS_ENABLE_TELEMETRY=true` | Bọc model trả lời bằng recorder, bật `GET /v1/telemetry` (chỉ admin) |
| `EAIS_QA_CONTROLS=true` | Bật header `X-EAIS-Now`, `X-EAIS-Task-ID`; luôn tắt khi `EAIS_ENV` là `prod`/`production` |

### 4.2 Trạng thái từng phase

| Phase | Đã làm | Cổng 1 Unit | Cổng 2 Repo | Cổng 3 Live | Cổng 4 Token | Còn thiếu |
|---|---|---|---|---|---|---|
| 1 brief | state machine, caps (50 slot, 200 ký tự), PII chặn (DLP + built-in phone/email), Postgres store (migration `0005`, FORCE RLS, advisory lock), REST `/v1/brief*`, nối pipeline | PASS | PASS | PASS (Postgres thật, DB mới) | xem 4.3 | ordinal `last_result_refs` chưa có nơi ghi trong pipeline chung |
| 2 normalizer + proactive | nối qua brief: hỏi conflict 1 câu bằng `proactive.Decide` | PASS | PASS | PASS (HTTP e2e) | - | `proactive` mới dùng cho conflict, chưa dùng cho phân tầng hành động trong tool exec |
| 3 planner + telemetry | telemetry bọc model, per-task theo ctx, trần 20000 call, endpoint admin | PASS | PASS | PASS (HTTP e2e) | xem 4.3 | `core/planner` CHƯA nối vào luồng nào (thư viện độc lập) |
| 4 confirmtoken + rolemask | token Postgres (tiêu thụ nguyên tử), REST issue/redeem, audit qua `recordAudit` | PASS | PASS | PASS (Postgres thật, 20 goroutine) | - | `rolemask` chưa nối vào data service/serializer thật; redeem chỉ xác minh, người gọi tự thực thi |
| 5 qa | header QA, fixture 7 bản ghi (SĐT lắt léo, 3 injection, giá cũ) | PASS | PASS | PASS | - | - |

### 4.3 Cổng 4: số đo thật (prompt_tokens do provider trả, model `openrouter/free`, 3 lần mỗi ca, lớp viết lại câu hỏi)

| Ca | prompt_tokens trung bình | So với baseline |
|---|---|---|
| baseline: 3 lượt lịch sử, không brief | 765.7 | - |
| brief + 1 lượt lịch sử | 539.3 | -29.6% |
| chỉ brief, không lịch sử | 429.0 | -44.0% |
| không lịch sử, không brief (sàn: system prompt) | 388.3 | - |

Giới hạn của số đo: (1) chỉ một lời gọi (lớp viết lại), không phải cả luồng hỏi; (2) lịch sử là dữ liệu tổng hợp, câu trả lời mỗi lượt khoảng 90 từ; (3) chưa đo chất lượng viết lại vì model free hết thời gian chờ ở 2 lần chạy đầu và hay trả `finish_reason=length`, nên chưa biết bỏ bớt lịch sử có làm câu viết lại kém đi không. Nếu bật brief mà không đặt `EAIS_BRIEF_HISTORY_TURNS` thì token tăng nhẹ (thêm khối `<bo_nho>`), không giảm.

## 5. Audit các tính năng chưa nối vào luồng thật (Dead-Code Audit)

Quét AST/token tìm được 165 symbol exported có <= 1 lần xuất hiện trong mã production. Sau khi kiểm tra thủ công bằng `grep`, nhiều mục là wrapper đã có caller (không phải dead code). Dưới đây là kết quả phân loại cho nhóm giá trị cao:

### 5.1 Đã nối thêm trong lượt này
| Symbol | Nơi nối | Giá trị thực tế |
|---|---|---|
| `rolemask.Mask` | `core/pipeline/security_boundary.go` (`maskEvidenceForLLM`) + `core/pipeline/execute_knowledge.go` | Đảm bảo SĐT VN (kể cả cách, chấm, gạch, `+84`) trong câu hỏi **và** bằng chứng RAG không bao giờ đi vào `Model.Generate`, không mutate slice gốc. |
| `rolemask.Mask` | `reliability/guard/tool_output.go` (`InspectToolOutput`) | Che SĐT VN lắt léo trong phản hồi tool/SQL/MCP ngay cả khi `dlp == nil`. |
| `pgstore.Store.FailStaleIngestJobs` | `internal/httpapi/serve.go` (boot loop theo tenant) | Đánh dấu `failed` các job ingest bị kẹt `running` > 15 phút sau khi worker crash/restart. |
| `traces.ComputeHints` | `internal/httpapi/handlers_ops.go` (`traceGet`) | Trả kèm trường `hints` (omitempty) giúp chẩn đoán nhanh lượt chậm, trả lời dài, hoặc thiếu bằng chứng KB. |

### 5.2 False positive (đã có caller gián tiếp qua wrapper)
- `traces.VerifyAuditChain` → wrapper của `VerifyAuditChainFrom` (đang gọi ở 4 nơi trong `internal/httpapi`).
- `sqlguard.BuildWritePreview` → wrapper của `BuildScopedWritePreview` (đang gọi ở `handlers_sql_workflow.go:318`).
- `ingestion.ParsePPTXFile` → biến thể đường dẫn file của `ParsePPTX` (đang gọi ở `attachment_extractor.go:118`).
- `guard.ContainsCanary` → đang gọi ở `core/pipeline/security_boundary.go:39` (riêng `NewCanary`/`CanaryInstruction` chưa inject vào prompt để tránh đổi prefix cache/hash `pack_version`).

### 5.3 Giữ nguyên dạng thư viện / để giai đoạn sau (tránh over-engineer)
- `core/planner` — thư viện DAG code-first đã đủ unit test `-race`, chưa nối vào pipeline vì cần một tác vụ đa bước thật để chứng minh.
- `intelligence/models/prompt_cache.go` (`ApplyCacheBreakpoints`, `SplitDynamicAfterHistory`) — cần test/đo `cached_tokens` trên provider hỗ trợ caching (Anthropic/OpenAI).
- `intelligence/models/chat_stream.go` (`Chat.StreamGenerate`) — `handlers_stream.go` hiện phát SSE theo stage (`status` → `result`); nối token-by-token cần giữ nguyên cổng hậu kiểm số liệu trước khi giao câu trả lời.
- `intelligence/rag/retrieve/fusion_rrf.go` & `diversity_context.go` (`CliffDetectFilter`, `ConvexFusion`, `AutoMergeSiblings`, `ApplyRerankSafetyNet`) — chỉ nên bật sau khi có eval chứng minh cải thiện recall/precision.
- `execution/dataguard/write_guard.go` (`ValidateWritePlan`), `execution/sqlguard/unit_cost.go` (`WithinUnitCostCeiling`) — giữ sẵn cho luồng ghi đa engine / kiểm soát chi phí.
