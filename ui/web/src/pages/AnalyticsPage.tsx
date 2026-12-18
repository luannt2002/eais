import { useQuery } from '@tanstack/react-query'
import { BarChart3, Bot, Building2, Cpu, Layers, RefreshCw } from 'lucide-react'
import { useMemo, useState } from 'react'
import { ApiError, getAnalyticsOverview } from '../api/client'
import { BotDetailAnalyticsView } from '../components/BotDetailAnalyticsView'
import { Button } from '../components/ui/Button'
import { EmptyState } from '../components/ui/EmptyState'
import { InlineAlert } from '../components/ui/InlineAlert'
import { PageHeader } from '../components/ui/PageHeader'
import { ListSearchBar, PaginationBar, useClientPagination } from '../components/ui/PaginationBar'
import { SectionCard } from '../components/ui/SectionCard'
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
  const [botSearch, setBotSearch] = useState('')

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
  const filteredBots = useMemo(() => {
    const q = botSearch.trim().toLowerCase()
    return (ov?.bots ?? []).filter((b) => {
      if (workspaceFilter && b.workspace_id !== workspaceFilter) return false
      if (!q) return true
      return (
        b.tenant_id.toLowerCase().includes(q) ||
        b.workspace_id.toLowerCase().includes(q)
      )
    })
  }, [ov?.bots, workspaceFilter, botSearch])

  const botPager = useClientPagination(filteredBots, 10)

  return (
    <div className="flex-1 flex flex-col min-h-0">
      <PageHeader
        icon={BarChart3}
        title="Thống kê vận hành & Chi phí"
        subtitle="Theo dõi lưu lượng truy vấn, độ trễ P95 và chi phí token theo từng Bot / Workspace."
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <select
              value={selectedBot}
              onChange={(e) => openBotDetail(e.target.value)}
              aria-label="Chọn Bot để xem chi tiết"
              className="h-8 rounded-control border border-line bg-surface px-2.5 text-xs font-medium text-ink focus:border-ink focus:outline-none"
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
              className="h-8 rounded-control border border-line bg-surface px-2.5 text-xs text-ink-muted focus:border-ink focus:outline-none"
            >
              <option value={1}>24 giờ qua</option>
              <option value={7}>7 ngày qua</option>
              <option value={30}>30 ngày qua</option>
              <option value={90}>90 ngày qua</option>
            </select>
            <Button
              variant="secondary"
              size="sm"
              loading={overviewQuery.isFetching}
              icon={<RefreshCw className="h-3.5 w-3.5" />}
              onClick={() => void overviewQuery.refetch()}
            >
              Làm mới
            </Button>
          </div>
        }
      />

      <div className="flex-1 overflow-y-auto p-4 sm:p-6">
        <div className="max-w-6xl mx-auto space-y-6">
          {selectedBot ? (
            <BotDetailAnalyticsView
              botId={selectedBot}
              days={days}
              onBack={() => setSelectedBot('')}
            />
          ) : (
            <>
              {overviewQuery.isError && (
                <InlineAlert tone="danger">
                  {overviewQuery.error instanceof ApiError
                    ? overviewQuery.error.message
                    : String(overviewQuery.error)}
                </InlineAlert>
              )}

              {ov && (
                <>
                  <div className="grid grid-cols-2 lg:grid-cols-4 gap-4">
                    <div className="rounded-card border border-line bg-surface p-4 shadow-card">
                      <div className="text-xs text-ink-subtle flex items-center gap-1.5">
                        <Building2 className="h-3.5 w-3.5 text-accent" /> Tổng Workspace
                      </div>
                      <div className="text-2xl font-bold text-ink mt-1 tabular-nums">
                        {ov.total_workspaces}
                      </div>
                    </div>
                    <div className="rounded-card border border-line bg-surface p-4 shadow-card">
                      <div className="text-xs text-ink-subtle flex items-center gap-1.5">
                        <Bot className="h-3.5 w-3.5 text-ok" /> Tổng số Bot
                      </div>
                      <div className="text-2xl font-bold text-ink mt-1 tabular-nums">{ov.total_bots}</div>
                    </div>
                    <div className="rounded-card border border-line bg-surface p-4 shadow-card">
                      <div className="text-xs text-ink-subtle flex items-center gap-1.5">
                        <Layers className="h-3.5 w-3.5 text-accent" /> Tổng Request ({days}d)
                      </div>
                      <div className="text-2xl font-bold text-ink mt-1 tabular-nums">
                        {ov.total_requests.toLocaleString('vi-VN')}
                      </div>
                    </div>
                    <div className="rounded-card border border-line bg-surface p-4 shadow-card">
                      <div className="text-xs text-ink-subtle flex items-center gap-1.5">
                        <Cpu className="h-3.5 w-3.5 text-brand" /> Tổng Token &amp; Chi phí
                      </div>
                      <div className="text-xl font-bold text-ink mt-1 tabular-nums">
                        {ov.total_tokens.toLocaleString('vi-VN')}
                      </div>
                      <div className="text-[11px] text-ink-subtle tabular-nums">
                        Ước tính: ${ov.estimated_cost_usd.toFixed(4)}{' '}
                        <span className="whitespace-nowrap">
                          (≈ {(ov.estimated_cost_vnd ?? 0).toLocaleString('vi-VN')} ₫)
                        </span>
                      </div>
                    </div>
                  </div>

                  <SectionCard
                    icon={Building2}
                    title={`Thống kê theo Workspace (${ov.workspaces.length})`}
                    description="Nhấn vào một Workspace để lọc nhanh bảng Bot bên dưới."
                    actions={
                      workspaceFilter ? (
                        <Button
                          variant="ghost"
                          size="sm"
                          onClick={() => {
                            setWorkspaceFilter('')
                            botPager.resetPage()
                          }}
                        >
                          Bỏ lọc ({workspaceFilter})
                        </Button>
                      ) : undefined
                    }
                  >
                    <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-3 max-h-72 overflow-y-auto pr-1">
                      {ov.workspaces.map((ws) => (
                        <button
                          key={ws.workspace_id}
                          type="button"
                          onClick={() => {
                            setWorkspaceFilter((prev) =>
                              prev === ws.workspace_id ? '' : ws.workspace_id,
                            )
                            botPager.resetPage()
                          }}
                          className={`text-left rounded-control border p-3.5 transition-colors cursor-pointer ${
                            workspaceFilter === ws.workspace_id
                              ? 'border-accent bg-accent-soft/60'
                              : 'border-line bg-surface-muted/40 hover:bg-surface-muted'
                          }`}
                        >
                          <div className="flex items-center justify-between gap-2">
                            <span className="font-mono text-xs font-semibold text-ink truncate">
                              {ws.workspace_id}
                            </span>
                            <span className="rounded bg-surface border border-line px-1.5 py-0.5 text-[10px] font-medium text-ink-muted shrink-0">
                              {ws.bot_count} bot
                            </span>
                          </div>
                          <div className="mt-2 grid grid-cols-3 gap-2 text-[11px] text-ink-muted tabular-nums">
                            <div>
                              <div className="text-ink-subtle">Request</div>
                              <div className="font-semibold text-ink">{ws.total_requests}</div>
                            </div>
                            <div>
                              <div className="text-ink-subtle">Token</div>
                              <div className="font-semibold text-ink">
                                {ws.total_tokens.toLocaleString('vi-VN')}
                              </div>
                            </div>
                            <div>
                              <div className="text-ink-subtle">Chi phí</div>
                              <div className="font-semibold text-ink">
                                ${ws.estimated_cost_usd.toFixed(4)}
                              </div>
                            </div>
                          </div>
                        </button>
                      ))}
                    </div>
                  </SectionCard>

                  <SectionCard
                    icon={Bot}
                    title={`Bảng thống kê từng Bot (${filteredBots.length})`}
                    description="Bấm Xem chi tiết để mở phân tích từng yêu cầu và độ trễ theo chặng."
                  >
                    <ListSearchBar
                      value={botSearch}
                      onChange={(v) => {
                        setBotSearch(v)
                        botPager.resetPage()
                      }}
                      placeholder="Tìm theo mã Bot hoặc Workspace..."
                    />
                    {filteredBots.length === 0 ? (
                      <EmptyState
                        icon={Bot}
                        title="Không có dữ liệu thống kê phù hợp"
                        description="Thử mở rộng khoảng thời gian hoặc bỏ bộ lọc Workspace."
                      />
                    ) : (
                      <div className="space-y-3">
                        <div className="overflow-x-auto rounded-control border border-line">
                          <table className="w-full text-left text-xs border-collapse">
                            <thead className="bg-surface-muted text-ink-muted border-b border-line">
                              <tr>
                                <th className="py-2.5 px-3 font-medium">Bot / Workspace</th>
                                <th className="py-2.5 px-3 font-medium">Tri thức (Docs/Vec)</th>
                                <th className="py-2.5 px-3 font-medium">Requests</th>
                                <th className="py-2.5 px-3 font-medium">Đã trả lời / Đã chặn</th>
                                <th className="py-2.5 px-3 font-medium">Độ trễ (TB / P95)</th>
                                <th className="py-2.5 px-3 font-medium">Token (In / Out / Cache)</th>
                                <th className="py-2.5 px-3 font-medium">Chi phí</th>
                                <th className="py-2.5 px-3 text-right font-medium">Chi tiết</th>
                              </tr>
                            </thead>
                            <tbody className="divide-y divide-line">
                              {botPager.pageItems.map((b) => (
                                <tr key={b.tenant_id} className="hover:bg-surface-muted/40">
                                  <td className="py-2.5 px-3">
                                    <div className="font-mono font-semibold text-ink">{b.tenant_id}</div>
                                    <div className="text-[10px] text-ink-subtle">{b.workspace_id}</div>
                                  </td>
                                  <td className="py-2.5 px-3 font-mono text-[11px] text-ink-muted tabular-nums">
                                    {b.doc_count} docs · {b.vector_count} vec
                                  </td>
                                  <td className="py-2.5 px-3 font-semibold text-ink tabular-nums">
                                    {b.total_requests}
                                  </td>
                                  <td className="py-2.5 px-3 text-[11px] tabular-nums">
                                    <span className="text-ok font-semibold">
                                      {b.success_rate_pct.toFixed(1)}%
                                    </span>
                                    <span className="text-ink-subtle">
                                      {' '}
                                      ({b.resolved_count} ok / {b.blocked_count} chặn)
                                    </span>
                                  </td>
                                  <td className="py-2.5 px-3 font-mono text-[11px] text-ink-muted tabular-nums">
                                    {fmtMs(b.avg_latency_ms)} / {fmtMs(b.p95_latency_ms)}
                                  </td>
                                  <td className="py-2.5 px-3 font-mono text-[11px] text-ink-muted tabular-nums">
                                    {b.input_tokens.toLocaleString('vi-VN')} /{' '}
                                    {b.output_tokens.toLocaleString('vi-VN')} /{' '}
                                    {b.cache_read_tokens.toLocaleString('vi-VN')}
                                  </td>
                                  <td className="py-2.5 px-3 font-mono text-[11px] text-ink tabular-nums">
                                    ${b.estimated_cost_usd.toFixed(4)}
                                  </td>
                                  <td className="py-2.5 px-3 text-right">
                                    <Button
                                      variant="secondary"
                                      size="sm"
                                      onClick={() => openBotDetail(b.tenant_id)}
                                    >
                                      Xem chi tiết
                                    </Button>
                                  </td>
                                </tr>
                              ))}
                            </tbody>
                          </table>
                        </div>
                        <PaginationBar
                          page={botPager.page}
                          totalPages={botPager.totalPages}
                          totalItems={botPager.totalItems}
                          startIndex={botPager.startIndex}
                          endIndex={botPager.endIndex}
                          onPageChange={botPager.setPage}
                        />
                      </div>
                    )}
                  </SectionCard>
                </>
              )}
            </>
          )}
        </div>
      </div>
    </div>
  )
}
