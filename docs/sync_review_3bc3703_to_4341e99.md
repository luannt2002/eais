# Đối Chiếu & Phản Biện Đồng Bộ (`90b07d5` → `3bc3703` → `4341e99`)

Tài liệu này tổng hợp kết quả audit hai chiều (**Khen & Chê**) đối với 34 commit trên nhánh `main` (`5a5afde` → `3bc3703`), giải thích rõ **vì sao commit `4341e99` khôi phục lại 5 cụm mã bị xóa ở `d5186a3` và vá 4 điểm kỹ thuật**, để hai bên cùng phản biện và chốt dứt điểm.

---

## 1. Phần KHEN — Toàn bộ giá trị lớn từ `5a5afde..3bc3703` đã giữ nguyên 100%

1. **Kiến trúc phân tầng 1 chiều cực kỳ sạch (`d5186a3` → `5d2e4b3`):**
   - Tách thư viện thuần sang `pkg/` (`pkg/guardrails`, `pkg/sqlguard`, `pkg/httpsec`, `pkg/jsonrepair`, `pkg/keyvault`, `pkg/mdtable`, `pkg/metrics`, `pkg/safenet`) với `0` import nội bộ.
   - Đẩy pipeline lên `execution/pipeline/` để khôi phục `core/` thuần kernel 1 chiều; tách `plugins/discrepancy/` & `plugins/reconcile/` có cờ mềm bật/tắt cho pilot.
   - Chia nhỏ store Postgres theo bounded context dưới `internal/store/pg/` và ép `internal/httpapi/` đi qua `internal/store/contracts/`.
   - Thêm 2 cổng AST mới rất mạnh: `internal/gates/dag_gate_test.go` và `internal/gates/failfast_gate_test.go`; toàn repo `0` file Go production vượt trần 350 dòng.
2. **Bảo mật & hiệu năng thực chiến (`5a5afde` → `8f62507`, `b3684aa`, `feb9207`):**
   - Vá chặt `execApprovedSQLWriteAction` trong `internal/httpapi/handlers_approvals.go` (hỗ trợ Vault DSN, chặn giả mạo `dsn_env`, ép `pack.AllowedTables` của tenant).
   - Khóa `requireDelegatedScope` cho `documentsList`, `documentInspect`, `toolSQLTemplatesList`, `toolSQLValidate`, `toolSQLPlan`, `toolSQLTemplatesRun`, `toolSQLWritePreview`.
   - `internal/httpapi/upload_stream.go` streaming multipart 32KB + semaphore 429; `execution/nl2sql/template_result_cache.go` hash canonical có length-prefix an toàn theo `row_scope`; `internal/config/validate.go` fail-fast secret `>= 32` byte.
   - Đồng bộ đa pod (thu hồi phiên, block events, khóa ingest) và chế độ hiển thị Pilot gọn 4 luồng lõi trên UI (`ui/web/src/components/AppShell.tsx`).
3. **Các luồng nghiệp vụ mới có giá trị rõ ràng:**
   - `execution/brief/` (WorkingBrief 50-slot + PII guard + `LastResultRefs`), `execution/approvals/confirmtoken.go` (one-time HMAC-SHA256 nonce + `ConfirmAndExecute`), `execution/pipeline/unified_router.go` (đưa nhánh DB vào `RouteSQLQuery` qua đủ 3 lớp S9), `observability/telemetry/`, và `db/migrations/0004_scoped_agent_key_lookup.sql` + `db/migrations/0005_working_briefs_and_confirm_tokens.sql` đều bật `FORCE RLS`.

---

## 2. Vì sao `4341e99` KHÔI PHỤC lại 5 cụm bị xóa ở `d5186a3` (Mời team phản biện)

Commit `d5186a3` đã xóa một loạt file theo tiêu chí *"0 external caller"* (mã chưa nối dây). Theo cổng **Unwired vs Dead Code Guard** trong `.agents/skills/project-audit-mentor/SKILL.md`, mã hạ tầng có chủ đích cho lộ trình không nên xóa ngầm nếu chưa có quyết định bỏ tính năng. `4341e99` đã khôi phục 5 cụm này vào đúng vị trí kiến trúc mới và khóa xanh `go test` + `dag_gate_test.go`:

| # | Cụm đã khôi phục ở `4341e99` | Lý do giữ lại | Câu hỏi phản biện gửi team |
|---|---|---|---|
| **1** | `execution/pipeline/ingress/` (`burst.go`, `dedup.go`, `speaker.go`) | 3 primitive đã rút ra từ kênh chat nhóm trước đây (`BurstBuffer` gom tin dồn dập 1.5s, `MessageDeduper`, `DefuseFakeSpeakerLabel` chống giả mạo nhãn người nói) — chuyển lên `execution/pipeline/ingress/` để đạt chuẩn DAG mới. | Nếu EAIS vẫn phục vụ Zalo/Messenger nhóm chat qua `/v1/ask`, cần giữ để nối vào ingress. Nếu chắc chắn không hỗ trợ nhóm chat nữa thì phản biện để chốt bỏ. |
| **2** | `execution/workflow/` (`graph.go`, `runner.go`, `checkpoint.go`) | Động cơ chạy DAG `O(V+E)` (Kahn) + Checkpoint tạm dừng chờ duyệt 4-mắt dành cho bảng `eais_workflow_runs` — hiện `internal/httpapi/handlers_workflows.go` vẫn đang mở route `GET/POST /v1/workflows/runs`. | Nếu giữ route `/v1/workflows/runs` thì động cơ này là mảnh ghép trực tiếp để chạy/resume thật; nếu bỏ workflow hoàn toàn thì nên gỡ đồng bộ cả handler & bảng DB thay vì chỉ xóa engine. |
| **3** | `intelligence/models/image_gen_harness.go` & `intelligence/models/vision_rubric.go` | Năng lực **Vision Harness 2 chiều** (`INV`/`DOM`: vừa phân tích ảnh vừa chuẩn hóa spec & kiểm chứng ảnh sinh ra). Đã được yêu cầu giữ & nâng cấp trước đợt đồng bộ. | Team có kế hoạch tách hẳn chiều sinh ảnh sang service khác không? Nếu không, giữ lại để không mất luồng Vision 2 chiều. |
| **4** | `intelligence/rag/chunk/bitemporal.go`, `intelligence/rag/parse/google_url.go`, `intelligence/rag/parse/multimodal.go`, `intelligence/rag/retrieve/cache_epoch.go` + `ConvexFusion` / `RRFRoundRobin` / `CliffDetectFilter` / `ApplyCharCapAndReorder` trong `intelligence/rag/retrieve/` | Các khối nền cho RAG thế hệ mới: sự kiện hai chiều thời gian (`TemporalFactStore`), xuất Google Docs/Sheets/Slides/Drive (`BuildGoogleExportURL`), khối đa phương thức (`MultimodalBlock`), khóa cache theo epoch (`CacheEpoch`), và các thuật toán truy xuất chuẩn paper (`ConvexFusion`, `RRFRoundRobin`, `CliffDetectFilter`, `ApplyCharCapAndReorder` đếm rune tiếng Việt). | Các thuật toán này `0` phụ thuộc ngoài, không làm tăng rủi ro runtime và đã có unit test phủ cao. Nếu thấy khối nào thực sự không dùng trong 6 tháng tới, mời chỉ đích danh để thảo luận gỡ có chủ đích. |
| **5** | `execution/dataguard/harness_composer.go` & `execution/dataguard/write_guard.go` | Lớp bảo vệ ghi & dựng harness cho đa CSDL (`execution/dataguard/` vẫn còn đủ driver Postgres/MySQL/MongoDB). | Nếu đã chuyển toàn bộ kiểm duyệt ghi đa CSDL sang `pkg/sqlguard/` thì phản biện để hợp nhất; nếu MySQL/MongoDB vẫn cần lớp này thì giữ. |

---

## 3. Phần CHÊ — 4 lỗi thật đã vá ngay ở `4341e99`

1. **Hở quyền Agent Key ở `toolSQLConnectionGet` (`internal/httpapi/handlers_sql_connection.go`):**
   - *Vấn đề:* Endpoint chỉ kiểm tra `s.appFor(pr)`, chưa gọi `requireDelegatedScope` → Agent Key chỉ có quyền đọc tài liệu vẫn gọi được `GET /v1/tools/sql/connection` và thấy `db_target` + `dsn_env`.
   - *Đã vá:* Thêm `requireDelegatedScope(w, pr, "sql.read", "metrics.read")` đồng nhất với `toolSQLPlan` và `toolSQLTemplatesList`.
2. **Dương tính giả ở `ResolveOrdinal` (`execution/brief/brief.go`):**
   - *Vấn đề:* Khớp chuỗi con thô `"đầu"` / `"cuối"` → câu bình thường như *"bắt đầu quy trình thế nào"*, *"đầu tư bao nhiêu"*, *"cuối tuần này họp lúc mấy giờ"* bị nhận nhầm thành tham chiếu `LastResultRefs[0]` / `LastResultRefs[n-1]`.
   - *Đã vá:* Đổi sang danh sách cụm thứ tự rõ nghĩa (`firstOrdinalMarkers` / `lastOrdinalMarkers`) và bổ sung negative test trong `execution/brief/brief_test.go`.
3. **Tự viết `sortStrings` trong `execution/brief/service.go`:**
   - *Đã vá:* Xóa insertion sort thủ công, thay bằng `slices.Sort(keys)` của Go stdlib.
4. **Rò bộ nhớ & `map[string]bool` trong `TokenMemoryStore` (`execution/approvals/confirmtoken.go`):**
   - *Vấn đề:* `used map[string]bool` không đồng chuẩn repo và `TokenMemoryStore` không bao giờ dọn entry hết hạn khi chạy in-memory lâu.
   - *Đã vá:* Đổi sang `map[string]struct{}` và tự dọn entry quá `Expires` trong `Put` khi `len(s.m) >= 256`.

---

## 4. 2 điểm mở cần team cùng đánh giá thêm (Chưa sửa ở `4341e99`)

1. **Migration cũ bị sửa/xóa ở `d5186a3` (`db/migrations/0001_schema.sql` sửa trực tiếp, file migration 0003 cũ bị xóa):**
   - Với DB mới (pilot/dev) thì gọn, nhưng nếu đã có DB staging/prod chạy sẵn migration 0003 cũ thì có nguy cơ lệch schema/checksum. Đề xuất từ nay khóa bất biến mọi migration đã release, mọi thay đổi DB mới luôn tạo file số mới (`0006_...`).
2. **Thứ tự định tuyến Docs vs DB trong `execution/pipeline/unified_router.go`:**
   - Hiện tại `RouteSQLQuery` chỉ chạy như fallback **sau khi** router trả `RouteReject` + `OutcomeOutOfScope`. Nếu câu hỏi số liệu DB tình cờ trùng từ khóa với 1 tài liệu PDF (nên router chọn `RouteRAG`), nó sẽ đi vào RAG thay vì DB. Cần bàn hướng phân giải trực tiếp (Hybrid Docs+DB hoặc classifier ưu tiên SQL khi có thực thể/chỉ số thuộc `SQLPack`).

---

## 5. Trạng thái kiểm chứng tại `4341e99`
- `go vet ./...`: **PASS** (0 cảnh báo).
- `go test -count=1` trên 17 package bị ảnh hưởng: **PASS 100%**.
- `./scripts/ci/verify.sh --fast`: **PASS 5/5 gates** (`912` file Go, `0` vi phạm).
