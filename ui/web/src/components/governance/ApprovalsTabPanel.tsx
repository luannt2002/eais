import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { CheckCircle2, RefreshCw, XCircle } from 'lucide-react'
import { useState } from 'react'
import { ApiError, getApprovals, postDecideApproval, postSubmitApproval } from '../../api/client'
import type { ApprovalStatus } from '../../api/types'
import { useSessionStore } from '../../store/session'
import { StatusBadge } from '../StatusBadge'

function statusTone(s: ApprovalStatus): 'warning' | 'success' | 'danger' {
  if (s === 'approved') return 'success'
  if (s === 'rejected') return 'danger'
  return 'warning'
}

export function ApprovalsTabPanel({ onError }: { onError: (msg: string | null) => void }) {
  const { baseUrl, token, tenantHint } = useSessionStore()
  const cfg = { baseUrl, token, tenantHint }
  const qc = useQueryClient()

  const [statusFilter, setStatusFilter] = useState('')
  const [action, setAction] = useState('policy.update')
  const [summary, setSummary] = useState('')
  const [decisionNote, setDecisionNote] = useState('')

  const approvalsQuery = useQuery({
    queryKey: ['approvals', baseUrl, token, tenantHint, statusFilter],
    queryFn: () => getApprovals(cfg, statusFilter || undefined),
    enabled: Boolean(token.trim()),
  })

  const submitMutation = useMutation({
    mutationFn: () => postSubmitApproval(cfg, { action: action.trim(), summary: summary.trim() }),
    onSuccess: () => {
      setSummary('')
      onError(null)
      void qc.invalidateQueries({ queryKey: ['approvals'] })
      void qc.invalidateQueries({ queryKey: ['audit-chain'] })
    },
    onError: (err) => {
      onError(err instanceof ApiError ? err.message : 'Không thể gửi yêu cầu phê duyệt')
    },
  })

  const decideMutation = useMutation({
    mutationFn: ({ id, decision }: { id: string; decision: 'approve' | 'reject' }) =>
      postDecideApproval(cfg, id, { decision, reason: decisionNote.trim() || undefined }),
    onSuccess: () => {
      setDecisionNote('')
      onError(null)
      void qc.invalidateQueries({ queryKey: ['approvals'] })
      void qc.invalidateQueries({ queryKey: ['audit-chain'] })
    },
    onError: (err) => {
      onError(err instanceof ApiError ? err.message : 'Không thể xử lý phê duyệt')
    },
  })

  return (
    <div className="space-y-6">
      <div className="rounded-card border border-line bg-surface p-4 shadow-card">
        <form
          onSubmit={(e) => {
            e.preventDefault()
            if (action.trim() && summary.trim()) submitMutation.mutate()
          }}
          className="grid gap-3 md:grid-cols-[200px_1fr_auto]"
        >
          <input
            type="text"
            value={action}
            onChange={(e) => setAction(e.target.value)}
            placeholder="Loại hành động"
            className="rounded-control border border-line bg-surface px-3 py-2 text-sm font-mono text-ink"
          />
          <input
            type="text"
            value={summary}
            onChange={(e) => setSummary(e.target.value)}
            placeholder="Mô tả yêu cầu cần quản lý phê duyệt (nguyên tắc 4 mắt)..."
            className="rounded-control border border-line bg-surface px-3 py-2 text-sm text-ink"
          />
          <button
            type="submit"
            disabled={submitMutation.isPending || !action.trim() || !summary.trim()}
            className="rounded-control bg-slate-900 px-4 py-2 text-sm font-medium text-white hover:bg-slate-800 disabled:opacity-50 cursor-pointer"
          >
            {submitMutation.isPending ? 'Đang gửi...' : 'Gửi duyệt 4 mắt'}
          </button>
        </form>
      </div>

      <div className="rounded-card border border-line bg-surface overflow-hidden shadow-card">
        <div className="px-4 py-3 border-b border-line flex flex-wrap items-center justify-between gap-3">
          <div className="flex items-center gap-2">
            <span className="text-sm font-semibold text-ink">Hộp thư phê duyệt</span>
            <select
              value={statusFilter}
              onChange={(e) => setStatusFilter(e.target.value)}
              className="rounded-control border border-line px-2 py-1 text-xs bg-surface text-ink"
            >
              <option value="">Tất cả trạng thái</option>
              <option value="pending">Chờ duyệt (pending)</option>
              <option value="approved">Đã duyệt (approved)</option>
              <option value="rejected">Từ chối (rejected)</option>
            </select>
          </div>
          <div className="flex items-center gap-2">
            <input
              type="text"
              value={decisionNote}
              onChange={(e) => setDecisionNote(e.target.value)}
              placeholder="Ghi chú lý do duyệt/từ chối (tùy chọn)"
              className="rounded-control border border-line bg-surface px-2.5 py-1 text-xs w-64 text-ink"
            />
            <button
              type="button"
              onClick={() => void approvalsQuery.refetch()}
              className="inline-flex items-center gap-1 rounded-control border border-line px-2.5 py-1 text-xs text-ink-muted hover:bg-surface-muted cursor-pointer"
            >
              <RefreshCw className="h-3.5 w-3.5" />
              Làm mới
            </button>
          </div>
        </div>

        {approvalsQuery.isLoading ? (
          <div className="p-6 text-sm text-ink-subtle">Đang tải hộp thư phê duyệt...</div>
        ) : approvalsQuery.isError ? (
          <div className="p-6 space-y-2">
            <div className="text-sm font-medium text-rose-700">
              {approvalsQuery.error instanceof ApiError
                ? approvalsQuery.error.message
                : 'Không đọc được danh sách phê duyệt.'}
            </div>
            <p className="text-xs text-ink-subtle">
              Theo nguyên tắc <strong>Phân tách nhiệm vụ (Separation of Duties)</strong>, tài khoản cần vai{' '}
              <code className="font-mono">approver</code> để xem và duyệt hộp thư 4 mắt. Quản trị viên có thể cấp quyền tại mục{' '}
              <a href="/access" className="text-accent underline font-medium">
                Truy cập &amp; RBAC (/access)
              </a>
              .
            </p>
          </div>
        ) : !approvalsQuery.data?.items.length ? (
          <div className="p-6 text-sm text-ink-subtle">Chưa có yêu cầu phê duyệt nào.</div>
        ) : (
          <div className="divide-y divide-line">
            {approvalsQuery.data.items.map((item) => (
              <div key={item.id} className="p-4 flex flex-wrap items-center justify-between gap-4">
                <div className="space-y-1 min-w-0">
                  <div className="flex items-center gap-2 flex-wrap">
                    <span className="font-mono text-xs text-ink-subtle">{item.id}</span>
                    <StatusBadge tone={statusTone(item.status)}>{item.status}</StatusBadge>
                    <span className="font-mono text-xs font-medium text-ink">{item.action}</span>
                  </div>
                  <p className="text-sm text-ink">{item.summary}</p>
                  <div className="text-xs text-ink-subtle">
                    Người gửi: <span className="font-mono">{item.requested_by}</span>
                    {item.decided_by && (
                      <>
                        {' · '}Người duyệt: <span className="font-mono">{item.decided_by}</span>
                      </>
                    )}
                    {item.reason && <> {' · '}Lý do: {item.reason}</>}
                  </div>
                </div>
                {item.status === 'pending' && (
                  <div className="flex items-center gap-2 shrink-0">
                    <button
                      type="button"
                      disabled={decideMutation.isPending}
                      onClick={() => decideMutation.mutate({ id: item.id, decision: 'approve' })}
                      className="inline-flex items-center gap-1 rounded-control bg-emerald-600 px-3 py-1.5 text-xs font-medium text-white hover:bg-emerald-700 disabled:opacity-50 cursor-pointer"
                    >
                      <CheckCircle2 className="h-3.5 w-3.5" />
                      Phê duyệt
                    </button>
                    <button
                      type="button"
                      disabled={decideMutation.isPending}
                      onClick={() => decideMutation.mutate({ id: item.id, decision: 'reject' })}
                      className="inline-flex items-center gap-1 rounded-control bg-rose-600 px-3 py-1.5 text-xs font-medium text-white hover:bg-rose-700 disabled:opacity-50 cursor-pointer"
                    >
                      <XCircle className="h-3.5 w-3.5" />
                      Từ chối
                    </button>
                  </div>
                )}
              </div>
            ))}
          </div>
        )}
      </div>
    </div>
  )
}
