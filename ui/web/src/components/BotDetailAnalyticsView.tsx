import { useQuery } from '@tanstack/react-query'
import { ArrowLeft, Clock, Cpu, Database, Filter, Radar, Search } from 'lucide-react'
import { useState } from 'react'
import {
  ApiError,
  getBotDetailAnalytics,
  getBotHourlyTimeline,
  getBotKnowledgeGaps,
  getTenantQuota,
  type HourlyBucket,
} from '../api/client'
import { useSessionStore } from '../store/session'
import { StatusBadge, toneForOutcome } from './StatusBadge'
import { TraceXRayDrawer } from './TraceXRayDrawer'
import { HourlyTimelineChart } from './ui/HourlyTimelineChart'
import { KnowledgeGapsPanel } from './ui/KnowledgeGapsPanel'
import { StageLatencyPanel } from './ui/StageLatencyPanel'

function fmtMs(ms: number): string {
  if (!ms || ms <= 0) return '0 ms'
  return ms >= 1000 ? `${(ms / 1000).toFixed(2)}s` : `${ms} ms`
}

function fmtUsd(usd: number): string {
  if (!usd || usd <= 0) return '$0.00'
  return `$${usd.toFixed(4)}`
}

export function BotDetailAnalyticsView({
  botId,
  days,
  onBack,
}: {
  botId: string
  days: number
  onBack: () => void
}) {
  const { baseUrl, token } = useSessionStore()
  const [outcome, setOutcome] = useState('')
  const [route, setRoute] = useState('')
  const [principal, setPrincipal] = useState('')
  const [search, setSearch] = useState('')
  const [xrayTraceId, setXrayTraceId] = useState<string | null>(null)
  const [timelineDate, setTimelineDate] = useState(() => new Date().toISOString().slice(0, 10))
  const [selectedHour, setSelectedHour] = useState<HourlyBucket | null>(null)
  const localTz = Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC'

  const cfg = { baseUrl, token, tenantHint: botId }

  const detailQuery = useQuery({
    queryKey: [
      'analytics-bot-detail',
      botId,
      days,
      selectedHour?.start ?? '',
      selectedHour?.end ?? '',
      outcome,
      route,
      principal,
      search,
    ],
    queryFn: () =>
      getBotDetailAnalytics(cfg, {
        days,
        from: selectedHour?.start,
        to: selectedHour?.end,
        outcome,
        route,
        principal,
        q: search.trim(),
        limit: 100,
      }),
  })

  const timelineQuery = useQuery({
    queryKey: ['analytics-bot-timeline', botId, timelineDate, localTz],
    queryFn: () => getBotHourlyTimeline(cfg, timelineDate, localTz),
  })

  const gapsQuery = useQuery({
    queryKey: ['analytics-bot-gaps', botId, days],
    queryFn: () => getBotKnowledgeGaps(cfg, days, 12),
  })

  const quotaQuery = useQuery({
    queryKey: ['analytics-quota', botId],
    queryFn: () => getTenantQuota(cfg),
  })

  const d = detailQuery.data

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <button
            type="button"
            onClick={onBack}
            className="inline-flex items-center gap-1 rounded-md border border-line bg-surface px-2.5 py-1.5 text-xs font-medium text-ink-muted hover:bg-surface-muted cursor-pointer"
          >
            <ArrowLeft className="h-3.5 w-3.5" /> Toàn cảnh Workspace
          </button>
          <h2 className="text-sm font-semibold text-ink">
            Thống kê chi tiết Bot: <span className="font-mono text-accent">{botId}</span>
          </h2>
        </div>
        {d && (
          <span className="text-xs text-ink-subtle">
            Kho dữ liệu: <strong>{d.summary.doc_count}</strong> tài liệu ·{' '}
            <strong>{d.summary.vector_count}</strong> vector
          </span>
        )}
      </div>

      {detailQuery.isError && (
        <div className="rounded-md border border-danger/30 bg-danger-soft p-3 text-xs text-danger">
          {detailQuery.error instanceof ApiError
            ? detailQuery.error.message
            : String(detailQuery.error)}
        </div>
      )}

      {d && (
        <>
          <div className="grid grid-cols-2 lg:grid-cols-6 gap-3">
            <div className="rounded-lg border border-line bg-surface p-3.5">
              <div className="text-[11px] text-ink-subtle">Tổng Request</div>
              <div className="text-xl font-bold text-ink mt-0.5">
                {d.summary.total_requests.toLocaleString('vi-VN')}
              </div>
            </div>
            <div className="rounded-lg border border-ok/30 bg-ok-soft/50 p-3.5">
              <div className="text-[11px] text-ok">Thành công (RESOLVED)</div>
              <div className="text-xl font-bold text-ok mt-0.5">
                {d.summary.success_rate_pct.toFixed(1)}%
              </div>
              <div className="text-[10px] text-ok">{d.summary.resolved_count} lượt</div>
            </div>
            <div className="rounded-lg border border-warn/30 bg-warn-soft p-3.5">
              <div className="text-[11px] text-warn">Bị chặn / Từ chối</div>
              <div className="text-xl font-bold text-warn mt-0.5">{d.summary.blocked_count}</div>
              <div className="text-[10px] text-danger">Lỗi S9/Hệ thống: {d.summary.system_fail_count}</div>
            </div>
            <div className="rounded-lg border border-line bg-surface p-3.5">
              <div className="text-[11px] text-ink-subtle flex items-center gap-1">
                <Clock className="h-3 w-3" /> Độ trễ TB / P95
              </div>
              <div className="text-base font-bold text-ink mt-1">
                {fmtMs(d.summary.avg_latency_ms)} / {fmtMs(d.summary.p95_latency_ms)}
              </div>
            </div>
            <div className="rounded-lg border border-line bg-surface p-3.5">
              <div className="text-[11px] text-ink-subtle flex items-center gap-1">
                <Cpu className="h-3 w-3" /> Token (In / Out)
              </div>
              <div className="text-sm font-bold text-ink mt-1">
                {d.summary.input_tokens.toLocaleString('vi-VN')} /{' '}
                {d.summary.output_tokens.toLocaleString('vi-VN')}
              </div>
              <div className="text-[10px] text-accent">
                Cache Read: {d.summary.cache_read_tokens.toLocaleString('vi-VN')}
              </div>
            </div>
            <div className="rounded-lg border border-line bg-surface p-3.5">
              <div className="text-[11px] text-ink-subtle flex items-center gap-1">
                <Database className="h-3 w-3" /> Chi phí ước tính
              </div>
              <div className="text-xl font-bold text-ink mt-0.5">
                {fmtUsd(d.summary.estimated_cost_usd)}
              </div>
              <div className="text-[11px] font-medium text-accent">
                ≈ {(d.summary.estimated_cost_vnd ?? 0).toLocaleString('vi-VN')} ₫
              </div>
              <div className="text-[10px] text-ink-subtle">Tỷ giá quy đổi 25.500 ₫/USD</div>
            </div>
          </div>

          <StageLatencyPanel
            breakdown={d.latency_breakdown}
            byOutcome={d.by_outcome}
            byRoute={d.by_route}
            selectedOutcome={outcome}
            selectedRoute={route}
            onToggleOutcome={(k) => setOutcome((prev) => (prev === k ? '' : k))}
            onToggleRoute={(k) => setRoute((prev) => (prev === k ? '' : k))}
          />

          {quotaQuery.data && (
            <div className="rounded-card border border-line bg-surface px-4 py-3 shadow-card flex flex-wrap items-center justify-between gap-2 text-xs">
              <div className="flex flex-wrap items-center gap-2">
                <span className="font-semibold text-ink">Hạn mức tháng ({quotaQuery.data.period}):</span>
                <span className="font-mono tabular-nums text-ink">
                  {quotaQuery.data.used.toLocaleString('vi-VN')} /{' '}
                  {quotaQuery.data.monthly_quota > 0
                    ? quotaQuery.data.monthly_quota.toLocaleString('vi-VN')
                    : 'Không giới hạn'}
                </span>
                {quotaQuery.data.blocked > 0 && (
                  <StatusBadge tone="danger" mono>
                    Chặn vượt hạn mức: {quotaQuery.data.blocked}
                  </StatusBadge>
                )}
              </div>
              <span className="text-[11px] font-mono tabular-nums text-ink-subtle">
                Số dư ví: {quotaQuery.data.wallet_balance.toLocaleString('vi-VN')}
              </span>
            </div>
          )}

          <HourlyTimelineChart
            date={timelineDate}
            onChangeDate={setTimelineDate}
            data={timelineQuery.data}
            isLoading={timelineQuery.isLoading}
            error={
              timelineQuery.isError
                ? timelineQuery.error instanceof ApiError
                  ? timelineQuery.error.message
                  : 'Không thể tải biểu đồ giờ'
                : null
            }
            onRetry={() => void timelineQuery.refetch()}
            selectedBucket={selectedHour}
            onSelectBucket={setSelectedHour}
          />

          <KnowledgeGapsPanel
            gaps={gapsQuery.data?.gaps ?? []}
            isLoading={gapsQuery.isLoading}
            error={
              gapsQuery.isError
                ? gapsQuery.error instanceof ApiError
                  ? gapsQuery.error.message
                  : 'Không thể tải khoảng trống tri thức'
                : null
            }
            onInspectTrace={setXrayTraceId}
          />

          <section className="rounded-lg border border-line bg-surface p-4 space-y-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <h3 className="text-xs font-semibold text-ink flex items-center gap-1.5">
                <Filter className="h-3.5 w-3.5 text-ink-subtle" />
                Danh sách chi tiết từng Request ({d.requests.length} bản ghi gần nhất)
              </h3>
              <div className="flex flex-wrap items-center gap-2">
                <div className="relative">
                  <Search className="h-3.5 w-3.5 text-ink-subtle absolute left-2.5 top-2" />
                  <input
                    type="text"
                    value={search}
                    onChange={(e) => setSearch(e.target.value)}
                    placeholder="Tìm câu hỏi / trace_id..."
                    className="rounded-md border border-line bg-surface-muted pl-8 pr-2.5 py-1 text-xs focus:border-ink focus:bg-surface focus:outline-none"
                  />
                </div>
                <select
                  value={outcome}
                  onChange={(e) => setOutcome(e.target.value)}
                  className="rounded-md border border-line bg-surface px-2 py-1 text-xs"
                >
                  <option value="">Tất cả trạng thái</option>
                  <option value="RESOLVED">RESOLVED</option>
                  <option value="OUT_OF_SCOPE">OUT_OF_SCOPE</option>
                  <option value="INSUFFICIENT_EVIDENCE">INSUFFICIENT_EVIDENCE</option>
                  <option value="SYSTEM_FAILURE">SYSTEM_FAILURE</option>
                  <option value="CLARIFICATION_REQUIRED">CLARIFICATION_REQUIRED</option>
                  <option value="DENIED">DENIED</option>
                </select>
                <select
                  value={route}
                  onChange={(e) => setRoute(e.target.value)}
                  className="rounded-md border border-line bg-surface px-2 py-1 text-xs"
                >
                  <option value="">Tất cả luồng</option>
                  <option value="RAG">RAG</option>
                  <option value="REJECT">REJECT</option>
                  <option value="CLARIFICATION">CLARIFICATION</option>
                  <option value="SQL">SQL</option>
                  <option value="HYBRID">HYBRID</option>
                </select>
                <select
                  value={principal}
                  onChange={(e) => setPrincipal(e.target.value)}
                  className="rounded-md border border-line bg-surface px-2 py-1 text-xs"
                >
                  <option value="">Tất cả người dùng</option>
                  {d.principals.map((p) => (
                    <option key={p} value={p}>
                      {p}
                    </option>
                  ))}
                </select>
              </div>
            </div>

            <div className="overflow-x-auto">
              <table className="w-full text-left text-xs border-collapse">
                <thead>
                  <tr className="border-b border-line text-[11px] text-ink-subtle">
                    <th className="py-2 pr-3 font-medium">Thời gian / User</th>
                    <th className="py-2 pr-3 font-medium">Câu hỏi</th>
                    <th className="py-2 pr-3 font-medium">Trạng thái / Luồng</th>
                    <th className="py-2 pr-3 font-medium">Thời gian (Tổng | S6/7 | S8)</th>
                    <th className="py-2 pr-3 font-medium">Token (In/Out)</th>
                    <th className="py-2 text-right font-medium">X-Ray</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-line">
                  {d.requests.map((r) => (
                    <tr key={r.trace_id} className="hover:bg-surface-muted/60">
                      <td className="py-2 pr-3 whitespace-nowrap">
                        <div className="text-[11px] text-ink-muted">
                          {new Date(r.asked_at).toLocaleString('vi-VN')}
                        </div>
                        <div className="font-mono text-[10px] text-ink-subtle">{r.principal_id}</div>
                      </td>
                      <td className="py-2 pr-3 max-w-xs">
                        <div className="text-ink truncate" title={r.question}>
                          {r.question}
                        </div>
                        <div className="font-mono text-[10px] text-ink-subtle">{r.trace_id.slice(0, 8)}</div>
                      </td>
                      <td className="py-2 pr-3 whitespace-nowrap">
                        <div className="flex items-center gap-1">
                          <StatusBadge tone={toneForOutcome(r.outcome)}>{r.outcome}</StatusBadge>
                          <span className="font-mono text-[10px] text-ink-subtle">{r.route}</span>
                        </div>
                      </td>
                      <td className="py-2 pr-3 whitespace-nowrap font-mono text-[11px] text-ink-muted">
                        <strong>{fmtMs(r.total_ms)}</strong>
                        <span className="text-ink-subtle">
                          {' '}
                          | {fmtMs(r.retrieve_ms)} | {fmtMs(r.generate_ms)}
                        </span>
                      </td>
                      <td className="py-2 pr-3 whitespace-nowrap font-mono text-[11px] text-ink-muted">
                        {r.input_tokens.toLocaleString('vi-VN')} / {r.output_tokens.toLocaleString('vi-VN')}
                      </td>
                      <td className="py-2 text-right whitespace-nowrap">
                        <button
                          type="button"
                          onClick={() => setXrayTraceId(r.trace_id)}
                          className="inline-flex items-center gap-1 rounded border border-accent/30 bg-accent-soft px-2 py-0.5 text-[11px] font-medium text-accent hover:bg-accent-soft cursor-pointer"
                        >
                          <Radar className="h-3 w-3" /> Soi
                        </button>
                      </td>
                    </tr>
                  ))}
                  {d.requests.length === 0 && (
                    <tr>
                      <td colSpan={6} className="py-6 text-center text-ink-subtle">
                        Không có request nào khớp bộ lọc hiện tại.
                      </td>
                    </tr>
                  )}
                </tbody>
              </table>
            </div>
          </section>
        </>
      )}

      {xrayTraceId && <TraceXRayDrawer traceId={xrayTraceId} onClose={() => setXrayTraceId(null)} />}
    </div>
  )
}
