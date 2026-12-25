import {
  Bookmark,
  Building2,
  CalendarClock,
  CheckCircle2,
  FileText,
  Plus,
  Save,
  Sliders,
  Sparkles,
  Trash2,
  Upload,
  Wrench,
} from 'lucide-react'
import { useEffect, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import type { ClientConfig } from '../../api/client'
import {
  deleteSheetOpsAsset,
  getSheetOpsAsset,
  putSheetOpsAssetJSON,
  putSheetOpsTemplateFile,
  type ReferenceSource,
  type TenantHarness,
  type TenantWorkbenchConfig,
  type WeightOption,
} from '../../api/sheetops'
import { Button } from '../ui/Button'
import { InlineAlert } from '../ui/InlineAlert'
import { SheetOpsPlaybookTab } from './SheetOpsPlaybookTab'
import { SheetOpsRulesTab } from './SheetOpsRulesTab'
import { SHEETOPS_STARTER_TEMPLATES, type SheetOpsStarterTemplate } from './starterTemplates'

interface SheetOpsSettingsViewProps {
  cfg: ClientConfig
  tenantCfg?: TenantWorkbenchConfig
  harness?: TenantHarness
  ruleProfiles: string[]
  ruleLabels: Record<string, string>
  docxTemplates: string[]
  onRefreshProfiles: () => void
  onRefreshHarness: () => void
}

type BasicTab = 'unit' | 'sources' | 'params'
type AdvTab = 'prompt' | 'playbook' | 'rules'

const FRIENDLY_VAR_LABELS: Record<string, string> = {
  org_name: 'Tên đơn vị / Tổ chức ban hành',
  dept_name: 'Tên phòng / Bộ phận phụ trách',
  signer_title: 'Chức danh người ký',
  signer_name: 'Họ tên người ký',
  unit_code: 'Mã đơn vị / Mã số thuế',
  bank_or_treasury: 'Ngân hàng / Kho bạc giao dịch',
  // Backward-compatible labels for existing public-sector tenants
  signer_pkt: 'Trưởng phòng ký Tờ trình / Báo cáo',
  signer_ubnd: 'Chủ tịch UBND ký Quyết định',
  qhns_ubnd: 'Mã ĐVQHNS của đơn vị',
  kbnn_office: 'Kho bạc Nhà nước giao dịch',
}

function prettyDocName(name: string) {
  return name.replace(/\.docx$/i, '').replace(/_/g, ' ')
}

export function SheetOpsSettingsView({
  cfg,
  tenantCfg,
  harness,
  ruleProfiles,
  ruleLabels,
  docxTemplates,
  onRefreshProfiles,
  onRefreshHarness,
}: SheetOpsSettingsViewProps) {
  const [searchParams, setSearchParams] = useSearchParams()
  const advancedMode = searchParams.get('mode') === 'advanced'
  const rawTab = searchParams.get('tab')
  const basicTab: BasicTab = rawTab === 'sources' || rawTab === 'params' ? rawTab : 'unit'
  const advTab: AdvTab = rawTab === 'playbook' || rawTab === 'rules' ? rawTab : 'prompt'

  function setAdvancedMode(updater: boolean | ((v: boolean) => boolean)) {
    const next = typeof updater === 'function' ? updater(advancedMode) : updater
    if (next) {
      setSearchParams({ mode: 'advanced', tab: 'prompt' }, { replace: true })
    } else {
      setSearchParams({ tab: 'unit' }, { replace: true })
    }
  }

  function setBasicTab(next: BasicTab) {
    setSearchParams(next === 'unit' ? {} : { tab: next }, { replace: true })
  }

  function setAdvTab(next: AdvTab) {
    setSearchParams({ mode: 'advanced', tab: next }, { replace: true })
  }

  const [draftCfg, setDraftCfg] = useState<TenantWorkbenchConfig>(tenantCfg ?? {})
  const [draftHarness, setDraftHarness] = useState<TenantHarness>(harness ?? {})
  const [masterRaw, setMasterRaw] = useState<Record<string, unknown>>({})
  const [vars, setVars] = useState<Record<string, string>>({})
  const [isDirty, setIsDirty] = useState(false)
  const [saving, setSaving] = useState(false)
  const [errMsg, setErrMsg] = useState('')
  const [toastMsg, setToastMsg] = useState('')

  useEffect(() => {
    setDraftCfg(tenantCfg ?? {})
    setIsDirty(false)
  }, [tenantCfg])

  useEffect(() => {
    setDraftHarness(harness ?? {})
  }, [harness])

  useEffect(() => {
    let active = true
    getSheetOpsAsset<Record<string, unknown>>(cfg, 'master_data', 'default')
      .then((res) => {
        if (!active) return
        const raw = res.content_json ?? {}
        setMasterRaw(raw)
        const v = (raw.variables as Record<string, string> | undefined) ?? {}
        setVars({ ...v })
      })
      .catch(() => {
        if (!active) return
        setMasterRaw({})
        setVars({})
      })
    return () => {
      active = false
    }
  }, [cfg.baseUrl, cfg.token, cfg.tenantHint])

  function updateCfg(patch: Partial<TenantWorkbenchConfig>) {
    setDraftCfg((prev) => ({ ...prev, ...patch }))
    setIsDirty(true)
  }

  function updateVar(key: string, value: string) {
    setVars((prev) => ({ ...prev, [key]: value }))
    setIsDirty(true)
  }

  function showToast(msg: string) {
    setToastMsg(msg)
    setTimeout(() => setToastMsg(''), 2600)
  }

  function applyStarterTemplate(tpl: SheetOpsStarterTemplate) {
    setDraftCfg((prev) => ({ ...prev, ...tpl.config }))
    setVars((prev) => ({ ...prev, ...tpl.masterVars }))
    setDraftHarness((prev) => ({
      ...prev,
      handlers: tpl.harness.handlers ?? prev.handlers,
      deadlines: tpl.harness.deadlines ?? prev.deadlines,
    }))
    setIsDirty(true)
    showToast(`Đã nạp khung mẫu "${tpl.label}" vào bản nháp — kiểm tra rồi bấm Lưu thay đổi.`)
  }

  async function handleSaveAll() {
    setErrMsg('')
    setSaving(true)
    try {
      await putSheetOpsAssetJSON(cfg, 'config', 'default', draftCfg)
      const nextMaster = { ...masterRaw, variables: vars }
      await putSheetOpsAssetJSON(cfg, 'master_data', 'default', nextMaster)
      setMasterRaw(nextMaster)
      if (draftHarness && (draftHarness.deadlines || draftHarness.roles || draftHarness.skills || draftHarness.handlers)) {
        await putSheetOpsAssetJSON(cfg, 'harness', 'default', draftHarness)
      }
      setIsDirty(false)
      onRefreshProfiles()
      onRefreshHarness()
      showToast('Đã lưu thành công toàn bộ cài đặt đơn vị.')
    } catch (e) {
      setErrMsg(e instanceof Error ? e.message : 'Không thể lưu cài đặt đơn vị')
    } finally {
      setSaving(false)
    }
  }

  async function handleUploadTemplate(file: File) {
    setErrMsg('')
    try {
      await putSheetOpsTemplateFile(cfg, file)
      onRefreshProfiles()
      showToast(`Đã tải lên mẫu văn bản "${file.name}".`)
    } catch (e) {
      setErrMsg(e instanceof Error ? e.message : 'Không thể tải lên mẫu Word')
    }
  }

  const sources: ReferenceSource[] = draftCfg.reference_sources ?? []
  const weights: WeightOption[] = draftCfg.weight_options ?? []
  const deadlines = draftHarness.deadlines ?? []
  const varKeys = Array.from(new Set([...Object.keys(FRIENDLY_VAR_LABELS), ...Object.keys(vars)]))

  return (
    <div className="space-y-5">
      <div className="sticky top-0 z-20 rounded-xl border border-line bg-surface/95 backdrop-blur px-4 py-3 flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-3">
          <div className="inline-flex rounded-lg border border-line bg-canvas p-0.5 text-xs font-medium">
            <button
              type="button"
              onClick={() => setAdvancedMode(false)}
              className={`px-3 py-1.5 rounded-md cursor-pointer transition-colors ${
                !advancedMode ? 'bg-surface text-ink border border-line' : 'text-ink-muted hover:text-ink'
              }`}
            >
              Cơ bản (Vận hành)
            </button>
            <button
              type="button"
              onClick={() => setAdvancedMode(true)}
              className={`px-3 py-1.5 rounded-md inline-flex items-center gap-1.5 cursor-pointer transition-colors ${
                advancedMode ? 'bg-surface text-ink border border-line' : 'text-ink-muted hover:text-ink'
              }`}
            >
              <Wrench className="w-3.5 h-3.5" /> Nâng cao (IT / Quản trị)
            </button>
          </div>
          {isDirty && (
            <span className="text-xs font-medium text-warn">Có thay đổi chưa lưu</span>
          )}
        </div>

        <Button
          variant="primary"
          size="sm"
          loading={saving}
          disabled={!isDirty}
          onClick={() => void handleSaveAll()}
        >
          <Save className="w-3.5 h-3.5" />
          {saving ? 'Đang lưu...' : 'Lưu thay đổi'}
        </Button>
      </div>

      {errMsg && <InlineAlert tone="danger">{errMsg}</InlineAlert>}
      {toastMsg && (
        <div className="rounded-xl border border-ok/35 bg-ok-soft px-4 py-2.5 text-xs font-medium text-ok flex items-center gap-2">
          <CheckCircle2 className="w-4 h-4 shrink-0" />
          <span>{toastMsg}</span>
        </div>
      )}

      {!advancedMode ? (
        <div className="space-y-5">
          <div className="flex flex-wrap gap-2 border-b border-line pb-3">
            {[
              { id: 'unit' as const, label: '1. Thông tin đơn vị & Người ký', icon: Building2 },
              { id: 'sources' as const, label: '2. Google Sheets ghim & Mẫu Word', icon: Bookmark },
              { id: 'params' as const, label: '3. Tham số định mức, hệ số & Lịch khóa sổ', icon: Sliders },
            ].map((t) => {
              const Icon = t.icon
              const active = basicTab === t.id
              return (
                <button
                  key={t.id}
                  type="button"
                  onClick={() => setBasicTab(t.id)}
                  className={`inline-flex items-center gap-1.5 px-3.5 py-2 rounded-lg text-xs font-medium border transition-colors cursor-pointer ${
                    active
                      ? 'border-brand bg-brand text-white'
                      : 'border-line bg-surface text-ink-muted hover:text-ink'
                  }`}
                >
                  <Icon className="w-3.5 h-3.5" />
                  {t.label}
                </button>
              )
            })}
          </div>

          {basicTab === 'unit' && (
            <div className="space-y-5">
              <div className="rounded-xl border border-line bg-surface p-5 space-y-3">
                <div>
                  <h3 className="text-sm font-semibold text-ink">Nạp nhanh bộ khung mẫu theo lĩnh vực</h3>
                  <p className="text-xs text-ink-subtle mt-0.5">
                    Chọn 1 mẫu phù hợp để tự điền đầu việc, hệ số, biến hồ sơ &amp; lịch khóa sổ vào bản nháp (không ghi đè cho tới khi bấm <strong>Lưu thay đổi</strong>).
                  </p>
                </div>
                <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3">
                  {SHEETOPS_STARTER_TEMPLATES.map((tpl) => (
                    <button
                      key={tpl.id}
                      type="button"
                      onClick={() => applyStarterTemplate(tpl)}
                      className="text-left rounded-lg border border-line bg-canvas p-3 hover:border-brand hover:bg-surface transition-colors cursor-pointer space-y-1"
                    >
                      <div className="text-xs font-semibold text-ink">{tpl.label}</div>
                      <div className="text-[11px] text-ink-muted leading-snug">{tpl.description}</div>
                    </button>
                  ))}
                </div>
              </div>

              <div className="grid grid-cols-1 lg:grid-cols-12 gap-5 items-start">
              <div className="lg:col-span-6 rounded-xl border border-line bg-surface p-5 space-y-4">
                <h3 className="text-sm font-semibold text-ink">Thông tin hiển thị &amp; Phạm vi lọc mặc định</h3>
                <div className="space-y-3">
                  <div>
                    <label className="block text-xs font-medium text-ink-muted mb-1">Tên bàn làm việc của đơn vị</label>
                    <input
                      value={draftCfg.title ?? ''}
                      onChange={(e) => updateCfg({ title: e.target.value })}
                      className="w-full rounded-lg border border-line bg-canvas px-3 py-2 text-sm text-ink focus:border-ink focus:bg-surface focus:outline-none"
                    />
                  </div>
                  <div>
                    <label className="block text-xs font-medium text-ink-muted mb-1">Mô tả ngắn</label>
                    <input
                      value={draftCfg.subtitle ?? ''}
                      onChange={(e) => updateCfg({ subtitle: e.target.value })}
                      className="w-full rounded-lg border border-line bg-canvas px-3 py-2 text-sm text-ink focus:border-ink focus:bg-surface focus:outline-none"
                    />
                  </div>
                  <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                    <div>
                      <label className="block text-xs font-medium text-ink-muted mb-1">Phạm vi lọc mặc định (tên sheet / đơn vị)</label>
                      <input
                        value={draftCfg.default_sheet_filter ?? ''}
                        onChange={(e) => updateCfg({ default_sheet_filter: e.target.value })}
                        placeholder="Để trống = quét toàn bộ sheet"
                        className="w-full rounded-lg border border-line bg-canvas px-3 py-2 text-sm text-ink focus:border-ink focus:bg-surface focus:outline-none"
                      />
                    </div>
                    <div>
                      <label className="block text-xs font-medium text-ink-muted mb-1">Tên tệp xuất mặc định</label>
                      <input
                        value={draftCfg.default_export_title ?? ''}
                        onChange={(e) => updateCfg({ default_export_title: e.target.value })}
                        className="w-full rounded-lg border border-line bg-canvas px-3 py-2 text-sm text-ink focus:border-ink focus:bg-surface focus:outline-none"
                      />
                    </div>
                  </div>
                </div>
              </div>

              <div className="lg:col-span-6 rounded-xl border border-line bg-surface p-5 space-y-4">
                <div>
                  <h3 className="text-sm font-semibold text-ink">Thông tin đơn vị &amp; Người ký văn bản</h3>
                  <p className="text-xs text-ink-subtle mt-0.5">
                    Tự động điền sẵn vào biểu mẫu, tờ trình, quyết định hoặc báo cáo khi xuất hồ sơ.
                  </p>
                </div>
                <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                  {varKeys.map((key) => (
                    <div key={key} className={key === 'kbnn_office' || key === 'org_name' ? 'sm:col-span-2' : ''}>
                      <label className="block text-xs font-medium text-ink-muted mb-1">
                        {FRIENDLY_VAR_LABELS[key] || key}
                      </label>
                      <input
                        value={vars[key] ?? ''}
                        onChange={(e) => updateVar(key, e.target.value)}
                        className="w-full rounded-lg border border-line bg-canvas px-3 py-2 text-sm text-ink focus:border-ink focus:bg-surface focus:outline-none"
                      />
                    </div>
                  ))}
                </div>
              </div>
              </div>
            </div>
          )}

          {basicTab === 'sources' && (
            <div className="grid grid-cols-1 lg:grid-cols-12 gap-5 items-start">
              <div className="lg:col-span-7 rounded-xl border border-line bg-surface p-5 space-y-4">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div>
                    <h3 className="text-sm font-semibold text-ink">Danh sách Google Sheets đã ghim ({sources.length})</h3>
                    <p className="text-xs text-ink-subtle mt-0.5">Hiển thị chọn nhanh 1 chạm bên tab Soát lỗi bảng tính.</p>
                  </div>
                  <Button
                    variant="secondary"
                    size="sm"
                    onClick={() => updateCfg({ reference_sources: [...sources, { name: '', url: '', notes: '' }] })}
                  >
                    <Plus className="w-3.5 h-3.5" /> Thêm bảng tính
                  </Button>
                </div>
                <div className="space-y-2.5">
                  {sources.map((src, idx) => (
                    <div key={idx} className="p-3 rounded-lg border border-line bg-canvas space-y-2 text-xs">
                      <div className="flex items-center gap-2">
                        <input
                          value={src.name}
                          onChange={(e) =>
                            updateCfg({
                              reference_sources: sources.map((x, i) => (i === idx ? { ...x, name: e.target.value } : x)),
                            })
                          }
                          placeholder="Tên bảng tính..."
                          className="flex-1 rounded-md border border-line bg-surface px-2.5 py-1.5 text-ink font-medium"
                        />
                        <button
                          type="button"
                          aria-label="Xóa bảng tính"
                          onClick={() => updateCfg({ reference_sources: sources.filter((_, i) => i !== idx) })}
                          className="p-1.5 text-ink-subtle hover:text-danger cursor-pointer"
                        >
                          <Trash2 className="w-3.5 h-3.5" />
                        </button>
                      </div>
                      <input
                        value={src.url}
                        onChange={(e) =>
                          updateCfg({
                            reference_sources: sources.map((x, i) => (i === idx ? { ...x, url: e.target.value } : x)),
                          })
                        }
                        placeholder="https://docs.google.com/spreadsheets/d/..."
                        className="w-full rounded-md border border-line bg-surface px-2.5 py-1.5 text-ink-muted font-mono text-[11px]"
                      />
                    </div>
                  ))}
                </div>
              </div>

              <div className="lg:col-span-5 rounded-xl border border-line bg-surface p-5 space-y-4">
                <div>
                  <h3 className="text-sm font-semibold text-ink">Mẫu văn bản Word (.docx) ({docxTemplates.length})</h3>
                  <p className="text-xs text-ink-subtle mt-0.5">Tải lên mẫu .docx mới bất cứ khi nào đơn vị cập nhật biểu mẫu.</p>
                </div>
                <div className="space-y-2">
                  {docxTemplates.map((tpl) => (
                    <div key={tpl} className="flex items-center justify-between gap-2 px-3 py-2.5 rounded-lg border border-line bg-canvas text-xs">
                      <span className="flex items-center gap-2 truncate text-ink font-medium">
                        <FileText className="w-4 h-4 text-ink-muted shrink-0" />
                        <span className="truncate">{prettyDocName(tpl)}</span>
                      </span>
                      <button
                        type="button"
                        title="Xóa mẫu"
                        onClick={() =>
                          void deleteSheetOpsAsset(cfg, 'template', tpl).then(() => {
                            onRefreshProfiles()
                            showToast(`Đã xóa mẫu "${tpl}".`)
                          })
                        }
                        className="text-ink-subtle hover:text-danger p-1 cursor-pointer"
                      >
                        <Trash2 className="w-3.5 h-3.5" />
                      </button>
                    </div>
                  ))}
                </div>
                <label className="flex items-center justify-center gap-2 border-2 border-dashed border-line hover:border-ink/40 rounded-xl py-3 px-4 cursor-pointer bg-canvas text-xs font-medium text-ink">
                  <Upload className="w-4 h-4" /> Tải lên mẫu Word (.docx) mới
                  <input
                    type="file"
                    accept=".docx"
                    className="hidden"
                    onChange={(e) => {
                      const f = e.target.files?.[0]
                      if (f) void handleUploadTemplate(f)
                    }}
                  />
                </label>
              </div>
            </div>
          )}

          {basicTab === 'params' && (
            <div className="grid grid-cols-1 lg:grid-cols-12 gap-5 items-start">
              <div className="lg:col-span-6 rounded-xl border border-line bg-surface p-5 space-y-4">
                <h3 className="text-sm font-semibold text-ink">Tham số định mức &amp; Hệ số phân bổ</h3>
                <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                  <div>
                    <label className="block text-xs font-medium text-ink-muted mb-1">Bước làm tròn (ROUNDDOWN)</label>
                    <input
                      type="number"
                      value={draftCfg.rounding_step ?? 1000}
                      onChange={(e) => updateCfg({ rounding_step: Number(e.target.value) || 0 })}
                      className="w-full rounded-lg border border-line bg-canvas px-3 py-2 text-sm font-mono tabular-nums text-right"
                    />
                  </div>
                  <div className="hidden sm:block" />
                  <div>
                    <label className="block text-xs font-medium text-ink-muted mb-1">Định mức kỳ 1 (Q1–Q2)</label>
                    <input
                      value={draftCfg.period1_base ?? ''}
                      onChange={(e) => updateCfg({ period1_base: e.target.value })}
                      className="w-full rounded-lg border border-line bg-canvas px-3 py-2 text-sm font-mono tabular-nums text-right"
                    />
                  </div>
                  <div>
                    <label className="block text-xs font-medium text-ink-muted mb-1">Hệ số thời gian kỳ 1</label>
                    <input
                      value={draftCfg.period1_mult ?? ''}
                      onChange={(e) => updateCfg({ period1_mult: e.target.value })}
                      className="w-full rounded-lg border border-line bg-canvas px-3 py-2 text-sm font-mono tabular-nums text-right"
                    />
                  </div>
                  <div>
                    <label className="block text-xs font-medium text-ink-muted mb-1">Định mức kỳ 2 (Q3–Q4)</label>
                    <input
                      value={draftCfg.period2_base ?? ''}
                      onChange={(e) => updateCfg({ period2_base: e.target.value })}
                      className="w-full rounded-lg border border-line bg-canvas px-3 py-2 text-sm font-mono tabular-nums text-right"
                    />
                  </div>
                  <div>
                    <label className="block text-xs font-medium text-ink-muted mb-1">Hệ số thời gian kỳ 2</label>
                    <input
                      value={draftCfg.period2_mult ?? ''}
                      onChange={(e) => updateCfg({ period2_mult: e.target.value })}
                      className="w-full rounded-lg border border-line bg-canvas px-3 py-2 text-sm font-mono tabular-nums text-right"
                    />
                  </div>
                </div>

                <div className="pt-3 border-t border-line space-y-2">
                  <div className="flex items-center justify-between">
                    <span className="text-xs font-semibold text-ink">Bảng hệ số xếp loại ({weights.length})</span>
                    <Button
                      variant="secondary"
                      size="sm"
                      onClick={() => updateCfg({ weight_options: [...weights, { value: '1.0', label: 'Mức chuẩn (1.0)' }] })}
                    >
                      <Plus className="w-3.5 h-3.5" /> Thêm mức
                    </Button>
                  </div>
                  <div className="space-y-2">
                    {weights.map((w, idx) => (
                      <div key={idx} className="flex items-center gap-2 text-xs">
                        <input
                          value={w.value}
                          onChange={(e) =>
                            updateCfg({
                              weight_options: weights.map((x, i) => (i === idx ? { ...x, value: e.target.value } : x)),
                            })
                          }
                          className="w-20 rounded-md border border-line bg-canvas px-2.5 py-1.5 font-mono tabular-nums text-right"
                        />
                        <input
                          value={w.label}
                          onChange={(e) =>
                            updateCfg({
                              weight_options: weights.map((x, i) => (i === idx ? { ...x, label: e.target.value } : x)),
                            })
                          }
                          className="flex-1 rounded-md border border-line bg-canvas px-2.5 py-1.5"
                        />
                        <button
                          type="button"
                          onClick={() => updateCfg({ weight_options: weights.filter((_, i) => i !== idx) })}
                          className="p-1.5 text-ink-subtle hover:text-danger cursor-pointer"
                        >
                          <Trash2 className="w-3.5 h-3.5" />
                        </button>
                      </div>
                    ))}
                  </div>
                </div>
              </div>

              <div className="lg:col-span-6 rounded-xl border border-line bg-surface p-5 space-y-4">
                <div className="flex items-center justify-between gap-2">
                  <h3 className="text-sm font-semibold text-ink">Lịch mốc thời gian &amp; Khóa sổ ({deadlines.length})</h3>
                  <Button
                    variant="secondary"
                    size="sm"
                    onClick={() => {
                      setDraftHarness((p) => ({ ...p, deadlines: [...deadlines, { schedule: '', title: '' }] }))
                      setIsDirty(true)
                    }}
                  >
                    <Plus className="w-3.5 h-3.5" /> Thêm mốc hạn
                  </Button>
                </div>
                <div className="space-y-2.5">
                  {deadlines.map((d, idx) => (
                    <div key={idx} className="p-3 rounded-lg border border-line bg-canvas space-y-1.5 text-xs">
                      <div className="flex items-center gap-2">
                        <CalendarClock className="w-3.5 h-3.5 text-ink-muted shrink-0" />
                        <input
                          value={d.schedule}
                          onChange={(e) => {
                            setDraftHarness((p) => ({
                              ...p,
                              deadlines: deadlines.map((x, i) => (i === idx ? { ...x, schedule: e.target.value } : x)),
                            }))
                            setIsDirty(true)
                          }}
                          placeholder="VD: 31/01/2027"
                          className="flex-1 rounded-md border border-line bg-surface px-2.5 py-1 font-mono font-semibold text-ink"
                        />
                        <button
                          type="button"
                          onClick={() => {
                            setDraftHarness((p) => ({ ...p, deadlines: deadlines.filter((_, i) => i !== idx) }))
                            setIsDirty(true)
                          }}
                          className="p-1 text-ink-subtle hover:text-danger cursor-pointer"
                        >
                          <Trash2 className="w-3.5 h-3.5" />
                        </button>
                      </div>
                      <input
                        value={d.title}
                        onChange={(e) => {
                          setDraftHarness((p) => ({
                            ...p,
                            deadlines: deadlines.map((x, i) => (i === idx ? { ...x, title: e.target.value } : x)),
                          }))
                          setIsDirty(true)
                        }}
                        placeholder="Nội dung mốc hạn cần nhớ..."
                        className="w-full rounded-md border border-line bg-surface px-2.5 py-1.5 text-ink-muted"
                      />
                    </div>
                  ))}
                </div>
              </div>
            </div>
          )}
        </div>
      ) : (
        <div className="space-y-5">
          <div className="flex flex-wrap gap-2 border-b border-line pb-3">
            {[
              { id: 'prompt' as const, label: 'System Prompt & Chỉ dẫn AI' },
              { id: 'playbook' as const, label: 'Vai trò, Thư viện Skill & Lệnh tắt' },
              { id: 'rules' as const, label: 'Bộ luật kiểm toán chi tiết' },
            ].map((t) => (
              <button
                key={t.id}
                type="button"
                onClick={() => setAdvTab(t.id)}
                className={`px-3.5 py-2 rounded-lg text-xs font-medium border transition-colors cursor-pointer ${
                  advTab === t.id
                    ? 'border-brand bg-brand text-white'
                    : 'border-line bg-surface text-ink-muted hover:text-ink'
                }`}
              >
                {t.label}
              </button>
            ))}
          </div>

          {advTab === 'prompt' && (
            <div className="rounded-xl border border-line bg-surface p-5 space-y-3">
              <label className="flex items-center gap-1.5 text-sm font-semibold text-ink">
                <Sparkles className="w-4 h-4 text-ink-muted" />
                System Prompt &amp; Quy ước nghiệp vụ cho AI (EAIS)
              </label>
              <textarea
                rows={12}
                value={draftCfg.system_prompt ?? ''}
                onChange={(e) => updateCfg({ system_prompt: e.target.value })}
                className="w-full rounded-lg border border-line bg-canvas px-3.5 py-2.5 text-xs font-mono text-ink leading-relaxed resize-y focus:border-ink focus:bg-surface focus:outline-none"
              />
            </div>
          )}

          {advTab === 'playbook' && (
            <SheetOpsPlaybookTab cfg={cfg} harness={harness} onRefresh={onRefreshHarness} />
          )}

          {advTab === 'rules' && (
            <SheetOpsRulesTab
              cfg={cfg}
              ruleProfiles={ruleProfiles}
              ruleLabels={ruleLabels}
              docxTemplates={docxTemplates}
              onRefresh={onRefreshProfiles}
            />
          )}
        </div>
      )}
    </div>
  )
}
