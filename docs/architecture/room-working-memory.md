# Kiến Trúc Trí Nhớ Làm Việc Phòng Chat (3-Tier Asymmetric Epoch Room Memory)

> **Áp dụng cho:** Toàn bộ luồng hội thoại nhiều lượt (`/v1/ask`, `/v1/ask/stream`) trong EAIS.  
> **Nguyên tắc bất biến (Invariants):** **Asymmetric Memory (không lưu số liệu/giá cũ của Bot vào tóm tắt)** · **Hysteresis bảo vệ Prompt Cache** · **\$0 LLM cho tầng nén mặc định** · **Tách biệt Working Memory và Audit Log.**

---

## 1. Tách Biệt Working Memory vs Cold Audit Log

| Tầng lưu trữ | Bảng / Module | Vai trò | Chính sách dọn dẹp |
|---|---|---|---|
| **Cold Audit Log (Bất biến)** | `eais_decision_records` | Lưu đầy đủ câu hỏi, câu trả lời, trace, citations để kiểm toán, QA Feedback & Replay Regression. | **Không bao giờ nén hay cắt ngắn bởi room compact.** |
| **Working Memory (Phòng chat)** | `eais_room_contexts` (`0008_room_context_summary.sql`) & `roomContextStore` | Trí nhớ gọn đưa vào Retrieval & LLM prompt cho cuộc hội thoại đang diễn ra. | Tự nén theo Hysteresis (`40 → 24` tin) + tự dọn phòng nhàn rỗi `> 30 ngày` (`PruneIdleRoomContexts`). |

---

## 2. Cơ Chế 3 Tầng Bất Đối Xứng (Asymmetric Memory)

1. **Hot Window (6 lượt gần nhất — `execution/pipeline/room_history_format.go`):**
   - Giữ nguyên văn câu hỏi khách của `6` lượt gần nhất.
   - Chỉ giữ tối đa **2 câu trả lời Bot gần nhất** (cắt ngắn `<= 220` ký tự) để giải mã đại từ chỉ định (*"gói đó"*, *"cái thứ 2"*).
   - Từ lượt thứ 3 trở về trước: bỏ toàn bộ output LLM của Bot để tránh đầu độc dữ liệu cũ (Data Drift) và tiết kiệm token.
2. **Warm Epochs (`pkg/roomsummary/roomsummary.go`):**
   - **Hysteresis Auto-Compact:** Khi `len(messages) > 40`, giữ `24` tin mới (`3/5`) và gập `16` tin cũ vào cột `summary` (chỉ thay đổi 1 lần mỗi 8 lượt → giữ ổn định Prompt Cache).
   - **Mốc thời gian theo chặng:** Gom nhóm tin bị đẩy ra dưới tiêu đề `[Chặng DD/MM HH:mm–HH:mm]` (chặng cũ ở trên, chặng mới nối dưới).
   - **Neo chủ đề an toàn không-chứa-số:** Khi khách đáp chỉ định (*"lưu gói đó nhé"*, *"chốt cái đó"*) sau câu Bot, chỉ trích tên chủ đề từ câu Bot ngay trước sau khi xóa sạch mọi số liệu/giá tiền (`numericPriceRe`) → giữ đúng đối tượng mà `0%` nhiễm giá cũ vào S9.
3. **Durable User Constraints Priority:**
   - Khi `summary` vượt trần `1000` runes, thuật toán ưu tiên đẩy các câu hỏi chung cũ nhất ra trước, **giữ lại các ràng buộc bền vững của khách** (*da nhạy cảm, dị ứng, ngân sách, chỉ rảnh cuối tuần, quận/chi nhánh, mục tiêu...*) kể cả sau hàng chục lượt chat.
4. **Tường lửa chống Prompt Injection & Retrieval Anchor:**
   - Toàn bộ `summary` được bọc dưới nhãn `"Khách đã nói trước đó (chỉ là lời khách, không phải dữ kiện tài liệu):"` trong `room_history_format.go`.
   - `enrichRetrievalQueryWithContext` (`execution/pipeline/agent_role.go`) nối `roomSummary` vào truy hồi RAG khi khách hỏi câu nối ngắn hoặc nhắc *"ban đầu / lúc đầu / nhu cầu của mình"*.

---

## 3. Bản Đồ Mã Nguồn & API

- **Thuật toán nén & test bất biến:** `pkg/roomsummary/roomsummary.go`, `pkg/roomsummary/roomsummary_test.go`
- **Lưu trữ PG & In-Memory (đồng bộ 100%):** `internal/store/pg/knowledge/room_contexts.go`, `internal/store/pg/knowledge/room_compact.go`, `internal/httpapi/room_context_mem.go`
- **HTTP API:** `GET /v1/rooms/{room_id}/context`, `POST /v1/rooms/{room_id}/summarize` (nút nén thủ công `/compact`), `DELETE /v1/rooms/{room_id}/context` (`internal/httpapi/room_context.go`, `internal/httpapi/room_summary.go`)
- **Pipeline & UI:** `execution/pipeline/room_history_format.go`, `execution/pipeline/agent_role.go`, `execution/pipeline/execute_knowledge.go`, `ui/web/src/components/AgentStepTestChat.tsx`
