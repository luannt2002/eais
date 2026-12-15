import { useEffect, useRef, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { exchangeSsoCode, useSessionStore } from '../store/session'

export function AuthCallbackPage() {
  const navigate = useNavigate()
  const setToken = useSessionStore((s) => s.setToken)
  const setRememberMe = useSessionStore((s) => s.setRememberMe)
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
      .then((res) => {
        if (typeof res.rememberMe === 'boolean') {
          setRememberMe(res.rememberMe)
        }
        setToken(res.accessToken)
        navigate('/', { replace: true })
      })
      .catch((err: unknown) => {
        setError(err instanceof Error ? err.message : 'Xác thực SSO thất bại.')
      })
  }, [navigate, setRememberMe, setToken])

  if (error) {
    return (
      <div className="min-h-screen grid place-items-center bg-slate-50 p-6">
        <div className="max-w-md w-full rounded-xl border border-rose-200 bg-white p-6 space-y-3 shadow-sm">
          <h1 className="text-base font-semibold text-rose-700">Xác thực SSO thất bại</h1>
          <p className="text-sm text-slate-600">{error}</p>
          <button
            type="button"
            onClick={() => navigate('/login', { replace: true })}
            className="rounded-md bg-slate-900 px-4 py-2 text-sm font-medium text-white hover:bg-slate-800 cursor-pointer"
          >
            Quay lại trang đăng nhập
          </button>
        </div>
      </div>
    )
  }

  return (
    <div className="min-h-screen grid place-items-center bg-slate-50 p-6">
      <div className="text-sm text-slate-600">Đang xác thực mã PKCE với cổng SSO...</div>
    </div>
  )
}
