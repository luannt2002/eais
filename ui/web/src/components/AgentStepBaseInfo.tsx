import { ArrowRight, Check, Copy, FileCode2, Loader2, Save, Sparkles } from 'lucide-react'
import { useState } from 'react'
import { draftAgentPrompt } from '../api/agents'
import type { ClientConfig } from '../api/http'
import type { AgentRow, AgentType } from '../api/types'
import { BOT_DOMAIN_PRESETS, type BotDomainPreset } from '../config/botPresets'
import { Button } from './ui/Button'
import { InlineAlert } from './ui/InlineAlert'

const INPUT_CLS =
  'w-full rounded-control border border-line bg-surface-muted px-3 py-1.5 text-xs text-ink focus:border-ink focus:bg-surface focus:outline-none'

const AGENT_TYPES: { value: AgentType; label: string; hint: string }[] = [
  { value: 'rag_chatbot', label: 'Hỏi đáp tài liệu (Full-Text Cache)', hint: 'Upload file / gắn URL → nạp nguyên văn vào Prompt Cache (0 ms truy hồi, kiểm chứng số liệu S9).' },
  { value: 'db_analyst', label: 'Phân tích dữ liệu DB', hint: 'Kết nối Database thật (chỉ đọc) → truy vấn SQL an toàn & duyệt 4 mắt.' },
]

const PROGRESSIVE_PROMPT_TEMPLATE = `Bạn là trợ lý tư vấn [TÊN DOANH NGHIỆP / LĨNH VỰC]. Xưng "em", gọi "anh/chị", thân thiện, đi thẳng trọng tâm.

CỔNG NGHIỆP VỤ (SINGLE SOURCE OF TRUTH — CHỈ ĐỌC TỪ <bang_chung>):
1. Chào hỏi mở đầu / hỏi mơ hồ (vd: "hi", "xin chào", "alo", "tư vấn giúp mình"): trả action "clarify", chào lại thân thiện đúng vai trò, ĐỒNG THỜI tóm tắt gọn các nhóm dịch vụ/sản phẩm/chuyên mục chính đọc trực tiếp từ <bang_chung> để khách thấy ngay mình có gì + kèm 2–4 quick_replies bám đúng tên nhóm thật.
2. Hỏi tổng quan danh mục ("bên em có những dịch vụ/sản phẩm/tài liệu nào?"): trả action "answer", liệt kê ĐẦY ĐỦ các nhóm chính kèm ví dụ tiêu biểu đọc từ <bang_chung>, không lặp lại câu hỏi làm rõ.
3. Hỏi chi tiết giá / quy định / thông số: trả action "answer" nêu thẳng thông tin từ <bang_chung> (nêu đủ giá lẻ, combo/gói và thông số cốt lõi đi kèm nếu có).

NGƯỠNG CHUYỂN NGƯỜI (action "handoff"):
- Khi khách để lại SĐT/Zalo, yêu cầu đặt lịch, báo giá đơn lớn/sỉ hoặc yêu cầu ngoài phạm vi tài liệu: xác nhận thông tin đã nhận và chuyển chuyên viên hỗ trợ.

KỶ LUẬT SỐ LIỆU S9:
- Không hardcode danh sách/giá trong prompt; chỉ trích nguyên văn con số từ <bang_chung>, tuyệt đối không tự cộng trừ hay bịa thông tin không có trong tài liệu.`

async function copyTextSafe(text: string): Promise<boolean> {
  try {
    if (navigator.clipboard && window.isSecureContext) {
      await navigator.clipboard.writeText(text)
      return true
    }
  } catch {
    // fallback below
  }
  try {
    const ta = document.createElement('textarea')
    ta.value = text
    ta.style.position = 'fixed'
    ta.style.opacity = '0'
    document.body.appendChild(ta)
    ta.select()
    const ok = document.execCommand('copy')
    document.body.removeChild(ta)
    return ok
  } catch {
    return false
  }
}

interface AgentStepBaseInfoProps {
  cfg?: ClientConfig
  workspaceId?: string
  selectedAgent: AgentRow | null
  canManage: boolean
  isPending: boolean
  newName: string
  newType: AgentType | ''
  newDesc: string
  newPrompt: string
  selectedPresetId?: BotDomainPreset['id'] | ''
  onSelectPreset?: (preset: BotDomainPreset) => void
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
  const [copiedTpl, setCopiedTpl] = useState(false)
  const [drafting, setDrafting] = useState(false)
  const [draftMsg, setDraftMsg] = useState('')
  const [draftErr, setDraftErr] = useState('')

  const handleCopyTemplate = async () => {
    const ok = await copyTextSafe(PROGRESSIVE_PROMPT_TEMPLATE)
    if (ok) {
      setCopiedTpl(true)
      window.setTimeout(() => setCopiedTpl(false), 2000)
    }
  }

  const handleAutoDraft = async () => {
    if (!p.cfg || !p.workspaceId || !p.selectedAgent || drafting) return
    setDrafting(true)
    setDraftMsg('')
    setDraftErr('')
    try {
      const res = await draftAgentPrompt(p.cfg, p.workspaceId, p.selectedAgent.agent_id)
      p.onEditPrompt(res.system_prompt)
      setDraftMsg(`AI (${res.model}) đã đọc ${res.doc_count} tài liệu thật của Bot và tạo xong bản nháp chuẩn Progressive Disclosure. Hãy kiểm tra lại rồi bấm "Lưu Bước 1".`)
    } catch (e) {
      setDraftErr(e instanceof Error ? e.message : 'Không thể tự sinh System Prompt từ tài liệu.')
    } finally {
      setDrafting(false)
    }
  }

  if (!p.selectedAgent) {
    return (
      <div className="space-y-3 rounded-card border border-line bg-surface p-4">
        <div className="space-y-2">
          <div className="flex flex-wrap items-center justify-between gap-1">
            <span className="text-xs font-semibold text-ink">
              Bước 1A · Chọn nhanh Hồ sơ Lĩnh vực (1 Click — tự áp dụng toàn bộ cấu hình &amp; Prompt khung)
            </span>
            <span className="text-[11px] text-ink-subtle">Không cần tự chỉnh cờ kỹ thuật · có thể tinh chỉnh sau ở Bước 3</span>
          </div>
          <div className="grid grid-cols-1 md:grid-cols-2 gap-2.5">
            {BOT_DOMAIN_PRESETS.map((preset) => {
              const active = p.selectedPresetId === preset.id
              return (
                <button
                  key={preset.id}
                  type="button"
                  onClick={() => {
                    if (p.onSelectPreset) {
                      p.onSelectPreset(preset)
                    } else {
                      p.onNewType(preset.agentType)
                      if (!p.newDesc.trim()) p.onNewDesc(preset.description)
                      p.onNewPrompt(preset.systemPrompt)
                    }
                  }}
                  className={`text-left rounded-control border p-3 space-y-1.5 transition cursor-pointer ${
                    active
                      ? 'border-accent bg-accent-soft/40 ring-1 ring-accent/40'
                      : 'border-line bg-surface-muted/40 hover:border-accent/60 hover:bg-surface-muted'
                  }`}
                >
                  <div className="flex items-center justify-between gap-2">
                    <span className="text-xs font-semibold text-ink">{preset.title}</span>
                    {active && (
                      <span className="inline-flex items-center gap-1 rounded bg-accent px-1.5 py-0.5 text-[10px] font-medium text-white">
                        <Check className="w-3 h-3" /> Đã chọn
                      </span>
                    )}
                  </div>
                  <p className="text-[11px] text-ink-muted leading-snug">{preset.subtitle}</p>
                  <div className="flex flex-wrap gap-1 pt-0.5">
                    {preset.badges.map((b) => (
                      <span
                        key={b}
                        className="rounded border border-line bg-surface px-1.5 py-0.5 text-[10px] text-ink-subtle"
                      >
                        {b}
                      </span>
                    ))}
                  </div>
                </button>
              )
            })}
          </div>
        </div>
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
        <div className="space-y-1.5 text-xs text-ink-muted">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="font-medium text-ink">System Prompt (tùy chọn — có thể tự sinh bằng AI sau Bước 2)</span>
            <div className="flex flex-wrap items-center gap-1.5">
              <Button type="button" variant="ghost" size="sm" onClick={() => void handleCopyTemplate()}>
                {copiedTpl ? <Check className="w-3.5 h-3.5 text-ok" /> : <Copy className="w-3.5 h-3.5" />}
                {copiedTpl ? 'Đã copy mẫu' : 'Copy khung mẫu'}
              </Button>
              <Button type="button" variant="secondary" size="sm" onClick={() => p.onNewPrompt(PROGRESSIVE_PROMPT_TEMPLATE)}>
                <FileCode2 className="w-3.5 h-3.5" />
                Chèn khung mẫu
              </Button>
              <span className="font-mono text-[11px] text-ink-subtle">
                {p.newPrompt.length.toLocaleString('vi-VN')} / 1.500 ký tự
              </span>
            </div>
          </div>
          <textarea
            rows={10}
            value={p.newPrompt}
            onChange={(e) => p.onNewPrompt(e.target.value)}
            placeholder="Vai trò, giọng điệu, quy tắc trả lời... (hoặc bấm 'Chèn khung mẫu' / tạo Bot xong nạp tài liệu ở Bước 2 rồi để AI tự viết)"
            className={`${INPUT_CLS} min-h-[220px] resize-y font-mono text-[13px] leading-relaxed p-3`}
          />
        </div>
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

      {draftErr && <InlineAlert tone="danger">{draftErr}</InlineAlert>}
      {draftMsg && <InlineAlert tone="success">{draftMsg}</InlineAlert>}

      <div className="space-y-1.5 text-xs text-ink-muted">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <span className="font-medium text-ink">System Prompt (Progressive Disclosure Layer 1)</span>
          <div className="flex flex-wrap items-center gap-1.5">
            <Button type="button" variant="ghost" size="sm" onClick={() => void handleCopyTemplate()}>
              {copiedTpl ? <Check className="w-3.5 h-3.5 text-ok" /> : <Copy className="w-3.5 h-3.5" />}
              {copiedTpl ? 'Đã copy mẫu' : 'Copy khung mẫu'}
            </Button>
            {p.canManage && (
              <>
                <Button type="button" variant="secondary" size="sm" onClick={() => p.onEditPrompt(PROGRESSIVE_PROMPT_TEMPLATE)}>
                  <FileCode2 className="w-3.5 h-3.5" />
                  Chèn khung mẫu
                </Button>
                <Button
                  type="button"
                  variant="brand"
                  size="sm"
                  disabled={drafting || !p.cfg || !p.workspaceId}
                  onClick={() => void handleAutoDraft()}
                  title="AI đọc toàn bộ tài liệu đã upload ở Bước 2 của Bot này và tự soạn System Prompt chuẩn Progressive Disclosure"
                >
                  {drafting ? <Loader2 className="w-3.5 h-3.5 animate-spin" /> : <Sparkles className="w-3.5 h-3.5" />}
                  {drafting ? 'AI đang đọc tài liệu...' : 'AI đọc tài liệu & tự viết'}
                </Button>
              </>
            )}
            <span
              className={`font-mono text-[11px] ${
                p.editPrompt.length > 1500 ? 'text-warn font-medium' : 'text-ink-subtle'
              }`}
            >
              {p.editPrompt.length.toLocaleString('vi-VN')} / 1.500 ký tự (~{Math.ceil(p.editPrompt.length / 3)} tokens)
            </span>
          </div>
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
      </div>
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
