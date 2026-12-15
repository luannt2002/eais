import type { StageLatencyBreakdown } from '../../api/analytics'

function fmtMs(ms: number): string {
  if (!ms || ms <= 0) return '0 ms'
  return ms >= 1000 ? `${(ms / 1000).toFixed(2)}s` : `${ms} ms`
}

interface StageLatencyPanelProps {
  breakdown?: StageLatencyBreakdown
  byOutcome: Record<string, number>
  byRoute: Record<string, number>
  selectedOutcome: string
  selectedRoute: string
  onToggleOutcome: (key: string) => void
  onToggleRoute: (key: string) => void
}

export function StageLatencyPanel({
  breakdown,
  byOutcome,
  byRoute,
  selectedOutcome,
  selectedRoute,
  onToggleOutcome,
  onToggleRoute,
}: StageLatencyPanelProps) {
  const maxStageMs = Math.max(
    1,
    breakdown?.normalize_avg_ms ?? 0,
    breakdown?.intent_avg_ms ?? 0,
    breakdown?.retrieve_avg_ms ?? 0,
    breakdown?.generate_avg_ms ?? 0,
    breakdown?.validate_avg_ms ?? 0,
  )

  const stages: [string, number, string][] = [
    ['S2 Chuẩn hóa (Normalize)', breakdown?.normalize_avg_ms ?? 0, 'bg-slate-500'],
    ['S4–S5 Ý định & Định tuyến (Intent)', breakdown?.intent_avg_ms ?? 0, 'bg-sky-500'],
    ['S6–S7 Truy hồi Chunk & Rerank (Retrieve)', breakdown?.retrieve_avg_ms ?? 0, 'bg-indigo-600'],
    ['S8 Sinh câu trả lời (LLM Generate)', breakdown?.generate_avg_ms ?? 0, 'bg-violet-600'],
    ['S9 Hậu kiểm số liệu & An toàn (Validate)', breakdown?.validate_avg_ms ?? 0, 'bg-emerald-600'],
  ]

  return (
    <div className="grid grid-cols-1 lg:grid-cols-12 gap-4">
      <section className="lg:col-span-7 rounded-card border border-line bg-surface p-4 shadow-card space-y-3">
        <h3 className="text-xs font-semibold text-ink">
          Phân rã thời gian trung bình từng chặng Pipeline (ms)
        </h3>
        <div className="space-y-2.5">
          {stages.map(([label, val, color]) => (
            <div key={label} className="space-y-1">
              <div className="flex justify-between text-[11px]">
                <span className="text-ink-muted">{label}</span>
                <span className="font-mono font-semibold text-ink tabular-nums">{fmtMs(val)}</span>
              </div>
              <div className="h-2 rounded bg-surface-muted overflow-hidden">
                <div
                  className={`h-full ${color}`}
                  style={{ width: `${Math.max(3, Math.round((val / maxStageMs) * 100))}%` }}
                />
              </div>
            </div>
          ))}
        </div>
      </section>

      <section className="lg:col-span-5 rounded-card border border-line bg-surface p-4 shadow-card space-y-3">
        <h3 className="text-xs font-semibold text-ink">
          Phân bổ Trạng thái câu hỏi &amp; Luồng xử lý
        </h3>
        <div className="space-y-2">
          <div className="text-[11px] font-medium text-ink-subtle">Theo trạng thái (Outcome)</div>
          <div className="flex flex-wrap gap-1.5">
            {Object.entries(byOutcome).map(([k, v]) => (
              <button
                key={k}
                type="button"
                onClick={() => onToggleOutcome(k)}
                className={`rounded-control border px-2 py-1 text-[11px] font-mono tabular-nums cursor-pointer ${
                  selectedOutcome === k
                    ? 'border-slate-900 bg-slate-900 text-white'
                    : 'border-line bg-surface-muted text-ink-muted hover:text-ink'
                }`}
              >
                {k}: {v}
              </button>
            ))}
          </div>
        </div>
        <div className="space-y-2 pt-2 border-t border-line">
          <div className="text-[11px] font-medium text-ink-subtle">Theo luồng (Route)</div>
          <div className="flex flex-wrap gap-1.5">
            {Object.entries(byRoute).map(([k, v]) => (
              <button
                key={k}
                type="button"
                onClick={() => onToggleRoute(k)}
                className={`rounded-control border px-2 py-1 text-[11px] font-mono tabular-nums cursor-pointer ${
                  selectedRoute === k
                    ? 'border-indigo-700 bg-indigo-700 text-white'
                    : 'border-line bg-surface-muted text-ink-muted hover:text-ink'
                }`}
              >
                {k}: {v}
              </button>
            ))}
          </div>
        </div>
      </section>
    </div>
  )
}
