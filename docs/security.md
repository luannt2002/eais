# Mô Hình Bảo Mật EAIS

EAIS áp dụng mô hình **Defense-in-Depth & Fail-Closed** ở cả lớp ứng dụng (Go) và lớp dữ liệu (PostgreSQL). Mọi ranh giới bảo mật đều được thực thi bằng mã tất định và kiểm chứng qua bộ test tự động.

---

## 1. Cô Lập Đa Tenant Bằng PostgreSQL `FORCE RLS`

- Mọi bảng dữ liệu theo tenant trong `db/migrations/` bật `ENABLE ROW LEVEL SECURITY` và `FORCE ROW LEVEL SECURITY`.
- Mọi truy vấn từ `internal/store/pg/*` chạy trong transaction đã thiết lập biến phiên (`SET LOCAL app.tenant_id = ...`) qua `internal/store/pg/pgtx/` lấy trực tiếp từ `contracts.Principal` đã xác thực; lớp `internal/httpapi/` (gồm `httpx/`, `middleware/`) chỉ giao tiếp qua hợp đồng thuần `internal/store/contracts/` và bị khóa cấm import `internal/store/pg/*`.
- Tài khoản ứng dụng (`eais_app`) bị cấm quyền `rolsuper` và `rolbypassrls`.
- Cổng AST `TestRequestTypesHaveNoTenantField` (`internal/gates/architecture_test.go`) cấm mọi `*Request` struct mang trường `Tenant` hoặc `Principal` từ phía client — tenant luôn đến duy nhất từ ngữ cảnh xác thực.

---

## 2. Xác Thực, Default-Deny RBAC & Scoped Agent Keys

- **SSO OIDC/PKCE & JWT (`core/auth/`):** Hỗ trợ xác thực qua JWKS hoặc khóa ký HMAC (`EAIS_SSO_SIGNING_KEY` tối thiểu 32 byte), kèm cơ chế thu hồi phiên tức thì lưu trên PostgreSQL (`POST /v1/auth/sessions/revoke`).
- **Default-Deny RBAC `O(1)` (`core/policy/`):** Mọi hành động bị từ chối mặc định trừ khi vai trò của `Principal` có đúng `capability` và `scope` hợp lệ. Danh sách `EAIS_PLATFORM_ADMINS` là fail-closed (rỗng = không ai có quyền platform admin).
- **Scoped Agent Keys (`0004_scoped_agent_key_lookup.sql`, `internal/httpapi/handlers_agent_keys_scoped.go`):** Khóa API dành cho hệ thống ngoài được băm mật mã và gắn cứng với cặp `(tenant_id, workspace_id, agent_id)`, không thể leo thang sang workspace hoặc agent khác.
- **BYOK KeyVault (`pkg/keyvault/`):** Khóa API LLM và thông tin kết nối DB dự án của từng tenant được mã hóa **AES-256-GCM** bằng `EAIS_BYOK_KEK` trước khi lưu xuống PostgreSQL.

---

## 3. Bảo Vệ Truy Vấn Cơ Sở Dữ Liệu (`SQLGuard`)

`pkg/sqlguard/`, `execution/nl2sql/` và `execution/dataguard/` áp dụng 4 lớp chặn độc lập:

1. **Write Policy:** Mặc định `read_only`; khi bật `templated_with_approval` chỉ cho phép template đã đăng ký kèm duyệt 4 mắt; **cấm `DELETE` tuyệt đối**.
2. **Table & Column Allow/Deny:** Kiểm tra danh sách bảng cho phép (`allowed_tables`) và chặn trích xuất cột nhạy cảm (`sensitive_columns`), kể cả qua bí danh (`AS ...`) hoặc `SELECT *`.
3. **Deterministic Lexer/AST:** Phân tích token SQL thật (`tokenize()`), chặn đa câu lệnh (`;`), chặn DDL/DML, và kiểm tra chi phí `EXPLAIN` trước khi chạy.
4. **DB-Level Sandbox:** Từ chối DSN có `rolsuper`/`rolbypassrls`, ép transaction `pgx.ReadOnly` kèm `statement_timeout`, và chặn IP nội bộ khi bật `EAIS_BLOCK_PRIVATE_DB_DSN`.

---

## 4. Two-Stage DLP, `rolemask` & Chống Prompt Injection

- **Two-Stage DLP (`pkg/guardrails/`):** Kết hợp phát hiện mẫu PII (CCCD, email, thẻ tín dụng kiểm tra thuật toán Luhn) và phát hiện khóa bí mật bằng **Shannon entropy** ở cả đầu vào (S0) và đầu ra (S9).
- **Che SĐT Theo Vai (`pkg/guardrails/rolemask/`):** Bộ che SĐT Việt Nam tất định (0 regex) chạy bắt buộc tại ranh giới gửi lên LLM, tại `InspectToolOutput`, khi ghi `WorkingBrief` và khi xuất telemetry.
- **Chống Prompt Injection Đa Phương Thức:** Quét văn bản người dùng, văn bản trích từ ảnh/tệp đính kèm, tài liệu nạp vào RAG (defang lúc ingest) và kết quả trả về từ Tool/MCP trước khi đưa lại vào ngữ cảnh LLM.
- **Chống SSRF (`pkg/safenet/`):** Mọi lời gọi HTTP outbound (webhook, URL sync, tool HTTP) kiểm tra địa chỉ IP sau khi phân giải DNS, chặn loopback, dải private RFC1918, link-local và metadata IP đám mây.

---

## 5. Hậu Kiểm Số Học S9 (`*big.Rat`)

- Mọi tính toán trên dữ liệu nguồn sự thật (`core/decimal/`, `data/sourceoftruth/`, `plugins/reconcile/`) sử dụng phân số chính xác `*big.Rat`, tuyệt đối không dùng `float64` gây sai số làm tròn.
- Cổng S9 (`reliability/validation/`) hậu kiểm toàn bộ con số trong câu trả lời LLM so với bằng chứng gốc:
  - Từ chối ngay khi phát hiện số bịa đặt hoặc lệch giá trị.
  - Phát hiện ghép chéo số liệu giữa các dòng bảng (`CROSS_ROW_NUMBER_MISMATCH`).
  - Kiểm tra rò rỉ system prompt và kiểm duyệt đầu ra trước khi gửi tới người dùng.

---

## 6. Chuỗi Kiểm Toán SHA-256 & Duyệt 4 Mắt (4-Eyes HITL)

- **Audit Chain SHA-256 (`internal/httpapi/bootstrap.go`, `internal/store/pg/governance/`):** Mỗi bản ghi kiểm toán liên kết băm SHA-256 với bản ghi liền trước (append-only, fail-closed nếu ghi lỗi), cho phép xác minh toàn vẹn qua `GET /v1/audit/chain` và xuất gói tuân thủ qua `POST /v1/governance/compliance-export`.
- **4-Eyes Approval & ConfirmToken (`execution/approvals/`, `internal/httpapi/handlers_confirm.go`):** Hành động rủi ro cao yêu cầu người duyệt khác người đề xuất (tự duyệt trả `403`) và mã xác nhận dùng một lần (`ConfirmToken`) ký HMAC-SHA256 khóa chặt tham số thực thi.
