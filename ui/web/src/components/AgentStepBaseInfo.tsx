import { ArrowRight, Save } from 'lucide-react'
import type { AgentRow, AgentType } from '../api/types'
import { Button } from './ui/Button'

const INPUT_CLS =
  'w-full rounded-control border border-line bg-surface-muted px-3 py-1.5 text-xs text-ink focus:border-ink focus:bg-surface focus:outline-none'

const AGENT_TYPES: { value: AgentType; label: string; hint: string }[] = [
  { value: 'rag_chatbot', label: 'Hỏi đáp tài liệu (RAG)', hint: 'Upload file / gắn URL → chạy luồng RAG S0→S10 + đối chiếu số liệu S9.' },
  { value: 'db_analyst', label: 'Phân tích dữ liệu DB', hint: 'Kết nối Database thật (chỉ đọc) → NL2SQL an toàn AST whitelist + Duyệt 4 mắt.' },
]

interface AgentStepBaseInfoProps {
  selectedAgent: AgentRow | null
  canManage: boolean
  isPending: boolean
  newName: string
  newType: AgentType | ''
  newDesc: string
  newPrompt: string
  onNewName: (v: string) => void
  onNewType: (v: AgentType | '') => void
  onNewDesc: (v: string) => void
  onNewPrompt: (v: string) => void
  onCreate: () => void
  editName: string
  editDesc: string
  editPrompt: string
  onEditName: (v: string) => void
  onEditDesc: (v: string) => void
  onEditPrompt: (v: string) => void
  onSaveEdit: () => void
  onNextStep: () => void
}

export function AgentStepBaseInfo(p: AgentStepBaseInfoProps) {
  if (!p.selectedAgent) {
    return (
      <div className="space-y-3 rounded-card border border-line bg-surface p-4">
        <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
          <label className="space-y-1 text-xs text-ink-muted">
            <span>Tên Bot *</span>
            <input
              className={INPUT_CLS}
              value={p.newName}
              onChange={(e) => p.onNewName(e.target.value)}
              placeholder="vd: Trợ lý báo cáo bán hàng"
            />
          </label>
          <label className="space-y-1 text-xs text-ink-muted">
            <span>Loại Bot *</span>
            <select className={INPUT_CLS} value={p.newType} onChange={(e) => p.onNewType(e.target.value as AgentType | '')}>
              <option value="">-- Chọn loại Bot --</option>
              {AGENT_TYPES.map((t) => (
                <option key={t.value} value={t.value}>
                  {t.label}
                </option>
              ))}
            </select>
          </label>
        </div>
        <p className="text-[11px] text-ink-subtle">
          Record ID của Bot sẽ được hệ thống tự động sinh chuẩn UUIDv7 khi khởi tạo.
        </p>
        {p.newType && <p className="text-xs text-ink-subtle">{AGENT_TYPES.find((t) => t.value === p.newType)?.hint}</p>}
        <label className="block space-y-1 text-xs text-ink-muted">
          <span>Mô tả ngắn (tùy chọn)</span>
          <input className={INPUT_CLS} value={p.newDesc} onChange={(e) => p.onNewDesc(e.target.value)} placeholder="Mục đích sử dụng của Bot" />
        </label>
        <label className="block space-y-1.5 text-xs text-ink-muted">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="font-medium text-ink">System Prompt (tùy chọn — có thể sửa sau)</span>
            <span className="font-mono text-[11px] text-ink-subtle">
              {p.newPrompt.length.toLocaleString('vi-VN')} / 1.500 ký tự
            </span>
          </div>
          <textarea
            rows={10}
            value={p.newPrompt}
            onChange={(e) => p.onNewPrompt(e.target.value)}
            placeholder="Vai trò, giọng điệu, quy tắc trả lời..."
            className={`${INPUT_CLS} min-h-[220px] resize-y font-mono text-[13px] leading-relaxed p-3`}
          />
        </label>
        <div className="flex justify-end">
          <Button variant="brand" disabled={p.isPending || !p.newName.trim() || !p.newType} onClick={p.onCreate}>
            {p.isPending ? 'Đang khởi tạo...' : 'Tạo bản nháp & Tiếp tục Bước 2'}
            <ArrowRight className="w-3.5 h-3.5" />
          </Button>
        </div>
      </div>
    )
  }

  return (
    <div className="space-y-3 rounded-card border border-line bg-surface p-4">
      <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
        <label className="space-y-1 text-xs text-ink-muted">
          <span>Tên Bot</span>
          <input className={INPUT_CLS} value={p.editName} onChange={(e) => p.onEditName(e.target.value)} disabled={!p.canManage} />
        </label>
        <label className="space-y-1 text-xs text-ink-muted">
          <span>Mô tả</span>
          <input className={INPUT_CLS} value={p.editDesc} onChange={(e) => p.onEditDesc(e.target.value)} disabled={!p.canManage} />
        </label>
      </div>
      <label className="block space-y-1.5 text-xs text-ink-muted">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <span className="font-medium text-ink">System Prompt (Progressive Disclosure Layer 1)</span>
          <span
            className={`font-mono text-[11px] ${
              p.editPrompt.length > 1500 ? 'text-warn font-medium' : 'text-ink-subtle'
            }`}
          >
            {p.editPrompt.length.toLocaleString('vi-VN')} / 1.500 ký tự (~{Math.ceil(p.editPrompt.length / 3)} tokens)
          </span>
        </div>
        <textarea
          rows={14}
          value={p.editPrompt}
          onChange={(e) => p.onEditPrompt(e.target.value)}
          disabled={!p.canManage}
          placeholder="Vai trò, xưng hô, cổng nghiệp vụ cứng, luật S9 và ngưỡng chuyển người..."
          className={`${INPUT_CLS} min-h-[280px] sm:min-h-[340px] resize-y font-mono text-[13px] leading-relaxed p-3`}
        />
        <p className="text-[11px] text-ink-subtle">
          Kéo góc dưới bên phải để phóng to/thu nhỏ khung soạn thảo. Khuyến nghị giữ gọn &le; 1.500 ký tự để tối ưu chi phí token và tránh context rot.
        </p>
      </label>
      <div className="flex items-center justify-between pt-2">
        {p.canManage ? (
          <Button variant="primary" disabled={p.isPending} onClick={p.onSaveEdit}>
            <Save className="w-3.5 h-3.5" />
            Lưu Bước 1
          </Button>
        ) : (
          <span />
        )}
        <Button variant="secondary" onClick={p.onNextStep}>
          Tiếp tục Bước 2
          <ArrowRight className="w-3.5 h-3.5" />
        </Button>
      </div>
    </div>
  )
}
