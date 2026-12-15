import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { FileCheck2 } from 'lucide-react'
import { useState } from 'react'
import { ApiError, getConsents, postRecordConsent } from '../api/client'
import { useSessionStore } from '../store/session'
import { StatusBadge } from './StatusBadge'

export function ConsentLogCard() {
  const { baseUrl, token, tenantHint } = useSessionStore()
  const qc = useQueryClient()
  const [subject, setSubject] = useState('')
  const [purpose, setPurpose] = useState('')
  const [granted, setGranted] = useState(true)
  const [note, setNote] = useState('')
  const [notice, setNotice] = useState('')

  const consentsQuery = useQuery({
    queryKey: ['consents', baseUrl, token, tenantHint],
    queryFn: () => getConsents({ baseUrl, token, tenantHint }),
    enabled: token.trim().length > 0,
  })

  const recordMutation = useMutation({
    mutationFn: () =>
      postRecordConsent(
        { baseUrl, token, tenantHint },
        { subject: subject.trim(), purpose: purpose.trim(), granted, note: note.trim() },
      ),
    onSuccess: (rec) => {
      setSubject('')
      setPurpose('')
      setNote('')
      setNotice(`Đã ghi nhận nhật ký đồng ý ${rec.id} vào PostgreSQL & chuỗi kiểm toán SHA-256.`)
      void qc.invalidateQueries({ queryKey: ['consents'] })
      void qc.invalidateQueries({ queryKey: ['audit-chain'] })
    },
  })

  return (
    <div className="rounded-lg border border-slate-200 bg-white p-5 space-y-4">
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <FileCheck2 className="h-4 w-4 text-emerald-700" />
          <div>
            <h2 className="text-sm font-semibold text-slate-900">
              Nhật ký đồng ý xử lý dữ liệu AI (Consent Log · NĐ 13/2023 &amp; GDPR)
            </h2>
            <p className="text-xs text-slate-500">
              Lưu bất biến trạng thái đồng ý / rút đồng ý của chủ thể dữ liệu kèm dấu kiểm toán SHA-256.
            </p>
          </div>
        </div>
        <StatusBadge tone="info">{consentsQuery.data?.consents.length ?? 0} bản ghi</StatusBadge>
      </div>

      {notice && (
        <div className="rounded-md border border-emerald-200 bg-emerald-50 p-2.5 text-xs text-emerald-800">
          {notice}
        </div>
      )}
      {recordMutation.isError && (
        <div className="rounded-md border border-rose-200 bg-rose-50 p-2.5 text-xs text-rose-700">
          {recordMutation.error instanceof ApiError ? recordMutation.error.message : 'Ghi nhận đồng ý thất bại.'}
        </div>
      )}

      <div className="grid grid-cols-1 md:grid-cols-12 gap-2">
        <input
          type="text"
          value={subject}
          onChange={(e) => setSubject(e.target.value)}
          placeholder="Chủ thể (vd: cust-001)"
          className="md:col-span-3 rounded-md border border-slate-200 bg-slate-50 px-3 py-1.5 text-xs font-mono focus:border-slate-900 focus:bg-white focus:outline-none"
        />
        <input
          type="text"
          value={purpose}
          onChange={(e) => setPurpose(e.target.value)}
          placeholder="Mục đích (vd: ai_support_rag)"
          className="md:col-span-3 rounded-md border border-slate-200 bg-slate-50 px-3 py-1.5 text-xs font-mono focus:border-slate-900 focus:bg-white focus:outline-none"
        />
        <input
          type="text"
          value={note}
          onChange={(e) => setNote(e.target.value)}
          placeholder="Ghi chú (tùy chọn)"
          className="md:col-span-3 rounded-md border border-slate-200 bg-slate-50 px-3 py-1.5 text-xs focus:border-slate-900 focus:bg-white focus:outline-none"
        />
        <div className="md:col-span-3 flex gap-2">
          <select
            value={granted ? 'yes' : 'no'}
            onChange={(e) => setGranted(e.target.value === 'yes')}
            className="rounded-md border border-slate-200 bg-slate-50 px-2 py-1.5 text-xs"
          >
            <option value="yes">Đồng ý</option>
            <option value="no">Rút đồng ý</option>
          </select>
          <button
            type="button"
            disabled={!subject.trim() || !purpose.trim() || recordMutation.isPending}
            onClick={() => {
              setNotice('')
              recordMutation.mutate()
            }}
            className="flex-1 rounded-md bg-slate-900 px-3 py-1.5 text-xs font-medium text-white hover:bg-slate-800 disabled:opacity-50 cursor-pointer"
          >
            Ghi nhận
          </button>
        </div>
      </div>

      {consentsQuery.data?.consents.length ? (
        <div className="divide-y divide-slate-100 rounded-md border border-slate-200 max-h-48 overflow-y-auto">
          {consentsQuery.data.consents.map((c) => (
            <div key={c.id} className="px-3 py-2 flex flex-wrap items-center justify-between gap-2 text-xs">
              <div className="flex flex-wrap items-center gap-2">
                <span className="font-mono font-semibold text-slate-900">{c.subject}</span>
                <span className="font-mono text-slate-600">{c.purpose}</span>
                <StatusBadge tone={c.granted ? 'success' : 'danger'}>
                  {c.granted ? 'Đồng ý' : 'Rút đồng ý'}
                </StatusBadge>
                {c.note && <span className="text-slate-500">· {c.note}</span>}
              </div>
              <span className="text-[11px] text-slate-400">
                {new Date(c.recorded_at).toLocaleString('vi-VN')}
              </span>
            </div>
          ))}
        </div>
      ) : (
        <div className="text-xs text-slate-500">Chưa có bản ghi đồng ý dữ liệu nào trong tổ chức này.</div>
      )}
    </div>
  )
}
