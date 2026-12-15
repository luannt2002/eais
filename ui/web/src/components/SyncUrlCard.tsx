import { useMutation } from '@tanstack/react-query'
import { Link2, Loader2 } from 'lucide-react'
import { useState } from 'react'
import { ApiError, postSyncDocumentUrl } from '../api/client'
import { useSessionStore } from '../store/session'

export function SyncUrlCard({ onSynced }: { onSynced: () => void }) {
  const { baseUrl, token, tenantHint } = useSessionStore()
  const [name, setName] = useState('')
  const [url, setUrl] = useState('')
  const [notice, setNotice] = useState('')

  const syncMutation = useMutation({
    mutationFn: () => postSyncDocumentUrl({ baseUrl, token, tenantHint }, { name: name.trim(), url: url.trim() }),
    onSuccess: (res) => {
      setName('')
      setUrl('')
      setNotice(`Đã đồng bộ "${res.document_id}" (${res.total_chunks} đoạn, trạng thái ${res.status}) vào PostgreSQL.`)
      onSynced()
    },
  })

  return (
    <div className="rounded-lg border border-slate-200 bg-white p-5 space-y-3">
      <div className="flex items-center gap-2">
        <Link2 className="h-4 w-4 text-slate-600" />
        <h2 className="text-sm font-semibold text-slate-900">
          Đồng bộ trực tiếp từ Google Sheets / Google Docs URL
        </h2>
      </div>
      <p className="text-xs text-slate-500">
        Dán liên kết Google Sheets hoặc Google Docs chia sẻ công khai — máy chủ tải qua cổng chống SSRF và nạp thẳng vào kho tri thức PostgreSQL.
      </p>

      {notice && (
        <div className="rounded-md border border-emerald-200 bg-emerald-50 p-2.5 text-xs text-emerald-800">
          {notice}
        </div>
      )}
      {syncMutation.isError && (
        <div className="rounded-md border border-rose-200 bg-rose-50 p-2.5 text-xs text-rose-700">
          {syncMutation.error instanceof ApiError ? syncMutation.error.message : 'Đồng bộ URL thất bại.'}
        </div>
      )}

      <div className="grid grid-cols-1 md:grid-cols-12 gap-2">
        <input
          type="text"
          value={name}
          onChange={(e) => setName(e.target.value)}
          placeholder="Tên tài liệu (vd: bang_gia_moi)"
          className="md:col-span-4 rounded-md border border-slate-200 bg-slate-50 px-3 py-1.5 text-xs focus:border-slate-900 focus:bg-white focus:outline-none"
        />
        <input
          type="url"
          value={url}
          onChange={(e) => setUrl(e.target.value)}
          placeholder="https://docs.google.com/spreadsheets/d/..."
          className="md:col-span-6 rounded-md border border-slate-200 bg-slate-50 px-3 py-1.5 text-xs font-mono focus:border-slate-900 focus:bg-white focus:outline-none"
        />
        <button
          type="button"
          disabled={!name.trim() || !url.trim() || syncMutation.isPending}
          onClick={() => {
            setNotice('')
            syncMutation.mutate()
          }}
          className="md:col-span-2 inline-flex items-center justify-center gap-1.5 rounded-md bg-slate-900 px-3 py-1.5 text-xs font-medium text-white hover:bg-slate-800 disabled:opacity-50 cursor-pointer"
        >
          {syncMutation.isPending && <Loader2 className="h-3.5 w-3.5 animate-spin" />}
          Đồng bộ
        </button>
      </div>
    </div>
  )
}
