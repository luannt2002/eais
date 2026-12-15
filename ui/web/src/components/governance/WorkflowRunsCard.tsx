import { useQuery } from '@tanstack/react-query'
import { GitBranch, RefreshCw } from 'lucide-react'
import { getWorkflowRuns } from '../../api/governance'
import { useSessionStore } from '../../store/session'
import { StatusBadge } from '../StatusBadge'

function workflowTone(status: string): 'success' | 'warning' | 'danger' | 'neutral' {
  if (status === 'resumed' || status === 'completed') return 'success'
  if (status === 'paused_approval' || status === 'running') return 'warning'
  if (status === 'rejected' || status === 'failed') return 'danger'
  return 'neutral'
}

export function WorkflowRunsCard() {
  const { baseUrl, token, tenantHint } = useSessionStore()
  const cfg = { baseUrl, token, tenantHint }

  const q = useQuery({
    queryKey: ['workflow-runs', baseUrl, token, tenantHint],
    queryFn: () => getWorkflowRuns(cfg),
    enabled: Boolean(token.trim()),
  })

  const items = q.data?.items ?? []

  return (
    <section className="rounded-card border border-line bg-surface p-5 space-y-3">
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <GitBranch className="h-4 w-4 text-ink-muted" />
          <h3 className="text-sm font-semibold text-ink">Tiến trình Durable Workflow (Auto-Resume)</h3>
          <span className="text-xs text-ink-muted">({items.length})</span>
        </div>
        <button
          type="button"
          onClick={() => void q.refetch()}
          className="inline-flex items-center gap-1 rounded-control border border-line px-2.5 py-1 text-xs font-medium text-ink hover:bg-surface-muted cursor-pointer"
        >
          <RefreshCw className={`h-3.5 w-3.5 ${q.isFetching ? 'animate-spin' : ''}`} />
          Làm mới
        </button>
      </div>

      {items.length === 0 ? (
        <p className="text-xs text-ink-muted">Chưa có tiến trình workflow nào gắn với yêu cầu phê duyệt.</p>
      ) : (
        <div className="overflow-x-auto">
          <table className="w-full text-xs text-left border-collapse">
            <thead>
              <tr className="border-b border-line text-ink-muted">
                <th className="py-2 pr-3 font-medium">Run ID</th>
                <th className="py-2 pr-3 font-medium">Graph</th>
                <th className="py-2 pr-3 font-medium">Approval ID</th>
                <th className="py-2 pr-3 font-medium">Trạng thái</th>
                <th className="py-2 font-medium">Cập nhật</th>
              </tr>
            </thead>
            <tbody>
              {items.map((r) => (
                <tr key={r.run_id} className="border-b border-line/60 last:border-0">
                  <td className="py-2 pr-3 font-mono text-ink">{r.run_id}</td>
                  <td className="py-2 pr-3 text-ink">{r.graph_id}</td>
                  <td className="py-2 pr-3 font-mono text-ink-muted">{r.approval_id || '—'}</td>
                  <td className="py-2 pr-3">
                    <StatusBadge tone={workflowTone(r.status)}>{r.status}</StatusBadge>
                  </td>
                  <td className="py-2 text-ink-muted">
                    {new Date(r.updated_at).toLocaleString('vi-VN')}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  )
}
