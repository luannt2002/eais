---
name: repo-quality-gate
description: Reusable pre-commit, git cleanup, and deterministic Go architecture/quality gate skill. Use before committing, during code review, or to enforce clean-architecture rules (line ceiling, zero comment slop, English naming, pure-domain DIP, dev/prod parity, vendor-agnostic code, and no-SKIP test checks) across any Go repository via .repo-gates.json.
---

# Repo Quality Gate — Progressive Disclosure Router

Tách hoàn toàn quy trình dọn Git và cổng AST Go dùng chung khỏi logic nghiệp vụ dự án. Mọi rule dự án khai báo tại `.repo-gates.json`.

## Quy trình Pre-Commit Bắt Buộc (5 Bước)
1. **Git Hygiene:** `git status -sb` & `git diff --stat` — đảm bảo không track binary (`*.exe`), dump (`*.dump`, `*.sql.gz`), hay secret (`.env`, `*.pem`, `*.key`).
2. **Format & Vet:** `gofmt -l .` phải rỗng và `go vet ./...` exit `0`.
3. **Deterministic AST Gate (`ROLE.md`):**
   `go run ./.agents/skills/repo-quality-gate/scripts/gatecheck -config .repo-gates.json`
   *(No-SKIP gate: `go test -json -count=1 ./... > test-events.json && go run ./.agents/skills/repo-quality-gate/scripts/gatecheck -skip-json test-events.json`.)*
4. **Sửa đúng nguyên nhân gốc (cấm nới lỏng config):** Tách SRP khi vượt `max_prod_lines`; xóa comment thừa; rút interface cho DIP; chuyển đọc ENV về `cmd/`; không hardcode tên hãng; **CẤM dùng mảng từ khóa `strings.Contains` để đoán ý định ngôn ngữ tự nhiên mở hoặc từ khóa ngành nghề trong Go** — thay bằng ngữ cảnh luôn sẵn sàng, quy tắc cấu trúc thuần, hoặc **Type-Safe JSON Decision Model** (VD `google/gemini-2.5-flash-lite` / `openai/gpt-4.1-nano` qua `EAIS_REWRITE_*`).
5. **Bất biến & Runtime Proof:** Chạy `go test -count=1 ./internal/gates/...` + package đã sửa; đính kèm bằng chứng chạy thật cho thay đổi API/CLI/UI; đánh dấu human approval nếu chạm **Core Codeowners** (`core/policy/`, `core/contracts/`, `core/auth/`, `pkg/httpsec/`, `pkg/keyvault/`, `internal/store/pg/`, `db/migrations/`, `.repo-gates.json`, `internal/gates/`).

## On-Demand Reference
Load `.agents/skills/repo-quality-gate/references/gatecheck-rules.md` ONLY when configuring `.repo-gates.json` for a new Go repo or debugging specific AST gate violations.
