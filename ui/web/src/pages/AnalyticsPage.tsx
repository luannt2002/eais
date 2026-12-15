import { useQuery } from '@tanstack/react-query'
import { BarChart3, Bot, Building2, Cpu, Layers, RefreshCw } from 'lucide-react'
import { useState } from 'react'
import { ApiError, getAnalyticsOverview } from '../api/client'
import { BotDetailAnalyticsView } from '../components/BotDetailAnalyticsView'
import { useSessionStore } from '../store/session'

function fmtMs(ms: number): string {
  if (!ms || ms <= 0) return '0 ms'
  return ms >= 1000 ? `${(ms / 1000).toFixed(2)}s` : `${ms} ms`
}

export function AnalyticsPage() {
  const { baseUrl, token, tenantHint, setTenantHint } = useSessionStore()
  const [days, setDays] = useState(30)
  const [selectedBot, setSelectedBot] = useState<string>('')
  const [workspaceFilter, setWorkspaceFilter] = useState<string>('')

  function openBotDetail(botId: string) {
    setSelectedBot(botId)
    if (botId && botId !== tenantHint) {
      setTenantHint(botId)
    }
  }

  const overviewQuery = useQuery({
    queryKey: ['analytics-overview', baseUrl, days],
    queryFn: () => getAnalyticsOverview({ baseUrl, token, tenantHint }, days),
  })

  const ov = overviewQuery.data
  const filteredBots = (ov?.bots ?? []).filter(
    (b) => !workspaceFilter || b.workspace_id === workspaceFilter,
  )

  return (
    <div className="flex-1 flex flex-col min-h-0">
      <header className="min-h-14 px-4 sm:px-6 py-2.5 border-b border-slate-200 bg-white flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <BarChart3 className="h-4 w-4 text-indigo-600" />
          <h1 className="text-base font-semibold text-slate-900">
            Thống kê vận hành, Hiệu năng &amp; Chi phí (Analytics)
          </h1>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <select
            value={selectedBot}
            onChange={(e) => openBotDetail(e.target.value)}
            aria-label="Chọn Bot để xem chi tiết"
            className="rounded-md border border-slate-200 bg-white px-2.5 py-1 text-xs font-medium text-slate-800"
          >
            <option value="">Toàn cảnh tất cả Bot &amp; Workspace</option>
            {(ov?.bots ?? []).map((b) => (
              <option key={b.tenant_id} value={b.tenant_id}>
                Bot: {b.tenant_id} ({b.workspace_id})
              </option>
            ))}
          </select>
          <select
            value={days}
            onChange={(e) => setDays(Number(e.target.value))}
            aria-label="Khoảng thời gian"
            className="rounded-md border border-slate-200 bg-white px-2.5 py-1 text-xs text-slate-700"
          >
            <option value={1}>24 giờ qua</option>
            <option value={7}>7 ngày qua</option>
            <option value={30}>30 ngày qua</option>
            <option value={90}>90 ngày qua</option>
          </select>
          <button
            type="button"
            onClick={() => void overviewQuery.refetch()}
            className="inline-flex items-center gap-1 rounded-md border border-slate-200 bg-white px-2.5 py-1 text-xs font-medium text-slate-700 hover:bg-slate-50 cursor-pointer"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${overviewQuery.isFetching ? 'animate-spin' : ''}`} />
            Làm mới
          </button>
        </div>
      </header>

      <div className="p-4 sm:p-6 space-y-5">
        {selectedBot ? (
          <BotDetailAnalyticsView
            botId={selectedBot}
            days={days}
            onBack={() => setSelectedBot('')}
          />
        ) : (
          <>
            {overviewQuery.isError && (
              <div className="rounded-md border border-rose-200 bg-rose-50 p-3 text-xs text-rose-800">
                {overviewQuery.error instanceof ApiError
                  ? overviewQuery.error.message
                  : String(overviewQuery.error)}
              </div>
            )}

            {ov && (
              <>
                <div className="grid grid-cols-2 lg:grid-cols-4 gap-3">
                  <div className="rounded-lg border border-slate-200 bg-white p-4">
                    <div className="text-xs text-slate-500 flex items-center gap-1.5">
                      <Building2 className="h-3.5 w-3.5 text-indigo-600" /> Tổng Workspace
                    </div>
                    <div className="text-2xl font-bold text-slate-900 mt-1">
                      {ov.total_workspaces}
                    </div>
                  </div>
                  <div className="rounded-lg border border-slate-200 bg-white p-4">
                    <div className="text-xs text-slate-500 flex items-center gap-1.5">
                      <Bot className="h-3.5 w-3.5 text-emerald-600" /> Tổng số Bot
                    </div>
                    <div className="text-2xl font-bold text-slate-900 mt-1">{ov.total_bots}</div>
                  </div>
                  <div className="rounded-lg border border-slate-200 bg-white p-4">
                    <div className="text-xs text-slate-500 flex items-center gap-1.5">
                      <Layers className="h-3.5 w-3.5 text-sky-600" /> Tổng Request ({days}d)
                    </div>
                    <div className="text-2xl font-bold text-slate-900 mt-1">
                      {ov.total_requests.toLocaleString('vi-VN')}
                    </div>
                  </div>
                  <div className="rounded-lg border border-slate-200 bg-white p-4">
                    <div className="text-xs text-slate-500 flex items-center gap-1.5">
                      <Cpu className="h-3.5 w-3.5 text-violet-600" /> Tổng Token &amp; Chi phí
                    </div>
                    <div className="text-xl font-bold text-slate-900 mt-1">
                      {ov.total_tokens.toLocaleString('vi-VN')}
                    </div>
                    <div className="text-[11px] text-slate-500">
                      Ước tính: ${ov.estimated_cost_usd.toFixed(4)} (≈{' '}
                      {(ov.estimated_cost_vnd ?? 0).toLocaleString('vi-VN')} ₫)
                    </div>
                  </div>
                </div>

                <section className="rounded-lg border border-slate-200 bg-white p-4 space-y-3">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <h2 className="text-xs font-semibold text-slate-900">
                      Thống kê theo Workspace ({ov.workspaces.length})
                    </h2>
                    {workspaceFilter && (
                      <button
                        type="button"
                        onClick={() => setWorkspaceFilter('')}
                        className="text-xs text-indigo-700 hover:underline cursor-pointer"
                      >
                        Bỏ lọc Workspace ({workspaceFilter})
                      </button>
                    )}
                  </div>
                  <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-3">
                    {ov.workspaces.map((ws) => (
                      <button
                        key={ws.workspace_id}
                        type="button"
                        onClick={() =>
                          setWorkspaceFilter((prev) =>
                            prev === ws.workspace_id ? '' : ws.workspace_id,
                          )
                        }
                        className={`text-left rounded-lg border p-3.5 transition-colors cursor-pointer ${
                          workspaceFilter === ws.workspace_id
                            ? 'border-indigo-500 bg-indigo-50/50'
                            : 'border-slate-200 bg-slate-50/50 hover:bg-slate-50'
                        }`}
                      >
                        <div className="flex items-center justify-between">
                          <span className="font-mono text-xs font-semibold text-slate-900">
                            {ws.workspace_id}
                          </span>
                          <span className="rounded bg-white border border-slate-200 px-1.5 py-0.5 text-[10px] font-medium text-slate-600">
                            {ws.bot_count} bot
                          </span>
                        </div>
                        <div className="mt-2 grid grid-cols-3 gap-2 text-[11px] text-slate-600">
                          <div>
                            <div className="text-slate-400">Request</div>
                            <div className="font-semibold text-slate-900">{ws.total_requests}</div>
                          </div>
                          <div>
                            <div className="text-slate-400">Token</div>
                            <div className="font-semibold text-slate-900">
                              {ws.total_tokens.toLocaleString('vi-VN')}
                            </div>
                          </div>
                          <div>
                            <div className="text-slate-400">Chi phí</div>
                            <div className="font-semibold text-slate-900">
                              ${ws.estimated_cost_usd.toFixed(4)}
                            </div>
                          </div>
                        </div>
                      </button>
                    ))}
                  </div>
                </section>

                <section className="rounded-lg border border-slate-200 bg-white p-4 space-y-3">
                  <h2 className="text-xs font-semibold text-slate-900">
                    Bảng thống kê từng Bot ({filteredBots.length}) — Bấm vào Bot để xem chi tiết từng Request
                  </h2>
                  <div className="overflow-x-auto">
                    <table className="w-full text-left text-xs border-collapse">
                      <thead>
                        <tr className="border-b border-slate-200 text-[11px] text-slate-500">
                          <th className="py-2 pr-3 font-medium">Bot / Workspace</th>
                          <th className="py-2 pr-3 font-medium">Tri thức (Docs/Vec)</th>
                          <th className="py-2 pr-3 font-medium">Requests</th>
                          <th className="py-2 pr-3 font-medium">RESOLVED / Chặn</th>
                          <th className="py-2 pr-3 font-medium">Độ trễ (TB / P95)</th>
                          <th className="py-2 pr-3 font-medium">Token (In / Out / Cache)</th>
                          <th className="py-2 pr-3 font-medium">Chi phí</th>
                          <th className="py-2 text-right font-medium">Chi tiết</th>
                        </tr>
                      </thead>
                      <tbody className="divide-y divide-slate-100">
                        {filteredBots.map((b) => (
                          <tr key={b.tenant_id} className="hover:bg-slate-50/70">
                            <td className="py-2.5 pr-3">
                              <div className="font-mono font-semibold text-slate-900">{b.tenant_id}</div>
                              <div className="text-[10px] text-slate-400">{b.workspace_id}</div>
                            </td>
                            <td className="py-2.5 pr-3 font-mono text-[11px] text-slate-700">
                              {b.doc_count} docs · {b.vector_count} vec
                            </td>
                            <td className="py-2.5 pr-3 font-semibold text-slate-900">
                              {b.total_requests}
                            </td>
                            <td className="py-2.5 pr-3 text-[11px]">
                              <span className="text-emerald-700 font-semibold">
                                {b.success_rate_pct.toFixed(1)}%
                              </span>
                              <span className="text-slate-400">
                                {' '}
                                ({b.resolved_count} ok / {b.blocked_count} chặn)
                              </span>
                            </td>
                            <td className="py-2.5 pr-3 font-mono text-[11px] text-slate-700">
                              {fmtMs(b.avg_latency_ms)} / {fmtMs(b.p95_latency_ms)}
                            </td>
                            <td className="py-2.5 pr-3 font-mono text-[11px] text-slate-700">
                              {b.input_tokens.toLocaleString('vi-VN')} /{' '}
                              {b.output_tokens.toLocaleString('vi-VN')} /{' '}
                              {b.cache_read_tokens.toLocaleString('vi-VN')}
                            </td>
                            <td className="py-2.5 pr-3 font-mono text-[11px] text-slate-900">
                              ${b.estimated_cost_usd.toFixed(4)}
                            </td>
                            <td className="py-2.5 text-right">
                              <button
                                type="button"
                                onClick={() => openBotDetail(b.tenant_id)}
                                className="rounded-md bg-slate-900 px-2.5 py-1 text-[11px] font-medium text-white hover:bg-slate-800 cursor-pointer"
                              >
                                Xem chi tiết
                              </button>
                            </td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                </section>
              </>
            )}
          </>
        )}
      </div>
    </div>
  )
}
