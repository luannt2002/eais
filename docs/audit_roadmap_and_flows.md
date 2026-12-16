# BẢN ĐỒ KIẾN TRÚC, LỘ TRÌNH PHASE/STEP & ĐỊNH NGHĨA KẾT QUẢ — EAIS

> **Trạng thái (2026-12-16):** Đã hoàn tất Full-Flow SQL & `/v1/ask` Rewrite, Vault Encrypted DB Connection (`GET/POST/DELETE /v1/tools/sql/connection`), Anti-Regex Policy, và 3-Tier QA Harness (`L1=99%`, `L2=97%`, `L3=76%`, `-66.5%` tokens, `\$0.00038`/câu). `gatecheck` xác minh `836` tệp Go `0` vi phạm.
> **Nguyên tắc:** Tách bạch **Lộ trình Sản phẩm** (những gì người dùng cuối, quản trị viên và hệ thống doanh nghiệp trải nghiệm) khỏi **Phụ lục Kỹ thuật & Kỷ luật Code**; tuân thủ Luật Chia Step Gắn Kết (Cohesive Flow Rule) và chuẩn **Results-Oriented (KPI/OKR đo lường được)** của Frontier Lab.

---

## PHẦN 1: TỔNG QUAN GIÁ TRỊ CỐT LÕI & BẢN ĐỒ NỀN TẢNG DÙNG CHUNG

### 1. Lợi Thế Cạnh Tranh Tất Định Của EAIS (Anti-Wrapper Structural Moat)
Khi các mô hình nền tảng (OpenAI, Anthropic, Google) ngày càng thông minh và tự tích hợp sẵn system prompt bảo mật cơ bản, bất kỳ lớp "bọc prompt" (prompt wrapper) nào cũng sẽ bị nuốt chửng. Giá trị sống còn của **EAIS** không nằm ở việc "nhắc LLM ngoan hơn", mà nằm ở **hạ tầng thực thi tất định (Deterministic Infrastructure)** và **ngữ cảnh nội bộ doanh nghiệp** mà model bên ngoài không thể tự có:

1. **Cô lập dữ liệu đa khách hàng tận tầng CSDL (`FORCE RLS` + JWT Identity):** `tenant_id` và `workspace_id` luôn được rút từ token xác thực tại middleware biên ([platform/httpsec/](../platform/httpsec/)), tuyệt đối không tin request body. PostgreSQL ép `FORCE ROW LEVEL SECURITY` ([db/migrations/](../db/migrations/), [platform/pgstore/](../platform/pgstore/)).
2. **Toán học chính xác tuyệt đối (`*big.Rat`) & Kiểm toán S9:** Mọi con số tài chính, đơn giá, bảng biểu và bằng chứng từ tài liệu được đối chiếu bằng phân số chính xác tuyệt đối ([core/decimal/](../core/decimal/)), chặn sai số làm tròn số thực và bịa số qua bộ kiểm chứng S9 ([reliability/validation/](../reliability/validation/)).
3. **Phòng thủ SQL 4 lớp bằng AST & Role DB (Zero-Trust NL2SQL):** Không tin lời dặn dò LLM (`"chỉ sinh SELECT"`). Mọi câu SQL đều đi qua bộ phân tích cú pháp AST ([execution/sqlguard/](../execution/sqlguard/)) kiểm tra whitelist bảng, CTE, cột nhạy cảm, `VerifyRowScope` (chống `OR 1=1` / `UNION`), và chạy dưới PostgreSQL role chỉ đọc (`rolsuper=false`, `rolbypassrls=false`, `pgx.ReadOnly`, `statement_timeout=10s`).
4. **Duyệt 4 mắt (HITL 4-Eyes Approval) cho hành động thay đổi dữ liệu:** Mọi thao tác ghi có kiểm soát (`sql.write:<id>`, `commands`) bắt buộc tạo phiếu chờ người thứ hai phê duyệt độc lập trước khi chạm DB thật ([execution/approvals/](../execution/approvals/)).
5. **Tối ưu "Good & Cheap" & Chống khóa nhà cung cấp (Multi-Provider Routing):** `TieredGateway` ([intelligence/models/tiered_gateway.go](../intelligence/models/tiered_gateway.go)) tự động phân tầng tác vụ đơn giản sang model rẻ/nhanh (`Fast`) và chỉ leo thang lên model mạnh (`Strong`) khi cần thiết hoặc khi `Fast` lỗi.

---

### 2. Shared Foundations (Các Nền Tảng Dùng Chung Xuyên Suốt)
Đây là các thư viện và hợp đồng nền tảng dùng chung cho mọi Phase, **không tách thành Step sản phẩm riêng**:

- **Hợp đồng dữ liệu & Danh tính nền (`core/contracts/`):** Định nghĩa `Principal` *(thẻ căn cước số của người gọi)*, `TenantID`, `WorkspaceID`, `Draft`, `Usage`, `Evidence`, mã lỗi chuẩn `FaultInput`/`FaultPolicy`/`FaultCode`.
- **Toán học chính xác (`core/decimal/`):** Số học `*big.Rat` *(phân số chính xác tuyệt đối, không bị sai số dấu phẩy động)* dùng cho cả tính tiền/số liệu RAG và `EstimateSQLRequestCostUSD` ([execution/sqlguard/unit_cost.go](../execution/sqlguard/unit_cost.go)).
- **Chuẩn hóa văn bản (`data/normalization/`):** Chuẩn hóa Unicode NFC, tách/gộp từ khóa tiếng Việt không dấu/teencode.
- **Định tuyến & Cổng Model phân tầng (`intelligence/models/`):** `TieredGateway` (Fast/Strong fallback), `MeteredModel` (đếm token).
- **Chuỗi Kiểm toán Chống Chối Bỏ (`observability/traces/` + `platform/pgstore/`):** `AuditChain` băm nối tiếp (`hash-chain`) và `Sanitize` che bí mật trước khi ghi log.
- **Biên bảo mật HTTP & Khóa (`platform/httpsec/`, `platform/keyvault/`, `platform/safenet/`):** Chống SSRF, kiểm soát `Host`, rate-limit theo IP & Principal, mã hóa khóa.

---

## PHẦN 2: TOÀN BỘ LỘ TRÌNH CÁC PHASE & CHI TIẾT TỪNG STEP

### PHASE 1: THIẾT LẬP DOANH NGHIỆP, DANH TÍNH & BẢO MẬT BIÊN
- **Mục tiêu kinh doanh & Giá trị:** Đưa một doanh nghiệp mới (như `acme`) vào hệ thống với ranh giới dữ liệu cách ly tuyệt đối theo từng workspace (`ops_bot`, `crm`), xác thực qua SSO doanh nghiệp và kiểm soát quyền hạn rõ ràng.
- **Định nghĩa Kết quả Phase 1 (KPI / OKR):**
  - **Cross-Tenant / Cross-Workspace Leak Rate:** `0%` (100% request bị khóa chặt bởi `Principal` + `FORCE RLS`).
  - **RBAC Enforcement Rate:** `100%` (nhân viên `staff` không thể gọi endpoint quản trị `adminOnly` / `humanAdminOnly`).
  - **Nhịp review & Phản ứng:** Review **sau mỗi thay đổi liên quan `auth`/`policy`/`pgstore`**. Nếu lọt quyền -> dừng toàn bộ feature, vá ngay tại `middleware.go` & `FORCE RLS`.

#### Step 1.1: Đăng nhập SSO Doanh Nghiệp, Cấp Token & Tính Quyền RBAC — `[ACTIVE]`
1. **Câu chuyện luồng nghiệp vụ:** Anh Nguyễn Văn A (nhân viên của `acme`) bấm "Đăng nhập SSO" trên màn hình console ([LoginPage.tsx](../ui/web/src/pages/LoginPage.tsx)). Hệ thống xác thực chữ ký JWT từ SSO Portal ([tools/sso-portal/](../tools/sso-portal/)), tra cứu tư cách thành viên (`tenant_id=acme`, `workspace_id=ops_bot`, `role=staff`) trong PostgreSQL, tính tập quyền RBAC và trả về hồ sơ tại `GET /v1/auth/me`. Từ lúc này, mọi request của anh A đều mang theo chiếc phong bì danh tính `Principal` *(thẻ căn cước gắn chặt tenant/workspace)* mà không thể tự giả mạo `tenant_id` trong body JSON.
2. **Định nghĩa Kết quả & Tiêu chí Đạt:** `100%` request thiếu/sai chữ ký JWT bị từ chối (`401`); `staff` bị chặn `403` khi gọi API cấu hình `admin`; `GET /v1/auth/me` trả đúng vai trò & scope.
3. **Feature Map Kỹ Thuật:**
   - Files: [internal/httpapi/handlers_sso.go](../internal/httpapi/handlers_sso.go), [internal/httpapi/middleware.go](../internal/httpapi/middleware.go), [core/auth/](../core/auth/), [core/policy/](../core/policy/).
   - Lệnh verify: `go test -count=1 ./core/auth/... ./core/policy/... ./internal/httpapi -run "TestMutatingRoutesEnforceRBACMiddleware|TestSSO"`
4. **Điểm cắm Debug cho người mới:** Mở [internal/httpapi/middleware.go](../internal/httpapi/middleware.go) rồi đến [internal/httpapi/handlers_sso.go](../internal/httpapi/handlers_sso.go); đặt Breakpoint tại `TestMutatingRoutesEnforceRBACMiddleware` trong [security_controls_test.go](../internal/httpapi/security_controls_test.go).

#### Step 1.2: Khởi tạo & Đồng bộ Cấu hình Tenant / Project Pack (UI + CLI) — `[ACTIVE]`
1. **Câu chuyện luồng nghiệp vụ:** Quản trị viên của `acme` nạp gói cấu hình tri thức và Project Pack (`allowed_tables`, `tables_semantic`, `relationships`, `business_rules`, `sql_templates`, `row_scope_rules`) cho workspace `ops_bot` thông qua giao diện [OperationsPage.tsx](../ui/web/src/pages/OperationsPage.tsx), endpoint `POST /v1/tools/sql/pack`, hoặc qua CLI `eais pack apply -file ops_bot_project_pack.json`. Hệ thống kiểm tra hợp lệ cấu trúc pack, cách ly theo khóa `(tenant_id, workspace_id)` và lưu bền vững xuống PostgreSQL (`eais_sql_packs`, `eais_sql_templates`) nên khởi động lại server không bị mất cấu hình.
2. **Định nghĩa Kết quả & Tiêu chí Đạt:** `PROJECT_PACK_LINT: blockers=0`; nạp pack thành công bằng cả HTTP API lẫn CLI (`-dry-run` và live); dữ liệu còn nguyên sau khi restart server.
3. **Feature Map Kỹ Thuật:**
   - Files: [core/tenant/pack.go](../core/tenant/pack.go), [platform/pgstore/sql_store.go](../platform/pgstore/sql_store.go), [internal/cli/cmd_pack_apply.go](../internal/cli/cmd_pack_apply.go), [internal/httpapi/handlers_sql_workflow.go](../internal/httpapi/handlers_sql_workflow.go).
   - Lệnh verify: `go test -count=1 ./core/tenant/... ./internal/cli/... -run "TestCmdPackApply|Test"`
4. **Điểm cắm Debug cho người mới:** Mở [internal/cli/cmd_pack_apply.go](../internal/cli/cmd_pack_apply.go) rồi đến [platform/pgstore/sql_store.go](../platform/pgstore/sql_store.go); đặt Breakpoint tại `TestCmdPackApplyDryRunAndHTTP` trong [cmd_pack_apply_test.go](../internal/cli/cmd_pack_apply_test.go).

---

### PHASE 2: NẠP TRI THỨC & HỎI ĐÁP TÀI LIỆU KIỂM TOÁN CHÍNH XÁC (RAG S0–S10)
- **Mục tiêu kinh doanh & Giá trị:** Giúp nhân viên tra cứu hàng nghìn trang tài liệu nội bộ (PDF, DOCX, bảng biểu) và nhận câu trả lời có trích dẫn nguồn gốc, không bịa đặt số liệu.
- **Định nghĩa Kết quả Phase 2 (KPI / OKR):**
  - **RAG End-to-End Latency (`POST /v1/ask`):** `p95 <= 800ms` (tách riêng khỏi NL2SQL).
  - **S9 Numeric & Citation Fidelity:** `0` ca bịa số (`CROSS_ROW_NUMBER_MISMATCH`, `CLAIM_UNBOUND`) lọt qua lớp kiểm định.
  - **Nhịp review & Phản ứng:** Review **hàng tuần** qua `prod_suite.py`. Nếu tỷ lệ miss bằng chứng tăng -> kiểm tra bộ phân đoạn (chunking) và ngưỡng CRAG.

#### Step 2.1: Nạp, Làm Sạch, Chuẩn Hóa Thực Thể & Lưu Trữ Bảng Biểu — `[ACTIVE]`
1. **Câu chuyện luồng nghiệp vụ:** Admin tải lên tệp báo giá hoặc quy trình PDF/DOCX trên [IngestPage.tsx](../ui/web/src/pages/IngestPage.tsx) (`POST /v1/ingest/upload`). Luồng xử lý đọc định dạng tài liệu ([data/ingestion/](../data/ingestion/)), tách bảng biểu thành các dòng "chân lý gốc" (Source of Truth), chuẩn hóa thực thể ([data/entityresolution/](../data/entityresolution/)), cắt đoạn thông minh và đánh chỉ mục cả từ khóa (BM25) lẫn vector ngữ nghĩa (`pgvector`) trong PostgreSQL.
2. **Định nghĩa Kết quả & Tiêu chí Đạt:** Tài liệu sau ingest truy vấn được ngay qua `BM25 + pgvector`; bảng số liệu giữ nguyên đơn vị và giá trị gốc không bị gãy cột.
3. **Feature Map Kỹ Thuật:**
   - Files: [data/ingestion/docx_markdown.go](../data/ingestion/docx_markdown.go), [data/sourceoftruth/](../data/sourceoftruth/), [intelligence/rag/chunk/](../intelligence/rag/chunk/).
   - Lệnh verify: `go test -count=1 ./data/... ./intelligence/rag/chunk/...`
4. **Điểm cắm Debug cho người mới:** Mở [data/ingestion/docx_markdown.go](../data/ingestion/docx_markdown.go) và [data/sourceoftruth/](../data/sourceoftruth/).

#### Step 2.2: Hỏi Đáp RAG 11 Chặng (S0→S10) Kèm Kiểm Chứng S9 & DLP — `[ACTIVE]`
1. **Câu chuyện luồng nghiệp vụ:** Nhân viên gõ *"Chính sách hoàn tiền gói Enterprise là bao nhiêu ngày?"* trên [QueryPage.tsx](../ui/web/src/pages/QueryPage.tsx) (`POST /v1/ask`). Yêu cầu đi qua phễu 11 chặng ([core/pipeline/ask.go](../core/pipeline/ask.go)): chặn prompt tiêm nhiễm / chính sách (S0–S1), phân loại ý định ([intelligence/intent/](../intelligence/intent/)), tìm kiếm lai `BM25 + pgvector + RRF + CRAG` ([intelligence/rag/retrieve/](../intelligence/rag/retrieve/)), sinh câu trả lời từ bằng chứng, rồi đi qua trạm kiểm toán S9 ([reliability/validation/](../reliability/validation/)) đối chiếu từng con số với đoạn gốc bằng `*big.Rat` và lọc rò rỉ dữ liệu nhạy cảm (DLP) trước khi hiển thị.
2. **Định nghĩa Kết quả & Tiêu chí Đạt:** Câu hỏi đủ bằng chứng trả lời kèm trích dẫn (`EvidencePage`); câu hỏi thiếu bằng chứng hoặc sai số bị S9 từ chối an toàn, không bịa đặt.
3. **Feature Map Kỹ Thuật:**
   - Files: [core/pipeline/ask.go](../core/pipeline/ask.go), [intelligence/rag/retrieve/](../intelligence/rag/retrieve/), [reliability/validation/](../reliability/validation/).
   - Lệnh verify: `go test -count=1 ./core/pipeline/... ./reliability/validation/...`
4. **Điểm cắm Debug cho người mới:** Mở [core/pipeline/ask.go](../core/pipeline/ask.go) rồi [reliability/validation/](../reliability/validation/); đặt Breakpoint trong `core/pipeline/*_test.go`.

---

### PHASE 3: TÁC TỬ DỮ LIỆU DOANH NGHIỆP & HÀNH ĐỘNG CÓ KIỂM SOÁT (PROJECT DB AGENT & HITL 4 MẮT)
- **Mục tiêu kinh doanh & Giá trị:** Cho phép chủ dự án và nhân viên hỏi số liệu trực tiếp từ cơ sở dữ liệu nghiệp vụ (như `acme / ops_bot`) bằng tiếng Việt tự nhiên (kể cả không dấu/teencode, hỏi nối tiếp nhiều lượt), nhưng tuyệt đối an toàn nhờ Template-First, AST `sqlguard` và duyệt 4 mắt cho lệnh ghi.
- **Định nghĩa Kết quả Phase 3 (KPI / OKR):**
  - **Tỷ lệ chặn Bypass `RowScopeFilters`, Sensitive Columns & Write-Block:** `100%` (`0` ca bypass qua `OR 1=1`, `UNION`, CTE lén đọc bảng cấm).
  - **Golden Oracle Match Rate (40 câu đại diện 5 nhóm):** `>= 95%` (đã đạt `40/40 = 100.0%` ở chế độ plan/guardrail); **False Refusal Rate:** `<= 5%` (đã đạt `0/32 = 0.0%`).
  - **Live DB Numeric Accuracy:** `100%` khớp số liệu thật khi cấu hình `EAIS_PROJECT_RO_DSN`.
  - **Nhịp review & Phản ứng:** Review **hàng tuần & sau mỗi lần onboard DB mới**. Nếu `False Refusal > 5%` -> kiểm tra `SelectRelevantTables` và `extractCTENames`.

#### Step 3.1: Đọc Schema Trực Tiếp (Read-Only + Singleflight) & Hỏi Đáp Dữ Liệu Đa Lượt (Template-First + NL2SQL) — `[ACTIVE]`
1. **Câu chuyện luồng nghiệp vụ:** Anh Nguyễn Văn A hỏi ngay trên Chat chính (`/v1/ask` qua `ProjectDBExecutor`) hoặc Project Agent Studio (`POST /v1/tools/sql/plan`): *"Tôi có bao nhiêu con bot?"*.
   - Nếu khớp mẫu duyệt sẵn (`sql_templates`), hệ thống chạy ngay không cần LLM.
   - Nếu là câu hỏi mới, hệ thống kiểm tra cache schema 5 phút (`singleflight` gộp tải để không đánh sập DB gốc), nhận diện thiếu chiều phân nhóm -> hỏi ngược `needs_clarification` (*"Bạn muốn xem theo `status` hay `channel_type`?"*), lưu phiên vào PostgreSQL (`SQLSessionStore`).
   - Khi anh A đáp *"theo trạng thái"* hoặc hỏi nối tiếp *"So sánh số tin nhắn tháng này và tháng trước"* / *"dem bot hnay"*, bộ sinh SQL tạo truy vấn `SELECT` (có `COUNT(DISTINCT ...)` chống nhân bản dòng 1-N và hỗ trợ CTE hợp lệ `WITH ...`), đi qua AST `sqlguard` + `VerifyRowScope` (ép điều kiện phạm vi ở top-level `AND`) + `StripSensitiveRow` rồi trả kết quả kèm `human_logic`.
2. **Định nghĩa Kết quả & Tiêu chí Đạt:** Giữ đúng ngữ cảnh qua nhiều lượt trên cả `/v1/ask` và `/v1/tools/sql/plan`; `100%` chặn `DELETE`/`UPDATE`/`DROP`/cột nhạy cảm/bảng ngoài whitelist; đạt `>= 95%` trên bộ Golden 40.
3. **Feature Map Kỹ Thuật:**
   - Files: [execution/sqlguard/workflow.go](../execution/sqlguard/workflow.go), [execution/sqlguard/policy.go](../execution/sqlguard/policy.go), [execution/sqlguard/row_scope.go](../execution/sqlguard/row_scope.go), [platform/pgstore/schema_introspect.go](../platform/pgstore/schema_introspect.go), [internal/runtime/project_db_executor.go](../internal/runtime/project_db_executor.go).
   - Lệnh verify: `go test -count=1 ./execution/sqlguard/... ./platform/pgstore/... ./internal/runtime/...`
4. **Điểm cắm Debug cho người mới:** Mở [execution/sqlguard/workflow.go](../execution/sqlguard/workflow.go) và [execution/sqlguard/row_scope.go](../execution/sqlguard/row_scope.go); đặt Breakpoint tại `TestRowScopeRejectsOR1Eq1Bypass` trong [row_scope_test.go](../execution/sqlguard/row_scope_test.go).

#### Step 3.2: Nghiệm Thu Số Liệu Live DB Thật Trên Dự Án Khách Hàng (`EAIS_PROJECT_RO_DSN`) — `[PARTIAL / UNWIRED]`
1. **Câu chuyện luồng nghiệp vụ:** Admin cấu hình biến môi trường `EAIS_PROJECT_RO_DSN` *(chuỗi kết nối PostgreSQL chỉ đọc)* và chạy `project_owner_audit.py --execute-live-db`. Hệ thống kết nối DB `ops_bot` thật dưới role chỉ đọc (`rolsuper=false`, `rolbypassrls=false`), đối chiếu schema thực tế và chạy các truy vấn đếm bot/user/tin nhắn để xác nhận số liệu khớp 100% ngoài thực tế.
2. **Định nghĩa Kết quả & Tiêu chí Đạt:** `live_db_introspect` chuyển từ `BLOCKED_UNCONFIGURED` sang `PASS`; `FAIL=0`, `BLOCKED_UNCONFIGURED=0` trên tập Golden Oracle chạy DB thật.
3. **Feature Map Kỹ Thuật:**
   - Files: [platform/pgstore/schema_introspect.go](../platform/pgstore/schema_introspect.go), [scripts/uat/project_owner_audit.py](../scripts/uat/project_owner_audit.py).
   - Điểm đứt gãy hiện tại: Code kiểm chứng đã sẵn sàng nhưng biến môi trường `EAIS_PROJECT_RO_DSN` chưa được nạp trong môi trường UAT hiện tại.
   - Lệnh verify: `python3 scripts/uat/project_owner_audit.py --pack .uat/ops_bot_project_pack.json --use-token-tenant --execute-live-db --golden-file scripts/uat/ops_bot_golden_40.json`
4. **Điểm cắm Debug cho người mới:** Mở [platform/pgstore/schema_introspect.go](../platform/pgstore/schema_introspect.go) (`connectSafeReadOnly`) và [scripts/uat/project_owner_audit.py](../scripts/uat/project_owner_audit.py).

#### Step 3.3: Xem Trước Lệnh Ghi & Thực Thi Sau Duyệt 4 Mắt (`sql.write:` + Approvals) — `[ACTIVE]`
1. **Câu chuyện luồng nghiệp vụ:** Nhân viên muốn cập nhật trạng thái một bản ghi qua template cho phép ghi (`POST /v1/tools/sql/write-preview` với `submit=true`). Hệ thống render trước câu lệnh, chặn tuyệt đối `DELETE`/`DROP`/`TRUNCATE`, tạo phiếu chờ duyệt `sql.write:<id>`. Người thứ hai (Reviewer/Admin) vào màn hình duyệt (`POST /v1/approvals/{id}/decide`), khi bấm Approve, `approvalsDecide` gọi `ExecApprovedWriteSQL` thực thi trong transaction an toàn và ghi vết vào Audit Chain.
2. **Định nghĩa Kết quả & Tiêu chí Đạt:** `100%` ca `DELETE` bị chặn ở `422`; `100%` luồng `write-preview -> approve -> ExecApprovedWriteSQL -> audit` chạy khép kín.
3. **Feature Map Kỹ Thuật:**
   - Files: [execution/sqlguard/write_preview.go](../execution/sqlguard/write_preview.go), [internal/httpapi/handlers_approvals.go](../internal/httpapi/handlers_approvals.go), [platform/pgstore/sql_store.go](../platform/pgstore/sql_store.go).
   - Lệnh verify: `go test -count=1 ./internal/httpapi -run "TestToolSQLWritePreview|TestApprovals"`
4. **Điểm cắm Debug cho người mới:** Mở [internal/httpapi/handlers_approvals.go](../internal/httpapi/handlers_approvals.go) và [execution/sqlguard/write_preview.go](../execution/sqlguard/write_preview.go); đặt Breakpoint tại `TestToolSQLWritePreviewAndCache` trong [sql_workflow_test.go](../internal/httpapi/sql_workflow_test.go).

---

### PHASE 4: VẬN HÀNH ĐA KÊNH, TỰ ĐỘNG HÓA & TỐI ƯU "GOOD & CHEAP"
- **Mục tiêu kinh doanh & Giá trị:** Đưa EAIS ra các kênh chat thật (Zalo / Webchat qua `ChatBridge`), xử lý tự nhiên tin nhắn dồn dập/ảnh/tệp và giữ chi phí vận hành dưới `$0.002 / request` nhờ định tuyến model phân tầng.
- **Định nghĩa Kết quả Phase 4 (KPI / OKR):**
  - **Control Layer Overhead (auth + RLS + SQLGuard + AST, không tính chờ LLM):** `p95 <= 50ms`.
  - **End-to-End NL2SQL Latency:** Template/Cache Hit `p95 <= 250ms` | Cache Miss gọi LLM `p95 <= 2.5s`.
  - **Unit Cost Ceiling:** `< $0.002 / request` đo bằng `*big.Rat`.
  - **Burst Merge Rate:** `100%` chuỗi tin nhắn liên tiếp trong cửa sổ `EAIS_CHATBRIDGE_BURST_DEBOUNCE_MS` gộp thành `1` lượt xử lý.
  - **Nhịp review & Phản ứng:** Review **2 ngày/lần** ở chặng tối ưu chi phí. Nếu Unit Cost vượt `$0.002` -> promote các câu lặp lại thành `sql_templates`.

#### Step 4.1: Tiếp Nhận Đa Kênh ChatBridge, Gom Tin Burst & Xử Lý Media/File — `[ACTIVE]`
1. **Câu chuyện luồng nghiệp vụ:** Khách hàng nhắn dồn 3 tin liên tiếp trên Zalo trong 1.5 giây (*"Anh ơi"*, *"cho em xem"*, *"số bot tháng này"*). `ChatBridge` xác thực Bearer token constant-time, kiểm tra chống SSRF `callback_url`, gom 3 tin thành 1 ý hỏi duy nhất qua `BurstBuffer` ([internal/chatbridge/burst.go](../internal/chatbridge/burst.go)), tách/nạp tệp đính kèm hoặc ảnh qua `media_pipeline.go`, rồi chuyển sang `/v1/ask` (nơi `ProjectDBExecutor` có thể trả lời cả tài liệu lẫn số liệu DB).
2. **Định nghĩa Kết quả & Tiêu chí Đạt:** `100%` 3 tin burst gộp thành 1 lần gọi `answerer.ask`; chặn `100%` callback URL ngoài whitelist.
3. **Feature Map Kỹ Thuật:**
   - Files: [internal/chatbridge/bridge.go](../internal/chatbridge/bridge.go), [internal/chatbridge/burst.go](../internal/chatbridge/burst.go), [internal/chatbridge/env.go](../internal/chatbridge/env.go), [internal/chatbridge/media_pipeline.go](../internal/chatbridge/media_pipeline.go).
   - Lệnh verify: `go test -count=1 ./internal/chatbridge/...`
4. **Điểm cắm Debug cho người mới:** Mở [internal/chatbridge/bridge.go](../internal/chatbridge/bridge.go) (`collectBurst`) và [internal/chatbridge/burst.go](../internal/chatbridge/burst.go); đặt Breakpoint tại `TestBridgeBurstDebounceMergesThreeMessages` trong [burst_test.go](../internal/chatbridge/burst_test.go).

#### Step 4.2: Phản Hồi Đang Xử Lý (Typing/Ack) & Vision-to-DB Tự Động — `[PLANNED]`
1. **Câu chuyện luồng nghiệp vụ:** Khi khách hàng gửi ảnh hóa đơn hoặc câu hỏi phân tích phức tạp mất >3 giây, `ChatBridge` gửi ngay callback trạng thái `"Đang tra cứu dữ liệu..."` để người dùng không tưởng bot bị treo; đồng thời ảnh hóa đơn sau khi OCR có thể trích xuất mã đơn/số tiền đẩy thẳng sang truy vấn DB đối chiếu.
2. **Định nghĩa Kết quả & Tiêu chí Đạt:** `100%` lượt xử lý >3s gửi ack trước khi trả kết quả cuối; `0` timeout giả trên kênh chat.
3. **Feature Map Kỹ Thuật:** Dự kiến mở rộng tại [internal/chatbridge/delivery.go](../internal/chatbridge/delivery.go) và [internal/chatbridge/media_pipeline.go](../internal/chatbridge/media_pipeline.go).
4. **Điểm cắm Debug cho người mới:** Mở [internal/chatbridge/delivery.go](../internal/chatbridge/delivery.go) và [internal/chatbridge/media_pipeline.go](../internal/chatbridge/media_pipeline.go).

#### Step 4.3: Phân Tầng Model "Good & Cheap" & Bộ Nhớ Đệm Kế Hoạch (`TieredGateway` + `SQLPlanCache`) — `[ACTIVE]`
1. **Câu chuyện luồng nghiệp vụ:** Với câu hỏi NL2SQL ngắn gọn (`RawPrompt: true`, `<= 3500` ký tự), `TieredGateway` định tuyến sang model `Fast` rẻ/nhanh để sinh SQL; nếu `Fast` lỗi hoặc từ chối, hệ thống tự động leo thang sang `Strong` không trả lỗi thô cho user. Các câu hỏi truy vấn lặp lại khớp `SQLPlanCache` (TTL 5 phút) trả kết quả ngay ở tầng kiểm soát dưới `0.1ms`.
2. **Định nghĩa Kết quả & Tiêu chí Đạt:** `ControlLayerOverhead` `< 50ms`; `TieredGateway` định tuyến đúng `RawPrompt` sang `Fast` và fallback `Strong` khi `Fast` lỗi; tính chính xác chi phí từng lượt qua `EstimateSQLRequestCostUSD`.
3. **Feature Map Kỹ Thuật:**
   - Files: [intelligence/models/tiered_gateway.go](../intelligence/models/tiered_gateway.go), [execution/sqlguard/session.go](../execution/sqlguard/session.go), [execution/sqlguard/unit_cost.go](../execution/sqlguard/unit_cost.go).
   - Lệnh verify: `go test -count=1 ./intelligence/models/... ./execution/sqlguard/... -run "TestTieredGateway|TestControlLayerOverhead|TestEstimateSQLRequestCostUSD"`
4. **Điểm cắm Debug cho người mới:** Mở [intelligence/models/tiered_gateway.go](../intelligence/models/tiered_gateway.go) (`ShouldUseFast`); đặt Breakpoint tại `TestTieredGatewayRawPromptRouting` trong [tiered_gateway_test.go](../intelligence/models/tiered_gateway_test.go).

---

### PHASE 5: QUAN SÁT, ĐÁNH GIÁ CHẤT LƯỢNG & NHÂN BẢN ĐA DOANH NGHIỆP
- **Mục tiêu kinh doanh & Giá trị:** Đảm bảo người vận hành soi được nguyên nhân mọi ca chậm/lỗi/tốn tiền trong <2 phút, chứng minh chất lượng qua Golden Oracle và nhân bản nhanh cho nhiều doanh nghiệp mới.
- **Định nghĩa Kết quả Phase 5 (KPI / OKR):**
  - **Telemetry Coverage:** `100%` request `/v1/tools/sql/*` ghi đủ `llm_ms`, `db_ms`, `tokens`, `cost_usd`, `matched_template_id`, và sự kiện `sql.plan` / `sql.plan.blocked` vào Audit Chain.
  - **North Star Result:** `>= 5` workspace doanh nghiệp chạy thật ổn định (`FAIL=0`), `0` dòng Go hardcode cho từng khách hàng.

#### Step 5.1: Telemetry Chi Tiết, Audit Chain & Bảng Điều Khiển Phân Tích — `[ACTIVE]`
1. **Câu chuyện luồng nghiệp vụ:** Ops hoặc Project Owner mở [AnalyticsPage.tsx](../ui/web/src/pages/AnalyticsPage.tsx) hoặc xem `diagnostic` trả về từ `/v1/tools/sql/plan`. Hệ thống hiển thị rõ thời gian chờ LLM (`llm_ms`), thời gian chạy PostgreSQL (`db_ms`), số token tiêu thụ (`tokens`), chi phí USD chính xác (`cost_usd`), bảng được chọn (`selected_tables`), và chuỗi hash-chain kiểm toán (`GET /v1/audit/chain`) ghi nhận cả những ca bị chặn (`sql.plan.blocked`).
2. **Định nghĩa Kết quả & Tiêu chí Đạt:** `100%` response có `SQLDiagnostic` đầy đủ thời gian & chi phí; `GET /v1/audit/chain` trả `valid=true`.
3. **Feature Map Kỹ Thuật:**
   - Files: [execution/sqlguard/diagnostic.go](../execution/sqlguard/diagnostic.go), [internal/httpapi/handlers_sql_workflow.go](../internal/httpapi/handlers_sql_workflow.go), [observability/traces/](../observability/traces/).
   - Lệnh verify: `go test -count=1 ./internal/httpapi/... -run "TestToolSQL"`
4. **Điểm cắm Debug cho người mới:** Mở [execution/sqlguard/diagnostic.go](../execution/sqlguard/diagnostic.go) và [internal/httpapi/handlers_sql_workflow.go](../internal/httpapi/handlers_sql_workflow.go).

#### Step 5.2: Bộ Kiểm Chứng Tự Động Toàn Diện (Golden 40 + Dynamic QA Harness 100–200 Câu + RAG Evals) — `[ACTIVE]`
1. **Câu chuyện luồng nghiệp vụ:** Trước khi bàn giao cho một doanh nghiệp mới hoặc sau mỗi lần chỉnh prompt/pack, đội vận hành chạy song song:
   - **Bộ kiểm chứng tĩnh (`Golden 40` + `evals/` Sealed Oracle)** để khóa các ca bất biến nền.
   - **Bộ kiểm chứng sinh động (`eais-dynamic-qa-harness` / [scripts/uat/dynamic_qa_harness.py](../scripts/uat/dynamic_qa_harness.py))** tự đọc schema/pack của bất kỳ bot nào, sinh ngẫu nhiên **100–200 câu mới mỗi lượt** (tránh cache bias) trên cả `/v1/tools/sql/plan` lẫn `/v1/ask`, tự động soi lỗi ngữ nghĩa (`STAR_SELECT_USED`, `OVER_JOIN`, `MISSING_COUNT_DISTINCT`, `MISSING_SOFT_DELETE_FILTER`, `TIMEZONE_MISSING`) và ghi trace từng bước (`selected_tables`, `llm_ms`, `db_ms`, `tokens`, `cost_usd`).
2. **Định nghĩa Kết quả & Tiêu chí Đạt:** `Golden Match Rate >= 95%` (`40/40 = 100.0%`), `False Refusal Rate <= 5%` (`0.0%`), `Dynamic QA >= 95%` (`98/98 = 100.0%`, `0` semantic warnings), `UNIFIED /v1/ask` `3/3 PASS`, `evals` pass 100%.
3. **Feature Map Kỹ Thuật:**
   - Files: [scripts/uat/dynamic_qa_harness.py](../scripts/uat/dynamic_qa_harness.py), [.agents/skills/eais-dynamic-qa-harness/SKILL.md](../.agents/skills/eais-dynamic-qa-harness/SKILL.md), [scripts/uat/project_owner_audit.py](../scripts/uat/project_owner_audit.py), [evals/](../evals/).
   - Lệnh verify: `python3 scripts/uat/dynamic_qa_harness.py --pack .uat/<project>_project_pack.json --use-token-tenant --count 100 --pace-ms 550 --test-unified-ask`
4. **Điểm cắm Debug cho người mới:** Mở [scripts/uat/dynamic_qa_harness.py](../scripts/uat/dynamic_qa_harness.py) và [scripts/uat/project_owner_audit.py](../scripts/uat/project_owner_audit.py).

---

## PHẦN 3: LỘ TRÌNH TIẾP THEO (NEXT PHASES — CHỐT ĐỂ LÀM TIẾP)

> **Đã hoàn tất & đẩy lên `origin/main` (`1a4956a`):** Full-Flow SQL Workflow 4 trạm (`workflow.go` `238` dòng, `intent_policy.go` `0 regexp`), đồng bộ session `/v1/tools/sql/plan` ↔ `/v1/ask`, Vault Encrypted DB Connection (`AES-256-GCM`) + UI `ProjectAgentStudioCard`, KV Prefix Cache + nén prompt (`-66.5%` tokens), và 3-Tier QA Harness (`agentic_conversation_qa.py`, 100 câu trong `~3.5` phút).

| Phase / STT | Hạng mục tiếp theo | Trạng thái | Mục tiêu KPI hoàn thành | Ưu tiên |
|---|---|---|---|---|
| **Phase A.1** | **Duyệt Core Codeowner (`platform/pgstore/schema_introspect.go`)** | `[READY_FOR_REVIEW]` | Human review & xác nhận `connectSafeDSN` / `TestReadOnlyDSN` trước khi deploy production. | **P0** |
| **Phase A.2** | **Nghiệm thu DB PostgreSQL Read-Only thật (`--execute-live-db`)** | `[READY_FOR_DSN]` | Cấu hình DB thật qua Web Console **Vault AES-256** (hoặc `EAIS_PROJECT_RO_DSN`), chạy `agentic_conversation_qa.py --execute-live-db` đạt `L1=100%`, `L2=100%`, `L3>=85%`. | **P0** |
| **Phase B.1** | **Nạp 8–12 `SQLReportTemplate` cho câu thống kê lặp** | `[PLANNED]` | 80% câu hỏi quản trị định kỳ chạy Template-First (`0` tokens, `< 5ms`, `\$0.00`). | **P1** |
| **Phase B.2** | **ChatBridge Typing / Ack > 3s & Streaming UI** | `[PLANNED]` | Kênh Zalo/Telegram phản hồi Ack sau 2–3s cho truy vấn 5 bảng (`p95 ~ 6s`), không bị chờ im lặng. | **P1** |
| **Phase C.1** | **Thống nhất TTL giữa `PGConversationHistory` & `SQLSessionState`** | `[PLANNED]` | Reset/TTL đồng nhất cho cả RAG và DB Agent trên cùng `(tenant_id, workspace_id, room_id)`. | **P2** |
| **Phase C.2** | **Onboard 3–5 Workspace Doanh Nghiệp Mới** | `[PLANNED]` | Chứng minh North Star `>= 5` workspace chạy thật bằng `discover_db_ro.py → project_pack_lint.py → Vault UI → agentic_conversation_qa.py` với `0` dòng Go mới. | **P2** |

---

## PHẦN 4: RADAR DỌN SLOP, SOLID, BIG-O & INVERSE PYRAMID GATES (PHỤ LỤC KỸ THUẬT)

*(Phần này thuộc **Kỷ luật Kỹ thuật / Engineering Harness**, tách biệt hoàn toàn khỏi Lộ trình Sản phẩm ở Phần 2)*

1. **Tình trạng Slop & Trần Kích Thước Tệp (Hiện trạng sau đợt kiểm soát):**
   - `gatecheck` đã xác minh **828 tệp Go với 0 vi phạm** (`0` tệp > 350 dòng, `0` comment slop, `100%` định danh & tên `Test*` tiếng Anh).
   - **Cảnh báo tiệm cận trần 350 dòng (Cần theo dõi khi mở rộng):** Một số tệp đang sát trần `335–350` dòng như `platform/pgstore/analytics_store.go` (`350`), `internal/httpapi/handlers_config_draft.go` (`349`), `data/ingestion/docx_markdown.go` (`349`), `intelligence/rag/source.go` (`345`), `internal/httpapi/handlers_sso.go` (`343`), `execution/sqlguard/workflow.go` (`337`), `execution/sqlguard/natural_language_to_sql.go` (`337`). Khi thêm logic mới vào các tệp này, bắt buộc tách nhỏ theo SRP thay vì nhồi thêm.
2. **Nâng cấp Thực chất (Big-O, SOLID, Illegal States Unrepresentable):**
   - **Đã xử lý tốt:** `VerifyRowScope` kiểm tra AST top-level `AND` thay cho chuỗi `WHERE`; `extractCTENames` dùng `tokenize` tách CTE tại `depth == 0`; `schemaSingleflightCache` gộp tải bằng `singleflight` + TTL 5 phút; `EstimateSQLRequestCostUSD` dùng `*big.Rat`.
   - **Điểm cần tiếp tục nâng cấp khi audit sâu từng Step:**
     - Rà soát `handlers_sql_workflow.go` & `handlers_natural_language_sql.go` để gom cấu hình giá token model vào cấu hình ENV/Strategy thay vì truyền hằng số `"0.15"`, `"0.60"` mặc định tại handler.
     - Kiểm tra `cmd/eais/app.go` và `internal/runtime/app_wiring.go` đảm bảo giữ đúng nguyên tắc **Thin Composition Root** (chỉ nối DI, không chứa logic nghiệp vụ).
3. **Inverse Pyramid (Prose → Deterministic Gate):**
   - Quy tắc chống route ghi lọt RBAC đã được đẩy lên tầng AST test (`TestMutatingRoutesEnforceRBACMiddleware` trong [security_controls_test.go](../internal/httpapi/security_controls_test.go)).
   - Quy tắc cấm tên tệp/hàm tiếng Việt, cấm domain literal trong shared code, cấm comment rác đã được khóa cứng bằng `gatecheck` (`.repo-gates.json`) và `internal/gates/` (4 cổng bất biến).
