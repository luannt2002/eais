import { useMutation } from '@tanstack/react-query'
import { FileSearch, Search } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { ApiError, getTrace, postEvidence } from '../api/client'
import { AnswerEvalLab } from '../components/AnswerEvalLab'
import { BlockMonitoringPanel } from '../components/BlockMonitoringPanel'
import { InspectorLabPanel } from '../components/InspectorLabPanel'
import { StatusBadge } from '../components/StatusBadge'
import { Button } from '../components/ui/Button'
import { TextInput } from '../components/ui/Field'
import { InlineAlert } from '../components/ui/InlineAlert'
import { PageHeader } from '../components/ui/PageHeader'
import { SectionCard } from '../components/ui/SectionCard'
import { SplitPane } from '../components/ui/SplitPane'
import { TabNav } from '../components/ui/TabNav'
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
      <PageHeader
        icon={FileSearch}
        title="Bằng chứng & Giải trình quyết định"
        subtitle="Tra cứu đoạn trích gốc, chấm điểm câu trả lời & giám sát tỷ lệ chặn nhầm."
        actions={
          <TabNav
            items={[
              { key: 'trace', label: 'Tra cứu & Chấm điểm' },
              { key: 'blocks', label: 'Giám sát Chặn (Đúng / Nhầm)' },
            ]}
            value={activeTab}
            onChange={setActiveTab}
          />
        }
      />

      <div className="flex-1 overflow-y-auto p-4 sm:p-6">
        <div className="max-w-6xl mx-auto space-y-6">
          {activeTab === 'blocks' ? (
            <BlockMonitoringPanel
              onPromoteToEval={(q) => {
                setPromotedEvalQuestion(q)
                setActiveTab('trace')
              }}
            />
          ) : (
            <>
              <SplitPane
                storageKey="eais.evidence.split"
                defaultWidth={540}
                minWidth={360}
                maxWidth={780}
                className="gap-4 lg:gap-0 items-stretch"
                left={
                  <div className="lg:pr-3 h-full">
                  <SectionCard
                    icon={FileSearch}
                    title="Tìm đoạn bằng chứng gốc trong kho tài liệu"
                    description="Xem chính xác các đoạn tài liệu phù hợp nhất mà quyền hiện tại được phép đọc."
                    className="h-full"
                  >
                    <form
                      onSubmit={(e) => {
                        e.preventDefault()
                        if (queryText.trim() && !evidenceMutation.isPending) evidenceMutation.mutate()
                      }}
                      className="flex flex-wrap sm:flex-nowrap gap-2"
                    >
                      <div className="w-full sm:flex-1 min-w-0">
                        <TextInput
                          value={queryText}
                          onChange={(e) => setQueryText(e.target.value)}
                          placeholder="Ví dụ: SOP-101 hoàn tiền..."
                        />
                      </div>
                      <div className="w-16 shrink-0">
                        <TextInput
                          type="number"
                          min={1}
                          max={12}
                          value={topK}
                          onChange={(e) => setTopK(Math.min(12, Math.max(1, Number(e.target.value) || 6)))}
                          className="font-mono tabular-nums text-center"
                          title="Top K (1-12)"
                        />
                      </div>
                      <Button
                        type="submit"
                        variant="brand"
                        size="sm"
                        className="shrink-0"
                        loading={evidenceMutation.isPending}
                        disabled={evidenceMutation.isPending || !queryText.trim()}
                        icon={<FileSearch className="h-3.5 w-3.5" />}
                      >
                        Truy xuất
                      </Button>
                    </form>

                    {evidenceMutation.isError && (
                      <InlineAlert tone="danger">
                        {evidenceMutation.error instanceof ApiError
                          ? evidenceMutation.error.body.error
                          : String(evidenceMutation.error)}
                      </InlineAlert>
                    )}

                    {evidenceMutation.data && (
                      <div className="space-y-2.5">
                        <div className="text-xs font-medium uppercase tracking-wide text-ink-subtle">
                          Kết quả ({evidenceMutation.data.evidence?.length ?? 0})
                        </div>
                        <div className="space-y-2 max-h-96 overflow-y-auto pr-1">
                          {evidenceMutation.data.evidence?.map((ev) => (
                            <div
                              key={ev.id}
                              className="rounded-control border border-line bg-surface-muted/50 p-3 space-y-1.5"
                            >
                              <div className="flex items-center justify-between gap-2 text-xs">
                                <span className="font-mono font-medium text-ink truncate">{ev.id}</span>
                                <div className="flex items-center gap-1.5 shrink-0">
                                  <StatusBadge tone="neutral" mono>
                                    {ev.kind}
                                  </StatusBadge>
                                  <StatusBadge tone="info" mono>
                                    auth {ev.authority}
                                  </StatusBadge>
                                </div>
                              </div>
                              <p className="text-xs text-ink-muted whitespace-pre-wrap leading-relaxed">
                                {ev.text}
                              </p>
                              <div className="text-[11px] font-mono text-ink-subtle">
                                {ev.source.source_type} · {ev.source.name}
                              </div>
                            </div>
                          ))}
                        </div>
                      </div>
                    )}
                  </SectionCard>
                  </div>
                }
                right={
                  <div className="lg:pl-3 h-full">
                  <SectionCard
                    icon={Search}
                    title="Giải trình từng bước xử lý (Trace S0–S10)"
                    description="Xem dấu vết quyết định, thời gian từng chặng và bằng chứng kiểm toán."
                    className="h-full"
                  >
                    <form
                      onSubmit={(e) => {
                        e.preventDefault()
                        if (traceId.trim() && !traceMutation.isPending) traceMutation.mutate(traceId.trim())
                      }}
                      className="flex gap-2"
                    >
                      <TextInput
                        value={traceId}
                        onChange={(e) => setTraceId(e.target.value)}
                        placeholder="Nhập trace_id..."
                        className="flex-1 font-mono"
                      />
                      <Button
                        type="submit"
                        variant="brand"
                        size="sm"
                        loading={traceMutation.isPending}
                        disabled={traceMutation.isPending || !traceId.trim()}
                        icon={<Search className="h-3.5 w-3.5" />}
                      >
                        Xem Trace
                      </Button>
                    </form>

                    {traceMutation.isError && (
                      <InlineAlert tone="danger">
                        {traceMutation.error instanceof ApiError
                          ? traceMutation.error.body.error
                          : String(traceMutation.error)}
                      </InlineAlert>
                    )}

                    {traceMutation.data && (
                      <div className="space-y-4">
                        <div className="flex flex-wrap gap-2">
                          {traceMutation.data.record.total_ms !== undefined && (
                            <StatusBadge tone="neutral" mono>
                              Tổng thời gian: {traceMutation.data.record.total_ms} ms
                            </StatusBadge>
                          )}
                          <StatusBadge tone="info">
                            {traceMutation.data.record.steps?.length ?? 0} chặng kiểm soát
                          </StatusBadge>
                        </div>

                        {Array.isArray(traceMutation.data.record.steps) &&
                          traceMutation.data.record.steps.length > 0 && (
                            <ol className="space-y-2 max-h-96 overflow-y-auto pr-1">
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
                                    className={`rounded-control border p-3 text-xs space-y-1 ${
                                      failed
                                        ? 'border-danger/30 bg-danger-soft'
                                        : 'border-line bg-surface-muted/50'
                                    }`}
                                  >
                                    <div className="flex items-center justify-between gap-2">
                                      <span className="font-semibold text-ink">
                                        {code} · {title}
                                      </span>
                                      {step.status && (
                                        <StatusBadge tone={failed ? 'danger' : 'success'}>
                                          {failed ? 'Đã chặn' : 'Đạt'}
                                        </StatusBadge>
                                      )}
                                    </div>
                                    {step.reason && (
                                      <p className="text-ink-muted leading-relaxed">{step.reason}</p>
                                    )}
                                  </li>
                                )
                              })}
                            </ol>
                          )}

                        <details className="rounded-control border border-line bg-surface-muted p-3">
                          <summary className="text-xs font-medium text-ink-muted cursor-pointer">
                            Xem dữ liệu JSON kỹ thuật (dành cho IT)
                          </summary>
                          <pre className="mt-2 text-[11px] font-mono text-ink-muted overflow-auto max-h-72">
                            {JSON.stringify(traceMutation.data.record, null, 2)}
                          </pre>
                        </details>
                      </div>
                    )}
                  </SectionCard>
                  </div>
                }
              />

              <AnswerEvalLab
                promotedQuestion={promotedEvalQuestion}
                onConsumedPromoted={() => setPromotedEvalQuestion(null)}
              />
              <InspectorLabPanel />
            </>
          )}
        </div>
      </div>
    </div>
  )
}
