# LUỒNG 1: QUẢN LÝ WORKSPACE & PHÂN QUYỀN THÀNH VIÊN THEO DỰ ÁN

> **Mục tiêu:** Chia không gian làm việc theo từng dự án/phòng ban bên trong 1 Công ty (Tenant), phân quyền độc lập từng thành viên kèm trần quyền CRUD để chuẩn bị cho bước tạo AI Agent.

---

## 1. Workspace là gì?
- Là không gian làm việc riêng biệt theo từng dự án/phòng ban thuộc 1 Công ty (vd: `sales-ops`, `crm`).
- **Không có Workspace mặc định (`default`):** Mọi Workspace đều phải được tạo tường minh; nếu công ty chưa có Workspace nào, hệ thống hướng dẫn tạo Workspace đầu tiên trước khi làm việc.
- Thành viên, cấu hình dữ liệu, và AI Agent của Workspace nào được khóa gọn trong Workspace đó.
- Cùng 1 nhân viên của công ty có thể tham gia nhiều Workspace với vai trò và quyền CRUD khác nhau.

---

## 2. Năm chức năng chính

1. **Xem & Chuyển đổi Workspace (`Workspace Switcher`):**
   - Người dùng chọn Workspace ngay trên thanh điều hướng bên trái hoặc bấm **Dùng ngay** trong danh sách.
   - Hệ thống tự lọc danh sách Workspace người đó được thấy ngay tại tầng cơ sở dữ liệu theo 6 lớp (không hardcode tên vai trò):
     1. Toàn phạm vi (`SCOPE_ALL`)
     2. Người tạo Workspace (`OWNER`)
     3. Thành viên được thêm vào Workspace (`WORKSPACE_MEMBER`)
     4. Cấp bậc chức vụ bằng số cao hơn (`ROLE_LEVEL_HIERARCHY`)
     5. Cấp trên theo sơ đồ phòng ban (`ORG_HIERARCHY`)
     6. Được chia sẻ tay còn hạn sử dụng (`MANUAL_SHARE`)
2. **Tạo, Sửa, Đóng băng & Xóa Workspace:**
   - Người có quyền `workspaces.manage` tạo mới, sửa thông tin, gắn đơn vị tổ chức sở hữu, chuyển trạng thái **Hoạt động (`active`) ↔ Lưu trữ (`archived`)**, hoặc xóa.
   - Khi chuyển sang **Lưu trữ (`archived`)**, Workspace bị khóa ghi (chỉ cho đọc cho đến khi mở lại).
   - Bảo vệ an toàn: mọi Workspace đều bình đẳng (có thể sửa/đóng băng/xóa khi có quyền), nhưng chặn tuyệt đối AI Agent xóa Workspace.
3. **Quản lý Thành viên & Trần quyền CRUD theo Workspace:**
   - Chọn nhân viên từ danh sách thành viên của công ty, gán **Vai trò** (theo chính sách thật của công ty) và **Trần quyền CRUD (`CREATE / READ / UPDATE / DELETE / EXPORT`)**.
   - Trần quyền CRUD này đồng thời khóa trần khi nhân viên tạo AI Agent trong Workspace đó.
4. **Chống leo thang quyền & Chống truy cập chéo (Zero Client-Trust):**
   - Không thể cấp vai trò có cấp bậc cao hơn chính mình, không thể cấp quyền CRUD vượt quá quyền mình đang có, không thể gỡ người có cấp bậc cao hơn mình, và không thể tự gỡ chính mình.
   - Mọi yêu cầu API gửi kèm Workspace không có quyền đều bị chặn ngay tại cổng (`403`).
5. **Nhật ký kiểm toán 100%:**
   - Mọi thao tác tạo/sửa/đóng băng/xóa Workspace và thêm/sửa/gỡ thành viên đều ghi đầy đủ vào Nhật ký kiểm toán.
