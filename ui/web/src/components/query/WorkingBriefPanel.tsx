import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { AlertTriangle, Brain, Plus, RefreshCw, RotateCcw, Trash2 } from 'lucide-react'
import { useState } from 'react'
import {
  deleteBriefKey,
  getBrief,
  newBriefSession,
  patchBrief,
  resetBrief,
  resolveBriefConflict,
  type BriefStatus,
} from '../../api/brief'
import { ApiError } from '../../api/http'
import { useSessionStore } from '../../store/session'
import { StatusBadge } from '../StatusBadge'
import { Button } from '../ui/Button'
import { InlineAlert } from '../ui/InlineAlert'

const STATUS_TONE: Record<BriefStatus, 'success' | 'info' | 'warning' | 'neutral'> = {
  confirmed: 'success',
  inferred: 'info',
  stale: 'warning',
  missing: 'neutral',
}

export function WorkingBriefPanel() {
  const { baseUrl, token, tenantHint } = useSessionStore()
  const cfg = { baseUrl, token, tenantHint }
  const qc = useQueryClient()
  const [newKey, setNewKey] = useState('')
  const [newValue, setNewValue] = useState('')
  const [notice, setNotice] = useState<{ tone: 'success' | 'danger' | 'warning'; text: string } | null>(null)

  const queryKey = ['working-brief', baseUrl, token, tenantHint]
  const briefQuery = useQuery({
    queryKey,
    queryFn: () => getBrief(cfg),
    enabled: Boolean(token.trim()),
    retry: false,
  })

  const invalidate = () => {
    void qc.invalidateQueries({ queryKey })
  }

  const flash = (tone: 'success' | 'danger' | 'warning', text: string) => {
    setNotice({ tone, text })
  }

  const patchMut = useMutation({
    mutationFn: () => patchBrief(cfg, { key: newKey.trim(), value: newValue.trim() }),
    onSuccess: (res) => {
      setNewKey('')
      setNewValue('')
      invalidate()
      flash('success', `Đã lưu tiêu chí (${res.outcome}).`)
    },
    onError: (err) => {
      if (err instanceof ApiError && err.status === 422) {
        flash('danger', 'Bị từ chối: không được lưu thông tin nhạy cảm (PII) vào bộ nhớ.')
      } else if (err instanceof ApiError && err.status === 409) {
        invalidate()
        flash('warning', 'Giá trị mới mâu thuẫn với tiêu chí đã chốt. Hãy chọn ở mục Xung đột bên dưới.')
      } else {
        flash('danger', err instanceof Error ? err.message : 'Không thể lưu tiêu chí.')
      }
    },
  })

  const delKeyMut = useMutation({
    mutationFn: (key: string) => deleteBriefKey(cfg, key),
    onSuccess: () => {
      invalidate()
      flash('success', 'Đã xóa tiêu chí khỏi bộ nhớ.')
    },
  })

  const sessionMut = useMutation({
    mutationFn: () => newBriefSession(cfg),
    onSuccess: () => {
      invalidate()
      flash('success', 'Đã bắt đầu phiên mới (giữ nguyên các tiêu chí đã nhớ, xóa danh sách tham chiếu cũ).')
    },
  })

  const resetMut = useMutation({
    mutationFn: () => resetBrief(cfg),
    onSuccess: () => {
      invalidate()
      flash('success', 'Đã xóa toàn bộ bộ nhớ WorkingBrief của bạn.')
    },
  })

  const resolveMut = useMutation({
    mutationFn: ({ key, useNew }: { key: string; useNew: boolean }) => resolveBriefConflict(cfg, key, useNew),
    onSuccess: () => {
      invalidate()
      flash('success', 'Đã giải quyết xung đột.')
    },
  })

  const isDisabledFlag = briefQuery.error instanceof ApiError && briefQuery.error.status === 404

  return (
    <div className="h-full rounded-card border border-line bg-surface shadow-card flex flex-col overflow-hidden">
      <div className="px-4 py-2.5 border-b border-line bg-surface-muted/40 flex items-center justify-between gap-2 shrink-0">
        <div className="flex items-center gap-2 min-w-0 text-xs">
          <Brain className="h-4 w-4 text-accent shrink-0" />
          <span className="font-semibold text-ink truncate">Bộ nhớ ngữ cảnh (WorkingBrief)</span>
        </div>
        <div className="flex items-center gap-1 shrink-0">
          <Button
            variant="secondary"
            size="sm"
            icon={<RefreshCw className="h-3.5 w-3.5" />}
            onClick={() => void briefQuery.refetch()}
          >
            Tải lại
          </Button>
        </div>
      </div>

      <div className="flex-1 min-h-0 overflow-y-auto p-4 space-y-4">
        {notice && <InlineAlert tone={notice.tone}>{notice.text}</InlineAlert>}

        {!token.trim() ? (
          <InlineAlert tone="warning">Hãy đăng nhập để xem và chỉnh sửa bộ nhớ ngữ cảnh của bạn.</InlineAlert>
        ) : briefQuery.isLoading ? (
          <div className="text-xs text-ink-subtle py-6 text-center">Đang tải bộ nhớ ngữ cảnh...</div>
        ) : isDisabledFlag ? (
          <InlineAlert tone="info">
            Tính năng WorkingBrief đang tắt trên máy chủ. Bật bằng biến môi trường{' '}
            <code className="font-mono">EAIS_ENABLE_WORKING_BRIEF=true</code>.
          </InlineAlert>
        ) : briefQuery.isError ? (
          <InlineAlert tone="danger">
            {briefQuery.error instanceof Error ? briefQuery.error.message : 'Lỗi tải WorkingBrief.'}
          </InlineAlert>
        ) : (
          <>
            {(briefQuery.data?.conflicts.length ?? 0) > 0 && (
              <div className="space-y-2">
                <div className="flex items-center gap-1.5 text-xs font-semibold text-warn">
                  <AlertTriangle className="h-3.5 w-3.5" />
                  <span>Xung đột cần xác nhận ({briefQuery.data?.conflicts.length})</span>
                </div>
                {briefQuery.data?.conflicts.map((c) => (
                  <div
                    key={c.key}
                    className="rounded-control border border-warn/40 bg-warn-soft p-3 space-y-2 text-xs"
                  >
                    <div className="font-mono font-semibold text-ink">{c.key}</div>
                    <div className="text-ink-muted">
                      Đã chốt: <strong className="text-ink">{c.old_value}</strong> → Giá trị mới:{' '}
                      <strong className="text-ink">{c.new_value}</strong>
                    </div>
                    <div className="flex items-center gap-2">
                      <Button
                        size="sm"
                        variant="secondary"
                        loading={resolveMut.isPending}
                        onClick={() => resolveMut.mutate({ key: c.key, useNew: false })}
                      >
                        Giữ cũ ({c.old_value})
                      </Button>
                      <Button
                        size="sm"
                        variant="brand"
                        loading={resolveMut.isPending}
                        onClick={() => resolveMut.mutate({ key: c.key, useNew: true })}
                      >
                        Dùng mới ({c.new_value})
                      </Button>
                    </div>
                  </div>
                ))}
              </div>
            )}

            <div className="space-y-2">
              <div className="text-xs font-semibold text-ink">
                Tiêu chí AI đang nhớ ({briefQuery.data?.slots.length ?? 0})
              </div>
              {(briefQuery.data?.slots.length ?? 0) === 0 ? (
                <div className="rounded-control border border-dashed border-line p-3 text-xs text-ink-subtle text-center">
                  Chưa có tiêu chí nào được lưu. Khi bạn hỏi kèm thời gian hoặc số tiền, hoặc tự thêm bên dưới, AI sẽ ghi nhớ tại đây.
                </div>
              ) : (
                <div className="space-y-1.5">
                  {briefQuery.data?.slots.map((slot) => (
                    <div
                      key={slot.key}
                      className="rounded-control border border-line bg-surface-muted/30 px-3 py-2 flex items-center justify-between gap-2 text-xs"
                    >
                      <div className="min-w-0">
                        <div className="flex items-center gap-1.5 flex-wrap">
                          <span className="font-mono font-semibold text-ink">{slot.key}</span>
                          <StatusBadge tone={STATUS_TONE[slot.status]}>{slot.status}</StatusBadge>
                        </div>
                        <div className="text-ink mt-0.5 break-words">{slot.value}</div>
                        <div className="text-[11px] text-ink-subtle mt-0.5">nguồn: {slot.source}</div>
                      </div>
                      <button
                        type="button"
                        aria-label={`Xóa ${slot.key}`}
                        onClick={() => delKeyMut.mutate(slot.key)}
                        className="p-1.5 rounded text-ink-subtle hover:text-danger hover:bg-danger-soft cursor-pointer shrink-0"
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                      </button>
                    </div>
                  ))}
                </div>
              )}
            </div>

            {(briefQuery.data?.last_result_refs.length ?? 0) > 0 && (
              <div className="space-y-1.5">
                <div className="text-xs font-semibold text-ink">
                  Tham chiếu lượt gần nhất (hỗ trợ hỏi &ldquo;mục thứ 2&rdquo;)
                </div>
                <div className="flex flex-wrap gap-1.5">
                  {briefQuery.data?.last_result_refs.map((ref, idx) => (
                    <StatusBadge key={`${ref}-${idx}`} tone="neutral" mono>
                      #{idx + 1}: {ref}
                    </StatusBadge>
                  ))}
                </div>
              </div>
            )}

            <form
              onSubmit={(e) => {
                e.preventDefault()
                if (!newKey.trim() || !newValue.trim()) return
                patchMut.mutate()
              }}
              className="rounded-control border border-line bg-surface-muted/20 p-3 space-y-2"
            >
              <div className="text-xs font-semibold text-ink">Thêm / Sửa tiêu chí</div>
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
                <input
                  type="text"
                  value={newKey}
                  onChange={(e) => setNewKey(e.target.value)}
                  placeholder="Khóa (vd: region, amount_vnd)"
                  className="h-8 rounded-control border border-line bg-surface px-2.5 text-xs text-ink placeholder:text-ink-subtle focus:border-ink focus:outline-none"
                />
                <input
                  type="text"
                  value={newValue}
                  onChange={(e) => setNewValue(e.target.value)}
                  placeholder="Giá trị (không nhập SĐT/email)"
                  className="h-8 rounded-control border border-line bg-surface px-2.5 text-xs text-ink placeholder:text-ink-subtle focus:border-ink focus:outline-none"
                />
              </div>
              <Button
                type="submit"
                size="sm"
                variant="secondary"
                loading={patchMut.isPending}
                disabled={!newKey.trim() || !newValue.trim()}
                icon={<Plus className="h-3.5 w-3.5" />}
              >
                Lưu tiêu chí
              </Button>
            </form>

            <div className="flex flex-wrap items-center gap-2 pt-2 border-t border-line">
              <Button
                size="sm"
                variant="secondary"
                loading={sessionMut.isPending}
                icon={<RotateCcw className="h-3.5 w-3.5" />}
                onClick={() => sessionMut.mutate()}
              >
                Phiên mới (giữ Brief)
              </Button>
              <Button
                size="sm"
                variant="secondary"
                loading={resetMut.isPending}
                icon={<Trash2 className="h-3.5 w-3.5" />}
                onClick={() => resetMut.mutate()}
              >
                Xóa toàn bộ
              </Button>
            </div>
          </>
        )}
      </div>
    </div>
  )
}
