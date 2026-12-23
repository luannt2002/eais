import { useQuery } from '@tanstack/react-query'
import { AlertTriangle, CheckCircle2, ChevronDown, ChevronRight, Layers, Loader2, ShieldCheck } from 'lucide-react'
import { useState } from 'react'
import type { ClientConfig } from '../api/http'
import { getTrace } from '../api/query'
import type { AskResponse } from '../api/types'
import { StatusBadge } from './StatusBadge'

interface ParsedChunk {
  id: string
  title: string
  text: string
  score?: number
  cited: boolean
}

function extractNumbers(s: string): string[] {
  const matches = s.match(/\d[\d.,]*\d|\d+/g) ?? []
  const uniq = new Set<string>()
  for (const m of matches) {
    const clean = m.replace(/[.,]/g, '')
    if (clean.length >= 2) uniq.add(clean)
  }
  return Array.from(uniq)
}

function parseTraceEvidence(
  record: Record<string, unknown> | undefined,
  citedIds: Set<string>,
): { chunks: ParsedChunk[]; s9Verdict: string; s9Detail: string; usedFallback: boolean } {
  const chunks: ParsedChunk[] = []
  let s9Verdict = ''
  let s9Detail = ''
  let usedFallback = false
  if (!record) return { chunks, s9Verdict, s9Detail, usedFallback }

  const steps = Array.isArray(record.steps) ? (record.steps as Array<Record<string, unknown>>) : []
  const seen = new Set<string>()

  const pushChunk = (raw: Record<string, unknown>) => {
    const id = String(raw.id ?? raw.evidence_id ?? '').trim()
    const text = String(raw.text ?? raw.snippet ?? raw.content ?? '').trim()
    if (!text && !id) return
    const key = id || text.slice(0, 48)
    if (seen.has(key)) return
    seen.add(key)
    const src = (raw.source && typeof raw.source === 'object' ? (raw.source as Record<string, unknown>) : {})
    const title = String(src.name ?? raw.title ?? raw.doc_title ?? 'Tài liệu').trim()
    const scoreVal = typeof raw.confidence === 'number' ? raw.confidence : typeof raw.score === 'number' ? raw.score : undefined
    chunks.push({
      id: id || `chunk-${chunks.length + 1}`,
      title,
      text,
      score: scoreVal,
      cited: citedIds.has(id),
    })
  }

  const decision = record.decision && typeof record.decision === 'object' ? (record.decision as Record<string, unknown>) : {}
  if (Array.isArray(decision.evidence)) {
    for (const item of decision.evidence) {
      if (item && typeof item === 'object') pushChunk(item as Record<string, unknown>)
    }
  }

  for (const st of steps) {
    const name = String(st.stage ?? st.name ?? '').toLowerCase()
    const out = st.output && typeof st.output === 'object' ? (st.output as Record<string, unknown>) : {}
    if (name.includes('s6') || name.includes('s7') || name.includes('retrieve') || name.includes('rerank') || name.includes('evidence')) {
      for (const field of ['evidence', 'items', 'chunks', 'kept', 'selected']) {
        const list = out[field]
        if (Array.isArray(list)) {
          for (const item of list) {
            if (item && typeof item === 'object') pushChunk(item as Record<string, unknown>)
          }
        }
      }
    }
    if (name.includes('s9') || name.includes('verify')) {
      s9Verdict = String(out.status ?? st.status ?? out.verdict ?? '').trim()
      s9Detail = String(out.reason ?? out.detail ?? out.note ?? '').trim()
      if (Boolean(out.fallback) || String(out.mode ?? '').includes('fallback')) {
        usedFallback = true
      }
    }
  }

  return { chunks, s9Verdict, s9Detail, usedFallback }
}

export function TurnEvidencePanel({
  cfg,
  response,
}: {
  cfg: ClientConfig
  response: AskResponse
}) {
  const [open, setOpen] = useState(false)
  const citedIds = new Set((response.citations ?? []).map((c) => c.evidence_id))
  const looksLikeS9Fallback = response.answer.startsWith('Theo tài liệu (')

  const traceQuery = useQuery({
    queryKey: ['turn-trace-evidence', cfg.baseUrl, cfg.tenantHint, response.trace_id],
    queryFn: () => getTrace(cfg, response.trace_id),
    enabled: open && Boolean(response.trace_id),
    staleTime: 300_000,
  })

  const parsed = parseTraceEvidence(traceQuery.data?.record, citedIds)
  const isFallback = parsed.usedFallback || looksLikeS9Fallback

  const answerNums = extractNumbers(response.answer)
  const allChunkTextClean = parsed.chunks.map((c) => c.text.replace(/[.,]/g, '')).join(' ')
  const matchedNums = answerNums.filter((n) => allChunkTextClean.includes(n))

  return (
    <div className="pt-1.5 border-t border-line/60 space-y-2">
      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        className="inline-flex items-center gap-1.5 text-[11px] font-medium text-ink-muted hover:text-accent transition-colors cursor-pointer"
      >
        {open ? <ChevronDown className="w-3.5 h-3.5" /> : <ChevronRight className="w-3.5 h-3.5" />}
        <Layers className="w-3.5 h-3.5 text-accent" />
        <span>
          Xem chunks đưa vào LLM &amp; Kiểm chứng nhanh ($0 phí LLM)
          {response.citations && response.citations.length > 0 ? ` · ${response.citations.length} trích dẫn` : ''}
        </span>
      </button>

      {open && (
        <div className="rounded-control border border-line bg-surface p-3 space-y-3 text-xs">
          {traceQuery.isLoading ? (
            <div className="flex items-center gap-2 text-ink-subtle py-2">
              <Loader2 className="w-3.5 h-3.5 animate-spin" />
              Đang đọc dấu vết truy xuất &amp; danh sách chunks sau Rerank...
            </div>
          ) : traceQuery.isError ? (
            <p className="text-danger text-[11px]">Không tải được chi tiết trace cho lượt hỏi này.</p>
          ) : (
            <>
              {/* Deterministic Diagnosis Banner ($0 cost) */}
              <div
                className={`rounded-control border px-3 py-2 space-y-1 text-[11px] ${
                  parsed.chunks.length === 0
                    ? 'border-warn/40 bg-warn-soft/50'
                    : isFallback
                      ? 'border-warn/40 bg-warn-soft/40'
                      : 'border-ok/30 bg-ok/5'
                }`}
              >
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <span className="inline-flex items-center gap-1.5 font-semibold text-ink">
                    {parsed.chunks.length === 0 || isFallback ? (
                      <AlertTriangle className="w-3.5 h-3.5 text-warn" />
                    ) : (
                      <CheckCircle2 className="w-3.5 h-3.5 text-ok" />
                    )}
                    Chẩn đoán nhanh (Code đối chiếu · $0)
                  </span>
                  <div className="flex items-center gap-1.5">
                    <StatusBadge tone="info">{parsed.chunks.length} chunks nạp LLM</StatusBadge>
                    {answerNums.length > 0 && parsed.chunks.length > 0 && (
                      <StatusBadge tone={matchedNums.length === answerNums.length ? 'success' : 'warning'}>
                        Số liệu khớp: {matchedNums.length}/{answerNums.length}
                      </StatusBadge>
                    )}
                  </div>
                </div>
                <p className="text-ink-muted leading-relaxed">
                  {parsed.chunks.length === 0 ? (
                    <>Không có chunk nào vượt qua ngưỡng truy xuất/Rerank. Kiểm tra lại cách cắt chunk ở Bước 2 hoặc bổ sung tài liệu.</>
                  ) : isFallback ? (
                    <>
                      <strong>S9 Fallback:</strong> Chunks có dữ liệu, nhưng bản nháp LLM bị cổng S9 chặn {parsed.s9Detail ? `(${parsed.s9Detail})` : '(lệch số hoặc sai định dạng)'} nên hệ thống trích nguyên văn chunk để bảo toàn độ chính xác.
                    </>
                  ) : (
                    <>
                      <ShieldCheck className="w-3 h-3 inline mr-1 text-ok" />
                      LLM đã tổng hợp trực tiếp từ {parsed.chunks.length} chunk sau Rerank và vượt qua cổng đối chiếu số liệu S9.
                    </>
                  )}
                </p>
              </div>

              {/* Post-Rerank Chunks List */}
              {parsed.chunks.length > 0 ? (
                <div className="space-y-1.5">
                  <p className="text-[11px] font-semibold uppercase tracking-wide text-ink-subtle">
                    Top Chunks sau Rerank đã đưa qua LLM ({parsed.chunks.length})
                  </p>
                  <div className="space-y-1.5 max-h-64 overflow-y-auto pr-1">
                    {parsed.chunks.map((ch, idx) => (
                      <details
                        key={`${ch.id}-${idx}`}
                        open={idx === 0}
                        className="rounded-control border border-line bg-surface-muted/40 px-2.5 py-2"
                      >
                        <summary className="cursor-pointer flex flex-wrap items-center justify-between gap-2 text-[11px]">
                          <div className="flex items-center gap-1.5 min-w-0">
                            <span className="font-mono font-semibold text-ink">#{idx + 1}</span>
                            <span className="font-medium text-ink truncate">{ch.title}</span>
                            {ch.cited && <StatusBadge tone="success">Được trích dẫn</StatusBadge>}
                          </div>
                          {typeof ch.score === 'number' && ch.score > 0 && (
                            <span className="font-mono text-ink-subtle">score: {ch.score.toFixed(2)}</span>
                          )}
                        </summary>
                        <pre className="mt-2 rounded border border-line bg-surface p-2 text-[11px] font-mono text-ink whitespace-pre-wrap overflow-x-auto max-h-44">
                          {ch.text}
                        </pre>
                      </details>
                    ))}
                  </div>
                </div>
              ) : (
                response.citations &&
                response.citations.length > 0 && (
                  <div className="text-[11px] text-ink-muted">
                    Nguồn trích dẫn: {response.citations.map((c) => c.source?.name || 'Tài liệu').join(', ')}
                  </div>
                )
              )}
            </>
          )}
        </div>
      )}
    </div>
  )
}
