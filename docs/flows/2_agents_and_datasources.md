# LUỒNG 2: TẠO BOT (AI AGENT), DỮ LIỆU ĐẦU VÀO, HARNESS & XUẤT API KEY

---

## 1. Luồng này là gì?
Sau khi đã có **Workspace** (Luồng 1), người dùng có quyền `agents.manage` tạo và vận hành nhiều **Bot (AI Agent)** bên trong Workspace đó.

Hệ thống tập trung vào đúng **2 loại Bot lõi**:
1. **`rag_chatbot`** — Hỏi đáp tài liệu (Upload file PDF/DOCX/XLSX hoặc gắn URL → chạy luồng RAG S0→S10 + đối chiếu số liệu S9).
2. **`db_analyst`** — Phân tích dữ liệu từ Database (Kết nối DB thật chỉ đọc → đọc danh sách bảng → NL2SQL an toàn AST + Duyệt 4 mắt khi ghi).

---

## 2. Nguyên tắc Bắt buộc vs Tùy chọn

- **`agent_type` (Loại Bot):** **BẮT BUỘC** ngay tại Bước 1 (quyết định làn chạy và mở đúng công cụ ở Bước 2).
- **Dữ liệu đầu vào (Bước 2):** **TÙY CHỌN (Optional)** lúc tạo bản nháp (`draft`) để người tạo dựng khung Bot trước; nhưng **BẮT BUỘC** phải có ít nhất 1 nguồn hợp lệ trước khi bật chạy thật (`active`).

---

## 3. Quy trình 4 bước (Mục riêng `Bot Studio` tại `/bots`: Danh sách Bot ↔ Bot Studio)

- **Màn hình 1 — Danh sách Bot (`/bots`):** Hiển thị các Bot được phép thấy trong Workspace đang chọn, trạng thái (`draft / active / paused / archived`), quyền CRUD, cùng nút **`+ Tạo Bot mới`** và **`Cấu hình / Sửa`** trên từng dòng (nếu chưa có Workspace sẽ dẫn thẳng tới màn hình quản lý Workspace).
- **Màn hình 2 — Bot Studio (4 bước):**
  - **Tạo mới (Wizard):** Khóa Bước 2, 3, 4 cho đến khi hoàn tất Bước 1 → sinh bản ghi `draft` trong `eais_agents` → tự mở khóa và nhảy thẳng sang Bước 2.
  - **Sửa (từ Danh sách):** Nhảy tự do giữa cả 4 bước.
  - **Không hardcode mặc định:** Toàn bộ trường lựa chọn quan trọng (`Loại Bot`, `Port`, `SSL Mode`, phạm vi quyền API Key) đều để trống bắt người dùng chọn tường minh; mã định danh (`slug`) tự sinh từ tên hiển thị và cho phép chỉnh sửa.
  - **Xác nhận an toàn:** Mọi thao tác xóa Bot, gỡ nguồn dữ liệu hoặc thu hồi API Key đều mở hộp thoại xác nhận (`ConfirmDialog`).

### Bước 1 — Thông tin cơ bản & System Prompt (`eais_agents`)
- **Bắt buộc:** `agent_id` (tự sinh từ tên), `name`, `agent_type` (`rag_chatbot` hoặc `db_analyst`).
- **Tùy chọn (cập nhật sau được):** `description`, `system_prompt`.
- Trạng thái mặc định sau Bước 1: `draft`.

### Bước 2 — Dữ liệu đầu vào & Kiểm chứng thật (`eais_data_sources`)
*(Chỉ lo cắm dây dữ liệu thật & phạm vi tài liệu/bảng được nhìn thấy — tách biệt hoàn toàn với luật Harness ở Bước 3.)*
- **Với `rag_chatbot` (chỉ nhận `file` hoặc `url`):**
  - **Upload file thật** (PDF/DOCX/XLSX/TXT/MD → gọi thẳng `/v1/ingest/upload`, mở quyền theo capability `documents.manage` / `agents.manage`) + tick chọn danh sách **tài liệu đã nạp** (`/v1/documents`) để lưu `document_ids` thật vào Bot.
  - Hoặc gắn **đường dẫn Website công khai (`url`)** — kiểm tra chống SSRF (`safenet.ValidatePublicURL`), chặn IP nội bộ và metadata cloud (`400`).
- **Với `db_analyst` (chỉ nhận `database`):**
  - Nhập `Host / Port (1..65535) / Database / User / Password / SSLMode` (hoặc dán `DSN`).
  - Bấm **Test kết nối & Tải danh sách bảng** (`POST .../sources/test-db`):
    - Mở kết nối PostgreSQL thật với `statement_timeout = 10s`.
    - Kiểm tra và **từ chối ngay (`422`)** nếu tài khoản DB là `superuser` hoặc có quyền `BYPASSRLS`.
    - Đọc danh sách bảng thật từ `information_schema.tables` để người dùng tick chọn `allowed_tables`.
  - Khi lưu: chạy kiểm chứng lại (`test_before_save`) rồi mã hóa toàn bộ chuỗi DSN bằng AES-256-GCM qua `keyvault` vào `encrypted_secret` (không bao giờ trả ngược ra JSON).
  - **Chỉnh bảng sau khi lưu:** Bấm **`Chỉnh bảng`** trên nguồn DB đã gắn để tải lại danh sách bảng từ DSN mã hóa sẵn trong két mà **không cần nhập lại mật khẩu**.

### Bước 3 — Harness, Trần quyền CRUD & Kích hoạt (`eais_agents`)
*(Khóa luật cứng ngoài LLM kiểm soát cách Bot chạy trên dữ liệu ở Bước 2.)*
- **Trần quyền CRUD:** Chọn `read / create / update / delete / export` — Backend chặn `403` nếu vượt quá quyền hiện tại của người tạo trong Workspace.
- **Harness:** Chọn tầng model (`auto / fast / strong`), giới hạn số dòng (`max_rows`), thời gian chờ (`timeout_ms`), và các thao tác ghi bắt buộc qua **Duyệt 4 mắt**.
- **Readiness Gate khi chuyển `draft → active` (và tự hạ trạng thái):**
  - `rag_chatbot` chưa có nguồn `file` hoặc `url` đang `active` → **chặn `422`**.
  - `db_analyst` chưa có nguồn `database` đang `active` → **chặn `422`**.
  - Nếu gỡ mất nguồn dữ liệu cuối cùng của một Bot đang `active` → Backend **tự động hạ Bot về `draft`** (`demoted_to_draft: true`).

### Bước 4 — Xuất API Key riêng cho Bot (`eais_agent_keys`)
- Sinh khóa `eais_ak_...` gắn cứng vào `(tenant_id, workspace_id, agent_id, owner_sub)`, chỉ hiển thị 1 lần duy nhất (DB lưu SHA-256 hash).
- **Khóa trần kép (`403`):** `scopes` của API Key phải là tập con của cả **quyền Bot** và **quyền hiện tại của người tạo trong Workspace**.
- Kèm sẵn lệnh `cURL` tích hợp nhanh và nút **Thu hồi** tức thì.

---

## 4. Các nguyên tắc bảo mật bắt buộc
1. **Cô lập tuyệt đối:** Toàn bộ `eais_agents` và `eais_data_sources` bật `FORCE ROW LEVEL SECURITY` và khóa ngoại `ON DELETE CASCADE` theo `workspace_id`.
2. **Khóa khi lưu trữ:** Workspace ở trạng thái `archived` → chặn mọi thao tác tạo/sửa/xóa Bot, nguồn dữ liệu và API Key (`409 Conflict`).
3. **Thứ bậc cấp độ (`role_level`):** Không được sửa, xóa, gắn nguồn hay xuất Key cho Bot của thành viên có cấp độ ngang hoặc cao hơn mình (`403 Forbidden`).
4. **Nhật ký kiểm toán:** 100% thao tác tạo/sửa/xóa Bot, gắn/gỡ nguồn dữ liệu và tạo/thu hồi API Key đều được ghi vào `AuditChain`.
