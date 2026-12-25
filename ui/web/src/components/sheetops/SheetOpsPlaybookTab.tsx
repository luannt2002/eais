import { CalendarClock, Compass, Layers, LayoutGrid, Plus, Save, Scale, ShieldCheck, Trash2 } from 'lucide-react'
import { useEffect, useState } from 'react'
import type { ClientConfig } from '../../api/client'
import { putSheetOpsAssetJSON, type TenantHarness, type WorkflowHandler } from '../../api/sheetops'
import { Button } from '../ui/Button'
import { InlineAlert } from '../ui/InlineAlert'
import { SectionCard } from '../ui/SectionCard'

interface SheetOpsPlaybookTabProps {
  cfg: ClientConfig
  harness?: TenantHarness
  onRefresh: () => void
}

export function SheetOpsPlaybookTab({ cfg, harness, onRefresh }: SheetOpsPlaybookTabProps) {
  const [draft, setDraft] = useState<TenantHarness>(harness ?? {})
  const [saving, setSaving] = useState(false)
  const [errMsg, setErrMsg] = useState('')
  const [okMsg, setOkMsg] = useState('')

  useEffect(() => {
    setDraft(harness ?? {})
  }, [harness])

  const roles = draft.roles ?? []
  const skills = draft.skills ?? []
  const handlers = draft.handlers ?? []
  const intents = draft.intent_routes ?? []
  const deadlines = draft.deadlines ?? []
  const legalRefs = draft.legal_refs ?? []

  function resolveHandlerPreset(h: WorkflowHandler): string {
    if (h.mode === 'assist') return 'assist'
    if (h.mode === 'solve' && h.solve_mode === 'reverse_allocation') return 'solve_alloc'
    if (h.mode === 'solve') return 'solve_balance'
    if (h.source_mode === 'url') return 'audit_url'
    return 'audit_file'
  }

  function applyHandlerPreset(h: WorkflowHandler, preset: string): WorkflowHandler {
    switch (preset) {
      case 'assist':
        return { ...h, mode: 'assist', source_mode: undefined, solve_mode: undefined }
      case 'solve_alloc':
        return { ...h, mode: 'solve', source_mode: 'file', solve_mode: 'reverse_allocation' }
      case 'solve_balance':
        return { ...h, mode: 'solve', source_mode: 'file', solve_mode: 'locked_balance' }
      case 'audit_url':
        return { ...h, mode: 'audit', source_mode: 'url', solve_mode: undefined }
      default:
        return { ...h, mode: 'audit', source_mode: 'file', solve_mode: undefined }
    }
  }

  async function handleSave() {
    setErrMsg('')
    setOkMsg('')
    setSaving(true)
    try {
      await putSheetOpsAssetJSON(cfg, 'harness', 'default', draft)
      onRefresh()
      setOkMsg('Đã lưu bộ Vai trò, Skill, Lệnh tắt và Lịch hạn thành công.')
    } catch (e) {
      setErrMsg(e instanceof Error ? e.message : 'Không thể lưu Harness Playbook')
    } finally {
      setSaving(false)
    }
  }

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3 rounded-card border border-line bg-surface px-4 py-3">
        <div className="text-xs text-ink-muted">
          Cấu hình quy trình nghiệp vụ của đơn vị (<strong>{handlers.length}</strong> thẻ đầu việc ·{' '}
          <strong>{roles.length}</strong> vai trò · <strong>{skills.length}</strong> skill ·{' '}
          <strong>{intents.length}</strong> lệnh tắt · <strong>{deadlines.length}</strong> lịch hạn ·{' '}
          <strong>{legalRefs.length}</strong> nhóm tài liệu tham chiếu).
        </div>
        <Button variant="primary" size="sm" disabled={saving} onClick={() => void handleSave()}>
          <Save className="w-3.5 h-3.5" />
          {saving ? 'Đang lưu...' : 'Lưu Playbook'}
        </Button>
      </div>

      {errMsg && <InlineAlert tone="danger">{errMsg}</InlineAlert>}
      {okMsg && <InlineAlert tone="success">{okMsg}</InlineAlert>}

      <SectionCard
        title={`Thẻ đầu việc hằng ngày trên màn hình Làm việc nhanh (${handlers.length})`}
        actions={
          <Button
            variant="secondary"
            size="sm"
            onClick={() =>
              setDraft({
                ...draft,
                handlers: [
                  ...handlers,
                  {
                    id: `task_${Date.now().toString(36)}`,
                    title: 'Đầu việc mới',
                    subtitle: 'Mô tả ngắn công việc xử lý...',
                    icon: 'check',
                    mode: 'audit',
                    source_mode: 'file',
                    signature_sheets: [],
                    signature_headers: [],
                  },
                ],
              })
            }
          >
            <Plus className="w-3.5 h-3.5" /> Thêm thẻ đầu việc
          </Button>
        }
      >
        <div className="space-y-3">
          {handlers.length === 0 ? (
            <p className="text-xs text-ink-subtle py-6 text-center">Chưa khai báo thẻ đầu việc nào.</p>
          ) : (
            handlers.map((h, idx) => (
              <div key={h.id || idx} className="p-3 rounded-control border border-line bg-surface-muted/20 space-y-2 text-xs">
                <div className="grid grid-cols-1 md:grid-cols-12 gap-2 items-center">
                  <div className="md:col-span-5 flex items-center gap-2">
                    <LayoutGrid className="w-3.5 h-3.5 text-brand shrink-0" />
                    <input
                      value={h.title}
                      onChange={(e) =>
                        setDraft({ ...draft, handlers: handlers.map((x, i) => (i === idx ? { ...x, title: e.target.value } : x)) })
                      }
                      placeholder="Tên thẻ đầu việc..."
                      className="flex-1 rounded border border-line bg-surface px-2.5 py-1.5 text-ink font-semibold"
                    />
                  </div>
                  <div className="md:col-span-4">
                    <select
                      value={resolveHandlerPreset(h)}
                      onChange={(e) =>
                        setDraft({
                          ...draft,
                          handlers: handlers.map((x, i) => (i === idx ? applyHandlerPreset(x, e.target.value) : x)),
                        })
                      }
                      className="w-full rounded border border-line bg-surface px-2.5 py-1.5 text-ink"
                    >
                      <option value="audit_file">Kiểm lỗi tệp Excel (.xlsx)</option>
                      <option value="audit_url">Đối chiếu Google Sheets (Chỉ đọc)</option>
                      <option value="solve_balance">Cân đối khóa dòng (Dự toán)</option>
                      <option value="solve_alloc">Chia quỹ theo trần (ROUNDDOWN)</option>
                      <option value="assist">Trợ lý Văn bản &amp; PDF</option>
                    </select>
                  </div>
                  <div className="md:col-span-2">
                    <select
                      value={h.icon || 'check'}
                      onChange={(e) =>
                        setDraft({ ...draft, handlers: handlers.map((x, i) => (i === idx ? { ...x, icon: e.target.value } : x)) })
                      }
                      className="w-full rounded border border-line bg-surface px-2 py-1.5 text-ink-muted"
                    >
                      <option value="scale">Biểu tượng: Cân đối</option>
                      <option value="calculator">Biểu tượng: Máy tính</option>
                      <option value="check">Biểu tượng: Kiểm lỗi</option>
                      <option value="globe">Biểu tượng: Nguồn liên kết</option>
                      <option value="shield">Biểu tượng: Bảo vệ</option>
                      <option value="doc">Biểu tượng: Văn bản</option>
                    </select>
                  </div>
                  <div className="md:col-span-1 flex justify-end">
                    <button
                      type="button"
                      title="Xóa thẻ đầu việc"
                      onClick={() => setDraft({ ...draft, handlers: handlers.filter((_, i) => i !== idx) })}
                      className="p-1.5 text-ink-subtle hover:text-danger cursor-pointer"
                    >
                      <Trash2 className="w-3.5 h-3.5" />
                    </button>
                  </div>
                </div>
                <input
                  value={h.subtitle ?? ''}
                  onChange={(e) =>
                    setDraft({ ...draft, handlers: handlers.map((x, i) => (i === idx ? { ...x, subtitle: e.target.value } : x)) })
                  }
                  placeholder="Mô tả ngắn hiển thị dưới tên thẻ..."
                  className="w-full rounded border border-line bg-surface px-2.5 py-1.5 text-ink-muted"
                />
                <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
                  <input
                    value={(h.signature_sheets ?? []).join(', ')}
                    onChange={(e) => {
                      const vals = e.target.value
                        .split(',')
                        .map((s) => s.trim())
                        .filter(Boolean)
                      setDraft({
                        ...draft,
                        handlers: handlers.map((x, i) => (i === idx ? { ...x, signature_sheets: vals } : x)),
                      })
                    }}
                    placeholder="Từ khóa nhận diện tên sheet (phân tách dấu phẩy)..."
                    className="rounded border border-line bg-surface px-2.5 py-1 text-[11px] font-mono text-ink-muted"
                  />
                  <input
                    value={(h.signature_headers ?? []).join(', ')}
                    onChange={(e) => {
                      const vals = e.target.value
                        .split(',')
                        .map((s) => s.trim())
                        .filter(Boolean)
                      setDraft({
                        ...draft,
                        handlers: handlers.map((x, i) => (i === idx ? { ...x, signature_headers: vals } : x)),
                      })
                    }}
                    placeholder="Từ khóa nhận diện cột tiêu đề (phân tách dấu phẩy)..."
                    className="rounded border border-line bg-surface px-2.5 py-1 text-[11px] font-mono text-ink-muted"
                  />
                </div>
              </div>
            ))
          )}
        </div>
      </SectionCard>

      <div className="grid grid-cols-1 lg:grid-cols-12 gap-5 items-start">
        <div className="lg:col-span-7 space-y-5">
          <SectionCard
            title={`Lệnh chỉ đạo ngắn → Định tuyến tự động (${intents.length})`}
            actions={
              <Button
                variant="secondary"
                size="sm"
                onClick={() =>
                  setDraft({
                    ...draft,
                    intent_routes: [
                      ...intents,
                      { phrase: '', role_id: roles[0]?.id || '', skill_id: skills[0]?.id || '', flow_target: 'audit', action_summary: '' },
                    ],
                  })
                }
              >
                <Plus className="w-3.5 h-3.5" /> Thêm lệnh
              </Button>
            }
          >
            <div className="space-y-2">
              {intents.length === 0 ? (
                <p className="text-xs text-ink-subtle py-6 text-center">Chưa khai báo lệnh tắt nào.</p>
              ) : (
                intents.map((it, idx) => (
                  <div key={idx} className="p-2.5 rounded-control border border-line bg-surface-muted/20 space-y-2 text-xs">
                    <div className="flex items-center gap-2">
                      <input
                        value={it.phrase}
                        onChange={(e) =>
                          setDraft({ ...draft, intent_routes: intents.map((x, i) => (i === idx ? { ...x, phrase: e.target.value } : x)) })
                        }
                        placeholder="Câu chỉ đạo ngắn..."
                        className="flex-1 rounded border border-line bg-surface px-2.5 py-1.5 text-ink font-medium"
                      />
                      <input
                        value={it.skill_id}
                        onChange={(e) =>
                          setDraft({ ...draft, intent_routes: intents.map((x, i) => (i === idx ? { ...x, skill_id: e.target.value } : x)) })
                        }
                        placeholder="SKILL-ID"
                        className="w-28 rounded border border-line bg-surface px-2 py-1.5 font-mono text-center"
                      />
                      <button
                        type="button"
                        title="Xóa lệnh"
                        onClick={() => setDraft({ ...draft, intent_routes: intents.filter((_, i) => i !== idx) })}
                        className="p-1 text-ink-subtle hover:text-danger"
                      >
                        <Trash2 className="w-3.5 h-3.5" />
                      </button>
                    </div>
                    <input
                      value={it.action_summary ?? ''}
                      onChange={(e) =>
                        setDraft({ ...draft, intent_routes: intents.map((x, i) => (i === idx ? { ...x, action_summary: e.target.value } : x)) })
                      }
                      placeholder="Hành động Harness..."
                      className="w-full rounded border border-line bg-surface px-2.5 py-1.5 text-ink-muted"
                    />
                  </div>
                ))
              )}
            </div>
          </SectionCard>

          <SectionCard title={`Thư viện Skills nghiệp vụ (${skills.length})`}>
            <div className="space-y-2">
              {skills.map((sk) => (
                <div key={sk.id} className="p-2.5 rounded-control border border-line bg-surface-muted/20 space-y-1 text-xs">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="flex items-center gap-1.5 font-semibold text-ink">
                      <Layers className="w-3.5 h-3.5 text-accent shrink-0" />
                      <span>{sk.id}</span>
                      <span className="font-mono text-[11px] text-ink-muted">({sk.slug})</span>
                    </div>
                    <span className="text-[10px] px-1.5 py-0.5 rounded bg-surface border border-line font-mono text-ink-muted">
                      {sk.role_id} · {sk.flow_target || 'audit'}
                    </span>
                  </div>
                  <div className="text-ink-muted">{sk.name}</div>
                  {sk.gates && sk.gates.length > 0 && (
                    <div className="flex flex-wrap gap-1 pt-0.5">
                      {sk.gates.map((g, i) => (
                        <span key={i} className="font-mono text-[10px] px-1.5 py-0.5 rounded bg-surface border border-line text-ink-subtle">
                          {g}
                        </span>
                      ))}
                    </div>
                  )}
                </div>
              ))}
            </div>
          </SectionCard>
        </div>

        <div className="lg:col-span-5 space-y-5">
          <SectionCard title={`Vai trò tác vụ (${roles.length})`}>
            <div className="space-y-2">
              {roles.map((r) => (
                <div key={r.id} className="p-2.5 rounded-control border border-line bg-surface-muted/20 text-xs space-y-1">
                  <div className="flex items-center gap-1.5 font-semibold text-ink">
                    <Compass className="w-3.5 h-3.5 text-accent shrink-0" />
                    <span>{r.id}: {r.name}</span>
                  </div>
                  {r.goal && <p className="text-ink-muted">{r.goal}</p>}
                  {r.top_risk && <p className="text-[11px] text-danger">Rủi ro chặn: {r.top_risk}</p>}
                </div>
              ))}
            </div>
          </SectionCard>

          <SectionCard
            title={`Lịch mốc thời gian & Khóa sổ (${deadlines.length})`}
            actions={
              <Button
                variant="secondary"
                size="sm"
                onClick={() => setDraft({ ...draft, deadlines: [...deadlines, { schedule: '', title: '', ref: '' }] })}
              >
                <Plus className="w-3 h-3" /> Thêm
              </Button>
            }
          >
            <div className="space-y-2">
              {deadlines.map((d, idx) => (
                <div key={idx} className="flex items-start justify-between gap-2 p-2 rounded border border-line bg-surface text-xs">
                  <div className="flex items-start gap-2 min-w-0">
                    <CalendarClock className="w-3.5 h-3.5 text-accent shrink-0 mt-0.5" />
                    <div className="min-w-0">
                      <div className="font-mono font-semibold text-ink">{d.schedule}</div>
                      <div className="text-ink-muted break-words">{d.title}</div>
                    </div>
                  </div>
                  <button
                    type="button"
                    onClick={() => setDraft({ ...draft, deadlines: deadlines.filter((_, i) => i !== idx) })}
                    className="text-ink-subtle hover:text-danger p-0.5"
                  >
                    <Trash2 className="w-3.5 h-3.5" />
                  </button>
                </div>
              ))}
            </div>
          </SectionCard>

          <SectionCard title={`Kho tham chiếu & Cảnh báo văn bản hết hiệu lực (${legalRefs.length})`}>
            <div className="space-y-2">
              {legalRefs.map((lr, idx) => (
                <div key={idx} className="p-2.5 rounded border border-line bg-surface-muted/20 text-xs space-y-1">
                  <div className="flex items-center gap-1.5 font-semibold text-ink">
                    <Scale className="w-3.5 h-3.5 text-ok shrink-0" />
                    <span>{lr.category}</span>
                  </div>
                  <div className="text-[11px] text-ink-muted flex items-start gap-1">
                    <ShieldCheck className="w-3 h-3 text-ok shrink-0 mt-0.5" />
                    <span>{lr.active_docs.join(', ')}</span>
                  </div>
                  {lr.alert_note && <div className="text-[11px] text-warn">{lr.alert_note}</div>}
                </div>
              ))}
            </div>
          </SectionCard>
        </div>
      </div>
    </div>
  )
}
