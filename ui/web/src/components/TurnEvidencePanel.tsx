import { useQuery } from '@tanstack/react-query'
import { AlertTriangle, CheckCircle2, ChevronDown, ChevronRight, Eye, Layers, Loader2, ShieldCheck } from 'lucide-react'
import { useState } from 'react'
import { getDocumentInspect } from '../api/client'
import type { ClientConfig } from '../api/http'
import { getTrace } from '../api/query'
import type { AskResponse } from '../api/types'
import { StatusBadge } from './StatusBadge'

function ChunkTextPreview({ cfg, chunkId }: { cfg: ClientConfig; chunkId: string }) {
  const cleanDocId = chunkId.startsWith('doc:')
    ? chunkId.slice(4)
    : chunkId.includes('#')
      ? chunkId.slice(0, chunkId.lastIndexOf('#'))
      : ''

  const inspectQuery = useQuery({
    queryKey: ['doc-inspect-fulltext', cfg.baseUrl, cfg.tenantHint, cleanDocId],
    queryFn: () => getDocumentInspect(cfg, cleanDocId),
    enabled: Boolean(cleanDocId),
    staleTime: 300_000,
  })

  if (!cleanDocId) {
    return <p className="text-[11px] text-ink-subtle italic">Nguồn hệ thống ({chunkId}).</p>
  }
  if (inspectQuery.isLoading) {
    return (
      <div className="flex items-center gap-1.5 text-[11px] text-ink-subtle py-1">
        <Loader2 className="w-3 h-3 animate-spin" />
        Đang tải văn bản sạch nguyên văn của tài liệu...
      </div>
    )
  }
  if (inspectQuery.isError) {
    return <p className="text-[11px] text-danger">Không tải được nội dung tài liệu.</p>
  }
  const body = inspectQuery.data?.body ?? ''
  if (!body) {
    return <p className="text-[11px] text-ink-subtle">Tài liệu rỗng hoặc đã bị xóa.</p>
  }
  const bytes = inspectQuery.data?.body_bytes ?? body.length
  const estTokens = Math.round(bytes / 4).toLocaleString('vi-VN')
  return (
    <div className="mt-1.5 rounded-control border border-line bg-surface p-2.5 space-y-1.5">
      <div className="flex flex-wrap items-center justify-between gap-2 text-[10px] text-ink-subtle">
        <span className="font-mono">
          Full-Text UTF-8 · {(bytes / 1024).toFixed(1)} KB (~{estTokens} tokens)
        </span>
      </div>
      <pre className="text-[11px] text-ink whitespace-pre-wrap break-words font-sans leading-relaxed max-h-[240px] overflow-y-auto">
        {body}
      </pre>
    </div>
  )
}

interface ParsedSpan {
  name: string
  ms: number
  startMs?: number
  endMs?: number
}

const SPAN_LABELS: Record<string, string> = {
  normalize: 'S0 Chuẩn hóa đầu vào',
  resolve: 'S1 Nhận diện thực thể',
  intent: 'S4 Phân loại ý định',
  route: 'S5 Định tuyến',
  retrieve: 'S6 Nạp Full-Text Corpus',
  generate: 'S8 Sinh câu trả lời (LLM)',
  validate: 'S9 Kiểm định số liệu & PII',
  generate_repair: 'S9 Tự sửa bản nháp (LLM)',
}

interface ParsedChunk {
  id: string
  title: string
  rank?: number
  score?: number
  detail?: string
  cited: boolean
}

function parseTraceEvidence(
  record: Record<string, unknown> | undefined,
  citedIds: Set<string>,
): {
  chunks: ParsedChunk[]
  spans: ParsedSpan[]
  totalMs: number
  actualModel: string
  payloadSummary: string
  s8Reason: string
  s9Reason: string
  usedFallback: boolean
} {
  const chunks: ParsedChunk[] = []
  const spans: ParsedSpan[] = []
  let totalMs = 0
  let actualModel = ''
  let payloadSummary = ''
  let s8Reason = ''
  let s9Reason = ''
  let usedFallback = false
  if (!record) return { chunks, spans, totalMs, actualModel, payloadSummary, s8Reason, s9Reason, usedFallback }

  totalMs = Number(record.total_ms ?? 0)
  if (Array.isArray(record.spans)) {
    for (const raw of record.spans as Array<Record<string, unknown>>) {
      const name = String(raw.name ?? '')
      if (!name) continue
      spans.push({
        name,
        ms: Number(raw.ms ?? 0),
        startMs: typeof raw.start_ms === 'number' ? raw.start_ms : undefined,
        endMs: typeof raw.end_ms === 'number' ? raw.end_ms : undefined,
      })
    }
  }

  const steps = Array.isArray(record.steps) ? (record.steps as Array<Record<string, unknown>>) : []
  const byId = new Map<string, ParsedChunk>()

  const upsert = (id: string, patch: Partial<ParsedChunk>) => {
    const clean = id.trim()
    if (!clean) return
    const existing = byId.get(clean)
    if (existing) {
      Object.assign(existing, patch, { cited: existing.cited || Boolean(patch.cited) || citedIds.has(clean) })
      return
    }
    const created: ParsedChunk = {
      id: clean,
      title: patch.title || 'Tài liệu',
      rank: patch.rank,
      score: patch.score,
      detail: patch.detail,
      cited: Boolean(patch.cited) || citedIds.has(clean),
    }
    byId.set(clean, created)
    chunks.push(created)
  }

  for (const st of steps) {
    const stage = String(st.stage ?? '').toUpperCase()
    const reason = String(st.reason ?? '').trim()
    const out = st.output

    if (stage === 'S6' && reason) {
      const rankRe = /([a-zA-Z0-9_-]+#\d+)\s*\(([^)]+)\):\s*hạng\s*(\d+),\s*điểm\s*([0-9.]+)/g
      let m: RegExpExecArray | null
      while ((m = rankRe.exec(reason)) !== null) {
        if (m[1] && m[2]) {
          upsert(m[1], { title: m[2].trim(), rank: Number(m[3]), score: Number(m[4]) })
        }
      }
      const expRe = /([a-zA-Z0-9_-]+#\d+):\s*(mở rộng[^;]+)/g
      while ((m = expRe.exec(reason)) !== null) {
        if (m[1] && m[2]) {
          upsert(m[1], { detail: m[2].trim() })
        }
      }
    }

    if (stage === 'S7' && Array.isArray(out)) {
      for (const rawId of out) {
        if (typeof rawId === 'string' && rawId.includes('#')) {
          upsert(rawId, { cited: true })
        }
      }
    }

    if (stage === 'S8') {
      s8Reason = reason
      const pm = reason.match(/PRE_LLM_PAYLOAD:\s*([^;]+)/)
      if (pm && pm[1]) payloadSummary = pm[1].trim()
      const mm = reason.match(/bản nháp do model\s+([^\s]+)\s+diễn đạt/)
      if (mm && mm[1]) actualModel = mm[1].trim()
      if (reason.includes('extractive (dự phòng') || reason.includes('CLAIM_UNBOUND')) {
        usedFallback = true
      }
    }

    if (stage === 'S9') {
      s9Reason = reason
      if (Array.isArray(out) && out.some((x) => String(x).includes('fallback'))) {
        usedFallback = true
      }
    }
  }

  chunks.sort((a, b) => (a.rank ?? 999) - (b.rank ?? 999))
  return { chunks, spans, totalMs, actualModel, payloadSummary, s8Reason, s9Reason, usedFallback }
}

export function TurnEvidencePanel({
  cfg,
  response,
}: {
  cfg: ClientConfig
  response: AskResponse
}) {
  const [open, setOpen] = useState(false)
  const [expandedChunkId, setExpandedChunkId] = useState<string | null>(null)
  const citedIds = new Set((response.citations ?? []).map((c) => c.evidence_id))
  const looksLikeFallback = response.answer.startsWith('Theo tài liệu (')

  const traceQuery = useQuery({
    queryKey: ['turn-trace-evidence', cfg.baseUrl, cfg.tenantHint, response.trace_id],
    queryFn: () => getTrace(cfg, response.trace_id),
    enabled: open && Boolean(response.trace_id),
    staleTime: 300_000,
  })

  const parsed = parseTraceEvidence(traceQuery.data?.record, citedIds)
  const isFallback = parsed.usedFallback || looksLikeFallback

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
          Xem nguồn tài liệu nạp LLM &amp; Kiểm chứng nhanh ($0 phí LLM)
          {response.citations && response.citations.length > 0 ? ` · ${response.citations.length} trích dẫn` : ''}
        </span>
      </button>

      {open && (
        <div className="rounded-control border border-line bg-surface p-3 space-y-3 text-xs">
          {traceQuery.isLoading ? (
            <div className="flex items-center gap-2 text-ink-subtle py-2">
              <Loader2 className="w-3.5 h-3.5 animate-spin" />
              Đang đọc dấu vết xử lý &amp; danh sách tài liệu trong Prompt Cache...
            </div>
          ) : traceQuery.isError ? (
            <p className="text-danger text-[11px]">Không tải được chi tiết trace cho lượt hỏi này.</p>
          ) : (
            <>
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
                  <StatusBadge tone="info">{parsed.chunks.length} nguồn nạp LLM</StatusBadge>
                </div>
                {parsed.payloadSummary && (
                  <p className="font-mono text-[10px] text-ink-subtle">{parsed.payloadSummary}</p>
                )}
                <p className="text-ink-muted leading-relaxed">
                  {parsed.chunks.length === 0 ? (
                    <>Chưa có tài liệu nào được nạp vào Prompt Cache cho lượt hỏi này.</>
                  ) : isFallback ? (
                    <>
                      <strong>Fallback Extractive:</strong> Tài liệu có dữ liệu nhưng bản nháp LLM bị chặn hoặc rơi dự phòng ({parsed.s9Reason || 'kiểm định S8/S9'}).
                    </>
                  ) : (
                    <>
                      <ShieldCheck className="w-3 h-3 inline mr-1 text-ok" />
                      {parsed.s9Reason || `LLM đã tổng hợp trực tiếp từ ${parsed.chunks.length} tài liệu nguyên văn trong Prompt Cache và vượt qua cổng đối chiếu số liệu S9.`}
                    </>
                  )}
                </p>
              </div>

              {parsed.spans.length > 0 && (
                <div className="space-y-1.5">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <p className="text-[11px] font-semibold uppercase tracking-wide text-ink-subtle">
                      Timeline từng bước (Start → End · Tổng {parsed.totalMs}ms)
                    </p>
                    {parsed.actualModel && (
                      <span className="font-mono text-[10px] text-ink-muted bg-surface-muted px-1.5 py-0.5 rounded border border-line">
                        model: {parsed.actualModel}
                      </span>
                    )}
                  </div>
                  <div className="rounded-control border border-line bg-surface-muted/40 p-2 space-y-1.5">
                    {parsed.spans.map((sp, i) => {
                      const pct = parsed.totalMs > 0 ? Math.min(100, Math.round((sp.ms / parsed.totalMs) * 100)) : 0
                      const isHeavy = sp.name === 'retrieve' || sp.name === 'generate' || sp.name === 'generate_repair'
                      return (
                        <div key={`${sp.name}-${i}`} className="space-y-0.5 text-[11px]">
                          <div className="flex items-center justify-between gap-2">
                            <span className="text-ink truncate">{SPAN_LABELS[sp.name] ?? sp.name}</span>
                            <span className="font-mono text-[10px] text-ink-subtle shrink-0">
                              {typeof sp.startMs === 'number' && typeof sp.endMs === 'number'
                                ? `${sp.startMs}→${sp.endMs}ms · `
                                : ''}
                              <strong className="text-ink">{sp.ms}ms</strong> ({pct}%)
                            </span>
                          </div>
                          <div className="h-1.5 w-full rounded-full bg-surface overflow-hidden border border-line/50">
                            <div
                              className={`h-full rounded-full ${isHeavy ? 'bg-accent' : 'bg-ok'}`}
                              style={{ width: `${Math.max(pct, sp.ms > 0 ? 2 : 0)}%` }}
                            />
                          </div>
                        </div>
                      )
                    })}
                  </div>
                </div>
              )}

              {parsed.chunks.length > 0 && (
                <div className="space-y-1.5">
                  <p className="text-[11px] font-semibold uppercase tracking-wide text-ink-subtle">
                    Nguồn tài liệu đã đưa qua LLM ({parsed.chunks.length})
                  </p>
                  <div className="divide-y divide-line rounded-control border border-line bg-surface-muted/40">
                    {parsed.chunks.map((ch, idx) => {
                      const isExpanded = expandedChunkId === ch.id
                      return (
                        <div key={`${ch.id}-${idx}`} className="px-2.5 py-2 space-y-1 text-[11px]">
                          <div className="flex flex-wrap items-center justify-between gap-2">
                            <div className="flex items-center gap-1.5 min-w-0">
                              <span className="font-mono font-semibold text-ink">#{ch.rank ?? idx + 1}</span>
                              <span className="font-medium text-ink truncate">{ch.title}</span>
                              {ch.cited && <StatusBadge tone="success">Được trích dẫn</StatusBadge>}
                            </div>
                            <div className="flex items-center gap-2 shrink-0">
                              {typeof ch.score === 'number' && (
                                <span className="font-mono text-ink-subtle">rerank: {ch.score.toFixed(3)}</span>
                              )}
                              <button
                                type="button"
                                onClick={() => setExpandedChunkId(isExpanded ? null : ch.id)}
                                className="inline-flex items-center gap-1 rounded border border-line bg-surface px-2 py-0.5 text-[10px] font-medium text-accent hover:bg-accent-soft transition-colors cursor-pointer"
                              >
                                <Eye className="w-3 h-3" />
                                {isExpanded ? 'Ẩn nội dung' : 'Xem data chunk'}
                              </button>
                            </div>
                          </div>
                          {ch.detail && <p className="text-[10px] text-ink-subtle pl-5">{ch.detail}</p>}
                          {isExpanded && <ChunkTextPreview cfg={cfg} chunkId={ch.id} />}
                        </div>
                      )
                    })}
                  </div>
                </div>
              )}
            </>
          )}
        </div>
      )}
    </div>
  )
}
