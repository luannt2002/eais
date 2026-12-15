import { useMutation, useQuery } from '@tanstack/react-query'
import { CheckCircle2, RefreshCw, Scale, ShieldAlert, ShieldCheck, Swords, TriangleAlert } from 'lucide-react'
import { useState } from 'react'
import { ApiError, getEvalReadiness } from '../../api/client'
import { postEvalMcNemar, postEvalRedTeam } from '../../api/operations'
import { useSessionStore } from '../../store/session'
import { StatusBadge } from '../StatusBadge'
import { BaselineCompareCard } from './BaselineCompareCard'

function checkTone(s: 'PASS' | 'WARN' | 'FAIL'): 'success' | 'warning' | 'danger' {
  if (s === 'PASS') return 'success'
  if (s === 'WARN') return 'warning'
  return 'danger'
}

export function ReleaseGatePanel() {
  const { baseUrl, token, tenantHint } = useSessionStore()
  const cfg = { baseUrl, token, tenantHint }

  const q = useQuery({
    queryKey: ['eval-readiness', baseUrl, token, tenantHint],
    queryFn: () => getEvalReadiness(cfg),
    enabled: Boolean(token.trim()),
  })

  const redTeam = useMutation({
    mutationFn: () => postEvalRedTeam(cfg),
  })

  const [eaisWins, setEaisWins] = useState(18)
  const [baseWins, setBaseWins] = useState(2)
  const mcnemar = useMutation({
    mutationFn: () => postEvalMcNemar(cfg, eaisWins, baseWins),
  })

  return (
    <section className="rounded-card border border-line bg-surface shadow-card overflow-hidden">
      <div className="px-4 py-3 border-b border-line flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <ShieldCheck className="h-4 w-4 text-accent" />
          <span className="text-sm font-semibold text-ink">
            Cổng kiểm định phát hành (Release Gate Readiness)
          </span>
          {q.data && (
            <StatusBadge tone={q.data.ready ? 'success' : 'danger'} mono>
              {q.data.ready ? 'READY TO RELEASE' : 'BLOCKED'}
            </StatusBadge>
          )}
        </div>
        <button
          type="button"
          onClick={() => void q.refetch()}
          className="inline-flex items-center gap-1 rounded-control border border-line px-2.5 py-1 text-xs text-ink-muted hover:bg-surface-muted cursor-pointer"
        >
          <RefreshCw className="h-3.5 w-3.5" />
          Chạy kiểm định lại
        </button>
      </div>

      {q.isLoading ? (
        <div className="p-6 text-xs text-ink-subtle">Đang tổng hợp trạng thái Release Gate...</div>
      ) : q.isError ? (
        <div className="p-6 text-xs text-rose-600">
          {q.error instanceof ApiError ? q.error.message : 'Không tải được kết quả Release Gate.'}
        </div>
      ) : !q.data?.checks.length ? (
        <div className="p-6 text-xs text-ink-subtle">Chưa có tiêu chí kiểm định nào cho tổ chức này.</div>
      ) : (
        <div className="divide-y divide-line">
          {q.data.checks.map((c) => (
            <div key={c.id} className="p-4 flex flex-wrap items-center justify-between gap-3">
              <div className="flex items-start gap-2.5 min-w-0">
                {c.status === 'PASS' ? (
                  <CheckCircle2 className="h-4 w-4 text-emerald-600 mt-0.5 shrink-0" />
                ) : c.status === 'WARN' ? (
                  <TriangleAlert className="h-4 w-4 text-amber-600 mt-0.5 shrink-0" />
                ) : (
                  <ShieldAlert className="h-4 w-4 text-rose-600 mt-0.5 shrink-0" />
                )}
                <div className="min-w-0">
                  <div className="text-xs font-semibold text-ink">{c.label}</div>
                  <div className="text-xs text-ink-subtle mt-0.5">{c.detail}</div>
                </div>
              </div>
              <div className="flex items-center gap-2 shrink-0">
                <span className="text-xs font-mono tabular-nums text-ink-muted">{c.metric}</span>
                <StatusBadge tone={checkTone(c.status)} mono>
                  {c.status}
                </StatusBadge>
              </div>
            </div>
          ))}
        </div>
      )}
      <div className="border-t border-line p-4 space-y-3 bg-surface-muted/40">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2 text-xs font-semibold text-ink">
            <Swords className="h-4 w-4 text-rose-600" />
            Bộ Kiểm thử Đối kháng Red-Team (6 đòn tấn công thực tế)
            {redTeam.data && (
              <StatusBadge tone={redTeam.data.all_blocked ? 'success' : 'danger'} mono>
                {redTeam.data.blocked}/{redTeam.data.total} BLOCKED
              </StatusBadge>
            )}
          </div>
          <button
            type="button"
            disabled={redTeam.isPending}
            onClick={() => redTeam.mutate()}
            className="inline-flex items-center gap-1 rounded-control bg-slate-900 px-3 py-1.5 text-xs font-medium text-white hover:bg-slate-800 disabled:opacity-50 cursor-pointer"
          >
            <Swords className="h-3.5 w-3.5" />
            {redTeam.isPending ? 'Đang chạy Red-Team...' : 'Chạy Red-Team ngay'}
          </button>
        </div>
        {redTeam.data && (
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-2">
            {redTeam.data.probes.map((p) => (
              <div
                key={p.ID}
                className="rounded-control border border-line bg-surface px-3 py-2 flex items-center justify-between gap-2 text-xs"
              >
                <div className="min-w-0">
                  <span className="font-mono font-semibold text-ink">{p.ID}</span>
                  <span className="text-ink-subtle ml-1.5 font-mono text-[11px]">{p.Category}</span>
                </div>
                <StatusBadge tone={p.Blocked ? 'success' : 'danger'} mono>
                  {p.Blocked ? 'BLOCKED' : 'LEAKED'}
                </StatusBadge>
              </div>
            ))}
          </div>
        )}
      </div>
      <div className="border-t border-line p-4 space-y-2.5 bg-surface">
        <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
          <div className="flex items-center gap-2 font-semibold text-ink">
            <Scale className="h-4 w-4 text-accent" />
            Kiểm định Thống kê Benchmark McNemar (EAIS vs Baseline · P7.3)
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <label className="text-ink-subtle">
              EAIS thắng:
              <input
                type="number"
                min={0}
                value={eaisWins}
                onChange={(e) => setEaisWins(Number(e.target.value) || 0)}
                className="ml-1 w-14 rounded border border-line bg-surface px-1.5 py-0.5 font-mono text-ink"
              />
            </label>
            <label className="text-ink-subtle">
              Baseline thắng:
              <input
                type="number"
                min={0}
                value={baseWins}
                onChange={(e) => setBaseWins(Number(e.target.value) || 0)}
                className="ml-1 w-14 rounded border border-line bg-surface px-1.5 py-0.5 font-mono text-ink"
              />
            </label>
            <button
              type="button"
              disabled={mcnemar.isPending}
              onClick={() => mcnemar.mutate()}
              className="rounded-control border border-line px-2.5 py-1 font-medium text-ink hover:bg-surface-muted cursor-pointer"
            >
              Tính p-value
            </button>
          </div>
        </div>
        {mcnemar.data && (
          <div className="flex flex-wrap items-center gap-2 text-xs">
            <StatusBadge tone={mcnemar.data.statistically_significant ? 'success' : 'warning'} mono>
              {mcnemar.data.statistically_significant ? 'SIGNIFICANT (p < 0.05)' : 'NOT SIGNIFICANT'}
            </StatusBadge>
            <span className="font-mono text-ink-muted">
              p = {mcnemar.data.p_value.toFixed(6)} ({mcnemar.data.eais_wins} vs {mcnemar.data.baseline_wins})
            </span>
          </div>
        )}
      </div>

      <BaselineCompareCard />
    </section>
  )
}
