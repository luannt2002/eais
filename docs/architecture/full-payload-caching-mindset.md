# Full-Text Prompt Cache Mindset & Engineering Playbook (Zero-RAG)

> Tài liệu quy chuẩn kiến trúc tri thức cho **EAIS**. Mọi Bot tài liệu chạy 100% **Full-Text Prompt Cache (CAG)** — không cắt chunk, không Vector DB, không Embedding, không Reranker, không CRAG.

---

## 1. Quy chuẩn dung lượng & Ngưỡng Short-Tier

- **Quy tắc ước lượng chuẩn**: `~4 KB văn bản thuần UTF-8 ≈ 1.000 tokens` (`pipeline.EstimatePlainTextTokens`).
- **Ngưỡng cảnh báo mềm (`DirectCorpusWarnBytes`)**: `600 KB` (~150K tokens) — hiển thị cảnh báo vàng trên UI để dọn tài liệu cũ/trùng.
- **Ngưỡng trần cứng (`DirectCorpusMaxBytes`)**: `800 KB` (~200K tokens) — khóa chặt request trong **Short-Tier (≤ 272K tokens)**, chừa ~72K tokens cho system prompt + lịch sử hội thoại + output, tránh nhân 2x giá và chạm trần TPM.
- *Lưu ý*: Dung lượng tính trên **chữ thuần UTF-8 sau khi bóc tách**, không tính dung lượng file nén `.docx` hay ảnh trong `.pdf`.

---

## 2. Cấu trúc Payload để đạt KV-Cache Hit 85–95%

1. **Khối Tĩnh (`system` message — Bất biến 100%)**:
   - Thứ tự cố định: `[System Prompt của Bot]` + `[coreDirectCAG]` + `[Toàn bộ <bang_chung> đã sort theo doc ID và chuẩn hóa \r\n → \n]`.
   - **Cấm tuyệt đối** đưa timestamp, UUID request, tên user hay lịch sử hội thoại vào `system`.
   - Khi gọi qua OpenRouter với Gemini/Claude, `intelligence/models/chat.go` & `stream.go` tự động gắn `cache_control: {"type": "ephemeral"}` lên block `system` tĩnh.
2. **Khối Động (`user` message — Thay đổi theo từng lượt)**:
   - Chỉ chứa `<lich_su_hoi_thoai>` (Asymmetric Room Context) + `<cau_hoi>`.
3. **Cách ly RBAC tuyệt đối trước khi đóng gói**:
   - Key cache RAM gắn theo `(tenant_id, workspace_id, agent_id, acl_key, data_version)` — không bao giờ gộp tài liệu khác quyền vào chung 1 payload.

---

## 3. Quy chuẩn Dữ liệu nạp vào (Data Hygiene — Chống Context Rot)

1. **Single Source of Truth**: 100% danh sách gói, sản phẩm, bảng giá, quy định phải nằm trong Database (`eais_documents` → `<bang_chung>`). **Cấm hardcode** vào System Prompt.
2. **Markdown phân cấp rõ**: Dùng `# Nhóm lớn`, `## Dòng/Gói`, bảng Markdown chuẩn có đủ tiêu đề cột, không gộp ô, giữ nguyên đơn vị (`VNĐ`, `buổi`, `tháng`, `kg`, `tấn`).
3. **1 sự thật = 1 bản duy nhất**: Khi tải lên `Bảng giá 2026`, xóa ngay `Bảng giá 2025` (EAIS tự cảnh báo `near_duplicate_of` trên UI và `audit_fulltext_corpus.sh`).

---

## 4. Quy chuẩn System Prompt (4 khối hành vi, 700–1.400 ký tự)

1. **Vai trò & Giọng điệu**: Xưng hô, kênh chat, tối đa 1 câu hỏi/lượt.
2. **Luật Chào hỏi & Tổng quan**: Khi khách nhắn `"hi"`, `"xin chào"`, `"alo"`, `"tư vấn giúp mình"` → `action: "clarify"`, chào thân thiện **đồng thời tự đọc `<bang_chung>` để tóm tắt gọn các nhóm dịch vụ/sản phẩm chính** + 3–4 `quick_replies`.
3. **Luật Nghiệp vụ & Chuyển người**: Khi nào báo giá, khi nào `handoff` (đặt lịch, SĐT/Zalo, đơn sỉ, ngoài phạm vi).
4. **Kỷ luật số liệu S9**: Trích nguyên văn số liệu/giá/đơn vị từ `<bang_chung>`, không tự cộng trừ; thông tin không có trong `<bang_chung>` → `action: "refuse"`.

---

## 5. Quy trình Kiểm định 3 bước (Audit & Test)

1. **Bước 1 (`$0 LLM`)**: `./scripts/dev/audit_fulltext_corpus.sh` → kiểm tra dung lượng ≤ 800 KB và 0 file trùng lặp.
2. **Bước 2 (KV-Cache Hit %)**: Chat 3 lượt liên tiếp trên cùng 1 Bot → chạy `./scripts/dev/usage_report.sh` → kiểm tra `cache_read` & `cache_pct` tăng rõ ở Turn 2+.
3. **Bước 3 (QA Feedback & Latency)**: Chấm `Pass/Fail` + comment từng câu tại **Bot Studio → Bước 4 (Test Chat)** và soi waterfall bằng `./scripts/dev/audit_trace_perf.sh`.
