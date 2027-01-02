import { QueryClient, QueryClientProvider, useQuery } from '@tanstack/react-query'
import { lazy, Suspense, useEffect } from 'react'
import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom'
import { ApiError, getAuthMe, getCapabilities } from './api/client'
import { AppShell } from './components/AppShell'
// import { RequireCapability } from './components/RequireCapability'
import { Button } from './components/ui/Button'
import { isTokenExpired, useSessionStore } from './store/session'

const WorkspacesPage = lazy(() =>
  import('./pages/WorkspacesPage').then((m) => ({ default: m.WorkspacesPage })),
)
const WorkspaceDetailPage = lazy(() =>
  import('./pages/WorkspaceDetailPage').then((m) => ({ default: m.WorkspaceDetailPage })),
)
const GovernancePage = lazy(() =>
  import('./pages/GovernancePage').then((m) => ({ default: m.GovernancePage })),
)
const AnalyticsPage = lazy(() =>
  import('./pages/AnalyticsPage').then((m) => ({ default: m.AnalyticsPage })),
)
const AccessPage = lazy(() => import('./pages/AccessPage').then((m) => ({ default: m.AccessPage })))
const SheetOpsPage = lazy(() => import('./pages/SheetOpsPage').then((m) => ({ default: m.SheetOpsPage })))
const SalesHubPage = lazy(() =>
  import('./modules/chatbot/SalesHubPage').then((m) => ({ default: m.SalesHubPage })),
)
const AuthCallbackPage = lazy(() =>
  import('./pages/AuthCallbackPage').then((m) => ({ default: m.AuthCallbackPage })),
)
const LoginPage = lazy(() => import('./pages/LoginPage').then((m) => ({ default: m.LoginPage })))

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      refetchOnWindowFocus: false,
      retry: false,
    },
  },
})

function PageFallback() {
  return <div className="p-6 text-sm text-ink-subtle">Đang tải màn hình...</div>
}

function RequireAuth() {
  const { baseUrl, token, tenantHint, logout } = useSessionStore()
  const trimmed = token.trim()
  const expired = trimmed.length > 0 && isTokenExpired(trimmed)

  const verify = useQuery({
    queryKey: ['auth-guard', baseUrl, trimmed, tenantHint],
    queryFn: () => getAuthMe({ baseUrl, token: trimmed, tenantHint }),
    enabled: trimmed.length > 0 && !expired,
    retry: false,
  })

  const unauthorized = verify.error instanceof ApiError && verify.error.status === 401
  const forbidden = verify.error instanceof ApiError && verify.error.status === 403

  useEffect(() => {
    if (expired || unauthorized) {
      logout()
    }
  }, [expired, unauthorized, logout])

  if (!trimmed || expired || unauthorized) {
    return <Navigate to="/login" replace />
  }
  if (verify.isLoading) {
    return (
      <div className="min-h-screen grid place-items-center bg-canvas text-sm text-ink-subtle">
        Đang xác thực phiên đăng nhập...
      </div>
    )
  }
  if (forbidden) {
    const errMsg = verify.error instanceof Error ? verify.error.message : 'Tài khoản không được cấp quyền trên tổ chức này.'
    return (
      <div className="min-h-screen grid place-items-center bg-canvas p-6">
        <div className="max-w-md w-full rounded-card border border-warn/40 bg-surface p-6 space-y-4 shadow-card">
          <h1 className="text-base font-semibold text-warn">Không có quyền truy cập tổ chức này</h1>
          <p className="text-sm text-ink-muted">{errMsg}</p>
          <div className="flex items-center gap-2">
            <Button variant="primary" size="md" onClick={() => logout()}>
              Đăng xuất
            </Button>
            <Button variant="secondary" size="md" onClick={() => void verify.refetch()}>
              Thử lại
            </Button>
          </div>
        </div>
      </div>
    )
  }
  if (verify.isError || !verify.isSuccess) {
    return (
      <div className="min-h-screen grid place-items-center bg-canvas p-6">
        <div className="max-w-md w-full rounded-card border border-danger/40 bg-surface p-6 space-y-4 shadow-card">
          <h1 className="text-base font-semibold text-danger">Không thể xác thực phiên với máy chủ EAIS</h1>
          <p className="text-sm text-ink-muted">
            {verify.error instanceof Error ? verify.error.message : 'Máy chủ tạm thời không phản hồi.'}
          </p>
          <div className="flex items-center gap-2">
            <Button variant="primary" size="md" onClick={() => void verify.refetch()}>
              Thử lại
            </Button>
            <Button variant="secondary" size="md" onClick={() => logout()}>
              Đăng xuất
            </Button>
          </div>
        </div>
      </div>
    )
  }
  return <AppShell />
}

function SmartHomeRedirect() {
  const { baseUrl, token, tenantHint } = useSessionStore()
  const meQuery = useQuery({
    queryKey: ['auth-me', baseUrl, token, tenantHint],
    queryFn: () => getAuthMe({ baseUrl, token, tenantHint }),
    enabled: token.trim().length > 0,
    retry: false,
  })
  if (meQuery.isLoading) return <PageFallback />
  const me = meQuery.data
  const fullScope = Boolean(me?.scope_all && !me?.delegated)
  const caps = new Set(me?.capabilities ?? [])
  const canWorkspaces =
    fullScope ||
    ['workspaces.manage', 'documents.manage', 'agents.manage', 'ask.knowledge', 'knowledge.read'].some((c) => caps.has(c))
  if (canWorkspaces) return <Navigate to="/workspaces" replace />
  if (caps.has('sheetops.use') || caps.has('sheetops.manage')) return <Navigate to="/sheetops" replace />
  return <Navigate to="/workspaces" replace />
}

function ModuleRouteGuard({
  anyCapabilities,
  moduleName,
  fallback,
  children,
}: {
  anyCapabilities: string[]
  moduleName?: string
  fallback: string
  children: React.ReactNode
}) {
  const { baseUrl, token, tenantHint } = useSessionStore()
  const meQuery = useQuery({
    queryKey: ['auth-me', baseUrl, token, tenantHint],
    queryFn: () => getAuthMe({ baseUrl, token, tenantHint }),
    enabled: token.trim().length > 0,
    retry: false,
  })
  const capsQuery = useQuery({
    queryKey: ['capabilities', baseUrl, token, tenantHint],
    queryFn: () => getCapabilities({ baseUrl, token, tenantHint }),
    enabled: Boolean(moduleName) && token.trim().length > 0,
    retry: false,
  })
  if (meQuery.isLoading || (moduleName && capsQuery.isLoading)) return <PageFallback />
  const me = meQuery.data
  if (!me) return <Navigate to="/login" replace />
  if (moduleName && capsQuery.data && !capsQuery.data.enabled_modules.includes(moduleName)) {
    return <Navigate to={fallback} replace />
  }
  const fullScope = Boolean(me.scope_all && !me.delegated)
  const caps = new Set(me.capabilities ?? [])
  const allowed = fullScope || anyCapabilities.length === 0 || anyCapabilities.some((c) => caps.has(c))
  if (!allowed) return <Navigate to={fallback} replace />
  return <>{children}</>
}

export function App() {
  return (
    <QueryClientProvider client={queryClient}>
      <BrowserRouter>
        <Suspense fallback={<PageFallback />}>
          <Routes>
            <Route path="/login" element={<LoginPage />} />
            <Route path="/auth/callback" element={<AuthCallbackPage />} />
            <Route element={<RequireAuth />}>
              <Route path="/" element={<SmartHomeRedirect />} />
              <Route
                path="/sales-hub"
                element={
                  <ModuleRouteGuard
                    moduleName="chatbot"
                    anyCapabilities={['workspaces.manage', 'documents.manage', 'agents.manage', 'ask.knowledge', 'knowledge.read']}
                    fallback="/"
                  >
                    <SalesHubPage />
                  </ModuleRouteGuard>
                }
              />
              <Route
                path="/workspaces"
                element={
                  <ModuleRouteGuard
                    anyCapabilities={['workspaces.manage', 'documents.manage', 'agents.manage', 'ask.knowledge', 'knowledge.read']}
                    fallback="/sheetops"
                  >
                    <WorkspacesPage />
                  </ModuleRouteGuard>
                }
              />
              <Route
                path="/workspaces/:workspaceId"
                element={
                  <ModuleRouteGuard
                    anyCapabilities={['workspaces.manage', 'documents.manage', 'agents.manage', 'ask.knowledge', 'knowledge.read']}
                    fallback="/sheetops"
                  >
                    <WorkspaceDetailPage />
                  </ModuleRouteGuard>
                }
              />
              <Route
                path="/workspaces/:workspaceId/bots/:botId"
                element={
                  <ModuleRouteGuard
                    anyCapabilities={['workspaces.manage', 'documents.manage', 'agents.manage', 'ask.knowledge', 'knowledge.read']}
                    fallback="/sheetops"
                  >
                    <WorkspaceDetailPage />
                  </ModuleRouteGuard>
                }
              />
              <Route
                path="/governance"
                element={
                  <ModuleRouteGuard
                    anyCapabilities={['approvals.decide', 'compliance.export', 'config.manage', 'metrics.read']}
                    fallback="/"
                  >
                    <GovernancePage />
                  </ModuleRouteGuard>
                }
              />
              <Route
                path="/sheetops/*"
                element={
                  <ModuleRouteGuard anyCapabilities={['sheetops.use', 'sheetops.manage']} fallback="/">
                    <SheetOpsPage />
                  </ModuleRouteGuard>
                }
              />
              <Route
                path="/analytics"
                element={
                  <ModuleRouteGuard anyCapabilities={['metrics.read', 'config.manage']} fallback="/">
                    <AnalyticsPage />
                  </ModuleRouteGuard>
                }
              />
              <Route
                path="/access"
                element={
                  <ModuleRouteGuard anyCapabilities={['members.manage', 'rbac.manage', 'keys.manage']} fallback="/">
                    <AccessPage />
                  </ModuleRouteGuard>
                }
              />
            </Route>
            <Route path="*" element={<Navigate to="/" replace />} />
          </Routes>
        </Suspense>
      </BrowserRouter>
    </QueryClientProvider>
  )
}
