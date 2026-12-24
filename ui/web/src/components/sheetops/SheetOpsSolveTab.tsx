import { Calculator, CheckCircle2, Download, FileArchive, Link2, Lock, Play, Plus, Scale, Trash2, Unlock, Upload } from 'lucide-react'
import { useState } from 'react'
import type { ClientConfig } from '../../api/client'
import {
  type AllocationMemberInput,
  type BalanceLineInput,
  postSheetOpsExport,
  postSheetOpsParseLines,
  postSheetOpsPatchXlsx,
  postSheetOpsSolve,
  type SheetOpsSolveResp,
  type TenantWorkbenchConfig,
} from '../../api/sheetops'
import { Button } from '../ui/Button'
import { InlineAlert } from '../ui/InlineAlert'
import { SectionCard } from '../ui/SectionCard'
import { StatCard } from '../ui/StatCard'

interface SheetOpsSolveTabProps {
  cfg: ClientConfig
  tenantCfg?: TenantWorkbenchConfig
  docxTemplates: string[]
}

function fmtNumber(n: number) {
  return new Intl.NumberFormat('vi-VN').format(n)
}

function prettyTemplate(name: string): string {
  return name.replace(/\.docx$/i, '').replace(/_/g, ' ')
}

export function SheetOpsSolveTab({ cfg, tenantCfg, docxTemplates }: SheetOpsSolveTabProps) {
  const weightOptions = tenantCfg?.weight_options ?? [{ value: '1.0', label: '1.0' }]
  const roundingStep = tenantCfg?.rounding_step || 1000

  const [mode, setMode] = useState<'locked_balance' | 'reverse_allocation'>('locked_balance')
  const [sourceXlsx, setSourceXlsx] = useState<File | null>(null)
  const [sheetUrl, setSheetUrl] = useState('')
  const [sourceSheet, setSourceSheet] = useState('')
  const [parsing, setParsing] = useState(false)
  const [patching, setPatching] = useState(false)
  const [solving, setSolving] = useState(false)
  const [exporting, setExporting] = useState(false)
  const [errMsg, setErrMsg] = useState('')
  const [targetTotal, setTargetTotal] = useState('')
  const [lines, setLines] = useState<BalanceLineInput[]>([])
  const [budgetCap, setBudgetCap] = useState('')
  const [members, setMembers] = useState<AllocationMemberInput[]>([])
  const [submitApproval, setSubmitApproval] = useState(false)
  const [solveResp, setSolveResp] = useState<SheetOpsSolveResp | null>(null)
  const [docxTemplate, setDocxTemplate] = useState('')
  const [exportTitle, setExportTitle] = useState('')

  async function handleImportSource(file?: File, url?: string) {
    setErrMsg('')
    setParsing(true)
    if (file) {
      setSourceXlsx(file)
      setSheetUrl('')
    }
    try {
      const form = new FormData()
      if (file) form.append('file', file)
      else if (url?.trim()) form.append('sheet_url', url.trim())
      else return
      const parsed = await postSheetOpsParseLines(cfg, form)
      setSourceSheet(parsed.sheet)
      if (mode === 'locked_balance') {
        setLines(parsed.lines)
        setTargetTotal(String(parsed.total_sum))
      } else {
        const defaultW = weightOptions[0]?.value || '1.0'
        setMembers(
          parsed.lines.map((ln) => ({
            id: ln.id,
            name: ln.name,
            weight: defaultW,
            period1_base: tenantCfg?.period1_base || '1',
            period1_mult: tenantCfg?.period1_mult || '1',
            period2_base: tenantCfg?.period2_base || '0',
            period2_mult: tenantCfg?.period2_mult || '0',
            excluded: false,
          })),
        )
        if (!budgetCap) setBudgetCap(String(parsed.total_sum))
      }
      setSolveResp(null)
    } catch (e) {
      setErrMsg(e instanceof Error ? e.message : 'Không đọc được dữ liệu từ bảng tính')
    } finally {
      setParsing(false)
    }
  }

  async function handleRunSolve() {
    setErrMsg('')
    setSolving(true)
    try {
      const req =
        mode === 'locked_balance'
          ? {
              mode: 'locked_balance' as const,
              balance: { target_total: Number(targetTotal) || 0, round_step: roundingStep, lines },
              submit_approval: submitApproval,
              approval_title: `Cân đối phương án tổng ${fmtNumber(Number(targetTotal) || 0)}`,
            }
          : {
              mode: 'reverse_allocation' as const,
              allocation: { budget_cap: Number(budgetCap) || 0, round_step: roundingStep, members },
              submit_approval: submitApproval,
              approval_title: `Phân bổ trần kinh phí ${fmtNumber(Number(budgetCap) || 0)}`,
            }
      setSolveResp(await postSheetOpsSolve(cfg, req))
    } catch (e) {
      setErrMsg(e instanceof Error ? e.message : 'Lỗi chạy bộ tính toán')
    } finally {
      setSolving(false)
    }
  }

  async function handleDownloadPatched() {
    if (!sourceXlsx || !solveResp?.result.diff_rows) return
    setErrMsg('')
    setPatching(true)
    try {
      const patches: Record<string, number> = {}
      solveResp.result.diff_rows.forEach((row) => {
        const line = lines.find((x) => x.id === row.id)
        if (line?.cell_ref) patches[line.cell_ref] = row.after
      })
      const form = new FormData()
      form.append('file', sourceXlsx)
      form.append('sheet', sourceSheet)
      form.append('patches_json', JSON.stringify(patches))
      const blob = await postSheetOpsPatchXlsx(cfg, form)
      const url = URL.createObjectURL(blob)
      const a = document.createElement('a')
      a.href = url
      a.download = sourceXlsx.name.replace(/\.xlsx$/i, '') + '_cap_nhat.xlsx'
      a.click()
      URL.revokeObjectURL(url)
    } catch (e) {
      setErrMsg(e instanceof Error ? e.message : 'Lỗi ghi đè vào tệp Excel gốc')
    } finally {
      setPatching(false)
    }
  }

  async function handleExportZip() {
    if (!solveResp) return
    setErrMsg('')
    setExporting(true)
    try {
      const lockedTotal = solveResp.result.after_total ?? solveResp.result.total_allocated ?? 0
      const effectiveTitle = exportTitle.trim() || tenantCfg?.default_export_title || 'ho_so_xuat'
      const rows: string[][] =
        solveResp.result.diff_rows?.map((r) => [r.id, r.name, String(r.before), String(r.after), String(r.delta)]) ??
        solveResp.result.items?.map((it) => [it.id, it.name, it.raw_share, String(it.allocated), '0']) ??
        []
      const docCode = (docxTemplate && tenantCfg?.template_doc_codes?.[docxTemplate]) || ''
      const blob = await postSheetOpsExport(cfg, {
        title: effectiveTitle,
        sheet_name: 'KetQua',
        headers: ['Mã', 'Nội dung', 'Trước / Gốc', 'Sau / Duyệt', 'Chênh lệch'],
        text_col_index: [0],
        rows,
        docx_template: docxTemplate || undefined,
        placeholders: {
          title: effectiveTitle,
          doc_code: docCode,
          total_after: fmtNumber(lockedTotal),
        },
        table_rows:
          solveResp.result.diff_rows?.map((r, i) => ({
            stt: String(i + 1),
            name: r.name,
            before: fmtNumber(r.before),
            after: fmtNumber(r.after),
            delta: fmtNumber(r.delta),
          })) ??
          solveResp.result.items?.map((it, i) => ({
            stt: String(i + 1),
            name: it.name,
            before: it.excluded ? 'Loại trừ' : it.raw_share,
            after: fmtNumber(it.allocated),
            delta: '0',
          })),
        include_pdf: true,
      })
      const url = URL.createObjectURL(blob)
      const a = document.createElement('a')
      a.href = url
      a.download = `${effectiveTitle}.zip`
      a.click()
      URL.revokeObjectURL(url)
    } catch (e) {
      setErrMsg(e instanceof Error ? e.message : 'Lỗi xuất bộ hồ sơ')
    } finally {
      setExporting(false)
    }
  }

  return (
    <div className="grid grid-cols-1 xl:grid-cols-12 gap-5 items-start">
      <div className="xl:col-span-7 space-y-4 min-w-0">
        <SectionCard
          title="Bước 1 & 2 · Nạp bảng tính và chọn phương án"
          actions={
            <div className="inline-flex rounded-control border border-line bg-surface-muted p-0.5 text-xs font-medium">
              <button
                type="button"
                onClick={() => {
                  setMode('locked_balance')
                  setSolveResp(null)
                }}
                className={`px-2.5 py-1 rounded-sm ${mode === 'locked_balance' ? 'bg-surface text-ink shadow-xs' : 'text-ink-muted'}`}
              >
                Cân đối khóa dòng
              </button>
              <button
                type="button"
                onClick={() => {
                  setMode('reverse_allocation')
                  setSolveResp(null)
                }}
                className={`px-2.5 py-1 rounded-sm ${mode === 'reverse_allocation' ? 'bg-surface text-ink shadow-xs' : 'text-ink-muted'}`}
              >
                Chia quỹ theo trần
              </button>
            </div>
          }
        >
          <div className="space-y-4">
            {errMsg && <InlineAlert tone="danger">{errMsg}</InlineAlert>}

            <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5 p-3 rounded-control bg-surface-muted/30 border border-line">
              <label className="flex items-center gap-2 border border-dashed border-line rounded-control px-3 py-2 cursor-pointer hover:bg-surface text-xs bg-surface">
                <Upload className="w-3.5 h-3.5 text-accent shrink-0" />
                <span className="truncate font-medium text-ink">
                  {parsing ? 'Đang đọc...' : sourceXlsx ? `${sourceXlsx.name} (${sourceSheet})` : 'Nạp danh sách từ file Excel (.xlsx)'}
                </span>
                <input
                  type="file"
                  accept=".xlsx"
                  className="hidden"
                  onChange={(e) => {
                    const f = e.target.files?.[0]
                    if (f) void handleImportSource(f)
                  }}
                />
              </label>
              <div className="flex gap-1.5">
                <div className="relative flex-1">
                  <Link2 className="w-3.5 h-3.5 text-ink-subtle absolute left-2.5 top-1/2 -translate-y-1/2" />
                  <input
                    type="url"
                    value={sheetUrl}
                    onChange={(e) => setSheetUrl(e.target.value)}
                    placeholder="Hoặc link Google Sheets..."
                    className="w-full rounded-control border border-line bg-surface pl-8 pr-2 py-2 text-xs text-ink"
                  />
                </div>
                <Button variant="secondary" size="sm" disabled={!sheetUrl.trim() || parsing} onClick={() => void handleImportSource(undefined, sheetUrl)}>
                  Nạp
                </Button>
              </div>
            </div>

            {mode === 'locked_balance' ? (
              <div className="space-y-3">
                <div className="flex flex-wrap items-end justify-between gap-3">
                  <div className="max-w-xs flex-1">
                    <label className="block text-xs font-medium text-ink-muted mb-1">Tổng mục tiêu cần cân đối</label>
                    <input
                      type="number"
                      value={targetTotal}
                      onChange={(e) => setTargetTotal(e.target.value)}
                      placeholder="Nhập tổng mục tiêu..."
                      className="w-full rounded-control border border-line bg-surface px-3 py-2 text-sm text-ink font-mono tabular-nums"
                    />
                  </div>
                  <Button
                    variant="secondary"
                    size="sm"
                    onClick={() => setLines((p) => [...p, { id: `m${p.length + 1}`, name: `Hạng mục ${p.length + 1}`, current: 0, locked: false, min_value: 0 }])}
                  >
                    <Plus className="w-3.5 h-3.5" /> Thêm dòng
                  </Button>
                </div>
                {lines.length === 0 ? (
                  <div className="py-8 text-center text-xs text-ink-subtle border border-dashed border-line rounded-control">
                    Nạp file Excel (.xlsx) ở trên để tự động lấy toàn bộ các dòng và tọa độ ô cần cân đối.
                  </div>
                ) : (
                  <div className="space-y-1.5 max-h-[340px] overflow-y-auto pr-1">
                    {lines.map((ln, idx) => (
                      <div key={ln.id} className="flex flex-wrap items-center gap-2 p-2 rounded-control border border-line bg-surface-muted/20">
                        <button
                          type="button"
                          onClick={() => setLines((p) => p.map((x, i) => (i === idx ? { ...x, locked: !x.locked } : x)))}
                          className={`px-2 py-1 rounded text-xs font-medium inline-flex items-center gap-1 ${ln.locked ? 'bg-accent-soft text-accent' : 'bg-surface border border-line text-ink-muted'}`}
                        >
                          {ln.locked ? <Lock className="w-3 h-3" /> : <Unlock className="w-3 h-3" />}
                          {ln.locked ? 'Khóa' : 'Mở'}
                        </button>
                        <input
                          type="text"
                          value={ln.name}
                          onChange={(e) => setLines((p) => p.map((x, i) => (i === idx ? { ...x, name: e.target.value } : x)))}
                          className="flex-1 min-w-[160px] rounded-control border border-line bg-surface px-2 py-1 text-xs text-ink"
                        />
                        {ln.cell_ref && <span className="text-[11px] font-mono px-1.5 py-0.5 rounded bg-surface-muted text-ink-subtle">{ln.cell_ref}</span>}
                        <input
                          type="number"
                          value={ln.current}
                          onChange={(e) => setLines((p) => p.map((x, i) => (i === idx ? { ...x, current: Number(e.target.value) || 0 } : x)))}
                          className="w-32 rounded-control border border-line bg-surface px-2 py-1 text-xs font-mono tabular-nums text-right"
                        />
                        <button type="button" onClick={() => setLines((p) => p.filter((_, i) => i !== idx))} className="p-1 text-ink-subtle hover:text-danger">
                          <Trash2 className="w-3.5 h-3.5" />
                        </button>
                      </div>
                    ))}
                  </div>
                )}
              </div>
            ) : (
              <div className="space-y-3">
                <div className="flex flex-wrap items-end justify-between gap-3">
                  <div className="max-w-xs flex-1">
                    <label className="block text-xs font-medium text-ink-muted mb-1">Trần quỹ kinh phí được giao</label>
                    <input
                      type="number"
                      value={budgetCap}
                      onChange={(e) => setBudgetCap(e.target.value)}
                      placeholder="Nhập tổng trần kinh phí..."
                      className="w-full rounded-control border border-line bg-surface px-3 py-2 text-sm text-ink font-mono tabular-nums"
                    />
                  </div>
                  <Button
                    variant="secondary"
                    size="sm"
                    onClick={() =>
                      setMembers((p) => [
                        ...p,
                        {
                          id: `u${p.length + 1}`,
                          name: `Đối tượng ${p.length + 1}`,
                          weight: weightOptions[0]?.value || '1.0',
                          period1_base: tenantCfg?.period1_base || '1',
                          period1_mult: tenantCfg?.period1_mult || '1',
                          period2_base: tenantCfg?.period2_base || '0',
                          period2_mult: tenantCfg?.period2_mult || '0',
                          excluded: false,
                        },
                      ])
                    }
                  >
                    <Plus className="w-3.5 h-3.5" /> Thêm người
                  </Button>
                </div>
                {members.length === 0 ? (
                  <div className="py-8 text-center text-xs text-ink-subtle border border-dashed border-line rounded-control">
                    Nạp danh sách từ file Excel (.xlsx) ở trên hoặc bấm "Thêm người".
                  </div>
                ) : (
                  <div className="space-y-1.5 max-h-[340px] overflow-y-auto pr-1">
                    {members.map((m, idx) => (
                      <div key={m.id} className="flex flex-wrap items-center gap-2 p-2 rounded-control border border-line bg-surface-muted/20">
                        <input
                          type="text"
                          value={m.name}
                          onChange={(e) => setMembers((p) => p.map((x, i) => (i === idx ? { ...x, name: e.target.value } : x)))}
                          className="flex-1 min-w-[160px] rounded-control border border-line bg-surface px-2 py-1 text-xs text-ink"
                        />
                        <select
                          value={m.weight}
                          onChange={(e) => setMembers((p) => p.map((x, i) => (i === idx ? { ...x, weight: e.target.value } : x)))}
                          className="rounded-control border border-line bg-surface px-2 py-1 text-xs text-ink"
                        >
                          {weightOptions.map((opt) => (
                            <option key={opt.value} value={opt.value}>{opt.label}</option>
                          ))}
                        </select>
                        <label className="flex items-center gap-1 text-xs text-ink-muted cursor-pointer">
                          <input
                            type="checkbox"
                            checked={Boolean(m.excluded)}
                            onChange={(e) => setMembers((p) => p.map((x, i) => (i === idx ? { ...x, excluded: e.target.checked } : x)))}
                          />
                          Loại trừ
                        </label>
                        <button type="button" onClick={() => setMembers((p) => p.filter((_, i) => i !== idx))} className="p-1 text-ink-subtle hover:text-danger">
                          <Trash2 className="w-3.5 h-3.5" />
                        </button>
                      </div>
                    ))}
                  </div>
                )}
              </div>
            )}

            <div className="flex flex-wrap items-center justify-between gap-3 pt-3 border-t border-line">
              <label className="flex items-center gap-2 text-xs text-ink-muted cursor-pointer">
                <input type="checkbox" checked={submitApproval} onChange={(e) => setSubmitApproval(e.target.checked)} />
                Gửi phiếu Duyệt 4 mắt sau khi tính
              </label>
              <Button variant="brand" disabled={solving || (mode === 'locked_balance' ? lines.length === 0 : members.length === 0)} onClick={() => void handleRunSolve()}>
                <Play className="w-4 h-4" />
                {solving ? 'Đang tính toán...' : 'Tính phương án'}
              </Button>
            </div>
          </div>
        </SectionCard>
      </div>

      <div className="xl:col-span-5 space-y-4 min-w-0">
        {!solveResp ? (
          <SectionCard title="Bước 3 · Kết quả & Xuất hồ sơ đồng bộ">
            <div className="py-10 text-center space-y-2">
              <Scale className="w-8 h-8 text-ink-subtle mx-auto" />
              <p className="text-sm font-medium text-ink">Chưa có kết quả tính toán</p>
              <p className="text-xs text-ink-subtle max-w-xs mx-auto">
                Sau khi bấm <strong>Tính phương án</strong>, bảng so sánh Trước / Sau và khu vực tải lại file Excel gốc + Word/PDF sẽ hiện ngay tại đây.
              </p>
            </div>
          </SectionCard>
        ) : (
          <>
            <div className="grid grid-cols-2 gap-3">
              <StatCard
                label={solveResp.result.diff_rows ? 'Tổng sau cân đối' : 'Tổng thực phân bổ'}
                value={fmtNumber(solveResp.result.after_total ?? solveResp.result.total_allocated ?? 0)}
                tone="success"
                icon={Calculator}
              />
              <StatCard
                label={solveResp.result.diff_rows ? 'Sai số chênh lệch' : 'Dư chưa chi'}
                value={fmtNumber(solveResp.result.discrepancy ?? solveResp.result.remaining_budget ?? 0)}
                sublabel="Không vượt trần"
                tone="info"
                icon={CheckCircle2}
              />
            </div>

            <SectionCard title="Bảng đối chiếu & Xuất hồ sơ">
              <div className="space-y-3">
                {solveResp.approval_id && (
                  <InlineAlert tone="success">
                    Đã tạo phiếu Duyệt 4 mắt: <span className="font-mono font-semibold">{solveResp.approval_id}</span>
                  </InlineAlert>
                )}

                {solveResp.result.diff_rows && (
                  <div className="max-h-[240px] overflow-y-auto border border-line rounded-control">
                    <table className="w-full text-xs text-left">
                      <thead className="bg-surface-muted text-ink-muted border-b border-line sticky top-0">
                        <tr>
                          <th className="px-3 py-2">Hạng mục</th>
                          <th className="px-3 py-2 text-right">Trước</th>
                          <th className="px-3 py-2 text-right">Sau</th>
                          <th className="px-3 py-2 text-right">Chênh</th>
                        </tr>
                      </thead>
                      <tbody className="divide-y divide-line">
                        {solveResp.result.diff_rows.map((r) => (
                          <tr key={r.id}>
                            <td className="px-3 py-2 font-medium">{r.name} {r.locked && <span className="text-accent">(Khóa)</span>}</td>
                            <td className="px-3 py-2 font-mono tabular-nums text-right text-ink-muted">{fmtNumber(r.before)}</td>
                            <td className="px-3 py-2 font-mono tabular-nums text-right font-semibold">{fmtNumber(r.after)}</td>
                            <td className={`px-3 py-2 font-mono tabular-nums text-right ${r.delta < 0 ? 'text-danger' : r.delta > 0 ? 'text-ok' : 'text-ink-subtle'}`}>
                              {r.delta > 0 ? '+' : ''}{fmtNumber(r.delta)}
                            </td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                )}

                {solveResp.result.items && (
                  <div className="max-h-[240px] overflow-y-auto border border-line rounded-control">
                    <table className="w-full text-xs text-left">
                      <thead className="bg-surface-muted text-ink-muted border-b border-line sticky top-0">
                        <tr>
                          <th className="px-3 py-2">Đối tượng</th>
                          <th className="px-3 py-2 text-right">Thực nhận</th>
                        </tr>
                      </thead>
                      <tbody className="divide-y divide-line">
                        {solveResp.result.items.map((it) => (
                          <tr key={it.id}>
                            <td className="px-3 py-2 font-medium">{it.name} {it.excluded && <span className="text-ink-subtle">(Loại trừ)</span>}</td>
                            <td className="px-3 py-2 font-mono tabular-nums text-right font-semibold">{fmtNumber(it.allocated)}</td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                )}

                <div className="pt-3 border-t border-line space-y-2.5">
                  <div className="text-xs font-semibold text-ink">Xuất bộ hồ sơ đồng bộ (.xlsx + .docx + .pdf)</div>
                  <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
                    <input
                      value={exportTitle}
                      onChange={(e) => setExportTitle(e.target.value)}
                      placeholder={tenantCfg?.default_export_title || 'Tên tệp hồ sơ...'}
                      className="rounded-control border border-line bg-surface px-2.5 py-1.5 text-xs text-ink"
                    />
                    <select
                      value={docxTemplate}
                      onChange={(e) => setDocxTemplate(e.target.value)}
                      className="rounded-control border border-line bg-surface px-2.5 py-1.5 text-xs text-ink"
                    >
                      <option value="">Chỉ xuất Excel & PDF</option>
                      {docxTemplates.map((t) => (
                        <option key={t} value={t}>{prettyTemplate(t)}</option>
                      ))}
                    </select>
                  </div>

                  <div className="flex flex-col gap-2">
                    {sourceXlsx && solveResp.result.diff_rows && (
                      <Button variant="primary" className="w-full justify-center" disabled={patching} onClick={() => void handleDownloadPatched()}>
                        <Download className="w-4 h-4" />
                        {patching ? 'Đang ghi file...' : 'Tải lại file Excel gốc đã cập nhật (.xlsx)'}
                      </Button>
                    )}
                    <Button variant="secondary" className="w-full justify-center" disabled={exporting} onClick={() => void handleExportZip()}>
                      <FileArchive className="w-4 h-4" />
                      {exporting ? 'Đang kiểm chứng & đóng gói...' : 'Tải trọn bộ hồ sơ (.zip)'}
                    </Button>
                  </div>
                </div>
              </div>
            </SectionCard>
          </>
        )}
      </div>
    </div>
  )
}
