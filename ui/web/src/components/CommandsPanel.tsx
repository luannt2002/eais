import { useMutation, useQuery } from '@tanstack/react-query'
import { Activity, Loader2, Play, RefreshCw, Terminal } from 'lucide-react'
import { useState } from 'react'
import { ApiError, getCommands, postCommand } from '../api/client'
import { useSessionStore } from '../store/session'
import { StatusBadge } from './StatusBadge'
import { TraceXRayDrawer } from './TraceXRayDrawer'

export function CommandsPanel() {
  const { baseUrl, token, tenantHint } = useSessionStore()
  const cfg = { baseUrl, token, tenantHint }

  const [selectedCmd, setSelectedCmd] = useState('')
  const [commandId, setCommandId] = useState(() => `cmd-${Date.now()}`)
  const [subjectKey, setSubjectKey] = useState('')
  const [metric, setMetric] = useState('')
  const [day, setDay] = useState(() => new Date().toISOString().slice(0, 10))
  const [result, setResult] = useState<Record<string, unknown> | null>(null)
  const [errMsg, setErrMsg] = useState<string | null>(null)
  const [inspectTraceId, setInspectTraceId] = useState<string | null>(null)

  const cmdsQuery = useQuery({
    queryKey: ['commands-list', baseUrl, tenantHint],
    queryFn: () => getCommands(cfg),
    enabled: Boolean(token.trim()),
  })

  const commands = cmdsQuery.data?.commands ?? []
  const activeCmd = selectedCmd || commands[0] || ''

  const runMutation = useMutation({
    mutationFn: () =>
      postCommand(cfg, activeCmd, {
        command_id: commandId.trim() || `cmd-${Date.now()}`,
        subject_key: subjectKey.trim(),
        metric: metric.trim(),
        day: day.trim(),
      }),
    onSuccess: (data) => {
      setErrMsg(null)
      setResult(data)
      setCommandId(`cmd-${Date.now()}`)
    },
    onError: (err) => {
      setResult(null)
      setErrMsg(err instanceof ApiError ? err.message : err instanceof Error ? err.message : 'Lỗi thực thi lệnh.')
    },
  })

  const traceId = typeof result?.trace_id === 'string' ? result.trace_id : null

  return (
    <div className="space-y-4">
      <div className="rounded-lg border border-line bg-surface p-5 space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h2 className="text-sm font-semibold text-ink flex items-center gap-2">
              <Terminal className="h-4 w-4 text-ink-muted" />
              Thực thi Lệnh có kiểm soát (Pipeline C0–C7)
            </h2>
            <p className="text-xs text-ink-subtle mt-0.5">
              Danh sách lệnh được nạp động theo gói cấu hình của tổ chức hiện tại. Mọi lượt chạy đều qua kiểm tra quyền, khóa chống lặp (`command_id`) và ghi vết kiểm toán.
            </p>
          </div>
          <button
            type="button"
            onClick={() => void cmdsQuery.refetch()}
            className="inline-flex items-center gap-1.5 rounded-md border border-line px-2.5 py-1.5 text-xs text-ink-muted hover:bg-surface-muted cursor-pointer"
          >
            <RefreshCw className="h-3.5 w-3.5" />
            Làm mới
          </button>
        </div>

        {cmdsQuery.isLoading ? (
          <div className="text-xs text-ink-subtle flex items-center gap-2">
            <Loader2 className="h-3.5 w-3.5 animate-spin" />
            Đang tải danh sách lệnh của tổ chức...
          </div>
        ) : commands.length === 0 ? (
          <div className="rounded-md border border-dashed border-line-strong bg-surface-muted p-4 text-xs text-ink-muted">
            Tổ chức hiện tại chưa khai báo lệnh nghiệp vụ nào trong `commands/`. Khi pack khai báo lệnh, danh sách sẽ tự xuất hiện tại đây (0 hardcode).
          </div>
        ) : (
          <form
            onSubmit={(e) => {
              e.preventDefault()
              if (activeCmd) runMutation.mutate()
            }}
            className="space-y-3"
          >
            <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-5 gap-3">
              <div>
                <label className="block text-[11px] font-medium text-ink-muted mb-1">Tên lệnh</label>
                <select
                  value={activeCmd}
                  onChange={(e) => setSelectedCmd(e.target.value)}
                  className="w-full rounded-md border border-line bg-surface px-2.5 py-1.5 text-xs font-mono"
                >
                  {commands.map((c) => (
                    <option key={c} value={c}>
                      {c}
                    </option>
                  ))}
                </select>
              </div>
              <div>
                <label className="block text-[11px] font-medium text-ink-muted mb-1">Mã chống lặp (command_id)</label>
                <input
                  value={commandId}
                  onChange={(e) => setCommandId(e.target.value)}
                  className="w-full rounded-md border border-line px-2.5 py-1.5 text-xs font-mono"
                />
              </div>
              <div>
                <label className="block text-[11px] font-medium text-ink-muted mb-1">Đối tượng (subject_key)</label>
                <input
                  value={subjectKey}
                  onChange={(e) => setSubjectKey(e.target.value)}
                  placeholder="vd: cn-hanoi"
                  className="w-full rounded-md border border-line px-2.5 py-1.5 text-xs font-mono"
                />
              </div>
              <div>
                <label className="block text-[11px] font-medium text-ink-muted mb-1">Chỉ số (metric)</label>
                <input
                  value={metric}
                  onChange={(e) => setMetric(e.target.value)}
                  placeholder="vd: doanh_thu"
                  className="w-full rounded-md border border-line px-2.5 py-1.5 text-xs font-mono"
                />
              </div>
              <div>
                <label className="block text-[11px] font-medium text-ink-muted mb-1">Ngày (YYYY-MM-DD)</label>
                <input
                  value={day}
                  onChange={(e) => setDay(e.target.value)}
                  className="w-full rounded-md border border-line px-2.5 py-1.5 text-xs font-mono"
                />
              </div>
            </div>

            <div className="flex justify-end">
              <button
                type="submit"
                disabled={runMutation.isPending || !activeCmd}
                className="inline-flex items-center gap-1.5 rounded-md bg-ink px-4 py-2 text-xs font-medium text-surface hover:opacity-90 disabled:opacity-50 cursor-pointer"
              >
                {runMutation.isPending ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Play className="h-3.5 w-3.5" />}
                Chạy lệnh C0–C7
              </button>
            </div>
          </form>
        )}

        {errMsg && (
          <div className="rounded-md border border-danger/30 bg-danger-soft p-3 text-xs text-danger">
            {errMsg}
          </div>
        )}

        {result && (
          <div className="rounded-md border border-line bg-surface-muted p-4 space-y-2">
            <div className="flex items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <span className="text-xs font-semibold text-ink">Kết quả thực thi lệnh</span>
                {typeof result.outcome === 'string' && (
                  <StatusBadge tone="info">{result.outcome}</StatusBadge>
                )}
              </div>
              {traceId && (
                <button
                  type="button"
                  onClick={() => setInspectTraceId(traceId)}
                  className="inline-flex items-center gap-1 rounded border border-accent/30 bg-accent-soft px-2 py-0.5 text-[11px] font-mono text-accent hover:bg-accent-soft cursor-pointer"
                >
                  <Activity className="h-3 w-3" />
                  X-Ray ({traceId.slice(0, 8)})
                </button>
              )}
            </div>
            <pre className="rounded bg-slate-950 text-slate-100 p-3 text-[11px] font-mono overflow-x-auto">
              {JSON.stringify(result, null, 2)}
            </pre>
          </div>
        )}
      </div>
      <TraceXRayDrawer traceId={inspectTraceId} onClose={() => setInspectTraceId(null)} />
    </div>
  )
}
