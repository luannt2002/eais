import { BookOpen, FileText, Plus, Save, Trash2, Upload, X } from 'lucide-react'
import { useEffect, useState } from 'react'
import type { ClientConfig } from '../../api/client'
import {
  type AuditRuleSetDTO,
  deleteSheetOpsAsset,
  getSheetOpsAsset,
  putSheetOpsAssetJSON,
  putSheetOpsTemplateFile,
} from '../../api/sheetops'
import { Button } from '../ui/Button'
import { InlineAlert } from '../ui/InlineAlert'
import { SectionCard } from '../ui/SectionCard'

interface SheetOpsRulesTabProps {
  cfg: ClientConfig
  ruleProfiles: string[]
  ruleLabels?: Record<string, string>
  docxTemplates: string[]
  onRefresh: () => void
}

function prettyRuleName(name: string) {
  return name.replace(/\.json$/i, '').replace(/_/g, ' ')
}

function prettyDocName(name: string) {
  return name.replace(/\.docx$/i, '').replace(/_/g, ' ')
}

function TagEditor({
  label,
  placeholder,
  items,
  onChange,
}: {
  label: string
  placeholder: string
  items: string[]
  onChange: (next: string[]) => void
}) {
  const [draft, setDraft] = useState('')
  function addTag() {
    const v = draft.trim()
    if (!v || items.includes(v)) return
    onChange([...items, v])
    setDraft('')
  }
  return (
    <div className="space-y-1.5">
      <label className="block text-xs font-medium text-ink-muted">{label}</label>
      <div className="flex flex-wrap gap-1.5 min-h-[32px] p-2 rounded-control border border-line bg-surface-muted/20">
        {items.length === 0 && <span className="text-xs text-ink-subtle">Chưa có mục nào</span>}
        {items.map((item) => (
          <span key={item} className="inline-flex items-center gap-1 px-2 py-0.5 rounded bg-surface border border-line text-xs text-ink">
            {item}
            <button type="button" onClick={() => onChange(items.filter((x) => x !== item))} className="text-ink-subtle hover:text-danger">
              <X className="w-3 h-3" />
            </button>
          </span>
        ))}
      </div>
      <div className="flex gap-1.5">
        <input
          value={draft}
          onChange={(e) => setDraft(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter') {
              e.preventDefault()
              addTag()
            }
          }}
          placeholder={placeholder}
          className="flex-1 rounded-control border border-line bg-surface px-2.5 py-1.5 text-xs text-ink"
        />
        <Button variant="secondary" size="sm" onClick={addTag}>
          <Plus className="w-3.5 h-3.5" /> Thêm
        </Button>
      </div>
    </div>
  )
}

export function SheetOpsRulesTab({ cfg, ruleProfiles, ruleLabels = {}, docxTemplates, onRefresh }: SheetOpsRulesTabProps) {
  const [selectedRule, setSelectedRule] = useState(ruleProfiles[0] || '')
  const [rule, setRule] = useState<AuditRuleSetDTO>({})
  const [loading, setLoading] = useState(false)
  const [saving, setSaving] = useState(false)
  const [newRuleSlug, setNewRuleSlug] = useState('')
  const [errMsg, setErrMsg] = useState('')
  const [okMsg, setOkMsg] = useState('')

  useEffect(() => {
    if (!selectedRule && ruleProfiles.length > 0) {
      setSelectedRule(ruleProfiles[0] ?? '')
    }
  }, [ruleProfiles, selectedRule])

  useEffect(() => {
    if (!selectedRule) return
    let active = true
    setLoading(true)
    setErrMsg('')
    setOkMsg('')
    getSheetOpsAsset<AuditRuleSetDTO>(cfg, 'rule', selectedRule)
      .then((res) => {
        if (active) setRule(res.content_json ?? {})
      })
      .catch((e) => {
        if (active) setErrMsg(e instanceof Error ? e.message : 'Không tải được chi tiết bộ luật')
      })
      .finally(() => {
        if (active) setLoading(false)
      })
    return () => {
      active = false
    }
  }, [cfg.baseUrl, cfg.token, cfg.tenantHint, selectedRule])

  async function handleSaveRule() {
    if (!selectedRule) return
    setErrMsg('')
    setOkMsg('')
    setSaving(true)
    try {
      await putSheetOpsAssetJSON(cfg, 'rule', selectedRule, rule)
      setOkMsg(`Đã lưu bộ luật "${rule.label || prettyRuleName(selectedRule)}" thành công.`)
      onRefresh()
    } catch (e) {
      setErrMsg(e instanceof Error ? e.message : 'Lỗi lưu bộ luật')
    } finally {
      setSaving(false)
    }
  }

  async function handleCreateRule() {
    const clean = newRuleSlug.trim().toLowerCase().replace(/[^a-z0-9_]+/g, '_').replace(/^_|_$/g, '')
    if (!clean) return
    const fileName = clean.endsWith('.json') ? clean : `${clean}.json`
    setErrMsg('')
    setOkMsg('')
    try {
      await putSheetOpsAssetJSON(cfg, 'rule', fileName, {
        label: newRuleSlug.trim(),
        total_row_keywords: ['tổng', 'cộng', 'tổng cộng'],
      })
      setNewRuleSlug('')
      setSelectedRule(fileName)
      onRefresh()
      setOkMsg(`Đã tạo bộ luật mới "${newRuleSlug.trim()}".`)
    } catch (e) {
      setErrMsg(e instanceof Error ? e.message : 'Không tạo được bộ luật mới')
    }
  }

  async function handleDeleteRule(name: string) {
    setErrMsg('')
    setOkMsg('')
    try {
      await deleteSheetOpsAsset(cfg, 'rule', name)
      if (selectedRule === name) {
        setSelectedRule(ruleProfiles.find((x) => x !== name) || '')
      }
      onRefresh()
      setOkMsg(`Đã xóa bộ luật "${prettyRuleName(name)}".`)
    } catch (e) {
      setErrMsg(e instanceof Error ? e.message : 'Không xóa được bộ luật')
    }
  }

  async function handleUploadTemplate(file: File) {
    setErrMsg('')
    setOkMsg('')
    try {
      await putSheetOpsTemplateFile(cfg, file)
      onRefresh()
      setOkMsg(`Đã tải lên mẫu "${file.name}".`)
    } catch (e) {
      setErrMsg(e instanceof Error ? e.message : 'Lỗi tải lên mẫu Word')
    }
  }

  const fkRules = rule.foreign_key_rules ?? []
  const threshRules = rule.threshold_rules ?? []

  return (
    <div className="grid grid-cols-1 lg:grid-cols-12 gap-5 items-start">
      <div className="lg:col-span-4 space-y-4">
        <SectionCard title={`Bộ luật kiểm toán (${ruleProfiles.length})`}>
          <div className="space-y-2">
            {ruleProfiles.map((name) => (
              <div
                key={name}
                className={`flex items-center justify-between gap-2 px-3 py-2 rounded-control border text-xs cursor-pointer transition-colors ${
                  selectedRule === name
                    ? 'border-accent bg-accent-soft text-accent font-semibold'
                    : 'border-line bg-surface hover:bg-surface-muted/40 text-ink'
                }`}
                onClick={() => setSelectedRule(name)}
              >
                <span className="flex items-center gap-2 truncate">
                  <BookOpen className="w-3.5 h-3.5 shrink-0" />
                  <span className="truncate">{ruleLabels[name] || prettyRuleName(name)}</span>
                </span>
                <button
                  type="button"
                  title="Xóa bộ luật"
                  onClick={(e) => {
                    e.stopPropagation()
                    void handleDeleteRule(name)
                  }}
                  className="text-ink-subtle hover:text-danger p-0.5"
                >
                  <Trash2 className="w-3.5 h-3.5" />
                </button>
              </div>
            ))}
            <div className="flex gap-1.5 pt-2 border-t border-line">
              <input
                value={newRuleSlug}
                onChange={(e) => setNewRuleSlug(e.target.value)}
                placeholder="Tên bộ luật mới..."
                className="flex-1 rounded-control border border-line bg-surface px-2.5 py-1.5 text-xs text-ink"
              />
              <Button variant="secondary" size="sm" disabled={!newRuleSlug.trim()} onClick={() => void handleCreateRule()}>
                <Plus className="w-3.5 h-3.5" /> Tạo
              </Button>
            </div>
          </div>
        </SectionCard>

        <SectionCard title={`Mẫu văn bản Word (${docxTemplates.length})`}>
          <div className="space-y-2">
            {docxTemplates.map((tpl) => (
              <div key={tpl} className="flex items-center justify-between gap-2 px-3 py-2 rounded-control border border-line bg-surface text-xs">
                <span className="flex items-center gap-2 truncate text-ink">
                  <FileText className="w-3.5 h-3.5 text-accent shrink-0" />
                  <span className="truncate">{prettyDocName(tpl)}</span>
                </span>
                <button
                  type="button"
                  title="Xóa mẫu"
                  onClick={() => void deleteSheetOpsAsset(cfg, 'template', tpl).then(onRefresh)}
                  className="text-ink-subtle hover:text-danger p-0.5"
                >
                  <Trash2 className="w-3.5 h-3.5" />
                </button>
              </div>
            ))}
            <label className="flex items-center justify-center gap-1.5 border border-dashed border-line rounded-control py-2 px-3 cursor-pointer hover:bg-surface-muted/40 text-xs font-medium text-accent">
              <Upload className="w-3.5 h-3.5" /> Tải lên mẫu Word (.docx) mới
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
        </SectionCard>
      </div>

      <div className="lg:col-span-8">
        <SectionCard
          title={selectedRule ? `Chi tiết bộ luật: ${rule.label || prettyRuleName(selectedRule)}` : 'Chọn một bộ luật bên trái để xem'}
          actions={
            selectedRule && (
              <Button variant="primary" size="sm" disabled={saving || loading} onClick={() => void handleSaveRule()}>
                <Save className="w-3.5 h-3.5" />
                {saving ? 'Đang lưu...' : 'Lưu thay đổi'}
              </Button>
            )
          }
        >
          {errMsg && <div className="mb-3"><InlineAlert tone="danger">{errMsg}</InlineAlert></div>}
          {okMsg && <div className="mb-3"><InlineAlert tone="success">{okMsg}</InlineAlert></div>}

          {!selectedRule ? (
            <p className="text-xs text-ink-subtle py-8 text-center">Chọn một bộ luật ở cột bên trái để xem và chỉnh sửa trực quan.</p>
          ) : loading ? (
            <p className="text-xs text-ink-subtle py-8 text-center">Đang tải cấu hình bộ luật...</p>
          ) : (
            <div className="space-y-5">
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
                <div>
                  <label className="block text-xs font-medium text-ink-muted mb-1">Tên hiển thị bộ luật</label>
                  <input
                    value={rule.label ?? ''}
                    onChange={(e) => setRule({ ...rule, label: e.target.value })}
                    placeholder={prettyRuleName(selectedRule)}
                    className="w-full rounded-control border border-line bg-surface px-3 py-2 text-sm text-ink"
                  />
                </div>
                <div>
                  <label className="block text-xs font-medium text-ink-muted mb-1">Lọc riêng 1 đơn vị / tên sheet</label>
                  <input
                    value={rule.sheet_filter ?? ''}
                    onChange={(e) => setRule({ ...rule, sheet_filter: e.target.value })}
                    placeholder="Tên phạm vi lọc (để trống = quét hết)"
                    className="w-full rounded-control border border-line bg-surface px-3 py-2 text-sm text-ink"
                  />
                </div>
              </div>

              <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
                <TagEditor
                  label="Các sheet cấm số âm"
                  placeholder="Nhập tên sheet cần chặn số âm..."
                  items={rule.no_negative_sheets ?? []}
                  onChange={(no_negative_sheets) => setRule({ ...rule, no_negative_sheets })}
                />
                <TagEditor
                  label="Cột mã cần giữ số 0 đầu / chống E+12"
                  placeholder="Nhập tiêu đề cột mã / số tài khoản..."
                  items={rule.text_code_headers ?? []}
                  onChange={(text_code_headers) => setRule({ ...rule, text_code_headers })}
                />
                <TagEditor
                  label="Các sheet tổng hợp (lọc theo dòng đơn vị)"
                  placeholder="Nhập tên sheet tổng hợp..."
                  items={rule.summary_sheets ?? []}
                  onChange={(summary_sheets) => setRule({ ...rule, summary_sheets })}
                />
                <TagEditor
                  label="Từ khóa nhận diện dòng tổng"
                  placeholder="VD: tổng, tổng cộng, total..."
                  items={rule.total_row_keywords ?? []}
                  onChange={(total_row_keywords) => setRule({ ...rule, total_row_keywords })}
                />
              </div>

              <div className="space-y-2 pt-2 border-t border-line">
                <div className="flex items-center justify-between">
                  <span className="text-xs font-semibold text-ink">Quy tắc Khóa ngoại liên sheet ({fkRules.length})</span>
                  <Button
                    variant="secondary"
                    size="sm"
                    onClick={() =>
                      setRule({
                        ...rule,
                        foreign_key_rules: [...fkRules, { from_sheet: '', from_header: '', to_sheet: '', to_header: '', start_row: 2 }],
                      })
                    }
                  >
                    <Plus className="w-3 h-3" /> Thêm khóa ngoại
                  </Button>
                </div>
                {fkRules.length > 0 && (
                  <div className="space-y-2.5">
                    {fkRules.map((fk, idx) => (
                      <div key={idx} className="p-2.5 rounded-control border border-line bg-surface-muted/20 space-y-2 text-xs">
                        <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
                          <div>
                            <label className="block text-[11px] text-ink-subtle mb-0.5">Sheet nguồn</label>
                            <input
                              value={fk.from_sheet}
                              onChange={(e) => setRule({ ...rule, foreign_key_rules: fkRules.map((x, i) => (i === idx ? { ...x, from_sheet: e.target.value } : x)) })}
                              className="w-full rounded border border-line bg-surface px-2 py-1"
                            />
                          </div>
                          <div>
                            <label className="block text-[11px] text-ink-subtle mb-0.5">Cột nguồn</label>
                            <input
                              value={fk.from_header || fk.from_col || ''}
                              onChange={(e) => setRule({ ...rule, foreign_key_rules: fkRules.map((x, i) => (i === idx ? { ...x, from_header: e.target.value } : x)) })}
                              className="w-full rounded border border-line bg-surface px-2 py-1"
                            />
                          </div>
                        </div>
                        <div className="grid grid-cols-12 gap-2 items-end">
                          <div className="col-span-5">
                            <label className="block text-[11px] text-ink-subtle mb-0.5">Sheet đích</label>
                            <input
                              value={fk.to_sheet}
                              onChange={(e) => setRule({ ...rule, foreign_key_rules: fkRules.map((x, i) => (i === idx ? { ...x, to_sheet: e.target.value } : x)) })}
                              className="w-full rounded border border-line bg-surface px-2 py-1"
                            />
                          </div>
                          <div className="col-span-4">
                            <label className="block text-[11px] text-ink-subtle mb-0.5">Cột đích</label>
                            <input
                              value={fk.to_header || fk.to_col || ''}
                              onChange={(e) => setRule({ ...rule, foreign_key_rules: fkRules.map((x, i) => (i === idx ? { ...x, to_header: e.target.value } : x)) })}
                              className="w-full rounded border border-line bg-surface px-2 py-1"
                            />
                          </div>
                          <div className="col-span-2">
                            <label className="block text-[11px] text-ink-subtle mb-0.5">Từ dòng</label>
                            <input
                              type="number"
                              value={fk.start_row}
                              onChange={(e) => setRule({ ...rule, foreign_key_rules: fkRules.map((x, i) => (i === idx ? { ...x, start_row: Number(e.target.value) || 2 } : x)) })}
                              className="w-full rounded border border-line bg-surface px-1.5 py-1 text-center font-mono"
                            />
                          </div>
                          <button
                            type="button"
                            title="Xóa quy tắc"
                            onClick={() => setRule({ ...rule, foreign_key_rules: fkRules.filter((_, i) => i !== idx) })}
                            className="col-span-1 py-1.5 text-ink-subtle hover:text-danger flex justify-center"
                          >
                            <Trash2 className="w-3.5 h-3.5" />
                          </button>
                        </div>
                      </div>
                    ))}
                  </div>
                )}
              </div>

              <div className="space-y-2 pt-2 border-t border-line">
                <div className="flex items-center justify-between">
                  <span className="text-xs font-semibold text-ink">Quy tắc Ngưỡng trần tối đa theo cột ({threshRules.length})</span>
                  <Button
                    variant="secondary"
                    size="sm"
                    onClick={() =>
                      setRule({
                        ...rule,
                        threshold_rules: [...threshRules, { sheet: '', col_header: '', start_row: 2, max_value: 0 }],
                      })
                    }
                  >
                    <Plus className="w-3 h-3" /> Thêm ngưỡng trần
                  </Button>
                </div>
                {threshRules.length > 0 && (
                  <div className="space-y-2.5">
                    {threshRules.map((th, idx) => (
                      <div key={idx} className="p-2.5 rounded-control border border-line bg-surface-muted/20 space-y-2 text-xs">
                        <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
                          <div>
                            <label className="block text-[11px] text-ink-subtle mb-0.5">Tên sheet</label>
                            <input
                              value={th.sheet}
                              onChange={(e) => setRule({ ...rule, threshold_rules: threshRules.map((x, i) => (i === idx ? { ...x, sheet: e.target.value } : x)) })}
                              className="w-full rounded border border-line bg-surface px-2 py-1"
                            />
                          </div>
                          <div>
                            <label className="block text-[11px] text-ink-subtle mb-0.5">Tên cột kiểm tra</label>
                            <input
                              value={th.col_header || th.col || ''}
                              onChange={(e) => setRule({ ...rule, threshold_rules: threshRules.map((x, i) => (i === idx ? { ...x, col_header: e.target.value } : x)) })}
                              className="w-full rounded border border-line bg-surface px-2 py-1"
                            />
                          </div>
                        </div>
                        <div className="grid grid-cols-12 gap-2 items-end">
                          <div className="col-span-6">
                            <label className="block text-[11px] text-ink-subtle mb-0.5">Giá trị tối đa</label>
                            <input
                              type="number"
                              value={th.max_value}
                              onChange={(e) => setRule({ ...rule, threshold_rules: threshRules.map((x, i) => (i === idx ? { ...x, max_value: Number(e.target.value) || 0 } : x)) })}
                              className="w-full rounded border border-line bg-surface px-2 py-1 font-mono text-right"
                            />
                          </div>
                          <div className="col-span-5">
                            <label className="block text-[11px] text-ink-subtle mb-0.5">Từ dòng</label>
                            <input
                              type="number"
                              value={th.start_row}
                              onChange={(e) => setRule({ ...rule, threshold_rules: threshRules.map((x, i) => (i === idx ? { ...x, start_row: Number(e.target.value) || 2 } : x)) })}
                              className="w-full rounded border border-line bg-surface px-2 py-1 text-center font-mono"
                            />
                          </div>
                          <button
                            type="button"
                            title="Xóa ngưỡng"
                            onClick={() => setRule({ ...rule, threshold_rules: threshRules.filter((_, i) => i !== idx) })}
                            className="col-span-1 py-1.5 text-ink-subtle hover:text-danger flex justify-center"
                          >
                            <Trash2 className="w-3.5 h-3.5" />
                          </button>
                        </div>
                      </div>
                    ))}
                  </div>
                )}
              </div>

              <div className="grid grid-cols-1 sm:grid-cols-2 gap-4 pt-2 border-t border-line">
                <div>
                  <label className="block text-xs font-medium text-ink-muted mb-1">Sheet đối chiếu tổng giữa 2 file</label>
                  <input
                    value={rule.cross_file_sum_sheet ?? ''}
                    onChange={(e) => setRule({ ...rule, cross_file_sum_sheet: e.target.value })}
                    placeholder="VD: TongHop"
                    className="w-full rounded-control border border-line bg-surface px-3 py-2 text-sm text-ink"
                  />
                </div>
                <div>
                  <label className="block text-xs font-medium text-ink-muted mb-1">Tọa độ ô tổng đối chiếu</label>
                  <input
                    value={rule.cross_file_sum_cell ?? ''}
                    onChange={(e) => setRule({ ...rule, cross_file_sum_cell: e.target.value })}
                    placeholder="VD: G10"
                    className="w-full rounded-control border border-line bg-surface px-3 py-2 text-sm text-ink font-mono"
                  />
                </div>
              </div>
            </div>
          )}
        </SectionCard>
      </div>
    </div>
  )
}
