import { useQuery } from '@tanstack/react-query'
import { Loader2, RefreshCw, Scale, ShieldCheck } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { ApiError, getAuditChain, getAuthMe, getMetrics } from '../api/client'
import { CommandsPanel } from '../components/CommandsPanel'
import { ConsentLogCard } from '../components/ConsentLogCard'
import { ApprovalsTabPanel } from '../components/governance/ApprovalsTabPanel'
import { ConfigStudioTabPanel } from '../components/governance/ConfigStudioTabPanel'
import { ModelPricingCard } from '../components/governance/ModelPricingCard'
import { WorkflowRunsCard } from '../components/governance/WorkflowRunsCard'
import { RiskAuditPanel } from '../components/RiskAuditPanel'
import { StatusBadge } from '../components/StatusBadge'
import { Button } from '../components/ui/Button'
import { EmptyState } from '../components/ui/EmptyState'
import { InlineAlert } from '../components/ui/InlineAlert'
import { PageHeader } from '../components/ui/PageHeader'
import { ListSearchBar, PaginationBar, useClientPagination } from '../components/ui/PaginationBar'
import { SectionCard } from '../components/ui/SectionCard'
import { StatCard } from '../components/ui/StatCard'
import { TabNav } from '../components/ui/TabNav'
import { useSessionStore } from '../store/session'

type GovernanceTab = 'approvals' | 'commands' | 'audit' | 'config' | 'metrics'

const ALL_TABS: { key: GovernanceTab; label: string; anyCapabilities: string[] }[] = [
  { key: 'approvals', label: 'Phê duyệt 4 mắt', anyCapabilities: ['approvals.decide'] },
  { key: 'commands', label: 'Thực thi lệnh', anyCapabilities: ['approvals.decide', 'tools.manage'] },
  { key: 'audit', label: 'Chuỗi kiểm toán', anyCapabilities: ['compliance.export', 'metrics.read'] },
  { key: 'config', label: 'Cấu hình Bot', anyCapabilities: ['config.manage'] },
  { key: 'metrics', label: 'Chỉ số vận hành', anyCapabilities: ['metrics.read'] },
]

export function GovernancePage() {
  const { baseUrl, token, tenantHint } = useSessionStore()
  const cfg = { baseUrl, token, tenantHint }
  const [searchParams, setSearchParams] = useSearchParams()
  const [actionError, setActionError] = useState<string | null>(null)
  const [auditSearch, setAuditSearch] = useState('')

  const meQuery = useQuery({
    queryKey: ['auth-me', baseUrl, token, tenantHint],
    queryFn: () => getAuthMe(cfg),
    enabled: Boolean(token.trim()),
    retry: false,
  })

  const visibleTabs = useMemo(() => {
    const me = meQuery.data
    if (!me) return ALL_TABS
    const fullScope = Boolean(me.scope_all && !me.delegated)
    const capSet = new Set(me.capabilities ?? [])
    return ALL_TABS.filter((t) => fullScope || t.anyCapabilities.some((c) => capSet.has(c)))
  }, [meQuery.data])

  const rawTab = searchParams.get('tab') as GovernanceTab | null
  const tab: GovernanceTab =
    rawTab && visibleTabs.some((t) => t.key === rawTab)
      ? rawTab
      : (visibleTabs[0]?.key ?? 'approvals')

  const setTab = (next: GovernanceTab) => {
    setActionError(null)
    setSearchParams({ tab: next }, { replace: true })
  }

  const auditQuery = useQuery({
    queryKey: ['audit-chain', baseUrl, token, tenantHint],
    queryFn: () => getAuditChain(cfg),
    enabled: Boolean(token.trim()) && tab === 'audit',
  })

  const metricsQuery = useQuery({
    queryKey: ['metrics', baseUrl, token, tenantHint],
    queryFn: () => getMetrics(cfg),
    enabled: Boolean(token.trim()) && tab === 'metrics',
  })

  const auditRows = auditQuery.data?.rows ?? []
  const filteredAuditRows = useMemo(() => {
    const q = auditSearch.trim().toLowerCase()
    if (!q) return auditRows
    return auditRows.filter(
      (r) =>
        r.action.toLowerCase().includes(q) ||
        r.id.toLowerCase().includes(q) ||
        r.row_hash.toLowerCase().includes(q),
    )
  }, [auditRows, auditSearch])

  const auditPager = useClientPagination(filteredAuditRows, 15)

  return (
    <div className="flex-1 flex flex-col min-h-0">
      <PageHeader
        icon={Scale}
        title="Duyệt & Kiểm toán"
        subtitle="Phê duyệt 4 mắt, thực thi lệnh có kiểm soát, chuỗi kiểm toán SHA-256 và cấu hình Bot DB-First."
        actions={visibleTabs.length > 0 ? <TabNav items={visibleTabs} value={tab} onChange={setTab} /> : undefined}
      />

      <div className="flex-1 overflow-y-auto p-4 sm:p-6">
        <div className="max-w-6xl mx-auto space-y-6">
          {!token.trim() && (
            <InlineAlert tone="warning">
              Vui lòng đăng nhập SSO để quản trị phê duyệt và chuỗi kiểm toán.
            </InlineAlert>
          )}

          {actionError && <InlineAlert tone="danger">{actionError}</InlineAlert>}

          {tab === 'commands' && token.trim() && <CommandsPanel />}
          {tab === 'approvals' && token.trim() && (
            <div className="space-y-6">
              <ApprovalsTabPanel onError={setActionError} />
              <WorkflowRunsCard />
            </div>
          )}
          {tab === 'config' && token.trim() && <ConfigStudioTabPanel onError={setActionError} />}

          {tab === 'audit' && token.trim() && (
            <div className="space-y-5">
              <RiskAuditPanel />
              <ConsentLogCard />
              <SectionCard
                icon={ShieldCheck}
                title="Chuỗi kiểm toán SHA-256"
                description="Mỗi sự kiện quản trị được băm nối chuỗi bất biến chống chỉnh sửa."
                actions={
                  <div className="flex items-center gap-2">
                    {auditQuery.data && (
                      <StatusBadge tone={auditQuery.data.valid ? 'success' : 'danger'}>
                        {auditQuery.data.valid ? 'Chuỗi nguyên vẹn' : 'Phát hiện bị sửa đổi'}
                      </StatusBadge>
                    )}
                    <Button
                      variant="secondary"
                      size="sm"
                      loading={auditQuery.isFetching}
                      icon={<RefreshCw className="h-3.5 w-3.5" />}
                      onClick={() => void auditQuery.refetch()}
                    >
                      Kiểm chứng lại
                    </Button>
                  </div>
                }
              >
                {auditQuery.isLoading ? (
                  <div className="py-6 flex items-center gap-2 text-xs text-ink-subtle">
                    <Loader2 className="h-4 w-4 animate-spin" /> Đang tải và xác minh chuỗi băm...
                  </div>
                ) : auditQuery.isError ? (
                  <InlineAlert tone="danger">
                    {auditQuery.error instanceof ApiError
                      ? auditQuery.error.message
                      : 'Không có quyền xem chuỗi kiểm toán.'}
                  </InlineAlert>
                ) : auditRows.length === 0 ? (
                  <EmptyState
                    icon={ShieldCheck}
                    title="Chưa có bản ghi kiểm toán nào"
                    description="Các hành động phân quyền, phê duyệt và thực thi trong tổ chức sẽ tự động được ghi tại đây."
                  />
                ) : (
                  <div className="space-y-3">
                    <div className="text-xs font-mono text-ink-muted bg-surface-muted border border-line rounded-control p-2.5 break-all">
                      HEAD SHA-256: {auditQuery.data?.head_hash} ({auditQuery.data?.count} bản ghi)
                    </div>
                    <ListSearchBar
                      value={auditSearch}
                      onChange={(v) => {
                        setAuditSearch(v)
                        auditPager.resetPage()
                      }}
                      placeholder="Tìm theo hành động, mã sự kiện hoặc mã băm..."
                    />
                    {filteredAuditRows.length === 0 ? (
                      <p className="py-6 text-center text-xs text-ink-subtle">Không tìm thấy sự kiện kiểm toán khớp từ khóa.</p>
                    ) : (
                      <>
                        <div className="divide-y divide-line -mx-5 sm:-mx-6 border-t border-line max-h-96 overflow-y-auto">
                          {auditPager.pageItems.map((row) => (
                            <div key={`${row.id}-${row.row_hash}`} className="px-5 sm:px-6 py-3 text-xs space-y-1 hover:bg-surface-muted/40">
                              <div className="flex items-center justify-between gap-2">
                                <span className="font-mono font-semibold text-ink">
                                  {row.action} · {row.id}
                                </span>
                                <span className="text-ink-subtle tabular-nums">{row.created_at}</span>
                              </div>
                              <div className="font-mono text-[11px] text-ink-subtle truncate">
                                hash: {row.row_hash}
                              </div>
                            </div>
                          ))}
                        </div>
                        <PaginationBar
                          page={auditPager.page}
                          totalPages={auditPager.totalPages}
                          totalItems={auditPager.totalItems}
                          startIndex={auditPager.startIndex}
                          endIndex={auditPager.endIndex}
                          onPageChange={auditPager.setPage}
                        />
                      </>
                    )}
                  </div>
                )}
              </SectionCard>
            </div>
          )}

          {tab === 'metrics' && token.trim() && (
            <div className="space-y-5">
              {metricsQuery.isLoading ? (
                <div className="p-6 text-xs text-ink-subtle bg-surface border border-line rounded-card flex items-center gap-2">
                  <Loader2 className="h-4 w-4 animate-spin" /> Đang tải chỉ số vận hành...
                </div>
              ) : metricsQuery.isError ? (
                <InlineAlert tone="danger">
                  {metricsQuery.error instanceof ApiError
                    ? metricsQuery.error.message
                    : 'Không có quyền xem chỉ số vận hành (cần quyền metrics.read).'}
                </InlineAlert>
              ) : metricsQuery.data ? (
                <>
                  <div className="grid grid-cols-2 md:grid-cols-4 gap-4">
                    <StatCard label="Tổng lượt gọi" value={metricsQuery.data.total_requests} tone="info" />
                    <StatCard
                      label="Tỉ lệ lỗi"
                      value={`${(metricsQuery.data.error_rate * 100).toFixed(1)}%`}
                      tone={metricsQuery.data.error_rate > 0.05 ? 'danger' : 'success'}
                    />
                    <StatCard label="Độ trễ P50" value={`${metricsQuery.data.p50_latency_ms.toFixed(1)} ms`} />
                    <StatCard
                      label="Độ trễ P95"
                      value={`${metricsQuery.data.p95_latency_ms.toFixed(1)} ms`}
                      tone={metricsQuery.data.p95_latency_ms > 3000 ? 'warning' : 'neutral'}
                    />
                  </div>
                  <SectionCard title="Phân bổ theo kết cục (Outcome)">
                    {Object.keys(metricsQuery.data.by_outcome ?? {}).length === 0 ? (
                      <div className="text-xs text-ink-subtle">Chưa có dữ liệu outcome nào.</div>
                    ) : (
                      <div className="flex flex-wrap gap-2">
                        {Object.entries(metricsQuery.data.by_outcome).map(([k, v]) => (
                          <StatusBadge key={k} tone="neutral" mono>
                            {k}: {v}
                          </StatusBadge>
                        ))}
                      </div>
                    )}
                  </SectionCard>
                </>
              ) : null}
              <ModelPricingCard />
            </div>
          )}
        </div>
      </div>
    </div>
  )
}
