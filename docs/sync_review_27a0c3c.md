# Đánh Giá, So Sánh & Audit Đợt Đồng Bộ (`ff5ed28` → `27a0c3c`)

> Đối chiếu trực tiếp `22` commit mới trên `origin/main` (`128 files changed, +6267 / -2263`, `938` Go files) sau khi chạy độc lập `bash scripts/ci/verify.sh --fast` (PASS 0 vi phạm), `go vet ./...` (PASS), và `go test -count=1` toàn bộ cụm bị chạm (PASS 100%).

---

## 1. Phần KHEN — Các nâng cấp thực chiến rất giá trị đã giữ nguyên 100%

1. **Tiếp thu & dọn trùng vai gọn (`465eaf0`):** Xóa `burst.go` trong `execution/pipeline/ingress/` (trùng `middleware.MessageCoalescer`) và dọn sạch 2 file memo trao đổi cũ trong `docs/`.
2. **Bảo mật & Startup Preflight (`b07d7aa`, `94916fd`, `d705765`, `1fbb06e`, `1eb4050`):**
   - Khóa `GET /v1/config/draft` về `adminOnly` và chặn non-admin draft bypass.
   - Chặn PII trong `WorkingBrief` slot keys, đồng bộ clock dọn `confirmtoken`, chặn host spoofing ở `google_url` và role-tag spoofing ở `ingress/speaker.go`.
   - Thêm Production Startup Preflight (kiểm secret `>= 32B`, `EAIS_REQUIRE_PDFTOTEXT=true`, multi-pod store).
3. **Hiệu năng & Chống OOM/treo trên Prod (`30a2907`, `9045834`, `31462af`, `c96961d`, `00b1451`):**
   - `internal/runtime/sql_pack_cache.go` (`singleflight` + TTL `15s`) tránh gọi PG lặp giữa `ShouldPreferStructuredQuery` và `TryStructuredQuery`.
   - Cắt trần failover primary `30s`, thêm media concurrency semaphore (`EAIS_MAX_ASK_MEDIA_CONCURRENCY=4`, `503 Retry-After: 2`), media cap `16MB`, propagate `shutdown ctx` cho async uploads, `mem_limit: 2g`, `GOMEMLIMIT=1600MiB`.
4. **Độ phủ Test & Coverage Floor (`956679e` → `8aaae0e`):** Nâng coverage 45 package (Security Core `86–99%`, `catalog` `100%`, `httpx` `100%`, `pkg/metrics` `98.6%`, `dataguard` `94.5%`, `mcp` `91.0%`, `nl2sql` `87.3%`) + khóa bằng `coverage_floor.py`.
5. **Production Launch Kit (`27a0c3c`):** `deploy/PROD_LAUNCH_KIT.md` + `deploy/.env.prod.template` rất sát vận hành (PG 17 2-role bootstrap + verify `FORCE RLS`, 5 bước smoke test, Top 5 alert, rollback `< 5 phút`).

---

## 2. Phần CHÊ & So Sánh — 2 điểm đã vá ngay + 3 điểm cần chốt tiếp

### A. Đã vá ngay trong commit này
1. **Nuốt lỗi `ListSQLTemplates` trong `internal/runtime/sql_pack_cache.go:97`:**
   - *Vấn đề:* `stored, _ := st.ListSQLTemplates(...)` bỏ qua lỗi PG rồi **cache luôn trạng thái thiếu toàn bộ template trong 15s** (vi phạm Fail-Fast).
   - *Đã sửa:* Trả lỗi `err` từ `fetchSQLPackBundle` để `sqlPackCache.load` không cache kết quả lỗi, kèm unit test xác minh trong `internal/runtime/sql_pack_cache_test.go`.
2. **Bỏ nhãn version `v1` ở tiêu đề `deploy/PROD_LAUNCH_KIT.md:1`:**
   - Đổi `# EAIS v1 Pilot — Production Launch Kit` → `# EAIS Pilot — Production Launch Kit` để đồng nhất quy ước không gắn nhãn version trong tài liệu.

### B. 3 điểm còn mở gửi bên kia cùng review & chốt
1. **Chính sách `EAIS_QUOTA_FAIL_CLOSED=false` & `EAIS_DISTRIBUTED_RATELIMIT=false` trong `deploy/docker-compose.prod.yml:65-66`:**
   - Phù hợp cho topology Pilot **1 Active Pod + 1 Cold Standby**, nhưng khi bật `EAIS_MULTI_POD=true` hoặc cần trần chi phí LLM cứng (billing cap), nên bắt buộc `EAIS_DISTRIBUTED_RATELIMIT=true` (có thể kiểm ngay trong Startup Preflight khi `EAIS_MULTI_POD=true`) và cân nhắc `EAIS_QUOTA_FAIL_CLOSED=true`.
2. **Đóng gói `ui/web` Console + Reverse Proxy/TLS trong `deploy/docker-compose.prod.yml`:**
   - Hiện `deploy/docker-compose.prod.yml` mới có `pg`, `migrate`, `eais`, `docling-parser`; Reverse Proxy mới mô tả bằng văn bản trong `PROD_LAUNCH_KIT.md`. Đề xuất bổ sung profile `console` (Nginx/Caddy + static build `ui/web`) để đạt đúng trải nghiệm "1 lệnh lên sóng".
3. **`execution/dataguard/write_guard.go` (0 prod caller):**
   - Đã được harden rất kỹ ở `d705765`, nhưng luồng ghi SQL prod hiện vẫn đi qua `pkg/sqlguard/write_preview.go`. Cần chốt rõ: hoặc nối `write_guard.go` làm cổng chung cho MySQL/MongoDB khi kích hoạt Multi-DB write, hoặc hợp nhất luật để tránh duy trì 2 bộ guard ghi song song.

---

## 3. So Sánh Nhanh Trước & Sau Đợt Đồng Bộ (`ff5ed28` → `27a0c3c` + bản vá này)

| Trục đánh giá | Tại `ff5ed28` | Sau `27a0c3c` + bản vá này |
|---|---|---|
| **Số file Go qua `gatecheck`** | `913` files (0 vi phạm) | **`938` files (0 vi phạm)** |
| **Coverage Floor tự động** | Chưa có | **Đã khóa `coverage_floor.py` trên 45 package** |
| **Startup Preflight & OOM Guard** | Cơ bản (`config.Load`) | **Preflight Prod + Media Semaphore + 30s Failover Cap + `GOMEMLIMIT`** |
| **SQL Pack Lookup** | Gọi DB 2 lần / lượt hỏi | **`singleflight` + TTL 15s (đã vá Fail-Fast khi `ListSQLTemplates` lỗi)** |
| **Bộ Launch Kit Prod** | Chưa có runbook SQL/Smoke | **Đủ 2-role PG, verify `FORCE RLS`, 5 bước Smoke Test, Top 5 Alert** |
| **Tình trạng sẵn sàng Pilot** | Đạt cổng Backend Logic | **Sẵn sàng chạy Launch Day Smoke Test trên Staging có PG 17 + `ui/web` build** |
