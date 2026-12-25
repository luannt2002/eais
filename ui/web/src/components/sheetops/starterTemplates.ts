import type { TenantHarness, TenantWorkbenchConfig } from '../../api/sheetops'

export interface SheetOpsStarterTemplate {
  id: string
  label: string
  description: string
  config: Partial<TenantWorkbenchConfig>
  masterVars: Record<string, string>
  harness: Partial<TenantHarness>
}

export const SHEETOPS_STARTER_TEMPLATES: SheetOpsStarterTemplate[] = [
  {
    id: 'public_admin',
    label: 'Hành chính công / Đơn vị sự nghiệp',
    description: 'Kiểm soát dự toán, quyết toán, phân bổ quỹ & nhắc lịch khóa sổ định kỳ.',
    config: {
      title: 'Bàn làm việc Tài chính & Hồ sơ',
      subtitle: 'Kiểm toán bảng tính, cân đối dự toán và xuất hồ sơ đồng bộ',
      default_export_title: 'ho_so_tai_chinh',
      rounding_step: 1000,
      weight_options: [
        { value: '1.2', label: 'Hoàn thành xuất sắc (1.2)' },
        { value: '1.0', label: 'Hoàn thành tốt (1.0)' },
        { value: '0.8', label: 'Hoàn thành (0.8)' },
      ],
    },
    masterVars: {
      org_name: 'Tên cơ quan / đơn vị',
      dept_name: 'Phòng chuyên môn',
      signer_title: 'Thủ trưởng đơn vị',
      signer_name: '',
      unit_code: '',
      bank_or_treasury: 'Kho bạc giao dịch',
    },
    harness: {
      handlers: [
        { id: 'audit-file', title: 'Kiểm toán báo cáo Excel / CSV', subtitle: 'Quét lỗi công thức, dòng tổng gõ cứng & xuất CSV lỗi', icon: 'check', mode: 'audit', source_mode: 'file' },
        { id: 'audit-link', title: 'Kiểm tra Google Sheets trực tuyến', subtitle: 'Đọc chỉ-đọc, phát hiện lỗi ngay trên liên kết chia sẻ', icon: 'globe', mode: 'audit', source_mode: 'url' },
        { id: 'balance', title: 'Cân đối khóa dòng (What-If)', subtitle: 'Khóa dòng bảo vệ, rải đều chênh lệch sai số = 0', icon: 'scale', mode: 'solve', solve_mode: 'locked_balance' },
        { id: 'alloc', title: 'Phân bổ quỹ theo trần (ROUNDDOWN)', subtitle: 'Chia theo hệ số & làm tròn xuống không vượt trần', icon: 'calculator', mode: 'solve', solve_mode: 'reverse_allocation' },
        { id: 'assist', title: 'Tóm tắt công văn & PDF', subtitle: 'OCR tiếng Việt offline, che dữ liệu nhạy cảm DLP', icon: 'doc', mode: 'assist' },
      ],
      deadlines: [
        { schedule: 'Ngày 05 hằng tháng', title: 'Tổng hợp & soát lỗi báo cáo kỳ trước' },
        { schedule: 'Cuối quý', title: 'Khóa sổ & đối chiếu số liệu quý' },
      ],
    },
  },
  {
    id: 'corporate_finance',
    label: 'Kế toán – Tài chính doanh nghiệp',
    description: 'Đối chiếu công nợ, gộp báo cáo chi nhánh, tổng hợp chi phí & khóa sổ tháng.',
    config: {
      title: 'Bàn làm việc Kế toán & Tài chính',
      subtitle: 'Gộp báo cáo, đối chiếu công nợ và kiểm soát sai số bảng tính',
      default_export_title: 'bao_cao_tai_chinh',
      rounding_step: 1000,
      weight_options: [
        { value: '1.0', label: 'Mức chuẩn (1.0)' },
        { value: '1.5', label: 'Ưu tiên cao (1.5)' },
      ],
    },
    masterVars: {
      org_name: 'Tên công ty',
      dept_name: 'Phòng Kế toán – Tài chính',
      signer_title: 'Kế toán trưởng / Giám đốc',
      signer_name: '',
      unit_code: 'Mã số thuế',
      bank_or_treasury: 'Ngân hàng giao dịch',
    },
    harness: {
      handlers: [
        { id: 'audit-file', title: 'Soát lỗi sổ chi tiết & bảng tổng hợp', subtitle: 'Bắt lỗi SUM sót dòng, số lưu dạng text & trùng mã', icon: 'check', mode: 'audit', source_mode: 'file' },
        { id: 'audit-link', title: 'Kiểm tra bảng tính Google Sheets', subtitle: 'Quét trực tuyến chế độ chỉ đọc an toàn', icon: 'globe', mode: 'audit', source_mode: 'url' },
        { id: 'balance', title: 'Cân đối ngân sách chi phí', subtitle: 'Khóa định phí, phân bổ chênh lệch vào biến phí', icon: 'scale', mode: 'solve', solve_mode: 'locked_balance' },
        { id: 'assist', title: 'Đọc hóa đơn / PDF & soạn giải trình', subtitle: 'Tự che STK/MST qua DLP trước khi hỏi AI', icon: 'doc', mode: 'assist' },
      ],
      deadlines: [
        { schedule: 'Ngày 03 hằng tháng', title: 'Thu báo cáo & chốt công nợ tháng trước' },
        { schedule: 'Ngày 20 hằng tháng', title: 'Đối chiếu kê khai thuế định kỳ' },
      ],
    },
  },
  {
    id: 'hr_cnb',
    label: 'Nhân sự – Tiền lương (C&B)',
    description: 'Kiểm tra bảng lương, phát hiện trùng CCCD/SĐT, chia quỹ thưởng theo hệ số KPI.',
    config: {
      title: 'Bàn làm việc Nhân sự & Tiền lương',
      subtitle: 'Soát bảng lương, bảo vệ PII và chia quỹ thưởng không vượt trần',
      default_export_title: 'bang_luong_thuong',
      rounding_step: 1000,
      weight_options: [
        { value: '1.3', label: 'Xếp loại A+ (1.3)' },
        { value: '1.1', label: 'Xếp loại A (1.1)' },
        { value: '1.0', label: 'Xếp loại B (1.0)' },
        { value: '0.8', label: 'Xếp loại C (0.8)' },
      ],
    },
    masterVars: {
      org_name: 'Tên doanh nghiệp / tổ chức',
      dept_name: 'Phòng Nhân sự (HR / C&B)',
      signer_title: 'Trưởng phòng Nhân sự',
      signer_name: '',
      unit_code: '',
    },
    harness: {
      handlers: [
        { id: 'audit-payroll', title: 'Kiểm toán bảng lương & PII', subtitle: 'Bắt trùng mã NV, cảnh báo lộ CCCD/SĐT/STK & lỗi công thức', icon: 'shield', mode: 'audit', source_mode: 'file' },
        { id: 'bonus-alloc', title: 'Chia quỹ thưởng KPI (ROUNDDOWN)', subtitle: 'Phân bổ theo xếp loại, tuyệt đối không vượt quỹ duyệt', icon: 'calculator', mode: 'solve', solve_mode: 'reverse_allocation' },
        { id: 'assist-hr', title: 'Tóm tắt chính sách & thông báo PDF', subtitle: 'Che dữ liệu nhân viên qua DLP khi tra cứu', icon: 'doc', mode: 'assist' },
      ],
      deadlines: [
        { schedule: 'Ngày 25 hằng tháng', title: 'Chốt chấm công & soát lỗi bảng lương' },
        { schedule: 'Ngày 28 hằng tháng', title: 'Trình duyệt quỹ lương & thưởng' },
      ],
    },
  },
  {
    id: 'pmo_ops',
    label: 'Quản lý dự án (PMO) & Vận hành',
    description: 'Gộp báo cáo tuần/tháng từ nhiều team, so sánh tiến độ & phân bổ nguồn lực.',
    config: {
      title: 'Bàn làm việc PMO & Vận hành',
      subtitle: 'Gộp báo cáo tiến độ, so sánh phiên bản và kiểm soát ngân sách dự án',
      default_export_title: 'bao_cao_du_an',
      rounding_step: 1000,
      weight_options: [
        { value: '1.0', label: 'Trọng số chuẩn (1.0)' },
        { value: '1.5', label: 'Hạng mục trọng điểm (1.5)' },
      ],
    },
    masterVars: {
      org_name: 'Tên tổ chức',
      dept_name: 'Ban Quản lý dự án (PMO)',
      signer_title: 'Giám đốc dự án',
      signer_name: '',
    },
    harness: {
      handlers: [
        { id: 'audit-ops', title: 'Soát lỗi bảng tiến độ / chi phí', subtitle: 'Phát hiện số âm, ô công thức lỗi & gõ cứng tổng', icon: 'check', mode: 'audit', source_mode: 'file' },
        { id: 'audit-url', title: 'Kiểm tra Google Sheets tiến độ', subtitle: 'Quét trực tuyến chế độ chỉ đọc', icon: 'globe', mode: 'audit', source_mode: 'url' },
        { id: 'balance-ops', title: 'Cân đối ngân sách hạng mục', subtitle: 'Khóa hạng mục cố định, điều chỉnh phần linh hoạt', icon: 'scale', mode: 'solve', solve_mode: 'locked_balance' },
        { id: 'assist-ops', title: 'Tóm tắt biên bản & tài liệu PDF', subtitle: 'Rút trích hạn nộp và đầu việc chính gửi Zalo/Email', icon: 'doc', mode: 'assist' },
      ],
      deadlines: [
        { schedule: 'Thứ 6 hằng tuần', title: 'Gộp & soát báo cáo tiến độ tuần' },
      ],
    },
  },
]
