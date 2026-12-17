import { useMutation, useQuery } from '@tanstack/react-query'
import { Activity, KeyRound, Loader2, RefreshCw, ShieldCheck, ShieldOff, UserCheck } from 'lucide-react'
import { useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { ApiError, getAuthMe, getMetrics, postDelegate, postRevokeDelegation } from '../api/client'
import { AgentDocsCard } from '../components/AgentDocsCard'
import { AgentKeysPanel } from '../components/AgentKeysPanel'
import { MembersPanel } from '../components/MembersPanel'
import { SessionAndKeyVaultCard } from '../components/SessionAndKeyVaultCard'
import { StatusBadge } from '../components/StatusBadge'
import { Button } from '../components/ui/Button'
import { PageHeader } from '../components/ui/PageHeader'
import { SectionCard } from '../components/ui/SectionCard'
import { TabNav } from '../components/ui/TabNav'
import { decodeJwtPayload, useSessionStore } from '../store/session'

type AccessTab = 'agents' | 'members' | 'security'

const TABS: { key: AccessTab; label: string }[] = [
  { key: 'agents', label: 'AI Agents & API Keys' },
  { key: 'members', label: 'Thành viên & Phiên' },
  { key: 'security', label: 'Bảo mật & IT' },
]

function parseTab(raw: string | null): AccessTab {
  return TABS.some((t) => t.key === raw) ? (raw as AccessTab) : 'agents'
}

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
  const tab = parseTab(searchParams.get('tab'))
  const [agentId, setAgentId] = useState('')
  const [scopesText, setScopesText] = useState('')
  const [ttlSeconds, setTtlSeconds] = useState(300)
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
          ttl_seconds: ttlSeconds,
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
        title="Quyền hạn & Ủy quyền AI"
        subtitle="Quản lý khóa API cho AI Agent, thành viên tổ chức và bảo mật kết nối."
        actions={<TabNav items={TABS} value={tab} onChange={setTab} />}
      />

      <div className="p-4 sm:p-6 max-w-6xl w-full mx-auto space-y-6">
        <section className="rounded-lg border border-slate-200 bg-white px-4 py-3 flex flex-wrap items-center justify-between gap-3 text-xs">
          {meQuery.isLoading && (
            <div className="text-slate-500 flex items-center gap-1.5">
              <Loader2 className="h-3.5 w-3.5 animate-spin" /> Đang tải thông tin phiên...
            </div>
          )}

          {meQuery.isError && (
            <div className="text-rose-700">
              {meQuery.error instanceof ApiError
                ? meQuery.error.message
                : 'Không thể tải thông tin tài khoản.'}
            </div>
          )}

          {meQuery.data && (
            <div className="flex flex-wrap items-center gap-x-5 gap-y-2">
              <div className="flex items-center gap-1.5">
                <span className="text-slate-500">Tài khoản:</span>
                <span className="font-mono font-semibold text-slate-900">{meQuery.data.principal_id}</span>
              </div>
              <div className="flex items-center gap-1.5">
                <span className="text-slate-500">Tổ chức:</span>
                <span className="font-semibold text-slate-900">{meQuery.data.active_tenant}</span>
              </div>
              <div className="flex items-center gap-1.5">
                <span className="text-slate-500">Vai trò:</span>
                <div className="flex flex-wrap gap-1">
                  {meQuery.data.roles.map((r) => (
                    <StatusBadge key={r} tone="info">
                      {r}
                    </StatusBadge>
                  ))}
                </div>
              </div>
              <div className="flex items-center gap-1.5">
                <span className="text-slate-500">Phạm vi:</span>
                <StatusBadge tone={meQuery.data.scope_all ? 'warning' : 'success'}>
                  {meQuery.data.scope_all ? 'Toàn công ty' : 'Giới hạn theo phạm vi'}
                </StatusBadge>
              </div>
            </div>
          )}

          <button
            type="button"
            onClick={() => void meQuery.refetch()}
            className="inline-flex items-center gap-1 text-xs text-slate-600 hover:text-slate-900 cursor-pointer ml-auto"
          >
            <RefreshCw className="h-3.5 w-3.5" />
            Làm mới
          </button>
        </section>

        {tab === 'agents' && (
          <div className="space-y-6">
            {token.trim() && <AgentKeysPanel />}

            <div className="grid grid-cols-1 xl:grid-cols-12 gap-4 sm:gap-6 items-start">
              <div className="xl:col-span-7">
                <AgentDocsCard activeTenant={meQuery.data?.active_tenant || tenantHint} />
              </div>

              <div className="xl:col-span-5 space-y-4">
                <section className="rounded-lg border border-slate-200 bg-white p-5 space-y-4">
                  <div className="flex items-center gap-2">
                    <UserCheck className="h-4 w-4 text-slate-600" />
                    <h2 className="text-sm font-semibold text-slate-900">
                      Cấp quyền tạm thời cho Trợ lý AI
                    </h2>
                  </div>
                  <p className="text-xs text-slate-500 leading-relaxed">
                    Cấp token ủy quyền ngắn hạn (tính bằng giây) cho một phiên tác vụ tự động với phạm vi quyền giới hạn.
                  </p>

                  <div className="space-y-3">
                    <div>
                      <label className="block text-xs font-medium text-slate-600 mb-1">
                        Tên / Mã trợ lý AI
                      </label>
                      <input
                        type="text"
                        value={agentId}
                        onChange={(e) => setAgentId(e.target.value)}
                        placeholder="vd: invoice-reviewer"
                        className="w-full rounded-md border border-slate-200 bg-slate-50 px-3 py-1.5 text-sm focus:border-slate-900 focus:bg-white focus:outline-none"
                      />
                    </div>
                    <div>
                      <label className="block text-xs font-medium text-slate-600 mb-1">
                        Quyền được phép dùng (cấm cấp toàn quyền &quot;*&quot;)
                      </label>
                      <input
                        type="text"
                        value={scopesText}
                        onChange={(e) => setScopesText(e.target.value)}
                        placeholder="vd: knowledge.read, metrics.read"
                        className="w-full rounded-md border border-slate-200 bg-slate-50 px-3 py-1.5 text-sm font-mono focus:border-slate-900 focus:bg-white focus:outline-none"
                      />
                    </div>
                    <div>
                      <label className="block text-xs font-medium text-slate-600 mb-1">
                        Thời hạn hiệu lực (giây)
                      </label>
                      <input
                        type="number"
                        min={30}
                        max={3600}
                        value={ttlSeconds}
                        onChange={(e) => setTtlSeconds(Number(e.target.value) || 300)}
                        className="w-28 rounded-md border border-slate-200 bg-slate-50 px-3 py-1.5 text-sm tabular-nums focus:border-slate-900 focus:bg-white focus:outline-none"
                      />
                    </div>
                    <Button
                      variant="secondary"
                      size="md"
                      className="w-full"
                      loading={delegateMutation.isPending}
                      disabled={!agentId.trim()}
                      onClick={() => delegateMutation.mutate()}
                    >
                      Tạo ủy quyền tạm thời
                    </Button>
                  </div>

                  {delegateMutation.isError && (
                    <div className="rounded-md border border-rose-200 bg-rose-50 p-3 text-xs text-rose-800">
                      {delegateMutation.error instanceof ApiError
                        ? delegateMutation.error.body.error
                        : String(delegateMutation.error)}
                    </div>
                  )}
                  {delegateMutation.data && (
                    <div className="rounded-md border border-emerald-200 bg-emerald-50/50 p-3 text-xs space-y-1">
                      <div className="font-semibold text-emerald-800">Đã cấp ủy quyền thành công</div>
                      <div className="text-slate-700">
                        Mã ủy quyền: <code className="font-mono">{delegateMutation.data.delegation_id}</code>
                      </div>
                    </div>
                  )}
                </section>

                <section className="rounded-lg border border-slate-200 bg-white p-5 space-y-3">
                  <div className="flex items-center gap-2">
                    <ShieldOff className="h-4 w-4 text-rose-600" />
                    <h2 className="text-sm font-semibold text-slate-900">Thu hồi ủy quyền ngay lập tức</h2>
                  </div>
                  <div className="flex gap-2">
                    <input
                      type="text"
                      value={revokeId}
                      onChange={(e) => setRevokeId(e.target.value)}
                      placeholder="Nhập mã ủy quyền..."
                      className="flex-1 rounded-md border border-slate-200 bg-slate-50 px-3 py-1.5 text-sm font-mono focus:border-slate-900 focus:bg-white focus:outline-none"
                    />
                    <button
                      type="button"
                      onClick={() => revokeId.trim() && revokeMutation.mutate()}
                      disabled={revokeMutation.isPending || !revokeId.trim()}
                      className="shrink-0 whitespace-nowrap rounded-md border border-rose-200 bg-rose-50 px-3 py-1.5 text-xs font-medium text-rose-800 hover:bg-rose-100 disabled:opacity-50 cursor-pointer"
                    >
                      Thu hồi ngay
                    </button>
                  </div>
                  {revokeMutation.isError && (
                    <div className="text-xs text-rose-700">
                      {revokeMutation.error instanceof ApiError
                        ? revokeMutation.error.body.error
                        : String(revokeMutation.error)}
                    </div>
                  )}
                  {revokeMutation.isSuccess && (
                    <div className="text-xs text-emerald-700 font-medium">
                      Đã thu hồi quyền của trợ lý AI thành công.
                    </div>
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
                <div className="rounded-control border border-rose-200 bg-rose-50 p-3 text-xs text-rose-700">
                  {metricsMutation.error instanceof ApiError
                    ? metricsMutation.error.message
                    : 'Không thể kết nối tới máy chủ.'}
                </div>
              )}

              {metricsMutation.data && (
                <pre className="rounded-control border border-emerald-200 bg-emerald-50/40 p-3 text-xs font-mono text-ink overflow-auto max-h-40">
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
