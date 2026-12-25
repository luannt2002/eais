import {
  AlertTriangle,
  CheckCircle2,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  Copy,
  Download,
  FileSpreadsheet,
  Link2,
  Play,
  Search,
  ShieldAlert,
  ShieldCheck,
  Upload,
  Wand2,
  X,
} from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import type { ClientConfig } from '../../api/client'
import {
  postSheetOpsAudit,
  postSheetOpsAutoFix,
  postSheetOpsAutoFixPreview,
  recordSheetOpsRun,
  type AutoFixChangeItem,
  type SheetOpsAuditReport,
  type TenantWorkbenchConfig,
} from '../../api/sheetops'
import { copyToClipboard } from '../../lib/clipboard'
import { Button } from '../ui/Button'
import { InlineAlert } from '../ui/InlineAlert'
import { pushRecentAudit } from './SheetOpsVaultView'

interface SheetOpsAuditTabProps {
  cfg: ClientConfig
  tenantKey?: string
  tenantCfg?: TenantWorkbenchConfig
  ruleProfiles?: string[]
  ruleLabels?: Record<string, string>
  prefillSourceKind?: 'file' | 'url'
  prefillFile?: File | null
  prefillUrl?: string
  prefillAssetName?: string
  prefillNonce?: number
  onSendToSolve?: (file: File) => void
}

const PAGE_SIZE = 25

const ERROR_CODE_LABELS: Record<string, string> = {
  HARDCODED_TOTAL: 'Gõ cứng dòng tổng',
  UNCACHED_FORMULA_VALUE: 'Ô công thức chưa lưu giá trị',
  SUM_RANGE_GAP: 'Công thức SUM sót dòng',
  EXTERNAL_LINK: 'Dính liên kết file ngoài',
  SCIENTIFIC_NOTATION_CORRUPTION: 'Lỗi định dạng số khoa học (E+12)',
  NUMERIC_CODE_COLUMN: 'Mất số 0 đầu / sai kiểu văn bản',
  NEGATIVE_VALUE: 'Phát sinh số âm bất hợp lệ',
  CROSS_SHEET_FK_MISSING: 'Lệch khóa đối chiếu liên sheet',
  THRESHOLD_EXCEEDED: 'Vượt ngưỡng định mức cho phép',
  CROSS_FILE_MISMATCH: 'Lệch tổng giữa 2 bảng đối chiếu',
  CROSS_SHEET_TOTAL_MISMATCH: 'Lệch tổng giữa sheet chi tiết & tổng hợp',
  FORMULA_ERROR: 'Lỗi tính toán công thức (#VALUE/#REF)',
  MISSING_REQUIRED_VALUE: 'Thiếu dữ liệu bắt buộc',
  DUPLICATE_KEY: 'Trùng lặp giá trị cột khóa',
  PII_COLUMN_WARNING: 'Cảnh báo cột chứa dữ liệu nhạy cảm (PII)',
  NUMBER_STORED_AS_TEXT: 'Số lưu dạng văn bản (SUM có thể bỏ sót)',
}

const AUTOFIX_ACTION_LABELS: Record<string, string> = {
  STRIP_EXTERNAL_LINK: 'Gỡ liên kết file ngoài',
  EXPAND_SUM_RANGE: 'Mở rộng vùng SUM bị sót dòng',
  ENFORCE_TEXT_FORMAT: 'Định dạng văn bản (giữ số 0 đầu)',
  SCALE_THRESHOLD_VALUE: 'Quy đổi đơn vị theo ngưỡng chuẩn',
  SCALE_PAIRED_VALUE: 'Quy đổi cột số liệu đi kèm',
}

function getVietnameseErrorLabel(code: string, severity: string): string {
  if (ERROR_CODE_LABELS[code]) return ERROR_CODE_LABELS[code]
  return severity === 'error' ? 'Lỗi chặn bắt buộc' : 'Cảnh báo cần rà soát'
}

function prettyRuleName(name: string) {
  return name.replace(/\.json$/i, '').replace(/_/g, ' ')
}

export function SheetOpsAuditTab({
  cfg,
  tenantKey = 'default',
  tenantCfg,
  ruleProfiles = [],
  ruleLabels = {},
  prefillSourceKind,
  prefillFile,
  prefillUrl,
  prefillAssetName = '',
  prefillNonce = 0,
  onSendToSolve,
}: SheetOpsAuditTabProps) {
  const [sourceKind, setSourceKind] = useState<'file' | 'url'>(prefillSourceKind || 'file')
  const [primaryFile, setPrimaryFile] = useState<File | null>(null)
  const [activeAssetName, setActiveAssetName] = useState('')
  const [dragActive, setDragActive] = useState(false)
  const [primaryUrl, setPrimaryUrl] = useState('')
  const [pinnedSearch, setPinnedSearch] = useState('')
  const [showCompare, setShowCompare] = useState(false)
  const [secondaryFile, setSecondaryFile] = useState<File | null>(null)
  const [secondaryUrl, setSecondaryUrl] = useState('')
  const [severityView, setSeverityView] = useState<'all' | 'error' | 'warning'>('all')
  const [findingQuery, setFindingQuery] = useState('')
  const [codeFilter, setCodeFilter] = useState('all')
  const [page, setPage] = useState(1)
  const [auditing, setAuditing] = useState(false)
  const [fixing, setFixing] = useState(false)
  const [previewingFix, setPreviewingFix] = useState(false)
  const [fixPreview, setFixPreview] = useState<AutoFixChangeItem[] | null>(null)
  const [errMsg, setErrMsg] = useState('')
  const [toastMsg, setToastMsg] = useState('')
  const [report, setReport] = useState<SheetOpsAuditReport | null>(null)
  const [copiedCell, setCopiedCell] = useState('')

  useEffect(() => {
    if (prefillNonce <= 0) return
    if (prefillAssetName?.trim()) {
      setSourceKind('file')
      setPrimaryFile(null)
      setActiveAssetName(prefillAssetName.trim())
      void runAuditWith('file', null, '', prefillAssetName.trim())
    } else if (prefillFile) {
      setSourceKind('file')
      setActiveAssetName('')
      setPrimaryFile(prefillFile)
      void runAuditWith('file', prefillFile, '')
    } else if (prefillUrl?.trim()) {
      setSourceKind('url')
      setActiveAssetName('')
      setPrimaryUrl(prefillUrl.trim())
      void runAuditWith('url', null, prefillUrl.trim())
    } else if (prefillSourceKind) {
      setSourceKind(prefillSourceKind)
    }
  }, [prefillNonce])

  const pinnedSources = useMemo(
    () => (tenantCfg?.reference_sources ?? []).filter((s) => Boolean(s.url?.trim())),
    [tenantCfg?.reference_sources],
  )

  const filteredPinned = useMemo(() => {
    const q = pinnedSearch.trim().toLowerCase()
    if (!q) return pinnedSources
    return pinnedSources.filter((s) => s.name.toLowerCase().includes(q) || s.url.toLowerCase().includes(q))
  }, [pinnedSearch, pinnedSources])

  const hasInput = sourceKind === 'file' ? Boolean(primaryFile || activeAssetName) : Boolean(primaryUrl.trim())
  const canRun = hasInput && !auditing

  function showToast(msg: string) {
    setToastMsg(msg)
    setTimeout(() => setToastMsg(''), 2200)
  }

  async function runAuditWith(kind: 'file' | 'url', fileArg: File | null, urlArg: string, assetArg = '') {
    setErrMsg('')
    setAuditing(true)
    try {
      const form = new FormData()
      if (kind === 'file' && fileArg) form.append('file', fileArg)
      else if (kind === 'file' && assetArg) form.append('asset_name', assetArg)
      else form.append('sheet_url', urlArg.trim())

      if (showCompare) {
        if (secondaryFile) form.append('secondary_file', secondaryFile)
        else if (secondaryUrl.trim()) form.append('secondary_sheet_url', secondaryUrl.trim())
      }

      const res = await postSheetOpsAudit(cfg, form)
      setReport(res)
      setFixPreview(null)
      setSeverityView('all')
      setFindingQuery('')
      setCodeFilter('all')
      setPage(1)
      const matchedSource = kind === 'url' ? pinnedSources.find((s) => s.url === urlArg.trim()) : undefined
      const title =
        kind === 'file'
          ? fileArg?.name || assetArg || 'Tệp Excel'
          : matchedSource?.name || res.matched_rule_label || urlArg.trim()
      pushRecentAudit(tenantKey, {
        id: `${kind}:${kind === 'file' ? fileArg?.name || assetArg : urlArg.trim()}`,
        title,
        sourceType: kind,
        url: kind === 'url' ? urlArg.trim() : undefined,
        ok: res.ok,
        errorCount: res.error_count,
        warningCount: res.warning_count,
        checkedAt: new Date().toLocaleTimeString('vi-VN', { hour: '2-digit', minute: '2-digit' }),
      })
      void recordSheetOpsRun(cfg, {
        id: `audit-${Date.now().toString(36)}`,
        action: 'audit',
        source_name: title,
        file_sha256: res.file_sha256,
        ok: res.ok,
        error_count: res.error_count,
        warning_count: res.warning_count,
      })
    } catch (e) {
      setErrMsg(e instanceof Error ? e.message : 'Không thể kiểm toán bảng tính')
    } finally {
      setAuditing(false)
    }
  }

  async function handlePreviewAutoFix() {
    if (!primaryFile && !activeAssetName && !primaryUrl.trim()) return
    setErrMsg('')
    setPreviewingFix(true)
    try {
      const form = new FormData()
      if (sourceKind === 'file' && primaryFile) form.append('file', primaryFile)
      else if (sourceKind === 'file' && activeAssetName) form.append('asset_name', activeAssetName)
      else form.append('sheet_url', primaryUrl.trim())
      const res = await postSheetOpsAutoFixPreview(cfg, form)
      setFixPreview(res.changes ?? [])
      if ((res.changes ?? []).length === 0) {
        showToast('Không có ô nào có thể tự sửa tự động — cần kiểm tra thủ công.')
      }
    } catch (e) {
      setErrMsg(e instanceof Error ? e.message : 'Không thể xem trước danh sách sửa tự động')
    } finally {
      setPreviewingFix(false)
    }
  }

  async function handleAutoFix() {
    if (!primaryFile && !activeAssetName && !primaryUrl.trim()) return
    setErrMsg('')
    setFixing(true)
    try {
      const form = new FormData()
      if (sourceKind === 'file' && primaryFile) form.append('file', primaryFile)
      else if (sourceKind === 'file' && activeAssetName) form.append('asset_name', activeAssetName)
      else form.append('sheet_url', primaryUrl.trim())
      const blob = await postSheetOpsAutoFix(cfg, form)
      const url = URL.createObjectURL(blob)
      const a = document.createElement('a')
      a.href = url
      const baseName = primaryFile?.name || activeAssetName
      a.download = baseName ? baseName.replace(/\.xlsx$/i, '') + '_da_sua.xlsx' : 'sheetops_da_sua.xlsx'
      a.click()
      URL.revokeObjectURL(url)
      showToast('Đã tải tệp Excel đã sửa lỗi tự động.')
    } catch (e) {
      setErrMsg(e instanceof Error ? e.message : 'Không thể tự sửa lỗi bảng tính')
    } finally {
      setFixing(false)
    }
  }

  const availableCodes = useMemo(() => {
    const counts = new Map<string, { label: string; count: number }>()
    for (const fd of report?.findings ?? []) {
      const prev = counts.get(fd.code)
      if (prev) prev.count += 1
      else counts.set(fd.code, { label: getVietnameseErrorLabel(fd.code, fd.severity), count: 1 })
    }
    return Array.from(counts.entries()).map(([code, meta]) => ({ code, ...meta }))
  }, [report?.findings])

  const visibleFindings = useMemo(() => {
    const q = findingQuery.trim().toLowerCase()
    return (report?.findings ?? []).filter((f) => {
      if (severityView !== 'all' && f.severity !== severityView) return false
      if (codeFilter !== 'all' && f.code !== codeFilter) return false
      if (!q) return true
      return (
        `${f.sheet}!${f.cell}`.toLowerCase().includes(q) ||
        f.message.toLowerCase().includes(q) ||
        getVietnameseErrorLabel(f.code, f.severity).toLowerCase().includes(q) ||
        (f.actual ?? '').toLowerCase().includes(q)
      )
    })
  }, [report?.findings, severityView, codeFilter, findingQuery])

  function handleExportCsv() {
    if (!visibleFindings.length) return
    const escapeCsv = (val: string) => `"${val.replace(/"/g, '""')}"`
    const header = ['STT', 'Mức độ', 'Sheet', 'Ô', 'Loại lỗi', 'Mô tả & Cách sửa', 'Giá trị hiện tại']
    const rows = visibleFindings.map((fd, idx) => [
      String(idx + 1),
      fd.severity === 'error' ? 'Lỗi chặn' : 'Cảnh báo',
      fd.sheet,
      fd.cell,
      getVietnameseErrorLabel(fd.code, fd.severity),
      fd.message,
      fd.actual || '',
    ])
    const csv = '\uFEFF' + [header, ...rows].map((r) => r.map(escapeCsv).join(',')).join('\r\n')
    const blob = new Blob([csv], { type: 'text/csv;charset=utf-8;' })
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    const baseName = primaryFile?.name || activeAssetName
    a.download = baseName ? baseName.replace(/\.xlsx$/i, '') + '_bao_cao_loi.csv' : 'bao_cao_kiem_toan.csv'
    a.click()
    URL.revokeObjectURL(url)
    showToast(`Đã xuất ${visibleFindings.length} dòng báo cáo ra tệp CSV (mở trực tiếp bằng Excel).`)
  }

  const totalPages = Math.max(1, Math.ceil(visibleFindings.length / PAGE_SIZE))
  const safePage = Math.min(page, totalPages)
  const pagedFindings = visibleFindings.slice((safePage - 1) * PAGE_SIZE, safePage * PAGE_SIZE)

  const leftColCls = report ? 'lg:col-span-4' : 'lg:col-span-5'
  const rightColCls = report ? 'lg:col-span-8' : 'lg:col-span-7'

  return (
    <div className="grid grid-cols-1 lg:grid-cols-12 gap-5 items-start">
      <div className={`${leftColCls} space-y-4 min-w-0`}>
        <div className="rounded-xl border border-line bg-surface p-5 space-y-4">
          <div className="flex items-center justify-between gap-2">
            <h2 className="text-sm font-semibold text-ink">Nguồn dữ liệu cần kiểm toán</h2>
            <span className="text-[11px] px-2 py-0.5 rounded-md bg-ok-soft text-ok font-medium">
              Chỉ đọc (Read-Only)
            </span>
          </div>

          <div className="grid grid-cols-2 p-1 rounded-lg bg-canvas border border-line text-xs font-medium">
            <button
              type="button"
              onClick={() => setSourceKind('file')}
              className={`py-1.5 rounded-md flex items-center justify-center gap-1.5 transition-colors cursor-pointer ${
                sourceKind === 'file' ? 'bg-surface text-ink border border-line' : 'text-ink-muted hover:text-ink'
              }`}
            >
              <Upload className="w-3.5 h-3.5" /> Tải file Excel (.xlsx)
            </button>
            <button
              type="button"
              onClick={() => setSourceKind('url')}
              className={`py-1.5 rounded-md flex items-center justify-center gap-1.5 transition-colors cursor-pointer ${
                sourceKind === 'url' ? 'bg-surface text-ink border border-line' : 'text-ink-muted hover:text-ink'
              }`}
            >
              <Link2 className="w-3.5 h-3.5" /> Google Sheets / Drive
            </button>
          </div>

          {sourceKind === 'file' ? (
            <div className="space-y-2.5">
              <label
                onDragOver={(e) => {
                  e.preventDefault()
                  setDragActive(true)
                }}
                onDragLeave={() => setDragActive(false)}
                onDrop={(e) => {
                  e.preventDefault()
                  setDragActive(false)
                  const dropped = e.dataTransfer.files?.[0]
                  if (dropped && /\.(xlsx|csv|tsv)$/i.test(dropped.name)) {
                    setPrimaryFile(dropped)
                  }
                }}
                className={`flex flex-col items-center justify-center gap-2 border-2 border-dashed rounded-xl p-6 cursor-pointer transition-colors text-center ${
                  dragActive
                    ? 'border-brand bg-accent-soft/40'
                    : 'border-line hover:border-ink/40 bg-canvas/60'
                }`}
              >
                <div className="h-10 w-10 rounded-xl bg-surface border border-line text-ink flex items-center justify-center">
                  <FileSpreadsheet className="w-5 h-5" />
                </div>
                  <div className="text-sm font-medium text-ink max-w-full truncate px-2">
                  {primaryFile ? primaryFile.name : activeAssetName ? `Kho tài liệu: ${activeAssetName}` : 'Kéo thả hoặc bấm chọn Excel (.xlsx) / CSV'}
                </div>
                <div className="text-xs text-ink-subtle tabular-nums">
                  {primaryFile
                    ? `${(primaryFile.size / 1024).toFixed(1)} KB · Sẵn sàng kiểm toán`
                    : activeAssetName
                      ? 'Đang nạp trực tiếp từ Kho tài liệu đơn vị'
                      : 'Xử lý trong bộ nhớ, không lưu trữ tệp gốc'}
                </div>
                <input
                  type="file"
                  accept=".xlsx,.csv,.tsv"
                  className="hidden"
                  onChange={(e) => {
                    setPrimaryFile(e.target.files?.[0] ?? null)
                    setActiveAssetName('')
                  }}
                />
              </label>
              {primaryFile && (
                <div className="flex justify-end">
                  <button
                    type="button"
                    onClick={() => setPrimaryFile(null)}
                    className="inline-flex items-center gap-1 text-xs text-ink-subtle hover:text-danger cursor-pointer"
                  >
                    <X className="w-3.5 h-3.5" /> Xóa tệp đã chọn
                  </button>
                </div>
              )}
            </div>
          ) : (
            <div className="space-y-3">
              <div>
                <label className="block text-xs font-medium text-ink-muted mb-1">Đường dẫn bảng tính Google Sheets</label>
                <div className="relative">
                  <Link2 className="w-4 h-4 text-ink-subtle absolute left-3 top-1/2 -translate-y-1/2" />
                  <input
                    type="url"
                    value={primaryUrl}
                    onChange={(e) => setPrimaryUrl(e.target.value)}
                    placeholder="https://docs.google.com/spreadsheets/d/..."
                    className="w-full rounded-lg border border-line bg-canvas pl-9 pr-3 py-2 text-xs text-ink focus:border-ink focus:bg-surface focus:outline-none"
                  />
                </div>
              </div>
            </div>
          )}

          {errMsg && <InlineAlert tone="danger">{errMsg}</InlineAlert>}

          <Button
            variant="primary"
            size="md"
            loading={auditing}
            className="w-full justify-center"
            disabled={!canRun}
            onClick={() => void runAuditWith(sourceKind, primaryFile, primaryUrl, activeAssetName)}
          >
            {!auditing && <Play className="w-4 h-4" />}
            {auditing ? 'Đang quét công thức & kiểm toán...' : 'Bắt đầu kiểm toán'}
          </Button>

          {sourceKind === 'url' && pinnedSources.length > 0 && (
            <div className="space-y-2 pt-3 border-t border-line">
              <div className="flex items-center justify-between gap-2">
                <span className="text-xs font-medium text-ink">Bảng tính đã ghim ({pinnedSources.length})</span>
                <span className="text-[11px] text-ink-subtle">Bấm 1 chạm để kiểm toán</span>
              </div>
              <div className="relative">
                <Search className="w-3.5 h-3.5 text-ink-subtle absolute left-2.5 top-1/2 -translate-y-1/2" />
                <input
                  value={pinnedSearch}
                  onChange={(e) => setPinnedSearch(e.target.value)}
                  placeholder="Lọc nhanh theo tên bảng tính..."
                  className="w-full rounded-lg border border-line bg-canvas pl-8 pr-3 py-1.5 text-xs text-ink focus:border-ink focus:bg-surface focus:outline-none"
                />
              </div>
              <div className="grid grid-cols-1 gap-1.5">
                {filteredPinned.slice(0, 6).map((src, idx) => {
                  const active = primaryUrl === src.url
                  return (
                    <button
                      key={idx}
                      type="button"
                      disabled={auditing}
                      onClick={() => {
                        setPrimaryUrl(src.url)
                        void runAuditWith('url', null, src.url)
                      }}
                      className={`w-full text-left px-3 py-2 rounded-lg border text-xs flex items-center justify-between gap-2 transition-colors cursor-pointer ${
                        active
                          ? 'border-brand bg-accent-soft/50 text-ink font-medium'
                          : 'border-line bg-canvas/50 hover:border-ink/40 text-ink'
                      }`}
                    >
                      <span className="truncate">{src.name}</span>
                      <span className="text-[10px] px-1.5 py-0.5 rounded bg-surface border border-line text-ink-subtle shrink-0">
                        Chỉ đọc
                      </span>
                    </button>
                  )
                })}
                {filteredPinned.length > 6 && (
                  <div className="text-[11px] text-ink-subtle text-center pt-0.5">
                    Đang hiện 6/{filteredPinned.length} nguồn — xem đủ ở mục Kho tài liệu &amp; Nguồn dữ liệu.
                  </div>
                )}
              </div>
            </div>
          )}

          <div className="rounded-lg border border-line bg-canvas p-3 space-y-2.5">
            <div className="text-xs text-ink-muted flex items-start gap-2 leading-relaxed">
              <ShieldCheck className="w-4 h-4 text-ok shrink-0 mt-0.5" />
              <span>
                Tự nhận diện đúng bộ luật kiểm toán
                {tenantCfg?.default_sheet_filter ? (
                  <> và tự lọc phạm vi <strong className="text-ink">{tenantCfg.default_sheet_filter}</strong></>
                ) : null}
                .
              </span>
            </div>

            <button
              type="button"
              onClick={() => setShowCompare((v) => !v)}
              className="inline-flex items-center gap-1 text-xs font-medium text-ink hover:underline cursor-pointer"
            >
              {showCompare ? <ChevronDown className="w-3.5 h-3.5" /> : <ChevronRight className="w-3.5 h-3.5" />}
              Đối chiếu chéo với bảng thứ 2 (tùy chọn)
            </button>

            {showCompare && (
              <div className="rounded-lg border border-line bg-surface p-3 space-y-2">
                <label className="flex items-center gap-2 text-xs text-ink cursor-pointer hover:text-brand">
                  <Upload className="w-3.5 h-3.5 shrink-0" />
                  <span className="truncate">{secondaryFile ? secondaryFile.name : 'Chọn tệp đối chiếu (.xlsx)'}</span>
                  <input
                    type="file"
                    accept=".xlsx"
                    className="hidden"
                    onChange={(e) => {
                      const f = e.target.files?.[0] ?? null
                      setSecondaryFile(f)
                      if (f) setSecondaryUrl('')
                    }}
                  />
                </label>
                <input
                  type="url"
                  value={secondaryUrl}
                  onChange={(e) => {
                    setSecondaryUrl(e.target.value)
                    if (e.target.value.trim()) setSecondaryFile(null)
                  }}
                  placeholder="Hoặc dán link Google Sheet tổng hợp..."
                  className="w-full rounded-lg border border-line bg-canvas px-2.5 py-1.5 text-xs text-ink"
                />
              </div>
            )}
          </div>
        </div>
      </div>

      <div className={`${rightColCls} space-y-4 min-w-0`}>
        {toastMsg && (
          <div className="rounded-xl border border-ok/30 bg-ok-soft px-4 py-2.5 text-xs font-medium text-ok flex items-center gap-2">
            <CheckCircle2 className="w-4 h-4 shrink-0" />
            <span>{toastMsg}</span>
          </div>
        )}

        {!report ? (
          <div className="rounded-xl border border-line bg-surface p-6 space-y-6">
            <div className="space-y-1">
              <h2 className="text-base font-semibold text-ink">Quy trình kiểm toán xác định 3 bước</h2>
              <p className="text-xs text-ink-muted">
                Kiểm tra 100% bằng công thức và quy tắc cứng — không dùng AI đoán số, chỉ rõ từng tọa độ ô cần sửa.
              </p>
            </div>

            <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
              {[
                { step: '01', title: 'Nạp tệp hoặc Link', desc: 'Kéo thả file .xlsx từ đơn vị gửi hoặc chọn 1 trong các Google Sheets đã ghim.' },
                { step: '02', title: 'Đèn giao thông Fail-Closed', desc: 'Tự quét dòng tổng gõ cứng, SUM sót dòng, link ngoài [1]..., số âm và lỗi E+12.' },
                { step: '03', title: 'Tự sửa hoặc gửi Zalo', desc: 'Bấm Copy báo lỗi trả đơn vị trong 5 giây hoặc tải ngay bản .xlsx đã sửa tự động.' },
              ].map((s) => (
                <div key={s.step} className="rounded-xl border border-line bg-canvas p-4 space-y-1.5">
                  <div className="text-[11px] font-mono font-semibold text-ink-subtle">BƯỚC {s.step}</div>
                  <div className="text-xs font-semibold text-ink">{s.title}</div>
                  <p className="text-xs text-ink-muted leading-relaxed">{s.desc}</p>
                </div>
              ))}
            </div>

            {ruleProfiles.length > 0 && (
              <div className="pt-4 border-t border-line space-y-2">
                <div className="text-xs font-medium text-ink">
                  Bộ luật kiểm toán đang kích hoạt tự động ({ruleProfiles.length})
                </div>
                <div className="flex flex-wrap gap-1.5">
                  {ruleProfiles.map((name) => (
                    <span
                      key={name}
                      className="inline-flex items-center gap-1 px-2.5 py-1 rounded-lg border border-line bg-canvas text-xs text-ink-muted"
                    >
                      <ShieldCheck className="w-3 h-3 text-ok shrink-0" />
                      {ruleLabels[name] || prettyRuleName(name)}
                    </span>
                  ))}
                </div>
              </div>
            )}
          </div>
        ) : (
          <>
            <div
              className={`rounded-xl border p-4 flex flex-col sm:flex-row sm:items-center justify-between gap-3 ${
                report.ok
                  ? 'border-ok/35 bg-ok-soft text-ok'
                  : 'border-danger/35 bg-danger-soft text-danger'
              }`}
            >
              <div className="flex items-start gap-3">
                {report.ok ? (
                  <CheckCircle2 className="w-5 h-5 shrink-0 mt-0.5" />
                ) : (
                  <ShieldAlert className="w-5 h-5 shrink-0 mt-0.5" />
                )}
                <div>
                  <div className="text-sm font-semibold">
                    {report.ok
                      ? 'ĐẠT CHUẨN — Sẵn sàng nộp hoặc trình ký'
                      : `CHẶN NỘP — Phát hiện ${report.error_count} lỗi bắt buộc cần khắc phục`}
                  </div>
                  <div className="text-xs opacity-90 mt-0.5">
                    {report.matched_rule_label || report.matched_rule
                      ? `Bộ luật áp dụng: ${report.matched_rule_label || report.matched_rule}`
                      : 'Kiểm toán chuẩn chung'}
                    {report.scanned_sheets?.length
                      ? ` · Đã kiểm tra ${report.scanned_sheets.length}/${report.total_sheets ?? report.scanned_sheets.length} sheet`
                      : ''}
                  </div>
                </div>
              </div>
              <div className="flex flex-wrap items-center gap-2 shrink-0">
                {primaryFile && onSendToSolve && (
                  <Button variant="secondary" size="sm" onClick={() => onSendToSolve(primaryFile)}>
                    Đưa sang Cân đối
                  </Button>
                )}
                {!report.ok && (
                  <>
                    <Button variant="secondary" size="sm" loading={previewingFix} onClick={() => void handlePreviewAutoFix()}>
                      Xem trước sửa
                    </Button>
                    <Button variant="primary" size="sm" loading={fixing} onClick={() => void handleAutoFix()}>
                      <Wand2 className="w-3.5 h-3.5" />
                      Tự sửa &amp; tải (.xlsx)
                    </Button>
                  </>
                )}
              </div>
            </div>

            {fixPreview && fixPreview.length > 0 && (
              <div className="rounded-xl border border-line bg-surface overflow-hidden">
                <div className="px-4 py-2.5 border-b border-line bg-canvas flex items-center justify-between gap-2">
                  <span className="text-xs font-semibold text-ink tabular-nums">
                    Xem trước thay đổi tự động ({fixPreview.length} ô sẽ được sửa)
                  </span>
                  <button
                    type="button"
                    onClick={() => setFixPreview(null)}
                    className="text-xs text-ink-subtle hover:text-ink cursor-pointer"
                  >
                    Đóng
                  </button>
                </div>
                <div className="overflow-x-auto">
                  <table className="w-full text-xs text-left border-collapse">
                    <thead className="bg-canvas text-ink-muted border-b border-line">
                      <tr>
                        <th className="px-4 py-2 font-medium whitespace-nowrap">Sheet!Ô</th>
                        <th className="px-3 py-2 font-medium whitespace-nowrap">Hành động</th>
                        <th className="px-3 py-2 font-medium">Trước</th>
                        <th className="px-4 py-2 font-medium">Sau</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-line">
                      {fixPreview.slice(0, 50).map((ch, i) => (
                        <tr key={`${ch.sheet}!${ch.cell}-${i}`}>
                          <td className="px-4 py-2 font-mono text-[11px] font-semibold text-ink whitespace-nowrap">
                            {ch.sheet}!{ch.cell}
                          </td>
                          <td className="px-3 py-2 text-ink-muted whitespace-nowrap">
                            {AUTOFIX_ACTION_LABELS[ch.action] || 'Chuẩn hóa ô'}
                          </td>
                          <td className="px-3 py-2 font-mono text-[11px] text-danger break-all">{ch.before || '—'}</td>
                          <td className="px-4 py-2 font-mono text-[11px] text-ok break-all">{ch.after || '—'}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              </div>
            )}

            <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
              <div className="rounded-xl border border-line bg-surface p-4">
                <div className="text-xs text-ink-subtle">Lỗi đỏ (Chặn nộp)</div>
                <div className={`text-2xl font-semibold tabular-nums mt-1 ${report.error_count > 0 ? 'text-danger' : 'text-ink'}`}>
                  {report.error_count}
                </div>
              </div>
              <div className="rounded-xl border border-line bg-surface p-4">
                <div className="text-xs text-ink-subtle">Cảnh báo vàng</div>
                <div className={`text-2xl font-semibold tabular-nums mt-1 ${report.warning_count > 0 ? 'text-warn' : 'text-ink'}`}>
                  {report.warning_count}
                </div>
              </div>
              <div className="rounded-xl border border-line bg-surface p-4">
                <div className="text-xs text-ink-subtle">Phạm vi đã kiểm tra</div>
                <div className="text-2xl font-semibold tabular-nums mt-1 text-ink">
                  {report.scanned_sheets?.length ?? 1}
                  <span className="text-xs font-normal text-ink-subtle ml-1">
                    / {report.total_sheets ?? report.scanned_sheets?.length ?? 1} sheet
                  </span>
                </div>
              </div>
            </div>

            <div className="rounded-xl border border-line bg-surface overflow-hidden">
              <div className="px-4 py-3 border-b border-line bg-surface flex flex-wrap items-center justify-between gap-2">
                <div className="inline-flex rounded-lg border border-line bg-canvas p-0.5 text-xs">
                  {(['all', 'error', 'warning'] as const).map((k) => (
                    <button
                      key={k}
                      type="button"
                      onClick={() => {
                        setSeverityView(k)
                        setPage(1)
                      }}
                      className={`px-2.5 py-1 rounded-md font-medium cursor-pointer ${
                        severityView === k ? 'bg-surface text-ink border border-line' : 'text-ink-muted hover:text-ink'
                      }`}
                    >
                      {k === 'all'
                        ? `Tất cả (${report.findings.length})`
                        : k === 'error'
                          ? `Lỗi đỏ (${report.error_count})`
                          : `Cảnh báo (${report.warning_count})`}
                    </button>
                  ))}
                </div>
                <div className="flex flex-wrap items-center gap-2">
                  {visibleFindings.length > 0 && (
                    <Button variant="secondary" size="sm" onClick={handleExportCsv}>
                      <Download className="w-3.5 h-3.5" />
                      Xuất CSV (Excel)
                    </Button>
                  )}
                  <Button
                    variant="secondary"
                    size="sm"
                    onClick={() => {
                      void copyToClipboard(report.summary_text).then((ok) => {
                        if (ok) showToast('Đã copy danh sách lỗi — có thể dán thẳng vào Zalo hoặc Email.')
                      })
                    }}
                  >
                    <Copy className="w-3.5 h-3.5" />
                    Copy báo lỗi gửi Zalo
                  </Button>
                </div>
              </div>

              {report.findings.length > 0 && (
                <div className="px-4 py-2.5 border-b border-line bg-canvas/50 flex flex-wrap items-center gap-2">
                  <div className="relative flex-1 min-w-[200px] max-w-sm">
                    <Search className="w-3.5 h-3.5 text-ink-subtle absolute left-2.5 top-1/2 -translate-y-1/2" />
                    <input
                      value={findingQuery}
                      onChange={(e) => {
                        setFindingQuery(e.target.value)
                        setPage(1)
                      }}
                      placeholder="Lọc theo tên sheet, ô (VD: E12) hoặc mô tả lỗi..."
                      className="w-full rounded-lg border border-line bg-surface pl-8 pr-3 py-1.5 text-xs text-ink focus:border-ink focus:outline-none"
                    />
                  </div>
                  {availableCodes.length > 1 && (
                    <select
                      value={codeFilter}
                      onChange={(e) => {
                        setCodeFilter(e.target.value)
                        setPage(1)
                      }}
                      className="rounded-lg border border-line bg-surface px-2.5 py-1.5 text-xs text-ink focus:border-ink focus:outline-none"
                    >
                      <option value="all">Tất cả loại lỗi ({report.findings.length})</option>
                      {availableCodes.map((c) => (
                        <option key={c.code} value={c.code}>
                          {c.label} ({c.count})
                        </option>
                      ))}
                    </select>
                  )}
                  {(findingQuery.trim() || codeFilter !== 'all') && (
                    <button
                      type="button"
                      onClick={() => {
                        setFindingQuery('')
                        setCodeFilter('all')
                        setPage(1)
                      }}
                      className="text-xs text-ink-muted hover:text-ink underline cursor-pointer"
                    >
                      Xóa bộ lọc
                    </button>
                  )}
                </div>
              )}

              {pagedFindings.length === 0 ? (
                <div className="py-10 text-center text-sm text-ok flex flex-col items-center gap-2">
                  <CheckCircle2 className="w-7 h-7" />
                  <span>Không có phát hiện nào trong bộ lọc này.</span>
                </div>
              ) : (
                <div className="overflow-x-auto">
                  <table className="w-full text-xs text-left border-collapse">
                    <thead className="bg-canvas text-ink-muted border-b border-line">
                      <tr>
                        <th className="px-4 py-2.5 font-medium whitespace-nowrap sticky left-0 bg-canvas z-10">Tọa độ (Sheet!Ô)</th>
                        <th className="px-3 py-2.5 font-medium whitespace-nowrap">Loại lỗi</th>
                        <th className="px-3 py-2.5 font-medium min-w-[260px]">Mô tả &amp; Cách sửa</th>
                        <th className="px-4 py-2.5 font-medium text-right whitespace-nowrap">Giá trị hiện tại</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-line">
                      {pagedFindings.map((fd, i) => {
                        const coord = `${fd.sheet}!${fd.cell}`
                        return (
                          <tr key={`${coord}-${i}`} className="hover:bg-canvas/70 align-top">
                            <td className="px-4 py-3 sticky left-0 bg-surface z-10 whitespace-nowrap">
                              <button
                                type="button"
                                title="Bấm để copy tọa độ ô"
                                onClick={() => {
                                  void copyToClipboard(coord).then((ok) => {
                                    if (ok) {
                                      setCopiedCell(coord)
                                      setTimeout(() => setCopiedCell(''), 1400)
                                    }
                                  })
                                }}
                                className="inline-flex items-center gap-1.5 font-mono text-[11px] font-semibold px-2 py-0.5 rounded-md border border-line bg-canvas hover:border-ink text-ink cursor-pointer"
                              >
                                <span>{fd.cell}</span>
                                <Copy className="w-3 h-3 text-ink-subtle" />
                              </button>
                              <div className="text-[11px] text-ink-subtle mt-1 max-w-[160px] truncate" title={fd.sheet}>
                                {copiedCell === coord ? 'Đã copy tọa độ!' : fd.sheet}
                              </div>
                            </td>
                            <td className="px-3 py-3 whitespace-nowrap">
                              <span
                                className={`inline-flex items-center gap-1 px-2 py-0.5 rounded-md text-[11px] font-medium ${
                                  fd.severity === 'error'
                                    ? 'bg-danger-soft text-danger'
                                    : 'bg-warn-soft text-warn'
                                }`}
                              >
                                {fd.severity === 'error' ? <ShieldAlert className="w-3 h-3" /> : <AlertTriangle className="w-3 h-3" />}
                                {fd.severity === 'error' ? 'Lỗi chặn' : 'Cảnh báo'}
                              </span>
                              <div className="text-[11px] text-ink-muted mt-1">{getVietnameseErrorLabel(fd.code, fd.severity)}</div>
                            </td>
                            <td className="px-3 py-3 text-ink leading-relaxed">{fd.message}</td>
                            <td className="px-4 py-3 text-right font-mono tabular-nums text-ink-muted whitespace-nowrap">
                              {fd.actual || '—'}
                            </td>
                          </tr>
                        )
                      })}
                    </tbody>
                  </table>
                </div>
              )}

              {totalPages > 1 && (
                <div className="px-4 py-2.5 border-t border-line bg-canvas flex items-center justify-between text-xs text-ink-muted">
                  <span className="tabular-nums">
                    Trang {safePage} / {totalPages} ({visibleFindings.length} mục)
                  </span>
                  <div className="flex items-center gap-1.5">
                    <Button variant="secondary" size="sm" disabled={safePage <= 1} onClick={() => setPage((p) => Math.max(1, p - 1))}>
                      <ChevronLeft className="w-3.5 h-3.5" /> Trước
                    </Button>
                    <Button variant="secondary" size="sm" disabled={safePage >= totalPages} onClick={() => setPage((p) => Math.min(totalPages, p + 1))}>
                      Sau <ChevronRight className="w-3.5 h-3.5" />
                    </Button>
                  </div>
                </div>
              )}
            </div>
          </>
        )}
      </div>
    </div>
  )
}
