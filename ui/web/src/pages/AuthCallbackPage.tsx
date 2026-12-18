import { useEffect, useRef, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { ApiError, getAuthMe } from '../api/client'
import { decodeJwtPayload, exchangeSsoCode, useSessionStore } from '../store/session'

export function AuthCallbackPage() {
  const navigate = useNavigate()
  const baseUrl = useSessionStore((s) => s.baseUrl)
  const setToken = useSessionStore((s) => s.setToken)
  const setRememberMe = useSessionStore((s) => s.setRememberMe)
  const logout = useSessionStore((s) => s.logout)
  const [error, setError] = useState('')
  const ranRef = useRef(false)

  useEffect(() => {
    if (ranRef.current) return
    ranRef.current = true

    const params = new URLSearchParams(window.location.search)
    const idpError = (params.get('error_description') || params.get('error') || '').trim()
    const code = (params.get('code') || '').trim()
    const state = (params.get('state') || '').trim()

    window.history.replaceState(null, '', '/auth/callback')

    if (idpError) {
      setError(`Cổng SSO từ chối đăng nhập: ${idpError}`)
      return
    }
    if (!code) {
      setError('Không nhận được mã xác thực (authorization code) từ cổng SSO.')
      return
    }

    exchangeSsoCode(code, state)
      .then(async (res) => {
        const claims = decodeJwtPayload(res.accessToken)
        const tenantHint = String(claims?.tenant_id || '')
        try {
          await getAuthMe({ baseUrl, token: res.accessToken, tenantHint })
        } catch (err: unknown) {
          logout()
          if (err instanceof ApiError && (err.status === 401 || err.status === 403)) {
            setError(
              'Đăng nhập SSO thành công nhưng tài khoản của bạn chưa được quản trị viên cấp quyền vào hệ thống EAIS (hoặc đang bị tạm khóa). Vui lòng liên hệ quản trị viên để được thêm vào tổ chức.',
            )
            return
          }
          setError(
            err instanceof Error
              ? `Không thể xác nhận quyền truy cập với máy chủ EAIS: ${err.message}`
              : 'Không thể xác nhận quyền truy cập với máy chủ EAIS.',
          )
          return
        }
        if (typeof res.rememberMe === 'boolean') {
          setRememberMe(res.rememberMe)
        }
        setToken(res.accessToken)
        navigate('/', { replace: true })
      })
      .catch((err: unknown) => {
        setError(err instanceof Error ? err.message : 'Xác thực SSO thất bại.')
      })
  }, [baseUrl, logout, navigate, setRememberMe, setToken])

  if (error) {
    return (
      <div className="min-h-screen grid place-items-center bg-canvas p-6">
        <div className="max-w-md w-full rounded-card border border-danger/30 bg-surface p-6 space-y-3 shadow-card">
          <h1 className="text-base font-semibold text-danger">Xác thực SSO thất bại</h1>
          <p className="text-sm text-ink-muted">{error}</p>
          <button
            type="button"
            onClick={() => navigate('/login', { replace: true })}
            className="rounded-control bg-brand px-4 py-2 text-sm font-medium text-white hover:bg-brand-hover"
          >
            Quay lại trang đăng nhập
          </button>
        </div>
      </div>
    )
  }

  return (
    <div className="min-h-screen grid place-items-center bg-canvas p-6">
      <div className="text-sm text-ink-muted">Đang xác thực mã PKCE với cổng SSO...</div>
    </div>
  )
}
