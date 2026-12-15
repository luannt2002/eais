import { useMutation, useQuery } from '@tanstack/react-query'
import { Coins, Save } from 'lucide-react'
import { useState } from 'react'
import { getModelPricing, putModelPricing } from '../../api/governance'
import { useSessionStore } from '../../store/session'

export function ModelPricingCard() {
  const { baseUrl, token, tenantHint } = useSessionStore()
  const cfg = { baseUrl, token, tenantHint }
  const [modelId, setModelId] = useState('')
  const [inUsd, setInUsd] = useState('0.15')
  const [outUsd, setOutUsd] = useState('0.60')
  const [fxVnd, setFxVnd] = useState('25500')
  const [msg, setMsg] = useState<string | null>(null)

  const q = useQuery({
    queryKey: ['model-pricing', baseUrl, token, tenantHint],
    queryFn: () => getModelPricing(cfg),
    enabled: Boolean(token.trim()),
  })

  const saveMut = useMutation({
    mutationFn: () =>
      putModelPricing(cfg, {
        model_id: modelId.trim(),
        input_per_1m_usd: Number(inUsd) || 0,
        output_per_1m_usd: Number(outUsd) || 0,
        cache_read_per_1m_usd: Number(inUsd) ? Number((Number(inUsd) * 0.1).toFixed(4)) : 0,
        fx_vnd_usd: Number(fxVnd) || 25500,
      }),
    onSuccess: () => {
      setMsg('Đã lưu đơn giá model vào PostgreSQL và áp dụng ngay cho Analytics.')
      setModelId('')
      void q.refetch()
    },
    onError: (err) => setMsg(err instanceof Error ? err.message : String(err)),
  })

  const items = q.data?.items ?? []

  return (
    <section className="rounded-card border border-line bg-surface p-5 space-y-4">
      <div className="flex items-center gap-2">
        <Coins className="h-4 w-4 text-ink-muted" />
        <h3 className="text-sm font-semibold text-ink">Bảng giá Model động (USD / 1M Token &amp; Tỷ giá VND)</h3>
      </div>

      <div className="grid grid-cols-1 sm:grid-cols-6 gap-2 items-end">
        <label className="sm:col-span-2 text-xs text-ink-muted space-y-1">
          <span>Model ID</span>
          <input
            value={modelId}
            onChange={(e) => setModelId(e.target.value)}
            placeholder="provider/model-id"
            className="w-full rounded-control border border-line bg-surface px-2.5 py-1.5 text-xs text-ink"
          />
        </label>
        <label className="text-xs text-ink-muted space-y-1">
          <span>Input $/1M</span>
          <input
            type="number"
            step="0.01"
            value={inUsd}
            onChange={(e) => setInUsd(e.target.value)}
            className="w-full rounded-control border border-line bg-surface px-2 py-1.5 text-xs text-ink"
          />
        </label>
        <label className="text-xs text-ink-muted space-y-1">
          <span>Output $/1M</span>
          <input
            type="number"
            step="0.01"
            value={outUsd}
            onChange={(e) => setOutUsd(e.target.value)}
            className="w-full rounded-control border border-line bg-surface px-2 py-1.5 text-xs text-ink"
          />
        </label>
        <label className="text-xs text-ink-muted space-y-1">
          <span>Tỷ giá VND</span>
          <input
            type="number"
            step="100"
            value={fxVnd}
            onChange={(e) => setFxVnd(e.target.value)}
            className="w-full rounded-control border border-line bg-surface px-2 py-1.5 text-xs text-ink"
          />
        </label>
        <button
          type="button"
          disabled={!modelId.trim() || saveMut.isPending}
          onClick={() => saveMut.mutate()}
          className="inline-flex items-center justify-center gap-1 rounded-control bg-slate-900 px-3 py-1.5 text-xs font-medium text-white hover:bg-slate-800 disabled:opacity-50 cursor-pointer"
        >
          <Save className="h-3.5 w-3.5" />
          Lưu giá
        </button>
      </div>

      {msg && <p className="text-xs text-emerald-700">{msg}</p>}

      {items.length > 0 && (
        <div className="overflow-x-auto">
          <table className="w-full text-xs text-left border-collapse">
            <thead>
              <tr className="border-b border-line text-ink-muted">
                <th className="py-1.5 pr-3 font-medium">Model</th>
                <th className="py-1.5 pr-3 font-medium">Input ($/1M)</th>
                <th className="py-1.5 pr-3 font-medium">Output ($/1M)</th>
                <th className="py-1.5 pr-3 font-medium">Cache ($/1M)</th>
                <th className="py-1.5 font-medium">FX VND/USD</th>
              </tr>
            </thead>
            <tbody>
              {items.map((p) => (
                <tr key={p.model_id} className="border-b border-line/60 last:border-0">
                  <td className="py-1.5 pr-3 font-mono text-ink">{p.model_id}</td>
                  <td className="py-1.5 pr-3 text-ink">{p.input_per_1m_usd}</td>
                  <td className="py-1.5 pr-3 text-ink">{p.output_per_1m_usd}</td>
                  <td className="py-1.5 pr-3 text-ink">{p.cache_read_per_1m_usd}</td>
                  <td className="py-1.5 text-ink">{p.fx_vnd_usd.toLocaleString('vi-VN')} ₫</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  )
}
