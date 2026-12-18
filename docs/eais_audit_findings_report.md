# Báo Cáo Phát Hiện Audit Chi Tiết — EAIS

> **Quy ước:** Mọi phát hiện được ghi nhận theo 4 nhóm bắt buộc của skill `project-audit-mentor` (*1. Đã tốt*, *2. Logic / Architecture Issues*, *3. Slop, Quality, SOLID & Performance Radar*, *4. Inverse Pyramid Gates*), kèm đường dẫn file và số dòng thực tế để xử lý dứt điểm khi refactor.

---

## Step 1.1: Đăng Nhập SSO Doanh Nghiệp, Cấp Token & Tính Quyền RBAC

### 1. Đã tốt (Keep)
- **Danh tính biên bất khả xâm phạm:** `middleware.go` rút `Principal` (`tenant_id`, `workspace_id`, `roles`) trực tiếp từ ngữ cảnh xác thực JWT/token đã kiểm chứng, không bao giờ tin trường `tenant_id` trong JSON request body.
- **Cổng kiểm soát RBAC bằng AST:** `TestMutatingRoutesEnforceRBACMiddleware` ([security_controls_test.go](../internal/httpapi/security_controls_test.go#L291-L352)) phân tích AST của `routes.go` để ép mọi route ghi (`POST`/`PUT`/`DELETE`) phải bọc `s.adminOnly` / `s.humanAdminOnly` hoặc nằm trong danh sách miễn trừ tường minh `nonAdminAllowed`.

### 2. Logic / Architecture Issues
- **Tích tụ trách nhiệm trong HTTP adapter SSO:** [handlers_sso.go](../internal/httpapi/handlers_sso.go) đang ở mức **343 dòng** (sát trần 350 dòng), gộp chung giải mã HTTP, luồng trao đổi/xác thực SSO và xử lý phiên thành viên trong `internal/httpapi` thay vì đẩy phần xử lý thuần sang `core/auth/`.

### 3. Slop, Quality, SOLID & Performance Radar
- **Nguy cơ phình tệp (SRP):** Với `343` dòng hiện tại, bất kỳ bổ sung nào vào [handlers_sso.go](../internal/httpapi/handlers_sso.go) cũng sẽ chạm ngưỡng 350 dòng của `gatecheck`.

### 4. Inverse Pyramid Gates (Prose → Deterministic Gate)
- **Đã khóa tốt ở Tier 2:** `TestMutatingRoutesEnforceRBACMiddleware` ([security_controls_test.go](../internal/httpapi/security_controls_test.go#L291)) chặn tự động việc thêm route ghi mà quên phân quyền.

---

## Step 1.2: Khởi Tạo & Đồng Bộ Cấu Hình Tenant / Project Pack (UI + CLI)

### 1. Đã tốt (Keep)
- **Cách ly theo Workspace & Lưu bền vững PG:** `SaveSQLPack` và `GetSQLPack` ([sql_store.go](../platform/pgstore/sql_store.go#L24-L66)) chuẩn hóa `normWorkspace(ws)` và chạy qua `runTenantTx` với khóa `(tenant_id, workspace_id)`, không bị mất dữ liệu khi restart server.
- **CLI thân thiện cho Agent & Vận hành:** `cmdPackApply` ([cmd_pack_apply.go](../internal/cli/cmd_pack_apply.go#L25-L95)) hỗ trợ `-dry-run`, xuất JSON chuẩn và kiểm tra lỗi rõ ràng trước khi gọi `POST /v1/tools/sql/pack`.

### 2. Logic / Architecture Issues
- **Ghi bán phần & N+1 khi lưu Pack qua HTTP (`toolSQLPackSave`):** Tại [handlers_sql_workflow.go](../internal/httpapi/handlers_sql_workflow.go#L263-L272), `s.saveSQLPack(...)` ghi bảng `eais_sql_packs` trước, rồi vòng lặp `for _, tpl := range pack.SQLTemplates` gọi `s.saveSQLTemplate(...)` từng cái một **ngoài cùng một transaction**. Nếu template thứ 3 lỗi, pack và 2 template đầu đã bị lưu dở dang xuống DB.
- **Thiếu Single Source of Truth cho Validate Pack:** `cmdPackApply` ([cmd_pack_apply.go](../internal/cli/cmd_pack_apply.go#L49-L52)) chặn `len(pack.AllowedTables) == 0`, nhưng `toolSQLPackSave` ([handlers_sql_workflow.go](../internal/httpapi/handlers_sql_workflow.go#L253-L261)) chỉ gọi `ParseWritePolicy` mà không kiểm tra `AllowedTables` rỗng — hai nơi validate lệch quy tắc nhau.

### 3. Slop, Quality, SOLID & Performance Radar
- **Legacy Type Alias (Slop):** Tại [pack.go](../core/tenant/pack.go#L49), tồn tại `type Meta = meta.Meta` (type alias tương thích ngược cũ, cần bỏ và dùng thẳng `meta.Meta`).
- **Tệp tiệm cận trần 350 dòng:** [pack.go](../core/tenant/pack.go) đang ở mức **338 dòng** và [handlers_sql_workflow.go](../internal/httpapi/handlers_sql_workflow.go) ở mức **330 dòng**.
- **N+1 DB Transactions:** Vòng lặp lưu `pack.SQLTemplates` trong `toolSQLPackSave` mở N transaction riêng lẻ thay vì gộp 1 batch transaction trong `pgstore`.

### 4. Inverse Pyramid Gates (Prose → Deterministic Gate)
- **Cần đẩy thành constructor/method `pack.Validate()` + Atomic TX:**
  - Gom toàn bộ rule kiểm tra pack vào **1 hàm `SQLPack.Validate()` duy nhất (Single Source of Truth)** dùng chung cho cả CLI (`-dry-run`) lẫn HTTP (`toolSQLPackSave`): chặn `allowed_tables` rỗng, kiểm tra `write_policy`, và **kiểm tra tham chiếu chéo nội bộ** (mọi bảng trong `sql_templates`, `relationships`, `row_scope_rules` đều phải thuộc `allowed_tables`, đồng thời không để lộ `sensitive_columns` trong template trả thẳng).
  - Gói `SaveSQLPack` + lưu danh sách `SQLTemplate` (`UpsertSQLTemplates`) vào **1 transaction nguyên tử** trong `pgstore` để chống ghi bán phần xuống PostgreSQL.

---

## Step 2.1: Nạp, Làm Sạch, Chuẩn Hóa Thực Thể & Bảng Source of Truth

### 1. Đã tốt (Keep)
- **OCP via Strategy Registry:** `ReaderRegistry` ([readers.go](../data/ingestion/readers.go#L24-L56)) tách bộ đọc từng định dạng (`csv`, `json`, `xlsx`, `docx`, `pdf`) qua registry có khóa giới hạn `DefaultMaxFileBytes = 50MB`.
- **Chuẩn hóa, Thực thể & Chân lý gốc (`data/normalization/`, `data/entityresolution/`, `data/sourceoftruth/`):** Văn bản được đưa về NFC, phân tích số/đơn vị/ngày tháng (`data/normalization/`), ánh xạ tên gọi tắt về thực thể thống nhất (`data/entityresolution/resolver.go`), và giữ nguyên số học chính xác `*big.Rat` trong `data/sourceoftruth/`.
- **Fail-Safe Quarantine & Anti-Dedup:** Dữ liệu thiếu cột/dư ô/lỗi định dạng được đẩy vào `Result.Quarantined` ([ingest.go](../data/ingestion/ingest.go#L33-L40)), không làm hỏng tập `Observations` và chống đếm trùng (`dedup_test.go`).
- **Bảo toàn bảng số liệu khi cắt đoạn:** `ParseBody` ([chunker.go](../intelligence/rag/chunk/chunker.go#L40-L46)) giữ nguyên khối bảng (`Table: true`, `MaxTableRows = 60`, `MaxTableRunes = 8000`), tránh cắt đôi hàng/cột làm sai số liệu khi S9 kiểm toán.

### 2. Logic / Architecture Issues & Hardware Sympathy
- **Đọc Full-Blob vào RAM khi parse DOCX:** `ParseDOCXFile` ([docx_markdown.go](../data/ingestion/docx_markdown.go#L14-L20)) nạp toàn bộ tệp (tối đa 50MB) vào `[]byte` trên RAM rồi mới truyền vào `zip.NewReader(bytes.NewReader(data), ...)`, thay vì mở streaming trực tiếp bằng `zip.OpenReader(path)`.
- **Thiếu bounded read ở `loadIndex`:** Tại [ingest.go:55-56](../data/ingestion/ingest.go#L55-L56), `loadIndex` gọi thẳng `os.ReadFile(path)` mà không đi qua `readFileBounded`.

### 3. Slop, Quality, SOLID & Performance Radar
- **File chạm sát trần 350 dòng:** [docx_markdown.go](../data/ingestion/docx_markdown.go) đang ở mức **349 dòng** (chỉ còn 1 dòng là chạm trần `gatecheck`).
- **Cấp phát thừa khi cắt dòng văn bản lớn:** `ParseBody` ([chunker.go:47](../intelligence/rag/chunk/chunker.go#L47)) gọi `strings.Split(body, "\n")` tạo slice toàn bộ các dòng trên RAM trước khi quét.

### 4. Inverse Pyramid Gates (Prose → Deterministic Gate)
- **Chặn `os.ReadFile` không giới hạn:** Bổ sung kiểm tra tĩnh hoặc test kiến trúc cấm gọi `os.ReadFile` trực tiếp trong `data/ingestion/` (bắt buộc dùng `readFileBounded` hoặc streaming reader).

---

## Step 2.2: Hỏi Đáp RAG 11 Chặng (S0→S10) Kèm Kiểm Chứng S9 & DLP

### 1. Đã tốt (Keep)
- **Phễu giảm tải sớm & Strategy Routing:** `Ask.Handle` ([ask.go:119-214](../core/pipeline/ask.go#L119-L214)) chạy `checkPreLLMGuards` và `checkPromptExtraction` trước khi gọi retrieval/LLM, sau đó điều phối qua bảng `routeExecutors` (OCP) và thu kết quả qua `finalizeOutcome`.
- **Kiểm toán S9 & DLP tất định:** Bộ `reliability/validation/` ([binding.go](../reliability/validation/binding.go), [table_binding.go](../reliability/validation/table_binding.go), [dlp.go](../reliability/validation/dlp.go), [prompt_leak.go](../reliability/validation/prompt_leak.go)) đối chiếu số liệu theo `*big.Rat` và lọc thông tin nhạy cảm trước khi trả về.

### 2. Logic / Architecture Issues
- **Thứ tự rẽ nhánh `StructuredQuery` chạy muộn & bỏ qua `finalizeOutcome`:** Tại [ask.go:173-191](../core/pipeline/ask.go#L173-L191), câu hỏi DB chỉ đi vào `TryStructuredQuery` sau khi đã chạy tuần tự `Normalizer` → `entityresolution.Resolve` → `classifyAndRewrite` → `routeWithLineage` và rơi vào `RouteReject` + `OutcomeOutOfScope`. Khi `TryStructuredQuery` xử lý xong, hàm trả về ngay ở dòng 188 (chỉ qua `InspectToolOutput`), không đi qua `finalizeOutcome`.

### 3. Slop, Quality, SOLID & Performance Radar
- **Tên hàm Test tiếng Việt không dấu (Vi phạm Iron Rule 8):** Xuất hiện nhiều tên hàm `Test*` pha tiếng Việt trong `core/pipeline/` và `reliability/validation/`:
  - `TestAbbreviationRetrievalCorpusFourDieu` ([abbreviation_test.go:47](../core/pipeline/abbreviation_test.go#L47))
  - `TestModeDefaultYNhuLegacy` ([answer_mode_test.go:72](../core/pipeline/answer_mode_test.go#L72))
  - `TestErrorDanPackVaoTrace` ([answer_mode_test.go:330](../core/pipeline/answer_mode_test.go#L330))
  - `TestKnowledgeMocThoiGian` ([answer_relevance_test.go:81](../core/pipeline/answer_relevance_test.go#L81))
  - `TestSentenceStartDauChamLung` ([ask_regression_r_test.go:10](../core/pipeline/ask_regression_r_test.go#L10))
  - `TestBindClaimsNoBlocksOan` ([binding_test.go:77](../reliability/validation/binding_test.go#L77))
  - `TestBindClaimsInvalidValidSingleChieu` ([binding_test.go:88](../reliability/validation/binding_test.go#L88))
- **File test dài:** `reliability/validation/number_kinds_test.go` (`492` dòng).

### 4. Inverse Pyramid Gates (Prose → Deterministic Gate)
- **Siết `forbidden_test_name_regex`:** Bổ sung danh sách từ tiếng Việt không dấu vừa phát hiện (`Dieu`, `YNhu`, `DanPackVao`, `MocThoiGian`, `DauChamLung`, `Oan`, `Chieu`) vào `.repo-gates.json` để `gatecheck` chặn tự động mọi tên hàm `Test*` pha tiếng Việt khi refactor Step 2.2.

---

## Step 3.1: Đọc Schema Read-Only (`singleflight`) & Hỏi Đáp Dữ Liệu Đa Lượt Project DB Agent

### 1. Đã tốt (Keep)
- **Phòng thủ SQL nhiều lớp bằng AST & Role DB:** `VerifyRowScope` ([row_scope.go:23-64](../execution/sqlguard/row_scope.go#L23-L64)) chặn `UNION`/`INTERSECT`/`EXCEPT`, chặn `OR` ở top-level `WHERE`, và ép đủ điều kiện `col = 'val'` ở các nhánh `AND` ngoài cùng; `extractCTENames` ([policy.go](../execution/sqlguard/policy.go)) cho phép CTE hợp lệ nhưng chặn CTE đọc bảng ngoài whitelist; PostgreSQL chạy dưới `pgx.ReadOnly` + `statement_timeout=10s` + kiểm tra `rolsuper=false, rolbypassrls=false` ([schema_introspect.go](../platform/pgstore/schema_introspect.go)).
- **Tối ưu "Good & Cheap":** `schemaSingleflightCache` ([schema_introspect.go](../platform/pgstore/schema_introspect.go)) gộp truy vấn schema đồng thời (`singleflight`) với TTL `5m`; `SQLPlanCache` + `TieredGateway` `RawPrompt` giữ Control Layer Overhead `< 50ms`.

### 2. Logic / Architecture Issues (Phát hiện nghiêm trọng cần vá)
- **Lỗ hổng Parity `/v1/ask` vs `/v1/tools/sql/plan` (`ProjectDBExecutor` thiếu `RowScopeFilters`):** Tại [project_db_executor.go:89-102](../internal/runtime/project_db_executor.go#L89-L102), `TryStructuredQuery` không đọc `pack.RowScopeRules` + `pr.Attributes` để truyền `RowScopeFilters` vào `PlanSQLWorkflow` như `toolSQLPlan` ([handlers_sql_workflow.go:79-86](../internal/httpapi/handlers_sql_workflow.go#L79-L86)).
- **`Template-First` trong `ProjectDBExecutor` chưa chạy `QueryReadOnly`:** Tại [project_db_executor.go:68-71](../internal/runtime/project_db_executor.go#L68-L71), khi khớp `MatchTemplateForQuestion`, hàm chỉ trả về text `SQL: ...` thay vì thực thi qua `ReadOnlySQLRunner` khi `pack.DSNEnv` đã cấu hình.
- **Nuốt lỗi `PlanSQLWorkflow` trong `ProjectDBExecutor`:** Tại [project_db_executor.go:103-105](../internal/runtime/project_db_executor.go#L103-L105), khi `PlanSQLWorkflow` trả lỗi (bị chặn chính sách/SQLGuard), `TryStructuredQuery` trả `false, "", nil` khiến request rơi ngược về `RouteReject` của RAG mà không ghi Audit Chain `sql.plan.blocked`.
- **Cắt prefix bảng trong `VerifyRowScope`:** Tại [row_scope.go:56-58](../execution/sqlguard/row_scope.go#L56-L58), `c = c[idx+1:]` bỏ tiền tố bảng nên với câu `JOIN` nhiều bảng cùng có cột `branch_id`, không kiểm tra đúng bảng đích.

### 3. Slop, Quality, SOLID & Performance Radar
- **File tiệm cận trần 350 dòng:** [workflow.go](../execution/sqlguard/workflow.go) (`337` dòng) và [natural_language_to_sql.go](../execution/sqlguard/natural_language_to_sql.go) (`337` dòng) đều sát trần 350 dòng.
- **Lặp logic xây dựng `RowScopeFilters` & `SQLGenerator`:** Logic build `RowScopeFilters` nằm ở `handlers_sql_workflow.go` thay vì là helper dùng chung trong `sqlguard` cho cả `httpapi` và `ProjectDBExecutor`.

### 4. Inverse Pyramid Gates (Prose → Deterministic Gate)
- **Test Parity giữa `/v1/ask` và `/v1/tools/sql/plan`:** Thêm unit test trong `project_db_executor_test.go` chứng minh `TryStructuredQuery` từ chối câu SQL vi phạm `pack.RowScopeRules` (`ErrRowScopeViolation`) và thực thi template qua `ReadOnlyRunner` khi có `DSNEnv`.

---

## Step 3.2: Nghiệm Thu Số Liệu Live DB Thật (`EAIS_PROJECT_RO_DSN`)

### 1. Đã tốt (Keep)
- **Kiểm soát kết nối Read-Only chặt chẽ:** `connectSafeReadOnly` ([schema_introspect.go:17-46](../platform/pgstore/schema_introspect.go#L17-L46)) chỉ nhận tên biến môi trường (`validDSNEnvName`), chặn chuỗi DSN thô, kiểm tra trực tiếp `pg_roles` (`rolsuper=false`, `rolbypassrls=false`), và ép `statement_timeout = 10000` + `pgx.ReadOnly`.
- **Minh bạch trạng thái chưa cấu hình:** `project_owner_audit.py` báo `BLOCKED_UNCONFIGURED` khi `EAIS_PROJECT_RO_DSN` trống thay vì giả lập pass.

### 2. Logic / Architecture Issues
- **Chưa có DSN chỉ đọc thật ở môi trường UAT:** `EAIS_PROJECT_RO_DSN` chưa được nạp, nên các lỗi tiềm ẩn trên dữ liệu thật của `ops_bot` (lệch tên cột thực tế so với `tables_semantic`, fan-out 1-N, query chậm >10s trên bảng `messages`) chưa được nghiệm thu live.

### 3. Slop, Quality, SOLID & Performance Radar
- **Khởi tạo kết nối mới mỗi lượt chạy:** `connectSafeReadOnly` dùng `pgx.ConnectConfig` (1 kết nối mới mỗi lần query thay vì pool nhẹ), phù hợp với tần suất thấp nhưng cần lưu ý nếu lưu lượng truy vấn DB thật tăng cao.

### 4. Inverse Pyramid Gates (Prose → Deterministic Gate)
- **Cổng nghiệm thu Live DB:** Khi nạp `EAIS_PROJECT_RO_DSN`, ép chạy `project_owner_audit.py --execute-live-db` bắt buộc `BLOCKED_UNCONFIGURED=0` và `FAIL=0`.

---

## Step 3.3: Xem Trước Lệnh Ghi & Thực Thi Sau Duyệt 4 Mắt (`sql.write:` + Approvals)

### 1. Đã tốt (Keep)
- **Chặn hủy diệt dữ liệu & Khép kín 4 mắt:** `BuildWritePreview` ([write_preview.go:29-81](../execution/sqlguard/write_preview.go#L29-L81)) ép `WritePolicyTemplatedWithApproval`, chặn `DELETE`/`DROP`/`TRUNCATE`/`ALTER`, chạy trước `PreviewSQL` qua `ReadOnlyRunner` + `StripSensitiveRowWithExtra`, và `approvalsDecide` ([handlers_approvals.go:114-126](../internal/httpapi/handlers_approvals.go#L114-L126)) thực thi `ExecApprovedWriteSQL` sau khi người thứ 2 phê duyệt.

### 2. Logic / Architecture Issues
- **Check dấu `;` bằng chuỗi thô trong `ValidateApprovedWriteSQL`:** Tại [write_preview.go:89-90](../execution/sqlguard/write_preview.go#L89-L90), `strings.Contains(low, ";")` sẽ chặn nhầm cả giá trị chuỗi hợp lệ có chứa dấu `;` (vd `UPDATE ... SET note = 'a;b' WHERE id = 1`), thay vì dùng `tokenize` bỏ qua `tokString`.
- **Chưa kiểm tra `allowed_tables` & `WHERE` trên `WriteSQL`:** `ValidateApprovedWriteSQL` chưa đối chiếu bảng bị `UPDATE`/`INSERT` với `spec.AllowedTables` và chưa bắt buộc `UPDATE` phải có mệnh đề `WHERE` (tránh cập nhật nhầm toàn bảng).
- **Nội suy chuỗi thay vì bind `$1, $2`:** `BuildWritePreview` ([write_preview.go:54-56](../execution/sqlguard/write_preview.go#L54-L56)) thế tham số trực tiếp bằng `strings.ReplaceAll` sau khi kiểm tra `validateParamValue`.
- **`ExecApprovedWriteSQL` chưa kiểm tra `rolsuper=false`:** Tại [sql_store.go:192-213](../platform/pgstore/sql_store.go#L192-L213), kết nối ghi chưa kiểm tra `rolsuper=false` như `connectSafeReadOnly`.

### 3. Slop, Quality, SOLID & Performance Radar
- **Kiểm tra định dạng `dsnEnv` lặp lại:** Regex `validDSNEnvName` đang dùng ở cả `schema_introspect.go` lẫn `ExecApprovedWriteSQL` (`sql_store.go:197`) — nên tách thành 1 helper `connectSafeFromEnv(ctx, envName, readOnly)`.

### 4. Inverse Pyramid Gates (Prose → Deterministic Gate)
- **3 chốt chặn bắt buộc cho `WritePreview` & `ExecApprovedWriteSQL`:**
  1. **Ép `UPDATE` có `WHERE` + đối chiếu `allowed_tables` + `RowScopeFilters`:** Không cho phép `UPDATE` không có `WHERE` top-level hoặc ghi ngoài danh sách bảng cho phép của Pack, và phải áp dụng `VerifyRowScope` giống luồng đọc.
  2. **Parameterized Query (`$1, $2...`) trong `pgx`:** Thay thế `strings.ReplaceAll` trong `BuildWritePreview` ([write_preview.go:54-56](../execution/sqlguard/write_preview.go#L54-L56)) bằng truyền tham số `$1, $2` chuẩn `pgx` cho cả `PreviewSQL` và `RenderedWrite`.
  3. **Khóa Maker-Checker (`Creator != Approver`) & DRY kiểm tra Role DB:** Chặn người gửi `write-preview` tự duyệt phiếu của chính mình trong `approvalsDecide`, và tách helper `connectSafeFromEnv(ctx, envName, readOnly)` kiểm tra `validDSNEnvName` + `rolsuper=false` dùng chung cho cả Read-Only và Write.

---

## Phase 4 (Step 4.1–4.3): Vận Hành Đa Kênh ChatBridge & Tối Ưu "Good & Cheap"

### 1. Đã tốt (Keep)
- **Phòng thủ SSRF & Bounded Download trong ChatBridge:** `callbackAllowed` ([inbound_handler.go:88-107](../internal/chatbridge/inbound_handler.go#L88-L107)) chặn URL có `userinfo`, ép HTTPS (hoặc loopback IP), và khớp `host:port` theo whitelist `CallbackHosts`; tải file/ảnh dùng `io.LimitReader(resp.Body, left+1)` ([fetch.go:131](../internal/chatbridge/fetch.go#L131)) xử lý bounded trên RAM, không rò file rác ra ổ đĩa.
- **Gom tin Burst & Phân tầng Model:** `BurstBuffer` ([burst.go](../internal/chatbridge/burst.go)) gộp chuỗi tin liên tiếp thành 1 lượt; `TieredGateway` ([tiered_gateway.go](../intelligence/models/tiered_gateway.go)) định tuyến `RawPrompt` ngắn gọn sang tầng `Fast` và tự leo thang lên `Strong` khi cần; `EstimateSQLRequestCostUSD` ([unit_cost.go](../execution/sqlguard/unit_cost.go)) tính chi phí chính xác bằng `*big.Rat`.

### 2. Logic / Architecture Issues
- **Hardcode đơn giá token trong `enrichSQLDiagnostic`:** Tại [handlers_natural_language_sql.go:169-177](../internal/httpapi/handlers_natural_language_sql.go#L169-L177), đơn giá `"0.15"`, `"0.60"` (USD / 1M tokens) đang gán cứng trong handler thay vì đọc từ cấu hình ENV theo từng model/tier.
- **Rò rỉ bộ nhớ nhẹ nếu `BurstBuffer` không được flush khi shutdown & Giới hạn In-Memory:** Trong [burst.go](../internal/chatbridge/burst.go), `BurstBuffer` lưu trạng thái gom tin **in-memory** trong 1 process Go nên `ChatBridge` bắt buộc chạy **single-instance** (hoặc dùng sticky routing theo `conversation_id` nếu mở rộng nhiều replica, hoặc đẩy hàng đợi debounce sang Redis/PostgreSQL). Ngoài ra, nếu `collectBurst` thoát sớm do `b.base.Done()` trước khi `FlushReady` chạy, key cũ vẫn nằm lại trong `b.buf`.
- **Luồng `Step 4.2` (Typing/Ack >3s & Vision-to-DB) đang ở trạng thái `[PLANNED]`:** Kênh chat chưa gửi ack khi truy vấn >3s và chưa tự nối dữ liệu OCR hóa đơn sang `ProjectDBExecutor`.

### 3. Slop, Quality, SOLID & Performance Radar
- **Thiếu tính giá động theo Strategy/ENV:** `enrichSQLDiagnostic` cần nhận struct `ModelPricing` từ config ENV (`ServiceFromEnv`) thay vì hằng số trong code Go.

### 4. Inverse Pyramid Gates (Prose → Deterministic Gate)
- **Cổng cấm hardcode đơn giá & kiểm tra burst cleanup:** Đẩy đơn giá token ra ENV (kèm test kiểm tra fallback an toàn khi ENV trống), và thêm unit test cho `BurstBuffer` khi `b.base.Done()` hủy ngang giữa chừng.

---

## Phase 5 (Step 5.1–5.2): Quan Sát, Đánh Giá Chất Lượng & Nhân Bản Đa Doanh Nghiệp

### 1. Đã tốt (Keep)
- **Chuỗi kiểm toán chống giả mạo & Che bí mật:** `AuditChain` ([audit_chain.go](../observability/traces/audit_chain.go)), `Sanitize` ([sanitize.go](../observability/traces/sanitize.go)), `BlockMonitor` ([block_monitor.go](../observability/traces/block_monitor.go)) và `Prometheus` ([prometheus.go](../observability/traces/prometheus.go)) đảm bảo mọi sự kiện (`sql.plan`, `sql.plan.blocked`, `sql.write_after_approval`) được ghi nhận nguyên vẹn và không lộ bí mật.
- **Bộ kiểm chứng đa tầng:** Sealed Oracle ([evals/oracle_invariants.json](../evals/oracle_invariants.json)) + Golden 40 ([ops_bot_golden_40.json](../scripts/uat/ops_bot_golden_40.json)) + `project_owner_audit.py` đạt `40/40 (100.0%)` và `0.0%` false refusal ở dry-run/guardrail.

### 2. Logic / Architecture Issues
- **Chưa chứng minh North Star `>= 5` workspace chạy thật:** Mới hoàn thành case study `acme / ops_bot` (và đang chờ `EAIS_PROJECT_RO_DSN` để chạy `--execute-live-db`); chưa onboard đủ 5 workspace doanh nghiệp độc lập qua `eais pack apply`.
- **Chế độ `-race` trong `verify.sh --full`:** Runner/máy dev hiện tại thiếu `gcc` nên chưa chạy được `go test -race` trong CI cục bộ.

### 3. Slop, Quality, SOLID & Performance Radar
- **Tên hàm Test tiếng Việt không dấu trong `observability/traces/`:**
  - `TestDiffEachChang` ([decision_test.go:11](../observability/traces/decision_test.go#L11))
  - `TestWhyCompactMergeLineSameNhauAndTrimList` ([decision_test.go:38](../observability/traces/decision_test.go#L38))
  - `TestWhyWithholdQuotedOnlyThayTextOfUser` ([decision_test.go:73](../observability/traces/decision_test.go#L73))
  - `TestWhyCompactCatDongDai` ([decision_test.go:100](../observability/traces/decision_test.go#L100))
  - `TestFirstDifferentStepLuotLoi` ([record_test.go:66](../observability/traces/record_test.go#L66))
- **File chạm trần 350 dòng:** `platform/pgstore/analytics_store.go` (`350` dòng).

### 4. Inverse Pyramid Gates (Prose → Deterministic Gate)
- **Mở rộng `forbidden_test_name_regex` trong `.repo-gates.json`:** Thêm các từ khóa tiếng Việt không dấu vừa phát hiện ở `observability/traces/` (`Chang`, `Nhau`, `Thay`, `CatDongDai`, `LuotLoi`) cùng nhóm ở `core/pipeline/` & `reliability/validation/` để khóa vĩnh viễn.
- **Khóa luồng Dynamic QA Harness (`eais-dynamic-qa-harness`):** Đã chuẩn hóa quy trình 3 chặng (Trước → Trong → Sau khi test) trong [SKILL.md](../.agents/skills/eais-dynamic-qa-harness/SKILL.md) và [dynamic_qa_harness.py](../scripts/uat/dynamic_qa_harness.py), cùng bản vá `nl2sqlSystemPrompt` (cấm `SELECT *` + chống over-join) và thứ tự `dryRun` trong `toolSQLPlan` — đạt `98/98 (100.0%)`, `0` semantic warnings, `UNIFIED /v1/ask: 3/3 PASS` với model free.
- **Tối ưu Token & Chống Fake-Green (`Good & Cheap`):**
  1. `SelectRelevantTables` (`schema_link.go:84`) trước đây bỏ qua việc lọc bảng khi `len(Tables) <= 8`, đẩy toàn bộ 5 bảng (~850 input tokens) vào mọi prompt. Đã tối ưu cắt tỉa theo `score > 0` + cầu nối FK khi có `>= 2` bảng khớp.
  2. `modelSQLGenerator` (`handlers_natural_language_sql.go`) & `rawModelSQLGen` (`project_db_executor.go`) bổ sung giới hạn `MaxTokens` qua ENV (`EAIS_SQL_MAX_TOKENS`, mặc định `512`) cho JSON SQL ngắn gọn.
  3. `dynamic_qa_harness.py` tự động trả lời vòng 2 khi gặp `needs_clarification` và bắt buộc đếm `SQL_GENERATED > 0` để chống báo xanh giả (`0` tokens). Kết quả đo thực tế sau tối ưu (`seed=1797412804`): `PASS=49/49 (100.0%)`, `SQL_GENERATED=41`, `TOKENS=40,280` (`avg=982.4/sql`), `COST=$0.007932` (`~$0.000193/sql`), `STAR_SELECT_USED=0`, `OVER_JOIN(4_joins)=0`, `UNIFIED /v1/ask=3/3 PASS`.

---

## TỔNG KẾT KẾ HOẠCH REFACTOR GIAI ĐOẠN 2 (P0 → P1 → P2)

| Ưu tiên | Hạng mục & Phạm vi | Step liên quan | Lý do & Tác động |
|---|---|---|---|
| **P0** | **Khép kín `ProjectDBExecutor` Parity (`/v1/ask` ↔ `/v1/tools/sql/plan`):** Truyền `RowScopeFilters` từ `pack.RowScopeRules`, chạy `QueryReadOnly` cho `Template-First` khi có `DSNEnv`, và ghi `sql.plan.blocked` thay vì nuốt lỗi. | Step 3.1 | Bịt lỗ hổng lệch chính sách `RowScope` giữa `/v1/ask` và `/v1/tools/sql/plan`. |
| **P0** | **Siết `WritePreview` & `ExecApprovedWriteSQL`:** Ép `UPDATE` có `WHERE` + `allowed_tables` + `RowScopeFilters`, chuyển sang `$1, $2` parameterized query, khóa Maker-Checker (`Creator != Approver`), và kiểm tra `rolsuper=false` khi mở kết nối ghi. | Step 3.3 | Chặn nguy cơ cập nhật toàn bảng, SQL injection qua param, và tự duyệt lệnh của chính mình. |
| **P0** | **Atomic `SQLPack.Validate()` + Single TX & Nạp `EAIS_PROJECT_RO_DSN`:** Gom `pack.Validate()` (chống template/relation ngoài `allowed_tables`) và lưu pack + templates trong 1 TX; duyệt 3 file Core Codeowners + chạy `--execute-live-db`. | Step 1.2, 3.2 | Tránh lưu pack bán phần xuống PG và nghiệm thu số liệu thật trên DB `ops_bot`. |
| **P1** | **Đưa đơn giá token ra ENV + Cleanup `BurstBuffer` + Tách helper `connectSafeFromEnv`:** Bỏ hardcode `"0.15"`, `"0.60"` trong `enrichSQLDiagnostic`; dọn key `BurstBuffer` khi hủy context; tách file sát trần 350 dòng (`docx_markdown.go`, `analytics_store.go`, `handlers_sso.go`) & chuyển `ParseDOCXFile` sang streaming `zip.OpenReader`. | Step 1.1, 2.1, 4.1, 4.3, 5.1 | Đúng chuẩn *Good & Cheap*, giảm áp lực RAM 50MB/file và giữ headroom dưới trần 350 dòng. |
| **P2** | **Dọn sạch Slop & Mở rộng tính năng:** Đổi tên 12+ hàm `Test*` pha tiếng Việt sang tiếng Anh + khóa trong `.repo-gates.json`, xóa `type Meta = meta.Meta` (`pack.go:49`), triển khai `Step 4.2` (Typing/Ack >3s + Vision-to-DB) và onboard `>= 5` workspace bằng `eais pack apply`. | Step 1.2, 2.2, 4.2, 5.2 | Đạt sạch 100% chuẩn codebase và chứng minh North Star đa doanh nghiệp. |

---

## CẬP NHẬT NGHIỆM THU FULL-FLOW REWRITE & NỢ KỸ THUẬT CÒN LẠI (2026-12-16)

### 1. Đã hoàn tất & kiểm chứng xanh 100%
- **Unified SQL Session & Intent Policy (`execution/sqlguard/intent_policy.go`, `workflow.go`, `workflow_helpers.go`, `session.go`):**
  - Chặn DML/DDL/hệ thống/`SensitiveColumns` từ Pack **trước** bước hỏi làm rõ; khóa cứng tối đa 1 lần hỏi clarification (`ClarificationAsked`).
  - Đọc động `BreakdownSpec.Dimensions` (0 hardcode tên cột domain), gom vòng đời session vào Single Source of Truth (`ApplySessionToRequest` / `NextSessionState`) dùng chung cho cả `/v1/tools/sql/plan` và `/v1/ask` (`ProjectDBExecutor`).
  - Bỏ hardcode `MaxTokens: 512` ở `ProjectDBExecutor`, tự fallback `DryRun` an toàn khi `DSNEnv` trống.
- **SQL Guardrails, CTE Parser & Token Efficiency (`policy.go`, `column_guard.go`, `schema_link.go`, `natural_language_to_sql.go`):**
  - CTE parser hỗ trợ multi-CTE trong subquery & `AS [NOT] MATERIALIZED (`; `SelectRelevantTables` luôn giữ đủ toàn bộ `exactMatches >= 2`; `nl2sqlRepairHint` dùng bảng sentinel error `errors.Is`; precompile `defaultTZ` và `joinKeywordRe`.
  - Nén `FormatSchemaPrompt` (1 dòng/bảng) + cửa sổ history 4 lượt × 150 ký tự + gỡ vỏ `_eais_ro_query` khỏi `Last Assistant SQL` + trả `human_logic` thật từ JSON `{"sql","logic"}` + mở Turn-1 `SQLPlanCache`.
  - **Bằng chứng đo thực tế (`room06_zero_activity`, DeepSeek):** `TECH_OK: 5/10 → 10/10`, `STRICT_PASS: 2/10 → 5/10` (T08–T10 đạt `PASS 10/10` liên tiếp), T01 giảm `-55.5%` tokens (`1,967 → 875`), T08–T10 giảm `-23%` tokens (`4,596–5,071 → 3,474–3,963`).
- **QA Harness (`scripts/uat/agentic_conversation_qa.py`, `dynamic_qa_harness.py`):** Hỗ trợ `--room` (chạy nhanh 1 phòng ~90s) và `--concurrency` (chạy song song 10 phòng), retry Critic JSON, đồng bộ invariants read-only.

### 2. Nợ kỹ thuật còn lại (Ưu tiên P0 → P2)
- **P0 — Core Codeowner Approval:** `platform/pgstore/schema_introspect.go` cần human review + runtime proof trước khi merge.
- **P1 — Live PostgreSQL `EXPLAIN` & DSN thật (`TD-01`, `TD-03`):** Cấu hình `EAIS_PROJECT_RO_DSN` thật trong `.env.live` để chạy `explainIfSupported` + `--execute-live-db` trên DB thật.
- **P1 — Thống nhất lưu trữ hội thoại (`TD-02`):** Đồng bộ TTL/reset giữa `PGConversationHistory` (`/v1/ask` RAG) và `SQLSessionState` (DB Agent).
- **P2 — Semantic Intent Flag (`TD-04`):** Thay dần regex phủ định tiếng Việt bằng structured slot-intent flag từ planner.

---

## CẬP NHẬT AUDIT TOÀN BỘ LUỒNG THEO MÔ HÌNH PRIVATE ENTERPRISE AGENT (2026-12-17)

> **Bối cảnh:** EAIS là **Enterprise Private Control Layer** (không phải chatbot công khai). Tùy từng tenant doanh nghiệp, chủ dự án có thể cung cấp đầy đủ **Schema DB + Tài liệu luồng dự án** để con Agent thực sự hiểu sâu và vận hành chính xác cho sản phẩm của họ.

### 1. Phân tách 2 Mô hình Agent & Quy trình Dựng Harness An Toàn
1. **Trợ lý Cá nhân / Tri thức (Knowledge Agent):** Chỉ cần upload tài liệu (PDF/DOCX/XLSX/MD), link URL, System Prompt + Role/Scope → chạy qua `Ingest → RAG → S9`.
2. **Agent Dự án / Sản phẩm (Project / Product Agent — Non-human Actor):** Cần đủ 4 lớp đầu vào:
   - **Lớp 1 — Schema / Kết nối DB (`read-only`):** Kết nối DB thật qua Vault AES-256-GCM (`/v1/tools/sql/connection` + `introspect`), hoặc **upload `schema.sql` (DDL)** khi chưa mở kết nối DB live.
   - **Lớp 2 — Docs dự án & Luồng nghiệp vụ:** Nạp PRD, tài liệu API, vòng đời trạng thái, quy trình xử lý lỗi vào kho tri thức của workspace.
   - **Lớp 3 — Sinh & Khóa Harness (`Draft → Lint → Human Review → Smoke Test → Publish`):** Từ Schema + Docs, AI sinh bản nháp `Project Pack` (`tables_semantic`, `relationships`, `enum_values`, `business_rules`, `sensitive_columns`, `row_scope_rules`, `sql_templates`); hệ thống auto-flag cột nhạy cảm + lint `0% LLM`; Admin review trên UI rồi mới Publish; kèm **Schema Drift Check** khi DB thay đổi.
   - **Lớp 4 — Danh tính Agent (`eais_ak_...`):** Cấp API Key với quyền tối thiểu gắn `(tenant_id, workspace_id)`, không bao giờ tự sửa được Harness/Prompt.

### 2. Bảng Audit Toàn Bộ 6 Luồng Cốt Lõi (Trạng thái Thực tế)

| Luồng | Đã đạt & Đã vá (Verified) | Lỗ hổng / Nợ kỹ thuật cần xử lý | Mức |
|---|---|---|---|
| **1. Auth, SSO PKCE & RBAC Biên** | • Vá `tools/sso-portal/main.go` thêm `AllowedOrigins` vào CSP `form-action` (hết lỗi Chromium chặn redirect `:4174 → :5173`).<br>• Vá `useIsAdmin.ts` kiểm tra `scope_all \|\| admin` (tài khoản `director` không còn bị khóa nhầm khỏi `AgentKeysPanel`). | • `handlers_sso.go` (`343` dòng) sát trần 350 dòng, cần tách logic phiên sang `core/auth/`. | **P1** |
| **2. Agent API Key (`eais_ak_...`) & Scope CRUD** | • `HumanAdminOnly` chặn Agent tự tạo/xóa key.<br>• UI `AgentKeysPanel` chuyển sang Modal chọn 3 nhóm CRUD thực dùng (**Đọc**, **Thêm**, **Sửa · 4 mắt**), `AgentDocsCard` sửa `<EAIS_AGENT_API_KEY>`, `MembersPanel` có nút `Thu hồi phiên` từng dòng.<br>• **Đã vá (`sql_scope_test.go`):** ép `requireDelegatedScope` cho `toolSQLPlan`, `toolSQLValidate`, `toolSQLTemplatesRun`, `toolSQLWritePreview` và `hasSQLReadScope` ở `ProjectDBExecutor`. | • `documentsList` (`handlers_upload.go:305`) & `documentInspect` (`handlers_doc_inspect.go:21`) chưa gọi `requireDelegatedScope` (`documents.read`/`knowledge.read`).<br>• `uploadDocument` (`handlers_upload.go:85`) khóa cứng `s.fullAccess`, chưa cho Agent Key có `documents.create` nạp tài liệu. | **P0** |
| **3. Nạp Tri thức, Schema & Luồng Dự án** | • BiTemporal chunking + `sourceoftruth` (`*big.Rat`) + `quarantine`.<br>• Vault DB Connection + `introspect` read-only. | • Chưa có luồng **Upload `schema.sql` (DDL) + Docs dự án → AI sinh `Draft Pack`** và **Schema Drift Diff**.<br>• `docx_markdown.go` (`349` dòng) đọc full-blob RAM; `ingest.go` (`loadIndex`) thiếu `readFileBounded`. | **P1** |
| **4. Hỏi đáp Hợp nhất (`/v1/ask` ↔ DB ↔ RAG ↔ S9)** | • `PlanSQLWorkflow` 4 trạm + AST `sqlguard` + `VerifyRowScope` top-level `AND` + S9 `*big.Rat` fidelity.<br>• `ProjectDBExecutor` nối vào `/v1/ask`. | • Cần luồng **Hybrid Context Fusion** (`Live DB status/error_code` + `RAG Docs luồng xử lý`) cho câu hỏi chẩn đoán vận hành.<br>• Đảm bảo nhánh `TryStructuredQuery` trong `ask.go` đi qua đủ `finalizeOutcome` & audit. | **P0** |
| **5. Hành động Có Kiểm Soát & 4-Eyes HITL** | • `WritePolicy` (`read_only` / `templated_with_approval`, cấm `DELETE`).<br>• `approvalsDecide` nối `sql.write:` + `ExecApprovedWriteSQL`, khóa `fullAccess` và `Creator != Approver`.<br>• **Đã xác minh:** `MCP Server` (`handlers_mcp.go`) & `TieredGateway.ShouldUseFast` (`RawPrompt`) chạy chuẩn. | • `approvalsDecide` (`handlers_approvals.go:135`) chỉ chạy `ExecApprovedWriteSQL` khi `dsnEnv != ""`, bỏ qua Vault DB Connection.<br>• Bổ sung Preview giá trị cũ → mới trên UI. | **P0** |
| **6. Web Console UI/UX (`ui/web/`)** | • Refactor đồng bộ `AppShell` (Sidebar `1280×800` không cắt mục Quản trị), `TabNav` (`390px` không tràn), `PageHeader`, `Modal`, `Button` trên toàn bộ 10 trang.<br>• `bun run typecheck && typecheck:e2e && build` PASS (`0` lỗi). | • Nên gom luồng dựng Project Agent (Nối DB / Upload Schema + Nạp Docs + Lint/Publish Pack + Tạo `eais_ak_...`) thành 1 Wizard liên thông thay vì nằm rải rác giữa `/operations`, `/ingest` và `/access`. | **P1** |

### 3. Kế Hoạch Hành Động & Tiêu Chí Nghiệm Thu (P0 → P1)

| Hạng mục | Phạm vi file | Tiêu chí nghiệm thu (Acceptance) |
|---|---|---|
| **P0-1: Khóa `Scopes` Agent Key trên SQL routes** | `internal/httpapi/handlers_sql_workflow.go`, `handlers_tool_exec.go`, `ui/web/src/components/AgentKeysPanel.tsx` | Agent Key chỉ có `knowledge.read` gọi `/v1/tools/sql/plan` hoặc `/write-preview` bị chặn `403`; UI chỉ hiển thị quyền Agent thực dùng (bỏ `delete`). |
| **P0-2: Hybrid Context Fusion (`DB + Docs`), `ask.go` & `ProjectDBExecutor`** | `core/pipeline/ask.go`, `internal/runtime/project_db_executor.go` | Đưa `TryStructuredQuery` qua `finalizeOutcome` & check `pr.Scopes`; không nuốt `qerr` hay lộ raw `SQL:` ra chat (`project_db_executor.go:93-103`); bổ sung Hybrid DB+Docs qua S9. |
| **P0-3: Siết Controlled Write 4-Eyes** | `execution/sqlguard/write_preview.go`, `internal/httpapi/handlers_approvals.go` | Giải mã Vault DB Connection khi `dsnEnv == ""` trong `approvalsDecide` (`handlers_approvals.go:135`), giữ Maker-Checker (`Creator != Approver`) & `$1, $2` args, và hiển thị Preview giá trị cũ → mới trên UI. |
| **P1-1: Upload `schema.sql` → Draft Pack & Schema Drift** | `execution/sqlguard/`, `internal/httpapi/`, `ui/web/` | Upload DDL `schema.sql` + Docs dự án sinh `Draft Pack`, auto-flag `sensitive_columns`, lint `0% LLM`, diff cảnh báo khi schema thay đổi. |
| **P1-2: Unified Project Agent Onboarding Wizard** | `ui/web/src/components/operations/ProjectAgentStudioCard.tsx` | 1 luồng liên thông 4 bước: Nối DB/Schema → Nạp Docs dự án → Lint/Test/Publish Pack → Cấp `eais_ak_...`. |
| **P2-1: Dọn tên hàm `Test*` pha tiếng Việt** | `core/pipeline/*_test.go`, `reliability/validation/*_test.go`, `observability/traces/*_test.go` | Đổi ~30+ hàm `Test*` còn pha tiếng Việt không dấu (vd: `TestBindClaimsNoBlocksOan`, `TestMeasureWriteChangAndNoNuotError`, `TestFormatTableLuotLoi`) sang 100% tiếng Anh; khóa thêm vào `.repo-gates.json`. |

*(Đã xác minh thêm 2026-12-17: `BYOK /v1/byok/keys` khóa `humanAdminOnly`, `Workflows /v1/workflows/runs` khóa `adminOnly`, và `platform/safenet` phủ đủ các điểm egress tại `handlers_sso.go`, `handlers_catalog.go`, `handlers_ops_extended.go`, `handlers_ecosystem.go`.)*







---

## Flow 2 Audit: Bot Studio 4 Bước (Agent CRUD, DataSources, Harness & Scoped API Keys)

### 1. Đã tốt (Keep)
- **Cô lập đa tầng (`FORCE RLS` + FK Cascade):** Cả `eais_agents` ([0005_agents.sql](../db/migrations/0005_agents.sql)) và `eais_data_sources` ([0006_datasources_and_agent_keys.sql](../db/migrations/0006_datasources_and_agent_keys.sql)) đều bật `FORCE ROW LEVEL SECURITY` và khóa ngoại theo `(tenant_id, workspace_id)`.
- **Khóa trần quyền & Zero Client-Trust:** Mọi đầu vào đều đi qua `*Input` DTO; trần quyền CRUD (`IsCRUDSubset`), khóa Workspace `archived` (`409`), thứ bậc `role_level` (`403`), và khóa trần kép API Key (`Key ⊆ Bot ⊆ Người tạo`) đều được kiểm chứng ở Backend và ghi `AuditChain`.
- **Kiểm chứng kết nối DB thật & Mã hóa Vault:** `ListTablesFromDSN` ([datasource_store.go](../platform/pgstore/datasource_store.go)) chạy `connectSafeDSN` (`statement_timeout=10s`, chặn `superuser`/`BYPASSRLS`), mã hóa DSN bằng AES-256-GCM (`keyvault`) và không bao giờ tuần tự hóa `encrypted_secret` ra JSON.

### 2. Logic / Architecture Issues (Đã phát hiện & xử lý dứt điểm)
- **Trùng lặp logic Readiness Gate (`DRY`):** Trước audit, vòng lặp đọc `ListAgentDataSources` → lọc `active` → gọi `CheckAgentReadiness` bị lặp lại ở cả `agentsUpdate` và `agentSourcesDelete`. Đã gom về 1 hàm duy nhất `s.verifyAgentReadiness(...)` ([handlers_agent_sources.go](../internal/httpapi/handlers_agent_sources.go)).
- **Thiếu kiểm tra SSRF cho nguồn `url`:** Trước audit, `agentSourcesUpsert` lưu `config["url"]` mà chưa kiểm tra IP nội bộ/metadata. Đã chặn ngay bằng `safenet.ValidatePublicURL(...)` + bổ sung test hồi quy (`169.254.169.254` → `400`).
- **Hardcode `port = 5432` & Khóa upload theo `fullAccess`:** Đã gỡ hoàn toàn mặc định `5432` ở cả FE và BE (bắt buộc nhập `port` `1..65535`), đồng thời mở quyền `/v1/ingest/upload` theo capability tường minh `documents.manage` / `agents.manage` ([handlers_upload.go](../internal/httpapi/handlers_upload.go)).
- **Lách Readiness Gate khi xóa nguồn cuối:** Đã xử lý tự động hạ Bot đang `active` về `draft` khi xóa nguồn dữ liệu cuối cùng (`demoted_to_draft: true`).

### 3. Slop, Quality, SOLID & Performance Radar (Before → After)
- **Primitive Obsession (`AgentStatus`):** Thay các chuỗi thô `"draft" | "active" | "paused" | "archived"` bằng typed enum `policy.AgentStatus` + `policy.ParseAgentStatus` ([capabilities.go](../core/policy/capabilities.go)) và dùng thống nhất ở `agent_store.go`, `handlers_agents.go`, `handlers_agent_sources.go`.
- **FE God-Components (`SRP`):**
  - `AgentsStudioPanel.tsx`: giảm từ `522` dòng → `~265` dòng bằng cách tách `AgentStepBaseInfo.tsx` (Bước 1) và `AgentStepHarness.tsx` (Bước 3).
  - `AgentStepSources.tsx`: giảm từ `473` dòng → `~145` dòng bằng cách tách `AgentSourceRagForm.tsx` (Bước 2A) và `AgentSourceDbForm.tsx` (Bước 2B).
- **BE File Size Ceiling:** Tách `handlers_agent_keys_scoped.go` (`128` dòng) khỏi `handlers_agent_sources.go` để toàn bộ file Go nằm gọn dưới trần `350` dòng (`0` vi phạm `gatecheck`).

### 4. Inverse Pyramid Gates (Prose → Deterministic Gate)
- **Tier 1 (Type & DB Constraint):** Khóa `CHECK (agent_type IN ('rag_chatbot', 'db_analyst'))` và `CHECK (source_type IN ('file', 'url', 'database'))` ở SQL + `policy.AgentType` / `policy.AgentStatus` ở Go.
- **Tier 2 (AST & Structural Gates):** `TestMutatingRoutesEnforceRBACMiddleware` tự động kiểm tra 100% route ghi mới của Bot/Source/Key; `gatecheck` khóa trần 350 dòng và 0 comment slop; `fe_gate.sh` khóa 0 `any` cast.
- **Tier 3 (Behavior Regression Tests):** `TestAgentCRUDGuardsAndCeiling` & `TestAgentSourcesReadinessAndScopedKeys` phủ đủ: loại Bot sai (`400`), SSRF URL (`400`), thiếu port (`400`), Readiness Gate (`422`), tự hạ `draft` khi xóa nguồn cuối, và khóa trần kép API Key (`403`).
