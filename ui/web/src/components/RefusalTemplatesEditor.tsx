import { MessageSquareWarning } from 'lucide-react'
import { useState } from 'react'

export interface RefusalTemplatesMap {
  out_of_scope?: string
  no_knowledge?: string
  fallback_unverified?: string
  forbidden?: string
  clarify_missing?: string
}

const TEMPLATE_FIELDS: Array<{
  key: keyof RefusalTemplatesMap
  label: string
  stage: string
  placeholder: string
}> = [
  {
    key: 'out_of_scope',
    label: 'Ngoài phạm vi & Prompt-Injection',
    stage: 'Pre-LLM S4/S5',
    placeholder: 'VD: Dạ, em chỉ hỗ trợ tư vấn sản phẩm và chính sách của doanh nghiệp. Anh/chị cần tra cứu thông tin nào ạ?',
  },
  {
    key: 'no_knowledge',
    label: 'Chưa có dữ liệu trong kho tài liệu',
    stage: 'Pre-LLM S7 / S8',
    placeholder: 'VD: Dạ, hiện thông tin này chưa có trong bảng dữ liệu chính thức. Anh/chị để lại SĐT để chuyên viên liên hệ hỗ trợ ngay nhé!',
  },
  {
    key: 'fallback_unverified',
    label: 'S9 chặn do số liệu chưa khớp nguồn gốc',
    stage: 'Post-LLM S9',
    placeholder: 'VD: Dạ, để đảm bảo báo giá chính xác 100%, em xin chuyển yêu cầu này cho chuyên viên xác nhận trực tiếp ạ.',
  },
  {
    key: 'forbidden',
    label: 'Không đủ quyền truy cập tài liệu mật',
    stage: 'Pre-LLM S1 RBAC',
    placeholder: 'VD: Tài liệu này thuộc phạm vi hạn chế quyền truy cập. Vui lòng liên hệ quản trị viên để được cấp quyền.',
  },
  {
    key: 'clarify_missing',
    label: 'Hỏi làm rõ khi thiếu đối tượng',
    stage: 'Pre-LLM S3',
    placeholder: 'VD: Anh/chị cho biết rõ thêm {missing} để em tra cứu chính xác nhé.',
  },
]

export function RefusalTemplatesEditor({
  templates,
  onChange,
}: {
  templates: RefusalTemplatesMap
  onChange: (next: RefusalTemplatesMap) => void
}) {
  const [open, setOpen] = useState(false)
  const configuredCount = TEMPLATE_FIELDS.filter((f) => (templates[f.key] || '').trim().length > 0).length

  return (
    <div className="rounded-md border border-slate-200 bg-white p-3 space-y-2.5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-1.5">
          <MessageSquareWarning className="h-3.5 w-3.5 text-amber-600" />
          <span className="text-xs font-semibold text-slate-900">
            Mẫu câu trả lời khi bị chặn / chuyển tiếp (Multi-Bot Refusal Templates)
          </span>
          <span className="rounded bg-slate-100 px-1.5 py-0.5 text-[10px] font-medium text-slate-600">
            {configuredCount}/5 tùy chỉnh
          </span>
        </div>
        <button
          type="button"
          onClick={() => setOpen((v) => !v)}
          className="text-[11px] font-medium text-indigo-700 hover:underline cursor-pointer"
        >
          {open ? 'Thu gọn' : 'Tùy chỉnh 5 câu mẫu'}
        </button>
      </div>
      <p className="text-[11px] text-slate-500">
        Thay thế các câu chặn kỹ thuật khô cứng bằng lời nhắn mềm dẻo đúng thương hiệu của từng bot (kèm hotline/CTA chuyển chuyên viên).
      </p>

      {open && (
        <div className="space-y-2.5 pt-1">
          {TEMPLATE_FIELDS.map((f) => (
            <label key={f.key} className="block space-y-1">
              <div className="flex items-center justify-between text-[11px]">
                <span className="font-medium text-slate-800">{f.label}</span>
                <span className="font-mono text-[10px] text-slate-500">{f.stage}</span>
              </div>
              <input
                type="text"
                value={templates[f.key] ?? ''}
                onChange={(e) => onChange({ ...templates, [f.key]: e.target.value })}
                placeholder={f.placeholder}
                className="w-full rounded border border-slate-200 bg-slate-50 px-2.5 py-1.5 text-xs text-slate-900 focus:border-slate-900 focus:bg-white focus:outline-none"
              />
            </label>
          ))}
        </div>
      )}
    </div>
  )
}
