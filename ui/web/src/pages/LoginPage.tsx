import { CheckCircle2, ChevronDown, Lock, LogIn, ShieldCheck, Sparkles } from 'lucide-react'
import { useState } from 'react'
import { Navigate } from 'react-router-dom'
import { Button } from '../components/ui/Button'
import { Field, TextArea, TextInput } from '../components/ui/Field'
import { InlineAlert } from '../components/ui/InlineAlert'
import { isTokenExpired, startSsoLogin, useSessionStore } from '../store/session'

const ALLOW_MANUAL_AUTH =
  import.meta.env.DEV || import.meta.env.VITE_ALLOW_MANUAL_AUTH === 'true'

const TRUST_PILLARS = [
  {
    icon: Lock,
    title: 'Cô lập đa khách hàng & Phân quyền chặt',
    desc: 'Mỗi Workspace và Bot chỉ đọc đúng phạm vi dữ liệu được cấp qua FORCE RLS & RBAC.',
  },
  {
    icon: CheckCircle2,
    title: 'Số liệu kiểm toán tuyệt đối, kèm bằng chứng',
    desc: 'Không bịa số, không lộ bí mật — đối chiếu bằng số học chính xác và trích dẫn gốc.',
  },
  {
    icon: Sparkles,
    title: 'Duyệt 4 mắt & Nhật ký bất biến',
    desc: 'Mọi thao tác ghi dữ liệu quan trọng đều có người duyệt và lưu chuỗi kiểm toán.',
  },
]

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
    <div className="min-h-screen bg-canvas text-ink grid grid-cols-1 lg:grid-cols-12">
      <aside className="hidden lg:flex lg:col-span-5 relative overflow-hidden bg-brand-gradient text-white p-10 flex-col justify-between">
        <div
          className="pointer-events-none absolute inset-0 opacity-20"
          style={{ background: 'radial-gradient(circle at 18% 82%, #ffffff 0%, transparent 55%)' }}
          aria-hidden="true"
        />
        <div className="relative z-10 flex items-center gap-3">
          <div className="h-10 w-10 rounded-control bg-surface/15 backdrop-blur border border-white/25 flex items-center justify-center">
            <ShieldCheck className="h-5 w-5 text-white" />
          </div>
          <div>
            <p className="text-base font-semibold tracking-tight">EAIS Control Plane</p>
            <p className="text-xs text-white/75">Enterprise AI System</p>
          </div>
        </div>

        <div className="relative z-10 space-y-8 max-w-md">
          <div className="space-y-3">
            <h2 className="text-3xl font-semibold tracking-tight leading-tight">
              Kiểm soát AI doanh nghiệp an toàn, minh bạch và đo lường được.
            </h2>
            <p className="text-sm text-white/80 leading-relaxed">
              Quản trị tập trung Workspace, Bot hỏi đáp tài liệu, Bot phân tích Database và kiểm toán tuân thủ trên một nền tảng duy nhất.
            </p>
          </div>

          <div className="space-y-4">
            {TRUST_PILLARS.map((item) => {
              const Icon = item.icon
              return (
                <div key={item.title} className="flex items-start gap-3">
                  <div className="mt-0.5 flex h-8 w-8 shrink-0 items-center justify-center rounded-control bg-surface/15 border border-white/20">
                    <Icon className="h-4 w-4 text-white" />
                  </div>
                  <div className="space-y-0.5">
                    <p className="text-sm font-medium text-white">{item.title}</p>
                    <p className="text-xs text-white/75 leading-relaxed">{item.desc}</p>
                  </div>
                </div>
              )
            })}
          </div>
        </div>

        <p className="relative z-10 text-xs text-white/65">
          Xác thực tập trung OIDC / PKCE · Chuỗi kiểm toán không thể sửa xóa
        </p>
      </aside>

      <main className="lg:col-span-7 flex items-center justify-center p-6 sm:p-10">
        <div className="w-full max-w-md space-y-6">
          <div className="rounded-pop border border-line bg-surface p-8 shadow-pop space-y-6">
            <div className="space-y-2">
              <div className="flex items-center gap-2.5 lg:hidden mb-3">
                <div className="h-9 w-9 rounded-control bg-brand-gradient text-white shadow-brand flex items-center justify-center">
                  <ShieldCheck className="h-5 w-5" />
                </div>
                <span className="text-sm font-semibold text-ink">EAIS Control Plane</span>
              </div>
              <h1 className="text-2xl font-semibold tracking-tight text-ink flex items-center gap-2">
                <span>Đăng nhập hệ thống</span>
                <span className="brand-dot shrink-0" aria-hidden="true" />
              </h1>
              <p className="text-sm text-ink-muted">
                Sử dụng tài khoản doanh nghiệp (SSO) để vào không gian làm việc của bạn.
              </p>
            </div>

            {!ssoPortalUrl.trim() && (
              <InlineAlert tone="warning">
                Chưa cấu hình <code className="font-mono">VITE_SSO_PORTAL_URL</code>. Vui lòng khai báo URL cổng SSO trong biến môi trường.
              </InlineAlert>
            )}

            {loginError && <InlineAlert tone="danger">{loginError}</InlineAlert>}

            <Button
              variant="brand"
              size="md"
              className="w-full py-3 text-sm"
              loading={submitting}
              disabled={!ssoPortalUrl.trim()}
              icon={<LogIn className="h-4 w-4" />}
              onClick={() => void handleSsoClick()}
            >
              {submitting ? 'Đang chuyển sang cổng SSO...' : 'Đăng nhập bằng tài khoản công ty (SSO)'}
            </Button>

            {ALLOW_MANUAL_AUTH && (
              <div className="border-t border-line pt-4">
                <button
                  type="button"
                  onClick={() => setShowAdvanced((v) => !v)}
                  className="w-full flex items-center justify-between text-xs font-medium text-ink-subtle hover:text-ink cursor-pointer"
                >
                  <span>Cài đặt kết nối nâng cao (IT / Dev)</span>
                  <ChevronDown
                    className={`h-3.5 w-3.5 transition-transform ${showAdvanced ? 'rotate-180' : ''}`}
                  />
                </button>

                {showAdvanced && (
                  <div className="mt-4 space-y-3">
                    <Field label="Cổng đăng nhập SSO">
                      <TextInput
                        value={ssoPortalUrl}
                        onChange={(e) => setSsoPortalUrl(e.target.value)}
                        placeholder="https://sso.company.com"
                        className="font-mono"
                      />
                    </Field>
                    <Field label="Máy chủ API (để trống = tự động)">
                      <TextInput
                        value={baseUrl}
                        onChange={(e) => setBaseUrl(e.target.value)}
                        placeholder="Tự động qua proxy"
                        className="font-mono"
                      />
                    </Field>
                    <Field label="Dán mã truy cập thủ công (Bearer Token)">
                      <TextArea
                        rows={2}
                        value={token}
                        onChange={(e) => setToken(e.target.value)}
                        placeholder="eyJhbGciOi..."
                        className="font-mono"
                      />
                    </Field>
                  </div>
                )}
              </div>
            )}
          </div>
        </div>
      </main>
    </div>
  )
}
