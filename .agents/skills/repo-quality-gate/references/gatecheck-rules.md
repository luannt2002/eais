# Repo Quality Gate — AST Gate Rules & Porting Guide

## 1. Rules Enforced by `gatecheck` (`.repo-gates.json`)
- `max_prod_lines`: trần số dòng file `.go` production (khuyến nghị `350`).
- `no_comment_slop`: chặn mọi comment trừ chỉ thị biên dịch `//go:`.
- `forbidden_filename_regex` & `forbidden_test_name_regex`: cấm tên file kiểu phiên bản/đợt làm (`*_v1*`, `*_v2*`, `*_tier1*`, `*_phase*`, `*_wave*`, `*_fix*`, `*_patch*`) và tên hàm `Test*` tiếng Việt không dấu.
- `pure_domain_prefixes` + `forbidden_domain_imports`: khóa ranh giới DIP (tầng domain không import infra/driver).
- `no_env_prefixes` + `no_mode_branch_prefixes`: khóa Dev/Prod Parity (cấm `os.Getenv` và rẽ nhánh `"dev"`/`"prod"` trong domain).
- `vendor_sha256` & `vendor_scan_exts`: chặn rò rỉ tên hãng/nhà cung cấp.
- `-skip-json`: cổng cấm `SKIP` test trên luồng `go test -json`.

## 2. Porting to Another Go Repository (2 Minutes)
1. Copy `.agents/skills/repo-quality-gate/` sang dự án mới.
2. Tạo `.repo-gates.json` ở root với các trường mục 1 (`roots`, `max_prod_lines`, `no_comment_slop`, `pure_domain_prefixes`, `no_env_prefixes`, `vendor_sha256`).
3. Gắn `go run ./.agents/skills/repo-quality-gate/scripts/gatecheck -config .repo-gates.json` vào pre-commit hook hoặc CI.
