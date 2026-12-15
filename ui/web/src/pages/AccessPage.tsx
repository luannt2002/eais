import { useMutation, useQuery } from '@tanstack/react-query'
import { Activity, ChevronDown, KeyRound, Loader2, ShieldOff, UserCheck } from 'lucide-react'
import { useState } from 'react'
import { ApiError, getAuthMe, getMetrics, postDelegate, postRevokeDelegation } from '../api/client'
import { AgentDocsCard } from '../components/AgentDocsCard'
import { AgentKeysPanel } from '../components/AgentKeysPanel'
import { MembersPanel } from '../components/MembersPanel'
import { SessionAndKeyVaultCard } from '../components/SessionAndKeyVaultCard'
import { StatusBadge } from '../components/StatusBadge'
import { decodeJwtPayload, useSessionStore } from '../store/session'

export function AccessPage() {
  const {
    baseUrl,
    ssoPortalUrl,
    token,
    tenantHint,
    setBaseUrl,
    setSsoPortalUrl,
    setToken,
    setTenantHint,
  } = useSessionStore()
  const [agentId, setAgentId] = useState('')
  const [scopesText, setScopesText] = useState('')
  const [ttlSeconds, setTtlSeconds] = useState(300)
  const [revokeId, setRevokeId] = useState('')
  const [showTech, setShowTech] = useState(false)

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
      <header className="min-h-14 px-4 sm:px-6 py-2.5 border-b border-slate-200 bg-white flex flex-wrap items-center justify-between gap-2">
        <h1 className="text-base font-semibold text-slate-900">Quyền hạn &amp; Ủy quyền AI</h1>
        <span className="text-xs text-slate-500">
          Kiểm soát phạm vi truy cập của nhân viên và trợ lý AI tự động
        </span>
      </header>

      <div className="p-4 sm:p-6 grid grid-cols-1 xl:grid-cols-12 gap-4 sm:gap-6 items-start max-w-6xl">
        <section className="xl:col-span-7 rounded-lg border border-slate-200 bg-white p-5 space-y-5">
          <div className="flex items-center justify-between">
            <div className="flex items-center gap-2">
              <KeyRound className="h-4 w-4 text-slate-600" />
              <h2 className="text-sm font-semibold text-slate-900">Thông tin quyền tài khoản của bạn</h2>
            </div>
            <button
              type="button"
              onClick={() => meQuery.refetch()}
              className="text-xs text-blue-600 hover:underline"
            >
              Làm mới
            </button>
          </div>

          {meQuery.isLoading && (
            <div className="text-xs text-slate-500 flex items-center gap-1.5">
              <Loader2 className="h-3.5 w-3.5 animate-spin" /> Đang tải quyền hạn của bạn...
            </div>
          )}

          {meQuery.isError && (
            <div className="text-xs text-rose-700 bg-rose-50 border border-rose-200 rounded p-3">
              {meQuery.error instanceof ApiError
                ? meQuery.error.message
                : 'Không thể tải thông tin tài khoản.'}
            </div>
          )}

          {meQuery.data && (
            <div className="space-y-4">
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3 rounded-lg bg-slate-50 border border-slate-200/80 p-4 text-xs">
                <div>
                  <div className="text-slate-500">Tài khoản</div>
                  <div className="font-semibold text-slate-900 mt-0.5">{meQuery.data.principal_id}</div>
                </div>
                <div>
                  <div className="text-slate-500">Tổ chức đang chọn</div>
                  <div className="font-semibold text-slate-900 mt-0.5">{meQuery.data.active_tenant}</div>
                </div>
                <div>
                  <div className="text-slate-500">Vai trò</div>
                  <div className="flex flex-wrap gap-1 mt-1">
                    {meQuery.data.roles.map((r) => (
                      <StatusBadge key={r} tone="info">
                        {r}
                      </StatusBadge>
                    ))}
                  </div>
                </div>
                <div>
                  <div className="text-slate-500">Phạm vi dữ liệu</div>
                  <div className="mt-1">
                    <StatusBadge tone={meQuery.data.scope_all ? 'warning' : 'success'}>
                      {meQuery.data.scope_all ? 'Toàn công ty' : 'Giới hạn theo chi nhánh/phòng ban'}
                    </StatusBadge>
                  </div>
                </div>
              </div>

              {meQuery.data.memberships.length > 1 && (
                <div className="space-y-2">
                  <div className="text-xs font-medium text-slate-700">
                    Chuyển nhanh giữa các tổ chức bạn được cấp quyền:
                  </div>
                  <div className="flex flex-wrap gap-2">
                    {meQuery.data.memberships.map((m) => {
                      const active = (tenantHint || meQuery.data.active_tenant) === m.tenant_id
                      return (
                        <button
                          key={`${m.tenant_id}:${m.workspace_id || ''}`}
                          type="button"
                          onClick={async () => {
                            try {
                              await getAuthMe({ baseUrl, token, tenantHint: m.tenant_id })
                              setTenantHint(m.tenant_id)
                            } catch {
                              // Keep current valid tenant when target tenant is unavailable/403
                            }
                          }}
                          className={`rounded-md border px-3 py-1.5 text-xs font-medium transition-colors cursor-pointer ${
                            active
                              ? 'border-slate-900 bg-slate-900 text-white'
                              : 'border-slate-200 bg-white text-slate-700 hover:border-slate-400'
                          }`}
                        >
                          {m.tenant_id} ({m.roles.join(', ')})
                        </button>
                      )
                    })}
                  </div>
                </div>
              )}
            </div>
          )}

          <div className="border-t border-slate-200 pt-3">
            <button
              type="button"
              onClick={() => setShowTech((v) => !v)}
              className="w-full flex items-center justify-between text-xs text-slate-500 hover:text-slate-700"
            >
              <span>Chi tiết kỹ thuật &amp; kiểm tra kết nối (dành cho IT)</span>
              <ChevronDown
                className={`h-3.5 w-3.5 transition-transform ${showTech ? 'rotate-180' : ''}`}
              />
            </button>

            {showTech && (
              <div className="mt-3 space-y-3 pt-2">
                <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
                  <div>
                    <label className="block text-[11px] font-medium text-slate-500 mb-1">
                      API Base URL
                    </label>
                    <input
                      type="text"
                      value={baseUrl}
                      onChange={(e) => setBaseUrl(e.target.value)}
                      placeholder="Tự động qua proxy"
                      className="w-full rounded-md border border-slate-200 bg-slate-50 px-3 py-1.5 text-xs font-mono"
                    />
                  </div>
                  <div>
                    <label className="block text-[11px] font-medium text-slate-500 mb-1">
                      SSO Portal URL
                    </label>
                    <input
                      type="text"
                      value={ssoPortalUrl}
                      onChange={(e) => setSsoPortalUrl(e.target.value)}
                      className="w-full rounded-md border border-slate-200 bg-slate-50 px-3 py-1.5 text-xs font-mono"
                    />
                  </div>
                </div>

                <div>
                  <label className="block text-[11px] font-medium text-slate-500 mb-1">
                    Bearer Token hiện tại
                  </label>
                  <textarea
                    rows={2}
                    value={token}
                    onChange={(e) => setToken(e.target.value)}
                    className="w-full rounded-md border border-slate-200 bg-slate-50 px-3 py-1.5 text-xs font-mono resize-none"
                  />
                </div>

                {claims && (
                  <pre className="rounded-md border border-slate-200 bg-slate-50 p-3 text-[11px] font-mono text-slate-700 overflow-auto max-h-36">
                    {JSON.stringify(claims, null, 2)}
                  </pre>
                )}

                <div className="flex items-center justify-between pt-1">
                  <span className="text-xs text-slate-500">Kiểm tra phản hồi máy chủ</span>
                  <button
                    type="button"
                    onClick={() => metricsMutation.mutate()}
                    disabled={metricsMutation.isPending}
                    className="inline-flex items-center gap-1.5 rounded-md bg-slate-900 px-3 py-1.5 text-xs font-medium text-white hover:bg-slate-800 disabled:opacity-50"
                  >
                    {metricsMutation.isPending ? (
                      <Loader2 className="h-3.5 w-3.5 animate-spin" />
                    ) : (
                      <Activity className="h-3.5 w-3.5" />
                    )}
                    Kiểm tra kết nối
                  </button>
                </div>

                {metricsMutation.data && (
                  <pre className="rounded-md border border-emerald-200 bg-emerald-50/40 p-3 text-[11px] font-mono text-slate-800 overflow-auto max-h-36">
                    {JSON.stringify(metricsMutation.data, null, 2)}
                  </pre>
                )}
              </div>
            )}
          </div>
        </section>

        <section className="xl:col-span-5 space-y-4">
          <div className="rounded-lg border border-slate-200 bg-white p-5 space-y-4">
            <div className="flex items-center gap-2">
              <UserCheck className="h-4 w-4 text-slate-600" />
              <h2 className="text-sm font-semibold text-slate-900">
                Cấp quyền tạm thời cho Trợ lý AI
              </h2>
            </div>
            <p className="text-xs text-slate-500 leading-relaxed">
              Cho phép một trợ lý AI tự động làm việc thay bạn trong thời gian ngắn với phạm vi quyền bị giới hạn chặt chẽ.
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
              <button
                type="button"
                onClick={() => delegateMutation.mutate()}
                disabled={delegateMutation.isPending || !agentId.trim()}
                className="w-full inline-flex items-center justify-center gap-2 rounded-md bg-slate-900 px-3.5 py-2 text-sm font-medium text-white hover:bg-slate-800 disabled:opacity-50 cursor-pointer"
              >
                {delegateMutation.isPending && <Loader2 className="h-4 w-4 animate-spin" />}
                Tạo ủy quyền tạm thời
              </button>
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
          </div>

          <div className="rounded-lg border border-slate-200 bg-white p-5 space-y-3">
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
                className="rounded-md border border-rose-200 bg-rose-50 px-3 py-1.5 text-xs font-medium text-rose-800 hover:bg-rose-100 disabled:opacity-50 cursor-pointer"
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
          </div>

          <AgentDocsCard activeTenant={meQuery.data?.active_tenant || tenantHint} />
        </section>
      </div>

      {token.trim() && <SessionAndKeyVaultCard />}
      {token.trim() && <AgentKeysPanel />}
      {token.trim() && <MembersPanel currentPrincipalId={meQuery.data?.principal_id} />}
    </div>
  )
}
