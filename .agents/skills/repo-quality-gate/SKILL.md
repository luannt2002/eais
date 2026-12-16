---
name: repo-quality-gate
description: Reusable pre-commit, git cleanup, and deterministic Go architecture/quality gate skill. Use before committing, during code review, or to enforce clean-architecture rules (line ceiling, zero comment slop, English naming, pure-domain DIP, dev/prod parity, vendor-agnostic code, and no-SKIP test checks) across any Go repository via .repo-gates.json.
---

# Repo Quality Gate — Pre-Commit, Cleanup & Architecture Verifier

Skill này tách hoàn toàn **quy trình dọn dẹp git, review và cổng kiểm soát chất lượng chung** ra khỏi logic tính năng của dự án. Mọi quy tắc đặc thù của từng dự án chỉ nằm trong 1 tệp cấu hình `.repo-gates.json` tại thư mục gốc; phần bất biến nghiệp vụ riêng của dự án (như hợp đồng route hay quy tắc domain riêng) vẫn nằm trong bộ test của chính dự án đó.

## 1. Phạm vi & Ranh giới

- **Skill này sở hữu (tái sử dụng cho mọi dự án Go):**
  1. Vệ sinh Git trước commit (chặn binary, dump, file bí mật, kiểm `gofmt`).
  2. Kiểm tra tất định bằng Go AST (`scripts/gatecheck/` — chỉ dùng thư viện chuẩn Go, chạy mượt trên Windows/macOS/Linux, không cần `bash` hay `python3`):
     - Trần số dòng file production (`max_prod_lines`).
     - Chặn comment thừa (`no_comment_slop`, chỉ giữ chỉ thị `//go:`).
     - Chuẩn hóa tên tệp & tên hàm `Test*` (`forbidden_filename_regex`, `forbidden_test_name_regex`): cấm tuyệt đối tên tệp kiểu phiên bản/đợt làm/vá tạm (`*_v1*`, `*_v2*`, `*_tier1*`, `*_tier2*`, `*_phase*`, `*_wave*`, `*_fix*`, `*_patch*`, `*_0e*`, `*_u1*`) — luôn đặt tên theo đúng trách nhiệm domain.
     - Bảo vệ tầng Pure Domain không import driver hạ tầng (`pure_domain_prefixes` + `forbidden_domain_imports`).
     - Bảo vệ Dev/Prod Parity: cấm `os.Getenv`/`LookupEnv` và rẽ nhánh `"dev"`/`"prod"` trong domain (`no_env_prefixes`, `no_mode_branch_prefixes`).
     - Chặn rò rỉ tên nhà cung cấp/hãng trong mã (`vendor_sha256`).
     - Cổng cấm `SKIP` test trên luồng `go test -json` (`-skip-json`).
- **Dự án sở hữu (không gộp vào skill):**
  - Các bất biến gắn trực tiếp với struct/biến nghiệp vụ riêng của dự án (ví dụ: khớp 1-1 `implementedRoutes` ↔ `routeExecutors`, `KnowledgeQuery.EpochSignature`, `*Request` cấm trường `tenant`).

## 2. Quy trình Pre-Commit & Cleanup Bắt Buộc (5 Bước)

Thực hiện đúng thứ tự trước mỗi lần commit hoặc review:

### Bước 1 — Vệ sinh Git (Git Hygiene)
1. Chạy `git status -sb` và `git diff --stat`.
2. Kiểm tra và loại bỏ tệp rác chưa track: binary build (`*.exe`, binary ở root), dump lớn (`*.dump`, `*.sql.gz`), tệp bí mật (`.env`, `.env.live`, `*.pem`, `*.key`).
3. Xác nhận `.gitignore` đã chặn các binary build của cả Linux lẫn Windows.

### Bước 2 — Định dạng & Phân tích tĩnh
1. Chạy `gofmt -l .` — danh sách phải rỗng (nếu có file chưa format thì chạy `gofmt -w`).
2. Chạy `go vet ./...` — bắt buộc exit code `0`.

### Bước 3 — Chạy Cổng AST Tất Định (`gatecheck`) theo vai [`ROLE.md`](ROLE.md)
```bash
go run ./.agents/skills/repo-quality-gate/scripts/gatecheck -config .repo-gates.json
```
*(Tuỳ chọn — kiểm tra cấm SKIP test trên CI hoặc local):*
```bash
go test -json -count=1 ./... > test-events.json
go run ./.agents/skills/repo-quality-gate/scripts/gatecheck -skip-json test-events.json
```

### Bước 4 — Vòng Sửa Lỗi (Cấm nới lỏng cấu hình để qua cổng)
Nếu Bước 3 báo lỗi, sửa đúng nguyên nhân gốc rồi chạy lại Bước 3 tới khi `PASS`:
- **Vượt trần dòng (`max_prod_lines`):** Tách file theo Single Responsibility Principle (SRP), không gộp dòng xấu mã để lách.
- **Comment slop:** Xóa comment giải thích/lịch sử; diễn đạt ràng buộc bằng tên kiểu, tên hàm hoặc unit test.
- **Vi phạm Pure Domain / DIP:** Rút interface do consumer định nghĩa và inject dependency từ `cmd/`.
- **Vi phạm Dev/Prod Parity:** Chuyển đọc ENV về `cmd/`, truyền config struct vào domain.
- **Rò tên hãng:** Chỉ biết giao thức trong code; URL/model/key đặt trong `.env`.

### Bước 5 — Bất Biến Riêng, Runtime Proof & Core Codeowners
1. Chạy `go test -count=1 ./internal/gates/...` (4 cổng bất biến kiến trúc, slop, identity, vendor).
2. Chạy `go test -count=1 ./<modified-packages>/...` (hoặc `go test -race -count=1 ./...` trước release).
3. **Runtime Proof (Tests alone are not sufficient):** Với thay đổi ảnh hưởng hành vi API/CLI/UI, đính kèm bằng chứng chạy thực tế (output/trace/response hoặc screenshot trước-sau) cùng kết quả test.
4. **Core Codeowners:** Nếu diff chạm `core/policy/`, `core/contracts/`, `core/auth/`, `platform/httpsec/`, `platform/keyvault/`, `platform/pgstore/`, `db/migrations/`, `.repo-gates.json` hoặc `internal/gates/`, đánh dấu rõ để người dùng duyệt tay trước khi merge.
5. Chỉ kết luận sẵn sàng commit khi **cả 5 bước đều xanh**.

## 3. Mang Sang Dự Án Go Khác (Tái Sử Dụng Trong 2 Phút)

1. Copy nguyên thư mục `.agents/skills/repo-quality-gate/` sang dự án mới.
2. Tạo tệp `.repo-gates.json` ở thư mục gốc dự án mới với các trường:
   - `roots`: các thư mục mã nguồn cần quét.
   - `max_prod_lines`: trần dòng cho file `.go` production (khuyến nghị `350`).
   - `no_comment_slop`: `true` để chỉ cho phép `//go:`.
   - `pure_domain_prefixes` & `forbidden_domain_imports`: khóa ranh giới DIP.
   - `no_env_prefixes` & `no_mode_branch_prefixes`: khóa Dev/Prod Parity.
   - `vendor_sha256` & `vendor_scan_exts`: danh sách băm SHA-256 tên hãng cần chặn.
3. Gắn lệnh ở Bước 3 vào Git pre-commit hook hoặc CI workflow của dự án mới.
