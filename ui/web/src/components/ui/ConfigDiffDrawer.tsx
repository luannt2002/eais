import { GitCompare, Loader2, RefreshCw, X } from 'lucide-react'
import { useEffect } from 'react'
import type { ConfigDiffItem } from '../../api/governance'
import { StatusBadge } from '../StatusBadge'

interface ConfigDiffDrawerProps {
  open: boolean
  onClose: () => void
  fromLabel?: string
  toLabel?: string
  diffs: ConfigDiffItem[]
  isLoading: boolean
  error?: string | null
  onRetry: () => void
}

function formatVal(v: unknown): string {
  if (v === null || v === undefined || v === '') return '(trống)'
  if (typeof v === 'string') return v
  try {
    return JSON.stringify(v, null, 2)
  } catch {
    return String(v)
  }
}

export function ConfigDiffDrawer({
  open,
  onClose,
  fromLabel,
  toLabel,
  diffs,
  isLoading,
  error,
  onRetry,
}: ConfigDiffDrawerProps) {
  useEffect(() => {
    if (!open) return
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose()
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [open, onClose])

  if (!open) return null

  return (
    <div
      className="fixed inset-0 z-50 flex justify-end"
      role="dialog"
      aria-modal="true"
      aria-label="So sánh thay đổi cấu hình"
    >
      <div
        className="fixed inset-0 bg-slate-900/40 backdrop-blur-[1px]"
        onClick={onClose}
        aria-hidden="true"
      />
      <aside className="relative z-10 w-full max-w-2xl bg-surface h-full border-l border-line shadow-pop flex flex-col">
        <div className="px-5 py-4 border-b border-line flex items-center justify-between gap-3 shrink-0">
          <div className="flex items-center gap-2.5 min-w-0">
            <div className="h-8 w-8 rounded-control bg-accent-soft text-accent flex items-center justify-center shrink-0">
              <GitCompare className="h-4 w-4" />
            </div>
            <div className="min-w-0">
              <h2 className="text-sm font-semibold text-ink truncate">
                So sánh cấu hình (Diff)
              </h2>
              <div className="flex items-center gap-1.5 mt-0.5 text-xs text-ink-subtle">
                <StatusBadge tone="neutral" mono>
                  {fromLabel || 'live'}
                </StatusBadge>
                <span>→</span>
                <StatusBadge tone="warning" mono>
                  {toLabel || 'draft'}
                </StatusBadge>
                <span className="font-mono tabular-nums">({diffs.length} thay đổi)</span>
              </div>
            </div>
          </div>
          <div className="flex items-center gap-1.5">
            <button
              type="button"
              onClick={onRetry}
              className="rounded-control border border-line p-1.5 text-ink-muted hover:bg-surface-muted cursor-pointer"
              aria-label="Tải lại diff"
            >
              <RefreshCw className="h-3.5 w-3.5" />
            </button>
            <button
              type="button"
              onClick={onClose}
              className="rounded-control border border-line p-1.5 text-ink-muted hover:bg-surface-muted cursor-pointer"
              aria-label="Đóng"
            >
              <X className="h-4 w-4" />
            </button>
          </div>
        </div>

        <div className="flex-1 overflow-y-auto p-5 space-y-4">
          {isLoading ? (
            <div className="py-12 flex items-center justify-center gap-2 text-xs text-ink-subtle">
              <Loader2 className="h-4 w-4 animate-spin" />
              Đang so sánh bản đang chạy và bản nháp...
            </div>
          ) : error ? (
            <div className="rounded-card border border-rose-200 bg-rose-50 p-4 space-y-2 text-xs text-rose-800">
              <div className="font-medium">Không thể tải khác biệt cấu hình</div>
              <div>{error}</div>
              <button
                type="button"
                onClick={onRetry}
                className="rounded-control border border-rose-300 bg-surface px-2.5 py-1 text-xs font-medium text-rose-800 hover:bg-rose-100 cursor-pointer"
              >
                Thử lại
              </button>
            </div>
          ) : diffs.length === 0 ? (
            <div className="rounded-card border border-line bg-surface-muted p-6 text-center text-xs text-ink-subtle">
              Bản nháp hiện giống hệt bản đang chạy — không có trường nào thay đổi.
            </div>
          ) : (
            diffs.map((item) => (
              <div
                key={item.field}
                className="rounded-card border border-line bg-surface overflow-hidden shadow-card"
              >
                <div className="px-3.5 py-2 border-b border-line bg-surface-muted flex items-center justify-between">
                  <span className="text-xs font-mono font-semibold text-ink">
                    {item.field}
                  </span>
                </div>
                <div className="grid grid-cols-1 md:grid-cols-2 divide-y md:divide-y-0 md:divide-x divide-line">
                  <div className="p-3 bg-rose-50/40 space-y-1">
                    <div className="text-[11px] font-medium text-rose-700">
                      Trước ({fromLabel || 'live'})
                    </div>
                    <pre className="text-xs font-mono text-ink whitespace-pre-wrap break-words max-h-60 overflow-y-auto">
                      {formatVal(item.before)}
                    </pre>
                  </div>
                  <div className="p-3 bg-emerald-50/40 space-y-1">
                    <div className="text-[11px] font-medium text-emerald-700">
                      Sau ({toLabel || 'draft'})
                    </div>
                    <pre className="text-xs font-mono text-ink whitespace-pre-wrap break-words max-h-60 overflow-y-auto">
                      {formatVal(item.after)}
                    </pre>
                  </div>
                </div>
              </div>
            ))
          )}
        </div>
      </aside>
    </div>
  )
}
