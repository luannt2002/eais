import { QueryClient, QueryClientProvider, useQuery } from '@tanstack/react-query'
import { lazy, Suspense, useEffect } from 'react'
import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom'
import { ApiError, getAuthMe } from './api/client'
import { AppShell } from './components/AppShell'
import { isTokenExpired, useSessionStore } from './store/session'

const AccessPage = lazy(() => import('./pages/AccessPage').then((m) => ({ default: m.AccessPage })))
const AnalyticsPage = lazy(() =>
  import('./pages/AnalyticsPage').then((m) => ({ default: m.AnalyticsPage })),
)
const AuthCallbackPage = lazy(() =>
  import('./pages/AuthCallbackPage').then((m) => ({ default: m.AuthCallbackPage })),
)
const EvidencePage = lazy(() =>
  import('./pages/EvidencePage').then((m) => ({ default: m.EvidencePage })),
)
const HomePage = lazy(() => import('./pages/HomePage').then((m) => ({ default: m.HomePage })))
const IngestPage = lazy(() => import('./pages/IngestPage').then((m) => ({ default: m.IngestPage })))
const LoginPage = lazy(() => import('./pages/LoginPage').then((m) => ({ default: m.LoginPage })))
const QueryPage = lazy(() => import('./pages/QueryPage').then((m) => ({ default: m.QueryPage })))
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
  return <div className="p-6 text-sm text-slate-500">Đang tải màn hình...</div>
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
      <div className="min-h-screen grid place-items-center bg-slate-50 text-sm text-slate-500">
        Đang xác thực phiên đăng nhập...
      </div>
    )
  }
  if (forbidden) {
    const errMsg = verify.error instanceof Error ? verify.error.message : 'Tài khoản không được cấp quyền trên tổ chức này.'
    return (
      <div className="min-h-screen grid place-items-center bg-slate-50 p-6">
        <div className="max-w-md w-full rounded-xl border border-amber-200 bg-white p-6 space-y-4 shadow-sm">
          <h1 className="text-base font-semibold text-amber-800">Không có quyền truy cập tổ chức này</h1>
          <p className="text-sm text-slate-600">{errMsg}</p>
          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={() => logout()}
              className="rounded-md bg-slate-900 px-4 py-2 text-sm font-medium text-white hover:bg-slate-800 cursor-pointer"
            >
              Đăng xuất
            </button>
            <button
              type="button"
              onClick={() => void verify.refetch()}
              className="rounded-md border border-slate-300 bg-white px-4 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50 cursor-pointer"
            >
              Thử lại
            </button>
          </div>
        </div>
      </div>
    )
  }
  if (verify.isError || !verify.isSuccess) {
    return (
      <div className="min-h-screen grid place-items-center bg-slate-50 p-6">
        <div className="max-w-md w-full rounded-xl border border-rose-200 bg-white p-6 space-y-4 shadow-sm">
          <h1 className="text-base font-semibold text-rose-700">Không thể xác thực phiên với máy chủ EAIS</h1>
          <p className="text-sm text-slate-600">
            {verify.error instanceof Error ? verify.error.message : 'Máy chủ tạm thời không phản hồi.'}
          </p>
          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={() => void verify.refetch()}
              className="rounded-md bg-slate-900 px-4 py-2 text-sm font-medium text-white hover:bg-slate-800 cursor-pointer"
            >
              Thử lại
            </button>
            <button
              type="button"
              onClick={() => logout()}
              className="rounded-md border border-slate-300 bg-white px-4 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50 cursor-pointer"
            >
              Đăng xuất
            </button>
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
              <Route path="/" element={<HomePage />} />
              <Route path="/query" element={<QueryPage />} />
              <Route path="/ingest" element={<IngestPage />} />
              <Route path="/evidence" element={<EvidencePage />} />
              <Route path="/operations" element={<OperationsPage />} />
              <Route path="/analytics" element={<AnalyticsPage />} />
              <Route path="/governance" element={<GovernancePage />} />
              <Route path="/access" element={<AccessPage />} />
            </Route>
            <Route path="*" element={<Navigate to="/" replace />} />
          </Routes>
        </Suspense>
      </BrowserRouter>
    </QueryClientProvider>
  )
}
