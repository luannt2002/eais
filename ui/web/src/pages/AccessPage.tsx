import { useMutation, useQuery } from '@tanstack/react-query'
import { Activity, KeyRound, Loader2, RefreshCw, ShieldCheck, ShieldOff, UserCheck } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { ApiError, getAuthMe, getMetrics, postDelegate, postRevokeDelegation } from '../api/client'
import { AgentDocsCard } from '../components/AgentDocsCard'
import { AgentKeysPanel } from '../components/AgentKeysPanel'
import { EnterpriseRbacPanel } from '../components/EnterpriseRbacPanel'
import { MembersPanel } from '../components/MembersPanel'
import { SessionAndKeyVaultCard } from '../components/SessionAndKeyVaultCard'
import { StatusBadge } from '../components/StatusBadge'
import { Button } from '../components/ui/Button'
import { Field, TextInput } from '../components/ui/Field'
import { InlineAlert } from '../components/ui/InlineAlert'
import { PageHeader } from '../components/ui/PageHeader'
import { SectionCard } from '../components/ui/SectionCard'
import { TabNav } from '../components/ui/TabNav'
import { decodeJwtPayload, useSessionStore } from '../store/session'

type AccessTab = 'members' | 'rbac' | 'agents' | 'security'

const ALL_TABS: { key: AccessTab; label: string; anyCapabilities: string[] }[] = [
  { key: 'members', label: 'Thành viên & Phiên', anyCapabilities: ['members.manage'] },
  { key: 'rbac', label: 'Cây tổ chức & Chia sẻ', anyCapabilities: ['rbac.manage'] },
  { key: 'agents', label: 'API Keys & Ủy quyền', anyCapabilities: ['keys.manage'] },
  { key: 'security', label: 'Bảo mật & IT', anyCapabilities: ['keys.manage', 'members.manage', 'rbac.manage'] },
]

export function AccessPage() {
  const {
    baseUrl,
    ssoPortalUrl,
    token,
    tenantHint,
    setBaseUrl,
    setSsoPortalUrl,
  } = useSessionStore()
  const [searchParams, setSearchParams] = useSearchParams()
  const [agentId, setAgentId] = useState('')
  const [scopesText, setScopesText] = useState('')
  const [ttlText, setTtlText] = useState('')
  const [revokeId, setRevokeId] = useState('')

  const setTab = (next: AccessTab) => {
    setSearchParams({ tab: next }, { replace: true })
  }

  const claims = decodeJwtPayload(token)

  const meQuery = useQuery({
    queryKey: ['auth-me', baseUrl, token, tenantHint],
    queryFn: () => getAuthMe({ baseUrl, token, tenantHint }),
    enabled: token.trim().length > 0,
    retry: false,
  })

  const visibleTabs = useMemo(() => {
    const me = meQuery.data
    if (!me) return []
    const fullScope = Boolean(me.scope_all && !me.delegated)
    const capSet = new Set(me.capabilities ?? [])
    return ALL_TABS.filter((t) => fullScope || t.anyCapabilities.some((c) => capSet.has(c)))
  }, [meQuery.data])

  const rawTab = searchParams.get('tab') as AccessTab | null
  const tab: AccessTab =
    rawTab && visibleTabs.some((t) => t.key === rawTab)
      ? rawTab
      : (visibleTabs[0]?.key ?? 'members')

  const metricsMutation = useMutation({
    mutationFn: () => getMetrics({ baseUrl, token, tenantHint }),
  })

  const delegateMutation = useMutation({
    mutationFn: () =>
      postDelegate(
        { baseUrl, token, tenantHint },
        {
          agent_id: agentId.trim(),
          scopes: scopesText
            .split(',')
            .map((s) => s.trim())
            .filter(Boolean),
          ttl_seconds: Number(ttlText.trim()) || 0,
        },
      ),
    onSuccess: (res) => {
      if (res.delegation_id) setRevokeId(res.delegation_id)
    },
  })

  const revokeMutation = useMutation({
    mutationFn: () => postRevokeDelegation({ baseUrl, token, tenantHint }, revokeId.trim()),
  })

  return (
    <div className="flex-1 flex flex-col min-h-0">
      <PageHeader
        icon={KeyRound}
        title="Tổ chức & Phân quyền"
        subtitle="Quản lý thành viên tổ chức, cây đơn vị RBAC, khóa API hệ thống và cấu hình bảo mật."
        actions={visibleTabs.length > 0 ? <TabNav items={visibleTabs} value={tab} onChange={setTab} /> : undefined}
      />

      <div className="p-4 sm:p-6 max-w-6xl w-full mx-auto space-y-6">
        <section className="rounded-card border border-line bg-surface px-4 py-3 shadow-card flex flex-wrap items-center justify-between gap-3 text-xs">
          {meQuery.isLoading && (
            <div className="text-ink-subtle flex items-center gap-1.5">
              <Loader2 className="h-3.5 w-3.5 animate-spin" /> Đang tải thông tin phiên...
            </div>
          )}

          {meQuery.isError && (
            <div className="text-danger">
              {meQuery.error instanceof ApiError
                ? meQuery.error.message
                : 'Không thể tải thông tin tài khoản.'}
            </div>
          )}

          {meQuery.data && (
            <div className="flex flex-wrap items-center gap-x-5 gap-y-2">
              <div className="flex items-center gap-1.5">
                <span className="text-ink-subtle">Tài khoản:</span>
                <span className="font-mono font-semibold text-ink">{meQuery.data.principal_id}</span>
              </div>
              <div className="flex items-center gap-1.5">
                <span className="text-ink-subtle">Tổ chức:</span>
                <span className="font-semibold text-ink">{meQuery.data.active_tenant}</span>
              </div>
              <div className="flex items-center gap-1.5">
                <span className="text-ink-subtle">Vai trò:</span>
                <div className="flex flex-wrap gap-1">
                  {meQuery.data.roles.map((r) => (
                    <StatusBadge key={r} tone="info">
                      {r}
                    </StatusBadge>
                  ))}
                </div>
              </div>
              <div className="flex items-center gap-1.5">
                <span className="text-ink-subtle">Phạm vi:</span>
                <StatusBadge tone={meQuery.data.scope_all ? 'warning' : 'success'}>
                  {meQuery.data.scope_all ? 'Toàn công ty' : 'Giới hạn theo phạm vi'}
                </StatusBadge>
                {typeof meQuery.data.access_explain?.role_level === 'number' && (
                  <StatusBadge tone="info">Cấp bậc {meQuery.data.access_explain.role_level}</StatusBadge>
                )}
              </div>
            </div>
          )}

          <button
            type="button"
            onClick={() => void meQuery.refetch()}
            className="inline-flex items-center gap-1 text-xs text-ink-muted hover:text-ink cursor-pointer ml-auto"
          >
            <RefreshCw className="h-3.5 w-3.5" />
            Làm mới
          </button>
        </section>

        {tab === 'rbac' && <EnterpriseRbacPanel />}

        {tab === 'agents' && (
          <div className="space-y-6">
            {token.trim() && <AgentKeysPanel />}

            <div className="grid grid-cols-1 xl:grid-cols-12 gap-4 sm:gap-6 items-start">
              <div className="xl:col-span-7">
                <AgentDocsCard activeTenant={meQuery.data?.active_tenant || tenantHint} />
              </div>

              <div className="xl:col-span-5 space-y-4">
                <section className="rounded-card border border-line bg-surface p-5 space-y-4 shadow-card">
                  <div className="flex items-center gap-2">
                    <UserCheck className="h-4 w-4 text-ink-muted" />
                    <h2 className="text-sm font-semibold text-ink">
                      Cấp quyền tạm thời cho Trợ lý AI
                    </h2>
                  </div>
                  <p className="text-xs text-ink-muted leading-relaxed">
                    Cấp token ủy quyền ngắn hạn (tính bằng giây) cho một phiên tác vụ tự động với phạm vi quyền giới hạn.
                  </p>

                  <div className="space-y-3">
                    <Field label="Tên / Mã trợ lý AI" required>
                      <TextInput
                        value={agentId}
                        onChange={(e) => setAgentId(e.target.value)}
                        placeholder="vd: invoice-reviewer"
                      />
                    </Field>
                    <Field label='Quyền được phép dùng (cấm cấp toàn quyền "*")'>
                      <TextInput
                        value={scopesText}
                        onChange={(e) => setScopesText(e.target.value)}
                        placeholder="vd: knowledge.read, metrics.read"
                        className="font-mono"
                      />
                    </Field>
                    <Field label="Thời hạn hiệu lực (giây, 30–3600)" required>
                      <TextInput
                        type="number"
                        min={30}
                        max={3600}
                        value={ttlText}
                        onChange={(e) => setTtlText(e.target.value)}
                        placeholder="vd: 300"
                        className="w-32 tabular-nums"
                      />
                    </Field>
                    <Button
                      variant="primary"
                      size="md"
                      className="w-full"
                      loading={delegateMutation.isPending}
                      disabled={!agentId.trim() || !ttlText.trim()}
                      onClick={() => delegateMutation.mutate()}
                    >
                      Tạo ủy quyền tạm thời
                    </Button>
                  </div>

                  {delegateMutation.isError && (
                    <InlineAlert tone="danger">
                      {delegateMutation.error instanceof ApiError
                        ? delegateMutation.error.body.error
                        : String(delegateMutation.error)}
                    </InlineAlert>
                  )}
                  {delegateMutation.data && (
                    <InlineAlert tone="success">
                      <div className="font-semibold">Đã cấp ủy quyền thành công</div>
                      <div>
                        Mã ủy quyền: <code className="font-mono">{delegateMutation.data.delegation_id}</code>
                      </div>
                    </InlineAlert>
                  )}
                </section>

                <section className="rounded-card border border-line bg-surface p-5 space-y-3 shadow-card">
                  <div className="flex items-center gap-2">
                    <ShieldOff className="h-4 w-4 text-danger" />
                    <h2 className="text-sm font-semibold text-ink">Thu hồi ủy quyền ngay lập tức</h2>
                  </div>
                  <div className="flex gap-2">
                    <TextInput
                      value={revokeId}
                      onChange={(e) => setRevokeId(e.target.value)}
                      placeholder="Nhập mã ủy quyền..."
                      className="flex-1 font-mono"
                    />
                    <Button
                      variant="danger"
                      size="sm"
                      onClick={() => revokeId.trim() && revokeMutation.mutate()}
                      disabled={revokeMutation.isPending || !revokeId.trim()}
                    >
                      Thu hồi ngay
                    </Button>
                  </div>
                  {revokeMutation.isError && (
                    <InlineAlert tone="danger">
                      {revokeMutation.error instanceof ApiError
                        ? revokeMutation.error.body.error
                        : String(revokeMutation.error)}
                    </InlineAlert>
                  )}
                  {revokeMutation.isSuccess && (
                    <InlineAlert tone="success">
                      Đã thu hồi quyền của trợ lý AI thành công.
                    </InlineAlert>
                  )}
                </section>
              </div>
            </div>
          </div>
        )}

        {tab === 'members' && token.trim() && (
          <MembersPanel currentPrincipalId={meQuery.data?.principal_id} />
        )}

        {tab === 'security' && (
          <div className="space-y-6">
            {token.trim() && <SessionAndKeyVaultCard mode="keyvault" />}

            <SectionCard
              title="Chi tiết kỹ thuật & kiểm tra kết nối (dành cho IT)"
              icon={ShieldCheck}
              actions={
                <Button
                  variant="secondary"
                  loading={metricsMutation.isPending}
                  icon={<Activity className="h-3.5 w-3.5" />}
                  onClick={() => metricsMutation.mutate()}
                >
                  Kiểm tra kết nối
                </Button>
              }
            >
              <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
                <div>
                  <label className="block text-xs font-medium text-ink-muted mb-1">
                    API Base URL
                  </label>
                  <input
                    type="text"
                    value={baseUrl}
                    onChange={(e) => setBaseUrl(e.target.value)}
                    placeholder="Tự động qua proxy"
                    className="w-full rounded-control border border-line bg-surface-muted px-3 py-1.5 text-xs font-mono text-ink"
                  />
                </div>
                <div>
                  <label className="block text-xs font-medium text-ink-muted mb-1">
                    SSO Portal URL
                  </label>
                  <input
                    type="text"
                    value={ssoPortalUrl}
                    onChange={(e) => setSsoPortalUrl(e.target.value)}
                    className="w-full rounded-control border border-line bg-surface-muted px-3 py-1.5 text-xs font-mono text-ink"
                  />
                </div>
              </div>

              <div>
                <label className="block text-xs font-medium text-ink-muted mb-1">
                  Bearer Token hiện tại (chỉ đọc)
                </label>
                <textarea
                  rows={2}
                  readOnly
                  value={token}
                  className="w-full rounded-control border border-line bg-surface-muted px-3 py-1.5 text-xs font-mono text-ink-muted resize-none"
                />
              </div>

              {claims && (
                <pre className="rounded-control border border-line bg-surface-muted p-3 text-xs font-mono text-ink-muted overflow-auto max-h-40">
                  {JSON.stringify(claims, null, 2)}
                </pre>
              )}

              {metricsMutation.isError && (
                <div className="rounded-control border border-danger/30 bg-danger-soft p-3 text-xs text-danger">
                  {metricsMutation.error instanceof ApiError
                    ? metricsMutation.error.message
                    : 'Không thể kết nối tới máy chủ.'}
                </div>
              )}

              {metricsMutation.data && (
                <pre className="rounded-control border border-ok/30 bg-ok-soft p-3 text-xs font-mono text-ink overflow-auto max-h-40">
                  {JSON.stringify(metricsMutation.data, null, 2)}
                </pre>
              )}
            </SectionCard>
          </div>
        )}
      </div>
    </div>
  )
}
