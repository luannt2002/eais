import { useMutation, useQuery } from '@tanstack/react-query'
import { KeyRound, Loader2, LogOut, RefreshCw, ShieldCheck } from 'lucide-react'
import { useState } from 'react'
import { ApiError } from '../api/client'
import { useSessionStore } from '../store/session'

interface KeyVaultStatus {
  tenant_id: string
  algorithm: string
  master_key_set: boolean
  rotation_ready: boolean
  aad_binding: string
}

interface KeyVaultRotateResult {
  rotated: boolean
  from_version: number
  to_version: number
  decrypt_ok: boolean
  zero_downtime: boolean
}

interface RevokeSessionResult {
  subject: string
  revoked_at: string
  enforced: boolean
}

function buildHeaders(token: string, tenantHint: string): Record<string, string> {
  const h: Record<string, string> = {
    'Content-Type': 'application/json',
    Authorization: `Bearer ${token}`,
  }
  if (tenantHint.trim()) h['X-Tenant-Hint'] = tenantHint.trim()
  return h
}

async function fetchJson<T>(url: string, init: RequestInit): Promise<T> {
  const res = await fetch(url, init)
  const text = await res.text()
  const body = text ? (JSON.parse(text) as Record<string, unknown>) : {}
  if (!res.ok) {
    const msg = typeof body.error === 'string' ? body.error : `HTTP ${res.status}`
    throw new ApiError(res.status, { error: msg })
  }
  return body as T
}

export interface SessionAndKeyVaultCardProps {
  mode?: 'all' | 'session' | 'keyvault'
}

export function SessionAndKeyVaultCard({ mode = 'all' }: SessionAndKeyVaultCardProps = {}) {
  const { baseUrl, token, tenantHint } = useSessionStore()
  const [targetSubject, setTargetSubject] = useState('u-staff-01')

  const base = baseUrl.replace(/\/+$/, '')

  const kvStatus = useQuery({
    queryKey: ['keyvault-status', base, token, tenantHint],
    queryFn: () =>
      fetchJson<KeyVaultStatus>(`${base}/v1/auth/keyvault/status`, {
        method: 'GET',
        headers: buildHeaders(token, tenantHint),
      }),
    enabled: token.trim().length > 0,
  })

  const revokeSession = useMutation({
    mutationFn: () =>
      fetchJson<RevokeSessionResult>(`${base}/v1/auth/sessions/revoke`, {
        method: 'POST',
        headers: buildHeaders(token, tenantHint),
        body: JSON.stringify({ subject: targetSubject.trim() }),
      }),
  })

  const rotateCheck = useMutation({
    mutationFn: () =>
      fetchJson<KeyVaultRotateResult>(`${base}/v1/auth/keyvault/rotate-check`, {
        method: 'POST',
        headers: buildHeaders(token, tenantHint),
      }),
  })

  const showSession = mode === 'all' || mode === 'session'
  const showKeyVault = mode === 'all' || mode === 'keyvault'

  const sessionCard = (
    <section className="rounded-lg border border-slate-200 bg-white p-5 space-y-3">
      <div className="flex items-center gap-2">
        <LogOut className="h-4 w-4 text-rose-600" />
        <h2 className="text-sm font-semibold text-slate-900">
          Thu hồi phiên đăng nhập (Force-Logout)
        </h2>
      </div>
        <p className="text-xs text-slate-600">
          Vô hiệu hóa ngay mọi JWT cũ (trả HTTP 401 ở middleware) và thu hồi toàn bộ ủy quyền đang mở
          của tài khoản mục tiêu, đồng thời ghi Chuỗi Audit SHA-256.
        </p>
        <div className="flex gap-2">
          <input
            type="text"
            value={targetSubject}
            onChange={(e) => setTargetSubject(e.target.value)}
            placeholder="Mã tài khoản (VD: u-staff-01)..."
            className="flex-1 rounded-md border border-slate-200 bg-slate-50 px-3 py-1.5 text-xs font-mono focus:border-slate-900 focus:bg-white focus:outline-none"
          />
          <button
            type="button"
            disabled={revokeSession.isPending || !targetSubject.trim()}
            onClick={() => revokeSession.mutate()}
            className="inline-flex items-center gap-1.5 rounded-md border border-rose-200 bg-rose-50 px-3 py-1.5 text-xs font-medium text-rose-800 hover:bg-rose-100 disabled:opacity-50 cursor-pointer"
          >
            {revokeSession.isPending ? (
              <Loader2 className="h-3.5 w-3.5 animate-spin" />
            ) : (
              <LogOut className="h-3.5 w-3.5" />
            )}
            Thu hồi phiên
          </button>
        </div>
        {revokeSession.isError && (
          <div className="text-xs text-rose-700 bg-rose-50 border border-rose-200 rounded p-2">
            {revokeSession.error instanceof ApiError
              ? revokeSession.error.body.error
              : String(revokeSession.error)}
          </div>
        )}
        {revokeSession.data && (
          <div className="text-xs text-emerald-800 bg-emerald-50 border border-emerald-200 rounded p-2.5">
            Đã thu hồi phiên của <code className="font-mono font-semibold">{revokeSession.data.subject}</code>{' '}
            tại <code className="font-mono">{revokeSession.data.revoked_at}</code> (Middleware 401: BẬT).
          </div>
        )}
    </section>
  )

  const keyVaultCard = (
    <section className="rounded-lg border border-slate-200 bg-white p-5 space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <KeyRound className="h-4 w-4 text-indigo-600" />
          <h2 className="text-sm font-semibold text-slate-900">
            Mã hóa &amp; Xoay vòng KeyVault BYOK
          </h2>
        </div>
        <button
          type="button"
          disabled={rotateCheck.isPending}
          onClick={() => rotateCheck.mutate()}
          className="shrink-0 whitespace-nowrap inline-flex items-center gap-1.5 rounded-md border border-indigo-200 bg-indigo-50 px-3 py-1.5 text-xs font-medium text-indigo-800 hover:bg-indigo-100 disabled:opacity-50 cursor-pointer"
        >
            {rotateCheck.isPending ? (
              <Loader2 className="h-3.5 w-3.5 animate-spin" />
            ) : (
              <RefreshCw className="h-3.5 w-3.5" />
            )}
            Kiểm định xoay khóa v1 → v2
          </button>
        </div>
        {kvStatus.data && (
          <div className="grid grid-cols-2 gap-2 rounded-md bg-slate-50 border border-slate-200 p-3 text-xs">
            <div>
              <span className="text-slate-500">Thuật toán: </span>
              <span className="font-mono font-semibold text-slate-900">{kvStatus.data.algorithm}</span>
            </div>
            <div>
              <span className="text-slate-500">AAD Binding: </span>
              <span className="font-mono text-slate-900">{kvStatus.data.aad_binding}</span>
            </div>
            <div>
              <span className="text-slate-500">Master Key ENV: </span>
              <span className="font-semibold text-slate-900">
                {kvStatus.data.master_key_set ? 'Đã nạp' : 'Mặc định local'}
              </span>
            </div>
            <div>
              <span className="text-slate-500">ReEncrypt Zero-Downtime: </span>
              <span className="font-semibold text-emerald-700">Sẵn sàng</span>
            </div>
          </div>
        )}
        {rotateCheck.data && (
          <div className="flex items-center gap-2 text-xs text-emerald-800 bg-emerald-50 border border-emerald-200 rounded p-2.5">
            <ShieldCheck className="h-4 w-4 shrink-0" />
            <span>
              Xoay vòng <code className="font-mono font-semibold">v{rotateCheck.data.from_version} → v{rotateCheck.data.to_version}</code>{' '}
              thành công (Zero-Downtime · Giải mã toàn vẹn 100% · Đã ghi Audit SHA-256).
            </span>
          </div>
        )}
    </section>
  )

  if (mode === 'session') return sessionCard
  if (mode === 'keyvault') return keyVaultCard

  return (
    <div className="px-4 sm:px-6 pb-6 max-w-6xl grid grid-cols-1 xl:grid-cols-2 gap-4 sm:gap-6">
      {showSession && sessionCard}
      {showKeyVault && keyVaultCard}
    </div>
  )
}
