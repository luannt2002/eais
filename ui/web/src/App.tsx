import { QueryClient, QueryClientProvider, useQuery } from '@tanstack/react-query'
import { lazy, Suspense, useEffect } from 'react'
import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom'
import { ApiError, getAuthMe } from './api/client'
import { AppShell } from './components/AppShell'
import { RequireCapability } from './components/RequireCapability'
import { Button } from './components/ui/Button'
import { isTokenExpired, useSessionStore } from './store/session'

const AccessPage = lazy(() => import('./pages/AccessPage').then((m) => ({ default: m.AccessPage })))
const BotsPage = lazy(() => import('./pages/BotsPage').then((m) => ({ default: m.BotsPage })))
const WorkspacesPage = lazy(() =>
  import('./pages/WorkspacesPage').then((m) => ({ default: m.WorkspacesPage })),
)
const WorkspaceDetailPage = lazy(() =>
  import('./pages/WorkspaceDetailPage').then((m) => ({ default: m.WorkspaceDetailPage })),
)
const AnalyticsPage = lazy(() =>
  import('./pages/AnalyticsPage').then((m) => ({ default: m.AnalyticsPage })),
)
const AuthCallbackPage = lazy(() =>
  import('./pages/AuthCallbackPage').then((m) => ({ default: m.AuthCallbackPage })),
)
const EvidencePage = lazy(() =>
  import('./pages/EvidencePage').then((m) => ({ default: m.EvidencePage })),
)
// End-user chat pages kept on disk but hidden from Admin Control Plane console.
// const HomePage = lazy(() => import('./pages/HomePage').then((m) => ({ default: m.HomePage })))
const IngestPage = lazy(() => import('./pages/IngestPage').then((m) => ({ default: m.IngestPage })))
const LoginPage = lazy(() => import('./pages/LoginPage').then((m) => ({ default: m.LoginPage })))
// const QueryPage = lazy(() => import('./pages/QueryPage').then((m) => ({ default: m.QueryPage })))
const GovernancePage = lazy(() =>
  import('./pages/GovernancePage').then((m) => ({ default: m.GovernancePage })),
)
const OperationsPage = lazy(() =>
  import('./pages/OperationsPage').then((m) => ({ default: m.OperationsPage })),
)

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

export function App() {
  return (
    <QueryClientProvider client={queryClient}>
      <BrowserRouter>
        <Suspense fallback={<PageFallback />}>
          <Routes>
            <Route path="/login" element={<LoginPage />} />
            <Route path="/auth/callback" element={<AuthCallbackPage />} />
            <Route element={<RequireAuth />}>
              {/* <Route path="/" element={<HomePage />} /> */}
              <Route path="/" element={<Navigate to="/workspaces" replace />} />
              <Route path="/workspaces" element={<WorkspacesPage />} />
              <Route path="/workspaces/:workspaceId" element={<WorkspaceDetailPage />} />
              <Route
                path="/bots"
                element={
                  <RequireCapability anyOf={['agents.manage', 'workspaces.manage']}>
                    <BotsPage />
                  </RequireCapability>
                }
              />
              {/* <Route path="/query" element={<QueryPage />} /> */}
              <Route path="/query" element={<Navigate to="/workspaces" replace />} />
              <Route path="/ingest" element={<IngestPage />} />
              <Route path="/evidence" element={<EvidencePage />} />
              <Route
                path="/operations"
                element={
                  <RequireCapability anyOf={['reports.manage', 'sql.admin', 'tools.manage']}>
                    <OperationsPage />
                  </RequireCapability>
                }
              />
              <Route path="/analytics" element={<AnalyticsPage />} />
              <Route
                path="/governance"
                element={
                  <RequireCapability anyOf={['approvals.decide', 'compliance.export', 'config.manage']}>
                    <GovernancePage />
                  </RequireCapability>
                }
              />
              <Route
                path="/access"
                element={
                  <RequireCapability anyOf={['members.manage', 'rbac.manage', 'keys.manage']}>
                    <AccessPage />
                  </RequireCapability>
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
