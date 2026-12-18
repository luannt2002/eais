import { ArrowRight, Save } from 'lucide-react'
import type { AgentRow, AgentType } from '../api/types'
import { toSlug } from '../lib/slug'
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
  newId: string
  newName: string
  newType: AgentType | ''
  newDesc: string
  newPrompt: string
  onNewId: (v: string) => void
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
        <div className="grid grid-cols-1 md:grid-cols-3 gap-3">
          <label className="space-y-1 text-xs text-ink-muted">
            <span>Tên Bot *</span>
            <input
              className={INPUT_CLS}
              value={p.newName}
              onChange={(e) => {
                const next = e.target.value
                p.onNewName(next)
                if (!p.newId || p.newId === toSlug(p.newName)) {
                  p.onNewId(toSlug(next))
                }
              }}
              placeholder="vd: Trợ lý báo cáo bán hàng"
            />
          </label>
          <label className="space-y-1 text-xs text-ink-muted">
            <span>Mã Bot (tự sinh từ tên) *</span>
            <input className={`${INPUT_CLS} font-mono`} value={p.newId} onChange={(e) => p.onNewId(e.target.value)} placeholder="vd: tro-ly-bao-cao" />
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
        {p.newType && <p className="text-xs text-ink-subtle">{AGENT_TYPES.find((t) => t.value === p.newType)?.hint}</p>}
        <label className="block space-y-1 text-xs text-ink-muted">
          <span>Mô tả ngắn (tùy chọn)</span>
          <input className={INPUT_CLS} value={p.newDesc} onChange={(e) => p.onNewDesc(e.target.value)} placeholder="Mục đích sử dụng của Bot" />
        </label>
        <label className="block space-y-1 text-xs text-ink-muted">
          <span>System Prompt (tùy chọn — có thể để trống và sửa sau)</span>
          <textarea
            rows={4}
            value={p.newPrompt}
            onChange={(e) => p.onNewPrompt(e.target.value)}
            placeholder="Vai trò, giọng điệu, quy tắc trả lời..."
            className={`${INPUT_CLS} font-mono`}
          />
        </label>
        <div className="flex justify-end">
          <Button variant="brand" disabled={p.isPending || !p.newId.trim() || !p.newName.trim() || !p.newType} onClick={p.onCreate}>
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
      <label className="block space-y-1 text-xs text-ink-muted">
        <span>System Prompt</span>
        <textarea
          rows={5}
          value={p.editPrompt}
          onChange={(e) => p.onEditPrompt(e.target.value)}
          disabled={!p.canManage}
          className={`${INPUT_CLS} font-mono`}
        />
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
