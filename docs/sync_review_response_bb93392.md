# Phản Biện & Chốt Hai Chiều Cho Đợt Đồng Bộ (`3bc3703` → `bb93392`)

> Tài liệu này phản hồi trực tiếp từng mục trong [sync_review_3bc3703_to_4341e99.md](file:///home/luannt/application/opensource/eais/docs/sync_review_3bc3703_to_4341e99.md) dựa trên kiểm chứng trực tiếp mã nguồn và chạy `-race` tại `bb93392`. Mục tiêu là **giữ toàn bộ điểm đúng, vá ngay điểm hở còn lại, và phản biện thẳng những điểm chồng vai** để hai bên chốt thống nhất.

---

## 1. Những điểm bên kia CHỈ ĐÚNG — Đã đồng thuận & Sửa dứt điểm ngay

### A. Toàn bộ 4 lỗi kỹ thuật đã vá ở `4341e99` (Giữ nguyên 100%)
1. **`toolSQLConnectionGet` thiếu `requireDelegatedScope` (`internal/httpapi/handlers_sql_connection.go:95`):** Bắt rất chuẩn — bịt lỗ hổng để lộ `db_target` + `dsn_env` cho Agent Key chỉ có quyền đọc tài liệu.
2. **Dương tính giả ở `ResolveOrdinal` (`execution/brief/brief.go:181-204`):** Bắt rất chuẩn — tránh câu *"bắt đầu"*, *"đầu tư"*, *"cuối tuần"* nhận nhầm sang `LastResultRefs`.
3. **Thay `sortStrings` bằng `slices.Sort` (`execution/brief/service.go:96`):** Gọn, đúng chuẩn stdlib.
4. **`TokenMemoryStore` đổi `map[string]struct{}` + tự dọn entry hết hạn (`execution/approvals/confirmtoken.go:53-73`):** Chống rò bộ nhớ khi chạy test/in-memory dài.

### B. Điểm mở 4.2 — Thứ tự định tuyến Docs vs DB (`execution/pipeline/unified_router.go`) → **ĐÃ SỬA NGAY**
- **Nhận định của bên kia hoàn toàn đúng:** Trước commit này, `applyUnifiedRoute` chỉ chuyển sang `RouteSQLQuery` khi rơi vào `RouteReject + OutcomeOutOfScope`. Nếu câu hỏi số liệu DB tình cờ trùng từ khóa với tài liệu PDF (rơi vào `RouteRAG` qua `intent:fallback`), nhánh SQL bị bỏ qua.
- **Cách đã sửa (tối giản, tất định, không phá test cũ):**
  - Thêm interface tùy chọn `StructuredQueryMatcher` (`ShouldPreferStructuredQuery(ctx, pr, question) bool`) trong `execution/pipeline/ask.go`.
  - `ProjectDBExecutor.ShouldPreferStructuredQuery` (`internal/runtime/project_db_executor.go`) kiểm tra `hasSQLReadScope` → tải `SQLPack` + `SQLTemplates` → gọi `nl2sql.MatchTemplateForQuestion` (Template-First tất định, `0` LLM).
  - Trong `execution/pipeline/unified_router.go`: khi `!a.DocsOnly && mediaCount == 0 && plan.Route == RouteRAG && cls.Intent.Rule == "intent:fallback"` mà `ShouldPreferStructuredQuery == true` → ưu tiên định tuyến thẳng sang `RouteSQLQuery` trước fallback RAG. Các intent tài liệu tường minh (`Rule != "intent:fallback"`) và tenant `DocsOnly` vẫn giữ nguyên `RouteRAG`.
  - Đã khóa bằng 3 test mới trong `execution/pipeline/unified_router_priority_test.go`.

### C. Điểm mở 4.1 — Khóa bất biến Migration DB (`0001..0005`) → **ĐỒNG Ý 100%**
- Thống nhất khóa bất biến toàn bộ migration đã phát hành (`0001_schema.sql` → `0005_working_briefs_and_confirm_tokens.sql`). Mọi thay đổi schema từ nay trở đi bắt buộc tạo file tăng dần (`0006_...`), không sửa hay xóa file cũ.

---

## 2. Phản Biện Thẳng Về 5 Cụm Mã Được Khôi Phục Ở `4341e99` (Bằng Chứng Đĩa Thật)

Cả 5 cụm đều đã đặt đúng tầng DAG mới và pass `verify.sh --fast` + `-race`, phù hợp với nguyên tắc **hạn chế xóa vội code trong giai đoạn Pilot**. Tuy nhiên, có **2 điểm trùng vai thật sự** cần ghi nhận rõ để không thành nợ kỹ thuật ngầm:

| Cụm | Phản biện kỹ thuật từ đĩa thật | Đề xuất chốt chung |
|---|---|---|
| **1. `execution/pipeline/ingress/` (`burst.go`, `dedup.go`, `speaker.go`)** | `grep` xác nhận **`0` prod caller**, trong khi **`internal/httpapi/middleware/coalescer.go` (`MessageCoalescer`) ĐANG LIVE** sau cờ `EAIS_COALESCE_WINDOW_MS` và giải quyết đúng bài toán gom tin nhắn dồn dập (`BurstBuffer`). Hiện repo đang tồn tại **2 bộ gom tin song song**. | Giữ `speaker.go` (`DefuseFakeSpeakerLabel`) & `dedup.go` cho kênh chat nhóm; nhưng **nên hợp nhất `BurstBuffer` vào `middleware.MessageCoalescer`** (1 nguồn duy nhất) khi nối ingress thật. |
| **2. `execution/workflow/` (`graph.go`, `runner.go`, `checkpoint.go`)** | `grep` xác nhận **`0` prod caller**. `internal/httpapi/handlers_workflows.go` chỉ là CRUD lưu/đọc trạng thái trên bảng `eais_workflow_runs`, không gọi `execution/workflow.Runner`. | Giữ tạm qua đợt Pilot theo nguyên tắc không xóa vội; **chốt mốc sau Pilot**: hoặc nối `Runner` thật vào `handlers_workflows.go`, hoặc gỡ đồng bộ cả engine + route thay vì để `752` dòng đứng rời. |
| **3. `intelligence/models/{image_gen_harness,vision_rubric}.go`** | `0` prod caller nhưng `0` phụ thuộc ngoài, không tăng rủi ro runtime. | **Đồng ý giữ** làm bộ kiểm định Vision 2 chiều. |
| **4. `intelligence/rag/{chunk/bitemporal,parse/google_url,parse/multimodal,retrieve/*}`** | Thuật toán thuần (`ConvexFusion`, `RRFRoundRobin`, `CliffDetectFilter`, `CacheEpoch`), `0` phụ thuộc ngoài, test phủ tốt. | **Đồng ý giữ** dưới kỷ luật `KEEP_BASE` (chỉ bật lên prod khi có bài eval chứng minh tốt hơn cấu hình mặc định). |
| **5. `execution/dataguard/{write_guard,harness_composer}.go`** | `0` prod caller; với PostgreSQL thì `pkg/sqlguard/write_preview.go` đã bảo vệ ghi parameterized `$1, $2` trên prod. | **Đồng ý giữ tạm** nếu định mở rộng kiểm duyệt ghi cho MySQL/MongoDB; nếu chỉ dùng `pkg/sqlguard` cho SQL thì nên gom chung một lớp kiểm duyệt ghi duy nhất để tránh 2 bộ luật song song. |

---

## 3. Lưu Ý Vệ Sinh `docs/` Sau Khi Hai Bên Chốt Xong

- Hiện `docs/` đang có 2 file memo trao đổi theo commit (`sync_review_3bc3703_to_4341e99.md` và file này). Khi hai bên đã đọc xong và chốt thống nhất các đầu mục trên, đề xuất xóa cả 2 file memo tạm để `docs/` quay về đúng bộ tài liệu chuẩn mực lâu dài (`architecture.md`, `operations.md`, `security.md`, `repo_structure_blueprint.md`).
