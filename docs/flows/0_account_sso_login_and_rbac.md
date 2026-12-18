# LUỒNG 0: KHỞI TẠO TÀI KHOẢN, ĐĂNG NHẬP SSO & PHÂN QUYỀN

> **Mục tiêu:** Xác định ai được vào hệ thống, thuộc công ty/đơn vị nào, được làm chức năng nào và được xem phạm vi dữ liệu nào.

---

## 1. Kiến trúc 2 lớp độc lập (Là gì?)

Hệ thống tách bạch hoàn toàn **Xác thực danh tính** và **Phân quyền**:

- **Cổng SSO (Xác thực):** Giữ tài khoản/mật khẩu và xác nhận đúng danh tính người dùng. Khi chạy thử/demo dùng cổng SSO nội bộ (mock); khi chạy thật nối sang SSO doanh nghiệp (Microsoft, Google Workspace, Okta, Keycloak...).
- **EAIS (Phân quyền & Kiểm soát):** Không lưu mật khẩu và không cho tự đăng ký. Chỉ nhận mã định danh từ SSO rồi tự tra cơ sở dữ liệu nội bộ để quyết định cho vào hay chặn và cấp quyền tương ứng.

---

## 2. Luồng Khởi tạo tài khoản & Cấp quyền (Làm gì? Như thế nào?)

1. **Khởi tạo ban đầu (1 lần lúc dựng hệ thống):**
   - Chạy khởi tạo để tạo sẵn **1 tài khoản Admin đầu tiên** trên cả Cổng SSO và bảng thành viên của EAIS.
2. **Tạo sơ đồ tổ chức (nếu dùng phân cấp):**
   - Admin vào **Quyền & Ủy quyền → Cây tổ chức & Chia sẻ** để khai báo các đơn vị theo đường dẫn phân cấp (ví dụ `/cong-ty/kinh-doanh/ha-noi/`) và mức cấp trên được xem dữ liệu cấp dưới (`NONE / READ / EDIT / FULL`).
3. **Cấp quyền cho nhân viên mới:**
   - **Bên SSO:** Cấp tài khoản đăng nhập gắn với 1 mã định danh duy nhất.
   - **Bên EAIS:** Admin vào **Thành viên & Phiên → Thêm thành viên**, nhập mã định danh, chọn **Vai trò** (theo chính sách thật của công ty), chọn **Đơn vị tổ chức**, chọn **Phạm vi dữ liệu**, chọn trạng thái **Hoạt động** và lưu.
4. **Chia sẻ ngoại lệ (tùy chọn):**
   - Khi cần cấp quyền riêng 1 tài liệu/báo cáo cho 1 nhân viên ngoài phạm vi, Admin tạo **Chia sẻ tay** (có thể đặt ngày hết hạn).

---

## 3. Luồng Đăng nhập SSO (Diễn ra như thế nào?)

1. Người dùng mở EAIS → bấm **Đăng nhập bằng tài khoản công ty (SSO)**.
2. Trình duyệt chuyển sang Cổng SSO để nhập tài khoản/mật khẩu (EAIS không chạm vào mật khẩu).
3. Đăng nhập đúng → Cổng SSO cấp **mã tạm dùng 1 lần** (hết hạn sau 60 giây) rồi chuyển trình duyệt quay lại EAIS.
4. Frontend EAIS gửi ngầm mã tạm + mã bảo vệ phiên lên Cổng SSO để đổi lấy **Token xác thực (JWT)**.
5. **Thông tin EAIS nhận từ Token:** chỉ gồm mã định danh nhân viên, địa chỉ cổng SSO phát hành, thời điểm cấp/hết hạn, chữ ký số và gợi ý công ty (nếu có).
6. **5 việc EAIS tự xử lý ngay sau khi nhận Token:**
   1. **Xác minh Token:** kiểm tra chữ ký số, đúng cổng SSO, còn hạn sử dụng. Sai → chặn `401`.
   2. **Tra sổ thành viên nội bộ:** kiểm tra mã định danh có tồn tại, đang **Hoạt động**, công ty đang mở, và không bị **Thu hồi phiên**. Trượt → chặn `401` và hiện thông báo rõ lý do trên màn hình.
   3. **Nạp hồ sơ quyền thật từ DB:** lấy Công ty, Khu vực làm việc, Vai trò, Đơn vị tổ chức, Phạm vi dữ liệu.
   4. **Đồng bộ giao diện:** trả danh sách quyền chức năng về Frontend để tự động ẩn/hiện đúng Menu, khóa đường dẫn trang và khóa nút bấm.
   5. **Áp dụng cho mọi thao tác về sau:** khóa cách ly dữ liệu theo công ty ngay ở tầng cơ sở dữ liệu và ghi mã nhân viên vào Nhật ký kiểm toán.

---

## 4. Cơ chế Phân quyền (Tách 2 trục độc lập)

- **Trục 1 — Quyền chức năng:** Vai trò nào chỉ mở đúng chức năng đó (hỏi đáp, duyệt 4 mắt, xuất báo cáo kiểm toán, quản lý thành viên, cấu hình...). Chặn đồng bộ ở cả giao diện lẫn API.
- **Trục 2 — Phạm vi dữ liệu (5 lớp cộng dồn, lấy mức cao nhất):**
  1. **Quản trị toàn phạm vi** (người thật) → toàn quyền trong công ty.
  2. **Cổng chức năng** → thiếu quyền chức năng là chặn cứng ngay, bỏ qua các lớp dưới.
  3. **Chủ sở hữu** → toàn quyền trên dữ liệu của mình.
  4. **Cây phân cấp tổ chức** → cấp trên xem được dữ liệu cấp dưới theo mức đã cấu hình.
  5. **Chia sẻ tay** → cộng thêm quyền trên từng tài nguyên cụ thể (tự hết hiệu lực khi quá hạn).
- **Kiểm soát vận hành:**
  - **Giải thích nguồn gốc quyền (Access Explain):** cho biết rõ lý do được phép hay bị chặn.
  - **Khóa tức thì:** đổi sang **Tạm khóa** hoặc **Thu hồi phiên** có hiệu lực ngay lập tức.
  - **Giới hạn AI Agent:** tài khoản ủy quyền tự động bị chặn ở các thao tác quản trị nhạy cảm (tạo công ty, sửa/xóa thành viên, quản lý khóa).
