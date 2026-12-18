import { useQuery } from '@tanstack/react-query'
import { AlertTriangle, ArrowUpRight, Check, Copy, FileText, Loader2, ShieldCheck } from 'lucide-react'
import { Link } from 'react-router-dom'
import { getTrace } from '../api/client'
import type { AskResponse } from '../api/types'
import { useSessionStore } from '../store/session'
import { StatusBadge } from './StatusBadge'

interface TraceStepRow {
  stage?: string
  name?: string
  status?: string
  reason?: string
}

interface QueryEvidenceSidebarProps {
  response?: AskResponse
  selectedTraceId?: string | null
  copiedId: string | null
  onCopy: (text: string) => void
}

export function QueryEvidenceSidebar({
  response,
  selectedTraceId,
  copiedId,
  onCopy,
}: QueryEvidenceSidebarProps) {
  const { baseUrl, token, tenantHint } = useSessionStore()
  const activeTraceId = response?.trace_id || selectedTraceId || ''

  const traceQuery = useQuery({
    queryKey: ['query-sidebar-trace', baseUrl, token, tenantHint, selectedTraceId],
    queryFn: () => getTrace({ baseUrl, token, tenantHint }, selectedTraceId!),
    enabled: Boolean(!response && selectedTraceId && token.trim()),
    retry: false,
  })

  const traceSteps = Array.isArray(traceQuery.data?.record.steps)
    ? (traceQuery.data?.record.steps as TraceStepRow[])
    : []

  return (
    <div className="rounded-card border border-line bg-surface shadow-card flex flex-col h-full overflow-hidden">
      <div className="px-4 py-3 border-b border-line flex items-center justify-between gap-2 shrink-0 bg-surface-muted/40">
        <div className="flex items-center gap-2 min-w-0">
          <ShieldCheck className="h-4 w-4 text-accent shrink-0" />
          <h2 className="text-xs font-semibold uppercase tracking-wide text-ink truncate">
            Bằng chứng &amp; Kiểm định S9
          </h2>
        </div>
        {activeTraceId && (
          <div className="flex items-center gap-1.5 shrink-0">
            <button
              type="button"
              onClick={() => onCopy(activeTraceId)}
              className="inline-flex items-center gap-1 rounded-control border border-line bg-surface px-2 py-0.5 text-[11px] font-mono text-ink-muted hover:text-ink cursor-pointer"
            >
              {copiedId === activeTraceId ? (
                <Check className="h-3 w-3 text-ok" />
              ) : (
                <Copy className="h-3 w-3" />
              )}
              {activeTraceId.slice(0, 10)}
            </button>
            <Link
              to={`/evidence?trace=${encodeURIComponent(activeTraceId)}`}
              className="inline-flex items-center gap-0.5 text-xs font-medium text-accent hover:underline"
            >
              Trace
              <ArrowUpRight className="h-3.5 w-3.5" />
            </Link>
          </div>
        )}
      </div>

      <div className="flex-1 min-h-0 overflow-y-auto p-4 space-y-4">
        {!response && !selectedTraceId ? (
          <div className="h-full flex flex-col items-center justify-center text-center px-4 py-10 space-y-2">
            <FileText className="h-8 w-8 text-ink-subtle/60" />
            <div className="text-xs font-medium text-ink">Chưa chọn lượt trả lời</div>
            <p className="text-xs text-ink-subtle max-w-xs">
              Gửi câu hỏi hoặc bấm vào bất kỳ câu trả lời nào của Trợ lý EAIS để xem trích dẫn nguồn, xung đột dữ liệu và các chặng kiểm định S0–S10.
            </p>
          </div>
        ) : !response && selectedTraceId ? (
          traceQuery.isLoading ? (
            <div className="py-10 flex items-center justify-center gap-2 text-xs text-ink-subtle">
              <Loader2 className="h-4 w-4 animate-spin" /> Đang tải dấu vết kiểm định...
            </div>
          ) : traceQuery.isError ? (
            <div className="rounded-control border border-danger/30 bg-danger-soft p-3 text-xs text-danger">
              Không thể tải chi tiết trace <code className="font-mono">{selectedTraceId}</code>.
            </div>
          ) : traceQuery.data ? (
            <div className="space-y-3">
              <div className="rounded-control border border-line bg-surface-muted/50 p-3 flex flex-wrap items-center gap-2 text-xs">
                {traceQuery.data.record.total_ms !== undefined && (
                  <StatusBadge tone="neutral" mono>
                    Tổng thời gian: {traceQuery.data.record.total_ms} ms
                  </StatusBadge>
                )}
                <StatusBadge tone="info">{traceSteps.length} chặng kiểm soát</StatusBadge>
              </div>
              {traceSteps.length > 0 ? (
                <ol className="space-y-2">
                  {traceSteps.map((step, idx) => {
                    const failed =
                      step.status === 'fail' || step.status === 'error' || step.status === 'rejected'
                    return (
                      <li
                        key={`${step.stage ?? idx}-${idx}`}
                        className={`rounded-control border p-2.5 text-xs space-y-1 ${
                          failed ? 'border-danger/30 bg-danger-soft' : 'border-line bg-surface-muted/40'
                        }`}
                      >
                        <div className="flex items-center justify-between gap-2">
                          <span className="font-semibold text-ink">
                            {step.stage || `B${idx}`} {step.name ? `· ${step.name}` : ''}
                          </span>
                          {step.status && (
                            <StatusBadge tone={failed ? 'danger' : 'success'}>
                              {failed ? 'Đã chặn' : 'Đạt'}
                            </StatusBadge>
                          )}
                        </div>
                        {step.reason && <p className="text-ink-muted leading-relaxed">{step.reason}</p>}
                      </li>
                    )
                  })}
                </ol>
              ) : (
                <p className="text-xs text-ink-subtle">Trace không có danh sách chặng chi tiết.</p>
              )}
            </div>
          ) : null
        ) : response ? (
          <>
            <div className="rounded-control border border-line bg-surface-muted/50 p-3 flex flex-wrap items-center gap-2 text-xs">
              <span className="text-ink-subtle">Verdict:</span>
              <StatusBadge tone={response.verdict.pass ? 'success' : 'danger'} mono>
                {response.verdict.pass ? 'PASS' : 'BLOCK'} / {response.verdict.action}
              </StatusBadge>
              {response.intent && (
                <span className="text-ink-subtle">
                  Intent: <code className="font-mono text-ink">{response.intent}</code>
                </span>
              )}
              {response.pack_version && (
                <span className="font-mono text-[11px] text-ink-subtle">
                  pack: {response.pack_version.slice(0, 10)}
                </span>
              )}
            </div>

            {response.conflicts && response.conflicts.length > 0 && (
              <div className="space-y-2">
                <div className="text-xs font-semibold text-danger flex items-center gap-1.5">
                  <AlertTriangle className="h-3.5 w-3.5" />
                  Xung đột nguồn ({response.conflicts.length})
                </div>
                {response.conflicts.map((c) => (
                  <div
                    key={c.key}
                    className="rounded-control border border-danger/30 bg-danger-soft p-3 space-y-1.5 text-xs"
                  >
                    <div className="font-mono font-medium text-ink">{c.key}</div>
                    <div className="text-danger">{c.reason}</div>
                    {c.others && c.others.length > 0 && (
                      <div className="pt-1 space-y-1">
                        {c.others.map((o, idx) => (
                          <div
                            key={`${o.source_type}-${idx}`}
                            className="flex items-center justify-between font-mono tabular-nums text-ink bg-surface rounded px-2 py-1 border border-line"
                          >
                            <span>{o.source_type}</span>
                            <span>
                              {o.number} {o.unit}
                            </span>
                          </div>
                        ))}
                      </div>
                    )}
                  </div>
                ))}
              </div>
            )}

            {response.verdict.violations && response.verdict.violations.length > 0 && (
              <div className="space-y-2">
                <div className="text-xs font-semibold text-danger">
                  Cảnh báo cổng kiểm định ({response.verdict.violations.length})
                </div>
                {response.verdict.violations.map((v, i) => (
                  <div
                    key={`${v.code}-${i}`}
                    className="rounded-control border border-danger/30 bg-danger-soft p-2.5 text-xs space-y-1"
                  >
                    <div className="flex items-center justify-between gap-2">
                      <span className="font-mono font-medium text-ink">{v.code}</span>
                      <StatusBadge tone="danger" mono>
                        {v.severity}
                      </StatusBadge>
                    </div>
                    <div className="text-ink-muted">{v.detail}</div>
                  </div>
                ))}
              </div>
            )}

            <div className="space-y-2">
              <div className="text-xs font-semibold uppercase tracking-wide text-ink-subtle">
                Trích dẫn nguồn ({response.citations?.length ?? 0})
              </div>
              {response.citations && response.citations.length > 0 ? (
                <ul className="space-y-2">
                  {response.citations.map((cit) => (
                    <li
                      key={cit.evidence_id}
                      className="rounded-control border border-line bg-surface-muted/40 p-3 text-xs space-y-1"
                    >
                      <div className="flex items-center justify-between gap-2">
                        <span className="font-mono font-medium text-ink truncate">
                          {cit.evidence_id}
                        </span>
                        <StatusBadge tone="neutral" mono>
                          {cit.source.source_type}
                        </StatusBadge>
                      </div>
                      <div className="text-ink-muted">{cit.source.name}</div>
                      {cit.source.document_id && (
                        <div className="font-mono text-[11px] text-ink-subtle truncate">
                          doc: {cit.source.document_id}
                          {cit.source.document_version ? ` v${cit.source.document_version}` : ''}
                        </div>
                      )}
                    </li>
                  ))}
                </ul>
              ) : (
                <div className="text-xs text-ink-subtle">
                  Chưa có trích dẫn nào cho lượt hỏi hiện tại.
                </div>
              )}
            </div>
          </>
        ) : null}
      </div>
    </div>
  )
}
