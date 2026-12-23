import { useMutation, useQuery } from '@tanstack/react-query'
import {
  AlertTriangle,
  Check,
  CheckCircle2,
  Copy,
  Database,
  FileSearch,
  Layers,
  Loader2,
  Search,
  ShieldCheck,
  X,
} from 'lucide-react'
import { useEffect, useState } from 'react'
import { ApiError, getDocumentInspect, postInspectEvidence } from '../api/client'
import { useSessionStore } from '../store/session'
import { StatusBadge } from './StatusBadge'

type InspectTab = 'overview' | 'chunks' | 'vector'

async function copyToClipboard(text: string): Promise<boolean> {
  if (navigator.clipboard && window.isSecureContext) {
    try {
      await navigator.clipboard.writeText(text)
      return true
    } catch {
      // fall through to textarea fallback
    }
  }
  const ta = document.createElement('textarea')
  ta.value = text
  ta.setAttribute('readonly', '')
  ta.style.position = 'fixed'
  ta.style.top = '-9999px'
  ta.style.left = '-9999px'
  document.body.appendChild(ta)
  ta.focus()
  ta.select()
  let ok = false
  try {
    ok = document.execCommand('copy')
  } finally {
    document.body.removeChild(ta)
  }
  return ok
}

function verdictTone(v: string) {
  if (v === 'PASS' || v === 'GREEN') return 'success' as const
  if (v === 'WARN' || v === 'YELLOW') return 'warning' as const
  return 'danger' as const
}

function classifyDefectOrigin(code: string): {
  origin: 'data_input' | 'chunker'
  label: string
  hint: string
} {
  const c = code.toUpperCase()
  if (
    c.includes('DUPLICATE') ||
    c.includes('FLOOD') ||
    c.includes('LOW_QUALITY') ||
    c.includes('EMPTY') ||
    c.includes('COVERAGE') ||
    c.includes('NOISE') ||
    c.includes('GARBAGE') ||
    c.includes('SCAN')
  ) {
    return {
      origin: 'data_input',
      label: 'Lỗi Data Input',
      hint: 'Dữ liệu nguồn có ô lặp, dòng trùng hoặc nội dung trống/rác — nên làm sạch file gốc trước khi nạp lại.',
    }
  }
  return {
    origin: 'chunker',
    label: 'Lỗi Cắt Chunk',
    hint: 'Đoạn bị cắt quá vụn, tách rời tiêu đề hoặc vỡ cấu trúc bảng — cần gộp đoạn hoặc giữ nguyên khối bảng ở tầng chunker.',
  }
}

export function DocumentInspectDrawer({
  docId,
  initialTab = 'overview',
  onClose,
}: {
  docId: string | null
  initialTab?: InspectTab
  onClose: () => void
}) {
  const { baseUrl, token, tenantHint } = useSessionStore()
  const cfg = { baseUrl, token, tenantHint }
  const [tab, setTab] = useState<InspectTab>(initialTab)
  const [onlyDefects, setOnlyDefects] = useState(false)
  const [chunkSearch, setChunkSearch] = useState('')
  const [copiedDefects, setCopiedDefects] = useState(false)
  const [probeQuery, setProbeQuery] = useState('')
  const [probeResult, setProbeResult] = useState<Record<string, unknown> | null>(null)

  useEffect(() => {
    if (!docId) return
    setTab(initialTab)
    setChunkSearch('')
    setProbeResult(null)
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose()
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [docId, initialTab, onClose])

  const inspectQuery = useQuery({
    queryKey: ['doc-inspect', baseUrl, tenantHint, docId],
    queryFn: () => getDocumentInspect(cfg, docId!),
    enabled: Boolean(docId && token.trim()),
  })

  const probeMut = useMutation({
    mutationFn: () => postInspectEvidence(cfg, { text: probeQuery.trim(), k: 5 }),
    onSuccess: (d) => setProbeResult(d),
  })

  if (!docId) return null

  const data = inspectQuery.data
  const ins = data?.inspect
  const sc = ins?.scorecard
  const au = ins?.audit
  const defectChunkIds = new Set((au?.defects ?? []).map((d) => d.chunk_id).filter(Boolean))
  const defectsByChunk = new Map<string, Array<{ code: string; severity: string; detail: string }>>()
  for (const d of au?.defects ?? []) {
    if (!d.chunk_id) continue
    const arr = defectsByChunk.get(d.chunk_id) ?? []
    arr.push(d)
    defectsByChunk.set(d.chunk_id, arr)
  }
  const chunks = ins?.chunks ?? []
  const totalChunks = sc?.total_chunks ?? chunks.length
  const badChunkCount = defectChunkIds.size
  const goodChunkCount = Math.max(0, totalChunks - badChunkCount)
  const goodChunkPct = totalChunks > 0 ? Math.round((goodChunkCount / totalChunks) * 100) : 100
  const dataInputDefectCount = (au?.defects ?? []).filter((d) => classifyDefectOrigin(d.code).origin === 'data_input').length
  const chunkerDefectCount = (au?.defects ?? []).length - dataInputDefectCount

  const handleCopyDefects = () => {
    if (!au || au.defects.length === 0) return
    const header = [
      `Tài liệu: ${data?.title || 'Tài liệu'}`,
      `Chứng chỉ: ${au.verdict} (${au.scores.overall}/100) · Tổng: ${totalChunks} chunks · Đạt chuẩn: ${goodChunkCount}/${totalChunks} (${goodChunkPct}%)`,
      `Phân loại: Lỗi Data Input = ${dataInputDefectCount} | Lỗi Cắt Chunk = ${chunkerDefectCount}`,
      '--- Danh sách lỗi chi tiết ---',
    ]
    const lines = au.defects.map((d, i) => {
      const cls = classifyDefectOrigin(d.code)
      const loc = d.chunk_id ? ` (${d.chunk_id})` : ''
      return `${i + 1}. [${cls.label}] ${d.code}${loc}: ${d.detail}`
    })
    void copyToClipboard([...header, ...lines].join('\n')).then((ok) => {
      if (ok) {
        setCopiedDefects(true)
        window.setTimeout(() => setCopiedDefects(false), 1800)
      }
    })
  }
  const qChunk = chunkSearch.trim().toLowerCase()
  const filteredChunks = chunks.filter((c) => {
    if (onlyDefects && !defectChunkIds.has(c.id)) return false
    if (!qChunk) return true
    return (
      c.id.toLowerCase().includes(qChunk) ||
      (c.section || '').toLowerCase().includes(qChunk) ||
      (c.canonical_text || c.preview || '').toLowerCase().includes(qChunk)
    )
  })
  const hist = sc?.length_histogram ?? []
  const maxHist = Math.max(1, ...hist.map((h) => h.count))

  return (
    <div
      role="dialog"
      aria-modal="true"
      aria-label={`Kiểm định chuyên sâu tài liệu ${docId}`}
      className="fixed inset-0 z-50 flex justify-end bg-ink/40 backdrop-blur-[1px]"
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose()
      }}
    >
      <div className="w-full max-w-3xl bg-surface h-full shadow-2xl border-l border-line flex flex-col">
        <div className="px-5 py-4 border-b border-line flex items-center justify-between gap-3">
          <div className="min-w-0">
            <div className="flex items-center gap-2">
              <FileSearch className="h-4 w-4 text-accent shrink-0" />
              <h3 className="text-sm font-semibold text-ink truncate">
                {data?.title || 'Kiểm định chuyên sâu tài liệu'}
              </h3>
            </div>
            <p className="text-[11px] text-ink-subtle mt-0.5">
              Audit trọn luồng Parse → Cleanup → Chunking → Self-Recall@3 → Vector DB &amp; Rerank
            </p>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="rounded-md border border-line p-1.5 text-ink-subtle hover:text-ink hover:bg-surface-muted cursor-pointer"
            title="Đóng (Esc)"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="px-5 pt-3 border-b border-line flex flex-wrap gap-1 bg-surface-muted/60">
          {(
            [
              ['overview', 'Chứng chỉ 4 chặng & Lỗi', ShieldCheck],
              ['chunks', `Chi tiết Chunks (${chunks.length})`, Layers],
              ['vector', 'Vector DB & Dò thử Rerank', Database],
            ] as const
          ).map(([key, label, Icon]) => (
            <button
              key={key}
              type="button"
              onClick={() => setTab(key)}
              className={`inline-flex items-center gap-1.5 px-3 py-2 text-xs font-medium border-b-2 transition-colors cursor-pointer ${
                tab === key
                  ? 'border-ink text-ink bg-surface rounded-t-md'
                  : 'border-transparent text-ink-subtle hover:text-ink'
              }`}
            >
              <Icon className="h-3.5 w-3.5" />
              {label}
            </button>
          ))}
        </div>

        <div className="flex-1 overflow-y-auto p-5 space-y-4">
          {inspectQuery.isLoading ? (
            <div className="py-12 flex items-center justify-center gap-2 text-xs text-ink-subtle">
              <Loader2 className="h-4 w-4 animate-spin" />
              Đang chạy kiểm định 4 chặng &amp; đọc trạng thái Vector DB...
            </div>
          ) : inspectQuery.isError ? (
            <div className="rounded-md border border-danger/30 bg-danger-soft p-3 text-xs text-danger">
              {inspectQuery.error instanceof ApiError
                ? inspectQuery.error.message
                : 'Không tải được báo cáo kiểm định tài liệu.'}
            </div>
          ) : data && ins && sc && au ? (
            <>
              {tab === 'overview' && (
                <div className="space-y-4">
                  <div className="rounded-lg border border-line bg-surface-muted p-4 flex flex-wrap items-center justify-between gap-3">
                    <div className="space-y-1">
                      <div className="flex items-center gap-2 flex-wrap">
                        <StatusBadge tone={verdictTone(au.verdict)}>
                          Chứng chỉ: {au.verdict}
                        </StatusBadge>
                        <StatusBadge tone={verdictTone(sc.parse_status)}>
                          Parse: {sc.parse_status}
                        </StatusBadge>
                        <StatusBadge tone={verdictTone(sc.chunk_status)}>
                          Chunk: {sc.chunk_status}
                        </StatusBadge>
                      </div>
                      <div className="text-[11px] font-mono text-ink-subtle">
                        hash: {au.certificate_hash.slice(0, 16)} · {data.body_runes.toLocaleString('vi-VN')} ký tự · {data.elapsed_ms} ms
                      </div>
                    </div>
                    <div className="text-right">
                      <div className="text-[11px] text-ink-subtle">Điểm tổng hợp</div>
                      <div className="text-2xl font-bold font-mono tabular-nums text-ink">
                        {au.scores.overall}/100
                      </div>
                    </div>
                  </div>

                  <div className="grid grid-cols-2 sm:grid-cols-4 gap-3">
                    {[
                      ['1. Parse (25%)', `${au.scores.parse}/100`, `Coverage ${(sc.coverage * 100).toFixed(1)}%`],
                      ['2. Chunking (35%)', `${au.scores.chunking}/100`, `${sc.total_chunks} chunks · ${sc.tiny_chunks} tiny`],
                      ['3. Embed Prep (20%)', `${au.scores.embed_prep}/100`, `${sc.flood_cells_cleaned} flood cleaned`],
                      ['4. Self-Recall@3 (20%)', `${au.scores.self_retrieval}/100`, `${(au.self_recall_at_3 * 100).toFixed(0)}% (${au.probe_count} probes)`],
                    ].map(([title, score, sub]) => (
                      <div key={title} className="rounded-md border border-line bg-surface p-3">
                        <div className="text-[11px] text-ink-subtle">{title}</div>
                        <div className="text-lg font-semibold font-mono tabular-nums text-ink mt-0.5">
                          {score}
                        </div>
                        <div className="text-[11px] text-ink-subtle mt-0.5">{sub}</div>
                      </div>
                    ))}
                  </div>

                  {(ins.dry_run.Warnings?.length ?? 0) > 0 && (
                    <div className="rounded-md border border-warn/30 bg-warn-soft p-3 space-y-1">
                      <div className="text-xs font-semibold text-warn flex items-center gap-1.5">
                        <AlertTriangle className="h-3.5 w-3.5" />
                        Cảnh báo làm sạch đầu vào (Dry-Run Cleanup)
                      </div>
                      <ul className="list-disc pl-4 text-xs text-warn space-y-0.5">
                        {ins.dry_run.Warnings!.map((w, i) => (
                          <li key={i}>{w}</li>
                        ))}
                      </ul>
                    </div>
                  )}

                  <div className="rounded-lg border border-line bg-surface overflow-hidden">
                    <div className="px-4 py-2.5 border-b border-line bg-surface-muted text-xs font-semibold text-ink">
                      Danh sách Lỗi / Cảnh báo phát hiện trên Chunk ({au.defects.length})
                    </div>
                    {au.defects.length === 0 ? (
                      <div className="p-4 text-xs text-ok flex items-center gap-2">
                        <CheckCircle2 className="h-4 w-4" />
                        Không phát hiện lỗi cắt lệch, vỡ bảng, đoạn mồ côi hay trùng lặp nào.
                      </div>
                    ) : (
                      <div className="divide-y divide-line">
                        {au.defects.map((d, idx) => (
                          <div key={idx} className="p-3 text-xs space-y-1">
                            <div className="flex items-center gap-2 flex-wrap">
                              <StatusBadge tone={d.severity === 'CRITICAL' ? 'danger' : 'warning'}>
                                {d.severity}
                              </StatusBadge>
                              <span className="font-mono font-semibold text-ink">{d.code}</span>
                              {d.chunk_id && (
                                <span className="font-mono text-[11px] text-accent bg-accent-soft border border-accent/30 rounded px-1.5 py-0.5">
                                  {d.chunk_id}
                                </span>
                              )}
                            </div>
                            <p className="text-ink-muted">{d.detail}</p>
                          </div>
                        ))}
                      </div>
                    )}
                  </div>
                </div>
              )}

              {tab === 'chunks' && (
                <div className="space-y-4">
                  {/* Deterministic High-Trust Chunk Summary & Verdict ($0 LLM Cost) */}
                  <div className="rounded-lg border border-line bg-surface p-4 space-y-3">
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <div className="flex items-center gap-2">
                        <ShieldCheck className="h-4 w-4 text-accent shrink-0" />
                        <span className="text-xs font-semibold text-ink">
                          Thống kê &amp; Đánh giá High-Trust (Kiểm định bằng code · $0 phí LLM)
                        </span>
                      </div>
                      <StatusBadge tone={verdictTone(au.verdict)}>
                        {au.verdict} · {au.scores.overall}/100
                      </StatusBadge>
                    </div>
                    <div className="grid grid-cols-2 sm:grid-cols-4 gap-2.5 text-xs">
                      <div className="rounded-control border border-line bg-surface-muted/50 px-3 py-2">
                        <div className="text-[11px] text-ink-subtle">Tổng số chunks</div>
                        <div className="text-base font-bold font-mono tabular-nums text-ink mt-0.5">{totalChunks}</div>
                        <div className="text-[11px] text-ink-subtle">{sc.table_chunks} dạng bảng</div>
                      </div>
                      <div className="rounded-control border border-line bg-surface-muted/50 px-3 py-2">
                        <div className="text-[11px] text-ink-subtle">Chunk đạt chuẩn</div>
                        <div className="text-base font-bold font-mono tabular-nums text-ok mt-0.5">
                          {goodChunkCount}/{totalChunks} ({goodChunkPct}%)
                        </div>
                        <div className="text-[11px] text-ink-subtle">Coverage {(sc.coverage * 100).toFixed(0)}%</div>
                      </div>
                      <div className="rounded-control border border-line bg-surface-muted/50 px-3 py-2">
                        <div className="text-[11px] text-ink-subtle">Chunk có vấn đề</div>
                        <div className={`text-base font-bold font-mono tabular-nums mt-0.5 ${badChunkCount > 0 ? 'text-warn' : 'text-ink'}`}>
                          {badChunkCount}
                        </div>
                        <div className="text-[11px] text-ink-subtle">
                          {sc.tiny_chunks} ngắn · {sc.low_quality_chunks} chất lượng thấp
                        </div>
                      </div>
                      <div className="rounded-control border border-line bg-surface-muted/50 px-3 py-2">
                        <div className="text-[11px] text-ink-subtle">Self-Recall@3</div>
                        <div className="text-base font-bold font-mono tabular-nums text-ink mt-0.5">
                          {(au.self_recall_at_3 * 100).toFixed(0)}%
                        </div>
                        <div className="text-[11px] text-ink-subtle">
                          {au.probe_count} câu dò tự động
                        </div>
                      </div>
                    </div>
                    <div
                      className={`rounded-control border px-3 py-2 text-xs ${
                        au.defects.length === 0
                          ? 'border-ok/30 bg-ok/5 text-ink'
                          : 'border-warn/30 bg-warn-soft/50 text-ink'
                      }`}
                    >
                      {au.defects.length === 0 ? (
                        <div className="flex items-start gap-2">
                          <CheckCircle2 className="h-4 w-4 text-ok shrink-0 mt-0.5" />
                          <span>
                            <strong>Nhận xét:</strong> Toàn bộ {totalChunks} chunks đều đạt chuẩn High-Trust (độ dài trung vị P50 = {sc.p50_runes} ký tự, không có đoạn mồ côi, vỡ bảng hay lặp rác). Sẵn sàng phục vụ RAG sản xuất.
                          </span>
                        </div>
                      ) : (
                        <div className="space-y-1.5">
                          <div className="flex flex-wrap items-center justify-between gap-2">
                            <span className="flex items-center gap-1.5 font-medium text-warn">
                              <AlertTriangle className="h-3.5 w-3.5 shrink-0" />
                              Phát hiện {au.defects.length} vấn đề trên {badChunkCount} chunk:
                            </span>
                            <div className="flex flex-wrap items-center gap-1.5">
                              <StatusBadge tone={dataInputDefectCount > 0 ? 'danger' : 'neutral'}>
                                Lỗi Data Input: {dataInputDefectCount}
                              </StatusBadge>
                              <StatusBadge tone={chunkerDefectCount > 0 ? 'warning' : 'neutral'}>
                                Lỗi Cắt Chunk: {chunkerDefectCount}
                              </StatusBadge>
                              <button
                                type="button"
                                onClick={handleCopyDefects}
                                className="inline-flex items-center gap-1 rounded-control border border-line-strong bg-surface px-2 py-0.5 text-[11px] font-medium text-ink hover:bg-surface-muted transition-colors cursor-pointer"
                                title="Copy toàn bộ danh sách lỗi để phân tích hoặc gửi báo cáo"
                              >
                                {copiedDefects ? (
                                  <>
                                    <Check className="h-3 w-3 text-ok" />
                                    Đã copy
                                  </>
                                ) : (
                                  <>
                                    <Copy className="h-3 w-3 text-ink-muted" />
                                    Copy danh sách lỗi
                                  </>
                                )}
                              </button>
                            </div>
                          </div>
                          <ul className="list-disc pl-5 text-[11px] text-ink-muted space-y-0.5">
                            {au.defects.slice(0, 3).map((d, i) => {
                              const cls = classifyDefectOrigin(d.code)
                              return (
                                <li key={i}>
                                  <span className="font-semibold text-ink">[{cls.label}]</span>{' '}
                                  <span className="font-mono text-ink">{d.code}</span>: {d.detail}
                                </li>
                              )
                            })}
                            {au.defects.length > 3 && (
                              <li className="italic">...và {au.defects.length - 3} cảnh báo khác.</li>
                            )}
                          </ul>
                        </div>
                      )}
                    </div>
                  </div>

                  <div className="rounded-lg border border-line bg-surface-muted p-4 space-y-2.5">
                    <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
                      <span className="font-semibold text-ink">
                        Phân bố độ dài Chunk (Min / P50 / Max: {sc.min_runes} / {sc.p50_runes} / {sc.max_runes} ký tự)
                      </span>
                      <span className="text-ink-subtle">
                        Bảng: {sc.table_chunks}/{sc.total_chunks}
                      </span>
                    </div>
                    {hist.length > 0 && (
                      <div className="space-y-1.5">
                        {hist.map((b) => (
                          <div key={b.label} className="flex items-center gap-2 text-[11px] font-mono">
                            <span className="w-24 text-ink-muted shrink-0">{b.label}</span>
                            <div className="flex-1 h-3 rounded bg-line overflow-hidden">
                              <div
                                className="h-full bg-ink rounded"
                                style={{ width: `${Math.round((b.count / maxHist) * 100)}%` }}
                              />
                            </div>
                            <span className="w-8 text-right tabular-nums text-ink-muted">{b.count}</span>
                          </div>
                        ))}
                      </div>
                    )}
                  </div>

                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <span className="text-xs font-semibold text-ink">
                      Hiển thị {filteredChunks.length} / {chunks.length} chunks
                    </span>
                    <div className="flex flex-wrap items-center gap-3">
                      <input
                        value={chunkSearch}
                        onChange={(e) => setChunkSearch(e.target.value)}
                        placeholder="Lọc nội dung chunk..."
                        className="rounded-control border border-line bg-surface-muted px-2.5 py-1 text-xs text-ink focus:border-ink focus:bg-surface focus:outline-none w-48"
                      />
                      <label className="inline-flex items-center gap-1.5 text-xs text-ink-muted cursor-pointer">
                        <input
                          type="checkbox"
                          checked={onlyDefects}
                          onChange={(e) => setOnlyDefects(e.target.checked)}
                          className="h-3.5 w-3.5 rounded border-line-strong"
                        />
                        Chỉ lọc chunk có cảnh báo ({defectChunkIds.size})
                      </label>
                    </div>
                  </div>

                  <div className="space-y-2">
                    {filteredChunks.map((ch) => {
                      const chunkDefects = defectsByChunk.get(ch.id) ?? []
                      const hasDefect = chunkDefects.length > 0
                      const body = ch.canonical_text || ch.preview || ''
                      return (
                        <details
                          key={ch.id}
                          className={`rounded-md border p-3 text-xs ${
                            hasDefect
                              ? 'border-warn/40 bg-warn-soft/40'
                              : 'border-line bg-surface'
                          }`}
                        >
                          <summary className="cursor-pointer flex flex-wrap items-center justify-between gap-2">
                            <div className="flex items-center gap-2 min-w-0">
                              <span className="font-mono font-semibold text-ink">#{ch.index + 1}</span>
                              {ch.is_table && <StatusBadge tone="info">bảng</StatusBadge>}
                              {hasDefect ? (
                                <StatusBadge tone="warning">{chunkDefects.length} vấn đề</StatusBadge>
                              ) : (
                                <StatusBadge tone="success">chuẩn</StatusBadge>
                              )}
                              {ch.section && (
                                <span className="text-[11px] text-ink-subtle truncate max-w-xs">
                                  {ch.section}
                                </span>
                              )}
                            </div>
                            <span className="font-mono text-[11px] text-ink-subtle tabular-nums">
                              {body.length} ký tự
                            </span>
                          </summary>
                          <div className="mt-2.5 space-y-2">
                            {hasDefect && (
                              <div className="rounded border border-warn/30 bg-warn-soft px-2.5 py-2 space-y-1.5 text-[11px]">
                                {chunkDefects.map((df, i) => {
                                  const cls = classifyDefectOrigin(df.code)
                                  return (
                                    <div key={i} className="space-y-0.5">
                                      <div className="flex flex-wrap items-center gap-1.5">
                                        <StatusBadge tone={cls.origin === 'data_input' ? 'danger' : 'warning'}>
                                          {cls.label}
                                        </StatusBadge>
                                        <strong className="font-mono text-ink">{df.code}</strong>
                                        <span className="text-ink-muted">— {df.detail}</span>
                                      </div>
                                      <div className="text-ink-subtle pl-1">{cls.hint}</div>
                                    </div>
                                  )
                                })}
                              </div>
                            )}
                            <pre className="rounded border border-line bg-surface-muted p-2.5 text-[11px] font-mono text-ink whitespace-pre-wrap overflow-x-auto max-h-64">
                              {body}
                            </pre>
                            {ch.embed_text && ch.embed_text !== body && (
                              <details className="rounded border border-line/70 bg-surface-muted/40 px-2.5 py-1.5">
                                <summary className="cursor-pointer text-[11px] text-ink-subtle select-none">
                                  Xem chuỗi Embed gửi Vector ({ch.embed_text.length} ký tự)
                                </summary>
                                <pre className="mt-1.5 text-[11px] font-mono text-ink-muted whitespace-pre-wrap overflow-x-auto max-h-48">
                                  {ch.embed_text}
                                </pre>
                              </details>
                            )}
                          </div>
                        </details>
                      )
                    })}
                  </div>
                </div>
              )}

              {tab === 'vector' && (
                <div className="space-y-4">
                  <div className="rounded-lg border border-line bg-surface p-4 space-y-3">
                    <div className="flex items-center justify-between gap-2">
                      <h4 className="text-xs font-semibold text-ink">
                        Trạng thái Vector DB (PostgreSQL `document_vectors`)
                      </h4>
                      <StatusBadge tone={data.vector_db.hybrid_retrieval ? 'success' : 'neutral'}>
                        {data.vector_db.hybrid_retrieval ? 'Hybrid Vector: BẬT' : 'Hybrid Vector: TẮT (BM25)'}
                      </StatusBadge>
                    </div>
                    <div className="text-xs text-ink-muted font-mono">
                      Không gian đang kích hoạt: <strong>{data.vector_db.active_space || '(chưa bật)'}</strong>
                    </div>
                    {(data.vector_db.spaces?.length ?? 0) === 0 ? (
                      <div className="rounded border border-dashed border-line-strong bg-surface-muted p-3 text-xs text-ink-subtle">
                        Chưa có vector nào được lưu trong `document_vectors` cho tổ chức này.
                      </div>
                    ) : (
                      <div className="space-y-2">
                        {data.vector_db.spaces!.map((sp) => (
                          <div
                            key={sp.space}
                            className="rounded-md border border-line bg-surface-muted px-3 py-2 flex flex-wrap items-center justify-between gap-2 text-xs font-mono"
                          >
                            <span className="text-ink font-medium">{sp.space}</span>
                            <div className="flex items-center gap-3 text-ink-muted tabular-nums">
                              <span>
                                <strong>{sp.vector_rows}</strong> vectors
                              </span>
                              <span>
                                dim: <strong>{sp.min_dim === sp.max_dim ? sp.min_dim : `${sp.min_dim}..${sp.max_dim}`}</strong>
                              </span>
                            </div>
                          </div>
                        ))}
                      </div>
                    )}
                  </div>

                  <div className="rounded-lg border border-line bg-surface p-4 space-y-2">
                    <h4 className="text-xs font-semibold text-ink">Ngưỡng Rerank &amp; Chính sách S7/S8</h4>
                    <div className="grid grid-cols-2 sm:grid-cols-4 gap-2 text-xs font-mono">
                      <div className="rounded bg-surface-muted border border-line p-2">
                        <div className="text-[10px] text-ink-subtle">Rerank Model</div>
                        <div className="truncate font-semibold text-ink" title={data.rerank_config?.model || '-'}>
                          {data.rerank_config?.model || 'off'}
                        </div>
                      </div>
                      <div className="rounded bg-surface-muted border border-line p-2">
                        <div className="text-[10px] text-ink-subtle">min_score</div>
                        <div className="font-semibold text-ink">{data.rerank_config?.min_score ?? '-'}</div>
                      </div>
                      <div className="rounded bg-surface-muted border border-line p-2">
                        <div className="text-[10px] text-ink-subtle">chunk_floor</div>
                        <div className="font-semibold text-ink">{data.rerank_config?.chunk_floor ?? '-'}</div>
                      </div>
                      <div className="rounded bg-surface-muted border border-line p-2">
                        <div className="text-[10px] text-ink-subtle">S8 LLM / DLP</div>
                        <div className="font-semibold text-ink">
                          {data.answer_model ? 'ON' : 'OFF'} / {data.dlp_profile || 'default'}
                        </div>
                      </div>
                    </div>
                  </div>

                  <div className="rounded-lg border border-line bg-surface p-4 space-y-3">
                    <h4 className="text-xs font-semibold text-ink">
                      Dò thử Truy hồi &amp; Rerank trực tiếp trên kho hiện tại
                    </h4>
                    <form
                      onSubmit={(e) => {
                        e.preventDefault()
                        if (probeQuery.trim()) probeMut.mutate()
                      }}
                      className="flex gap-2"
                    >
                      <input
                        value={probeQuery}
                        onChange={(e) => setProbeQuery(e.target.value)}
                        placeholder="Nhập câu hỏi thử (vd: Cân treo HZ 3 tấn giá bao nhiêu?)..."
                        className="flex-1 rounded-md border border-line px-3 py-1.5 text-xs focus:border-ink focus:outline-none"
                      />
                      <button
                        type="submit"
                        disabled={probeMut.isPending || !probeQuery.trim()}
                        className="inline-flex items-center gap-1.5 rounded-md bg-ink px-3 py-1.5 text-xs font-medium text-surface hover:opacity-90 disabled:opacity-50 cursor-pointer"
                      >
                        {probeMut.isPending ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Search className="h-3.5 w-3.5" />}
                        Dò thử
                      </button>
                    </form>
                    {probeResult && (
                      <pre className="rounded-md bg-slate-950 text-slate-100 p-3 text-[11px] font-mono overflow-x-auto max-h-72">
                        {JSON.stringify(probeResult, null, 2)}
                      </pre>
                    )}
                  </div>
                </div>
              )}
            </>
          ) : null}
        </div>
      </div>
    </div>
  )
}
