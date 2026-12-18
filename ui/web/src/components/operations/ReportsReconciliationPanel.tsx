import { useMutation, useQuery } from '@tanstack/react-query'
import { CheckCircle2, FileSpreadsheet, RefreshCw, Scale, Ticket } from 'lucide-react'
import { useState } from 'react'
import { ApiError, getDiscrepancyTickets, getReportRecords } from '../../api/client'
import { postDecideReportRecord, postReconcileRun, postResolveTicket } from '../../api/operations'
import { useSessionStore } from '../../store/session'
import { StatusBadge } from '../StatusBadge'
import { StatCard } from '../ui/StatCard'
import { BatchReconcileCard } from './BatchReconcileCard'

function dispositionTone(d: string): 'success' | 'warning' | 'danger' | 'neutral' {
  if (d === 'ACCEPTED') return 'success'
  if (d === 'HELD' || d === 'QUARANTINED') return 'warning'
  if (d === 'REJECTED') return 'danger'
  return 'neutral'
}

export function ReportsReconciliationPanel() {
  const { baseUrl, token, tenantHint } = useSessionStore()
  const cfg = { baseUrl, token, tenantHint }
  const [disposition, setDisposition] = useState('')
  const [leftVal, setLeftVal] = useState('')
  const [rightVal, setRightVal] = useState('')
  const [tolVal, setTolVal] = useState('')

  const reconcileMut = useMutation({
    mutationFn: () => postReconcileRun(cfg, { left_value: leftVal.trim(), right_value: rightVal.trim(), tolerance: tolVal.trim() || '0', unit: '' }),
    onSuccess: () => {
      void reportsQuery.refetch()
      void ticketsQuery.refetch()
    },
  })

  const resolveMut = useMutation({
    mutationFn: (id: string) => postResolveTicket(cfg, id),
    onSuccess: () => void ticketsQuery.refetch(),
  })

  const decideMut = useMutation({
    mutationFn: (vars: { unitKey: string; decision: 'APPLY' | 'REJECT' }) =>
      postDecideReportRecord(cfg, vars.unitKey, vars.decision),
    onSuccess: () => void reportsQuery.refetch(),
  })

  const reportsQuery = useQuery({
    queryKey: ['report-records', baseUrl, token, tenantHint, disposition],
    queryFn: () => getReportRecords(cfg, disposition, 50),
    enabled: Boolean(token.trim()),
  })

  const ticketsQuery = useQuery({
    queryKey: ['discrepancy-tickets', baseUrl, token, tenantHint],
    queryFn: () => getDiscrepancyTickets(cfg, '', 50),
    enabled: Boolean(token.trim()),
  })

  const byDisp = reportsQuery.data?.by_disposition ?? {}
  const tickets = ticketsQuery.data?.tickets ?? []

  return (
    <div className="space-y-5">
      <div className="grid grid-cols-2 lg:grid-cols-4 gap-3">
        <StatCard label="Bản ghi hợp lệ" value={byDisp.ACCEPTED ?? 0} tone="success" icon={FileSpreadsheet} />
        <StatCard label="Đang giữ chờ duyệt" value={byDisp.HELD ?? 0} tone="warning" />
        <StatCard label="Cách ly đối soát" value={byDisp.QUARANTINED ?? 0} tone="danger" />
        <StatCard label="Phiếu chênh lệch" value={tickets.length} tone="info" icon={Ticket} />
      </div>

      <section className="rounded-card border border-line bg-surface p-4 shadow-card space-y-3">
        <div className="flex items-center gap-2 text-xs font-semibold text-ink">
          <Scale className="h-4 w-4 text-accent shrink-0" />
          <span>
            Chạy Đối soát Số liệu Chính xác Tuyệt đối (<code className="font-mono">*big.Rat</code> · P6.5)
          </span>
        </div>
        <div className="flex flex-wrap items-center gap-2 text-xs">
          <label className="text-ink-subtle">
            Nguồn A:
            <input
              type="text"
              value={leftVal}
              onChange={(e) => setLeftVal(e.target.value)}
              className="ml-1 w-24 rounded border border-line bg-surface px-2 py-1 font-mono text-ink"
            />
          </label>
          <label className="text-ink-subtle">
            Nguồn B:
            <input
              type="text"
              value={rightVal}
              onChange={(e) => setRightVal(e.target.value)}
              className="ml-1 w-24 rounded border border-line bg-surface px-2 py-1 font-mono text-ink"
            />
          </label>
          <label className="text-ink-subtle">
            Dung sai:
            <input
              type="text"
              value={tolVal}
              onChange={(e) => setTolVal(e.target.value)}
              placeholder="0"
              className="ml-1 w-20 rounded border border-line bg-surface px-2 py-1 font-mono text-ink"
            />
          </label>
          <button
            type="button"
            disabled={reconcileMut.isPending || !leftVal.trim() || !rightVal.trim()}
            onClick={() => reconcileMut.mutate()}
            className="rounded-control bg-ink px-3 py-1.5 text-xs font-medium text-surface hover:opacity-90 disabled:opacity-50 cursor-pointer"
          >
            Đối soát ngay
          </button>
          {reconcileMut.data && (
            <div className="flex items-center gap-2 ml-2">
              <StatusBadge tone={reconcileMut.data.disposition === 'ACCEPTED' ? 'success' : 'warning'} mono>
                {reconcileMut.data.disposition}
              </StatusBadge>
              <span className="font-mono text-ink-muted">
                Chênh: {reconcileMut.data.diff} {reconcileMut.data.unit} (|Δ|={reconcileMut.data.abs_diff} vs dung sai {reconcileMut.data.tolerance})
              </span>
            </div>
          )}
        </div>
      </section>

      <BatchReconcileCard />

      <section className="rounded-card border border-line bg-surface shadow-card overflow-hidden">
        <div className="px-4 py-3 border-b border-line flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            <span className="text-sm font-semibold text-ink">Kho bản ghi báo cáo ngày (Source of Truth)</span>
            <select
              value={disposition}
              onChange={(e) => setDisposition(e.target.value)}
              className="rounded-control border border-line bg-surface px-2 py-1 text-xs text-ink"
            >
              <option value="">Tất cả trạng thái</option>
              <option value="ACCEPTED">ACCEPTED</option>
              <option value="HELD">HELD</option>
              <option value="QUARANTINED">QUARANTINED</option>
              <option value="REJECTED">REJECTED</option>
            </select>
          </div>
          <button
            type="button"
            onClick={() => {
              void reportsQuery.refetch()
              void ticketsQuery.refetch()
            }}
            className="inline-flex items-center gap-1 rounded-control border border-line px-2.5 py-1 text-xs text-ink-muted hover:bg-surface-muted cursor-pointer"
          >
            <RefreshCw className="h-3.5 w-3.5" />
            Làm mới
          </button>
        </div>

        {reportsQuery.isLoading ? (
          <div className="p-6 text-xs text-ink-subtle">Đang tải bản ghi báo cáo hiện trường...</div>
        ) : reportsQuery.isError ? (
          <div className="p-6 text-xs text-danger">
            {reportsQuery.error instanceof ApiError ? reportsQuery.error.message : 'Không tải được dữ liệu báo cáo.'}
          </div>
        ) : !reportsQuery.data?.records.length ? (
          <div className="p-6 text-xs text-ink-subtle">Chưa có bản ghi báo cáo nào trong tổ chức này.</div>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-xs">
              <thead className="bg-surface-muted text-ink-subtle text-left border-b border-line">
                <tr>
                  <th className="px-3 py-2 font-medium">Ngày</th>
                  <th className="px-3 py-2 font-medium">Thực thể / Chỉ số</th>
                  <th className="px-3 py-2 font-medium">Giá trị</th>
                  <th className="px-3 py-2 font-medium">Trạng thái</th>
                  <th className="px-3 py-2 font-medium">Lý do / Kênh</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-line">
                {reportsQuery.data.records.map((r) => (
                  <tr key={r.unit_key} className="hover:bg-surface-muted/50">
                    <td className="px-3 py-2 font-mono tabular-nums text-ink-muted">{r.occurred_on || '—'}</td>
                    <td className="px-3 py-2">
                      <div className="font-medium text-ink">{r.entity || '—'}</div>
                      <div className="text-[11px] font-mono text-ink-subtle">{r.metric || r.kind}</div>
                    </td>
                    <td className="px-3 py-2 font-mono tabular-nums font-semibold text-ink">
                      {r.value_number ? `${r.value_number} ${r.value_unit}` : '—'}
                    </td>
                    <td className="px-3 py-2">
                      <StatusBadge tone={dispositionTone(r.disposition)} mono>
                        {r.disposition}
                      </StatusBadge>
                    </td>
                    <td className="px-3 py-2 text-ink-subtle">
                      <div className="flex flex-wrap items-center justify-between gap-2">
                        <span>{r.reason || r.detail || r.channel || '—'}</span>
                        {(r.disposition === 'HELD' || r.disposition === 'QUARANTINED') && (
                          <div className="flex items-center gap-1">
                            <button
                              type="button"
                              disabled={decideMut.isPending}
                              onClick={() => decideMut.mutate({ unitKey: r.unit_key, decision: 'APPLY' })}
                              className="rounded border border-ok/40 bg-ok-soft px-1.5 py-0.5 text-[10px] font-medium text-ok hover:bg-ok-soft cursor-pointer"
                            >
                              Chấp nhận
                            </button>
                            <button
                              type="button"
                              disabled={decideMut.isPending}
                              onClick={() => decideMut.mutate({ unitKey: r.unit_key, decision: 'REJECT' })}
                              className="rounded border border-danger/40 bg-danger-soft px-1.5 py-0.5 text-[10px] font-medium text-danger hover:bg-danger-soft cursor-pointer"
                            >
                              Bác bỏ
                            </button>
                          </div>
                        )}
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>

      <section className="rounded-card border border-line bg-surface shadow-card overflow-hidden">
        <div className="px-4 py-3 border-b border-line flex items-center justify-between">
          <span className="text-sm font-semibold text-ink">Phiếu chênh lệch (Discrepancy Tickets)</span>
          <StatusBadge tone="info" mono>
            {tickets.length} phiếu
          </StatusBadge>
        </div>
        {ticketsQuery.isLoading ? (
          <div className="p-6 text-xs text-ink-subtle">Đang tải phiếu chênh lệch...</div>
        ) : tickets.length === 0 ? (
          <div className="p-6 text-xs text-ink-subtle">Chưa có phiếu chênh lệch nào được mở.</div>
        ) : (
          <div className="divide-y divide-line">
            {tickets.map((t) => (
              <div key={t.id} className="p-3.5 flex flex-wrap items-center justify-between gap-3 text-xs">
                <div className="space-y-0.5">
                  <div className="flex items-center gap-2">
                    <span className="font-mono font-semibold text-ink">{t.id}</span>
                    <StatusBadge tone={t.status === 'OPEN' ? 'warning' : 'success'} mono>
                      {t.status}
                    </StatusBadge>
                    <span className="font-mono text-ink-muted">{t.subject_key} · {t.metric} ({t.day})</span>
                  </div>
                  <div className="text-[11px] font-mono text-ink-subtle">
                    {t.left_metric}={t.left_value}{t.left_unit} vs {t.right_metric}={t.right_value}{t.right_unit} → lệch {t.diff} ({t.formula})
                  </div>
                </div>
                <div className="flex items-center gap-2 shrink-0">
                  <span className="text-[11px] font-mono text-ink-subtle tabular-nums">{t.created_by}</span>
                  {t.status !== 'RESOLVED' && (
                    <button
                      type="button"
                      disabled={resolveMut.isPending}
                      onClick={() => resolveMut.mutate(t.id)}
                      className="inline-flex items-center gap-1 rounded-control border border-ok/40 bg-ok-soft px-2 py-1 text-[11px] font-medium text-ok hover:bg-ok-soft cursor-pointer"
                    >
                      <CheckCircle2 className="h-3 w-3" /> Đóng phiếu
                    </button>
                  )}
                </div>
              </div>
            ))}
          </div>
        )}
      </section>
    </div>
  )
}
