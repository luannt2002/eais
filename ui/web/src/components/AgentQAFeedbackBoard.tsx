import { Check, ClipboardList, Edit3, Loader2, MessageSquarePlus, Play, ScanSearch, Trash2, X } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'
import type { ClientConfig } from '../api/http'
import {
  createQAFeedback,
  deleteQAFeedback,
  listQAFeedback,
  replayQAFeedback,
  updateQAFeedback,
  type QAFeedbackCategory,
  type QAFeedbackItem,
  type QAFeedbackReplayReport,
  type QAFeedbackSeverity,
  type QAFeedbackStatus,
  type QAFeedbackVerdict,
} from '../api/qaFeedback'
import { StatusBadge } from './StatusBadge'
import { Button } from './ui/Button'
import { InlineAlert } from './ui/InlineAlert'

export interface FeedbackDraftSeed {
  trace_id?: string
  conversation_id?: string
  question?: string
  answer?: string
  outcome?: string
}

interface AgentQAFeedbackBoardProps {
  cfg: ClientConfig
  workspaceId: string
  agentId: string
  draftSeed: FeedbackDraftSeed | null
  defaultSeed?: FeedbackDraftSeed | null
  onClearSeed: () => void
  onOpenTrace: (traceId: string) => void
}

const VERDICT_LABELS: Record<QAFeedbackVerdict, string> = {
  issue: 'Lỗi cần sửa',
  suggestion: 'Góp ý cải thiện',
  pass: 'Đạt chuẩn',
}

const CATEGORY_LABELS: Record<QAFeedbackCategory, string> = {
  wrong_answer: 'Sai nội dung / số liệu',
  missing_info: 'Thiếu thông tin / trích thiếu',
  tone_ux: 'Giọng điệu / UX hội thoại',
  security_pii: 'Bảo mật / PII',
  chunk_issue: 'Thiếu hoặc sai dữ liệu đầu vào',
  prompt_issue: 'System prompt / vai trò',
  other: 'Khác',
}

const STATUS_LABELS: Record<QAFeedbackStatus, string> = {
  open: 'Mở (Chờ xử lý)',
  in_progress: 'Đang fix',
  fixed: 'Đã fix',
  wont_fix: 'Không fix',
}

function statusTone(status: QAFeedbackStatus): 'danger' | 'warning' | 'success' | 'neutral' {
  if (status === 'fixed') return 'success'
  if (status === 'in_progress') return 'warning'
  if (status === 'open') return 'danger'
  return 'neutral'
}

function severityTone(sev: QAFeedbackSeverity): 'danger' | 'warning' | 'neutral' {
  if (sev === 'P0' || sev === 'P1') return 'danger'
  if (sev === 'P2') return 'warning'
  return 'neutral'
}

export function AgentQAFeedbackBoard({
  cfg,
  workspaceId,
  agentId,
  draftSeed,
  defaultSeed,
  onClearSeed,
  onOpenTrace,
}: AgentQAFeedbackBoardProps) {
  const [items, setItems] = useState<QAFeedbackItem[]>([])
  const [loading, setLoading] = useState(false)
  const [errMsg, setErrMsg] = useState('')
  const [statusFilter, setStatusFilter] = useState<string>('')
  const [composerOpen, setComposerOpen] = useState(false)

  const [verdict, setVerdict] = useState<QAFeedbackVerdict>('issue')
  const [category, setCategory] = useState<QAFeedbackCategory>('wrong_answer')
  const [severity, setSeverity] = useState<QAFeedbackSeverity>('P1')
  const [comment, setComment] = useState('')
  const [handlerNote, setHandlerNote] = useState('')
  const [saving, setSaving] = useState(false)

  const [editingId, setEditingId] = useState<string | null>(null)
  const [editComment, setEditComment] = useState('')
  const [editHandlerNote, setEditHandlerNote] = useState('')
  const [editStatus, setEditStatus] = useState<QAFeedbackStatus>('open')
  const [editSeverity, setEditSeverity] = useState<QAFeedbackSeverity>('P2')
  const [replaying, setReplaying] = useState(false)
  const [replayProgress, setReplayProgress] = useState('')
  const [replaySummary, setReplaySummary] = useState<QAFeedbackReplayReport | null>(null)
  const [replayResults, setReplayResults] = useState<
    Record<string, { outcome: string; answer: string; traceId?: string; latencyMs: number; status?: string; assertionErrors?: string[]; error?: string }>
  >({})

  const handleReplayRegression = async () => {
    const targets = items.filter((it) => it.question && it.question.trim().length > 0)
    if (targets.length === 0) {
      setErrMsg('Chưa có ghi nhận QA nào có câu hỏi để chạy Replay Regression.')
      return
    }
    setErrMsg('')
    setReplaying(true)
    setReplayProgress(`Đang replay ${targets.length} case song song...`)
    try {
      const report = await replayQAFeedback(
        { baseUrl: cfg.baseUrl, token: cfg.token, tenantHint: cfg.tenantHint },
        workspaceId,
        agentId,
        {
          status: statusFilter || undefined,
          feedback_ids: targets.map((t) => t.feedback_id),
        },
      )
      setReplaySummary(report)
      const mapped: Record<
        string,
        { outcome: string; answer: string; traceId?: string; latencyMs: number; status?: string; assertionErrors?: string[]; error?: string }
      > = {}
      for (const r of report.items ?? []) {
        mapped[r.feedback_id] = {
          outcome: r.new_outcome,
          answer: r.new_answer,
          traceId: r.trace_id,
          latencyMs: r.latency_ms,
          status: r.status,
          assertionErrors: r.assertion_errors,
          error: r.error,
        }
      }
      setReplayResults(mapped)
    } catch (e) {
      setErrMsg(e instanceof Error ? e.message : 'Chạy Replay Regression thất bại.')
    } finally {
      setReplayProgress('')
      setReplaying(false)
    }
  }

  const reload = useCallback(async () => {
    setLoading(true)
    setErrMsg('')
    try {
      const list = await listQAFeedback(
        { baseUrl: cfg.baseUrl, token: cfg.token, tenantHint: cfg.tenantHint },
        workspaceId,
        agentId,
        statusFilter || undefined,
      )
      setItems(list)
    } catch (e) {
      setErrMsg(e instanceof Error ? e.message : 'Không tải được danh sách ghi nhận QA.')
    } finally {
      setLoading(false)
    }
  }, [cfg.baseUrl, cfg.token, cfg.tenantHint, workspaceId, agentId, statusFilter])

  useEffect(() => {
    void reload()
  }, [reload])

  useEffect(() => {
    if (draftSeed) {
      setComposerOpen(true)
    }
  }, [draftSeed])

  const handleCreate = async () => {
    if (!comment.trim() || saving) return
    setSaving(true)
    setErrMsg('')
    const activeSeed = draftSeed ?? defaultSeed ?? null
    try {
      const created = await createQAFeedback(cfg, workspaceId, agentId, {
        trace_id: activeSeed?.trace_id,
        conversation_id: activeSeed?.conversation_id,
        question: activeSeed?.question,
        answer: activeSeed?.answer,
        outcome: activeSeed?.outcome,
        verdict,
        category,
        severity,
        comment: comment.trim(),
        handler_note: handlerNote.trim(),
      })
      setItems((prev) => [created, ...prev])
      setComment('')
      setHandlerNote('')
      setComposerOpen(false)
      onClearSeed()
    } catch (e) {
      setErrMsg(e instanceof Error ? e.message : 'Không lưu được ghi nhận QA.')
    } finally {
      setSaving(false)
    }
  }

  const startEdit = (item: QAFeedbackItem) => {
    setEditingId(item.feedback_id)
    setEditComment(item.comment)
    setEditHandlerNote(item.handler_note)
    setEditStatus(item.status)
    setEditSeverity(item.severity)
  }

  const handleSaveEdit = async (feedbackId: string) => {
    if (!editComment.trim()) return
    setErrMsg('')
    try {
      const updated = await updateQAFeedback(cfg, workspaceId, agentId, feedbackId, {
        comment: editComment.trim(),
        handler_note: editHandlerNote.trim(),
        status: editStatus,
        severity: editSeverity,
      })
      setItems((prev) => prev.map((it) => (it.feedback_id === feedbackId ? updated : it)))
      setEditingId(null)
    } catch (e) {
      setErrMsg(e instanceof Error ? e.message : 'Không cập nhật được ghi nhận QA.')
    }
  }

  const handleQuickStatus = async (item: QAFeedbackItem, nextStatus: QAFeedbackStatus) => {
    setErrMsg('')
    try {
      const updated = await updateQAFeedback(cfg, workspaceId, agentId, item.feedback_id, { status: nextStatus })
      setItems((prev) => prev.map((it) => (it.feedback_id === item.feedback_id ? updated : it)))
    } catch (e) {
      setErrMsg(e instanceof Error ? e.message : 'Không đổi được trạng thái.')
    }
  }

  const handleDelete = async (feedbackId: string) => {
    setErrMsg('')
    try {
      await deleteQAFeedback(cfg, workspaceId, agentId, feedbackId)
      setItems((prev) => prev.filter((it) => it.feedback_id !== feedbackId))
    } catch (e) {
      setErrMsg(e instanceof Error ? e.message : 'Không xóa được ghi nhận QA.')
    }
  }

  return (
    <div className="rounded-card border border-line bg-surface p-3.5 space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <ClipboardList className="w-4 h-4 text-accent" />
          <h4 className="text-xs font-semibold text-ink">
            Sổ ghi nhận QA & Đánh giá kiểm thử ({items.length})
          </h4>
        </div>
        <div className="flex flex-wrap items-center gap-1.5">
          {(['', 'open', 'in_progress', 'fixed', 'wont_fix'] as const).map((st) => (
            <button
              key={st || 'all'}
              type="button"
              onClick={() => setStatusFilter(st)}
              className={`px-2 py-1 rounded-control text-[11px] border cursor-pointer transition-colors ${
                statusFilter === st
                  ? 'border-accent bg-accent-soft text-accent font-medium'
                  : 'border-line bg-surface-muted text-ink-muted hover:text-ink'
              }`}
            >
              {st === '' ? 'Tất cả' : STATUS_LABELS[st]}
            </button>
          ))}
          <Button
            variant="secondary"
            size="sm"
            disabled={replaying || items.filter((it) => it.question?.trim()).length === 0}
            onClick={() => void handleReplayRegression()}
            title="Tự động bắn lại các câu hỏi đã ghi nhận trong phòng mới để kiểm tra không tái phát lỗi (Regression)"
          >
            {replaying ? <Loader2 className="w-3.5 h-3.5 animate-spin" /> : <Play className="w-3.5 h-3.5 text-accent" />}
            {replaying ? replayProgress || 'Đang replay...' : 'Replay Regression'}
          </Button>
          <Button
            variant="secondary"
            size="sm"
            onClick={() => {
              onClearSeed()
              setComposerOpen((v) => !v)
            }}
          >
            <MessageSquarePlus className="w-3.5 h-3.5" />
            Thêm ghi nhận mới
          </Button>
        </div>
      </div>

      {errMsg && <InlineAlert tone="danger">{errMsg}</InlineAlert>}

      {replaySummary && (
        <div className="rounded-control border border-line bg-surface-muted/70 px-3 py-2 flex flex-wrap items-center justify-between gap-2 text-[11px]">
          <div className="flex flex-wrap items-center gap-2">
            <span className="font-semibold text-ink">Kết quả Replay ({replaySummary.total} case · {replaySummary.total_ms}ms):</span>
            <StatusBadge tone="success">Đạt: {replaySummary.passed}</StatusBadge>
            <StatusBadge tone="success">Đã fix: {replaySummary.fixed}</StatusBadge>
            {replaySummary.regressed > 0 && <StatusBadge tone="danger">Hỏng lại (Regressed): {replaySummary.regressed}</StatusBadge>}
            {replaySummary.still_failing > 0 && <StatusBadge tone="warning">Chưa đạt: {replaySummary.still_failing}</StatusBadge>}
            {replaySummary.errors > 0 && <StatusBadge tone="danger">Lỗi hệ thống: {replaySummary.errors}</StatusBadge>}
          </div>
          <button
            type="button"
            onClick={() => setReplaySummary(null)}
            className="text-ink-subtle hover:text-ink cursor-pointer"
          >
            <X className="w-3.5 h-3.5" />
          </button>
        </div>
      )}

      {composerOpen && (
        <div className="rounded-card border border-accent/35 bg-accent-soft/20 p-3 space-y-2.5">
          <div className="flex items-center justify-between gap-2">
            <span className="text-xs font-semibold text-ink">
              {draftSeed?.question ? 'Ghi nhận QA cho lượt hỏi vừa test' : 'Tạo ghi nhận QA tổng quan cho Bot'}
            </span>
            <button
              type="button"
              onClick={() => {
                setComposerOpen(false)
                onClearSeed()
              }}
              className="text-ink-subtle hover:text-ink cursor-pointer"
            >
              <X className="w-3.5 h-3.5" />
            </button>
          </div>

          {draftSeed?.question && (
            <div className="rounded-control border border-line bg-surface px-2.5 py-2 text-[11px] space-y-1">
              <div className="text-ink-muted">
                <span className="font-semibold text-ink">Câu hỏi:</span> {draftSeed.question}
              </div>
              {draftSeed.answer && (
                <div className="text-ink-muted line-clamp-2">
                  <span className="font-semibold text-ink">Bot trả lời:</span> {draftSeed.answer}
                </div>
              )}
            </div>
          )}

          <div className="grid grid-cols-1 sm:grid-cols-3 gap-2">
            <label className="space-y-1 text-[11px] text-ink-muted">
              <span>Đánh giá</span>
              <select
                value={verdict}
                onChange={(e) => setVerdict(e.target.value as QAFeedbackVerdict)}
                className="w-full rounded-control border border-line bg-surface px-2 py-1.5 text-xs text-ink"
              >
                {Object.entries(VERDICT_LABELS).map(([k, lbl]) => (
                  <option key={k} value={k}>
                    {lbl}
                  </option>
                ))}
              </select>
            </label>
            <label className="space-y-1 text-[11px] text-ink-muted">
              <span>Phân loại</span>
              <select
                value={category}
                onChange={(e) => setCategory(e.target.value as QAFeedbackCategory)}
                className="w-full rounded-control border border-line bg-surface px-2 py-1.5 text-xs text-ink"
              >
                {Object.entries(CATEGORY_LABELS).map(([k, lbl]) => (
                  <option key={k} value={k}>
                    {lbl}
                  </option>
                ))}
              </select>
            </label>
            <label className="space-y-1 text-[11px] text-ink-muted">
              <span>Mức độ</span>
              <select
                value={severity}
                onChange={(e) => setSeverity(e.target.value as QAFeedbackSeverity)}
                className="w-full rounded-control border border-line bg-surface px-2 py-1.5 text-xs text-ink"
              >
                <option value="P0">P0 — Nghiêm trọng (chặn prod)</option>
                <option value="P1">P1 — Cao</option>
                <option value="P2">P2 — Trung bình</option>
                <option value="P3">P3 — Nhỏ / Tối ưu</option>
              </select>
            </label>
          </div>

          <textarea
            rows={2}
            value={comment}
            onChange={(e) => setComment(e.target.value)}
            placeholder="Nhập quan điểm, mô tả lỗi hoặc kỳ vọng trả lời chuẩn khi test..."
            className="w-full rounded-control border border-line bg-surface px-2.5 py-2 text-xs text-ink focus:border-ink focus:outline-none"
          />

          <input
            value={handlerNote}
            onChange={(e) => setHandlerNote(e.target.value)}
            placeholder="Ghi chú hướng xử lý / người fix (tùy chọn)..."
            className="w-full rounded-control border border-line bg-surface px-2.5 py-1.5 text-xs text-ink focus:border-ink focus:outline-none"
          />

          <div className="flex justify-end gap-2">
            <Button
              variant="ghost"
              size="sm"
              onClick={() => {
                setComposerOpen(false)
                onClearSeed()
              }}
            >
              Hủy
            </Button>
            <Button variant="primary" size="sm" onClick={handleCreate} disabled={saving || !comment.trim()}>
              {saving ? <Loader2 className="w-3.5 h-3.5 animate-spin" /> : <Check className="w-3.5 h-3.5" />}
              Lưu vào Database
            </Button>
          </div>
        </div>
      )}

      {loading && items.length === 0 ? (
        <div className="flex items-center gap-2 text-xs text-ink-muted py-3">
          <Loader2 className="w-3.5 h-3.5 animate-spin" />
          Đang tải danh sách ghi nhận QA...
        </div>
      ) : items.length === 0 ? (
        <p className="text-xs text-ink-subtle py-2">
          Chưa có ghi nhận QA nào cho Bot này. Bấm "Ghi nhận QA" ngay trên câu trả lời của Bot để lưu bình luận và theo dõi trạng thái fix.
        </p>
      ) : (
        <div className="space-y-2 max-h-[360px] overflow-y-auto pr-0.5">
          {items.map((item) => {
            const isEditing = editingId === item.feedback_id
            return (
              <div
                key={item.feedback_id}
                className="rounded-control border border-line bg-surface-muted/60 p-2.5 space-y-2 text-xs"
              >
                <div className="flex flex-wrap items-center gap-1.5">
                  <StatusBadge tone={statusTone(item.status)}>{STATUS_LABELS[item.status]}</StatusBadge>
                  <StatusBadge tone={severityTone(item.severity)}>{item.severity}</StatusBadge>
                  <span className="rounded bg-surface px-1.5 py-0.5 text-[10px] text-ink-muted border border-line">
                    {VERDICT_LABELS[item.verdict]} · {CATEGORY_LABELS[item.category] ?? item.category}
                  </span>
                  <span className="text-[10px] text-ink-subtle ml-auto">
                    {new Date(item.created_at).toLocaleString('vi-VN')}
                  </span>
                </div>

                {item.question && (
                  <div className="rounded bg-surface px-2 py-1.5 border border-line/70 text-[11px] space-y-0.5">
                    <div className="text-ink">
                      <span className="font-medium text-ink-muted">Hỏi:</span> {item.question}
                    </div>
                    {item.answer && (
                      <div className="text-ink-muted line-clamp-2">
                        <span className="font-medium">Đáp:</span> {item.answer}
                      </div>
                    )}
                  </div>
                )}

                {isEditing ? (
                  <div className="space-y-2">
                    <textarea
                      rows={2}
                      value={editComment}
                      onChange={(e) => setEditComment(e.target.value)}
                      className="w-full rounded-control border border-line bg-surface px-2 py-1.5 text-xs text-ink"
                    />
                    <input
                      value={editHandlerNote}
                      onChange={(e) => setEditHandlerNote(e.target.value)}
                      placeholder="Ghi chú xử lý / kết quả fix..."
                      className="w-full rounded-control border border-line bg-surface px-2 py-1.5 text-xs text-ink"
                    />
                    <div className="flex flex-wrap items-center gap-2">
                      <select
                        value={editStatus}
                        onChange={(e) => setEditStatus(e.target.value as QAFeedbackStatus)}
                        className="rounded-control border border-line bg-surface px-2 py-1 text-xs text-ink"
                      >
                        {Object.entries(STATUS_LABELS).map(([k, lbl]) => (
                          <option key={k} value={k}>
                            {lbl}
                          </option>
                        ))}
                      </select>
                      <select
                        value={editSeverity}
                        onChange={(e) => setEditSeverity(e.target.value as QAFeedbackSeverity)}
                        className="rounded-control border border-line bg-surface px-2 py-1 text-xs text-ink"
                      >
                        <option value="P0">P0</option>
                        <option value="P1">P1</option>
                        <option value="P2">P2</option>
                        <option value="P3">P3</option>
                      </select>
                      <div className="ml-auto flex items-center gap-1.5">
                        <Button variant="ghost" size="sm" onClick={() => setEditingId(null)}>
                          Hủy
                        </Button>
                        <Button variant="primary" size="sm" onClick={() => handleSaveEdit(item.feedback_id)}>
                          Lưu
                        </Button>
                      </div>
                    </div>
                  </div>
                ) : (
                  <>
                    <p className="text-xs text-ink whitespace-pre-wrap">{item.comment}</p>
                    {item.handler_note && (
                      <p className="text-[11px] text-ok bg-ok-soft/40 border border-ok/25 rounded px-2 py-1">
                        <span className="font-semibold">Handler / Fix:</span> {item.handler_note}
                      </p>
                    )}
                    {(() => {
                      const rr = replayResults[item.feedback_id]
                      if (!rr) return null
                      return (
                      <div className="rounded-control border border-accent/30 bg-accent-soft/20 px-2.5 py-2 text-[11px] space-y-1">
                        <div className="flex flex-wrap items-center justify-between gap-2">
                          <span className="font-semibold text-accent">
                            Kết quả Replay mới nhất · {rr.outcome} ·{' '}
                            {rr.latencyMs}ms
                          </span>
                          {rr.traceId && (
                            <button
                              type="button"
                              onClick={() => onOpenTrace(rr.traceId ?? '')}
                              className="inline-flex items-center gap-1 text-accent hover:underline cursor-pointer"
                            >
                              <ScanSearch className="w-3 h-3" />
                              X-Ray Replay
                            </button>
                          )}
                        </div>
                        {rr.error ? (
                          <p className="text-danger">{rr.error}</p>
                        ) : (
                          <>
                            <p className="text-ink whitespace-pre-wrap line-clamp-4">
                              {rr.answer || '(Không có câu trả lời)'}
                            </p>
                            {rr.assertionErrors && rr.assertionErrors.length > 0 && (
                              <div className="pt-1 flex flex-wrap gap-1">
                                {rr.assertionErrors.map((ae, idx) => (
                                  <StatusBadge key={idx} tone="danger">
                                    {ae}
                                  </StatusBadge>
                                ))}
                              </div>
                            )}
                          </>
                        )}
                      </div>
                    )})()}
                    <div className="flex flex-wrap items-center gap-2 pt-1 border-t border-line/60 text-[11px]">
                      <select
                        value={item.status}
                        onChange={(e) => void handleQuickStatus(item, e.target.value as QAFeedbackStatus)}
                        className="rounded-control border border-line bg-surface px-1.5 py-0.5 text-[11px] text-ink"
                        title="Đổi nhanh trạng thái xử lý"
                      >
                        {Object.entries(STATUS_LABELS).map(([k, lbl]) => (
                          <option key={k} value={k}>
                            {lbl}
                          </option>
                        ))}
                      </select>
                      {item.trace_id && (
                        <button
                          type="button"
                          onClick={() => onOpenTrace(item.trace_id)}
                          className="inline-flex items-center gap-1 text-accent hover:underline cursor-pointer"
                        >
                          <ScanSearch className="w-3 h-3" />
                          X-Ray Trace
                        </button>
                      )}
                      <div className="ml-auto flex items-center gap-2">
                        <button
                          type="button"
                          onClick={() => startEdit(item)}
                          className="inline-flex items-center gap-1 text-ink-muted hover:text-ink cursor-pointer"
                        >
                          <Edit3 className="w-3 h-3" />
                          Sửa
                        </button>
                        <button
                          type="button"
                          onClick={() => void handleDelete(item.feedback_id)}
                          className="inline-flex items-center gap-1 text-danger hover:underline cursor-pointer"
                        >
                          <Trash2 className="w-3 h-3" />
                          Xóa
                        </button>
                      </div>
                    </div>
                  </>
                )}
              </div>
            )
          })}
        </div>
      )}
    </div>
  )
}
