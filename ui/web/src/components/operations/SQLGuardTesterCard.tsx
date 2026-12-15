import { useMutation } from '@tanstack/react-query'
import { DatabaseZap, ShieldAlert, ShieldCheck } from 'lucide-react'
import { useState } from 'react'
import { ApiError } from '../../api/client'
import { postSQLValidate, type SQLValidateResp } from '../../api/operations'
import { useSessionStore } from '../../store/session'

export function SQLGuardTesterCard() {
  const { baseUrl, token, tenantHint } = useSessionStore()
  const [sql, setSql] = useState('SELECT id, total_amount FROM orders WHERE status = \'paid\'')
  const [result, setResult] = useState<SQLValidateResp | null>(null)
  const [errMsg, setErrMsg] = useState<string | null>(null)

  const validate = useMutation({
    mutationFn: () => postSQLValidate({ baseUrl, token, tenantHint }, sql),
    onSuccess: (res) => {
      setErrMsg(null)
      setResult(res)
    },
    onError: (e) => {
      setResult(null)
      setErrMsg(e instanceof ApiError ? e.message : 'SQL bị chặn bởi SQLGuard')
    },
  })

  return (
    <section className="rounded-card border border-line bg-surface p-4 shadow-card space-y-3">
      <div className="flex items-center gap-2 text-xs font-semibold text-ink">
        <DatabaseZap className="h-4 w-4 text-accent" />
        Khiên kiểm định SQLGuard AST (Chặn SQL Injection, DROP/UPDATE, rò cột nhạy cảm)
      </div>
      <div className="flex flex-col sm:flex-row gap-2">
        <input
          type="text"
          value={sql}
          onChange={(e) => setSql(e.target.value)}
          placeholder="Nhập câu truy vấn SQL cần kiểm định..."
          className="flex-1 rounded-control border border-line bg-surface px-2.5 py-1.5 text-xs font-mono text-ink"
        />
        <button
          type="button"
          disabled={validate.isPending || !sql.trim()}
          onClick={() => validate.mutate()}
          className="rounded-control bg-slate-900 px-3 py-1.5 text-xs font-medium text-white hover:bg-slate-800 disabled:opacity-50 cursor-pointer shrink-0"
        >
          Kiểm định SQLGuard
        </button>
      </div>
      {errMsg && (
        <div className="rounded-control border border-rose-200 bg-rose-50 px-3 py-2 text-xs text-rose-800 flex items-center gap-2">
          <ShieldAlert className="h-4 w-4 shrink-0" />
          <span><strong>BỊ CHẶN:</strong> {errMsg}</span>
        </div>
      )}
      {result?.ok && (
        <div className="rounded-control border border-emerald-200 bg-emerald-50 px-3 py-2 text-xs text-emerald-900 space-y-1">
          <div className="flex items-center gap-1.5 font-semibold">
            <ShieldCheck className="h-4 w-4 shrink-0" />
            Hợp lệ Read-Only (bảng: {result.tables?.join(', ') || 'none'})
          </div>
          <div className="font-mono text-[11px] break-all">{result.prepared_sql}</div>
        </div>
      )}
    </section>
  )
}
