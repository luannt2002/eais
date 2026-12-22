# Hướng Dẫn Vận Hành & Triển Khai Production (EAIS)

Tài liệu này quy định cấu hình triển khai chuẩn Production, các endpoint giám sát sức khỏe, mô hình chạy nhiều replica (HA) và nguyên tắc **Fail-Fast** của EAIS.

---

## 1. Triển Khai Với Docker Compose

- **Môi trường phát triển / kiểm thử (`deploy/docker-compose.yml`):** Chạy PostgreSQL 17 kèm `pgvector` (`pgvector/pgvector:pg17`) trên `tmpfs`, chỉ bind `127.0.0.1:${EAIS_PG_PORT:-25432}`.
- **Môi trường Production (`deploy/docker-compose.prod.yml`):** Gồm 3 dịch vụ cốt lõi (`pg`, `migrate`, `eais`) và dịch vụ tùy chọn `docling-parser` kích hoạt qua profile `docling`.

```bash
# Chạy Production cơ bản (PostgreSQL pgvector + migrate + EAIS server)
docker compose -f deploy/docker-compose.prod.yml up -d

# Bật kèm bộ phân tích tài liệu Docling
docker compose -f deploy/docker-compose.prod.yml --profile docling up -d
```

---

## 2. Bảng Biến Môi Trường (Khớp `.env.example` & `internal/config/`)

Mọi biến môi trường được nạp và kiểm định một lần tại `internal/config/config.go` trước khi mở cổng HTTP.

### PostgreSQL (`FORCE RLS` + `pgvector`)

| Biến | Mặc định | Ý nghĩa & ràng buộc |
|---|---|---|
| `EAIS_PG_DSN` | *(bắt buộc)* | Chuỗi kết nối ứng dụng (`eais_app`, không phải superuser/bypassrls). |
| `EAIS_PG_ADMIN_DSN` | *(bắt buộc cho migrate)* | Chuỗi kết nối quản trị để chạy `eais migrate`. |
| `EAIS_PG_MAX_CONNS` | `20` | Số kết nối tối đa trong pool (`1..500`). |
| `EAIS_PG_MIN_CONNS` | `2` | Số kết nối tối thiểu (`0..500`, không vượt quá `MAX_CONNS`). |
| `EAIS_PG_CONN_MAX_LIFETIME` | `30m` | Tuổi thọ tối đa của kết nối (`1m..24h`). |
| `EAIS_PG_CONN_MAX_IDLE_TIME` | `5m` | Thời gian nhàn rỗi tối đa (`10s..24h`). |

### HTTP Server, Ops & Rate Limit

| Biến | Mặc định | Ý nghĩa & ràng buộc |
|---|---|---|
| `EAIS_ENV` | `dev` | Một trong: `dev`, `uat`, `staging`, `prod`, `production`, `test`. |
| `EAIS_LISTEN` | `:8080` | Địa chỉ nghe của API chính. |
| `EAIS_OPS_LISTEN` | *(rỗng)* | Địa chỉ nghe riêng cho cổng vận hành nội bộ (`/livez`, `/readyz`, `/metrics`). Bắt buộc khác `EAIS_LISTEN` khi được đặt (ví dụ `:9090`). |
| `EAIS_SHUTDOWN_GRACE_SECONDS` | `30` | Thời gian chờ đóng kết nối khi nhận `SIGTERM`/`SIGINT` (`1..300`). |
| `EAIS_ASK_RPM` | `120` | Giới hạn request/phút cho `/v1/ask` (`1..100000`). |
| `EAIS_LOGIN_RPM` | `20` | Giới hạn request/phút cho đăng nhập (`1..100000`). |
| `EAIS_DISTRIBUTED_RATELIMIT` | `false` | Bật `true` trong môi trường đa replica để chia sẻ bộ đếm qua PostgreSQL. |
| `EAIS_TRUSTED_PROXIES` | *(rỗng)* | Danh sách CIDR proxy tin cậy để đọc `X-Forwarded-For` an toàn. |

### Xác Thực, Bí Mật & Tính Năng

| Biến | Mặc định | Ý nghĩa & ràng buộc |
|---|---|---|
| `EAIS_SSO_ISSUER` | *(rỗng)* | Issuer OIDC cho xác thực JWT. |
| `EAIS_SSO_SIGNING_KEY` | *(bắt buộc nếu không dùng JWKS)* | Khóa ký JWT tối thiểu **32 byte**. |
| `EAIS_PLATFORM_ADMINS` | *(rỗng)* | Danh sách `sub` có quyền quản trị nền tảng (fail-closed nếu rỗng). |
| `EAIS_BYOK_KEK` | *(rỗng)* | Khóa mã hóa AES-256-GCM cho kho khóa BYOK & DB Vault, tối thiểu **32 byte**. |
| `EAIS_CONFIRM_TOKEN_SECRET` | *(rỗng)* | Khóa HMAC-SHA256 cho `ConfirmToken`, tối thiểu **32 byte**. |
| `EAIS_ENABLE_WORKING_BRIEF` | `false` | Bật/tắt `WorkingBrief` lưu tiêu chí xuyên phiên (`EAIS_BRIEF_HISTORY_TURNS` đặt số lượt nhớ). |
| `EAIS_ENABLE_TELEMETRY` | `false` | Bật/tắt endpoint `GET /v1/telemetry`. |
| `EAIS_QA_CONTROLS` | `false` | Bật header QA tất định (`X-EAIS-Now`, `X-EAIS-Task-ID`); luôn bị khóa cứng ở `prod`/`production`. |

### Cổng Mô Hình (LLM, Embedding, Rerank, Rewrite, Vision, Audio)

Mọi vai trò mô hình dùng chung quy ước `EAIS_<ROLE>_PROVIDER`, `EAIS_<ROLE>_BASE_URL`, `EAIS_<ROLE>_MODEL`, `EAIS_<ROLE>_API_KEY`, `EAIS_<ROLE>_MAX_RETRIES`, trong đó `<ROLE>` gồm: `ANSWER`, `ANSWER_FAST`, `ANSWER_FALLBACK`, `EMBED` (`EAIS_EMBED_DIM`, `EAIS_EMBED_BATCH`), `RERANK` (`EAIS_RAG_MIN_SCORE`, `EAIS_RAG_POOL`, `EAIS_CRAG_ENABLED`, `EAIS_CRAG_CONFIDENT_HIGH`), `REWRITE`, `VISION`, `AUDIO`. Để trống `MAX_TOKENS`/`TEMPERATURE`/`REASONING_EFFORT` để dùng mặc định an toàn toàn cục.

---

## 3. Health Probes & Metrics (`/livez`, `/readyz`, `/metrics`)

| Endpoint | Cổng phục vụ | Hành vi chuẩn |
|---|---|---|
| `GET /livez` | `EAIS_LISTEN` & `EAIS_OPS_LISTEN` | Trả `200 OK` miễn là tiến trình HTTP còn sống (kể cả khi PostgreSQL tạm mất kết nối — tránh restart vòng lặp). |
| `GET /readyz` | `EAIS_LISTEN` & `EAIS_OPS_LISTEN` | Kiểm tra kết nối PostgreSQL thực tế; trả `200 OK` khi sẵn sàng nhận lưu lượng và `503 Service Unavailable` ngay khi DB lỗi. |
| `GET /metrics` | Chỉ `EAIS_OPS_LISTEN` | Xuất toàn bộ chỉ số Prometheus (`text/plain`, có `eais_requests_total`) cho scraper nội bộ, không lộ ra cổng API công khai. |
| `GET /v1/metrics` | `EAIS_LISTEN` (có auth) | Yêu cầu xác thực + quyền `metrics.read`, trả chỉ số cô lập theo đúng tenant của `Principal` (JSON hoặc `?format=prometheus`). |

---

## 4. Vận Hành HA Đa Replica

- **Trạng thái dùng chung trên PostgreSQL (`internal/store/pg/*`):** Toàn bộ tenant pack, agent keys, phiên bị thu hồi, audit chain, ingest jobs, working briefs và confirm tokens được lưu bền vững trên PostgreSQL (`FORCE RLS`) và gắn vào lớp HTTP (`internal/httpapi/{httpx,middleware}`) qua các hợp đồng thuần trong `internal/store/contracts/`.
- **Đồng bộ xuyên pod (`startCrossPodSync`):** Các replica đồng bộ cấu hình & trạng thái tenant (`internal/store/pg/governance/`) mà không giữ trạng thái cục bộ độc quyền.
- **Rate limit phân tán:** Đặt `EAIS_DISTRIBUTED_RATELIMIT=true` để hạn mức RPM được thực thi nhất quán giữa tất cả các replica (`internal/store/pg/governance/`, `internal/httpapi/middleware/`).
- **Tự phục hồi job treo:** Khi bất kỳ replica nào khởi động, `FailStaleIngestJobs` (`internal/store/pg/obs/`) đánh dấu thất bại các job ingest bị kẹt quá 15 phút để tránh tắc hàng đợi.
- **Graceful Shutdown:** Khi nhận `SIGTERM`, cả API server và Ops server ngừng nhận kết nối mới và chờ tối đa `EAIS_SHUTDOWN_GRACE_SECONDS` để hoàn tất request đang chạy.

---

## 5. Nguyên Tắc Fail-Fast Tuyệt Đối

EAIS **không bao giờ tự động hạ cấp im lặng (silent fallback) về bộ nhớ RAM** khi hạ tầng hoặc cấu hình gặp sự cố:

1. **Sai cú pháp hoặc thiếu cấu hình lúc boot:** `config.Load` từ chối khởi động ngay (exit code `2`) khi biến số/duration/enum sai, `EAIS_PG_MIN_CONNS > EAIS_PG_MAX_CONNS`, `EAIS_OPS_LISTEN == EAIS_LISTEN`, khóa bí mật `< 32` byte, hoặc thiếu cả JWKS lẫn `EAIS_SSO_SIGNING_KEY`.
2. **Lỗi kết nối PostgreSQL hoặc chưa có tenant pack:** Tiến trình thoát tường minh (exit code `1` hoặc `2`) thay vì khởi tạo kho RAM giả.
3. **Lỗi khởi tạo bảo mật / delegation / audit chain:** Trả lỗi ngay lúc boot hoặc trả HTTP `502`/`503` tường minh tại runtime.
4. **Khóa tự động bằng cổng kiểm:** `internal/gates/failfast_gate_test.go` cấm tuyệt đối việc đọc `os.Getenv`/`os.LookupEnv` hoặc rẽ nhánh `dev`/`prod` bên trong các tầng domain (`pkg/`, `core/`, `data/`, `intelligence/`, `reliability/`, `execution/`, `plugins/`).

---

## 6. Triển Khai Dùng Thử (Pilot) Trong 30 Phút

Để triển khai nhanh môi trường dùng thử gọn nhẹ cho kịch bản **Đơn hàng & Công nợ** mà vẫn giữ nguyên toàn bộ mã nguồn tính năng mở rộng sau cờ cấu hình:

### Bước 1: Kiểm tra gói Pilot mẫu (`scripts/uat/pilot_demo_pack.json`)

```bash
python3 scripts/uat/project_pack_lint.py --pack scripts/uat/pilot_demo_pack.json
# Kỳ vọng: PROJECT_PACK_LINT: blockers=0 warnings=0
```

Gói mẫu đã khai báo sẵn `allowed_tables`, `sensitive_columns`, `row_scope_rules` (khóa theo `branch_id`), 4 `sql_templates` (tự động cache kết quả 60s theo `(tenant_id, workspace_id, row_scope_hash, template_id, normalized_params)`), và 2 `write_templates` duyệt 4 mắt (cấm `DELETE`).

### Bước 2: Bật chế độ Pilot bằng 2 cờ mềm

| Biến | Mặc định | Khuyến nghị Pilot | Tác dụng |
|---|---|---|---|
| `EAIS_ENABLE_PLUGINS` | `reconcile,discrepancy` | `none` | Tắt các plugin đối soát mở rộng trong giai đoạn Pilot; đổi lại `reconcile,discrepancy` khi cần bật lại. |
| `EAIS_ENABLE_EVAL_API` | `true` | `false` | Ẩn nhóm endpoint đánh giá nội bộ trên cổng API chính; đổi lại `true` khi chạy bộ đo chất lượng. |

```bash
export EAIS_ENABLE_PLUGINS=none
export EAIS_ENABLE_EVAL_API=false
export EAIS_PILOT_RO_DSN="postgres://pilot_ro:<password>@<host>:5432/<db>?sslmode=require"
docker compose -f deploy/docker-compose.prod.yml up -d
```

### Bước 3: Nạp gói mẫu & kiểm tra nhanh

1. Kiểm tra `GET /readyz` trả `200 OK`.
2. Nạp `scripts/uat/pilot_demo_pack.json` qua API quản trị SQL Pack của tenant (`POST /v1/tools/sql/pack`).
3. Hỏi lặp lại câu thống kê khớp template (ví dụ doanh thu hoặc công nợ quá hạn theo chi nhánh) để xác nhận hit cache kết quả (`<10ms`, `0` token LLM) và tự động cô lập dữ liệu khi đổi `branch_id`.

## Sizing & Khuyến nghị triển khai v1 Pilot

- **Mô hình Pod v1 Pilot:** Chạy **1 Active Pod + 1 Cold Standby** (`EAIS_MULTI_POD=false`), dùng chung PostgreSQL 17 (`eais_app` non-superuser, không có `BYPASSRLS`). Khi scale N-pod (`EAIS_MULTI_POD=true`), preflight sẽ khóa cứng yêu cầu PostgreSQL backing cho `ConfirmToken` và `IngestJobs`.
- **Trần Media & RAM Container:** Mặc định `EAIS_MAX_ASK_MEDIA_BYTES=16777216` (`16MB`) và `EAIS_MAX_ASK_MEDIA_CONCURRENCY=4`. Lưu ý khi Go đọc JSON + giải mã Base64, bộ nhớ đỉnh thực tế tăng **3×–5×** (buffer body + chuỗi Base64 + mảng byte giải mã + GC), tương đương **~200–320MB peak RAM** cho 4 request media đồng thời — đặt memory limit container tối thiểu **1–2GB**.
- **Quota & Failover:** `DailyTokenLimit` mặc định chạy **fail-open** khi PG lỗi (`EAIS_QUOTA_FAIL_CLOSED=false`, có `askLimiter` cục bộ và cảnh báo log làm phanh tạm; bật `true` cho tier free/untrusted). `FailoverGateway` giới hạn thời gian chờ Primary tối đa `min(60% budget còn lại, 30s)` trước khi chuyển sang Fallback.
