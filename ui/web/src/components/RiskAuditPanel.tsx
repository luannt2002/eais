import { useMutation, useQuery } from '@tanstack/react-query'
import { AlertTriangle, Download, RefreshCw, ShieldAlert, ShieldCheck } from 'lucide-react'
import { useState } from 'react'
import { ApiError, getRiskAuditSummary, postComplianceExport } from '../api/client'
import type { FlaggedDecisionRow } from '../api/client'
import { useSessionStore } from '../store/session'
import { StatusBadge } from './StatusBadge'

function exportRiskCsv(rows: FlaggedDecisionRow[], days: number) {
  const esc = (s: string) => `"${String(s ?? '').replace(/"/g, '""')}"`
  const header = ['trace_id', 'asked_at', 'principal_id', 'outcome', 'route', 'verdict', 'question']
  const lines = [
    header.join(','),
    ...rows.map((r) => [r.trace_id, r.asked_at, r.principal_id, r.outcome, r.route, r.verdict, r.question].map(esc).join(',')),
  ]
  const blob = new Blob(['\uFEFF' + lines.join('\n')], { type: 'text/csv;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = `eais-risk-audit-${days}d.csv`
  a.click()
  URL.revokeObjectURL(url)
}

const CATEGORY_LABELS: Record<string, string> = {
  OUT_OF_SCOPE: 'Ngoài phạm vi',
  INSUFFICIENT_EVIDENCE: 'Thiếu bằng chứng (Chống bịa)',
  DENIED: 'Vượt quyền RBAC',
  FAILED_VALIDATION: 'Chặn bởi S9 Guard',
  SYSTEM_FAILURE: 'Lỗi hệ thống',
}

function categoryLabel(cat: string): string {
  const key = cat.trim()
  if (!key) return 'Lỗi đầu vào / Khác'
  return CATEGORY_LABELS[key] || key
}

export function RiskAuditPanel() {
  const { baseUrl, token, tenantHint } = useSessionStore()
  const [days, setDays] = useState(7)

  const summary = useQuery({
    queryKey: ['risk-audit', baseUrl, token, tenantHint, days],
    queryFn: () => getRiskAuditSummary({ baseUrl, token, tenantHint }, days),
    enabled: token.trim().length > 0,
  })

  const complianceMut = useMutation({
    mutationFn: () => postComplianceExport({ baseUrl, token, tenantHint }),
    onSuccess: (bundle) => {
      const blob = new Blob([JSON.stringify(bundle, null, 2)], { type: 'application/json;charset=utf-8' })
      const url = URL.createObjectURL(blob)
      const a = document.createElement('a')
      a.href = url
      a.download = `eais-compliance-${String(bundle.tenant_id || tenantHint || 'tenant')}.json`
      a.click()
      URL.revokeObjectURL(url)
    },
  })

  const d = summary.data
  const deltaPct = d ? (d.delta_flag_rate * 100).toFixed(1) : '0.0'

  return (
    <div className="rounded-lg border border-line bg-surface p-5 space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <ShieldAlert className="h-4 w-4 text-warn" />
          <div>
            <h2 className="text-sm font-semibold text-ink">
              Giám sát Rủi ro AI &amp; So sánh kỳ trước
            </h2>
            <p className="text-xs text-ink-subtle">
              Tổng hợp trực tiếp từ bảng quyết định S0–S10 (PostgreSQL RLS)
            </p>
          </div>
        </div>
        <div className="flex items-center gap-2">
          {[7, 14, 30].map((n) => (
            <button
              key={n}
              type="button"
              onClick={() => setDays(n)}
              className={`rounded-md px-2.5 py-1 text-xs font-medium cursor-pointer ${
                days === n
                  ? 'bg-ink text-surface'
                  : 'border border-line text-ink-muted hover:bg-surface-muted'
              }`}
            >
              {n} ngày
            </button>
          ))}
          <button
            type="button"
            disabled={complianceMut.isPending}
            onClick={() => complianceMut.mutate()}
            className="inline-flex items-center gap-1 rounded-md border border-ok/30 bg-ok-soft px-2.5 py-1 text-xs font-medium text-ok hover:bg-ok-soft disabled:opacity-40 cursor-pointer"
            title="Xuất gói bằng chứng kiểm toán SHA-256 (ISO-27001 / SOC2 / NĐ 13)"
          >
            <ShieldCheck className="h-3.5 w-3.5" />
            {complianceMut.isPending ? 'Đang xuất...' : 'Gói ISO/NĐ13'}
          </button>
          <button
            type="button"
            disabled={!d?.recent_flagged.length}
            onClick={() => d && exportRiskCsv(d.recent_flagged, days)}
            className="inline-flex items-center gap-1 rounded-md border border-line px-2.5 py-1 text-xs font-medium text-ink-muted hover:bg-surface-muted disabled:opacity-40 cursor-pointer"
          >
            <Download className="h-3.5 w-3.5" />
            Xuất CSV
          </button>
          <button
            type="button"
            onClick={() => void summary.refetch()}
            className="rounded-md border border-line p-1.5 text-ink-muted hover:bg-surface-muted cursor-pointer"
            title="Làm mới"
          >
            <RefreshCw className="h-3.5 w-3.5" />
          </button>
        </div>
      </div>

      {summary.isLoading ? (
        <div className="text-xs text-ink-subtle">Đang tổng hợp chỉ số rủi ro...</div>
      ) : summary.isError ? (
        <div className="text-xs text-danger">
          {summary.error instanceof ApiError ? summary.error.message : 'Không thể tải thống kê rủi ro.'}
        </div>
      ) : d ? (
        <>
          <div className="grid grid-cols-2 lg:grid-cols-4 gap-3">
            <div className="rounded-lg border border-line bg-surface-muted/60 p-3.5">
              <div className="text-[11px] text-ink-subtle">Tổng lượt quét ({d.days} ngày)</div>
              <div className="text-xl font-semibold text-ink mt-1 tabular-nums">{d.current_total}</div>
              <div className="text-[11px] text-ink-subtle mt-0.5">Kỳ trước: {d.prev_total}</div>
            </div>
            <div className="rounded-lg border border-line bg-surface-muted/60 p-3.5">
              <div className="text-[11px] text-ink-subtle">Lượt bị chặn / gắn cờ</div>
              <div className="text-xl font-semibold text-warn mt-1 tabular-nums">{d.current_flagged}</div>
              <div className="text-[11px] text-ink-subtle mt-0.5">Kỳ trước: {d.prev_flagged}</div>
            </div>
            <div className="rounded-lg border border-line bg-surface-muted/60 p-3.5">
              <div className="text-[11px] text-ink-subtle">Tỷ lệ rủi ro</div>
              <div className="text-xl font-semibold text-ink mt-1 tabular-nums">
                {(d.current_flag_rate * 100).toFixed(1)}%
              </div>
              <div className="text-[11px] text-ink-subtle mt-0.5">
                So kỳ trước: {Number(deltaPct) > 0 ? `+${deltaPct}%` : `${deltaPct}%`}
              </div>
            </div>
            <div className="rounded-lg border border-line bg-surface-muted/60 p-3.5">
              <div className="text-[11px] text-ink-subtle">Tài khoản bị gắn cờ</div>
              <div className="text-xl font-semibold text-ink mt-1 tabular-nums">
                {d.current_principals_flagged}
              </div>
              <div className="text-[11px] text-ink-subtle mt-0.5">Trong tổ chức hiện tại</div>
            </div>
          </div>

          {Object.keys(d.by_category).length > 0 && (
            <div className="flex flex-wrap gap-2">
              {Object.entries(d.by_category).map(([cat, count]) => (
                <div
                  key={cat}
                  className="inline-flex items-center gap-1.5 rounded-md border border-warn/30 bg-warn-soft px-2.5 py-1 text-xs text-warn"
                >
                  <AlertTriangle className="h-3 w-3 text-warn" />
                  <span>{categoryLabel(cat)}:</span>
                  <strong>{count}</strong>
                </div>
              ))}
            </div>
          )}

          {d.recent_flagged.length > 0 && (
            <div className="space-y-1.5">
              <div className="text-xs font-medium text-ink-muted">Lượt hỏi bị chặn / gắn cờ gần nhất</div>
              <div className="divide-y divide-line rounded-md border border-line max-h-56 overflow-y-auto">
                {d.recent_flagged.map((row) => (
                  <div key={row.trace_id} className="p-2.5 text-xs flex items-start justify-between gap-3">
                    <div className="min-w-0">
                      <div className="text-ink truncate">{row.question}</div>
                      <div className="text-[11px] font-mono text-ink-subtle mt-0.5">
                        {row.principal_id} · trace:{row.trace_id.slice(0, 8)} · {new Date(row.asked_at).toLocaleString('vi-VN')}
                      </div>
                    </div>
                    <StatusBadge tone="warning">{categoryLabel(row.outcome)}</StatusBadge>
                  </div>
                ))}
              </div>
            </div>
          )}
        </>
      ) : null}
    </div>
  )
}
