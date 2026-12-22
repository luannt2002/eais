---
name: eais-verify
description: >-
  Runtime verification, Stop-the-Line bugfix (Triage -> Repro -> Minimal Provable Fix),
  Show-Me-Your-Work decision/evidence logging, and Materialized Feature Map skill for EAIS.
  Use before declaring any bug fixed, feature working, or core PR ready for review.
---

# EAIS Verify — Progressive Disclosure Router (`ROLE.md`)

> *"Tests alone are not sufficient verification. It's verified only when it has actually run the code and verified that it works."*

## 4-Stage Verification Protocol
1. **Chặng 0 — Grounding:** Tra cứu [Feature Map](references/feature-map.md) trước để nhảy thẳng tới đúng package & lệnh verify (tránh `grep` lan man). Diễn đạt lại Goal trong 3–5 dòng và phác Code-First Sketch trước khi sửa.
2. **Chặng 1 — Stop-the-Line (`Triage → Repro → Minimal Provable Fix`):**
   - *Triage:* Xác nhận lỗi thật hay đúng spec/policy (nếu đúng spec hoặc thiếu dữ kiện → dừng ngay).
   - *Repro:* Viết failing table-driven test trong `<feature>_test.go` (không tạo file mới cho từng bug) hoặc chạy CLI/HTTP tái hiện đỏ (2 lần nếu flaky).
   - *Fix:* Sửa tận gốc và đẩy rule lên Inverse Pyramid (compile-time type hoặc `gatecheck`).
3. **Chặng 2 — Diff & Core Codeowners:**
   `go run ./.agents/skills/eais-verify/scripts/verify_diff.go check --json`
   *(Chạy toàn bộ `suggested_commands`; gắn cờ human approval nếu `requires_human_approval: true`.)*
4. **Chặng 3 — Runtime Proof & Show-Me-Your-Work:** Luôn đính kèm Before → After test output + bằng chứng chạy thực tế (HTTP/CLI/trace hoặc `bun run typecheck && bun run build` + screenshot UI).

## On-Demand References
- `.agents/skills/eais-verify/references/feature-map.md` — Materialized Feature Map & lệnh test từng module.
- `.agents/skills/eais-verify/references/cli-and-proof.md` — Mẫu Decision Log `.tsv` và 6 chuẩn CLI khi viết tool mới.
