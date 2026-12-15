import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { AlertTriangle, CheckCircle2, Radar, RefreshCw, ShieldAlert } from 'lucide-react'
import { useState } from 'react'
import { ApiError, getBlockMonitor, postBlockVerdict } from '../api/client'
import { useSessionStore } from '../store/session'
import { StatusBadge } from './StatusBadge'
import { TraceXRayDrawer } from './TraceXRayDrawer'

type BlockFilter = 'all' | 'suspected' | 'unreviewed' | 'false' | 'true'

const FILTER_LABELS: Array<{ id: BlockFilter; label: string }> = [
  { id: 'all', label: 'Tất cả lượt bị chặn' },
  { id: 'suspected', label: 'Nghi ngờ chặn nhầm (Auto)' },
  { id: 'unreviewed', label: 'Chưa duyệt' },
  { id: 'false', label: 'Đã xác nhận: Chặn nhầm' },
  { id: 'true', label: 'Đã xác nhận: Chặn đúng' },
]

export function BlockMonitoringPanel({
  onPromoteToEval,
}: {
  onPromoteToEval?: (question: string) => void
} = {}) {
  const { baseUrl, token, tenantHint } = useSessionStore()
  const qc = useQueryClient()
  const [filter, setFilter] = useState<BlockFilter>('all')
  const [notes, setNotes] = useState<Record<string, string>>({})
  const [xrayTraceId, setXrayTraceId] = useState<string | null>(null)

  const monitorQuery = useQuery({
    queryKey: ['audit-blocks', tenantHint, filter],
    queryFn: () => getBlockMonitor({ baseUrl, token, tenantHint }, filter, 100),
    refetchInterval: 15000,
  })

  const verdictMut = useMutation({
    mutationFn: ({
      traceId,
      verdict,
      note,
    }: {
      traceId: string
      verdict: 'TRUE_BLOCK' | 'FALSE_BLOCK'
      note?: string
    }) => postBlockVerdict({ baseUrl, token, tenantHint }, traceId, { verdict, note }),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['audit-blocks', tenantHint] })
    },
  })

  const snap = monitorQuery.data

  return (
    <div className="space-y-4">
      <section className="rounded-lg border border-slate-200 bg-white p-4 sm:p-5 space-y-4">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div>
            <h2 className="text-sm font-semibold text-slate-900 flex items-center gap-1.5">
              <ShieldAlert className="h-4 w-4 text-amber-600" />
              Giám sát Chặn &amp; Tỷ lệ Chặn nhầm (True Block vs. False Block)
            </h2>
            <p className="text-xs text-slate-500 mt-0.5">
              Tự động phân loại mọi câu bị chặn theo tầng (Pre-LLM S1–S5, Retrieval S6–S7, LLM S8, S9), gắn cờ nghi ngờ chặn nhầm và cho phép duyệt 1 chạm.
            </p>
          </div>
          <button
            type="button"
            onClick={() => void monitorQuery.refetch()}
            className="inline-flex items-center gap-1.5 rounded-md border border-slate-300 bg-white px-2.5 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50 cursor-pointer"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${monitorQuery.isFetching ? 'animate-spin' : ''}`} />
            Làm mới
          </button>
        </div>

        {snap && (
          <>
            <div className="grid grid-cols-2 lg:grid-cols-4 gap-3">
              <div className="rounded-md border border-slate-200 bg-slate-50 p-3">
                <div className="text-[11px] text-slate-500">Tổng lượt bị chặn</div>
                <div className="text-xl font-bold text-slate-900 mt-0.5">{snap.total_blocks}</div>
                <div className="text-[10px] text-slate-500 mt-0.5">Chưa duyệt: {snap.unreviewed}</div>
              </div>
              <div className="rounded-md border border-amber-200 bg-amber-50/70 p-3">
                <div className="text-[11px] text-amber-800">Nghi ngờ chặn nhầm (Auto)</div>
                <div className="text-xl font-bold text-amber-900 mt-0.5">
                  {snap.suspected_false_blocks}
                </div>
                <div className="text-[10px] text-amber-700 mt-0.5">Ưu tiên rà soát mỗi ngày</div>
              </div>
              <div className="rounded-md border border-emerald-200 bg-emerald-50/70 p-3">
                <div className="text-[11px] text-emerald-800">Đã xác nhận: Chặn đúng</div>
                <div className="text-xl font-bold text-emerald-900 mt-0.5">{snap.true_blocks}</div>
                <div className="text-[10px] text-emerald-700 mt-0.5">Chặn nhầm: {snap.false_blocks}</div>
              </div>
              <div className="rounded-md border border-rose-200 bg-rose-50/60 p-3">
                <div className="text-[11px] text-rose-800">Tỷ lệ Chặn nhầm (False Block)</div>
                <div className="text-xl font-bold text-rose-900 mt-0.5">
                  {snap.false_block_rate_pct.toFixed(1)}%
                </div>
                <div className="text-[10px] text-rose-700 mt-0.5">Mục tiêu sản xuất: &lt; 5%</div>
              </div>
            </div>

            {Object.keys(snap.by_layer).length > 0 && (
              <div className="flex flex-wrap items-center gap-2 text-[11px]">
                <span className="font-medium text-slate-600">Phân bổ theo tầng chặn:</span>
                {Object.entries(snap.by_layer).map(([layer, count]) => (
                  <span
                    key={layer}
                    className="rounded border border-slate-200 bg-slate-50 px-2 py-0.5 font-mono text-slate-700"
                  >
                    {layer}: {count}
                  </span>
                ))}
              </div>
            )}
          </>
        )}

        <div className="flex flex-wrap gap-1.5 border-t border-slate-100 pt-3">
          {FILTER_LABELS.map((f) => (
            <button
              key={f.id}
              type="button"
              onClick={() => setFilter(f.id)}
              className={`rounded-md px-2.5 py-1 text-xs font-medium cursor-pointer transition-colors ${
                filter === f.id
                  ? 'bg-slate-900 text-white'
                  : 'bg-slate-100 text-slate-700 hover:bg-slate-200'
              }`}
            >
              {f.label}
            </button>
          ))}
        </div>

        {monitorQuery.isError && (
          <div className="rounded-md border border-rose-200 bg-rose-50 p-3 text-xs text-rose-800">
            {monitorQuery.error instanceof ApiError
              ? monitorQuery.error.message
              : String(monitorQuery.error)}
          </div>
        )}

        {snap && snap.events.length === 0 && (
          <div className="rounded-md border border-dashed border-slate-200 bg-slate-50/70 p-6 text-center text-xs text-slate-500">
            Chưa có lượt bị chặn nào khớp bộ lọc hiện tại cho tổ chức này. Khi có câu hỏi bị chặn (`OUT_OF_SCOPE`, `INSUFFICIENT_EVIDENCE`, `SYSTEM_FAILURE`, `CLARIFICATION_REQUIRED`), hệ thống sẽ tự ghi nhận tại đây.
          </div>
        )}

        {snap && snap.events.length > 0 && (
          <div className="space-y-2.5">
            {snap.events.map((ev) => (
              <div
                key={ev.trace_id + ev.timestamp}
                className="rounded-lg border border-slate-200 bg-slate-50/40 p-3.5 space-y-2"
              >
                <div className="flex flex-wrap items-start justify-between gap-2">
                  <div className="min-w-0 space-y-1">
                    <div className="text-xs font-semibold text-slate-900 break-words">
                      {ev.question || '(Không có nội dung câu hỏi)'}
                    </div>
                    <div className="flex flex-wrap items-center gap-1.5 text-[11px]">
                      <StatusBadge tone="neutral">{ev.outcome}</StatusBadge>
                      <StatusBadge tone="neutral">{ev.block_layer}</StatusBadge>
                      <StatusBadge
                        tone={
                          ev.heuristic === 'SUSPECTED_FALSE_BLOCK'
                            ? 'danger'
                            : ev.heuristic === 'LIKELY_TRUE_BLOCK'
                              ? 'success'
                              : 'warning'
                        }
                      >
                        {ev.heuristic === 'SUSPECTED_FALSE_BLOCK'
                          ? 'Nghi ngờ chặn nhầm'
                          : ev.heuristic === 'LIKELY_TRUE_BLOCK'
                            ? 'Khả năng chặn đúng'
                            : 'Cần rà soát'}
                      </StatusBadge>
                      {ev.verdict !== 'UNREVIEWED' && (
                        <StatusBadge tone={ev.verdict === 'TRUE_BLOCK' ? 'success' : 'danger'}>
                          Đã duyệt: {ev.verdict === 'TRUE_BLOCK' ? 'Chặn đúng' : 'Chặn nhầm'}
                        </StatusBadge>
                      )}
                    </div>
                  </div>
                  {ev.trace_id && (
                    <button
                      type="button"
                      onClick={() => setXrayTraceId(ev.trace_id)}
                      className="inline-flex items-center gap-1 rounded border border-indigo-200 bg-indigo-50 px-2 py-1 text-[11px] font-medium text-indigo-700 hover:bg-indigo-100 shrink-0 cursor-pointer"
                    >
                      <Radar className="h-3 w-3" /> Soi X-Ray
                    </button>
                  )}
                </div>

                <p className="text-[11px] text-slate-600">{ev.heuristic_reason}</p>

                {ev.pre_llm_summary && (
                  <div className="font-mono text-[10px] text-indigo-800 bg-indigo-50/70 rounded px-2 py-1 break-all">
                    {ev.pre_llm_summary}
                  </div>
                )}

                <div className="flex flex-wrap items-center gap-2 pt-1">
                  <input
                    type="text"
                    value={notes[ev.trace_id] ?? ev.note ?? ''}
                    onChange={(e) =>
                      setNotes((prev) => ({ ...prev, [ev.trace_id]: e.target.value }))
                    }
                    placeholder="Ghi chú nguyên nhân (VD: thiếu từ khóa giao hàng, thiếu dòng trong Sheet)..."
                    className="flex-1 min-w-52 rounded border border-slate-200 bg-white px-2.5 py-1 text-xs focus:border-slate-900 focus:outline-none"
                  />
                  <button
                    type="button"
                    disabled={verdictMut.isPending}
                    onClick={() =>
                      verdictMut.mutate({
                        traceId: ev.trace_id,
                        verdict: 'TRUE_BLOCK',
                        note: notes[ev.trace_id] ?? ev.note ?? '',
                      })
                    }
                    className="inline-flex items-center gap-1 rounded border border-emerald-300 bg-emerald-50 px-2.5 py-1 text-xs font-medium text-emerald-800 hover:bg-emerald-100 cursor-pointer"
                  >
                    <CheckCircle2 className="h-3.5 w-3.5" /> Chặn đúng
                  </button>
                  <button
                    type="button"
                    disabled={verdictMut.isPending}
                    onClick={() =>
                      verdictMut.mutate({
                        traceId: ev.trace_id,
                        verdict: 'FALSE_BLOCK',
                        note: notes[ev.trace_id] ?? ev.note ?? '',
                      })
                    }
                    className="inline-flex items-center gap-1 rounded border border-rose-300 bg-rose-50 px-2.5 py-1 text-xs font-medium text-rose-800 hover:bg-rose-100 cursor-pointer"
                  >
                    <AlertTriangle className="h-3.5 w-3.5" /> Chặn nhầm
                  </button>
                  {onPromoteToEval && ev.question && (
                    <button
                      type="button"
                      onClick={() => onPromoteToEval(ev.question)}
                      className="inline-flex items-center gap-1 rounded border border-indigo-300 bg-indigo-50 px-2.5 py-1 text-xs font-medium text-indigo-800 hover:bg-indigo-100 cursor-pointer"
                    >
                      + Eval Case
                    </button>
                  )}
                </div>
              </div>
            ))}
          </div>
        )}
      </section>

      {xrayTraceId && <TraceXRayDrawer traceId={xrayTraceId} onClose={() => setXrayTraceId(null)} />}
    </div>
  )
}
