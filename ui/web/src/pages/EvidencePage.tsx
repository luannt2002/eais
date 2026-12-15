import { useMutation } from '@tanstack/react-query'
import { FileSearch, Loader2, Search } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { ApiError, getTrace, postEvidence } from '../api/client'
import { AnswerEvalLab } from '../components/AnswerEvalLab'
import { BlockMonitoringPanel } from '../components/BlockMonitoringPanel'
import { InspectorLabPanel } from '../components/InspectorLabPanel'
import { StatusBadge } from '../components/StatusBadge'
import { useSessionStore } from '../store/session'

const STAGE_TITLES: Record<string, string> = {
  S0: 'Tiếp nhận câu hỏi',
  S1: 'Kiểm tra danh tính & quyền hạn',
  S2: 'Chuẩn hóa ngôn ngữ & thời gian',
  S3: 'Nhận diện đối tượng dữ liệu',
  S4: 'Phân loại ý định câu hỏi',
  S5: 'Chọn luồng xử lý phù hợp',
  S6: 'Tìm kiếm bằng chứng gốc',
  S7: 'Xếp hạng & lọc đoạn trích',
  S8: 'Tổng hợp câu trả lời',
  S9: 'Kiểm định an toàn & số liệu',
  S10: 'Lưu nhật ký & giao kết quả',
}

interface TraceStepView {
  stage?: string
  name?: string
  status?: string
  reason?: string
}

export function EvidencePage() {
  const { baseUrl, token, tenantHint } = useSessionStore()
  const [searchParams] = useSearchParams()
  const [queryText, setQueryText] = useState('')
  const [topK, setTopK] = useState(6)
  const [traceId, setTraceId] = useState(searchParams.get('trace') || '')
  const [activeTab, setActiveTab] = useState<'trace' | 'blocks'>('trace')
  const [promotedEvalQuestion, setPromotedEvalQuestion] = useState<string | null>(null)

  const evidenceMutation = useMutation({
    mutationFn: () =>
      postEvidence({ baseUrl, token, tenantHint }, { text: queryText.trim(), k: topK }),
  })

  const traceMutation = useMutation({
    mutationFn: (id: string) => getTrace({ baseUrl, token, tenantHint }, id),
  })

  useEffect(() => {
    const t = searchParams.get('trace')
    if (t) {
      setTraceId(t)
      traceMutation.mutate(t)
    }
    // Only auto-fetch when the query param changes.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [searchParams])

  return (
    <div className="flex-1 flex flex-col min-h-0">
      <header className="min-h-14 px-4 sm:px-6 py-2.5 border-b border-slate-200 bg-white flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-3">
          <h1 className="text-base font-semibold text-slate-900">Bằng chứng &amp; Giải trình quyết định</h1>
          <div className="inline-flex rounded-md border border-slate-200 bg-slate-50 p-0.5 text-xs">
            <button
              type="button"
              onClick={() => setActiveTab('trace')}
              className={`rounded px-2.5 py-1 font-medium cursor-pointer transition-colors ${
                activeTab === 'trace'
                  ? 'bg-white text-slate-900 shadow-2xs'
                  : 'text-slate-600 hover:text-slate-900'
              }`}
            >
              Tra cứu &amp; Chấm điểm
            </button>
            <button
              type="button"
              onClick={() => setActiveTab('blocks')}
              className={`rounded px-2.5 py-1 font-medium cursor-pointer transition-colors ${
                activeTab === 'blocks'
                  ? 'bg-white text-slate-900 shadow-2xs'
                  : 'text-slate-600 hover:text-slate-900'
              }`}
            >
              Giám sát Chặn (Đúng / Nhầm)
            </button>
          </div>
        </div>
        <span className="text-xs text-slate-500">
          Tra cứu đoạn trích gốc, chấm điểm câu trả lời &amp; giám sát tỷ lệ chặn nhầm
        </span>
      </header>

      {activeTab === 'blocks' ? (
        <div className="p-4 sm:p-6">
          <BlockMonitoringPanel
            onPromoteToEval={(q) => {
              setPromotedEvalQuestion(q)
              setActiveTab('trace')
            }}
          />
        </div>
      ) : (
        <>
      <div className="p-4 sm:p-6 grid grid-cols-1 xl:grid-cols-12 gap-4 sm:gap-6 items-start">
        <section className="xl:col-span-6 rounded-lg border border-slate-200 bg-white p-5 space-y-4">
          <div>
            <h2 className="text-sm font-semibold text-slate-900">
              Tìm đoạn bằng chứng gốc trong kho tài liệu
            </h2>
            <p className="text-xs text-slate-500 mt-0.5">
              Xem chính xác các đoạn tài liệu phù hợp nhất mà quyền của bạn được phép đọc
            </p>
          </div>

          <div className="flex gap-2">
            <input
              type="text"
              value={queryText}
              onChange={(e) => setQueryText(e.target.value)}
              placeholder="Ví dụ: SOP-101 hoàn tiền..."
              className="flex-1 rounded-md border border-slate-200 bg-slate-50 px-3 py-2 text-sm focus:border-slate-900 focus:bg-white focus:outline-none"
            />
            <input
              type="number"
              min={1}
              max={12}
              value={topK}
              onChange={(e) => setTopK(Math.min(12, Math.max(1, Number(e.target.value) || 6)))}
              className="w-16 rounded-md border border-slate-200 bg-slate-50 px-2 py-2 text-sm font-mono tabular-nums text-center focus:border-slate-900 focus:bg-white focus:outline-none"
              title="Top K (1-12)"
            />
            <button
              type="button"
              onClick={() => queryText.trim() && evidenceMutation.mutate()}
              disabled={evidenceMutation.isPending || !queryText.trim()}
              className="inline-flex items-center gap-1.5 rounded-md bg-slate-900 px-3.5 py-2 text-sm font-medium text-white hover:bg-slate-800 disabled:opacity-50"
            >
              {evidenceMutation.isPending ? (
                <Loader2 className="h-4 w-4 animate-spin" />
              ) : (
                <FileSearch className="h-4 w-4" />
              )}
              Truy xuất
            </button>
          </div>

          {evidenceMutation.isError && (
            <div className="rounded-md border border-rose-200 bg-rose-50 p-3 text-xs text-rose-800">
              {evidenceMutation.error instanceof ApiError
                ? evidenceMutation.error.body.error
                : String(evidenceMutation.error)}
            </div>
          )}

          {evidenceMutation.data && (
            <div className="space-y-2.5">
              <div className="text-xs font-medium uppercase tracking-wide text-slate-500">
                Kết quả ({evidenceMutation.data.evidence?.length ?? 0})
              </div>
              {evidenceMutation.data.evidence?.map((ev) => (
                <div
                  key={ev.id}
                  className="rounded-md border border-slate-200 bg-slate-50/60 p-3 space-y-1.5"
                >
                  <div className="flex items-center justify-between gap-2 text-xs">
                    <span className="font-mono font-medium text-slate-900">{ev.id}</span>
                    <div className="flex items-center gap-1.5">
                      <StatusBadge tone="neutral" mono>
                        {ev.kind}
                      </StatusBadge>
                      <StatusBadge tone="info" mono>
                        auth {ev.authority}
                      </StatusBadge>
                    </div>
                  </div>
                  <p className="text-xs text-slate-700 whitespace-pre-wrap leading-relaxed">
                    {ev.text}
                  </p>
                  <div className="text-[11px] font-mono text-slate-500">
                    {ev.source.source_type} · {ev.source.name}
                  </div>
                </div>
              ))}
            </div>
          )}
        </section>

        <section className="xl:col-span-6 rounded-lg border border-slate-200 bg-white p-5 space-y-4">
          <div>
            <h2 className="text-sm font-semibold text-slate-900">Giải trình từng bước xử lý</h2>
            <p className="text-xs text-slate-500 mt-0.5">
              Xem dấu vết quyết định, thời gian từng chặng và bằng chứng kiểm toán
            </p>
          </div>

          <div className="flex gap-2">
            <input
              type="text"
              value={traceId}
              onChange={(e) => setTraceId(e.target.value)}
              placeholder="Nhập trace_id..."
              className="flex-1 rounded-md border border-slate-200 bg-slate-50 px-3 py-2 text-sm font-mono focus:border-slate-900 focus:bg-white focus:outline-none"
            />
            <button
              type="button"
              onClick={() => traceId.trim() && traceMutation.mutate(traceId.trim())}
              disabled={traceMutation.isPending || !traceId.trim()}
              className="inline-flex items-center gap-1.5 rounded-md bg-slate-900 px-3.5 py-2 text-sm font-medium text-white hover:bg-slate-800 disabled:opacity-50"
            >
              {traceMutation.isPending ? (
                <Loader2 className="h-4 w-4 animate-spin" />
              ) : (
                <Search className="h-4 w-4" />
              )}
              Xem Trace
            </button>
          </div>

          {traceMutation.isError && (
            <div className="rounded-md border border-rose-200 bg-rose-50 p-3 text-xs text-rose-800">
              {traceMutation.error instanceof ApiError
                ? traceMutation.error.body.error
                : String(traceMutation.error)}
            </div>
          )}

          {traceMutation.data && (
            <div className="space-y-4">
              <div className="flex flex-wrap gap-2">
                {traceMutation.data.record.total_ms !== undefined && (
                  <StatusBadge tone="neutral">
                    Tổng thời gian: {traceMutation.data.record.total_ms} ms
                  </StatusBadge>
                )}
                <StatusBadge tone="info">
                  {traceMutation.data.record.steps?.length ?? 0} chặng kiểm soát
                </StatusBadge>
              </div>

              {Array.isArray(traceMutation.data.record.steps) &&
                traceMutation.data.record.steps.length > 0 && (
                  <ol className="space-y-2">
                    {(traceMutation.data.record.steps as TraceStepView[]).map((step, idx) => {
                      const code = step.stage || `B${idx}`
                      const title = STAGE_TITLES[code] || step.name || code
                      const failed =
                        step.status === 'fail' ||
                        step.status === 'error' ||
                        step.status === 'rejected'
                      return (
                        <li
                          key={`${code}-${idx}`}
                          className={`rounded-md border p-3 text-xs space-y-1 ${
                            failed
                              ? 'border-rose-200 bg-rose-50/60'
                              : 'border-slate-200 bg-slate-50/50'
                          }`}
                        >
                          <div className="flex items-center justify-between gap-2">
                            <span className="font-semibold text-slate-900">
                              {code} · {title}
                            </span>
                            {step.status && (
                              <StatusBadge tone={failed ? 'danger' : 'success'}>
                                {failed ? 'Đã chặn' : 'Đạt'}
                              </StatusBadge>
                            )}
                          </div>
                          {step.reason && (
                            <p className="text-slate-600 leading-relaxed">{step.reason}</p>
                          )}
                        </li>
                      )
                    })}
                  </ol>
                )}

              <details className="rounded-md border border-slate-200 bg-slate-50 p-3">
                <summary className="text-xs font-medium text-slate-600 cursor-pointer">
                  Xem dữ liệu JSON kỹ thuật (dành cho IT)
                </summary>
                <pre className="mt-2 text-[11px] font-mono text-slate-700 overflow-auto max-h-72">
                  {JSON.stringify(traceMutation.data.record, null, 2)}
                </pre>
              </details>
            </div>
          )}
        </section>
      </div>
      <div className="px-4 sm:px-6 pb-6">
        <AnswerEvalLab
          promotedQuestion={promotedEvalQuestion}
          onConsumedPromoted={() => setPromotedEvalQuestion(null)}
        />
      </div>
      <div className="px-4 sm:px-6 pb-8">
        <InspectorLabPanel />
      </div>
        </>
      )}
    </div>
  )
}
