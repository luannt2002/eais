import { useMutation, useQuery } from '@tanstack/react-query'
import { Loader2, Radio, Save } from 'lucide-react'
import { useEffect, useState } from 'react'
import { getChannelsConfig, getChannelsStatus, putChannelsConfig } from '../../api/operations'
import { useSessionStore } from '../../store/session'
import { StatusBadge } from '../StatusBadge'

export function ChannelsBridgeCard() {
  const { baseUrl, token, tenantHint } = useSessionStore()
  const cfg = { baseUrl, token, tenantHint }
  const [webhookUrl, setWebhookUrl] = useState('')
  const [sigHeader, setSigHeader] = useState('X-EAIS-Signature')
  const [coalesceMs, setCoalesceMs] = useState(500)
  const [enabled, setEnabled] = useState(true)

  const q = useQuery({
    queryKey: ['channels-status', baseUrl, token, tenantHint],
    queryFn: () => getChannelsStatus(cfg),
    enabled: Boolean(token.trim()),
  })

  const cfgQuery = useQuery({
    queryKey: ['channels-config', baseUrl, token, tenantHint],
    queryFn: () => getChannelsConfig(cfg),
    enabled: Boolean(token.trim()),
  })

  useEffect(() => {
    if (!cfgQuery.data?.config) return
    const c = cfgQuery.data.config
    setWebhookUrl(c.webhook_url)
    setSigHeader(c.signature_header || 'X-EAIS-Signature')
    setCoalesceMs(c.coalesce_ms)
    setEnabled(c.enabled)
  }, [cfgQuery.data])

  const saveMut = useMutation({
    mutationFn: () =>
      putChannelsConfig(cfg, {
        enabled,
        webhook_url: webhookUrl.trim(),
        signature_header: sigHeader.trim() || 'X-EAIS-Signature',
        coalesce_ms: coalesceMs,
        channels: q.data?.supported_channels ?? ['web', 'webhook', 'messaging', 'callback'],
      }),
    onSuccess: () => void cfgQuery.refetch(),
  })

  return (
    <section className="rounded-card border border-line bg-surface p-4 shadow-card space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2 text-xs font-semibold text-ink">
          <Radio className="h-4 w-4 text-accent" />
          Cầu Kênh Chat &amp; Webhook (ChatBridge · P7.2)
        </div>
        {q.data && (
          <StatusBadge tone="success" mono>
            SSRF Media Guard: {q.data.ssrf_media_guard ? 'ON' : 'OFF'}
          </StatusBadge>
        )}
      </div>
      {q.data ? (
        <div className="space-y-3">
          <div className="grid grid-cols-1 sm:grid-cols-3 gap-2 text-xs">
            <div className="rounded-control border border-line bg-surface-muted/50 p-2.5">
              <div className="text-[11px] text-ink-subtle">Kênh hỗ trợ</div>
              <div className="font-mono text-ink mt-0.5">{q.data.supported_channels.join(', ')}</div>
            </div>
            <div className="rounded-control border border-line bg-surface-muted/50 p-2.5">
              <div className="text-[11px] text-ink-subtle">Cửa sổ ngữ cảnh &amp; Coalescer</div>
              <div className="font-mono text-ink mt-0.5">
                {q.data.room_context_window} msg · Coalescer {q.data.message_coalescer_ok ? 'READY' : 'OFF'}
              </div>
            </div>
            <div className="rounded-control border border-line bg-surface-muted/50 p-2.5">
              <div className="text-[11px] text-ink-subtle">Endpoints vào</div>
              <div className="font-mono text-ink mt-0.5">
                {q.data.webhook_endpoint} · {q.data.stream_endpoint}
              </div>
            </div>
          </div>

          <div className="rounded-control border border-line bg-surface-muted/30 p-3 space-y-2 text-xs">
            <div className="font-semibold text-ink">Cấu hình Webhook &amp; Gộp tin liên tiếp (Lưu theo Tenant)</div>
            <div className="grid grid-cols-1 sm:grid-cols-3 gap-2">
              <input
                type="text"
                value={webhookUrl}
                onChange={(e) => setWebhookUrl(e.target.value)}
                placeholder="https://hooks.company.vn/eais-callback"
                className="rounded-control border border-line bg-surface px-2.5 py-1.5 font-mono text-xs text-ink"
              />
              <input
                type="text"
                value={sigHeader}
                onChange={(e) => setSigHeader(e.target.value)}
                placeholder="X-EAIS-Signature"
                className="rounded-control border border-line bg-surface px-2.5 py-1.5 font-mono text-xs text-ink"
              />
              <div className="flex items-center gap-2">
                <input
                  type="number"
                  min={0}
                  max={5000}
                  value={coalesceMs}
                  onChange={(e) => setCoalesceMs(Number(e.target.value) || 0)}
                  className="w-24 rounded-control border border-line bg-surface px-2 py-1.5 font-mono text-xs text-ink"
                />
                <span className="text-[11px] text-ink-subtle">ms</span>
                <label className="inline-flex items-center gap-1 text-[11px] text-ink cursor-pointer">
                  <input type="checkbox" checked={enabled} onChange={(e) => setEnabled(e.target.checked)} />
                  Bật
                </label>
                <button
                  type="button"
                  disabled={saveMut.isPending}
                  onClick={() => saveMut.mutate()}
                  className="ml-auto inline-flex items-center gap-1 rounded-control bg-accent px-2.5 py-1.5 text-xs font-medium text-white hover:opacity-90 disabled:opacity-50 cursor-pointer"
                >
                  {saveMut.isPending ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Save className="h-3.5 w-3.5" />}
                  Lưu kênh
                </button>
              </div>
            </div>
            {saveMut.data && (
              <div className="text-[11px] text-emerald-700 font-medium">
                Đã lưu cấu hình kênh vào phiên bản cấu hình v{saveMut.data.version} &amp; ghi Chuỗi Audit SHA-256.
              </div>
            )}
          </div>
        </div>
      ) : (
        <div className="text-xs text-ink-subtle">Đang tải trạng thái cầu kênh...</div>
      )}
    </section>
  )
}
