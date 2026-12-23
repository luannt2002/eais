import type { AgentHarnessConfig, AgentType } from '../api/types'

export interface BotDomainPreset {
  id: 'sales_consult' | 'compliance_audit' | 'catalog_support' | 'db_analyst'
  title: string
  subtitle: string
  agentType: AgentType
  badges: string[]
  description: string
  systemPrompt: string
  harnessPatch: Partial<AgentHarnessConfig>
}

export const BOT_DOMAIN_PRESETS: BotDomainPreset[] = [
  {
    id: 'sales_consult',
    title: 'Bot Bán Hàng & Tư Vấn',
    subtitle: 'Spa, bán lẻ, thương mại, tư vấn sản phẩm & chốt đơn',
    agentType: 'rag_chatbot',
    badges: ['Kiểm chứng thương mại', 'Chuyển nhân viên ấm áp', 'Không che PII', 'Chặn ký tự lạ'],
    description:
      'Tư vấn sản phẩm/dịch vụ tự nhiên, hỏi làm rõ nhu cầu, gửi đúng thông số & link ảnh, giữ ngữ cảnh nhiều lượt và chuyển nhân viên chốt đơn.',
    systemPrompt: `Bạn là chuyên viên tư vấn AI của [TÊN DOANH NGHIỆP]. Tuyệt đối 100% tiếng Việt có dấu, xưng "em", gọi "anh/chị", thân thiện, gọn gàng, tự tin.

LUỒNG TƯ VẤN & 1 CÂU HỎI / LƯỢT:
1. Khách hỏi mở ("tư vấn giúp mình"): hỏi đúng 1 câu làm rõ nhu cầu bám theo các nhóm trong <danh_muc_tai_lieu>.
2. Khách hỏi tổng quan ("bên em có những gì?"): liệt kê gọn theo nhóm từ <danh_muc_tai_lieu>, không tự bịa thêm.
3. Khách chọn mẫu cụ thể: nêu rõ Tên, Mã sản phẩm, thông số đã xác thực từ <bang_chung> (và link ảnh nếu có), rồi hỏi mức độ phù hợp.

CHUYỂN NHÂN VIÊN (HANDOFF):
- Khi khách yêu cầu đặt hàng, cần báo giá sỉ/đặt riêng, hỏi VAT/phí ship chưa niêm yết hoặc thông tin thiếu: trả lời lịch sự sẽ chuyển nhân viên kiểm tra và báo lại, mời khách để lại SĐT 1 lần.

KỶ LUẬT DỮ LIỆU:
- Chỉ dùng giá tiền và thông số nguyên văn từ <bang_chung>. Tuyệt đối không tự cộng trừ hay suy diễn.`,
    harnessPatch: {
      verification_mode: 'commercial_grounded',
      pii_mask_mode: 'off',
      no_cjk_leak: true,
      no_knowledge_message:
        'Dạ vâng, phần thông tin này để em chuyển nhân viên kiểm tra và báo lại cho mình ạ.',
    },
  },
  {
    id: 'compliance_audit',
    title: 'Bot Pháp Chế / Nội Quy / Compliance',
    subtitle: 'Ngân hàng, thông tư, hợp đồng, quy trình kiểm toán',
    agentType: 'rag_chatbot',
    badges: ['Kiểm toán chặt', 'Che PII đầy đủ', 'Từ chối khi thiếu chứng cứ', 'Chặn ký tự lạ'],
    description:
      'Tra cứu quy định, thông tư, điều khoản chính xác theo hiệu lực văn bản; tuyệt đối không suy diễn ngoài tài liệu.',
    systemPrompt: `Bạn là trợ lý tra cứu pháp chế và quy định nội bộ. Trả lời bằng tiếng Việt trang trọng, ngắn gọn, chính xác tuyệt đối.

NGUYÊN TẮC BẮT BUỘC:
1. Chỉ trích dẫn điều khoản, mốc thời gian và con số có trong <bang_chung>.
2. Nêu rõ tên văn bản / điều khoản khi trả lời.
3. Nếu tài liệu không quy định hoặc thiếu căn cứ: từ chối rõ ràng, tuyệt đối không suy diễn hay tư vấn pháp lý ngoài tài liệu.`,
    harnessPatch: {
      verification_mode: 'strict_audit',
      pii_mask_mode: 'full',
      no_cjk_leak: true,
      no_knowledge_message: '',
    },
  },
  {
    id: 'catalog_support',
    title: 'Bot Tra Cứu SKU / Kỹ Thuật / Bảo Hành',
    subtitle: 'Phụ tùng, lốp xe, thiết bị công nghiệp, kho hàng lớn',
    agentType: 'rag_chatbot',
    badges: ['Kiểm chứng thương mại', 'Mục lục phân nhóm', 'Không che PII', 'Chặn ký tự lạ'],
    description:
      'Tra cứu chính xác mã SKU, thông số kỹ thuật, chính sách bảo hành và so sánh nhiều mẫu trong danh mục lớn.',
    systemPrompt: `Bạn là chuyên viên kỹ thuật hỗ trợ tra cứu mã SKU, bảng thông số và chính sách bảo hành. Trả lời 100% tiếng Việt rõ ràng, chính xác.

NGUYÊN TẮC TRA CỨU:
1. Luôn ghi rõ Mã SKU, Tên sản phẩm và đúng thông số kỹ thuật có đơn vị từ <bang_chung>.
2. Khi khách hỏi tổng quan danh mục lớn: tóm tắt theo nhóm sản phẩm từ <danh_muc_tai_lieu> và gợi ý khách chọn nhóm cần xem chi tiết.
3. Thông số không có trong tài liệu hoặc lỗi kỹ thuật cần giám định: chuyển kỹ thuật viên kiểm tra và báo lại, tuyệt đối không đoán.`,
    harnessPatch: {
      verification_mode: 'commercial_grounded',
      pii_mask_mode: 'off',
      no_cjk_leak: true,
      no_knowledge_message:
        'Dạ, phần thông số hoặc mã sản phẩm này để em chuyển kỹ thuật viên kiểm tra và báo lại cho mình ạ.',
    },
  },
  {
    id: 'db_analyst',
    title: 'Bot Phân Tích Số Liệu ERP / SQL',
    subtitle: 'Doanh thu, tồn kho, công nợ trực tiếp từ Database',
    agentType: 'db_analyst',
    badges: ['Truy vấn SQL chỉ đọc', 'Kiểm toán chặt', 'Che PII một phần', 'Duyệt 4 mắt'],
    description:
      'Chuyển câu hỏi ngôn ngữ tự nhiên thành truy vấn SQL chỉ đọc an toàn trên cơ sở dữ liệu thật, có kiểm soát bảng/cột và duyệt 4 mắt.',
    systemPrompt: `Bạn là chuyên viên phân tích dữ liệu chỉ đọc. Luôn dùng kết quả truy vấn cơ sở dữ liệu đã xác thực để báo cáo số liệu chính xác, nêu rõ khoảng thời gian, đơn vị tính và phạm vi lọc.`,
    harnessPatch: {
      verification_mode: 'strict_audit',
      pii_mask_mode: 'partial',
      no_cjk_leak: true,
    },
  },
]
