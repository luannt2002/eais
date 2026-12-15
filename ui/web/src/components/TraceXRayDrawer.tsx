import { useQuery } from '@tanstack/react-query'
import { Activity, AlertTriangle, CheckCircle2, Clock, Code2, Cpu, Database, Loader2, ShieldCheck, X } from 'lucide-react'
import { useEffect, useState } from 'react'
import { ApiError, getTrace } from '../api/client'
import { useSessionStore } from '../store/session'
import { StatusBadge, toneForOutcome } from './StatusBadge'

interface StepView {
  stage: string
  status: string
  reasons: string[]
}

function normalizeSteps(raw: Array<Record<string, unknown>>): StepView[] {
  return raw.map((st, idx) => ({
    stage: String(st.stage ?? st.name ?? `Bước ${idx + 1}`),
    status: String(st.status ?? ''),
    reasons: Array.isArray(st.reasons)
      ? st.reasons.map(String)
      : typeof st.reason === 'string' && st.reason
        ? [st.reason]
        : [],
  }))
}

interface BlameDiagnosis {
  layer: 'PRE_LLM_GATE' | 'PRE_LLM_RETRIEVAL' | 'LLM_GENERATION' | 'POST_LLM_S9' | 'HEALTHY'
  tone: 'success' | 'warning' | 'danger' | 'info'
  title: string
  detail: string
}

function diagnosePipelineBlame(
  outcome: string,
  steps: StepView[],
): BlameDiagnosis {
  const byStage = new Map(steps.map((s) => [s.stage, s]))
  const s6 = byStage.get('S6')
  const s7 = byStage.get('S7')
  const s8 = byStage.get('S8')
  const s9 = byStage.get('S9')
  const s8Text = (s8?.reasons ?? []).join(' ')
  const s9Text = (s9?.reasons ?? []).join(' ')
  const hasPayload = s8Text.includes('PRE_LLM_PAYLOAD:')

  if (outcome === 'OUT_OF_SCOPE' || outcome === 'FORBIDDEN' || outcome === 'CLARIFICATION') {
    return {
      layer: 'PRE_LLM_GATE',
      tone: 'info',
      title: 'Chặn sớm ở tầng Pre-LLM (S0–S5 · 0% LLM)',
      detail: 'Yêu cầu được xử lý tất định trước khi truy hồi hoặc gọi LLM.',
    }
  }
  if (outcome === 'INSUFFICIENT_EVIDENCE' || (!hasPayload && (s6?.status === 'deviant' || s7?.status === 'deviant'))) {
    return {
      layer: 'PRE_LLM_RETRIEVAL',
      tone: 'warning',
      title: 'Lỗi tại tầng Pre-LLM Truy hồi / Rerank (S6–S7 · LLM chưa được gọi)',
      detail: 'Kho dữ liệu không có đoạn khớp hoặc ngưỡng Rerank/Floor ở S7 đã lọc hết trước khi tới LLM.',
    }
  }
  if (
    s9?.status === 'deviant' ||
    (s9?.status !== 'skipped' && s9Text && !s9Text.includes('không validator nào báo vi phạm') && outcome !== 'RESOLVED')
  ) {
    return {
      layer: 'POST_LLM_S9',
      tone: 'danger',
      title: 'Lỗi tại tầng Hậu kiểm S9 (Post-LLM Guardrail)',
      detail: 'LLM đã sinh câu trả lời nhưng bị S9 chặn (sai số liệu *big.Rat, DLP hoặc PromptLeak).',
    }
  }
  if (s8?.status === 'deviant' || s8Text.includes('model lỗi') || s8Text.includes('model_refused')) {
    return {
      layer: 'LLM_GENERATION',
      tone: 'warning',
      title: 'Lỗi tại tầng LLM (S8) — Pre-LLM đã nạp đủ bằng chứng',
      detail: hasPayload
        ? 'Payload bằng chứng đã vào S8 thành công, nhưng cổng LLM lỗi phản hồi hoặc từ chối (xem chi tiết S8 bên dưới).'
        : 'Cổng LLM gặp lỗi khi sinh câu trả lời ở bước S8.',
    }
  }
  return {
    layer: 'HEALTHY',
    tone: 'success',
    title: 'Toàn luồng Pre-LLM → LLM → S9 đạt chuẩn (HEALTHY)',
    detail: 'Dữ liệu truy hồi & rerank khớp tốt, payload vào S8 đầy đủ và vượt qua kiểm định S9.',
  }
}

export function TraceXRayDrawer({
  traceId,
  onClose,
}: {
  traceId: string | null
  onClose: () => void
}) {
  const { baseUrl, token, tenantHint } = useSessionStore()
  const [showRaw, setShowRaw] = useState(false)

  useEffect(() => {
    if (!traceId) return
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose()
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [traceId, onClose])

  const traceQuery = useQuery({
    queryKey: ['trace-xray', baseUrl, tenantHint, traceId],
    queryFn: () => getTrace({ baseUrl, token, tenantHint }, traceId!),
    enabled: Boolean(traceId && token.trim()),
  })

  if (!traceId) return null

  const rec = traceQuery.data?.record
  const decision = rec?.decision as Record<string, unknown> | undefined
  const rawSteps = Array.isArray(rec?.steps) ? rec.steps : []
  const steps = normalizeSteps(rawSteps)
  const spans = Array.isArray(rec?.spans) ? rec.spans : []
  const outcome = typeof decision?.outcome === 'string' ? decision.outcome : ''
  const diagnosis = diagnosePipelineBlame(outcome, steps)
  const s6 = steps.find((s) => s.stage === 'S6')
  const s7 = steps.find((s) => s.stage === 'S7')
  const s8 = steps.find((s) => s.stage === 'S8')
  const preLLMPayload = s8?.reasons.find((r) => r.includes('PRE_LLM_PAYLOAD:'))

  return (
    <div
      className="fixed inset-0 z-50 flex justify-end bg-slate-900/35 backdrop-blur-[1px]"
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose()
      }}
    >
      <div className="w-full max-w-2xl bg-white h-full shadow-2xl border-l border-slate-200 flex flex-col">
        <div className="px-5 py-4 border-b border-slate-200 flex items-center justify-between gap-3">
          <div className="min-w-0">
            <div className="flex items-center gap-2">
              <Activity className="h-4 w-4 text-blue-600" />
              <h3 className="text-sm font-semibold text-slate-900">X-Ray Pipeline S0–S10 &amp; Pre-LLM Audit</h3>
            </div>
            <p className="text-[11px] font-mono text-slate-500 truncate mt-0.5">{traceId}</p>
          </div>
          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={() => setShowRaw((v) => !v)}
              className="inline-flex items-center gap-1 rounded-md border border-slate-200 px-2.5 py-1 text-xs text-slate-700 hover:bg-slate-50 cursor-pointer"
            >
              <Code2 className="h-3.5 w-3.5" />
              {showRaw ? 'Xem từng bước' : 'JSON gốc'}
            </button>
            <button
              type="button"
              onClick={onClose}
              className="rounded-md border border-slate-200 p-1.5 text-slate-500 hover:text-slate-900 hover:bg-slate-50 cursor-pointer"
              title="Đóng (Esc)"
            >
              <X className="h-4 w-4" />
            </button>
          </div>
        </div>

        <div className="flex-1 overflow-y-auto p-5 space-y-4">
          {traceQuery.isLoading ? (
            <div className="flex items-center gap-2 text-xs text-slate-500 py-8 justify-center">
              <Loader2 className="h-4 w-4 animate-spin" />
              Đang tải vết kiểm toán S0–S10...
            </div>
          ) : traceQuery.isError ? (
            <div className="rounded-md border border-rose-200 bg-rose-50 p-3 text-xs text-rose-700">
              {traceQuery.error instanceof ApiError
                ? traceQuery.error.message
                : 'Không tải được vết kiểm toán.'}
            </div>
          ) : showRaw ? (
            <pre className="rounded-md border border-slate-200 bg-slate-950 text-slate-100 p-4 text-[11px] font-mono overflow-x-auto leading-relaxed">
              {JSON.stringify(rec, null, 2)}
            </pre>
          ) : (
            <>
              <div className="rounded-lg border border-slate-200 bg-slate-50 p-3.5 flex flex-wrap items-center gap-2 text-xs">
                {outcome && <StatusBadge tone={toneForOutcome(outcome)}>{outcome}</StatusBadge>}
                {typeof decision?.route === 'string' && (
                  <StatusBadge tone="info">route: {decision.route}</StatusBadge>
                )}
                {typeof decision?.intent === 'string' && decision.intent && (
                  <StatusBadge tone="neutral">intent: {decision.intent}</StatusBadge>
                )}
                {typeof rec?.total_ms === 'number' && (
                  <span className="inline-flex items-center gap-1 font-mono tabular-nums text-[11px] text-slate-600 ml-auto">
                    <Clock className="h-3.5 w-3.5" />
                    {rec.total_ms.toFixed(1)} ms
                  </span>
                )}
              </div>

              <div className="rounded-lg border border-slate-200 bg-white p-3.5 space-y-2">
                <div className="flex items-center justify-between gap-2 flex-wrap">
                  <div className="flex items-center gap-2 text-xs font-semibold text-slate-900">
                    {diagnosis.layer === 'HEALTHY' ? (
                      <CheckCircle2 className="h-4 w-4 text-emerald-600 shrink-0" />
                    ) : diagnosis.layer === 'PRE_LLM_GATE' ? (
                      <ShieldCheck className="h-4 w-4 text-sky-600 shrink-0" />
                    ) : (
                      <AlertTriangle className="h-4 w-4 text-amber-600 shrink-0" />
                    )}
                    <span>Phân định nguyên nhân: {diagnosis.title}</span>
                  </div>
                  <StatusBadge tone={diagnosis.tone} mono>
                    {diagnosis.layer}
                  </StatusBadge>
                </div>
                <p className="text-xs text-slate-600">{diagnosis.detail}</p>
              </div>

              {(s6 || s7 || preLLMPayload) && (
                <div className="rounded-lg border border-slate-200 bg-slate-50/70 p-3.5 space-y-2.5 text-xs">
                  <div className="font-semibold text-slate-900 flex items-center gap-1.5">
                    <Database className="h-3.5 w-3.5 text-slate-600" />
                    <span>Luồng dữ liệu Pre-LLM (S6 DB Query → S7 Rerank → S8 Payload vào LLM)</span>
                  </div>
                  {s6 && s6.reasons.length > 0 && (
                    <div className="rounded border border-slate-200 bg-white p-2.5 space-y-1">
                      <div className="font-mono text-[11px] font-semibold text-slate-700">S6 — Truy vấn DB &amp; Rerank</div>
                      <div className="text-slate-600 leading-relaxed">{s6.reasons.join(' · ')}</div>
                    </div>
                  )}
                  {s7 && s7.reasons.length > 0 && (
                    <div className="rounded border border-slate-200 bg-white p-2.5 space-y-1">
                      <div className="font-mono text-[11px] font-semibold text-slate-700">S7 — Ngữ cảnh được chọn / bị loại</div>
                      <div className="text-slate-600 leading-relaxed">{s7.reasons.join(' · ')}</div>
                    </div>
                  )}
                  <div className="rounded border border-blue-200 bg-blue-50/60 p-2.5 space-y-1">
                    <div className="font-mono text-[11px] font-semibold text-blue-900 flex items-center gap-1.5">
                      <Cpu className="h-3.5 w-3.5" />
                      <span>S8 — Payload thực tế gửi vào LLM (đã che PII)</span>
                    </div>
                    {preLLMPayload ? (
                      <div className="font-mono text-[11px] text-blue-950 break-words leading-relaxed">
                        {preLLMPayload}
                      </div>
                    ) : (
                      <div className="text-[11px] text-slate-500">
                        LLM chưa được gọi ở lượt này (thoát sớm ở Pre-LLM).
                      </div>
                    )}
                  </div>
                </div>
              )}

              {spans.length > 0 && (
                <div className="space-y-1.5">
                  <div className="text-xs font-semibold text-slate-800">Độ trễ từng chặng (Spans)</div>
                  <div className="flex flex-wrap gap-1.5">
                    {spans.map((sp, i) => (
                      <span
                        key={i}
                        className="rounded border border-slate-200 bg-white px-2 py-1 text-[11px] font-mono tabular-nums text-slate-700"
                      >
                        {String(sp.name ?? sp.stage ?? `span_${i}`)}:{' '}
                        <strong>
                          {typeof sp.duration_ms === 'number'
                            ? `${sp.duration_ms.toFixed(1)}ms`
                            : typeof sp.ms === 'number'
                              ? `${sp.ms}ms`
                              : String(sp.ms ?? '-')}
                        </strong>
                      </span>
                    ))}
                  </div>
                </div>
              )}

              <div className="space-y-2">
                <div className="text-xs font-semibold text-slate-800">
                  Chi tiết từng bước quyết định ({steps.length})
                </div>
                {steps.length === 0 ? (
                  <div className="text-xs text-slate-500">Không có bước chi tiết nào được ghi nhận.</div>
                ) : (
                  <div className="space-y-2">
                    {steps.map((st, idx) => (
                      <div
                        key={idx}
                        className="rounded-md border border-slate-200 bg-white p-3 space-y-1"
                      >
                        <div className="flex items-center justify-between gap-2">
                          <span className="text-xs font-semibold font-mono text-slate-900">
                            {st.stage}
                          </span>
                          {st.status && <StatusBadge tone="neutral">{st.status}</StatusBadge>}
                        </div>
                        {st.reasons.length > 0 && (
                          <ul className="list-disc pl-4 space-y-0.5 text-xs text-slate-600">
                            {st.reasons.map((r, ri) => (
                              <li key={ri}>{r}</li>
                            ))}
                          </ul>
                        )}
                      </div>
                    ))}
                  </div>
                )}
              </div>
            </>
          )}
        </div>
      </div>
    </div>
  )
}
