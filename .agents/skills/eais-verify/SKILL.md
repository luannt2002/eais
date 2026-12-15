---
name: eais-verify
description: >-
  Runtime verification, Stop-the-Line bugfix (Triage -> Repro -> Minimal Provable Fix),
  Show-Me-Your-Work decision/evidence logging, and Materialized Feature Map skill for EAIS.
  Use before declaring any bug fixed, feature working, or core PR ready for review.
---

# EAIS Verify — Runtime Proof, Stop-the-Line & Show-Me-Your-Work

> *"Tests alone are not sufficient verification. It's verified only when it has actually run the code and verified that it works."* — Lauren Tan (`@poteto`)

Skill này bổ sung **tầng kiểm chứng thực thi (Runtime Proof)** và **quy trình Stop-the-Line** ngay sau cổng tĩnh của `repo-quality-gate`.

---

## 1. Khi Nào Bắt Buộc Dùng Skill Này
- Sửa bất kỳ lỗi (bug) nào trong Backend Go, `cmd/chatbridge`, hoặc Frontend `ui/web/`.
- Thêm/sửa hành vi API, pipeline S0–S10, policy, lệnh `execution/`, hoặc giao diện người dùng.
- Chạy tác vụ dài nhiều bước cần nhật ký quyết định & bằng chứng (`/show-me-your-work`).
- Chuẩn bị báo cáo hoàn thành trước khi mời người dùng review/merge.

---

## 2. Quy Trình 4 Chặng (Áp Dụng Theo Vai [`ROLE.md`](ROLE.md))

### Chặng 0 — Grounding & "In Your Own Words" (`deepcoding`)
1. Tra cứu [Feature Map](references/feature-map.md) trước để nhảy thẳng tới đúng package & lệnh verify (tránh `grep` lan man hút code rác vào context).
2. Với bug hoặc yêu cầu mơ hồ, diễn đạt lại trong **3–5 dòng tiếng Việt rõ ràng**:
   - Mục tiêu nghiệp vụ cuối (**Goal**, tách khỏi bước thao tác cũ).
   - Triệu chứng / nguyên nhân nghi ngờ và phạm vi ảnh hưởng.
3. Chốt hướng sửa bằng **Code-First Sketch** (interface / struct / call-site signature thật) — không viết tài liệu kế hoạch dài trừu tượng.

### Chặng 1 — Stop-the-Line Bugfix (`Triage → Repro → Minimal Provable Fix`)
1. **Triage:** Kiểm tra xem đây là lỗi thật hay hành vi đúng theo policy/spec. Nếu đúng spec hoặc thiếu dữ kiện → **DỪNG NGAY (Stop the Line)** và báo người dùng.
2. **Repro (Bắt buộc tái hiện trước khi sửa):**
   - Viết failing table-driven test trong `<feature>_test.go` tương ứng (không tạo file `*_test.go` mới cho từng bug), hoặc chạy lệnh CLI/HTTP tái hiện lỗi.
   - Với lỗi runtime/flaky: tái hiện ổn định **2 lần** và lưu bằng chứng đỏ (test failure / HTTP response / trace / screenshot lỗi).
   - Nếu không tái hiện được → **DỪNG NGAY**, báo rõ nguyên nhân.
3. **Minimal Provable Fix:**
   - Sửa tận gốc tại đúng tầng sở hữu logic.
   - Nếu có thể, đẩy quy tắc lên **Inverse Pyramid** (type/constructor chặn compile-time hoặc rule trong `gatecheck`).

### Chặng 2 — Chạy Công Cụ Soi Diff & Core Codeowners (`verify_diff`)
Chạy công cụ kiểm tra diff thân thiện với agent để biết chính xác cần chạy lệnh test nào và có chạm vùng **Core Codeowners** hay không:
```bash
go run ./.agents/skills/eais-verify/scripts/verify_diff.go check --json
```
- Nếu `requires_human_approval: true` → đánh dấu bắt buộc human review trước khi merge.
- Chạy đầy đủ các `suggested_commands` mà công cụ trả về (kèm `repo-quality-gate`).

### Chặng 3 — Runtime Verification Proof & Show-Me-Your-Work
Không bao giờ kết thúc chỉ bằng câu *"đã sửa xong"*. Trình bày đủ **Verification Artifacts**:
1. **Before → After:** Output test đỏ trước khi sửa → output test xanh sau khi sửa.
2. **Runtime Proof:**
   - *Backend/CLI:* Output thực tế khi chạy lệnh CLI, gọi endpoint HTTP, hoặc trace/audit output.
   - *Frontend (`ui/web/`):* `bun run typecheck && bun run build` + kiểm chứng luồng tương tác trực tiếp (`Loading`, `Empty`, `Error`, `Success`), console sạch, và screenshot bằng chứng cho thay đổi UI quan trọng.
3. **Decision Log (cho tác vụ dài nhiều bước):** Khởi tạo file `.tsv` append-only bằng lệnh:
   ```bash
   go run ./.agents/skills/eais-verify/scripts/verify_diff.go proof-template --dry-run
   ```
   Ghi các cột: `timestamp`, `decision`, `why`, `evidence`, `outcome`.

---

## 3. 6 Chuẩn CLI Khi Viết Tool Mới Trong `cmd/` Hoặc `tools/`
Mọi công cụ CLI mới phục vụ vận hành hoặc kiểm chứng phải đáp ứng đủ 6 chuẩn:
1. **Composable** (module sâu, đầu vào/ra rõ).
2. **`--dry-run`** trên mọi lệnh có tác dụng phụ ghi/xóa.
3. **Subcommands** để lộ dần năng lực (*gradual disclosure*).
4. **Thông báo lỗi có chỉ dẫn hành động** (nói rõ caller cần chạy gì tiếp theo).
5. **`--help`** rõ ràng, có ví dụ lệnh.
6. **`--json`** trả output máy đọc được.
