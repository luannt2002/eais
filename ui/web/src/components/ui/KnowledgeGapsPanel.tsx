import { BookOpenCheck, Loader2, PlusCircle, Radar } from 'lucide-react'
import { Link } from 'react-router-dom'
import type { KnowledgeGapRow } from '../../api/analytics'
import { StatusBadge } from '../StatusBadge'

interface KnowledgeGapsPanelProps {
  gaps: KnowledgeGapRow[]
  isLoading: boolean
  error?: string | null
  onInspectTrace: (traceId: string) => void
}

export function KnowledgeGapsPanel({
  gaps,
  isLoading,
  error,
  onInspectTrace,
}: KnowledgeGapsPanelProps) {
  return (
    <section className="rounded-card border border-line bg-surface p-4 shadow-card space-y-3">
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <BookOpenCheck className="h-4 w-4 text-amber-600" />
          <div>
            <h3 className="text-xs font-semibold text-ink">
              Khoảng trống tri thức (Knowledge Gaps — A8)
            </h3>
            <p className="text-[11px] text-ink-subtle">
              Top câu hỏi bị thiếu tài liệu hoặc cần làm rõ — ưu tiên bổ sung vào Kho tài liệu.
            </p>
          </div>
        </div>
        <StatusBadge tone={gaps.length > 0 ? 'warning' : 'success'} mono>
          {gaps.length} chủ đề
        </StatusBadge>
      </div>

      {isLoading ? (
        <div className="py-6 flex items-center justify-center gap-2 text-xs text-ink-subtle">
          <Loader2 className="h-4 w-4 animate-spin" />
          Đang tổng hợp khoảng trống tri thức...
        </div>
      ) : error ? (
        <div className="rounded-control border border-rose-200 bg-rose-50 p-3 text-xs text-rose-800">
          {error}
        </div>
      ) : gaps.length === 0 ? (
        <div className="rounded-control border border-line bg-surface-muted p-4 text-xs text-ink-subtle">
          Không ghi nhận câu hỏi thiếu bằng chứng trong khoảng thời gian này.
        </div>
      ) : (
        <div className="divide-y divide-line border border-line rounded-control overflow-hidden">
          {gaps.map((g, idx) => (
            <div
              key={`${g.latest_trace_id}-${idx}`}
              className="px-3 py-2.5 flex flex-wrap items-center justify-between gap-2 hover:bg-surface-muted/60"
            >
              <div className="min-w-0 flex-1">
                <div className="text-xs font-medium text-ink truncate" title={g.question}>
                  {g.question || '(câu hỏi trống)'}
                </div>
                <div className="flex flex-wrap items-center gap-2 mt-1 text-[11px] text-ink-subtle">
                  <StatusBadge tone="warning" mono>
                    {g.outcome}
                  </StatusBadge>
                  {g.block_layer && <span className="font-mono">{g.block_layer}</span>}
                  <span className="tabular-nums">{g.hit_count} lần gặp</span>
                  {g.unreviewed_count > 0 && (
                    <span className="text-amber-700 tabular-nums">
                      ({g.unreviewed_count} chưa duyệt)
                    </span>
                  )}
                </div>
              </div>
              <div className="flex items-center gap-1.5 shrink-0">
                <Link
                  to={`/ingest?gap=${encodeURIComponent(g.question || '')}`}
                  className="inline-flex items-center gap-1 rounded-control border border-amber-300 bg-amber-50 px-2.5 py-1 text-[11px] font-medium text-amber-800 hover:bg-amber-100 shrink-0"
                >
                  <PlusCircle className="h-3 w-3" />
                  Bổ sung tài liệu
                </Link>
                <button
                  type="button"
                  onClick={() => onInspectTrace(g.latest_trace_id)}
                  className="inline-flex items-center gap-1 rounded-control border border-line bg-surface px-2.5 py-1 text-[11px] font-medium text-ink-muted hover:bg-surface-muted hover:text-ink cursor-pointer shrink-0"
                >
                  <Radar className="h-3 w-3" />
                  Trace
                </button>
              </div>
            </div>
          ))}
        </div>
      )}
    </section>
  )
}
