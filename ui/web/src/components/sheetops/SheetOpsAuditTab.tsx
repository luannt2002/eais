import {
  AlertTriangle,
  CheckCircle2,
  ChevronDown,
  ChevronRight,
  Copy,
  FileSpreadsheet,
  Link2,
  Play,
  ShieldAlert,
  ShieldCheck,
  Upload,
  Wand2,
} from 'lucide-react'
import { useState } from 'react'
import type { ClientConfig } from '../../api/client'
import {
  postSheetOpsAudit,
  postSheetOpsAutoFix,
  type SheetOpsAuditReport,
  type TenantWorkbenchConfig,
} from '../../api/sheetops'
import { Button } from '../ui/Button'
import { InlineAlert } from '../ui/InlineAlert'
import { SectionCard } from '../ui/SectionCard'
import { StatCard } from '../ui/StatCard'
import { copyToClipboard } from '../../lib/clipboard'

interface SheetOpsAuditTabProps {
  cfg: ClientConfig
  tenantCfg?: TenantWorkbenchConfig
}

const AUDIT_CAPABILITIES = [
  { title: 'Công thức & Dòng tổng', desc: 'Phát hiện dòng tổng gõ cứng, SUM/SUBTOTAL sót dòng, lỗi #REF!/#VALUE!/#DIV/0! và ô chưa lưu cache.' },
  { title: 'Bảo vệ mã & Số 0 đầu', desc: 'Chặn lỗi mã định danh hoặc số tài khoản bị chuyển sang dạng khoa học (E+12) hay mất số 0 đầu.' },
  { title: 'Số âm & Ngưỡng định mức', desc: 'Quét số âm trên sheet bảo vệ, vượt ngưỡng trần cột theo bộ luật và liên kết ngoài [1]...' },
  { title: 'Khóa ngoại & Lọc phạm vi', desc: 'Đối chiếu mã liên sheet theo tên cột và tự lọc đúng phạm vi trong bảng tính tổng hợp nhiều tab.' },
]

export function SheetOpsAuditTab({ cfg, tenantCfg }: SheetOpsAuditTabProps) {
  const [sourceKind, setSourceKind] = useState<'file' | 'url'>('file')
  const [primaryFile, setPrimaryFile] = useState<File | null>(null)
  const [primaryUrl, setPrimaryUrl] = useState('')
  const [showCompare, setShowCompare] = useState(false)
  const [secondaryFile, setSecondaryFile] = useState<File | null>(null)
  const [secondaryUrl, setSecondaryUrl] = useState('')
  const [severityView, setSeverityView] = useState<'all' | 'error' | 'warning'>('all')
  const [auditing, setAuditing] = useState(false)
  const [fixing, setFixing] = useState(false)
  const [errMsg, setErrMsg] = useState('')
  const [report, setReport] = useState<SheetOpsAuditReport | null>(null)
  const [copied, setCopied] = useState(false)

  const hasInput = sourceKind === 'file' ? Boolean(primaryFile) : Boolean(primaryUrl.trim())
  const canRun = hasInput && !auditing

  async function handleRunAudit() {
    if (!canRun) return
    setErrMsg('')
    setAuditing(true)
    try {
      const form = new FormData()
      if (sourceKind === 'file' && primaryFile) form.append('file', primaryFile)
      else form.append('sheet_url', primaryUrl.trim())

      if (showCompare) {
        if (secondaryFile) form.append('secondary_file', secondaryFile)
        else if (secondaryUrl.trim()) form.append('secondary_sheet_url', secondaryUrl.trim())
      }

      setReport(await postSheetOpsAudit(cfg, form))
      setSeverityView('all')
    } catch (e) {
      setErrMsg(e instanceof Error ? e.message : 'Không thể kiểm toán bảng tính')
    } finally {
      setAuditing(false)
    }
  }

  async function handleAutoFix() {
    if (!primaryFile && !primaryUrl.trim()) return
    setErrMsg('')
    setFixing(true)
    try {
      const form = new FormData()
      if (sourceKind === 'file' && primaryFile) form.append('file', primaryFile)
      else form.append('sheet_url', primaryUrl.trim())
      const blob = await postSheetOpsAutoFix(cfg, form)
      const url = URL.createObjectURL(blob)
      const a = document.createElement('a')
      a.href = url
      a.download = primaryFile ? primaryFile.name.replace(/\.xlsx$/i, '') + '_da_sua.xlsx' : 'sheetops_da_sua.xlsx'
      a.click()
      URL.revokeObjectURL(url)
    } catch (e) {
      setErrMsg(e instanceof Error ? e.message : 'Không thể tự sửa lỗi bảng tính')
    } finally {
      setFixing(false)
    }
  }

  const visibleFindings = (report?.findings ?? []).filter((f) =>
    severityView === 'all' ? true : f.severity === severityView,
  )

  return (
    <div className="grid grid-cols-1 xl:grid-cols-12 gap-5 items-start">
      <div className="xl:col-span-4 space-y-4">
        <SectionCard title="Nguồn dữ liệu kiểm toán">
          <div className="space-y-4">
            <div className="grid grid-cols-2 p-1 rounded-control bg-surface-muted border border-line text-xs font-medium">
              <button
                type="button"
                onClick={() => setSourceKind('file')}
                className={`py-1.5 rounded-sm flex items-center justify-center gap-1.5 transition-colors ${
                  sourceKind === 'file' ? 'bg-surface text-ink shadow-xs' : 'text-ink-muted hover:text-ink'
                }`}
              >
                <Upload className="w-3.5 h-3.5" /> Tải file Excel
              </button>
              <button
                type="button"
                onClick={() => setSourceKind('url')}
                className={`py-1.5 rounded-sm flex items-center justify-center gap-1.5 transition-colors ${
                  sourceKind === 'url' ? 'bg-surface text-ink shadow-xs' : 'text-ink-muted hover:text-ink'
                }`}
              >
                <Link2 className="w-3.5 h-3.5" /> Google Sheets
              </button>
            </div>

            {sourceKind === 'file' ? (
              <label className="flex flex-col items-center justify-center gap-2 border-2 border-dashed border-line hover:border-brand/50 rounded-card p-5 cursor-pointer bg-surface-muted/20 hover:bg-surface-muted/40 transition-colors text-center">
                <div className="h-10 w-10 rounded-full bg-accent-soft text-accent flex items-center justify-center">
                  <FileSpreadsheet className="w-5 h-5" />
                </div>
                <div className="text-sm font-medium text-ink max-w-full truncate px-2">
                  {primaryFile ? primaryFile.name : 'Chọn file Excel (.xlsx)'}
                </div>
                <div className="text-xs text-ink-subtle">
                  {primaryFile ? `${(primaryFile.size / 1024).toFixed(1)} KB · Sẵn sàng` : 'Xử lý trong bộ nhớ, không lưu file gốc'}
                </div>
                <input
                  type="file"
                  accept=".xlsx"
                  className="hidden"
                  onChange={(e) => setPrimaryFile(e.target.files?.[0] ?? null)}
                />
              </label>
            ) : (
              <div className="space-y-1.5">
                <label className="block text-xs font-medium text-ink-muted">Đường dẫn bảng tính Google Sheets</label>
                <div className="relative">
                  <Link2 className="w-4 h-4 text-ink-subtle absolute left-3 top-1/2 -translate-y-1/2" />
                  <input
                    type="url"
                    value={primaryUrl}
                    onChange={(e) => setPrimaryUrl(e.target.value)}
                    placeholder="https://docs.google.com/spreadsheets/d/..."
                    className="w-full rounded-control border border-line bg-surface pl-9 pr-3 py-2 text-xs text-ink"
                  />
                </div>
                <p className="text-[11px] text-ink-subtle">Chỉ đọc (Read-Only), không ghi đè bảng tính chung.</p>
                {(tenantCfg?.reference_sources?.length ?? 0) > 0 && (
                  <div className="pt-1">
                    <label className="block text-[11px] font-medium text-ink-muted mb-1">Chọn nhanh bảng tính đã ghim</label>
                    <select
                      value={tenantCfg?.reference_sources?.some((s) => s.url === primaryUrl) ? primaryUrl : ''}
                      onChange={(e) => {
                        if (e.target.value) setPrimaryUrl(e.target.value)
                      }}
                      className="w-full rounded-control border border-line bg-surface px-2.5 py-1.5 text-xs text-ink"
                    >
                      <option value="">-- Chọn từ {tenantCfg?.reference_sources?.length} nguồn đã lưu --</option>
                      {tenantCfg?.reference_sources?.filter((s) => s.url).map((s, idx) => (
                        <option key={idx} value={s.url}>
                          {s.name || s.url}
                        </option>
                      ))}
                    </select>
                  </div>
                )}
              </div>
            )}

            <div className="space-y-2.5 pt-2 border-t border-line">
              <div className="rounded-control bg-surface-muted/40 border border-line px-3 py-2 text-xs text-ink-muted flex items-start gap-2 leading-relaxed">
                <ShieldCheck className="w-4 h-4 text-ok shrink-0 mt-0.5" />
                <span>
                  Tự nhận diện bộ luật phù hợp
                  {tenantCfg?.default_sheet_filter ? (
                    <> & tự lọc phạm vi <strong className="text-ink">{tenantCfg.default_sheet_filter}</strong></>
                  ) : null}
                  .
                </span>
              </div>

              <button
                type="button"
                onClick={() => setShowCompare((v) => !v)}
                className="inline-flex items-center gap-1 text-xs font-medium text-accent hover:underline"
              >
                {showCompare ? <ChevronDown className="w-3.5 h-3.5" /> : <ChevronRight className="w-3.5 h-3.5" />}
                Đối chiếu chéo với bảng thứ 2 (tùy chọn)
              </button>

              {showCompare && (
                <div className="rounded-control border border-line bg-surface-muted/30 p-3 space-y-2.5">
                  <label className="flex items-center gap-2 text-xs text-ink cursor-pointer hover:text-brand">
                    <Upload className="w-3.5 h-3.5 shrink-0" />
                    <span className="truncate">{secondaryFile ? secondaryFile.name : 'Chọn file đối chiếu (.xlsx)'}</span>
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
                    className="w-full rounded-control border border-line bg-surface px-2.5 py-1.5 text-xs text-ink"
                  />
                </div>
              )}
            </div>

            {errMsg && <InlineAlert tone="danger">{errMsg}</InlineAlert>}

            <Button variant="brand" className="w-full justify-center" disabled={!canRun} onClick={() => void handleRunAudit()}>
              <Play className="w-4 h-4" />
              {auditing ? 'Đang quét & kiểm toán...' : 'Bắt đầu kiểm toán'}
            </Button>
          </div>
        </SectionCard>
      </div>

      <div className="xl:col-span-8 space-y-4 min-w-0">
        {!report ? (
          <SectionCard title="Phạm vi kiểm toán tự động (100% quy tắc xác định)">
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              {AUDIT_CAPABILITIES.map((cap) => (
                <div key={cap.title} className="rounded-control border border-line bg-surface-muted/25 p-3.5 space-y-1">
                  <div className="text-xs font-semibold text-ink flex items-center gap-1.5">
                    <ShieldCheck className="w-3.5 h-3.5 text-ok shrink-0" />
                    {cap.title}
                  </div>
                  <p className="text-xs text-ink-muted leading-relaxed">{cap.desc}</p>
                </div>
              ))}
            </div>
            <p className="text-xs text-ink-subtle mt-4">
              Chọn file Excel hoặc dán link Google Sheets ở cột bên trái rồi bấm <strong>Bắt đầu kiểm toán</strong>. Mọi lỗi sẽ hiển thị kèm đúng tọa độ <span className="font-mono">Sheet!Ô</span> để kiểm chứng ngay.
            </p>
          </SectionCard>
        ) : (
          <>
            <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
              <StatCard
                label="Trạng thái"
                value={report.ok ? 'Đạt chuẩn' : 'Cần sửa'}
                sublabel={
                  report.scanned_sheets?.length
                    ? `Quét ${report.scanned_sheets.length}/${report.total_sheets ?? report.scanned_sheets.length} sheet`
                    : 'Hoàn tất kiểm toán'
                }
                tone={report.ok ? 'success' : 'danger'}
                icon={report.ok ? CheckCircle2 : ShieldAlert}
              />
              <StatCard
                label="Lỗi cần sửa"
                value={report.error_count}
                sublabel="Cần khắc phục trước khi nộp"
                tone={report.error_count > 0 ? 'danger' : 'neutral'}
                icon={ShieldAlert}
              />
              <StatCard
                label="Cảnh báo"
                value={report.warning_count}
                sublabel="Nên rà soát lại"
                tone={report.warning_count > 0 ? 'warning' : 'neutral'}
                icon={AlertTriangle}
              />
            </div>

            <SectionCard
              title={
                report.matched_rule_label || report.matched_rule
                  ? `Kết quả · ${report.matched_rule_label || report.matched_rule}`
                  : 'Chi tiết phát hiện'
              }
            >
              <div className="space-y-3">
                <div className="flex flex-wrap items-center justify-between gap-2 pb-2 border-b border-line">
                  <div className="inline-flex rounded-control border border-line bg-surface-muted p-0.5 text-xs">
                    {(['all', 'error', 'warning'] as const).map((k) => (
                      <button
                        key={k}
                        type="button"
                        onClick={() => setSeverityView(k)}
                        className={`px-2.5 py-1 rounded-sm font-medium ${
                          severityView === k ? 'bg-surface text-ink shadow-xs' : 'text-ink-muted hover:text-ink'
                        }`}
                      >
                        {k === 'all'
                          ? `Tất cả (${report.findings.length})`
                          : k === 'error'
                            ? `Lỗi (${report.error_count})`
                            : `Cảnh báo (${report.warning_count})`}
                      </button>
                    ))}
                  </div>
                  <div className="flex flex-wrap items-center gap-2">
                    {!report.ok && (
                      <Button variant="primary" size="sm" disabled={fixing} onClick={() => void handleAutoFix()}>
                        <Wand2 className="w-3.5 h-3.5" />
                        {fixing ? 'Đang sửa...' : 'Tự sửa & tải (.xlsx)'}
                      </Button>
                    )}
                    <Button
                      variant="secondary"
                      size="sm"
                      onClick={() => {
                        void copyToClipboard(report.summary_text).then((ok) => {
                          if (ok) {
                            setCopied(true)
                            setTimeout(() => setCopied(false), 1800)
                          }
                        })
                      }}
                    >
                      <Copy className="w-3.5 h-3.5" />
                      {copied ? 'Đã copy!' : 'Copy gửi Zalo'}
                    </Button>
                  </div>
                </div>

                {visibleFindings.length === 0 ? (
                  <div className="py-8 text-center text-sm text-ok flex flex-col items-center gap-2">
                    <CheckCircle2 className="w-7 h-7" />
                    <span>Không có mục nào trong bộ lọc này.</span>
                  </div>
                ) : (
                  <div className="max-h-[480px] overflow-y-auto border border-line rounded-control">
                    <table className="w-full text-xs text-left table-fixed">
                      <thead className="bg-surface-muted text-ink-muted border-b border-line sticky top-0 z-10">
                        <tr>
                          <th className="px-3 py-2 w-24">Mức độ</th>
                          <th className="px-3 py-2 w-40">Vị trí ô</th>
                          <th className="px-3 py-2">Chi tiết lỗi & Giá trị</th>
                        </tr>
                      </thead>
                      <tbody className="divide-y divide-line">
                        {visibleFindings.map((fd, i) => (
                          <tr key={`${fd.sheet}-${fd.cell}-${i}`} className="hover:bg-surface-muted/30 align-top">
                            <td className="px-3 py-2.5">
                              <span
                                className={`inline-block px-1.5 py-0.5 rounded text-[10px] font-semibold uppercase ${
                                  fd.severity === 'error' ? 'bg-danger-soft text-danger' : 'bg-warn-soft text-warn'
                                }`}
                              >
                                {fd.severity === 'error' ? 'Lỗi' : 'Cảnh báo'}
                              </span>
                            </td>
                            <td className="px-3 py-2.5">
                              <div className="font-mono font-semibold text-accent">{fd.cell}</div>
                              <div className="text-[11px] text-ink-subtle truncate" title={fd.sheet}>{fd.sheet}</div>
                            </td>
                            <td className="px-3 py-2.5 text-ink leading-relaxed break-words">
                              <div>{fd.message}</div>
                              {fd.actual && (
                                <span className="mt-1 inline-block font-mono text-[11px] px-1.5 py-0.5 rounded bg-surface-muted text-ink-muted">
                                  Giá trị: {fd.actual}
                                </span>
                              )}
                            </td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                )}
              </div>
            </SectionCard>
          </>
        )}
      </div>
    </div>
  )
}
