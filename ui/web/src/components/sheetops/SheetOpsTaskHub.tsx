import {
  BarChart3,
  Calculator,
  CheckSquare,
  FileSpreadsheet,
  FileText,
  GitCompareArrows,
  Globe,
  Layers,
  Link2,
  Scale,
  Settings2,
  ShieldCheck,
  Upload,
} from 'lucide-react'
import { useState } from 'react'
import type { ClientConfig } from '../../api/client'
import {
  postSheetOpsDetectHandler,
  type HandlerDetectionResp,
  type HarnessDeadline,
  type TenantHarness,
  type WorkflowHandler,
} from '../../api/sheetops'
import { Button } from '../ui/Button'

interface SheetOpsTaskHubProps {
  cfg: ClientConfig
  harness: TenantHarness
  canManage?: boolean
  onManageHandlers?: () => void
  onOpenTools?: (mode: 'diff' | 'merge' | 'aggregate') => void
  onSelectHandler: (handler: WorkflowHandler, detected?: { reason?: string; file?: File; sheetUrl?: string }) => void
}

function resolveHandlerIcon(name?: string) {
  switch (name) {
    case 'scale':
      return Scale
    case 'calculator':
      return Calculator
    case 'check':
      return CheckSquare
    case 'globe':
      return Globe
    case 'shield':
      return ShieldCheck
    case 'doc':
      return FileText
    default:
      return FileSpreadsheet
  }
}

export interface UpcomingDeadlineItem extends HarnessDeadline {
  daysLeft: number | null
}

function computeDaysLeft(dueDate?: string): number | null {
  if (!dueDate) return null
  const target = new Date(`${dueDate}T00:00:00`)
  if (Number.isNaN(target.getTime())) return null
  const now = new Date()
  const today = new Date(now.getFullYear(), now.getMonth(), now.getDate())
  return Math.round((target.getTime() - today.getTime()) / 86_400_000)
}

export function getUpcomingDeadlines(deadlines: HarnessDeadline[]): UpcomingDeadlineItem[] {
  const withDays = deadlines.map((d) => ({ ...d, daysLeft: computeDaysLeft(d.due_date) }))
  const dated = withDays
    .filter((d) => d.daysLeft !== null && d.daysLeft >= 0)
    .sort((a, b) => (a.daysLeft ?? 999) - (b.daysLeft ?? 999))
  return dated.length > 0 ? dated : withDays
}

export function SheetOpsTaskHub({ cfg, harness, canManage = false, onManageHandlers, onOpenTools, onSelectHandler }: SheetOpsTaskHubProps) {
  const [dragActive, setDragActive] = useState(false)
  const [sheetUrl, setSheetUrl] = useState('')
  const [detecting, setDetecting] = useState(false)
  const [detectErr, setDetectErr] = useState('')

  const handlers = harness.handlers ?? []

  async function handleDetect(file?: File, url?: string) {
    setDetectErr('')
    setDetecting(true)
    try {
      const form = new FormData()
      if (file) {
        form.append('file', file)
        form.append('filename', file.name)
      } else if (url?.trim()) {
        form.append('sheet_url', url.trim())
      } else {
        return
      }
      const res: HandlerDetectionResp = await postSheetOpsDetectHandler(cfg, form)
      if (res.matched && res.handler) {
        onSelectHandler(res.handler, { reason: res.matched_reason, file, sheetUrl: url?.trim() })
        return
      }
      const fallback = handlers.find((h) => (url ? h.source_mode === 'url' : h.mode === 'audit')) ?? handlers[0]
      if (fallback) {
        onSelectHandler(fallback, { reason: file ? `Mở kiểm toán nhanh: ${file.name}` : 'Mở kiểm toán Google Sheets', file, sheetUrl: url?.trim() })
      }
    } catch (e) {
      setDetectErr(e instanceof Error ? e.message : 'Không thể nhận diện tệp tải lên')
    } finally {
      setDetecting(false)
    }
  }

  return (
    <div className="space-y-6">
      <div className="rounded-xl border border-line bg-surface p-5 space-y-4">
        <div
          onDragOver={(e) => {
            e.preventDefault()
            setDragActive(true)
          }}
          onDragLeave={() => setDragActive(false)}
          onDrop={(e) => {
            e.preventDefault()
            setDragActive(false)
            const dropped = e.dataTransfer.files?.[0]
            if (dropped) void handleDetect(dropped)
          }}
          className={`rounded-xl border-2 border-dashed p-6 transition-colors ${
            dragActive ? 'border-brand bg-accent-soft/40' : 'border-line bg-canvas/60 hover:border-ink/40'
          }`}
        >
          <div className="flex flex-col md:flex-row md:items-center justify-between gap-4">
            <label className="flex items-center gap-3.5 cursor-pointer flex-1 min-w-0">
              <div className="h-11 w-11 rounded-xl bg-brand text-white flex items-center justify-center shrink-0">
                <Upload className="w-5 h-5" />
              </div>
              <div className="min-w-0">
                <div className="text-sm font-semibold text-ink">
                  {detecting
                    ? 'Đang nhận diện loại hồ sơ tự động...'
                    : 'Thả tệp Excel (.xlsx), CSV/TSV, PDF hoặc ảnh tài liệu vào đây — Hệ thống tự mở đúng đầu việc'}
                </div>
                <div className="text-xs text-ink-muted mt-0.5">
                  Tự động quét tên sheet, cột tiêu đề &amp; phạm vi dữ liệu trong &lt;200ms (không tốn token AI, không lưu tệp gốc).
                </div>
              </div>
              <input
                type="file"
                accept=".xlsx,.csv,.tsv,.pdf,.png,.jpg,.jpeg"
                className="hidden"
                onChange={(e) => {
                  const f = e.target.files?.[0]
                  if (f) void handleDetect(f)
                }}
              />
            </label>

            <div className="flex items-center gap-2 shrink-0 w-full md:w-auto md:min-w-[320px]">
              <div className="relative flex-1">
                <Link2 className="w-3.5 h-3.5 text-ink-subtle absolute left-3 top-1/2 -translate-y-1/2" />
                <input
                  type="url"
                  value={sheetUrl}
                  onChange={(e) => setSheetUrl(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter' && sheetUrl.trim()) {
                      e.preventDefault()
                      void handleDetect(undefined, sheetUrl)
                    }
                  }}
                  placeholder="Hoặc dán link Google Sheets / Drive..."
                  className="w-full rounded-lg border border-line bg-surface pl-8 pr-3 py-2 text-xs text-ink focus:border-ink focus:outline-none"
                />
              </div>
              <Button variant="primary" size="sm" loading={detecting} disabled={!sheetUrl.trim()} onClick={() => void handleDetect(undefined, sheetUrl)}>
                Mở việc
              </Button>
            </div>
          </div>
        </div>

        {detectErr && (
          <div className="rounded-lg border border-danger/30 bg-danger-soft px-3 py-2 text-xs text-danger">
            {detectErr}
          </div>
        )}
      </div>

      <div className="space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h2 className="text-sm font-semibold text-ink">Chọn nhanh theo đầu việc hằng ngày ({handlers.length})</h2>
          <div className="flex items-center gap-3">
            <span className="text-xs text-ink-subtle hidden sm:inline">Bấm thẻ bất kỳ để mở quy trình xử lý</span>
            {canManage && onManageHandlers && (
              <button
                type="button"
                onClick={onManageHandlers}
                className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-lg border border-line bg-surface hover:border-brand text-xs font-medium text-ink-muted hover:text-ink transition-colors cursor-pointer"
              >
                <Settings2 className="w-3.5 h-3.5" />
                Quản lý đầu việc
              </button>
            )}
          </div>
        </div>

        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-4">
          {handlers.map((wh) => {
            const Icon = resolveHandlerIcon(wh.icon)
            return (
              <button
                key={wh.id}
                type="button"
                onClick={() => onSelectHandler(wh)}
                className="group text-left rounded-xl border border-line bg-surface p-5 hover:border-brand hover:shadow-sm transition-all flex flex-col gap-3 cursor-pointer"
              >
                <div className="flex items-start justify-between gap-2">
                  <div className="h-9 w-9 rounded-lg bg-canvas border border-line text-ink group-hover:bg-brand group-hover:text-white group-hover:border-brand flex items-center justify-center transition-colors shrink-0">
                    <Icon className="w-4 h-4" />
                  </div>
                  <span className="text-[11px] px-2 py-0.5 rounded-md bg-canvas border border-line text-ink-subtle font-medium">
                    {wh.mode === 'solve' ? 'Tính & Xuất' : wh.mode === 'assist' ? 'Văn bản & AI' : 'Kiểm lỗi'}
                  </span>
                </div>
                <div>
                  <h3 className="text-sm font-semibold text-ink group-hover:text-brand transition-colors">{wh.title}</h3>
                  {wh.subtitle && <p className="text-xs text-ink-muted mt-1 leading-relaxed line-clamp-2">{wh.subtitle}</p>}
                </div>
              </button>
            )
          })}
        </div>
      </div>

      {onOpenTools && (
        <div className="space-y-3 pt-1">
          <h2 className="text-sm font-semibold text-ink">Tiện ích tổng hợp nhanh</h2>
          <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
            <button
              type="button"
              onClick={() => onOpenTools('diff')}
              className="group text-left rounded-xl border border-line bg-surface p-4 hover:border-brand transition-colors flex items-start gap-3 cursor-pointer"
            >
              <div className="h-9 w-9 rounded-lg bg-canvas border border-line text-ink group-hover:bg-brand group-hover:text-white group-hover:border-brand flex items-center justify-center shrink-0">
                <GitCompareArrows className="w-4 h-4" />
              </div>
              <div className="min-w-0">
                <div className="text-xs font-semibold text-ink group-hover:text-brand">So sánh 2 phiên bản bảng tính</div>
                <div className="text-[11px] text-ink-muted mt-0.5 leading-relaxed">
                  Tự tìm dòng thêm mới, đã xóa hoặc đổi số giữa bản cũ &amp; bản mới (.xlsx / .csv).
                </div>
              </div>
            </button>

            <button
              type="button"
              onClick={() => onOpenTools('merge')}
              className="group text-left rounded-xl border border-line bg-surface p-4 hover:border-brand transition-colors flex items-start gap-3 cursor-pointer"
            >
              <div className="h-9 w-9 rounded-lg bg-canvas border border-line text-ink group-hover:bg-brand group-hover:text-white group-hover:border-brand flex items-center justify-center shrink-0">
                <Layers className="w-4 h-4" />
              </div>
              <div className="min-w-0">
                <div className="text-xs font-semibold text-ink group-hover:text-brand">Gộp nhiều tệp cùng mẫu</div>
                <div className="text-[11px] text-ink-muted mt-0.5 leading-relaxed">
                  Gom báo cáo từ nhiều phòng ban thành 1 tệp Excel tổng hợp, tự gắn cột Nguồn tệp.
                </div>
              </div>
            </button>

            <button
              type="button"
              onClick={() => onOpenTools('aggregate')}
              className="group text-left rounded-xl border border-line bg-surface p-4 hover:border-brand transition-colors flex items-start gap-3 cursor-pointer"
            >
              <div className="h-9 w-9 rounded-lg bg-canvas border border-line text-ink group-hover:bg-brand group-hover:text-white group-hover:border-brand flex items-center justify-center shrink-0">
                <BarChart3 className="w-4 h-4" />
              </div>
              <div className="min-w-0">
                <div className="text-xs font-semibold text-ink group-hover:text-brand">Tổng hợp nhanh (Pivot)</div>
                <div className="text-[11px] text-ink-muted mt-0.5 leading-relaxed">
                  Gom nhóm &amp; cộng tổng theo phòng ban / khoản mục, xuất Excel có công thức SUM.
                </div>
              </div>
            </button>
          </div>
        </div>
      )}
    </div>
  )
}
