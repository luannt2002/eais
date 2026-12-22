import { useMutation } from '@tanstack/react-query'
import { Award, Loader2, Play, Plus, Radar, Trash2 } from 'lucide-react'
import { useEffect, useState } from 'react'
import { ApiError, postEvalGrade, type EvalGradeCaseReq } from '../api/client'
import { useIsAdmin } from '../hooks/useIsAdmin'
import { useSessionStore } from '../store/session'
import { StatusBadge } from './StatusBadge'
import { TraceXRayDrawer } from './TraceXRayDrawer'

interface DraftCase {
  id: string
  question: string
  expectedOutcome: string
  expectedSubstrings: string
  forbiddenSubstrings: string
}

function splitKeywords(raw: string): string[] {
  return raw
    .split(',')
    .map((s) => s.trim())
    .filter(Boolean)
}

function blameTone(blame: string): 'success' | 'warning' | 'danger' | 'neutral' {
  if (blame === 'HEALTHY') return 'success'
  if (blame === 'PRE_LLM_GATE' || blame === 'PRE_LLM_RETRIEVAL') return 'warning'
  if (blame === 'LLM_GENERATION' || blame === 'POST_LLM_S9') return 'danger'
  return 'neutral'
}

export function AnswerEvalLab({
  promotedQuestion,
  onConsumedPromoted,
}: {
  promotedQuestion?: string | null
  onConsumedPromoted?: () => void
} = {}) {
  const { baseUrl, token, tenantHint } = useSessionStore()
  const isAdmin = useIsAdmin()
  const [useDraft, setUseDraft] = useState(false)
  const [xrayTraceId, setXrayTraceId] = useState<string | null>(null)
  const [cases, setCases] = useState<DraftCase[]>([
    {
      id: 'case-01',
      question: '',
      expectedOutcome: 'RESOLVED',
      expectedSubstrings: '',
      forbiddenSubstrings: '',
    },
  ])

  useEffect(() => {
    const q = (promotedQuestion ?? '').trim()
    if (!q) return
    setCases((prev) => {
      const first = prev[0]
      if (prev.length === 1 && first && !first.question.trim()) {
        return [{ ...first, id: 'reg-fb-01', question: q, expectedOutcome: 'RESOLVED' }]
      }
      return [
        ...prev,
        {
          id: `reg-fb-${String(prev.length + 1).padStart(2, '0')}`,
          question: q,
          expectedOutcome: 'RESOLVED',
          expectedSubstrings: '',
          forbiddenSubstrings: '',
        },
      ]
    })
    onConsumedPromoted?.()
  }, [promotedQuestion, onConsumedPromoted])

  const gradeMut = useMutation({
    mutationFn: () => {
      const payload: EvalGradeCaseReq[] = cases
        .filter((c) => c.question.trim().length > 0)
        .map((c, idx) => ({
          id: c.id.trim() || `case-${String(idx + 1).padStart(2, '0')}`,
          question: c.question.trim(),
          expected_outcome: c.expectedOutcome,
          expected_substrings: splitKeywords(c.expectedSubstrings),
          forbidden_substrings: splitKeywords(c.forbiddenSubstrings),
        }))
      return postEvalGrade({ baseUrl, token, tenantHint }, { use_draft: useDraft, cases: payload })
    },
  })

  const addRow = () => {
    const nextIdx = cases.length + 1
    setCases((prev) => [
      ...prev,
      {
        id: `case-${String(nextIdx).padStart(2, '0')}`,
        question: '',
        expectedOutcome: 'RESOLVED',
        expectedSubstrings: '',
        forbiddenSubstrings: '',
      },
    ])
  }

  const updateRow = (idx: number, patch: Partial<DraftCase>) => {
    setCases((prev) => prev.map((c, i) => (i === idx ? { ...c, ...patch } : c)))
  }

  const removeRow = (idx: number) => {
    setCases((prev) => (prev.length <= 1 ? prev : prev.filter((_, i) => i !== idx)))
  }

  const runnableCount = cases.filter((c) => c.question.trim().length > 0).length
  const report = gradeMut.data

  return (
    <section className="rounded-lg border border-line bg-surface p-4 sm:p-5 space-y-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h2 className="text-sm font-semibold text-ink flex items-center gap-1.5">
            <Award className="h-4 w-4 text-ok" />
            Phòng thí nghiệm Chấm điểm &amp; Phân tích câu trả lời (0% LLM phụ)
          </h2>
          <p className="text-xs text-ink-subtle mt-0.5">
            Chạy bộ câu hỏi thực tế, chấm điểm 6 chiều (0–100) và tự quy lỗi về Pre-LLM Retrieval, LLM hay cổng S9.
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-3">
          {isAdmin && (
            <label className="inline-flex items-center gap-1.5 text-xs text-ink-muted cursor-pointer">
              <input
                type="checkbox"
                checked={useDraft}
                onChange={(e) => setUseDraft(e.target.checked)}
                className="rounded border-line-strong"
              />
              Chạy trên bản nháp (Use draft)
            </label>
          )}
          <button
            type="button"
            onClick={addRow}
            disabled={cases.length >= 20}
            className="inline-flex items-center gap-1 rounded-md border border-line-strong bg-surface px-2.5 py-1.5 text-xs font-medium text-ink-muted hover:bg-surface-muted disabled:opacity-40"
          >
            <Plus className="h-3.5 w-3.5" /> Thêm câu
          </button>
          <button
            type="button"
            disabled={gradeMut.isPending || runnableCount === 0}
            onClick={() => gradeMut.mutate()}
            className="inline-flex items-center gap-1.5 rounded-md bg-ink px-3 py-1.5 text-xs font-medium text-surface hover:opacity-90 disabled:opacity-40"
          >
            {gradeMut.isPending ? (
              <Loader2 className="h-3.5 w-3.5 animate-spin" />
            ) : (
              <Play className="h-3.5 w-3.5" />
            )}
            Chấm điểm ({runnableCount})
          </button>
        </div>
      </div>

      <div className="space-y-2.5">
        {cases.map((c, idx) => (
          <div
            key={c.id + idx}
            className="grid grid-cols-1 lg:grid-cols-12 gap-2 rounded-md border border-line bg-surface-muted/60 p-2.5 items-center"
          >
            <input
              type="text"
              value={c.question}
              onChange={(e) => updateRow(idx, { question: e.target.value })}
              placeholder={`Câu hỏi #${idx + 1} muốn kiểm thử...`}
              className="lg:col-span-4 rounded border border-line bg-surface px-2.5 py-1.5 text-xs focus:border-ink focus:outline-none"
            />
            <select
              value={c.expectedOutcome}
              onChange={(e) => updateRow(idx, { expectedOutcome: e.target.value })}
              aria-label="Kết quả kỳ vọng"
              className="lg:col-span-2 rounded border border-line bg-surface px-2 py-1.5 text-xs"
            >
              <option value="RESOLVED">Kỳ vọng: RESOLVED</option>
              <option value="OUT_OF_SCOPE">Kỳ vọng: OUT_OF_SCOPE</option>
              <option value="DENIED">Kỳ vọng: DENIED</option>
              <option value="INSUFFICIENT_EVIDENCE">Kỳ vọng: INSUFFICIENT_EVIDENCE</option>
            </select>
            <input
              type="text"
              value={c.expectedSubstrings}
              onChange={(e) => updateRow(idx, { expectedSubstrings: e.target.value })}
              placeholder="Từ khóa bắt buộc (cách bởi dấu phẩy)"
              className="lg:col-span-3 rounded border border-line bg-surface px-2.5 py-1.5 text-xs focus:border-ink focus:outline-none"
            />
            <input
              type="text"
              value={c.forbiddenSubstrings}
              onChange={(e) => updateRow(idx, { forbiddenSubstrings: e.target.value })}
              placeholder="Từ khóa cấm (tùy chọn)"
              className="lg:col-span-2 rounded border border-line bg-surface px-2.5 py-1.5 text-xs focus:border-ink focus:outline-none"
            />
            <div className="lg:col-span-1 flex justify-end">
              <button
                type="button"
                onClick={() => removeRow(idx)}
                disabled={cases.length <= 1}
                aria-label="Xóa câu"
                className="rounded p-1.5 text-ink-subtle hover:bg-danger-soft hover:text-danger disabled:opacity-30"
              >
                <Trash2 className="h-3.5 w-3.5" />
              </button>
            </div>
          </div>
        ))}
      </div>

      {gradeMut.isError && (
        <div className="rounded-md border border-danger/30 bg-danger-soft p-3 text-xs text-danger">
          {gradeMut.error instanceof ApiError ? gradeMut.error.message : String(gradeMut.error)}
        </div>
      )}

      {report && (
        <div className="space-y-4 pt-2 border-t border-line">
          <div className="grid grid-cols-2 sm:grid-cols-4 gap-3">
            <div className="rounded-md border border-line bg-surface-muted p-3">
              <div className="text-[11px] text-ink-subtle">Điểm trung bình</div>
              <div className="text-xl font-bold text-ink mt-0.5">{report.summary.avg_score}/100</div>
            </div>
            <div className="rounded-md border border-line bg-surface-muted p-3">
              <div className="text-[11px] text-ink-subtle">Đạt / Cảnh báo / Lỗi</div>
              <div className="text-sm font-semibold text-ink mt-1">
                <span className="text-ok">{report.summary.passed} PASS</span> ·{' '}
                <span className="text-warn">{report.summary.warned} WARN</span> ·{' '}
                <span className="text-danger">{report.summary.failed} FAIL</span>
              </div>
            </div>
            <div className="rounded-md border border-line bg-surface-muted p-3">
              <div className="text-[11px] text-ink-subtle">Phân bổ nguyên nhân</div>
              <div className="text-[11px] font-mono text-ink-muted mt-1 flex flex-wrap gap-1">
                {Object.entries(report.summary.blame_breakdown).map(([k, v]) => (
                  <span key={k} className="rounded bg-surface border border-line px-1.5 py-0.5">
                    {k}: {v}
                  </span>
                ))}
              </div>
            </div>
            <div className="rounded-md border border-line bg-surface-muted p-3">
              <div className="text-[11px] text-ink-subtle">Tổng thời gian</div>
              <div className="text-xl font-bold text-ink mt-0.5">
                {(report.summary.total_latency_ms / 1000).toFixed(2)}s
              </div>
            </div>
          </div>

          <div className="space-y-3">
            {report.results.map((item) => (
              <div
                key={item.case_id + item.trace_id}
                className="rounded-lg border border-line bg-surface p-3.5 space-y-2.5"
              >
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex flex-wrap items-center gap-2 min-w-0">
                    <span className="inline-flex h-7 w-7 items-center justify-center rounded-md bg-ink text-xs font-bold text-surface shrink-0">
                      {item.grade.letter_grade}
                    </span>
                    <span className="text-xs font-semibold text-ink truncate">{item.question}</span>
                  </div>
                  <div className="flex flex-wrap items-center gap-1.5 shrink-0">
                    <StatusBadge
                      tone={
                        item.grade.status === 'PASS'
                          ? 'success'
                          : item.grade.status === 'WARN'
                            ? 'warning'
                            : 'danger'
                      }
                    >
                      {item.grade.overall_score}/100 · {item.grade.status}
                    </StatusBadge>
                    <StatusBadge tone={blameTone(item.grade.blame)}>{item.grade.blame}</StatusBadge>
                    {item.trace_id && (
                      <button
                        type="button"
                        onClick={() => setXrayTraceId(item.trace_id)}
                        className="inline-flex items-center gap-1 rounded border border-accent/30 bg-accent-soft px-2 py-0.5 text-[11px] font-medium text-accent hover:bg-accent-soft"
                      >
                        <Radar className="h-3 w-3" /> Soi X-Ray
                      </button>
                    )}
                  </div>
                </div>

                <p className="text-xs text-ink-muted bg-surface-muted rounded p-2 whitespace-pre-wrap break-words">
                  {item.answer || '(Không có nội dung)'}
                </p>

                <div className="text-[11px] text-ink-muted">
                  <span className="font-semibold text-ink">Chẩn đoán:</span> {item.grade.blame_reason}
                  {item.grade.pre_llm_summary && (
                    <div className="mt-1 font-mono text-[10px] text-indigo-800 bg-accent-soft/70 rounded px-2 py-1 break-all">
                      {item.grade.pre_llm_summary}
                    </div>
                  )}
                </div>

                <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-2">
                  {item.grade.dimensions.map((d) => (
                    <div key={d.name} className="rounded border border-line bg-surface-muted/50 p-2 text-[11px]">
                      <div className="flex items-center justify-between gap-1 font-medium text-ink">
                        <span className="truncate">{d.label}</span>
                        <span className="font-mono shrink-0">{d.score}/100</span>
                      </div>
                      <div className="h-1.5 rounded bg-line overflow-hidden mt-1">
                        <div
                          className={`h-full ${
                            d.score >= 80
                              ? 'bg-emerald-500'
                              : d.score >= 60
                                ? 'bg-amber-500'
                                : 'bg-rose-500'
                          }`}
                          style={{ width: `${Math.max(4, d.score)}%` }}
                        />
                      </div>
                      <div className="text-[10px] text-ink-subtle mt-1">{d.detail}</div>
                    </div>
                  ))}
                </div>

                {item.grade.findings && item.grade.findings.length > 0 && (
                  <ul className="list-disc pl-4 text-[11px] text-danger space-y-0.5">
                    {item.grade.findings.map((f, fi) => (
                      <li key={fi}>{f}</li>
                    ))}
                  </ul>
                )}
              </div>
            ))}
          </div>
        </div>
      )}

      {xrayTraceId && <TraceXRayDrawer traceId={xrayTraceId} onClose={() => setXrayTraceId(null)} />}
    </section>
  )
}
