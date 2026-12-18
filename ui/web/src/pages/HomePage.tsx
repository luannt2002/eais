import { useQuery } from '@tanstack/react-query'
import { ArrowRight, FolderKanban, ShieldCheck } from 'lucide-react'
import { Link } from 'react-router-dom'
import { getApprovals, getAuditChain, getAuthMe, getDocuments } from '../api/client'
import { getWorkspaces } from '../api/workspaces'
import { StatusBadge } from '../components/StatusBadge'
import { Button } from '../components/ui/Button'
import { OnboardingWizardCard } from '../components/ui/OnboardingWizardCard'
import { PageHeader } from '../components/ui/PageHeader'
import { useSessionStore } from '../store/session'

export function HomePage() {
  const { baseUrl, token, tenantHint, setTenantHint } = useSessionStore()
  const cfg = { baseUrl, token, tenantHint }
  const enabled = token.trim().length > 0

  const meQuery = useQuery({
    queryKey: ['auth-me', baseUrl, token, tenantHint],
    queryFn: () => getAuthMe(cfg),
    enabled,
  })
  const wsQuery = useQuery({
    queryKey: ['workspaces', baseUrl, token, tenantHint],
    queryFn: () => getWorkspaces(cfg),
    enabled: enabled && Boolean(meQuery.data),
  })
  const docsQuery = useQuery({
    queryKey: ['documents', baseUrl, token, tenantHint],
    queryFn: () => getDocuments(cfg),
    enabled,
  })
  const canReadApprovals = meQuery.data?.scope_all === true
  const canReadAudit = meQuery.data?.capabilities.includes('metrics.read') === true
  const pendingQuery = useQuery({
    queryKey: ['approvals-pending', baseUrl, token, tenantHint],
    queryFn: () => getApprovals(cfg, 'pending'),
    enabled: enabled && canReadApprovals,
  })
  const auditQuery = useQuery({
    queryKey: ['audit-chain', baseUrl, token, tenantHint],
    queryFn: () => getAuditChain(cfg),
    enabled: enabled && canReadAudit,
  })

  const wsCount = wsQuery.data?.workspaces.length ?? 0
  const docCount = docsQuery.data?.documents.length ?? 0
  const pendingCount = pendingQuery.data?.items.length ?? 0
  const auditCount = auditQuery.data?.count ?? 0
  const chainValid = auditQuery.data?.valid !== false

  return (
    <div className="flex-1 flex flex-col min-h-0">
      <PageHeader
        icon={ShieldCheck}
        title="Tổng quan EAIS"
        subtitle="Phòng kiểm soát AI doanh nghiệp — dữ liệu, quyết định và hành động cách ly theo từng tổ chức & Workspace."
        actions={
          <div className="flex items-center gap-2 text-xs">
            {meQuery.data && <StatusBadge tone="success">{meQuery.data.active_tenant}</StatusBadge>}
            <Link to="/workspaces">
              <Button variant="brand" size="sm" icon={<FolderKanban className="h-3.5 w-3.5" />}>
                Mở Workspaces
              </Button>
            </Link>
          </div>
        }
      />

      <div className="flex-1 overflow-y-auto p-4 sm:p-6">
        <div className="max-w-6xl mx-auto space-y-6">
          <section className="grid grid-cols-2 lg:grid-cols-5 gap-4">
            <Link
              to="/workspaces"
              className="rounded-card border border-line bg-surface p-4 shadow-card hover:border-accent/50 transition-colors"
            >
              <div className="text-xs text-ink-subtle">Workspaces</div>
              <div className="text-2xl font-semibold text-ink mt-1 tabular-nums">{wsCount}</div>
              <div className="text-xs text-accent mt-1 inline-flex items-center gap-1">
                Quản lý không gian <ArrowRight className="h-3 w-3" />
              </div>
            </Link>
            <Link
              to="/ingest"
              className="rounded-card border border-line bg-surface p-4 shadow-card hover:border-line-strong transition-colors"
            >
              <div className="text-xs text-ink-subtle">Tài liệu trong kho</div>
              <div className="text-2xl font-semibold text-ink mt-1 tabular-nums">{docCount}</div>
              <div className="text-xs text-ink-subtle mt-1">Lưu trên PostgreSQL</div>
            </Link>
            <Link
              to="/governance"
              className="rounded-card border border-line bg-surface p-4 shadow-card hover:border-line-strong transition-colors"
            >
              <div className="text-xs text-ink-subtle">Phiếu chờ duyệt 4 mắt</div>
              <div className="text-2xl font-semibold text-ink mt-1 tabular-nums">{pendingCount}</div>
              <div className="text-xs text-ink-subtle mt-1">Yêu cầu đang chờ duyệt</div>
            </Link>
            <Link
              to="/governance?tab=audit"
              className="rounded-card border border-line bg-surface p-4 shadow-card hover:border-line-strong transition-colors"
            >
              <div className="text-xs text-ink-subtle">Sự kiện kiểm toán</div>
              <div className="text-2xl font-semibold text-ink mt-1 tabular-nums">{auditCount}</div>
              <div className="text-xs text-ink-subtle mt-1">Chuỗi băm SHA-256</div>
            </Link>
            <div className="rounded-card border border-line bg-surface p-4 shadow-card">
              <div className="text-xs text-ink-subtle">Toàn vẹn nhật ký</div>
              <div className="mt-2">
                <StatusBadge tone={chainValid ? 'success' : 'danger'}>
                  {chainValid ? 'Nguyên vẹn 100%' : 'Cảnh báo lệch băm'}
                </StatusBadge>
              </div>
              <div className="text-xs text-ink-subtle mt-2">Chống sửa xóa dữ liệu</div>
            </div>
          </section>

          {meQuery.data && meQuery.data.memberships.length > 0 && (
            <section className="space-y-3">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div>
                  <h2 className="text-sm font-semibold text-ink">
                    Danh sách Tổ chức khả dụng ({meQuery.data.memberships.length})
                  </h2>
                  <p className="text-xs text-ink-subtle">
                    Chọn đúng tổ chức để làm việc với Workspaces, Bot, kho tài liệu và hội thoại cách ly riêng biệt.
                  </p>
                </div>
                <div className="text-xs text-ink-muted flex items-center gap-1.5">
                  <span>Tài khoản:</span>
                  <span className="font-mono font-semibold text-ink">{meQuery.data.principal_id}</span>
                </div>
              </div>
              <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-4">
                {meQuery.data.memberships.map((m) => {
                  const isActive = (tenantHint || meQuery.data!.active_tenant) === m.tenant_id
                  return (
                    <div
                      key={`${m.tenant_id}:${m.workspace_id || ''}`}
                      className={`rounded-card border p-4 bg-surface shadow-card flex flex-col justify-between gap-3 transition-colors ${
                        isActive ? 'border-accent/60 ring-1 ring-accent/20' : 'border-line hover:border-line-strong'
                      }`}
                    >
                      <div className="space-y-1.5">
                        <div className="flex items-center justify-between gap-2">
                          <span className="text-sm font-semibold font-mono text-ink truncate">
                            {m.tenant_id}
                          </span>
                          <StatusBadge tone={isActive ? 'success' : 'neutral'}>
                            {isActive ? 'Đang chọn' : 'Sẵn sàng'}
                          </StatusBadge>
                        </div>
                        <div className="text-xs text-ink-muted flex flex-wrap gap-1.5">
                          <span>Vai trò: {m.roles.join(', ')}</span>
                          {m.entity_scope && <span>· Phạm vi: {m.entity_scope}</span>}
                        </div>
                      </div>
                      <div className="flex items-center gap-2 pt-1">
                        {!isActive ? (
                          <Button
                            variant="secondary"
                            size="sm"
                            className="w-full"
                            onClick={() => setTenantHint(m.tenant_id)}
                          >
                            Chuyển sang tổ chức này
                          </Button>
                        ) : (
                          <>
                            <Link
                              to="/workspaces"
                              className="flex-1 text-center rounded-control border border-line px-2.5 py-1.5 text-xs font-medium text-ink-muted hover:bg-surface-muted hover:text-ink transition-colors"
                            >
                              Workspaces
                            </Link>
                            <Link
                              to="/bots"
                              className="flex-1 text-center rounded-control border border-line px-2.5 py-1.5 text-xs font-medium text-ink-muted hover:bg-surface-muted hover:text-ink transition-colors"
                            >
                              Bot Studio
                            </Link>
                            <Link
                              to="/query"
                              className="flex-1 text-center rounded-control bg-brand-gradient px-2.5 py-1.5 text-xs font-medium text-white shadow-brand hover:opacity-95 transition-opacity"
                            >
                              Hỏi đáp
                            </Link>
                          </>
                        )}
                      </div>
                    </div>
                  )
                })}
              </div>
            </section>
          )}

          <OnboardingWizardCard
            activeTenant={tenantHint || meQuery.data?.active_tenant || ''}
            docCount={docCount}
            auditCount={auditCount}
            chainValid={chainValid}
          />
        </div>
      </div>
    </div>
  )
}
