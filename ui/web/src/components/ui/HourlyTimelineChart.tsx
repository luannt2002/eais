import { Calendar, Clock, Loader2, RefreshCw, X } from 'lucide-react'
import { useState } from 'react'
import type { BotHourlyTimelineResp, HourlyBucket } from '../../api/analytics'
import { StatusBadge } from '../StatusBadge'

interface HourlyTimelineChartProps {
  date: string
  onChangeDate: (next: string) => void
  data?: BotHourlyTimelineResp
  isLoading: boolean
  error?: string | null
  onRetry: () => void
  selectedBucket: HourlyBucket | null
  onSelectBucket: (bucket: HourlyBucket | null) => void
}

export function HourlyTimelineChart({
  date,
  onChangeDate,
  data,
  isLoading,
  error,
  onRetry,
  selectedBucket,
  onSelectBucket,
}: HourlyTimelineChartProps) {
  const [hovered, setHovered] = useState<HourlyBucket | null>(null)
  const buckets = data?.buckets ?? []
  const maxTotal = Math.max(1, ...buckets.map((b) => b.total))
  const activeTip = hovered ?? selectedBucket

  return (
    <section className="rounded-card border border-line bg-surface p-4 shadow-card space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <Clock className="h-4 w-4 text-accent" />
          <div>
            <h3 className="text-xs font-semibold text-ink">
              Biểu đồ theo giờ (24h Drill-Down)
            </h3>
            <p className="text-[11px] text-ink-subtle">
              Bấm vào một cột giờ để lọc danh sách lượt hỏi của đúng khung giờ đó.
            </p>
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {selectedBucket && (
            <button
              type="button"
              onClick={() => onSelectBucket(null)}
              className="inline-flex items-center gap-1 rounded-control border border-accent/30 bg-accent-soft px-2 py-1 text-[11px] font-mono text-accent hover:bg-accent-soft cursor-pointer"
            >
              Đang lọc: {String(selectedBucket.hour).padStart(2, '0')}:00
              <X className="h-3 w-3" />
            </button>
          )}
          <label className="inline-flex items-center gap-1.5 rounded-control border border-line bg-surface-muted px-2 py-1 text-xs text-ink">
            <Calendar className="h-3.5 w-3.5 text-ink-subtle" />
            <input
              type="date"
              value={date}
              onChange={(e) => {
                onSelectBucket(null)
                onChangeDate(e.target.value)
              }}
              className="bg-transparent text-xs font-mono text-ink focus:outline-none"
            />
          </label>
          <button
            type="button"
            onClick={onRetry}
            className="rounded-control border border-line p-1.5 text-ink-muted hover:bg-surface-muted cursor-pointer"
            aria-label="Làm mới biểu đồ giờ"
          >
            <RefreshCw className="h-3.5 w-3.5" />
          </button>
        </div>
      </div>

      {isLoading ? (
        <div className="h-36 flex items-center justify-center gap-2 text-xs text-ink-subtle">
          <Loader2 className="h-4 w-4 animate-spin" />
          Đang tải thống kê 24 giờ...
        </div>
      ) : error ? (
        <div className="rounded-control border border-danger/30 bg-danger-soft p-3 text-xs text-danger flex items-center justify-between">
          <span>{error}</span>
          <button
            type="button"
            onClick={onRetry}
            className="rounded border border-danger/40 bg-surface px-2 py-0.5 text-[11px] font-medium cursor-pointer"
          >
            Thử lại
          </button>
        </div>
      ) : (
        <>
          <div className="h-32 flex items-end gap-1 pt-2 px-1 border-b border-line">
            {buckets.map((b) => {
              const isSelected = selectedBucket?.hour === b.hour
              const hPct = b.total > 0 ? Math.max(8, Math.round((b.total / maxTotal) * 100)) : 2
              const resPct = b.total > 0 ? Math.round((b.resolved / b.total) * 100) : 0
              const blkPct = b.total > 0 ? Math.round((b.blocked / b.total) * 100) : 0
              const failPct = Math.max(0, 100 - resPct - blkPct)
              return (
                <button
                  key={b.hour}
                  type="button"
                  onMouseEnter={() => setHovered(b)}
                  onMouseLeave={() => setHovered(null)}
                  onClick={() => onSelectBucket(isSelected ? null : b)}
                  aria-label={`Giờ ${b.hour}: ${b.total} lượt`}
                  className={`flex-1 h-full flex flex-col justify-end items-center group cursor-pointer rounded-t px-0.5 transition-colors ${
                    isSelected ? 'bg-accent-soft ring-1 ring-accent' : 'hover:bg-surface-muted'
                  }`}
                >
                  <div
                    className="w-full rounded-t overflow-hidden flex flex-col justify-end"
                    style={{ height: `${hPct}%` }}
                  >
                    {b.total === 0 ? (
                      <div className="w-full h-full bg-line" />
                    ) : (
                      <>
                        {failPct > 0 && (
                          <div className="w-full bg-rose-500" style={{ height: `${failPct}%` }} />
                        )}
                        {blkPct > 0 && (
                          <div className="w-full bg-amber-400" style={{ height: `${blkPct}%` }} />
                        )}
                        {resPct > 0 && (
                          <div className="w-full bg-emerald-500" style={{ height: `${resPct}%` }} />
                        )}
                      </>
                    )}
                  </div>
                </button>
              )
            })}
          </div>

          <div className="flex items-center justify-between text-[10px] font-mono text-ink-subtle px-1 tabular-nums">
            <span>00h</span>
            <span>06h</span>
            <span>12h</span>
            <span>18h</span>
            <span>23h</span>
          </div>

          <div className="flex flex-wrap items-center justify-between gap-2 pt-1 text-xs">
            <div className="flex flex-wrap items-center gap-3 text-[11px] text-ink-muted">
              <span className="inline-flex items-center gap-1">
                <span className="h-2 w-2 rounded-full bg-emerald-500" />
                Trả lời: <strong className="tabular-nums text-ink">{data?.resolved_count ?? 0}</strong>
              </span>
              <span className="inline-flex items-center gap-1">
                <span className="h-2 w-2 rounded-full bg-amber-400" />
                Chặn/Thiếu nguồn: <strong className="tabular-nums text-ink">{data?.blocked_count ?? 0}</strong>
              </span>
              <span className="inline-flex items-center gap-1">
                <span className="h-2 w-2 rounded-full bg-rose-500" />
                Lỗi hệ thống: <strong className="tabular-nums text-ink">{data?.system_fail_count ?? 0}</strong>
              </span>
            </div>
            {activeTip && (
              <div className="flex flex-wrap items-center gap-2 rounded-control border border-line bg-surface-muted px-2.5 py-1 text-[11px] font-mono tabular-nums text-ink">
                <span>
                  {String(activeTip.hour).padStart(2, '0')}:00–{String(activeTip.hour).padStart(2, '0')}:59
                </span>
                <StatusBadge tone="neutral" mono>
                  {activeTip.total} lượt
                </StatusBadge>
                <span className="text-ink-subtle">p95 {activeTip.p95_latency_ms}ms</span>
              </div>
            )}
          </div>
        </>
      )}
    </section>
  )
}
