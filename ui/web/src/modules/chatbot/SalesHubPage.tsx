import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { AlertTriangle, CheckCircle2, FileSpreadsheet, HelpCircle, Inbox, RotateCcw, Search, Send } from 'lucide-react'
import { useState } from 'react'
import { Button } from '../../components/ui/Button'
import { useSessionStore } from '../../store/session'
import {
  claimHandoff,
  closeHandoff,
  dryRunPriceSheet,
  importPriceSheet,
  listGaps,
  listHandoffs,
  listPriceEntries,
  promoteGap,
  replyHandoff,
  resolvePriceQuery,
  rollbackPriceVersion,
  type DryRunResponse,
  type ResolvePriceResponse,
} from './api'

type HubTab = 'pricing' | 'gaps' | 'handoffs'

function fileToBase64(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => {
      const result = typeof reader.result === 'string' ? reader.result : ''
      const idx = result.indexOf(',')
      resolve(idx >= 0 ? result.slice(idx + 1) : result)
    }
    reader.onerror = () => reject(reader.error)
    reader.readAsDataURL(file)
  })
}

export function SalesHubPage() {
  const { baseUrl, token, tenantHint } = useSessionStore()
  const cfg = { baseUrl, token, tenantHint }
  const qc = useQueryClient()

  const [tab, setTab] = useState<HubTab>('pricing')
  const [docId, setDocId] = useState('BANG-GIA-2026')
  const [version, setVersion] = useState(1)
  const [effectiveFrom, setEffectiveFrom] = useState(new Date().toISOString().slice(0, 10))
  const [xlsxB64, setXlsxB64] = useState('')
  const [fileName, setFileName] = useState('')
  const [dryRunResult, setDryRunResult] = useState<DryRunResponse | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const [lookupSku, setLookupSku] = useState('')
  const [lookupRes, setLookupRes] = useState<ResolvePriceResponse | null>(null)
  const [gapAnswers, setGapAnswers] = useState<Record<string, string>>({})
  const [handoffReplies, setHandoffReplies] = useState<Record<string, string>>({})

  const entriesQ = useQuery({
    queryKey: ['chatbot-pricing', baseUrl, tenantHint],
    queryFn: () => listPriceEntries(cfg),
  })
  const gapsQ = useQuery({
    queryKey: ['chatbot-gaps', baseUrl, tenantHint],
    queryFn: () => listGaps(cfg),
  })
  const handoffsQ = useQuery({
    queryKey: ['chatbot-handoffs', baseUrl, tenantHint],
    queryFn: () => listHandoffs(cfg),
  })

  const dryRunMut = useMutation({
    mutationFn: () => dryRunPriceSheet(cfg, { document_id: docId, version, effective_from: effectiveFrom, xlsx_base64: xlsxB64 }),
    onSuccess: (data) => {
      setDryRunResult(data)
      setNotice(`Đã kiểm tra bản nháp: phát hiện ${data.diffs?.length ?? 0} thay đổi cần xem trước khi áp dụng.`)
    },
    onError: (e: Error) => setNotice(e.message),
  })

  const importMut = useMutation({
    mutationFn: () => importPriceSheet(cfg, { document_id: docId, version, effective_from: effectiveFrom, xlsx_base64: xlsxB64 }),
    onSuccess: (data) => {
      setDryRunResult(null)
      const confCount = data.conflicts?.length ?? 0
      setNotice(
        confCount > 0
          ? `Đã nạp ${data.imported} mức giá (cảnh báo ${confCount} sản phẩm đang có 2 mức giá mâu thuẫn).`
          : `Đã áp dụng thành công ${data.imported} mức giá mới.`,
      )
      void qc.invalidateQueries({ queryKey: ['chatbot-pricing'] })
    },
    onError: (e: Error) => setNotice(e.message),
  })

  const rollbackMut = useMutation({
    mutationFn: ({ id, ver }: { id: string; ver: number }) => rollbackPriceVersion(cfg, id, ver),
    onSuccess: () => {
      setNotice('Đã quay lại phiên bản bảng giá trước đó.')
      void qc.invalidateQueries({ queryKey: ['chatbot-pricing'] })
    },
  })

  const promoteMut = useMutation({
    mutationFn: ({ id, answer }: { id: string; answer: string }) => promoteGap(cfg, id, answer),
    onSuccess: () => {
      setNotice('Đã lưu câu trả lời chuẩn vào kho kiến thức của trợ lý.')
      void qc.invalidateQueries({ queryKey: ['chatbot-gaps'] })
    },
  })

  const claimMut = useMutation({
    mutationFn: (id: string) => claimHandoff(cfg, id),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ['chatbot-handoffs'] }),
  })

  const replyMut = useMutation({
    mutationFn: ({ id, reply }: { id: string; reply: string }) => replyHandoff(cfg, id, reply),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ['chatbot-handoffs'] }),
  })

  const closeMut = useMutation({
    mutationFn: (id: string) => closeHandoff(cfg, id),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ['chatbot-handoffs'] }),
  })

  async function handleFileSelect(file: File | null) {
    if (!file) return
    setFileName(file.name)
    setXlsxB64(await fileToBase64(file))
    setDryRunResult(null)
  }

  async function handleLookup() {
    if (!lookupSku.trim()) return
    try {
      const res = await resolvePriceQuery(cfg, lookupSku.trim())
      setLookupRes(res)
    } catch (e) {
      setLookupRes({ status: 'ERROR', answer: e instanceof Error ? e.message : 'Không tra được giá sản phẩm.' })
    }
  }

  const pendingGaps = (gapsQ.data?.items ?? []).filter((g) => g.status === 'pending')
  const openHandoffs = (handoffsQ.data?.items ?? []).filter((h) => h.status !== 'closed')

  return (
    <div className="max-w-5xl mx-auto p-6 space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="text-xl font-semibold text-ink">Trung tâm Bán hàng & Chăm sóc khách</h1>
          <p className="text-sm text-ink-muted">
            Quản lý bảng giá theo ngày hiệu lực, bổ sung câu trả lời mới và hỗ trợ khách cần nhân viên tư vấn.
          </p>
        </div>
        <div className="flex gap-2">
          <Button variant={tab === 'pricing' ? 'primary' : 'secondary'} size="sm" onClick={() => setTab('pricing')}>
            <FileSpreadsheet className="w-4 h-4 mr-1.5" /> Bảng giá ({entriesQ.data?.total ?? 0})
          </Button>
          <Button variant={tab === 'gaps' ? 'primary' : 'secondary'} size="sm" onClick={() => setTab('gaps')}>
            <HelpCircle className="w-4 h-4 mr-1.5" /> Câu chưa rõ ({pendingGaps.length})
          </Button>
          <Button variant={tab === 'handoffs' ? 'primary' : 'secondary'} size="sm" onClick={() => setTab('handoffs')}>
            <Inbox className="w-4 h-4 mr-1.5" /> Khách cần gọi lại ({openHandoffs.length})
          </Button>
        </div>
      </div>

      {notice && (
        <div className="rounded-card border border-line bg-surface-subtle px-4 py-3 text-sm text-ink flex items-center gap-2">
          <CheckCircle2 className="w-4 h-4 text-accent shrink-0" />
          <span>{notice}</span>
        </div>
      )}

      {tab === 'pricing' && (
        <div className="space-y-5">
          <div className="rounded-card border border-line bg-surface p-5 space-y-4">
            <h2 className="text-base font-semibold text-ink">Tải bảng giá Excel & Kiểm tra trước khi áp dụng</h2>
            <div className="grid grid-cols-1 md:grid-cols-4 gap-3">
              <input
                value={docId}
                onChange={(e) => setDocId(e.target.value)}
                placeholder="Mã tài liệu bảng giá"
                className="rounded-md border border-line bg-canvas px-3 py-2 text-sm text-ink"
              />
              <input
                type="number"
                min={1}
                value={version}
                onChange={(e) => setVersion(Number(e.target.value) || 1)}
                placeholder="Phiên bản"
                className="rounded-md border border-line bg-canvas px-3 py-2 text-sm text-ink"
              />
              <input
                type="date"
                value={effectiveFrom}
                onChange={(e) => setEffectiveFrom(e.target.value)}
                className="rounded-md border border-line bg-canvas px-3 py-2 text-sm text-ink"
              />
              <label className="rounded-md border border-dashed border-line bg-canvas px-3 py-2 text-sm text-ink-muted cursor-pointer truncate">
                {fileName || 'Chọn file bảng giá (.xlsx)'}
                <input type="file" accept=".xlsx" className="hidden" onChange={(e) => void handleFileSelect(e.target.files?.[0] ?? null)} />
              </label>
            </div>
            <div className="flex flex-wrap gap-2">
              <Button variant="secondary" size="sm" disabled={!xlsxB64 || dryRunMut.isPending} onClick={() => dryRunMut.mutate()}>
                Xem thử thay đổi trước khi bật
              </Button>
              <Button variant="primary" size="sm" disabled={!xlsxB64 || importMut.isPending} onClick={() => importMut.mutate()}>
                Áp dụng bảng giá
              </Button>
              <Button
                variant="secondary"
                size="sm"
                disabled={rollbackMut.isPending}
                onClick={() => rollbackMut.mutate({ id: docId, ver: version })}
              >
                <RotateCcw className="w-3.5 h-3.5 mr-1" /> Quay lại bản trước
              </Button>
            </div>

            {dryRunResult && (
              <div className="rounded-md border border-warn/40 bg-warn/5 p-4 space-y-2">
                <div className="text-sm font-medium text-ink flex items-center gap-2">
                  <AlertTriangle className="w-4 h-4 text-warn" />
                  Kết quả kiểm tra bản nháp (hiệu lực {dryRunResult.as_of})
                </div>
                {dryRunResult.diffs.length === 0 ? (
                  <p className="text-xs text-ink-muted">Không có thay đổi giá nào so với bảng giá hiện tại.</p>
                ) : (
                  <ul className="text-xs space-y-1">
                    {dryRunResult.diffs.map((d) => (
                      <li key={d.SKU} className="text-ink">
                        <strong>{d.SKU}</strong> [{d.Kind}]: {d.OldPrice || '—'} → {d.NewPrice || '—'} {d.Detail ? `(${d.Detail})` : ''}
                      </li>
                    ))}
                  </ul>
                )}
              </div>
            )}
          </div>

          <div className="rounded-card border border-line bg-surface p-5 space-y-3">
            <h2 className="text-base font-semibold text-ink">Tra cứu nhanh giá đang áp dụng</h2>
            <div className="flex gap-2">
              <input
                value={lookupSku}
                onChange={(e) => setLookupSku(e.target.value)}
                placeholder="Nhập mã hàng hoặc tên sản phẩm (VD: CT-3T)"
                className="flex-1 rounded-md border border-line bg-canvas px-3 py-2 text-sm text-ink"
              />
              <Button variant="primary" size="sm" onClick={() => void handleLookup()}>
                <Search className="w-4 h-4 mr-1" /> Tra giá
              </Button>
            </div>
            {lookupRes && (
              <div className="rounded-md border border-line bg-canvas p-3 text-sm text-ink">
                <p>{lookupRes.answer || lookupRes.status}</p>
                {lookupRes.source_file && (
                  <p className="text-xs text-ink-muted mt-1">
                    Nguồn: {lookupRes.source_file} · Bản v{lookupRes.version} · Dòng {lookupRes.row_ref}
                  </p>
                )}
              </div>
            )}
          </div>
        </div>
      )}

      {tab === 'gaps' && (
        <div className="rounded-card border border-line bg-surface p-5 space-y-4">
          <h2 className="text-base font-semibold text-ink">Câu hỏi khách hỏi nhưng trợ lý chưa có dữ liệu</h2>
          {(gapsQ.data?.items ?? []).length === 0 ? (
            <p className="text-sm text-ink-muted">Chưa có câu hỏi nào cần bổ sung.</p>
          ) : (
            <div className="space-y-3">
              {(gapsQ.data?.items ?? []).map((g) => (
                <div key={g.id} className="rounded-md border border-line bg-canvas p-4 space-y-2">
                  <div className="flex items-center justify-between">
                    <span className="text-sm font-medium text-ink">{g.question}</span>
                    <span className="text-xs text-ink-muted">{g.status === 'published' ? 'Đã bổ sung' : 'Chờ trả lời'}</span>
                  </div>
                  {g.status === 'published' ? (
                    <p className="text-sm text-ink-muted">Đáp án chuẩn: {g.answer}</p>
                  ) : (
                    <div className="flex gap-2">
                      <input
                        value={gapAnswers[g.id] ?? ''}
                        onChange={(e) => setGapAnswers((prev) => ({ ...prev, [g.id]: e.target.value }))}
                        placeholder="Nhập đáp án chuẩn để trợ lý học ngay..."
                        className="flex-1 rounded-md border border-line bg-surface px-3 py-1.5 text-sm text-ink"
                      />
                      <Button
                        variant="primary"
                        size="sm"
                        disabled={!(gapAnswers[g.id] ?? '').trim() || promoteMut.isPending}
                        onClick={() => promoteMut.mutate({ id: g.id, answer: gapAnswers[g.id] ?? '' })}
                      >
                        Lưu thành kiến thức
                      </Button>
                    </div>
                  )}
                </div>
              ))}
            </div>
          )}
        </div>
      )}

      {tab === 'handoffs' && (
        <div className="rounded-card border border-line bg-surface p-5 space-y-4">
          <h2 className="text-base font-semibold text-ink">Hộp thư khách cần nhân viên tư vấn</h2>
          {(handoffsQ.data?.items ?? []).length === 0 ? (
            <p className="text-sm text-ink-muted">Hiện không có yêu cầu nào đang chờ nhân viên xử lý.</p>
          ) : (
            <div className="space-y-3">
              {(handoffsQ.data?.items ?? []).map((h) => (
                <div key={h.id} className="rounded-md border border-line bg-canvas p-4 space-y-2">
                  <div className="flex items-center justify-between gap-2">
                    <div>
                      <span className="text-sm font-medium text-ink">{h.customer || 'Khách hàng'}</span>
                      <span className="text-xs text-ink-muted ml-2">({h.status})</span>
                    </div>
                    <div className="flex gap-2">
                      {h.status === 'open' && (
                        <Button variant="secondary" size="sm" onClick={() => claimMut.mutate(h.id)}>
                          Nhận xử lý
                        </Button>
                      )}
                      {h.status !== 'closed' && (
                        <Button variant="secondary" size="sm" onClick={() => closeMut.mutate(h.id)}>
                          Đóng yêu cầu
                        </Button>
                      )}
                    </div>
                  </div>
                  <p className="text-sm text-ink">{h.question}</p>
                  {h.reply && <p className="text-xs text-ink-muted">Phản hồi đã gửi: {h.reply}</p>}
                  {h.status !== 'closed' && (
                    <div className="flex gap-2">
                      <input
                        value={handoffReplies[h.id] ?? ''}
                        onChange={(e) => setHandoffReplies((prev) => ({ ...prev, [h.id]: e.target.value }))}
                        placeholder="Nhập nội dung trả lời khách..."
                        className="flex-1 rounded-md border border-line bg-surface px-3 py-1.5 text-sm text-ink"
                      />
                      <Button
                        variant="primary"
                        size="sm"
                        disabled={!(handoffReplies[h.id] ?? '').trim() || replyMut.isPending}
                        onClick={() => replyMut.mutate({ id: h.id, reply: handoffReplies[h.id] ?? '' })}
                      >
                        <Send className="w-3.5 h-3.5 mr-1" /> Gửi
                      </Button>
                    </div>
                  )}
                </div>
              ))}
            </div>
          )}
        </div>
      )}
    </div>
  )
}
