# `evals/onboarding/` — Kho Gói Onboard & Bộ Test Case Kiểm Thử Bot Khách Hàng

## 1. Ý nghĩa của thư mục này
Thư mục `evals/onboarding/` là **nguồn chân lý duy nhất (Single Source of Truth)** trong repo cho mọi Bot khách hàng được onboard vào EAIS — tách bạch hoàn toàn khỏi scratch tạm, đồng thời giúp bất kỳ thành viên nào cũng có thể:
1. **Review & version-control bằng Git:** Toàn bộ `system_prompt.md`, `catalog_pin.txt`, tài liệu RAG chuẩn hóa (`docs/*.md`) và bộ `test_cases.json` của từng Bot.
2. **Tái nạp (Re-onboard) 1 lệnh lên bất kỳ môi trường nào** (Local, Staging, Production) theo đúng chuẩn **Progressive Disclosure** (không nhồi bảng giá/FAQ vào System Prompt).
3. **Chạy Regression Test tự động (`test_cases.json`)** trước và sau mỗi lần sửa Prompt, cập nhật bảng giá, hoặc đổi Model LLM — chấm tự động các tiêu chí sống còn:
   - `must_contain_any` / `must_contain_all`: đúng thông số, đúng giá, đúng URL ảnh, đúng câu chuyển nhân viên.
   - `must_not_contain`: cấm câu bị cấm (*"chưa có thông tin"*, *"em không biết"*, rò rỉ prompt).
   - `must_not_leak_price`: khóa cứng quy tắc **Mặc định BỎ GIÁ** khi khách chưa hỏi giá.
   - `expect_s9_pass`: xác nhận cổng hậu kiểm S9 đạt chuẩn.

---

## 2. Cấu trúc thư mục chuẩn cho mỗi Bot

```text
evals/onboarding/
├── README.md                          # Tài liệu này
├── run_bot_suite.py                   # CLI runner dùng chung cho mọi Bot (onboard + test)
└── <bot-slug>/                        # Ví dụ: sieu-thi-tien-ich/
    ├── bot.json                       # Metadata: workspace, agent_id, mode, danh sách docs
    ├── system_prompt.md               # System Prompt mỏng (<= 2,000 ký tự, chỉ chứa luật hành vi)
    ├── catalog_pin.txt                # Mục lục nén (Catalog Pin Override) chống Silent Truncation
    ├── docs/                          # Kho tài liệu RAG Layer-2 đã chuẩn hóa (có cột Nhóm sản phẩm)
    │   ├── 01_...md
    │   ├── 02_...md
    │   └── 03_...md
    └── test_cases.json                # Bộ kịch bản kiểm thử đơn lượt & đa lượt (multi-turn)
```

---

## 3. Cách sử dụng

```bash
# 1. Chỉ chạy bộ test case kiểm thử Bot đang live (không ghi đè dữ liệu)
python3 evals/onboarding/run_bot_suite.py --bot sieu-thi-tien-ich --test

# 2. Onboard / đồng bộ lại cấu hình Bot + nạp lại toàn bộ docs + chạy full test suite
python3 evals/onboarding/run_bot_suite.py --bot sieu-thi-tien-ich --onboard --test

# 3. Trỏ sang môi trường khác (Staging / Prod)
python3 evals/onboarding/run_bot_suite.py --bot sieu-thi-tien-ich --test \
  --base-url http://10.0.1.16:8080 --tenant enterprise-prod
```

---

## 4. Danh sách Bot đã onboard trong kho
- **[sieu-thi-tien-ich](./sieu-thi-tien-ich/)** — Bot **Linh Chi (Tư vấn 32 mẫu cân điện tử — Siêu Thị Tiện Ích)** · 3 tài liệu RAG (`58` chunks) · `15` test cases (tư vấn đa lượt, cổng khóa giá, handoff `LIÊN HỆ TƯ VẤN`, xung đột `OKS-HA 10T`, VAT, kiểm định, pin, bảo hành, chốt đơn, danh mục tổng quan & chống Prompt Injection).
