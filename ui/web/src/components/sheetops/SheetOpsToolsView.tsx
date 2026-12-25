import {
  AlertTriangle,
  BarChart3,
  CheckCircle2,
  Copy,
  Download,
  FileSpreadsheet,
  GitCompareArrows,
  Layers,
  Search,
  Trash2,
  Upload,
} from 'lucide-react'
import { useMemo, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import type { ClientConfig } from '../../api/client'
import {
  postSheetOpsAggregateDownload,
  postSheetOpsAggregatePreview,
  postSheetOpsDiff,
  postSheetOpsMergeDownload,
  postSheetOpsMergePreview,
  type AggregateReport,
  type MergeSummary,
  type WorkbookDiffReport,
} from '../../api/sheetops'
import { copyToClipboard } from '../../lib/clipboard'
import { Button } from '../ui/Button'
import { InlineAlert } from '../ui/InlineAlert'

interface SheetOpsToolsViewProps {
  cfg: ClientConfig
  onSendToAudit?: (file: File, reason: string) => void
}

type ToolMode = 'diff' | 'merge' | 'aggregate'

function fmtNum(n: number): string {
  return new Intl.NumberFormat('vi-VN').format(n)
}

const STATUS_META = {
  added: { label: 'Thêm mới', cls: 'bg-ok-soft text-ok' },
  removed: { label: 'Đã xóa', cls: 'bg-danger-soft text-danger' },
  changed: { label: 'Thay đổi', cls: 'bg-warn-soft text-warn' },
} as const

export function SheetOpsToolsView({ cfg, onSendToAudit }: SheetOpsToolsViewProps) {
  const [searchParams, setSearchParams] = useSearchParams()
  const rawMode = searchParams.get('mode')
  const mode: ToolMode = rawMode === 'merge' ? 'merge' : rawMode === 'aggregate' ? 'aggregate' : 'diff'
  function setMode(next: ToolMode) {
    setSearchParams(next === 'diff' ? {} : { mode: next }, { replace: true })
  }

  // Aggregate state
  const [aggFile, setAggFile] = useState<File | null>(null)
  const [aggSheet, setAggSheet] = useState('')
  const [aggGroupCol, setAggGroupCol] = useState('')
  const [aggValCol, setAggValCol] = useState('')
  const [aggLoading, setAggLoading] = useState(false)
  const [aggDownloading, setAggDownloading] = useState(false)
  const [aggErr, setAggErr] = useState('')
  const [aggReport, setAggReport] = useState<AggregateReport | null>(null)

  // Diff state
  const [baseFile, setBaseFile] = useState<File | null>(null)
  const [targetFile, setTargetFile] = useState<File | null>(null)
  const [diffSheet, setDiffSheet] = useState('')
  const [keyCol, setKeyCol] = useState('')
  const [valueCol, setValueCol] = useState('')
  const [diffLoading, setDiffLoading] = useState(false)
  const [diffErr, setDiffErr] = useState('')
  const [diffReport, setDiffReport] = useState<WorkbookDiffReport | null>(null)
  const [diffFilter, setDiffFilter] = useState<'all' | 'added' | 'removed' | 'changed'>('all')
  const [diffQuery, setDiffQuery] = useState('')
  const [toast, setToast] = useState('')

  // Merge state
  const [mergeFiles, setMergeFiles] = useState<File[]>([])
  const [mergeSheet, setMergeSheet] = useState('')
  const [mergeLoading, setMergeLoading] = useState(false)
  const [mergeDownloading, setMergeDownloading] = useState(false)
  const [mergeErr, setMergeErr] = useState('')
  const [mergeSummary, setMergeSummary] = useState<MergeSummary | null>(null)

  function showToast(msg: string) {
    setToast(msg)
    setTimeout(() => setToast(''), 2400)
  }

  async function handleRunDiff() {
    if (!baseFile || !targetFile) return
    setDiffErr('')
    setDiffLoading(true)
    try {
      const form = new FormData()
      form.append('base_file', baseFile)
      form.append('target_file', targetFile)
      if (diffSheet.trim()) form.append('sheet', diffSheet.trim())
      if (keyCol.trim()) form.append('key_col', keyCol.trim())
      if (valueCol.trim()) form.append('value_col', valueCol.trim())
      const rep = await postSheetOpsDiff(cfg, form)
      setDiffReport(rep)
      setDiffFilter('all')
      setDiffQuery('')
    } catch (e) {
      setDiffErr(e instanceof Error ? e.message : 'Không thể đối chiếu 2 bảng tính')
    } finally {
      setDiffLoading(false)
    }
  }

  const visibleDiffItems = useMemo(() => {
    const q = diffQuery.trim().toLowerCase()
    return (diffReport?.items ?? []).filter((it) => {
      if (diffFilter !== 'all' && it.status !== diffFilter) return false
      if (!q) return true
      return (
        it.key.toLowerCase().includes(q) ||
        (it.base_value ?? '').toLowerCase().includes(q) ||
        (it.new_value ?? '').toLowerCase().includes(q)
      )
    })
  }, [diffReport?.items, diffFilter, diffQuery])

  function handleExportDiffCsv() {
    if (!visibleDiffItems.length) return
    const esc = (s: string) => `"${s.replace(/"/g, '""')}"`
    const header = ['Trạng thái', 'Khóa / Hạng mục', 'Bản gốc', 'Bản mới', 'Chênh lệch']
    const rows = visibleDiffItems.map((it) => [
      STATUS_META[it.status].label,
      it.key,
      it.base_value ?? '',
      it.new_value ?? '',
      it.has_numeric ? String(it.delta ?? 0) : '',
    ])
    const csv = '\uFEFF' + [header, ...rows].map((r) => r.map(esc).join(',')).join('\r\n')
    const blob = new Blob([csv], { type: 'text/csv;charset=utf-8;' })
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = 'doi_chieu_2_bang_tinh.csv'
    a.click()
    URL.revokeObjectURL(url)
    showToast(`Đã xuất ${visibleDiffItems.length} dòng chênh lệch ra tệp CSV.`)
  }

  async function handlePreviewMerge() {
    if (!mergeFiles.length) return
    setMergeErr('')
    setMergeLoading(true)
    try {
      const form = new FormData()
      mergeFiles.forEach((f) => form.append('files', f))
      if (mergeSheet.trim()) form.append('sheet', mergeSheet.trim())
      setMergeSummary(await postSheetOpsMergePreview(cfg, form))
    } catch (e) {
      setMergeErr(e instanceof Error ? e.message : 'Không thể xem trước dữ liệu gộp')
    } finally {
      setMergeLoading(false)
    }
  }

  async function handleMergeAndAudit() {
    if (!mergeFiles.length || !onSendToAudit) return
    setMergeErr('')
    setMergeDownloading(true)
    try {
      const form = new FormData()
      mergeFiles.forEach((f) => form.append('files', f))
      if (mergeSheet.trim()) form.append('sheet', mergeSheet.trim())
      const blob = await postSheetOpsMergeDownload(cfg, form)
      const mergedFile = new File([blob], 'tong_hop_nhieu_file.xlsx', {
        type: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
      })
      onSendToAudit(mergedFile, `Bản tổng hợp vừa gộp từ ${mergeFiles.length} tệp`)
    } catch (e) {
      setMergeErr(e instanceof Error ? e.message : 'Không thể gộp & kiểm toán tệp Excel')
    } finally {
      setMergeDownloading(false)
    }
  }

  async function handleDownloadMerge() {
    if (!mergeFiles.length) return
    setMergeErr('')
    setMergeDownloading(true)
    try {
      const form = new FormData()
      mergeFiles.forEach((f) => form.append('files', f))
      if (mergeSheet.trim()) form.append('sheet', mergeSheet.trim())
      const blob = await postSheetOpsMergeDownload(cfg, form)
      const url = URL.createObjectURL(blob)
      const a = document.createElement('a')
      a.href = url
      a.download = 'tong_hop_nhieu_file.xlsx'
      a.click()
      URL.revokeObjectURL(url)
      showToast('Đã tải tệp Excel tổng hợp (có cột Nguồn tệp).')
    } catch (e) {
      setMergeErr(e instanceof Error ? e.message : 'Không thể gộp tệp Excel')
    } finally {
      setMergeDownloading(false)
    }
  }

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap gap-2 border-b border-line pb-3">
        {[
          { id: 'diff' as const, label: 'So sánh 2 phiên bản (.xlsx)', icon: GitCompareArrows },
          { id: 'merge' as const, label: 'Gộp nhiều tệp cùng mẫu', icon: Layers },
          { id: 'aggregate' as const, label: 'Tổng hợp nhanh (Pivot)', icon: BarChart3 },
        ].map((t) => {
          const Icon = t.icon
          const active = mode === t.id
          return (
            <button
              key={t.id}
              type="button"
              onClick={() => setMode(t.id)}
              className={`inline-flex items-center gap-1.5 px-3.5 py-2 rounded-lg text-xs font-medium border transition-colors cursor-pointer ${
                active ? 'border-brand bg-brand text-white' : 'border-line bg-surface text-ink-muted hover:text-ink'
              }`}
            >
              <Icon className="w-3.5 h-3.5" />
              {t.label}
            </button>
          )
        })}
      </div>

      {toast && (
        <div className="rounded-xl border border-ok/35 bg-ok-soft px-4 py-2.5 text-xs font-medium text-ok flex items-center gap-2">
          <CheckCircle2 className="w-4 h-4 shrink-0" />
          <span>{toast}</span>
        </div>
      )}

      {mode === 'diff' && (
        <div className="space-y-5">
          <div className="rounded-xl border border-line bg-surface p-5 space-y-4">
            <div className="space-y-1">
              <h2 className="text-sm font-semibold text-ink">Đối chiếu từng dòng giữa 2 bản bảng tính</h2>
              <p className="text-xs text-ink-muted">
                Tự động phát hiện dòng thêm mới, đã xóa hoặc thay đổi giá trị (VD: báo cáo tháng trước vs tháng này, bản đơn vị gửi vs bản chốt).
              </p>
            </div>

            <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
              <label className="flex items-center gap-3 rounded-xl border-2 border-dashed border-line hover:border-ink/40 bg-canvas/60 p-4 cursor-pointer">
                <Upload className="w-5 h-5 text-ink-muted shrink-0" />
                <div className="min-w-0">
                  <div className="text-xs font-semibold text-ink truncate">
                    {baseFile ? baseFile.name : '1. Chọn bản gốc (.xlsx)'}
                  </div>
                  <div className="text-[11px] text-ink-subtle">Phiên bản cũ / bản tham chiếu</div>
                </div>
                <input
                  type="file"
                  accept=".xlsx,.csv,.tsv"
                  className="hidden"
                  onChange={(e) => setBaseFile(e.target.files?.[0] ?? null)}
                />
              </label>

              <label className="flex items-center gap-3 rounded-xl border-2 border-dashed border-line hover:border-ink/40 bg-canvas/60 p-4 cursor-pointer">
                <Upload className="w-5 h-5 text-brand shrink-0" />
                <div className="min-w-0">
                  <div className="text-xs font-semibold text-ink truncate">
                    {targetFile ? targetFile.name : '2. Chọn bản mới (.xlsx)'}
                  </div>
                  <div className="text-[11px] text-ink-subtle">Phiên bản mới cần đối chiếu</div>
                </div>
                <input
                  type="file"
                  accept=".xlsx,.csv,.tsv"
                  className="hidden"
                  onChange={(e) => setTargetFile(e.target.files?.[0] ?? null)}
                />
              </label>
            </div>

            <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
              <div>
                <label className="block text-[11px] text-ink-muted mb-1">Tên sheet (tùy chọn)</label>
                <input
                  value={diffSheet}
                  onChange={(e) => setDiffSheet(e.target.value)}
                  placeholder="Để trống = sheet đầu tiên"
                  className="w-full rounded-lg border border-line bg-canvas px-3 py-1.5 text-xs text-ink"
                />
              </div>
              <div>
                <label className="block text-[11px] text-ink-muted mb-1">Cột khóa đối chiếu (tùy chọn)</label>
                <input
                  value={keyCol}
                  onChange={(e) => setKeyCol(e.target.value)}
                  placeholder="VD: A hoặc B (tự dò)"
                  className="w-full rounded-lg border border-line bg-canvas px-3 py-1.5 text-xs text-ink font-mono"
                />
              </div>
              <div>
                <label className="block text-[11px] text-ink-muted mb-1">Cột số liệu so sánh (tùy chọn)</label>
                <input
                  value={valueCol}
                  onChange={(e) => setValueCol(e.target.value)}
                  placeholder="VD: D (tự dò)"
                  className="w-full rounded-lg border border-line bg-canvas px-3 py-1.5 text-xs text-ink font-mono"
                />
              </div>
            </div>

            {diffErr && <InlineAlert tone="danger">{diffErr}</InlineAlert>}

            <div className="flex justify-end">
              <Button
                variant="primary"
                size="md"
                loading={diffLoading}
                disabled={!baseFile || !targetFile}
                onClick={() => void handleRunDiff()}
              >
                <GitCompareArrows className="w-4 h-4" />
                {diffLoading ? 'Đang đối chiếu...' : 'Bắt đầu so sánh'}
              </Button>
            </div>
          </div>

          {diffReport && (
            <div className="space-y-4">
              <div className="rounded-xl border border-ok/30 bg-ok-soft px-4 py-2.5 text-xs text-ok flex flex-wrap items-center justify-between gap-2">
                <span>
                  Đã đối chiếu sheet <strong>{diffReport.base_sheet}</strong> ↔ <strong>{diffReport.target_sheet}</strong> · Cột khóa: <strong className="font-mono">{diffReport.key_col}</strong> · Cột số liệu: <strong className="font-mono">{diffReport.value_col}</strong>
                </span>
                <span className="tabular-nums font-medium">{diffReport.unchanged_count} dòng giữ nguyên</span>
              </div>

              <div className="grid grid-cols-2 lg:grid-cols-4 gap-3">
                <div className="rounded-xl border border-line bg-surface p-4">
                  <div className="text-xs text-ink-subtle">Thêm mới</div>
                  <div className="text-2xl font-semibold tabular-nums text-ok mt-1">{diffReport.added_count}</div>
                </div>
                <div className="rounded-xl border border-line bg-surface p-4">
                  <div className="text-xs text-ink-subtle">Đã xóa</div>
                  <div className="text-2xl font-semibold tabular-nums text-danger mt-1">{diffReport.removed_count}</div>
                </div>
                <div className="rounded-xl border border-line bg-surface p-4">
                  <div className="text-xs text-ink-subtle">Thay đổi</div>
                  <div className="text-2xl font-semibold tabular-nums text-warn mt-1">{diffReport.changed_count}</div>
                </div>
                <div className="rounded-xl border border-line bg-surface p-4">
                  <div className="text-xs text-ink-subtle">Chênh lệch tổng</div>
                  <div className="text-xl font-semibold font-mono tabular-nums text-ink mt-1 text-right">
                    {diffReport.total_delta > 0 ? '+' : ''}
                    {fmtNum(diffReport.total_delta)}
                  </div>
                </div>
              </div>

              <div className="rounded-xl border border-line bg-surface overflow-hidden">
                <div className="px-4 py-3 border-b border-line flex flex-wrap items-center justify-between gap-2">
                  <div className="inline-flex rounded-lg border border-line bg-canvas p-0.5 text-xs">
                    {(['all', 'changed', 'added', 'removed'] as const).map((k) => (
                      <button
                        key={k}
                        type="button"
                        onClick={() => setDiffFilter(k)}
                        className={`px-2.5 py-1 rounded-md font-medium cursor-pointer ${
                          diffFilter === k ? 'bg-surface text-ink border border-line' : 'text-ink-muted hover:text-ink'
                        }`}
                      >
                        {k === 'all'
                          ? `Tất cả (${diffReport.items.length})`
                          : k === 'changed'
                            ? `Thay đổi (${diffReport.changed_count})`
                            : k === 'added'
                              ? `Thêm mới (${diffReport.added_count})`
                              : `Đã xóa (${diffReport.removed_count})`}
                      </button>
                    ))}
                  </div>
                  <div className="flex flex-wrap items-center gap-2">
                    <Button variant="secondary" size="sm" disabled={!visibleDiffItems.length} onClick={handleExportDiffCsv}>
                      <Download className="w-3.5 h-3.5" /> Xuất CSV
                    </Button>
                    <Button
                      variant="secondary"
                      size="sm"
                      onClick={() => {
                        void copyToClipboard(diffReport.summary_text).then((ok) => {
                          if (ok) showToast('Đã copy tóm tắt đối chiếu — có thể dán vào Zalo/Email.')
                        })
                      }}
                    >
                      <Copy className="w-3.5 h-3.5" /> Copy tóm tắt
                    </Button>
                  </div>
                </div>

                {diffReport.items.length > 0 && (
                  <div className="px-4 py-2.5 border-b border-line bg-canvas/50">
                    <div className="relative max-w-sm">
                      <Search className="w-3.5 h-3.5 text-ink-subtle absolute left-2.5 top-1/2 -translate-y-1/2" />
                      <input
                        value={diffQuery}
                        onChange={(e) => setDiffQuery(e.target.value)}
                        placeholder="Tìm theo khóa / hạng mục hoặc giá trị..."
                        className="w-full rounded-lg border border-line bg-surface pl-8 pr-3 py-1.5 text-xs text-ink"
                      />
                    </div>
                  </div>
                )}

                {visibleDiffItems.length === 0 ? (
                  <div className="py-10 text-center text-xs text-ok flex flex-col items-center gap-2">
                    <CheckCircle2 className="w-6 h-6" />
                    <span>Không có chênh lệch nào trong bộ lọc hiện tại.</span>
                  </div>
                ) : (
                  <div className="overflow-x-auto">
                    <table className="w-full text-xs text-left border-collapse">
                      <thead className="bg-canvas text-ink-muted border-b border-line">
                        <tr>
                          <th className="px-4 py-2.5 font-medium whitespace-nowrap">Trạng thái</th>
                          <th className="px-3 py-2.5 font-medium sticky left-0 bg-canvas z-10">Khóa / Hạng mục</th>
                          <th className="px-3 py-2.5 font-medium text-right whitespace-nowrap">Bản gốc</th>
                          <th className="px-3 py-2.5 font-medium text-right whitespace-nowrap">Bản mới</th>
                          <th className="px-4 py-2.5 font-medium text-right whitespace-nowrap">Chênh lệch</th>
                        </tr>
                      </thead>
                      <tbody className="divide-y divide-line">
                        {visibleDiffItems.slice(0, 200).map((it, idx) => (
                          <tr key={`${it.key}-${idx}`} className="hover:bg-canvas/70">
                            <td className="px-4 py-2.5 whitespace-nowrap">
                              <span className={`px-2 py-0.5 rounded-md text-[11px] font-medium ${STATUS_META[it.status].cls}`}>
                                {STATUS_META[it.status].label}
                              </span>
                            </td>
                            <td className="px-3 py-2.5 font-medium text-ink sticky left-0 bg-surface z-10">{it.key}</td>
                            <td className="px-3 py-2.5 text-right font-mono tabular-nums text-ink-muted whitespace-nowrap">
                              {it.base_value || '—'}
                            </td>
                            <td className="px-3 py-2.5 text-right font-mono tabular-nums text-ink font-medium whitespace-nowrap">
                              {it.new_value || '—'}
                            </td>
                            <td
                              className={`px-4 py-2.5 text-right font-mono tabular-nums whitespace-nowrap ${
                                (it.delta ?? 0) > 0 ? 'text-ok' : (it.delta ?? 0) < 0 ? 'text-danger' : 'text-ink-subtle'
                              }`}
                            >
                              {it.has_numeric ? `${(it.delta ?? 0) > 0 ? '+' : ''}${fmtNum(it.delta ?? 0)}` : '—'}
                            </td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                )}
              </div>
            </div>
          )}
        </div>
      )}

      {mode === 'merge' && (
        <div className="space-y-5">
          <div className="rounded-xl border border-line bg-surface p-5 space-y-4">
            <div className="space-y-1">
              <h2 className="text-sm font-semibold text-ink">Gộp nhiều tệp Excel (.xlsx) cùng mẫu thành 1 bảng tổng hợp</h2>
              <p className="text-xs text-ink-muted">
                Tự động thêm cột <strong>Nguồn tệp</strong> để truy vết từng dòng, giữ nguyên số 0 đầu của mã/SĐT/MST và cảnh báo nếu có tệp lệch tiêu đề cột.
              </p>
            </div>

            <label className="flex flex-col items-center justify-center gap-2 rounded-xl border-2 border-dashed border-line hover:border-ink/40 bg-canvas/60 p-6 cursor-pointer text-center">
              <FileSpreadsheet className="w-6 h-6 text-brand" />
              <div className="text-xs font-semibold text-ink">
                Chọn nhiều tệp Excel (.xlsx) cùng lúc
              </div>
              <div className="text-[11px] text-ink-subtle">Có thể bấm chọn thêm nhiều lần để bổ sung vào danh sách gộp</div>
              <input
                type="file"
                accept=".xlsx,.csv,.tsv"
                multiple
                className="hidden"
                onChange={(e) => {
                  const list = Array.from(e.target.files ?? [])
                  if (list.length) {
                    setMergeFiles((prev) => [...prev, ...list])
                    setMergeSummary(null)
                  }
                  e.target.value = ''
                }}
              />
            </label>

            <div className="flex flex-wrap items-end justify-between gap-3">
              <div className="w-full sm:w-64">
                <label className="block text-[11px] text-ink-muted mb-1">Tên sheet cần gộp (tùy chọn)</label>
                <input
                  value={mergeSheet}
                  onChange={(e) => setMergeSheet(e.target.value)}
                  placeholder="Để trống = sheet đầu tiên"
                  className="w-full rounded-lg border border-line bg-canvas px-3 py-1.5 text-xs text-ink"
                />
              </div>
              <div className="flex flex-wrap items-center gap-2">
                {mergeFiles.length > 0 && (
                  <Button
                    variant="ghost"
                    size="sm"
                    onClick={() => {
                      setMergeFiles([])
                      setMergeSummary(null)
                    }}
                  >
                    Xóa danh sách
                  </Button>
                )}
                <Button variant="secondary" size="sm" loading={mergeLoading} disabled={!mergeFiles.length} onClick={() => void handlePreviewMerge()}>
                  Kiểm tra trước
                </Button>
                {onSendToAudit && (
                  <Button variant="secondary" size="sm" loading={mergeDownloading} disabled={!mergeFiles.length} onClick={() => void handleMergeAndAudit()}>
                    Gộp &amp; Kiểm toán ngay
                  </Button>
                )}
                <Button variant="primary" size="sm" loading={mergeDownloading} disabled={!mergeFiles.length} onClick={() => void handleDownloadMerge()}>
                  <Download className="w-3.5 h-3.5" /> Gộp &amp; tải (.xlsx)
                </Button>
              </div>
            </div>

            {mergeErr && <InlineAlert tone="danger">{mergeErr}</InlineAlert>}

            {mergeFiles.length > 0 && (
              <div className="border border-line rounded-lg divide-y divide-line bg-canvas/40">
                {mergeFiles.map((f, idx) => (
                  <div key={`${f.name}-${idx}`} className="px-3.5 py-2 flex items-center justify-between gap-2 text-xs">
                    <span className="truncate font-medium text-ink">{f.name}</span>
                    <div className="flex items-center gap-2 shrink-0">
                      <span className="text-[11px] text-ink-subtle tabular-nums">{(f.size / 1024).toFixed(1)} KB</span>
                      <button
                        type="button"
                        onClick={() => setMergeFiles((prev) => prev.filter((_, i) => i !== idx))}
                        className="text-ink-subtle hover:text-danger cursor-pointer"
                        aria-label="Gỡ tệp"
                      >
                        <Trash2 className="w-3.5 h-3.5" />
                      </button>
                    </div>
                  </div>
                ))}
              </div>
            )}
          </div>

          {mergeSummary && (
            <div className="rounded-xl border border-line bg-surface overflow-hidden">
              <div className="px-4 py-3 border-b border-line bg-canvas flex flex-wrap items-center justify-between gap-2">
                <span className="text-xs font-semibold text-ink tabular-nums">
                  Xem trước gộp: {mergeSummary.file_count} tệp · Tổng {fmtNum(mergeSummary.total_rows)} dòng dữ liệu
                </span>
                <span className="text-[11px] text-ink-subtle">Sheet đầu ra: {mergeSummary.target_sheet}</span>
              </div>
              <div className="overflow-x-auto">
                <table className="w-full text-xs text-left border-collapse">
                  <thead className="bg-canvas text-ink-muted border-b border-line">
                    <tr>
                      <th className="px-4 py-2 font-medium">Tệp nguồn</th>
                      <th className="px-3 py-2 font-medium">Sheet</th>
                      <th className="px-3 py-2 font-medium text-right">Số dòng</th>
                      <th className="px-4 py-2 font-medium text-right">Tiêu đề cột</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-line">
                    {mergeSummary.files.map((fs, i) => (
                      <tr key={i}>
                        <td className="px-4 py-2.5 font-medium text-ink">{fs.name}</td>
                        <td className="px-3 py-2.5 text-ink-muted">{fs.sheet}</td>
                        <td className="px-3 py-2.5 text-right font-mono tabular-nums text-ink">{fmtNum(fs.row_count)}</td>
                        <td className="px-4 py-2.5 text-right whitespace-nowrap">
                          {fs.header_mismatch ? (
                            <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded-md bg-warn-soft text-warn text-[11px] font-medium">
                              <AlertTriangle className="w-3 h-3" /> Lệch tiêu đề
                            </span>
                          ) : (
                            <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded-md bg-ok-soft text-ok text-[11px] font-medium">
                              <CheckCircle2 className="w-3 h-3" /> Khớp mẫu
                            </span>
                          )}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </div>
          )}
        </div>
      )}

      {mode === 'aggregate' && (
        <div className="space-y-5">
          <div className="rounded-xl border border-line bg-surface p-5 space-y-4">
            <div className="space-y-1">
              <h2 className="text-sm font-semibold text-ink">Tổng hợp nhanh theo nhóm (không cần tạo PivotTable)</h2>
              <p className="text-xs text-ink-muted">
                Tự gom nhóm theo phòng ban, khoản mục, dự án hoặc khách hàng — tính tổng, số dòng, tỷ trọng (%) và xuất tệp Excel có sẵn công thức SUM.
              </p>
            </div>

            <label className="flex items-center gap-3 rounded-xl border-2 border-dashed border-line hover:border-ink/40 bg-canvas/60 p-4 cursor-pointer">
              <Upload className="w-5 h-5 text-brand shrink-0" />
              <div className="min-w-0">
                <div className="text-xs font-semibold text-ink truncate">
                  {aggFile ? aggFile.name : 'Chọn tệp bảng tính (.xlsx / .csv / .tsv)'}
                </div>
                <div className="text-[11px] text-ink-subtle">Xử lý trong bộ nhớ, tự bỏ qua dòng Tổng cộng có sẵn</div>
              </div>
              <input
                type="file"
                accept=".xlsx,.csv,.tsv"
                className="hidden"
                onChange={(e) => {
                  setAggFile(e.target.files?.[0] ?? null)
                  setAggReport(null)
                }}
              />
            </label>

            <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
              <div>
                <label className="block text-[11px] text-ink-muted mb-1">Tên sheet (tùy chọn)</label>
                <input
                  value={aggSheet}
                  onChange={(e) => setAggSheet(e.target.value)}
                  placeholder="Để trống = sheet đầu tiên"
                  className="w-full rounded-lg border border-line bg-canvas px-3 py-1.5 text-xs text-ink"
                />
              </div>
              <div>
                <label className="block text-[11px] text-ink-muted mb-1">Cột gom nhóm (tùy chọn)</label>
                <input
                  value={aggGroupCol}
                  onChange={(e) => setAggGroupCol(e.target.value)}
                  placeholder="VD: A hoặc B (tự dò)"
                  className="w-full rounded-lg border border-line bg-canvas px-3 py-1.5 text-xs text-ink font-mono"
                />
              </div>
              <div>
                <label className="block text-[11px] text-ink-muted mb-1">Cột số liệu cộng (tùy chọn)</label>
                <input
                  value={aggValCol}
                  onChange={(e) => setAggValCol(e.target.value)}
                  placeholder="VD: D (tự dò)"
                  className="w-full rounded-lg border border-line bg-canvas px-3 py-1.5 text-xs text-ink font-mono"
                />
              </div>
            </div>

            {aggErr && <InlineAlert tone="danger">{aggErr}</InlineAlert>}

            <div className="flex flex-wrap justify-end gap-2">
              <Button
                variant="secondary"
                size="sm"
                loading={aggDownloading}
                disabled={!aggFile}
                onClick={() => {
                  if (!aggFile) return
                  setAggErr('')
                  setAggDownloading(true)
                  const form = new FormData()
                  form.append('file', aggFile)
                  if (aggSheet.trim()) form.append('sheet', aggSheet.trim())
                  if (aggGroupCol.trim()) form.append('group_col', aggGroupCol.trim())
                  if (aggValCol.trim()) form.append('value_col', aggValCol.trim())
                  void postSheetOpsAggregateDownload(cfg, form)
                    .then((blob) => {
                      const url = URL.createObjectURL(blob)
                      const a = document.createElement('a')
                      a.href = url
                      a.download = 'tong_hop_nhom.xlsx'
                      a.click()
                      URL.revokeObjectURL(url)
                      showToast('Đã tải tệp Excel tổng hợp (có sẵn công thức SUM).')
                    })
                    .catch((e) => setAggErr(e instanceof Error ? e.message : 'Không thể xuất tệp tổng hợp'))
                    .finally(() => setAggDownloading(false))
                }}
              >
                <Download className="w-3.5 h-3.5" /> Xuất Excel (có SUM)
              </Button>
              <Button
                variant="primary"
                size="sm"
                loading={aggLoading}
                disabled={!aggFile}
                onClick={() => {
                  if (!aggFile) return
                  setAggErr('')
                  setAggLoading(true)
                  const form = new FormData()
                  form.append('file', aggFile)
                  if (aggSheet.trim()) form.append('sheet', aggSheet.trim())
                  if (aggGroupCol.trim()) form.append('group_col', aggGroupCol.trim())
                  if (aggValCol.trim()) form.append('value_col', aggValCol.trim())
                  void postSheetOpsAggregatePreview(cfg, form)
                    .then((rep) => setAggReport(rep))
                    .catch((e) => setAggErr(e instanceof Error ? e.message : 'Không thể tổng hợp bảng tính'))
                    .finally(() => setAggLoading(false))
                }}
              >
                <BarChart3 className="w-3.5 h-3.5" /> Tổng hợp ngay
              </Button>
            </div>
          </div>

          {aggReport && (
            <div className="space-y-4">
              <div className="rounded-xl border border-ok/30 bg-ok-soft px-4 py-2.5 text-xs text-ok flex flex-wrap items-center justify-between gap-2">
                <span>
                  Đã tổng hợp sheet <strong>{aggReport.sheet}</strong> · Cột nhóm: <strong className="font-mono">{aggReport.group_col}</strong> · Cột cộng: <strong className="font-mono">{aggReport.value_col}</strong>
                </span>
                <span className="tabular-nums font-medium">{aggReport.group_count} nhóm · {fmtNum(aggReport.total_rows)} dòng</span>
              </div>

              <div className="rounded-xl border border-line bg-surface overflow-hidden">
                <div className="px-4 py-3 border-b border-line flex flex-wrap items-center justify-between gap-2">
                  <span className="text-xs font-semibold text-ink tabular-nums">
                    Tổng cộng: {fmtNum(aggReport.grand_total)}
                  </span>
                  <Button
                    variant="secondary"
                    size="sm"
                    onClick={() => {
                      void copyToClipboard(aggReport.summary_text).then((ok) => {
                        if (ok) showToast('Đã copy bảng tổng hợp — có thể dán vào Zalo/Email.')
                      })
                    }}
                  >
                    <Copy className="w-3.5 h-3.5" /> Copy tóm tắt
                  </Button>
                </div>
                <div className="overflow-x-auto">
                  <table className="w-full text-xs text-left border-collapse">
                    <thead className="bg-canvas text-ink-muted border-b border-line">
                      <tr>
                        <th className="px-4 py-2 font-medium w-10 text-right">STT</th>
                        <th className="px-3 py-2 font-medium sticky left-0 bg-canvas z-10">Nhóm phân loại</th>
                        <th className="px-3 py-2 font-medium text-right whitespace-nowrap">Số dòng</th>
                        <th className="px-3 py-2 font-medium text-right whitespace-nowrap">Tổng cộng</th>
                        <th className="px-4 py-2 font-medium text-right whitespace-nowrap">Tỷ trọng</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-line">
                      {aggReport.items.map((it, i) => (
                        <tr key={`${it.group}-${i}`} className="hover:bg-canvas/70">
                          <td className="px-4 py-2 font-mono tabular-nums text-right text-ink-subtle">{i + 1}</td>
                          <td className="px-3 py-2 font-medium text-ink sticky left-0 bg-surface z-10">{it.group}</td>
                          <td className="px-3 py-2 text-right font-mono tabular-nums text-ink-muted">{fmtNum(it.row_count)}</td>
                          <td className="px-3 py-2 text-right font-mono tabular-nums font-semibold text-ink">{fmtNum(it.total)}</td>
                          <td className="px-4 py-2 text-right font-mono tabular-nums text-ink-muted whitespace-nowrap">
                            {it.share_pct.toFixed(1)}%
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              </div>
            </div>
          )}
        </div>
      )}
    </div>
  )
}
