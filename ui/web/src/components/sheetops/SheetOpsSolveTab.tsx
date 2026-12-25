import {
  BookmarkPlus,
  Calculator,
  Copy,
  Download,
  FileArchive,
  Link2,
  Lock,
  Play,
  Plus,
  Scale,
  ShieldCheck,
  Trash2,
  Unlock,
  Upload,
} from 'lucide-react'
import { useEffect, useState } from 'react'
import type { ClientConfig } from '../../api/client'
import {
  type AllocationMemberInput,
  type BalanceLineInput,
  getSheetOpsAsset,
  getSheetOpsTemplatePlaceholders,
  postSheetOpsCompareScenarios,
  postSheetOpsExport,
  postSheetOpsParseLines,
  postSheetOpsPatchXlsx,
  postSheetOpsSolve,
  type SheetOpsSolveResp,
  type TenantWorkbenchConfig,
} from '../../api/sheetops'
import { copyToClipboard } from '../../lib/clipboard'
import { Button } from '../ui/Button'
import { InlineAlert } from '../ui/InlineAlert'

interface SheetOpsSolveTabProps {
  cfg: ClientConfig
  tenantCfg?: TenantWorkbenchConfig
  docxTemplates: string[]
  lockedMode?: 'locked_balance' | 'reverse_allocation'
  prefillMode?: 'locked_balance' | 'reverse_allocation'
  prefillFile?: File | null
  prefillUrl?: string
  prefillNonce?: number
}

interface SavedScenario {
  label: string
  mode: 'locked_balance' | 'reverse_allocation'
  targetTotal: string
  budgetCap: string
  lines: BalanceLineInput[]
  members: AllocationMemberInput[]
  resp: SheetOpsSolveResp
}

function fmtNumber(n: number) {
  return new Intl.NumberFormat('vi-VN').format(n)
}

function prettyTemplate(name: string): string {
  return name.replace(/\.docx$/i, '').replace(/_/g, ' ')
}

export function SheetOpsSolveTab({
  cfg,
  tenantCfg,
  docxTemplates,
  lockedMode,
  prefillMode,
  prefillFile,
  prefillUrl,
  prefillNonce = 0,
}: SheetOpsSolveTabProps) {
  const weightOptions = tenantCfg?.weight_options ?? [{ value: '1.0', label: '1.0' }]
  const roundingStep = tenantCfg?.rounding_step || 1000

  const [mode, setMode] = useState<'locked_balance' | 'reverse_allocation'>(lockedMode || prefillMode || 'locked_balance')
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
  const [useDualPeriod, setUseDualPeriod] = useState(Boolean(tenantCfg?.period2_base && tenantCfg.period2_base !== '0'))
  const [submitApproval, setSubmitApproval] = useState(false)
  const [solveResp, setSolveResp] = useState<SheetOpsSolveResp | null>(null)
  const [scenarios, setScenarios] = useState<SavedScenario[]>([])
  const [activeScenarioIdx, setActiveScenarioIdx] = useState<number | null>(null)
  const [docxTemplate, setDocxTemplate] = useState('')
  const [exportTitle, setExportTitle] = useState('')
  const [copiedSummary, setCopiedSummary] = useState(false)
  const [exportingCompare, setExportingCompare] = useState(false)
  const [masterVars, setMasterVars] = useState<Record<string, string>>({})
  const [missingVars, setMissingVars] = useState<string[]>([])
  const [customVars, setCustomVars] = useState<Record<string, string>>({})
  const [scanningTpl, setScanningTpl] = useState(false)

  useEffect(() => {
    let active = true
    getSheetOpsAsset<Record<string, unknown>>(cfg, 'master_data', 'default')
      .then((res) => {
        if (!active) return
        setMasterVars((res.content_json?.variables as Record<string, string> | undefined) ?? {})
      })
      .catch(() => {})
    return () => {
      active = false
    }
  }, [cfg.baseUrl, cfg.token, cfg.tenantHint])

  useEffect(() => {
    if (!docxTemplate) {
      setMissingVars([])
      return
    }
    let active = true
    setScanningTpl(true)
    const builtInKeys = new Set(['title', 'doc_code', 'total_after'])
    getSheetOpsTemplatePlaceholders(cfg, docxTemplate)
      .then((res) => {
        if (!active) return
        const missing = (res.placeholders ?? []).filter(
          (k) => !builtInKeys.has(k) && !masterVars[k]?.trim(),
        )
        setMissingVars(missing)
      })
      .catch(() => {
        if (active) setMissingVars([])
      })
      .finally(() => {
        if (active) setScanningTpl(false)
      })
    return () => {
      active = false
    }
  }, [docxTemplate, masterVars, cfg.baseUrl, cfg.token, cfg.tenantHint])

  useEffect(() => {
    if (lockedMode && lockedMode !== mode) {
      setMode(lockedMode)
      setSolveResp(null)
    }
  }, [lockedMode])

  useEffect(() => {
    if (prefillNonce <= 0) return
    if (lockedMode || prefillMode) setMode(lockedMode || prefillMode || 'locked_balance')
    if (prefillFile) {
      void handleImportSource(prefillFile)
    } else if (prefillUrl?.trim()) {
      setSheetUrl(prefillUrl.trim())
      void handleImportSource(undefined, prefillUrl.trim())
    }
  }, [prefillNonce])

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
            period2_base: useDualPeriod ? tenantCfg?.period2_base || '0' : '0',
            period2_mult: useDualPeriod ? tenantCfg?.period2_mult || '0' : '0',
            excluded: false,
          })),
        )
        if (!budgetCap) setBudgetCap(String(parsed.total_sum))
      }
      setSolveResp(null)
      setActiveScenarioIdx(null)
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
      const effectiveMembers = members.map((m) => ({
        ...m,
        period2_base: useDualPeriod ? m.period2_base || tenantCfg?.period2_base || '0' : '0',
        period2_mult: useDualPeriod ? m.period2_mult || tenantCfg?.period2_mult || '0' : '0',
      }))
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
              allocation: { budget_cap: Number(budgetCap) || 0, round_step: roundingStep, members: effectiveMembers },
              submit_approval: submitApproval,
              approval_title: `Phân bổ trần kinh phí ${fmtNumber(Number(budgetCap) || 0)}`,
            }
      setSolveResp(await postSheetOpsSolve(cfg, req))
      setActiveScenarioIdx(null)
    } catch (e) {
      setErrMsg(e instanceof Error ? e.message : 'Lỗi chạy bộ tính toán')
    } finally {
      setSolving(false)
    }
  }

  function handleSaveScenario() {
    if (!solveResp) return
    const nextIdx = scenarios.length
    const snap: SavedScenario = {
      label: `PA ${nextIdx + 1}`,
      mode,
      targetTotal,
      budgetCap,
      lines: lines.map((l) => ({ ...l })),
      members: members.map((m) => ({ ...m })),
      resp: solveResp,
    }
    setScenarios((prev) => [...prev.slice(-4), snap])
    setActiveScenarioIdx(Math.min(nextIdx, 4))
  }

  function handleLoadScenario(idx: number) {
    const sc = scenarios[idx]
    if (!sc) return
    setMode(sc.mode)
    setTargetTotal(sc.targetTotal)
    setBudgetCap(sc.budgetCap)
    setLines(sc.lines.map((l) => ({ ...l })))
    setMembers(sc.members.map((m) => ({ ...m })))
    setSolveResp(sc.resp)
    setActiveScenarioIdx(idx)
  }

  async function handleExportScenarioComparison() {
    if (scenarios.length < 2) return
    setErrMsg('')
    setExportingCompare(true)
    try {
      const blob = await postSheetOpsCompareScenarios(cfg, {
        title: `SO SÁNH ${scenarios.length} PHƯƠNG ÁN`,
        scenarios: scenarios.map((sc) => ({
          label: sc.label,
          target_total:
            sc.mode === 'locked_balance'
              ? sc.resp.result.target_total ?? (Number(sc.targetTotal) || 0)
              : sc.resp.result.budget_cap ?? (Number(sc.budgetCap) || 0),
          after_total: sc.resp.result.after_total ?? sc.resp.result.total_allocated ?? 0,
          discrepancy: sc.resp.result.discrepancy ?? sc.resp.result.remaining_budget ?? 0,
          rows:
            sc.resp.result.diff_rows?.map((r) => ({
              id: r.id,
              name: r.name,
              before: r.before,
              after: r.after,
              delta: r.delta,
              locked: r.locked,
            })) ??
            sc.resp.result.items?.map((it) => ({
              id: it.id,
              name: it.name,
              before: 0,
              after: it.allocated,
              delta: it.allocated,
              locked: Boolean(it.excluded),
            })) ??
            [],
        })),
      })
      const url = URL.createObjectURL(blob)
      const a = document.createElement('a')
      a.href = url
      a.download = 'so_sanh_phuong_an.xlsx'
      a.click()
      URL.revokeObjectURL(url)
    } catch (e) {
      setErrMsg(e instanceof Error ? e.message : 'Không thể xuất bảng so sánh phương án')
    } finally {
      setExportingCompare(false)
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
      const docCode = (docxTemplate && tenantCfg?.template_doc_codes?.[docxTemplate]) || '..../....'
      const blob = await postSheetOpsExport(cfg, {
        title: effectiveTitle,
        sheet_name: 'KetQua',
        headers: ['Mã', 'Nội dung', 'Trước / Gốc', 'Sau / Duyệt', 'Chênh lệch'],
        text_col_index: [0],
        rows,
        docx_template: docxTemplate || undefined,
        placeholders: {
          ...customVars,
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

  const summaryTarget =
    mode === 'locked_balance'
      ? solveResp?.result.target_total ?? (Number(targetTotal) || 0)
      : solveResp?.result.budget_cap ?? (Number(budgetCap) || 0)
  const summaryAfter = solveResp?.result.after_total ?? solveResp?.result.total_allocated ?? 0
  const summaryDiff = solveResp?.result.discrepancy ?? solveResp?.result.remaining_budget ?? 0

  return (
    <div className="space-y-5">
      {!lockedMode && (
      <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
        <button
          type="button"
          onClick={() => {
            setMode('locked_balance')
            setSolveResp(null)
          }}
          className={`text-left rounded-xl border p-4 transition-colors cursor-pointer ${
            mode === 'locked_balance'
              ? 'border-brand bg-surface ring-1 ring-brand/25'
              : 'border-line bg-surface hover:border-ink/40'
          }`}
        >
          <div className="flex items-center justify-between gap-2">
            <span className="text-sm font-semibold text-ink flex items-center gap-2">
              <Scale className="w-4 h-4 text-brand" />
              1. Cân đối khóa dòng theo tổng mục tiêu
            </span>
            <span
              className={`h-4 w-4 rounded-full border-2 flex items-center justify-center ${
                mode === 'locked_balance' ? 'border-brand' : 'border-line-strong'
              }`}
            >
              {mode === 'locked_balance' && <span className="h-2 w-2 rounded-full bg-brand" />}
            </span>
          </div>
          <p className="text-xs text-ink-muted mt-1.5 leading-relaxed">
            Khóa cứng các dòng bảo vệ, tự động rải đều phần chênh vào các dòng mở — cấm tuyệt đối số âm, sai số bằng 0 đồng.
          </p>
        </button>

        <button
          type="button"
          onClick={() => {
            setMode('reverse_allocation')
            setSolveResp(null)
          }}
          className={`text-left rounded-xl border p-4 transition-colors cursor-pointer ${
            mode === 'reverse_allocation'
              ? 'border-brand bg-surface ring-1 ring-brand/25'
              : 'border-line bg-surface hover:border-ink/40'
          }`}
        >
          <div className="flex items-center justify-between gap-2">
            <span className="text-sm font-semibold text-ink flex items-center gap-2">
              <Calculator className="w-4 h-4 text-brand" />
              2. Chia quỹ theo trần (ROUNDDOWN)
            </span>
            <span
              className={`h-4 w-4 rounded-full border-2 flex items-center justify-center ${
                mode === 'reverse_allocation' ? 'border-brand' : 'border-line-strong'
              }`}
            >
              {mode === 'reverse_allocation' && <span className="h-2 w-2 rounded-full bg-brand" />}
            </span>
          </div>
          <p className="text-xs text-ink-muted mt-1.5 leading-relaxed">
            Phân bổ ngược theo hệ số / định mức &amp; mốc thời gian, làm tròn xuống từng đối tượng để tuyệt đối không vượt trần kinh phí.
          </p>
        </button>
      </div>
      )}

      <div className="grid grid-cols-1 lg:grid-cols-12 gap-5 items-start">
        <div className="lg:col-span-7 space-y-4 min-w-0">
          <div className="rounded-xl border border-line bg-surface p-5 space-y-4">
            {errMsg && <InlineAlert tone="danger">{errMsg}</InlineAlert>}

            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3 p-3.5 rounded-xl bg-canvas border border-line">
              <label className="flex items-center gap-2.5 border border-dashed border-line-strong rounded-lg px-3 py-2.5 cursor-pointer hover:border-ink text-xs bg-surface">
                <Upload className="w-4 h-4 text-ink shrink-0" />
                <span className="truncate font-medium text-ink">
                  {parsing
                    ? 'Đang đọc bảng tính...'
                    : sourceXlsx
                      ? `${sourceXlsx.name} (${sourceSheet})`
                      : 'Tải file Excel (.xlsx) để nạp dòng'}
                </span>
                <input
                  type="file"
                  accept=".xlsx,.csv,.tsv"
                  className="hidden"
                  onChange={(e) => {
                    const f = e.target.files?.[0]
                    if (f) void handleImportSource(f)
                  }}
                />
              </label>

              <div className="flex gap-2">
                <div className="relative flex-1 min-w-0">
                  <Link2 className="w-3.5 h-3.5 text-ink-subtle absolute left-2.5 top-1/2 -translate-y-1/2" />
                  <input
                    type="url"
                    value={sheetUrl}
                    onChange={(e) => setSheetUrl(e.target.value)}
                    placeholder="Hoặc dán link Google Sheets..."
                    className="w-full rounded-lg border border-line bg-surface pl-8 pr-2.5 py-2 text-xs text-ink"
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
                  <div className="flex-1 min-w-[200px] max-w-xs">
                    <label className="block text-xs font-medium text-ink-muted mb-1">Tổng mục tiêu cần cân đối (đồng)</label>
                    <input
                      type="number"
                      value={targetTotal}
                      onChange={(e) => setTargetTotal(e.target.value)}
                      placeholder="Nhập tổng mục tiêu..."
                      className="w-full rounded-lg border border-line bg-canvas px-3 py-2 text-sm text-ink font-mono tabular-nums text-right focus:border-ink focus:bg-surface focus:outline-none"
                    />
                  </div>
                  <div className="flex flex-wrap items-center gap-2">
                    {lines.length > 0 && (
                      <>
                        <Button
                          variant="ghost"
                          size="sm"
                          onClick={() => setLines((p) => p.map((x) => ({ ...x, locked: true })))}
                        >
                          <Lock className="w-3.5 h-3.5" /> Khóa tất cả
                        </Button>
                        <Button
                          variant="ghost"
                          size="sm"
                          onClick={() => setLines((p) => p.map((x) => ({ ...x, locked: false })))}
                        >
                          <Unlock className="w-3.5 h-3.5" /> Mở khóa tất cả
                        </Button>
                      </>
                    )}
                    <Button
                      variant="secondary"
                      size="sm"
                      onClick={() =>
                        setLines((p) => [
                          ...p,
                          { id: `m${p.length + 1}`, name: `Hạng mục ${p.length + 1}`, current: 0, locked: false, min_value: 0 },
                        ])
                      }
                    >
                      <Plus className="w-3.5 h-3.5" /> Thêm dòng
                    </Button>
                  </div>
                </div>

                {lines.length === 0 ? (
                  <div className="py-10 text-center text-xs text-ink-subtle border border-dashed border-line rounded-xl bg-canvas/50">
                    Tải file Excel (.xlsx) ở trên để tự động lấy các dòng số liệu + tọa độ ô, hoặc bấm <strong>Thêm dòng</strong>.
                  </div>
                ) : (
                  <div className="space-y-2">
                    {lines.map((ln, idx) => (
                      <div key={ln.id} className="flex flex-wrap sm:flex-nowrap items-center gap-2 p-2.5 rounded-lg border border-line bg-canvas/50">
                        <button
                          type="button"
                          onClick={() => setLines((p) => p.map((x, i) => (i === idx ? { ...x, locked: !x.locked } : x)))}
                          className={`px-2.5 py-1.5 rounded-md text-xs font-medium inline-flex items-center gap-1 shrink-0 cursor-pointer ${
                            ln.locked
                              ? 'bg-brand text-white'
                              : 'bg-surface border border-line text-ink-muted hover:text-ink'
                          }`}
                        >
                          {ln.locked ? <Lock className="w-3 h-3" /> : <Unlock className="w-3 h-3" />}
                          {ln.locked ? 'Khóa' : 'Mở'}
                        </button>
                        <input
                          type="text"
                          value={ln.name}
                          onChange={(e) => setLines((p) => p.map((x, i) => (i === idx ? { ...x, name: e.target.value } : x)))}
                          className="flex-1 min-w-[160px] rounded-md border border-line bg-surface px-2.5 py-1.5 text-xs text-ink"
                        />
                        {ln.cell_ref && (
                          <span className="text-[11px] font-mono px-1.5 py-1 rounded bg-surface border border-line text-ink-subtle shrink-0">
                            {ln.cell_ref}
                          </span>
                        )}
                        <input
                          type="number"
                          value={ln.current}
                          onChange={(e) => setLines((p) => p.map((x, i) => (i === idx ? { ...x, current: Number(e.target.value) || 0 } : x)))}
                          className="w-36 rounded-md border border-line bg-surface px-2.5 py-1.5 text-xs font-mono tabular-nums text-right"
                        />
                        <button
                          type="button"
                          aria-label="Xóa dòng"
                          onClick={() => setLines((p) => p.filter((_, i) => i !== idx))}
                          className="p-1.5 text-ink-subtle hover:text-danger cursor-pointer"
                        >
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
                  <div className="flex-1 min-w-[200px] max-w-xs">
                    <label className="block text-xs font-medium text-ink-muted mb-1">Trần quỹ / ngân sách phân bổ (đồng)</label>
                    <input
                      type="number"
                      value={budgetCap}
                      onChange={(e) => setBudgetCap(e.target.value)}
                      placeholder="Nhập trần kinh phí..."
                      className="w-full rounded-lg border border-line bg-canvas px-3 py-2 text-sm text-ink font-mono tabular-nums text-right focus:border-ink focus:bg-surface focus:outline-none"
                    />
                  </div>
                  <div className="flex flex-wrap items-center gap-3">
                    {tenantCfg?.period2_base && tenantCfg.period2_base !== '0' && (
                      <label className="inline-flex items-center gap-1.5 text-xs text-ink-muted cursor-pointer">
                        <input
                          type="checkbox"
                          checked={useDualPeriod}
                          onChange={(e) => setUseDualPeriod(e.target.checked)}
                        />
                        <span>
                          Áp dụng 2 mốc định mức ({fmtNumber(Number(tenantCfg.period1_base) || 0)} / {fmtNumber(Number(tenantCfg.period2_base) || 0)})
                        </span>
                      </label>
                    )}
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
                            period2_base: useDualPeriod ? tenantCfg?.period2_base || '0' : '0',
                            period2_mult: useDualPeriod ? tenantCfg?.period2_mult || '0' : '0',
                            excluded: false,
                          },
                        ])
                      }
                    >
                      <Plus className="w-3.5 h-3.5" /> Thêm đối tượng
                    </Button>
                  </div>
                </div>

                {members.length === 0 ? (
                  <div className="py-10 text-center text-xs text-ink-subtle border border-dashed border-line rounded-xl bg-canvas/50">
                    Nạp danh sách đối tượng từ file Excel (.xlsx) ở trên hoặc bấm <strong>Thêm đối tượng</strong>.
                  </div>
                ) : (
                  <div className="space-y-2">
                    {members.map((m, idx) => (
                      <div key={m.id} className="flex flex-wrap sm:flex-nowrap items-center gap-2 p-2.5 rounded-lg border border-line bg-canvas/50">
                        <span className="w-6 text-center text-[11px] font-mono tabular-nums text-ink-subtle">{idx + 1}</span>
                        <input
                          type="text"
                          value={m.name}
                          onChange={(e) => setMembers((p) => p.map((x, i) => (i === idx ? { ...x, name: e.target.value } : x)))}
                          className="flex-1 min-w-[160px] rounded-md border border-line bg-surface px-2.5 py-1.5 text-xs text-ink"
                        />
                        <select
                          value={m.weight}
                          onChange={(e) => setMembers((p) => p.map((x, i) => (i === idx ? { ...x, weight: e.target.value } : x)))}
                          className="rounded-md border border-line bg-surface px-2.5 py-1.5 text-xs text-ink"
                        >
                          {weightOptions.map((opt) => (
                            <option key={opt.value} value={opt.value}>
                              {opt.label}
                            </option>
                          ))}
                        </select>
                        <label className="inline-flex items-center gap-1.5 text-xs text-ink-muted cursor-pointer whitespace-nowrap">
                          <input
                            type="checkbox"
                            checked={Boolean(m.excluded)}
                            onChange={(e) => setMembers((p) => p.map((x, i) => (i === idx ? { ...x, excluded: e.target.checked } : x)))}
                          />
                          Loại trừ
                        </label>
                        <button
                          type="button"
                          aria-label="Xóa người"
                          onClick={() => setMembers((p) => p.filter((_, i) => i !== idx))}
                          className="p-1.5 text-ink-subtle hover:text-danger cursor-pointer"
                        >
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
              <Button
                variant="primary"
                size="md"
                loading={solving}
                disabled={mode === 'locked_balance' ? lines.length === 0 : members.length === 0}
                onClick={() => void handleRunSolve()}
              >
                {!solving && <Play className="w-4 h-4" />}
                {solving ? 'Đang tính toán...' : 'Tính phương án'}
              </Button>
            </div>
          </div>
        </div>

        <div className="lg:col-span-5 space-y-4 min-w-0">
          {!solveResp ? (
            <div className="rounded-xl border border-line bg-surface p-6 text-center space-y-2.5">
              <div className="h-11 w-11 rounded-xl bg-canvas border border-line text-ink-subtle flex items-center justify-center mx-auto">
                <Scale className="w-5 h-5" />
              </div>
              <h3 className="text-sm font-semibold text-ink">Kết quả &amp; Xuất bộ hồ sơ trình ký</h3>
              <p className="text-xs text-ink-subtle max-w-xs mx-auto leading-relaxed">
                Sau khi bấm <strong>Tính phương án</strong>, bảng đối chiếu Trước / Sau / Chênh lệch, thanh lưu phương án PA1–PA3 và nút xuất bộ hồ sơ (.xlsx + .docx + .pdf) sẽ xuất hiện tại đây.
              </p>
            </div>
          ) : (
            <>
              <div className="rounded-xl border border-ok/35 bg-ok-soft px-4 py-2.5 text-xs font-medium text-ok">
                {mode === 'locked_balance'
                  ? summaryDiff === 0
                    ? 'Khớp tuyệt đối 0 đồng sai số — đã sẵn sàng cập nhật Excel hoặc xuất bộ hồ sơ trình ký.'
                    : `Còn lệch ${fmtNumber(summaryDiff)} đồng so với mục tiêu — kiểm tra lại các dòng đang khóa.`
                  : `Tổng phân bổ không vượt trần kinh phí — còn dư ${fmtNumber(summaryDiff)} đồng (làm tròn xuống từng đối tượng).`}
              </div>

              <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
                <div className="rounded-xl border border-line bg-surface p-3.5">
                  <div className="text-[11px] text-ink-subtle">{mode === 'locked_balance' ? 'Tổng mục tiêu' : 'Trần ngân sách'}</div>
                  <div className="text-base font-semibold font-mono tabular-nums text-ink mt-1 text-right">
                    {fmtNumber(summaryTarget)}
                  </div>
                </div>
                <div className="rounded-xl border border-ok/30 bg-ok-soft p-3.5">
                  <div className="text-[11px] text-ok">Tổng sau tính</div>
                  <div className="text-base font-semibold font-mono tabular-nums text-ok mt-1 text-right">
                    {fmtNumber(summaryAfter)}
                  </div>
                </div>
                <div className="rounded-xl border border-line bg-surface p-3.5">
                  <div className="text-[11px] text-ink-subtle">{mode === 'locked_balance' ? 'Sai số' : 'Dư chưa chi'}</div>
                  <div className="text-base font-semibold font-mono tabular-nums text-ink mt-1 text-right">
                    {fmtNumber(summaryDiff)}
                  </div>
                </div>
              </div>

              <div className="rounded-xl border border-line bg-surface p-4 space-y-3">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex flex-wrap items-center gap-1.5">
                    <span className="text-xs font-semibold text-ink">So sánh phương án:</span>
                    {scenarios.map((sc, idx) => (
                      <button
                        key={idx}
                        type="button"
                        onClick={() => handleLoadScenario(idx)}
                        className={`px-2 py-0.5 rounded-md text-xs font-medium border cursor-pointer ${
                          activeScenarioIdx === idx
                            ? 'border-brand bg-brand text-white'
                            : 'border-line bg-canvas text-ink-muted hover:text-ink'
                        }`}
                      >
                        {sc.label}
                      </button>
                    ))}
                  </div>
                  <div className="flex flex-wrap items-center gap-1.5">
                    <Button
                      variant="secondary"
                      size="sm"
                      onClick={() => {
                        const title = mode === 'locked_balance' ? 'BẢNG CÂN ĐỐI PHƯƠNG ÁN' : 'BẢNG PHÂN BỔ THEO TRẦN'
                        const linesTxt =
                          solveResp.result.diff_rows?.map(
                            (r) =>
                              `- ${r.name}${r.locked ? ' (Khóa)' : ''}: ${fmtNumber(r.before)} → ${fmtNumber(r.after)} (${r.delta > 0 ? '+' : ''}${fmtNumber(r.delta)})`,
                          ) ??
                          solveResp.result.items?.map(
                            (it) => `- ${it.name}${it.excluded ? ' (Loại trừ)' : ''}: ${fmtNumber(it.allocated)}`,
                          ) ??
                          []
                        const text = [
                          title,
                          `Mục tiêu / Trần: ${fmtNumber(summaryTarget)}`,
                          `Tổng sau tính: ${fmtNumber(summaryAfter)}`,
                          `${mode === 'locked_balance' ? 'Sai số' : 'Còn dư'}: ${fmtNumber(summaryDiff)}`,
                          ...linesTxt,
                        ].join('\n')
                        void copyToClipboard(text).then((ok) => {
                          if (ok) {
                            setCopiedSummary(true)
                            setTimeout(() => setCopiedSummary(false), 1800)
                          }
                        })
                      }}
                    >
                      <Copy className="w-3.5 h-3.5" />
                      {copiedSummary ? 'Đã copy!' : 'Copy tóm tắt'}
                    </Button>
                    <Button variant="secondary" size="sm" onClick={handleSaveScenario}>
                      <BookmarkPlus className="w-3.5 h-3.5" />
                      Lưu PA {scenarios.length + 1}
                    </Button>
                    {scenarios.length > 0 && (
                      <Button
                        variant="ghost"
                        size="sm"
                        onClick={() => {
                          const blob = new Blob([JSON.stringify(scenarios, null, 2)], { type: 'application/json' })
                          const url = URL.createObjectURL(blob)
                          const a = document.createElement('a')
                          a.href = url
                          a.download = `phuong_an_sheetops_${new Date().toISOString().slice(0, 10)}.json`
                          a.click()
                          URL.revokeObjectURL(url)
                        }}
                      >
                        <Download className="w-3.5 h-3.5" />
                        Lưu tệp PA
                      </Button>
                    )}
                    <label className="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg border border-line bg-surface hover:border-ink/40 text-xs font-medium text-ink-muted hover:text-ink cursor-pointer">
                      <Upload className="w-3.5 h-3.5" />
                      Mở tệp PA
                      <input
                        type="file"
                        accept=".json"
                        className="hidden"
                        onChange={(e) => {
                          const f = e.target.files?.[0]
                          if (!f) return
                          f.text()
                            .then((txt) => {
                              const parsed = JSON.parse(txt) as SavedScenario[]
                              if (Array.isArray(parsed) && parsed.length > 0) {
                                setScenarios(parsed)
                                const first = parsed[0]
                                if (first) {
                                  setMode(first.mode)
                                  setTargetTotal(first.targetTotal)
                                  setBudgetCap(first.budgetCap)
                                  setLines(first.lines)
                                  setMembers(first.members)
                                  setSolveResp(first.resp)
                                  setActiveScenarioIdx(0)
                                }
                              }
                            })
                            .catch(() => setErrMsg('Tệp phương án (.json) không hợp lệ.'))
                          e.target.value = ''
                        }}
                      />
                    </label>
                  </div>
                </div>

                {scenarios.length >= 2 && (
                  <div className="space-y-2">
                  <div className="flex justify-end">
                    <Button variant="secondary" size="sm" loading={exportingCompare} onClick={() => void handleExportScenarioComparison()}>
                      <Download className="w-3.5 h-3.5" />
                      Xuất Excel so sánh PA
                    </Button>
                  </div>
                  <div className="overflow-x-auto border border-line rounded-lg bg-canvas/50">
                    <table className="w-full text-[11px] text-left border-collapse">
                      <thead className="bg-canvas text-ink-muted border-b border-line">
                        <tr>
                          <th className="px-3 py-1.5 font-medium">Phương án</th>
                          <th className="px-3 py-1.5 font-medium text-right">Mục tiêu / Trần</th>
                          <th className="px-3 py-1.5 font-medium text-right">Tổng sau tính</th>
                          <th className="px-3 py-1.5 font-medium text-right">Sai số / Dư</th>
                        </tr>
                      </thead>
                      <tbody className="divide-y divide-line">
                        {scenarios.map((sc, idx) => {
                          const t =
                            sc.mode === 'locked_balance'
                              ? sc.resp.result.target_total ?? (Number(sc.targetTotal) || 0)
                              : sc.resp.result.budget_cap ?? (Number(sc.budgetCap) || 0)
                          const a = sc.resp.result.after_total ?? sc.resp.result.total_allocated ?? 0
                          const d = sc.resp.result.discrepancy ?? sc.resp.result.remaining_budget ?? 0
                          return (
                            <tr
                              key={idx}
                              onClick={() => handleLoadScenario(idx)}
                              className={`cursor-pointer ${
                                activeScenarioIdx === idx ? 'bg-accent-soft/50 font-medium' : 'hover:bg-surface'
                              }`}
                            >
                              <td className="px-3 py-1.5 text-ink">{sc.label}</td>
                              <td className="px-3 py-1.5 font-mono tabular-nums text-right text-ink-muted">{fmtNumber(t)}</td>
                              <td className="px-3 py-1.5 font-mono tabular-nums text-right text-ink">{fmtNumber(a)}</td>
                              <td className="px-3 py-1.5 font-mono tabular-nums text-right text-ink-muted">{fmtNumber(d)}</td>
                            </tr>
                          )
                        })}
                      </tbody>
                    </table>
                  </div>
                  </div>
                )}

                {solveResp.approval_id && (
                  <InlineAlert tone="success">
                    Đã tạo phiếu Duyệt 4 mắt: <span className="font-mono font-semibold">{solveResp.approval_id}</span>
                  </InlineAlert>
                )}

                {solveResp.result.diff_rows && (
                  <div className="overflow-x-auto border border-line rounded-lg">
                    <table className="w-full text-xs text-left border-collapse">
                      <thead className="bg-canvas text-ink-muted border-b border-line">
                        <tr>
                          <th className="px-3 py-2 font-medium sticky left-0 bg-canvas z-10">Hạng mục</th>
                          <th className="px-3 py-2 font-medium text-right">Trước</th>
                          <th className="px-3 py-2 font-medium text-right">Sau</th>
                          <th className="px-3 py-2 font-medium text-right">Chênh</th>
                        </tr>
                      </thead>
                      <tbody className="divide-y divide-line">
                        {solveResp.result.diff_rows.map((r) => (
                          <tr key={r.id} className="hover:bg-canvas/60">
                            <td className="px-3 py-2 font-medium sticky left-0 bg-surface z-10">
                              {r.name} {r.locked && <span className="text-[10px] text-ink-subtle">(Khóa)</span>}
                            </td>
                            <td className="px-3 py-2 font-mono tabular-nums text-right text-ink-muted whitespace-nowrap">
                              {fmtNumber(r.before)}
                            </td>
                            <td className="px-3 py-2 font-mono tabular-nums text-right font-semibold text-ink whitespace-nowrap">
                              {fmtNumber(r.after)}
                            </td>
                            <td
                              className={`px-3 py-2 font-mono tabular-nums text-right whitespace-nowrap ${
                                r.delta < 0 ? 'text-danger' : r.delta > 0 ? 'text-ok' : 'text-ink-subtle'
                              }`}
                            >
                              {r.delta > 0 ? '+' : ''}
                              {fmtNumber(r.delta)}
                            </td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                )}

                {solveResp.result.items && (
                  <div className="overflow-x-auto border border-line rounded-lg">
                    <table className="w-full text-xs text-left border-collapse">
                      <thead className="bg-canvas text-ink-muted border-b border-line">
                        <tr>
                          <th className="px-3 py-2 font-medium sticky left-0 bg-canvas z-10">Đối tượng</th>
                          <th className="px-3 py-2 font-medium text-right">Tỷ lệ gốc</th>
                          <th className="px-3 py-2 font-medium text-right">Thực nhận (ROUNDDOWN)</th>
                        </tr>
                      </thead>
                      <tbody className="divide-y divide-line">
                        {solveResp.result.items.map((it) => (
                          <tr key={it.id} className="hover:bg-canvas/60">
                            <td className="px-3 py-2 font-medium sticky left-0 bg-surface z-10">
                              {it.name} {it.excluded && <span className="text-[10px] text-ink-subtle">(Loại trừ)</span>}
                            </td>
                            <td className="px-3 py-2 font-mono tabular-nums text-right text-ink-muted whitespace-nowrap">
                              {it.excluded ? '—' : it.raw_share}
                            </td>
                            <td className="px-3 py-2 font-mono tabular-nums text-right font-semibold text-ink whitespace-nowrap">
                              {fmtNumber(it.allocated)}
                            </td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                )}

                <div className="pt-3 border-t border-line space-y-3">
                  <div className="flex items-center justify-between gap-2">
                    <span className="text-xs font-semibold text-ink">Xuất bộ hồ sơ trình ký đồng bộ</span>
                    <span className="inline-flex items-center gap-1 text-[11px] text-ok">
                      <ShieldCheck className="w-3.5 h-3.5" /> Tự kiểm biến {'{{...}}'}
                    </span>
                  </div>

                  <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
                    <div>
                      <label className="block text-[11px] text-ink-subtle mb-1">Tên tệp hồ sơ</label>
                      <input
                        value={exportTitle}
                        onChange={(e) => setExportTitle(e.target.value)}
                        placeholder={tenantCfg?.default_export_title || 'ho_so_xuat'}
                        className="w-full rounded-lg border border-line bg-canvas px-2.5 py-1.5 text-xs text-ink"
                      />
                    </div>
                    <div>
                      <label className="block text-[11px] text-ink-subtle mb-1">Mẫu văn bản Word (.docx)</label>
                      <select
                        value={docxTemplate}
                        onChange={(e) => setDocxTemplate(e.target.value)}
                        className="w-full rounded-lg border border-line bg-canvas px-2.5 py-1.5 text-xs text-ink"
                      >
                        <option value="">Chỉ xuất Excel &amp; PDF</option>
                        {docxTemplates.map((t) => (
                          <option key={t} value={t}>
                            {prettyTemplate(t)}
                          </option>
                        ))}
                      </select>
                    </div>
                  </div>

                  {docxTemplate && (scanningTpl || missingVars.length > 0) && (
                    <div className="rounded-lg border border-warn/35 bg-warn-soft/50 p-3 space-y-2">
                      <div className="text-[11px] font-medium text-warn">
                        {scanningTpl
                          ? 'Đang quét các biến {{...}} trong mẫu Word...'
                          : `Phát hiện ${missingVars.length} biến chưa khai báo sẵn — điền nhanh tại đây trước khi xuất:`}
                      </div>
                      {!scanningTpl && (
                        <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
                          {missingVars.map((k) => (
                            <div key={k}>
                              <label className="block text-[10px] font-mono text-ink-muted mb-0.5">{`{{${k}}}`}</label>
                              <input
                                value={customVars[k] ?? ''}
                                onChange={(e) => setCustomVars((prev) => ({ ...prev, [k]: e.target.value }))}
                                placeholder={`Nhập giá trị cho ${k}...`}
                                className="w-full rounded-md border border-line bg-surface px-2.5 py-1 text-xs text-ink"
                              />
                            </div>
                          ))}
                        </div>
                      )}
                    </div>
                  )}

                  <div className="flex flex-col gap-2">
                    {sourceXlsx && solveResp.result.diff_rows && (
                      <Button variant="primary" size="md" className="w-full justify-center" loading={patching} onClick={() => void handleDownloadPatched()}>
                        <Download className="w-4 h-4" />
                        Cập nhật vào file Excel gốc (.xlsx)
                      </Button>
                    )}
                    <Button
                      variant={sourceXlsx && solveResp.result.diff_rows ? 'secondary' : 'primary'}
                      size="md"
                      className="w-full justify-center"
                      loading={exporting}
                      onClick={() => void handleExportZip()}
                    >
                      <FileArchive className="w-4 h-4" />
                      Tải trọn bộ hồ sơ (.zip)
                    </Button>
                  </div>
                </div>
              </div>
            </>
          )}
        </div>
      </div>
    </div>
  )
}
