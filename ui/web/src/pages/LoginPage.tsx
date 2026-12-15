import { ChevronDown, LogIn, ShieldCheck } from 'lucide-react'
import { useState } from 'react'
import { Navigate } from 'react-router-dom'
import { isTokenExpired, startSsoLogin, useSessionStore } from '../store/session'

const ALLOW_MANUAL_AUTH =
  import.meta.env.DEV || import.meta.env.VITE_ALLOW_MANUAL_AUTH === 'true'

export function LoginPage() {
  const {
    baseUrl,
    ssoPortalUrl,
    token,
    setBaseUrl,
    setSsoPortalUrl,
    setToken,
  } = useSessionStore()
  const [showAdvanced, setShowAdvanced] = useState(false)
  const [submitting, setSubmitting] = useState(false)
  const [loginError, setLoginError] = useState('')

  if (token.trim().length > 0 && !isTokenExpired(token)) {
    return <Navigate to="/" replace />
  }

  const handleSsoClick = async () => {
    setLoginError('')
    setSubmitting(true)
    try {
      await startSsoLogin(ssoPortalUrl)
    } catch (err: unknown) {
      setLoginError(err instanceof Error ? err.message : 'Không thể khởi tạo phiên SSO.')
      setSubmitting(false)
    }
  }

  return (
    <div className="min-h-screen bg-slate-50 text-slate-900 grid place-items-center p-6">
      <div className="w-full max-w-md space-y-6">
        <div className="rounded-xl border border-slate-200 bg-white p-7 shadow-sm space-y-6">
          <div className="flex items-center gap-3">
            <div className="h-10 w-10 rounded-lg bg-slate-900 text-white flex items-center justify-center shrink-0">
              <ShieldCheck className="h-5 w-5" />
            </div>
            <div>
              <h1 className="text-lg font-semibold tracking-tight text-slate-900">
                EAIS — Kiểm Soát AI Doanh Nghiệp
              </h1>
              <p className="text-xs text-slate-500">
                Đăng nhập bằng tài khoản công ty (OIDC / PKCE)
              </p>
            </div>
          </div>

          <div className="rounded-lg bg-slate-50 border border-slate-200/80 p-4 space-y-2 text-xs text-slate-600 leading-relaxed">
            <p className="font-medium text-slate-800">EAIS bảo vệ doanh nghiệp của bạn như thế nào?</p>
            <ul className="space-y-1.5 list-disc pl-4">
              <li>Chỉ trả lời đúng phạm vi quyền hạn của từng nhân viên &amp; chi nhánh.</li>
              <li>Không bịa số liệu, không để lộ bí mật ra ngoài — luôn kèm bằng chứng gốc.</li>
              <li>Mọi hành động quan trọng đều qua duyệt 4 mắt &amp; lưu nhật ký kiểm toán.</li>
            </ul>
          </div>

          {!ssoPortalUrl.trim() && (
            <div className="rounded-md border border-amber-200 bg-amber-50 p-3 text-xs text-amber-800">
              Chưa cấu hình <code className="font-mono">VITE_SSO_PORTAL_URL</code>. Vui lòng khai báo URL cổng SSO của tổ chức trong biến môi trường.
            </div>
          )}

          {loginError && (
            <div className="rounded-md border border-rose-200 bg-rose-50 p-3 text-xs text-rose-800">
              {loginError}
            </div>
          )}

          <button
            type="button"
            disabled={!ssoPortalUrl.trim() || submitting}
            onClick={() => void handleSsoClick()}
            className="w-full inline-flex items-center justify-center gap-2 rounded-lg bg-blue-600 px-4 py-2.5 text-sm font-semibold text-white hover:bg-blue-700 disabled:opacity-50 disabled:cursor-not-allowed transition-colors cursor-pointer"
          >
            <LogIn className="h-4 w-4" />
            {submitting ? 'Đang chuyển sang cổng SSO...' : 'Đăng nhập bằng tài khoản công ty (SSO)'}
          </button>

          {ALLOW_MANUAL_AUTH && (
            <div className="border-t border-slate-100 pt-3">
              <button
                type="button"
                onClick={() => setShowAdvanced((v) => !v)}
                className="w-full flex items-center justify-between text-xs text-slate-500 hover:text-slate-700 cursor-pointer"
              >
                <span>Cài đặt kết nối nâng cao (chế độ IT / Dev)</span>
                <ChevronDown
                  className={`h-3.5 w-3.5 transition-transform ${showAdvanced ? 'rotate-180' : ''}`}
                />
              </button>

              {showAdvanced && (
                <div className="mt-3 space-y-3 pt-2">
                  <div>
                    <label className="block text-[11px] font-medium text-slate-500 mb-1">
                      Cổng đăng nhập SSO
                    </label>
                    <input
                      type="text"
                      value={ssoPortalUrl}
                      onChange={(e) => setSsoPortalUrl(e.target.value)}
                      placeholder="https://sso.company.com"
                      className="w-full rounded-md border border-slate-200 bg-slate-50 px-3 py-1.5 text-xs font-mono focus:border-slate-900 focus:bg-white focus:outline-none"
                    />
                  </div>
                  <div>
                    <label className="block text-[11px] font-medium text-slate-500 mb-1">
                      Máy chủ API (để trống = tự động)
                    </label>
                    <input
                      type="text"
                      value={baseUrl}
                      onChange={(e) => setBaseUrl(e.target.value)}
                      placeholder="Tự động qua proxy"
                      className="w-full rounded-md border border-slate-200 bg-slate-50 px-3 py-1.5 text-xs font-mono focus:border-slate-900 focus:bg-white focus:outline-none"
                    />
                  </div>
                  <div>
                    <label className="block text-[11px] font-medium text-slate-500 mb-1">
                      Dán mã truy cập thủ công (Bearer Token)
                    </label>
                    <textarea
                      rows={2}
                      value={token}
                      onChange={(e) => setToken(e.target.value)}
                      placeholder="eyJhbGciOi..."
                      className="w-full rounded-md border border-slate-200 bg-slate-50 px-3 py-1.5 text-xs font-mono focus:border-slate-900 focus:bg-white focus:outline-none"
                    />
                  </div>
                </div>
              )}
            </div>
          )}
        </div>
      </div>
    </div>
  )
}
