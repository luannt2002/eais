import { Link } from 'react-router-dom'
import { AlertTriangle, ArrowUpRight, Check, Copy } from 'lucide-react'
import type { AskResponse } from '../api/types'
import { StatusBadge } from './StatusBadge'

interface QueryEvidenceSidebarProps {
  response?: AskResponse
  copiedId: string | null
  onCopy: (text: string) => void
}

export function QueryEvidenceSidebar({
  response,
  copiedId,
  onCopy,
}: QueryEvidenceSidebarProps) {
  return (
    <aside className="xl:col-span-5 space-y-4">
      <div className="rounded-lg border border-slate-200 bg-white">
        <div className="px-4 py-3 border-b border-slate-200 flex items-center justify-between">
          <h2 className="text-xs font-semibold uppercase tracking-wide text-slate-600">
            Bằng chứng &amp; Xung đột nguồn
          </h2>
          {response?.trace_id && (
            <div className="flex items-center gap-1.5">
              <button
                type="button"
                onClick={() => onCopy(response.trace_id)}
                className="inline-flex items-center gap-1 rounded border border-slate-200 px-2 py-0.5 text-[11px] font-mono text-slate-600 hover:bg-slate-50"
              >
                {copiedId === response.trace_id ? (
                  <Check className="h-3 w-3 text-emerald-600" />
                ) : (
                  <Copy className="h-3 w-3" />
                )}
                {response.trace_id.slice(0, 12)}
              </button>
              <Link
                to={`/evidence?trace=${encodeURIComponent(response.trace_id)}`}
                className="inline-flex items-center gap-0.5 text-xs font-medium text-slate-700 hover:text-slate-950"
              >
                Trace
                <ArrowUpRight className="h-3.5 w-3.5" />
              </Link>
            </div>
          )}
        </div>

        <div className="p-4 space-y-4">
          {response?.conflicts && response.conflicts.length > 0 && (
            <div className="space-y-2">
              <div className="text-xs font-semibold text-rose-700 flex items-center gap-1.5">
                <AlertTriangle className="h-3.5 w-3.5" />
                SOURCE_CONFLICT ({response.conflicts.length})
              </div>
              {response.conflicts.map((c) => (
                <div
                  key={c.key}
                  className="rounded-md border border-rose-200 bg-rose-50/70 p-3 space-y-1.5 text-xs"
                >
                  <div className="font-mono font-medium text-rose-950">{c.key}</div>
                  <div className="text-rose-800">{c.reason}</div>
                  {c.others && c.others.length > 0 && (
                    <div className="pt-1 space-y-1">
                      {c.others.map((o, idx) => (
                        <div
                          key={`${o.source_type}-${idx}`}
                          className="flex items-center justify-between font-mono tabular-nums text-rose-900 bg-white/80 rounded px-2 py-1 border border-rose-100"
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

          {response?.verdict.violations && response.verdict.violations.length > 0 && (
            <div className="space-y-2">
              <div className="text-xs font-semibold text-rose-700">
                Cảnh báo cổng kiểm định an toàn ({response.verdict.violations.length})
              </div>
              {response.verdict.violations.map((v, i) => (
                <div
                  key={`${v.code}-${i}`}
                  className="rounded-md border border-rose-200 bg-rose-50/50 p-2.5 text-xs space-y-1"
                >
                  <div className="flex items-center justify-between">
                    <span className="font-mono font-medium text-rose-900">{v.code}</span>
                    <StatusBadge tone="danger" mono>
                      {v.severity}
                    </StatusBadge>
                  </div>
                  <div className="text-slate-700">{v.detail}</div>
                </div>
              ))}
            </div>
          )}

          <div className="space-y-2">
            <div className="text-xs font-medium uppercase tracking-wide text-slate-500">
              Citations ({response?.citations?.length ?? 0})
            </div>
            {response?.citations && response.citations.length > 0 ? (
              <ul className="space-y-2">
                {response.citations.map((cit) => (
                  <li
                    key={cit.evidence_id}
                    className="rounded-md border border-slate-200 bg-slate-50/60 p-3 text-xs space-y-1"
                  >
                    <div className="flex items-center justify-between gap-2">
                      <span className="font-mono font-medium text-slate-900">
                        {cit.evidence_id}
                      </span>
                      <StatusBadge tone="neutral" mono>
                        {cit.source.source_type}
                      </StatusBadge>
                    </div>
                    <div className="text-slate-600">{cit.source.name}</div>
                    {cit.source.document_id && (
                      <div className="font-mono text-[11px] text-slate-500">
                        doc: {cit.source.document_id}
                        {cit.source.document_version
                          ? ` v${cit.source.document_version}`
                          : ''}
                      </div>
                    )}
                  </li>
                ))}
              </ul>
            ) : (
              <div className="text-xs text-slate-400">
                Chưa có trích dẫn nào cho lượt hỏi hiện tại.
              </div>
            )}
          </div>
        </div>
      </div>
    </aside>
  )
}
