# MỤC LỤC LUỒNG NGHIỆP VỤ EAIS (THEO TỪNG GIAI ĐOẠN AUDIT)

*(Tài liệu viết bằng ngôn ngữ đời thường cho Người dùng, CSKH & Tư vấn nghiệp vụ — mỗi giai đoạn tách thành 1 file riêng có đánh số thứ tự để tiện rà soát và cập nhật.)*

| STT | File tài liệu | Nội dung luồng | Trạng thái Audit |
|---|---|---|---|
| **0** | [0_account_sso_login_and_rbac.md](./0_account_sso_login_and_rbac.md) | Khởi tạo tài khoản, Đăng nhập SSO & Phân quyền (Enterprise RBAC) | **HOÀN TẤT (Code + UI + Test)** |
| **1** | [1_workspace_and_members.md](./1_workspace_and_members.md) | Quản lý Workspace, Thành viên & Trần quyền CRUD theo dự án | **HOÀN TẤT (Code + UI + Test)** |
| **2** | [2_agents_and_datasources.md](./2_agents_and_datasources.md) | Bot Studio 4 bước: Tạo Bot, Nguồn dữ liệu, Harness & Xuất API Key | **HOÀN TẤT (Code + UI + Test)** |
| **3** | `3_business_db_agent_and_4eyes_approval.md` *(sắp viết)* | Hỏi số liệu trực tiếp từ dữ liệu doanh nghiệp & Duyệt 4 mắt khi sửa dữ liệu | Đang chờ audit |
| **4** | `4_omnichannel_chat_and_cost_optimization.md` *(sắp viết)* | Vận hành đa kênh (Zalo/Webchat) & Tối ưu chi phí | Đang chờ audit |
| **5** | `5_observability_audit_and_compliance_export.md` *(sắp viết)* | Theo dõi vận hành, Nhật ký kiểm toán & Xuất gói tuân thủ | Đang chờ audit |

---

## Kế hoạch Kiến trúc Next-Gen (Nâng cấp lớn)
- [EAIS Next-Gen Architecture Plan](../eais_next_gen_plan.md) — Workspace & Agent CRUD · Tách bạch `System Prompt` vs `Harness` · Multi-DB Driver Registry (PostgreSQL / MySQL / MongoDB) · Semantic Metadata Adapter cho DB Generic (ABMS CRM).
