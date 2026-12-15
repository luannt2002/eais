import { useQuery } from '@tanstack/react-query'
import { RefreshCw, Scale, ShieldAlert, ShieldCheck } from 'lucide-react'
import { useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { ApiError, getAuditChain, getMetrics } from '../api/client'
import { CommandsPanel } from '../components/CommandsPanel'
import { ConsentLogCard } from '../components/ConsentLogCard'
import { ApprovalsTabPanel } from '../components/governance/ApprovalsTabPanel'
import { ConfigStudioTabPanel } from '../components/governance/ConfigStudioTabPanel'
import { ModelPricingCard } from '../components/governance/ModelPricingCard'
import { WorkflowRunsCard } from '../components/governance/WorkflowRunsCard'
import { RiskAuditPanel } from '../components/RiskAuditPanel'
import { StatusBadge } from '../components/StatusBadge'
import { PageHeader } from '../components/ui/PageHeader'
import { StatCard } from '../components/ui/StatCard'
import { useSessionStore } from '../store/session'

type GovernanceTab = 'approvals' | 'commands' | 'audit' | 'config' | 'metrics'

const TABS: { key: GovernanceTab; label: string }[] = [
  { key: 'approvals', label: 'Phê duyệt 4 mắt' },
  { key: 'commands', label: 'Thực thi lệnh' },
  { key: 'audit', label: 'Chuỗi kiểm toán' },
  { key: 'config', label: 'Cấu hình Bot' },
  { key: 'metrics', label: 'Chỉ số vận hành' },
]

function parseTab(raw: string | null): GovernanceTab {
  return TABS.some((t) => t.key === raw) ? (raw as GovernanceTab) : 'approvals'
}

export function GovernancePage() {
  const { baseUrl, token, tenantHint } = useSessionStore()
  const cfg = { baseUrl, token, tenantHint }
  const [searchParams, setSearchParams] = useSearchParams()
  const tab = parseTab(searchParams.get('tab'))
  const [actionError, setActionError] = useState<string | null>(null)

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

  return (
    <div className="flex-1 flex flex-col">
      <PageHeader
        icon={Scale}
        title="Duyệt & Kiểm toán"
        subtitle="Phê duyệt 4 mắt, thực thi lệnh có kiểm soát, chuỗi kiểm toán SHA-256 và cấu hình Bot DB-First."
        actions={
          <div className="flex flex-wrap items-center gap-1 rounded-control border border-line bg-surface-muted p-1">
            {TABS.map(({ key, label }) => (
              <button
                key={key}
                type="button"
                onClick={() => setTab(key)}
                className={`px-3 py-1.5 text-xs font-medium rounded transition-colors cursor-pointer ${
                  tab === key
                    ? 'bg-slate-900 text-white'
                    : 'text-ink-muted hover:text-ink hover:bg-surface'
                }`}
              >
                {label}
              </button>
            ))}
          </div>
        }
      />

      <div className="p-4 sm:p-6 max-w-6xl w-full mx-auto space-y-6">
        {!token.trim() && (
          <div className="rounded-card border border-amber-200 bg-amber-50 p-4 text-sm text-amber-800">
            Vui lòng đăng nhập SSO ở mục <strong>Quyền &amp; Ủy quyền</strong> để quản trị phê duyệt và chuỗi kiểm toán.
          </div>
        )}

        {actionError && (
          <div className="rounded-card border border-rose-200 bg-rose-50 p-3 text-sm text-rose-700 flex items-center gap-2">
            <ShieldAlert className="h-4 w-4 shrink-0" />
            <span>{actionError}</span>
          </div>
        )}

        {tab === 'commands' && token.trim() && <CommandsPanel />}
        {tab === 'approvals' && token.trim() && (
          <div className="space-y-6">
            <ApprovalsTabPanel onError={setActionError} />
            <WorkflowRunsCard />
          </div>
        )}
        {tab === 'config' && token.trim() && <ConfigStudioTabPanel onError={setActionError} />}

        {tab === 'audit' && token.trim() && (
          <div className="space-y-4">
            <RiskAuditPanel />
            <ConsentLogCard />
            <div className="rounded-card border border-line bg-surface overflow-hidden shadow-card">
              <div className="px-4 py-3 border-b border-line flex items-center justify-between">
                <div className="flex items-center gap-2">
                  <ShieldCheck className="h-4 w-4 text-ink-muted" />
                  <span className="text-sm font-semibold text-ink">Chuỗi kiểm toán SHA-256</span>
                  {auditQuery.data && (
                    <StatusBadge tone={auditQuery.data.valid ? 'success' : 'danger'}>
                      {auditQuery.data.valid ? 'VALID CHAIN' : 'TAMPER DETECTED'}
                    </StatusBadge>
                  )}
                </div>
                <button
                  type="button"
                  onClick={() => void auditQuery.refetch()}
                  className="inline-flex items-center gap-1 rounded-control border border-line px-2.5 py-1 text-xs text-ink-muted hover:bg-surface-muted cursor-pointer"
                >
                  <RefreshCw className="h-3.5 w-3.5" />
                  Kiểm chứng lại
                </button>
              </div>
              {auditQuery.isLoading ? (
                <div className="p-6 text-sm text-ink-subtle">Đang tải và xác minh chuỗi băm...</div>
              ) : auditQuery.isError ? (
                <div className="p-6 text-sm text-rose-600">
                  {auditQuery.error instanceof ApiError
                    ? auditQuery.error.message
                    : 'Không có quyền xem chuỗi kiểm toán.'}
                </div>
              ) : !auditQuery.data?.rows.length ? (
                <div className="p-6 text-sm text-ink-subtle">
                  Chưa có bản ghi kiểm toán nào trong tenant này.
                </div>
              ) : (
                <div className="p-4 space-y-3">
                  <div className="text-xs font-mono text-ink-muted bg-surface-muted border border-line rounded p-2.5 break-all">
                    HEAD SHA-256: {auditQuery.data.head_hash} ({auditQuery.data.count} bản ghi)
                  </div>
                  <div className="divide-y divide-line border border-line rounded-control">
                    {auditQuery.data.rows.map((row) => (
                      <div key={`${row.id}-${row.row_hash}`} className="p-3 text-xs space-y-1">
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
                </div>
              )}
            </div>
          </div>
        )}

        {tab === 'metrics' && token.trim() && (
          <div className="space-y-4">
            {metricsQuery.isLoading ? (
              <div className="p-6 text-sm text-ink-subtle bg-surface border border-line rounded-card">
                Đang tải chỉ số vận hành...
              </div>
            ) : metricsQuery.isError ? (
              <div className="p-6 text-sm text-rose-600 bg-surface border border-rose-200 rounded-card">
                {metricsQuery.error instanceof ApiError
                  ? metricsQuery.error.message
                  : 'Không có quyền xem chỉ số vận hành (cần quyền metrics.read).'}
              </div>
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
                <div className="rounded-card border border-line bg-surface p-4 shadow-card">
                  <div className="text-sm font-semibold text-ink mb-3">
                    Phân bổ theo kết cục (Outcome)
                  </div>
                  {Object.keys(metricsQuery.data.by_outcome ?? {}).length === 0 ? (
                    <div className="text-sm text-ink-subtle">Chưa có dữ liệu outcome nào.</div>
                  ) : (
                    <div className="flex flex-wrap gap-2">
                      {Object.entries(metricsQuery.data.by_outcome).map(([k, v]) => (
                        <StatusBadge key={k} tone="neutral" mono>
                          {k}: {v}
                        </StatusBadge>
                      ))}
                    </div>
                  )}
                </div>
              </>
            ) : null}
            <ModelPricingCard />
          </div>
        )}
      </div>
    </div>
  )
}
