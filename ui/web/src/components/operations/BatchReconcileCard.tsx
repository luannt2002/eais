import { useMutation } from '@tanstack/react-query'
import { FileSpreadsheet } from 'lucide-react'
import { useState } from 'react'
import { ApiError } from '../../api/client'
import { type BatchEntry, postReconcileBatch } from '../../api/operations'
import { useSessionStore } from '../../store/session'
import { StatusBadge } from '../StatusBadge'

function parseCsvEntries(raw: string): BatchEntry[] {
  const out: BatchEntry[] = []
  for (const line of raw.split(/\r?\n/)) {
    const trimmed = line.trim()
    if (!trimmed) continue
    const [refId, amount, date] = trimmed.split(/[,\t;]/).map((p) => p.trim())
    if (!refId || !amount) continue
    const lower = refId.toLowerCase()
    if (lower === 'ref_id' || lower === 'ma_chung_tu') continue
    out.push({ ref_id: refId, amount, date: date || undefined })
  }
  return out
}

const KIND_LABEL: Record<string, { text: string; tone: 'warning' | 'danger' }> = {
  amount_mismatch: { text: 'Lệch số tiền', tone: 'warning' },
  missing_in_left: { text: 'Thiếu bên Sổ cái', tone: 'danger' },
  missing_in_right: { text: 'Thiếu bên Sao kê', tone: 'danger' },
}

export function BatchReconcileCard() {
  const { baseUrl, token, tenantHint } = useSessionStore()
  const cfg = { baseUrl, token, tenantHint }
  const [leftCsv, setLeftCsv] = useState('')
  const [rightCsv, setRightCsv] = useState('')
  const [tolerance, setTolerance] = useState('')
  const [unit, setUnit] = useState('')

  const mut = useMutation({
    mutationFn: () =>
      postReconcileBatch(cfg, {
        left: parseCsvEntries(leftCsv),
        right: parseCsvEntries(rightCsv),
        tolerance,
        unit,
      }),
  })

  return (
    <section className="rounded-card border border-line bg-surface p-4 shadow-card space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2 text-xs font-semibold text-ink">
          <FileSpreadsheet className="h-4 w-4 text-accent shrink-0" />
          <span>
            Đối soát Hàng loạt theo Mã chứng từ (<code className="font-mono">CSV · *big.Rat</code>)
          </span>
        </div>
        <div className="flex items-center gap-2 text-xs">
          <label className="text-ink-subtle">
            Dung sai:
            <input
              type="text"
              value={tolerance}
              onChange={(e) => setTolerance(e.target.value)}
              placeholder="0"
              className="ml-1 w-20 rounded border border-line bg-surface px-2 py-1 font-mono text-ink"
            />
          </label>
          <label className="text-ink-subtle">
            Đơn vị:
            <input
              type="text"
              value={unit}
              onChange={(e) => setUnit(e.target.value)}
              placeholder="vd: VND"
              className="ml-1 w-20 rounded border border-line bg-surface px-2 py-1 font-mono text-ink"
            />
          </label>
          <button
            type="button"
            disabled={mut.isPending || !leftCsv.trim() || !rightCsv.trim()}
            onClick={() => mut.mutate()}
            className="rounded-control bg-ink px-3 py-1.5 text-xs font-medium text-surface hover:opacity-90 disabled:opacity-50 cursor-pointer"
          >
            {mut.isPending ? 'Đang đối soát...' : 'Đối soát bảng'}
          </button>
        </div>
      </div>

      <div className="grid grid-cols-1 md:grid-cols-2 gap-3 text-xs">
        <label className="space-y-1">
          <span className="font-medium text-ink-muted">Sổ kế toán / Nguồn trái (`ref_id,amount`)</span>
          <textarea
            rows={4}
            value={leftCsv}
            onChange={(e) => setLeftCsv(e.target.value)}
            placeholder="Mỗi dòng 1 mục: ma_chung_tu,so_tien"
            className="w-full rounded border border-line bg-surface px-2.5 py-2 font-mono text-xs text-ink placeholder:text-ink-subtle"
          />
        </label>
        <label className="space-y-1">
          <span className="font-medium text-ink-muted">Sao kê ngân hàng / Nguồn phải (`ref_id,amount`)</span>
          <textarea
            rows={4}
            value={rightCsv}
            onChange={(e) => setRightCsv(e.target.value)}
            placeholder="Mỗi dòng 1 mục: ma_chung_tu,so_tien"
            className="w-full rounded border border-line bg-surface px-2.5 py-2 font-mono text-xs text-ink placeholder:text-ink-subtle"
          />
        </label>
      </div>

      {mut.isError && (
        <div className="rounded border border-danger/30 bg-danger-soft px-3 py-2 text-xs text-danger">
          {mut.error instanceof ApiError ? mut.error.message : 'Lỗi khi chạy đối soát hàng loạt'}
        </div>
      )}

      {mut.data && (
        <div className="space-y-2.5 pt-1">
          <div className="flex flex-wrap items-center gap-3 text-xs">
            <StatusBadge tone={mut.data.balanced ? 'success' : 'warning'} mono>
              {mut.data.balanced ? 'BALANCED' : `${mut.data.mismatches.length} LỆCH`}
            </StatusBadge>
            <span className="font-mono text-ink-muted">Khớp: {mut.data.matched}</span>
            <span className="font-mono text-ink-muted">Tổng trái: {mut.data.total_left_sum} {unit}</span>
            <span className="font-mono text-ink-muted">Tổng phải: {mut.data.total_right_sum} {unit}</span>
            <span className="font-mono text-ink-muted">Tổng |Δ|: {mut.data.total_abs_diff} {unit}</span>
          </div>

          {mut.data.mismatches.length > 0 && (
            <div className="overflow-x-auto rounded border border-line">
              <table className="w-full text-left text-xs">
                <thead className="bg-surface-muted text-ink-subtle">
                  <tr>
                    <th className="px-3 py-1.5 font-medium">Mã chứng từ</th>
                    <th className="px-3 py-1.5 font-medium">Nguồn trái</th>
                    <th className="px-3 py-1.5 font-medium">Nguồn phải</th>
                    <th className="px-3 py-1.5 font-medium">Chênh lệch</th>
                    <th className="px-3 py-1.5 font-medium">Phân loại</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-line font-mono">
                  {mut.data.mismatches.map((m) => {
                    const meta = KIND_LABEL[m.kind] ?? { text: m.kind, tone: 'warning' as const }
                    return (
                      <tr key={m.ref_id}>
                        <td className="px-3 py-1.5 font-medium text-ink">{m.ref_id}</td>
                        <td className="px-3 py-1.5 text-ink-muted">{m.left_amount}</td>
                        <td className="px-3 py-1.5 text-ink-muted">{m.right_amount}</td>
                        <td className="px-3 py-1.5 text-ink">{m.diff}</td>
                        <td className="px-3 py-1.5">
                          <StatusBadge tone={meta.tone}>{meta.text}</StatusBadge>
                        </td>
                      </tr>
                    )
                  })}
                </tbody>
              </table>
            </div>
          )}
        </div>
      )}
    </section>
  )
}
