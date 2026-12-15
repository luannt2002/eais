import { useMutation, useQuery } from '@tanstack/react-query'
import {
  AlertTriangle,
  CheckCircle2,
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

function verdictTone(v: string) {
  if (v === 'PASS' || v === 'GREEN') return 'success' as const
  if (v === 'WARN' || v === 'YELLOW') return 'warning' as const
  return 'danger' as const
}

export function DocumentInspectDrawer({
  docId,
  onClose,
}: {
  docId: string | null
  onClose: () => void
}) {
  const { baseUrl, token, tenantHint } = useSessionStore()
  const cfg = { baseUrl, token, tenantHint }
  const [tab, setTab] = useState<InspectTab>('overview')
  const [onlyDefects, setOnlyDefects] = useState(false)
  const [probeQuery, setProbeQuery] = useState('')
  const [probeResult, setProbeResult] = useState<Record<string, unknown> | null>(null)

  useEffect(() => {
    if (!docId) return
    setTab('overview')
    setProbeResult(null)
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose()
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [docId, onClose])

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
  const chunks = ins?.chunks ?? []
  const filteredChunks = onlyDefects
    ? chunks.filter((c) => defectChunkIds.has(c.id))
    : chunks
  const hist = sc?.length_histogram ?? []
  const maxHist = Math.max(1, ...hist.map((h) => h.count))

  return (
    <div
      role="dialog"
      aria-modal="true"
      aria-label={`Kiểm định chuyên sâu tài liệu ${docId}`}
      className="fixed inset-0 z-50 flex justify-end bg-slate-900/40 backdrop-blur-[1px]"
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose()
      }}
    >
      <div className="w-full max-w-3xl bg-white h-full shadow-2xl border-l border-slate-200 flex flex-col">
        <div className="px-5 py-4 border-b border-slate-200 flex items-center justify-between gap-3">
          <div className="min-w-0">
            <div className="flex items-center gap-2">
              <FileSearch className="h-4 w-4 text-blue-600 shrink-0" />
              <h3 className="text-sm font-semibold text-slate-900 truncate">
                Kiểm định chuyên sâu tài liệu: {docId}
              </h3>
            </div>
            <p className="text-[11px] text-slate-500 mt-0.5">
              Audit trọn luồng Parse → Cleanup → Chunking → Self-Recall@3 → Vector DB &amp; Rerank
            </p>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="rounded-md border border-slate-200 p-1.5 text-slate-500 hover:text-slate-900 hover:bg-slate-50 cursor-pointer"
            title="Đóng (Esc)"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="px-5 pt-3 border-b border-slate-200 flex flex-wrap gap-1 bg-slate-50/70">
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
                  ? 'border-slate-900 text-slate-900 bg-white rounded-t-md'
                  : 'border-transparent text-slate-500 hover:text-slate-800'
              }`}
            >
              <Icon className="h-3.5 w-3.5" />
              {label}
            </button>
          ))}
        </div>

        <div className="flex-1 overflow-y-auto p-5 space-y-4">
          {inspectQuery.isLoading ? (
            <div className="py-12 flex items-center justify-center gap-2 text-xs text-slate-500">
              <Loader2 className="h-4 w-4 animate-spin" />
              Đang chạy kiểm định 4 chặng &amp; đọc trạng thái Vector DB...
            </div>
          ) : inspectQuery.isError ? (
            <div className="rounded-md border border-rose-200 bg-rose-50 p-3 text-xs text-rose-700">
              {inspectQuery.error instanceof ApiError
                ? inspectQuery.error.message
                : 'Không tải được báo cáo kiểm định tài liệu.'}
            </div>
          ) : data && ins && sc && au ? (
            <>
              {tab === 'overview' && (
                <div className="space-y-4">
                  <div className="rounded-lg border border-slate-200 bg-slate-50 p-4 flex flex-wrap items-center justify-between gap-3">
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
                      <div className="text-[11px] font-mono text-slate-500">
                        hash: {au.certificate_hash.slice(0, 16)} · {data.body_runes.toLocaleString('vi-VN')} ký tự · {data.elapsed_ms} ms
                      </div>
                    </div>
                    <div className="text-right">
                      <div className="text-[11px] text-slate-500">Điểm tổng hợp</div>
                      <div className="text-2xl font-bold font-mono tabular-nums text-slate-900">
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
                      <div key={title} className="rounded-md border border-slate-200 bg-white p-3">
                        <div className="text-[11px] text-slate-500">{title}</div>
                        <div className="text-lg font-semibold font-mono tabular-nums text-slate-900 mt-0.5">
                          {score}
                        </div>
                        <div className="text-[11px] text-slate-500 mt-0.5">{sub}</div>
                      </div>
                    ))}
                  </div>

                  {(ins.dry_run.Warnings?.length ?? 0) > 0 && (
                    <div className="rounded-md border border-amber-200 bg-amber-50 p-3 space-y-1">
                      <div className="text-xs font-semibold text-amber-900 flex items-center gap-1.5">
                        <AlertTriangle className="h-3.5 w-3.5" />
                        Cảnh báo làm sạch đầu vào (Dry-Run Cleanup)
                      </div>
                      <ul className="list-disc pl-4 text-xs text-amber-800 space-y-0.5">
                        {ins.dry_run.Warnings!.map((w, i) => (
                          <li key={i}>{w}</li>
                        ))}
                      </ul>
                    </div>
                  )}

                  <div className="rounded-lg border border-slate-200 bg-white overflow-hidden">
                    <div className="px-4 py-2.5 border-b border-slate-200 bg-slate-50 text-xs font-semibold text-slate-800">
                      Danh sách Lỗi / Cảnh báo phát hiện trên Chunk ({au.defects.length})
                    </div>
                    {au.defects.length === 0 ? (
                      <div className="p-4 text-xs text-emerald-700 flex items-center gap-2">
                        <CheckCircle2 className="h-4 w-4" />
                        Không phát hiện lỗi cắt lệch, vỡ bảng, đoạn mồ côi hay trùng lặp nào.
                      </div>
                    ) : (
                      <div className="divide-y divide-slate-100">
                        {au.defects.map((d, idx) => (
                          <div key={idx} className="p-3 text-xs space-y-1">
                            <div className="flex items-center gap-2 flex-wrap">
                              <StatusBadge tone={d.severity === 'CRITICAL' ? 'danger' : 'warning'}>
                                {d.severity}
                              </StatusBadge>
                              <span className="font-mono font-semibold text-slate-900">{d.code}</span>
                              {d.chunk_id && (
                                <span className="font-mono text-[11px] text-blue-700 bg-blue-50 border border-blue-200 rounded px-1.5 py-0.5">
                                  {d.chunk_id}
                                </span>
                              )}
                            </div>
                            <p className="text-slate-600">{d.detail}</p>
                          </div>
                        ))}
                      </div>
                    )}
                  </div>
                </div>
              )}

              {tab === 'chunks' && (
                <div className="space-y-4">
                  <div className="rounded-lg border border-slate-200 bg-slate-50 p-4 space-y-2.5">
                    <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
                      <span className="font-semibold text-slate-800">
                        Phân bố độ dài Chunk (Min / P50 / Max: {sc.min_runes} / {sc.p50_runes} / {sc.max_runes} ký tự)
                      </span>
                      <span className="text-slate-500">
                        Bảng: {sc.table_chunks}/{sc.total_chunks}
                      </span>
                    </div>
                    {hist.length > 0 && (
                      <div className="space-y-1.5">
                        {hist.map((b) => (
                          <div key={b.label} className="flex items-center gap-2 text-[11px] font-mono">
                            <span className="w-24 text-slate-600 shrink-0">{b.label}</span>
                            <div className="flex-1 h-3 rounded bg-slate-200 overflow-hidden">
                              <div
                                className="h-full bg-slate-800 rounded"
                                style={{ width: `${Math.round((b.count / maxHist) * 100)}%` }}
                              />
                            </div>
                            <span className="w-8 text-right tabular-nums text-slate-700">{b.count}</span>
                          </div>
                        ))}
                      </div>
                    )}
                  </div>

                  <div className="flex items-center justify-between gap-2">
                    <span className="text-xs font-semibold text-slate-800">
                      Hiển thị {filteredChunks.length} / {chunks.length} chunks
                    </span>
                    <label className="inline-flex items-center gap-1.5 text-xs text-slate-600 cursor-pointer">
                      <input
                        type="checkbox"
                        checked={onlyDefects}
                        onChange={(e) => setOnlyDefects(e.target.checked)}
                        className="h-3.5 w-3.5 rounded border-slate-300"
                      />
                      Chỉ lọc chunk có cảnh báo ({defectChunkIds.size})
                    </label>
                  </div>

                  <div className="space-y-2">
                    {filteredChunks.map((ch) => {
                      const hasDefect = defectChunkIds.has(ch.id)
                      const body = ch.canonical_text || ch.preview || ''
                      return (
                        <details
                          key={ch.id}
                          className={`rounded-md border p-3 text-xs ${
                            hasDefect
                              ? 'border-amber-300 bg-amber-50/40'
                              : 'border-slate-200 bg-white'
                          }`}
                        >
                          <summary className="cursor-pointer flex flex-wrap items-center justify-between gap-2">
                            <div className="flex items-center gap-2 min-w-0">
                              <span className="font-mono font-semibold text-slate-900">{ch.id}</span>
                              {ch.is_table && <StatusBadge tone="info">table</StatusBadge>}
                              {hasDefect && <StatusBadge tone="warning">cảnh báo</StatusBadge>}
                              {ch.section && (
                                <span className="text-[11px] text-slate-500 truncate max-w-xs">
                                  {ch.section}
                                </span>
                              )}
                            </div>
                            <span className="font-mono text-[11px] text-slate-500 tabular-nums">
                              {body.length} ký tự
                            </span>
                          </summary>
                          <pre className="mt-2.5 rounded border border-slate-200 bg-slate-50 p-2.5 text-[11px] font-mono text-slate-800 whitespace-pre-wrap overflow-x-auto max-h-64">
                            {body}
                          </pre>
                        </details>
                      )
                    })}
                  </div>
                </div>
              )}

              {tab === 'vector' && (
                <div className="space-y-4">
                  <div className="rounded-lg border border-slate-200 bg-white p-4 space-y-3">
                    <div className="flex items-center justify-between gap-2">
                      <h4 className="text-xs font-semibold text-slate-900">
                        Trạng thái Vector DB (PostgreSQL `document_vectors`)
                      </h4>
                      <StatusBadge tone={data.vector_db.hybrid_retrieval ? 'success' : 'neutral'}>
                        {data.vector_db.hybrid_retrieval ? 'Hybrid Vector: BẬT' : 'Hybrid Vector: TẮT (BM25)'}
                      </StatusBadge>
                    </div>
                    <div className="text-xs text-slate-600 font-mono">
                      Không gian đang kích hoạt: <strong>{data.vector_db.active_space || '(chưa bật)'}</strong>
                    </div>
                    {(data.vector_db.spaces?.length ?? 0) === 0 ? (
                      <div className="rounded border border-dashed border-slate-300 bg-slate-50 p-3 text-xs text-slate-500">
                        Chưa có vector nào được lưu trong `document_vectors` cho tổ chức này.
                      </div>
                    ) : (
                      <div className="space-y-2">
                        {data.vector_db.spaces!.map((sp) => (
                          <div
                            key={sp.space}
                            className="rounded-md border border-slate-200 bg-slate-50 px-3 py-2 flex flex-wrap items-center justify-between gap-2 text-xs font-mono"
                          >
                            <span className="text-slate-900 font-medium">{sp.space}</span>
                            <div className="flex items-center gap-3 text-slate-600 tabular-nums">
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

                  <div className="rounded-lg border border-slate-200 bg-white p-4 space-y-2">
                    <h4 className="text-xs font-semibold text-slate-900">Ngưỡng Rerank &amp; Chính sách S7/S8</h4>
                    <div className="grid grid-cols-2 sm:grid-cols-4 gap-2 text-xs font-mono">
                      <div className="rounded bg-slate-50 border border-slate-200 p-2">
                        <div className="text-[10px] text-slate-500">Rerank Model</div>
                        <div className="truncate font-semibold text-slate-900" title={data.rerank_config?.model || '-'}>
                          {data.rerank_config?.model || 'off'}
                        </div>
                      </div>
                      <div className="rounded bg-slate-50 border border-slate-200 p-2">
                        <div className="text-[10px] text-slate-500">min_score</div>
                        <div className="font-semibold text-slate-900">{data.rerank_config?.min_score ?? '-'}</div>
                      </div>
                      <div className="rounded bg-slate-50 border border-slate-200 p-2">
                        <div className="text-[10px] text-slate-500">chunk_floor</div>
                        <div className="font-semibold text-slate-900">{data.rerank_config?.chunk_floor ?? '-'}</div>
                      </div>
                      <div className="rounded bg-slate-50 border border-slate-200 p-2">
                        <div className="text-[10px] text-slate-500">S8 LLM / DLP</div>
                        <div className="font-semibold text-slate-900">
                          {data.answer_model ? 'ON' : 'OFF'} / {data.dlp_profile || 'default'}
                        </div>
                      </div>
                    </div>
                  </div>

                  <div className="rounded-lg border border-slate-200 bg-white p-4 space-y-3">
                    <h4 className="text-xs font-semibold text-slate-900">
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
                        className="flex-1 rounded-md border border-slate-200 px-3 py-1.5 text-xs focus:border-slate-900 focus:outline-none"
                      />
                      <button
                        type="submit"
                        disabled={probeMut.isPending || !probeQuery.trim()}
                        className="inline-flex items-center gap-1.5 rounded-md bg-slate-900 px-3 py-1.5 text-xs font-medium text-white hover:bg-slate-800 disabled:opacity-50 cursor-pointer"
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
