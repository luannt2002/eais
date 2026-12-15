import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { KeyRound, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { ApiError, deleteByokKey, getByokKeys, postByokKey } from '../api/client'
import { useIsAdmin } from '../hooks/useIsAdmin'
import { useSessionStore } from '../store/session'
import { StatusBadge } from './StatusBadge'

export function ByokKeysCard() {
  const { baseUrl, token, tenantHint } = useSessionStore()
  const qc = useQueryClient()
  const isAdmin = useIsAdmin()
  const [provider, setProvider] = useState('')
  const [label, setLabel] = useState('')
  const [apiKey, setApiKey] = useState('')
  const [notice, setNotice] = useState('')

  const keysQuery = useQuery({
    queryKey: ['byok-keys', baseUrl, token, tenantHint],
    queryFn: () => getByokKeys({ baseUrl, token, tenantHint }),
    enabled: token.trim().length > 0 && isAdmin,
  })

  const saveKey = useMutation({
    mutationFn: () =>
      postByokKey(
        { baseUrl, token, tenantHint },
        { provider: provider.trim(), label: label.trim(), api_key: apiKey.trim() },
      ),
    onSuccess: (meta) => {
      setApiKey('')
      setLabel('')
      setProvider('')
      setNotice(`Đã mã hóa AES-GCM và lưu khóa ${meta.provider} (••••${meta.last4}).`)
      void qc.invalidateQueries({ queryKey: ['byok-keys'] })
      void qc.invalidateQueries({ queryKey: ['audit-chain'] })
    },
  })

  const removeKey = useMutation({
    mutationFn: (prov: string) => deleteByokKey({ baseUrl, token, tenantHint }, prov),
    onSuccess: (res) => {
      setNotice(`Đã thu hồi khóa BYOK của ${res.provider}.`)
      void qc.invalidateQueries({ queryKey: ['byok-keys'] })
      void qc.invalidateQueries({ queryKey: ['audit-chain'] })
    },
  })

  if (!isAdmin) {
    return (
      <div className="rounded-lg border border-slate-200 bg-slate-50 p-4 text-sm text-slate-600">
        Khu vực này chỉ dành cho quản trị viên (vai trò admin).
      </div>
    )
  }

  return (
    <div className="rounded-lg border border-slate-200 bg-white p-4 space-y-3">
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <KeyRound className="h-4 w-4 text-slate-600" />
          <h3 className="text-xs font-semibold text-slate-900">Khóa AI riêng (BYOK · AES-GCM Zero-Readback)</h3>
        </div>
        {keysQuery.data && (
          <StatusBadge tone={keysQuery.data.kek_enabled ? 'success' : 'warning'}>
            {keysQuery.data.kek_enabled ? 'KeyVault sẵn sàng' : 'Chưa cấu hình EAIS_BYOK_KEK'}
          </StatusBadge>
        )}
      </div>

      {notice && (
        <div className="rounded-md border border-emerald-200 bg-emerald-50 p-2 text-xs text-emerald-800">
          {notice}
        </div>
      )}
      {saveKey.isError && (
        <div className="rounded-md border border-rose-200 bg-rose-50 p-2 text-xs text-rose-700">
          {saveKey.error instanceof ApiError ? saveKey.error.message : 'Lưu khóa BYOK thất bại.'}
        </div>
      )}

      <div className="grid grid-cols-1 md:grid-cols-3 gap-2">
        <input
          type="text"
          value={provider}
          onChange={(e) => setProvider(e.target.value)}
          placeholder="Provider (vd: chat_completions)"
          className="rounded-md border border-slate-200 bg-slate-50 px-2.5 py-1.5 text-xs focus:border-slate-900 focus:bg-white focus:outline-none"
        />
        <input
          type="text"
          value={label}
          onChange={(e) => setLabel(e.target.value)}
          placeholder="Nhãn hiển thị"
          className="rounded-md border border-slate-200 bg-slate-50 px-2.5 py-1.5 text-xs focus:border-slate-900 focus:bg-white focus:outline-none"
        />
        <input
          type="password"
          value={apiKey}
          onChange={(e) => setApiKey(e.target.value)}
          placeholder="API Key (chỉ mã hóa 1 chiều)"
          className="rounded-md border border-slate-200 bg-slate-50 px-2.5 py-1.5 text-xs font-mono focus:border-slate-900 focus:bg-white focus:outline-none"
        />
      </div>
      <div className="flex justify-end">
        <button
          type="button"
          disabled={!provider.trim() || apiKey.trim().length < 8 || saveKey.isPending}
          onClick={() => {
            setNotice('')
            saveKey.mutate()
          }}
          className="rounded-md bg-slate-900 px-3 py-1.5 text-xs font-medium text-white hover:bg-slate-800 disabled:opacity-50 cursor-pointer"
        >
          {saveKey.isPending ? 'Đang mã hóa...' : 'Lưu / Xoay khóa BYOK'}
        </button>
      </div>

      {keysQuery.data?.keys.length ? (
        <div className="divide-y divide-slate-100 rounded-md border border-slate-200">
          {keysQuery.data.keys.map((k) => (
            <div key={k.provider} className="px-3 py-2 flex items-center justify-between gap-2 text-xs">
              <div className="min-w-0">
                <span className="font-semibold text-slate-900">{k.provider}</span>
                {k.label && <span className="text-slate-500 ml-1.5">({k.label})</span>}
                <span className="font-mono text-slate-500 ml-2">••••{k.last4}</span>
              </div>
              <button
                type="button"
                onClick={() => removeKey.mutate(k.provider)}
                disabled={removeKey.isPending}
                className="inline-flex items-center gap-1 rounded border border-rose-200 px-2 py-0.5 text-[11px] text-rose-700 hover:bg-rose-50 cursor-pointer"
              >
                <Trash2 className="h-3 w-3" />
                Thu hồi
              </button>
            </div>
          ))}
        </div>
      ) : (
        <div className="text-xs text-slate-500">Chưa gắn khóa AI riêng nào cho tổ chức này.</div>
      )}
    </div>
  )
}
