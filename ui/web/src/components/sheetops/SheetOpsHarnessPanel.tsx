import { Bookmark, Database, Plus, Save, Sliders, Sparkles, Trash2 } from 'lucide-react'
import { useEffect, useState } from 'react'
import type { ClientConfig } from '../../api/client'
import {
  getSheetOpsAsset,
  putSheetOpsAssetJSON,
  type ReferenceSource,
  type TenantWorkbenchConfig,
  type WeightOption,
} from '../../api/sheetops'
import { Button } from '../ui/Button'
import { InlineAlert } from '../ui/InlineAlert'
import { SectionCard } from '../ui/SectionCard'

interface SheetOpsHarnessPanelProps {
  cfg: ClientConfig
  tenantCfg?: TenantWorkbenchConfig
  onRefresh: () => void
}

interface VarRow {
  key: string
  value: string
}

export function SheetOpsHarnessPanel({ cfg, tenantCfg, onRefresh }: SheetOpsHarnessPanelProps) {
  const [draft, setDraft] = useState<TenantWorkbenchConfig>(tenantCfg ?? {})
  const [masterRaw, setMasterRaw] = useState<Record<string, unknown>>({})
  const [varRows, setVarRows] = useState<VarRow[]>([])
  const [saving, setSaving] = useState(false)
  const [savingVars, setSavingVars] = useState(false)
  const [errMsg, setErrMsg] = useState('')
  const [okMsg, setOkMsg] = useState('')

  useEffect(() => {
    setDraft(tenantCfg ?? {})
  }, [tenantCfg])

  useEffect(() => {
    let active = true
    getSheetOpsAsset<Record<string, unknown>>(cfg, 'master_data', 'default')
      .then((res) => {
        if (!active) return
        const raw = res.content_json ?? {}
        setMasterRaw(raw)
        const vars = (raw.variables as Record<string, string> | undefined) ?? {}
        setVarRows(Object.entries(vars).map(([key, value]) => ({ key, value: String(value ?? '') })))
      })
      .catch(() => {
        if (!active) return
        setMasterRaw({})
        setVarRows([])
      })
    return () => {
      active = false
    }
  }, [cfg.baseUrl, cfg.token, cfg.tenantHint])

  const sources: ReferenceSource[] = draft.reference_sources ?? []
  const weights: WeightOption[] = draft.weight_options ?? []

  async function handleSaveConfig() {
    setErrMsg('')
    setOkMsg('')
    setSaving(true)
    try {
      await putSheetOpsAssetJSON(cfg, 'config', 'default', draft)
      onRefresh()
      setOkMsg('Đã lưu hồ sơ Harness & tham số hệ thống vào PostgreSQL.')
    } catch (e) {
      setErrMsg(e instanceof Error ? e.message : 'Không thể lưu cấu hình Harness')
    } finally {
      setSaving(false)
    }
  }

  async function handleSaveMasterVars() {
    setErrMsg('')
    setOkMsg('')
    setSavingVars(true)
    try {
      const nextVars: Record<string, string> = {}
      for (const row of varRows) {
        const k = row.key.trim()
        if (k) nextVars[k] = row.value
      }
      const nextPayload = { ...masterRaw, variables: nextVars }
      await putSheetOpsAssetJSON(cfg, 'master_data', 'default', nextPayload)
      setMasterRaw(nextPayload)
      setOkMsg('Đã lưu danh sách biến dùng chung — mọi mẫu văn bản xuất ra sẽ tự động cập nhật theo giá trị mới.')
    } catch (e) {
      setErrMsg(e instanceof Error ? e.message : 'Không thể lưu biến dùng chung')
    } finally {
      setSavingVars(false)
    }
  }

  return (
    <div className="space-y-5">
      {errMsg && <InlineAlert tone="danger">{errMsg}</InlineAlert>}
      {okMsg && <InlineAlert tone="success">{okMsg}</InlineAlert>}

      <div className="grid grid-cols-1 lg:grid-cols-12 gap-5 items-start">
        <div className="lg:col-span-7 space-y-5">
          <SectionCard
            title="Hồ sơ Không gian & Chỉ dẫn Hệ thống (Personal / Tenant Harness)"
            actions={
              <Button variant="brand" size="sm" disabled={saving} onClick={() => void handleSaveConfig()}>
                <Save className="w-3.5 h-3.5" />
                {saving ? 'Đang lưu...' : 'Lưu hồ sơ'}
              </Button>
            }
          >
            <div className="space-y-4">
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <div>
                  <label className="block text-xs font-medium text-ink-muted mb-1">Tên không gian làm việc</label>
                  <input
                    value={draft.title ?? ''}
                    onChange={(e) => setDraft({ ...draft, title: e.target.value })}
                    placeholder="VD: Bàn làm việc Số liệu & Hồ sơ"
                    className="w-full rounded-control border border-line bg-surface px-3 py-2 text-sm text-ink"
                  />
                </div>
                <div>
                  <label className="block text-xs font-medium text-ink-muted mb-1">Phạm vi lọc sheet mặc định</label>
                  <input
                    value={draft.default_sheet_filter ?? ''}
                    onChange={(e) => setDraft({ ...draft, default_sheet_filter: e.target.value })}
                    placeholder="Để trống = quét toàn bộ sheet"
                    className="w-full rounded-control border border-line bg-surface px-3 py-2 text-sm text-ink"
                  />
                </div>
              </div>

              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <div>
                  <label className="block text-xs font-medium text-ink-muted mb-1">Mô tả ngắn</label>
                  <input
                    value={draft.subtitle ?? ''}
                    onChange={(e) => setDraft({ ...draft, subtitle: e.target.value })}
                    placeholder="Mô tả mục tiêu xử lý số liệu của không gian này..."
                    className="w-full rounded-control border border-line bg-surface px-3 py-2 text-sm text-ink"
                  />
                </div>
                <div>
                  <label className="block text-xs font-medium text-ink-muted mb-1">Tên tệp xuất mặc định</label>
                  <input
                    value={draft.default_export_title ?? ''}
                    onChange={(e) => setDraft({ ...draft, default_export_title: e.target.value })}
                    placeholder="VD: ho_so_xuat"
                    className="w-full rounded-control border border-line bg-surface px-3 py-2 text-sm text-ink"
                  />
                </div>
              </div>

              <div>
                <label className="flex items-center gap-1.5 text-xs font-medium text-ink-muted mb-1">
                  <Sparkles className="w-3.5 h-3.5 text-accent" />
                  Chỉ dẫn hệ thống / Quy ước nghiệp vụ riêng (System Harness)
                </label>
                <textarea
                  rows={5}
                  value={draft.system_prompt ?? ''}
                  onChange={(e) => setDraft({ ...draft, system_prompt: e.target.value })}
                  placeholder="Nhập vai trò, nguyên tắc kiểm soát số liệu, quy chuẩn thể thức hoặc ghi chú khi thay đổi tài liệu / biểu mẫu..."
                  className="w-full rounded-control border border-line bg-surface px-3 py-2 text-xs text-ink leading-relaxed"
                />
                <p className="text-[11px] text-ink-subtle mt-1">
                  Lưu riêng theo từng tenant trong PostgreSQL — thay đổi quy định hoặc đổi bộ tài liệu không cần sửa code.
                </p>
              </div>
            </div>
          </SectionCard>

          <SectionCard
            title={`Nguồn bảng tính & Tài liệu đã ghim (${sources.length})`}
            actions={
              <Button
                variant="secondary"
                size="sm"
                onClick={() => setDraft({ ...draft, reference_sources: [...sources, { name: '', url: '', notes: '' }] })}
              >
                <Plus className="w-3.5 h-3.5" /> Thêm nguồn
              </Button>
            }
          >
            {sources.length === 0 ? (
              <div className="py-6 text-center text-xs text-ink-subtle flex flex-col items-center gap-1.5">
                <Bookmark className="w-5 h-5 text-ink-subtle" />
                <span>Chưa ghim nguồn bảng tính nào. Thêm link Google Sheets hay dùng để chọn nhanh 1 chạm khi kiểm toán.</span>
              </div>
            ) : (
              <div className="space-y-2.5">
                {sources.map((src, idx) => (
                  <div key={idx} className="grid grid-cols-12 gap-2 items-center p-2.5 rounded-control border border-line bg-surface-muted/20 text-xs">
                    <input
                      value={src.name}
                      onChange={(e) =>
                        setDraft({
                          ...draft,
                          reference_sources: sources.map((x, i) => (i === idx ? { ...x, name: e.target.value } : x)),
                        })
                      }
                      placeholder="Tên bảng tính / tài liệu"
                      className="col-span-4 rounded border border-line bg-surface px-2 py-1.5 text-ink"
                    />
                    <input
                      value={src.url}
                      onChange={(e) =>
                        setDraft({
                          ...draft,
                          reference_sources: sources.map((x, i) => (i === idx ? { ...x, url: e.target.value } : x)),
                        })
                      }
                      placeholder="https://docs.google.com/spreadsheets/d/..."
                      className="col-span-7 rounded border border-line bg-surface px-2 py-1.5 text-ink font-mono"
                    />
                    <button
                      type="button"
                      onClick={() => setDraft({ ...draft, reference_sources: sources.filter((_, i) => i !== idx) })}
                      className="col-span-1 text-ink-subtle hover:text-danger flex justify-center"
                    >
                      <Trash2 className="w-3.5 h-3.5" />
                    </button>
                  </div>
                ))}
              </div>
            )}
          </SectionCard>
        </div>

        <div className="lg:col-span-5 space-y-5">
          <SectionCard
            title={`Biến dùng chung điền mẫu văn bản (${varRows.length})`}
            actions={
              <div className="flex items-center gap-1.5">
                <Button
                  variant="secondary"
                  size="sm"
                  onClick={() => setVarRows((prev) => [...prev, { key: '', value: '' }])}
                >
                  <Plus className="w-3 h-3" /> Thêm
                </Button>
                <Button variant="primary" size="sm" disabled={savingVars} onClick={() => void handleSaveMasterVars()}>
                  <Save className="w-3 h-3" /> {savingVars ? 'Lưu...' : 'Lưu biến'}
                </Button>
              </div>
            }
          >
            <div className="space-y-3">
              <div className="flex items-start gap-1.5 text-xs text-ink-subtle leading-relaxed">
                <Database className="w-3.5 h-3.5 shrink-0 mt-0.5" />
                <span>
                  Tự động bơm vào các biến <span className="font-mono">{'{{ten_bien}}'}</span> trong mẫu Word khi xuất hồ sơ. Đổi tên đơn vị, người ký hoặc mã số tại đây mà không sửa mẫu.
                </span>
              </div>
              {varRows.length === 0 ? (
                <div className="py-5 text-center text-xs text-ink-subtle border border-dashed border-line rounded-control">
                  Chưa có biến dùng chung nào. Bấm <strong>Thêm</strong> để khai báo (VD: <span className="font-mono">signer_name</span>, <span className="font-mono">org_name</span>).
                </div>
              ) : (
                <div className="space-y-1.5 max-h-[240px] overflow-y-auto pr-1">
                  {varRows.map((row, idx) => (
                    <div key={idx} className="grid grid-cols-12 gap-1.5 items-center text-xs">
                      <input
                        value={row.key}
                        onChange={(e) => setVarRows((p) => p.map((x, i) => (i === idx ? { ...x, key: e.target.value } : x)))}
                        placeholder="ten_bien"
                        className="col-span-5 rounded border border-line bg-surface px-2 py-1 font-mono"
                      />
                      <input
                        value={row.value}
                        onChange={(e) => setVarRows((p) => p.map((x, i) => (i === idx ? { ...x, value: e.target.value } : x)))}
                        placeholder="Giá trị điền vào mẫu"
                        className="col-span-6 rounded border border-line bg-surface px-2 py-1"
                      />
                      <button
                        type="button"
                        onClick={() => setVarRows((p) => p.filter((_, i) => i !== idx))}
                        className="col-span-1 text-ink-subtle hover:text-danger flex justify-center"
                      >
                        <Trash2 className="w-3.5 h-3.5" />
                      </button>
                    </div>
                  ))}
                </div>
              )}
            </div>
          </SectionCard>

          <SectionCard title="Tham số tính toán động (Bộ chia quỹ & Cân đối)">
            <div className="space-y-4">
              <div className="flex items-center gap-1.5 text-xs text-ink-subtle">
                <Sliders className="w-3.5 h-3.5" />
                <span>Mọi mức làm tròn, mốc cơ sở và hệ số đều đọc từ cấu hình này.</span>
              </div>
              <div>
                <label className="block text-xs font-medium text-ink-muted mb-1">Bước làm tròn (ROUNDDOWN)</label>
                <input
                  type="number"
                  value={draft.rounding_step ?? 1000}
                  onChange={(e) => setDraft({ ...draft, rounding_step: Number(e.target.value) || 0 })}
                  className="w-full rounded-control border border-line bg-surface px-3 py-2 text-sm text-ink font-mono"
                />
              </div>
              <div className="grid grid-cols-2 gap-3">
                <div>
                  <label className="block text-xs font-medium text-ink-muted mb-1">Mốc cơ sở kỳ 1</label>
                  <input
                    value={draft.period1_base ?? ''}
                    onChange={(e) => setDraft({ ...draft, period1_base: e.target.value })}
                    placeholder="VD: 1"
                    className="w-full rounded-control border border-line bg-surface px-2.5 py-1.5 text-xs font-mono"
                  />
                </div>
                <div>
                  <label className="block text-xs font-medium text-ink-muted mb-1">Hệ số thời gian kỳ 1</label>
                  <input
                    value={draft.period1_mult ?? ''}
                    onChange={(e) => setDraft({ ...draft, period1_mult: e.target.value })}
                    placeholder="VD: 1"
                    className="w-full rounded-control border border-line bg-surface px-2.5 py-1.5 text-xs font-mono"
                  />
                </div>
                <div>
                  <label className="block text-xs font-medium text-ink-muted mb-1">Mốc cơ sở kỳ 2</label>
                  <input
                    value={draft.period2_base ?? ''}
                    onChange={(e) => setDraft({ ...draft, period2_base: e.target.value })}
                    placeholder="VD: 0"
                    className="w-full rounded-control border border-line bg-surface px-2.5 py-1.5 text-xs font-mono"
                  />
                </div>
                <div>
                  <label className="block text-xs font-medium text-ink-muted mb-1">Hệ số thời gian kỳ 2</label>
                  <input
                    value={draft.period2_mult ?? ''}
                    onChange={(e) => setDraft({ ...draft, period2_mult: e.target.value })}
                    placeholder="VD: 0"
                    className="w-full rounded-control border border-line bg-surface px-2.5 py-1.5 text-xs font-mono"
                  />
                </div>
              </div>

              <div className="space-y-2 pt-2 border-t border-line">
                <div className="flex items-center justify-between">
                  <span className="text-xs font-semibold text-ink">Bảng hệ số phân bổ ({weights.length})</span>
                  <Button
                    variant="secondary"
                    size="sm"
                    onClick={() => setDraft({ ...draft, weight_options: [...weights, { value: '1.0', label: 'Mức chuẩn (1.0)' }] })}
                  >
                    <Plus className="w-3 h-3" /> Thêm mức
                  </Button>
                </div>
                <div className="space-y-1.5">
                  {weights.map((w, idx) => (
                    <div key={idx} className="grid grid-cols-12 gap-2 items-center text-xs">
                      <input
                        value={w.value}
                        onChange={(e) =>
                          setDraft({
                            ...draft,
                            weight_options: weights.map((x, i) => (i === idx ? { ...x, value: e.target.value } : x)),
                          })
                        }
                        placeholder="1.0"
                        className="col-span-3 rounded border border-line bg-surface px-2 py-1 font-mono"
                      />
                      <input
                        value={w.label}
                        onChange={(e) =>
                          setDraft({
                            ...draft,
                            weight_options: weights.map((x, i) => (i === idx ? { ...x, label: e.target.value } : x)),
                          })
                        }
                        placeholder="Nhãn hiển thị"
                        className="col-span-8 rounded border border-line bg-surface px-2 py-1"
                      />
                      <button
                        type="button"
                        onClick={() => setDraft({ ...draft, weight_options: weights.filter((_, i) => i !== idx) })}
                        className="col-span-1 text-ink-subtle hover:text-danger flex justify-center"
                      >
                        <Trash2 className="w-3.5 h-3.5" />
                      </button>
                    </div>
                  ))}
                </div>
              </div>
            </div>
          </SectionCard>
        </div>
      </div>
    </div>
  )
}
