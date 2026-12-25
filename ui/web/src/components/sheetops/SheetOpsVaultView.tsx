import {
  CheckCircle2,
  Clock,
  Copy,
  ExternalLink,
  FileSpreadsheet,
  FileText,
  Play,
  Plus,
  Search,
  ShieldAlert,
  Trash2,
  Upload,
} from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import type { ClientConfig } from '../../api/client'
import {
  deleteSheetOpsAsset,
  getSheetOpsAsset,
  getSheetOpsTemplatePlaceholders,
  listSheetOpsRuns,
  putSheetOpsAssetJSON,
  putSheetOpsTemplateFile,
  putSheetOpsWorkbookFile,
  type ReferenceSource,
  type TemplatePlaceholdersResp,
  type TenantWorkbenchConfig,
} from '../../api/sheetops'
import { copyToClipboard } from '../../lib/clipboard'
import { Button } from '../ui/Button'
import { InlineAlert } from '../ui/InlineAlert'

export interface RecentAuditItem {
  id: string
  title: string
  sourceType: 'file' | 'url'
  url?: string
  ok: boolean
  errorCount: number
  warningCount: number
  checkedAt: string
}

const HISTORY_KEY_PREFIX = 'eais_sheetops_history_v1:'

export function loadRecentAudits(tenantKey: string): RecentAuditItem[] {
  try {
    const raw = localStorage.getItem(HISTORY_KEY_PREFIX + (tenantKey || 'default'))
    if (!raw) return []
    const parsed = JSON.parse(raw) as RecentAuditItem[]
    return Array.isArray(parsed) ? parsed : []
  } catch {
    return []
  }
}

export function pushRecentAudit(tenantKey: string, item: RecentAuditItem) {
  try {
    const list = loadRecentAudits(tenantKey).filter((x) => x.id !== item.id)
    const next = [item, ...list].slice(0, 20)
    localStorage.setItem(HISTORY_KEY_PREFIX + (tenantKey || 'default'), JSON.stringify(next))
  } catch {
    // ignore storage errors
  }
}

interface SheetOpsVaultViewProps {
  cfg: ClientConfig
  tenantKey: string
  tenantCfg?: TenantWorkbenchConfig
  docxTemplates: string[]
  workbooks: string[]
  canManage: boolean
  onRunAuditUrl: (url: string, label: string) => void
  onRunAuditAsset: (assetName: string) => void
  onRefreshProfiles: () => void
}

type VaultTab = 'links' | 'templates' | 'history'

const VAR_LABELS: Record<string, string> = {
  org_name: 'Đơn vị / Tổ chức ban hành',
  dept_name: 'Phòng / Bộ phận phụ trách',
  signer_title: 'Chức danh người ký',
  signer_name: 'Họ tên người ký',
  unit_code: 'Mã đơn vị / Mã số thuế',
  bank_or_treasury: 'Ngân hàng / Kho bạc giao dịch',
  org_address: 'Địa chỉ liên hệ',
  // Backward-compatible labels for existing public-sector tenants
  signer_pkt: 'Trưởng phòng ký',
  signer_ubnd: 'Chủ tịch UBND ký',
  qhns_ubnd: 'Mã ĐVQHNS',
  kbnn_office: 'Kho bạc giao dịch',
}

function prettyDocName(name: string) {
  return name.replace(/\.docx$/i, '').replace(/_/g, ' ')
}

function detectLinkKind(url: string): string {
  if (url.includes('/spreadsheets/')) return 'Google Sheet'
  if (url.includes('drive.google.com')) return 'Excel trên Drive'
  return 'Liên kết bảng tính'
}

export function SheetOpsVaultView({
  cfg,
  tenantKey,
  tenantCfg,
  docxTemplates,
  workbooks,
  canManage,
  onRunAuditUrl,
  onRunAuditAsset,
  onRefreshProfiles,
}: SheetOpsVaultViewProps) {
  const [searchParams, setSearchParams] = useSearchParams()
  const rawTab = searchParams.get('tab')
  const tab: VaultTab = rawTab === 'templates' || rawTab === 'history' ? rawTab : 'links'
  function setTab(next: VaultTab) {
    setSearchParams(next === 'links' ? {} : { tab: next }, { replace: true })
  }
  const [search, setSearch] = useState('')
  const [addingLink, setAddingLink] = useState(false)
  const [uploadingWorkbook, setUploadingWorkbook] = useState(false)
  const [newName, setNewName] = useState('')
  const [newUrl, setNewUrl] = useState('')
  const [saving, setSaving] = useState(false)
  const [errMsg, setErrMsg] = useState('')
  const [toastMsg, setToastMsg] = useState('')
  const [vars, setVars] = useState<Record<string, string>>({})
  const [tplVars, setTplVars] = useState<Record<string, TemplatePlaceholdersResp>>({})
  const [loadingTpl, setLoadingTpl] = useState('')
  const [history, setHistory] = useState<RecentAuditItem[]>([])

  useEffect(() => {
    setHistory(loadRecentAudits(tenantKey))
    let active = true
    listSheetOpsRuns(cfg)
      .then((res) => {
        if (!active || res.source !== 'postgres' || !res.runs?.length) return
        setHistory(
          res.runs.map((r) => ({
            id: r.id,
            title: r.source_name || r.action,
            sourceType: 'file' as const,
            ok: r.ok,
            errorCount: r.error_count,
            warningCount: r.warning_count,
            checkedAt: r.created_at
              ? new Date(r.created_at).toLocaleString('vi-VN', { hour: '2-digit', minute: '2-digit', day: '2-digit', month: '2-digit' })
              : '',
          })),
        )
      })
      .catch(() => {})
    return () => {
      active = false
    }
  }, [tenantKey, tab])

  useEffect(() => {
    let active = true
    getSheetOpsAsset<Record<string, unknown>>(cfg, 'master_data', 'default')
      .then((res) => {
        if (!active) return
        const v = (res.content_json?.variables as Record<string, string> | undefined) ?? {}
        setVars(v)
      })
      .catch(() => {})
    return () => {
      active = false
    }
  }, [cfg.baseUrl, cfg.token, cfg.tenantHint])

  const sources: ReferenceSource[] = useMemo(
    () => (tenantCfg?.reference_sources ?? []).filter((s) => Boolean(s.url?.trim())),
    [tenantCfg?.reference_sources],
  )

  const filteredSources = useMemo(() => {
    const q = search.trim().toLowerCase()
    if (!q) return sources
    return sources.filter((s) => s.name.toLowerCase().includes(q) || s.url.toLowerCase().includes(q))
  }, [search, sources])

  function showToast(msg: string) {
    setToastMsg(msg)
    setTimeout(() => setToastMsg(''), 2400)
  }

  async function handleAddSource() {
    if (!newName.trim() || !newUrl.trim()) return
    setErrMsg('')
    setSaving(true)
    try {
      const nextCfg: TenantWorkbenchConfig = {
        ...(tenantCfg ?? {}),
        reference_sources: [...sources, { name: newName.trim(), url: newUrl.trim() }],
      }
      await putSheetOpsAssetJSON(cfg, 'config', 'default', nextCfg)
      setNewName('')
      setNewUrl('')
      setAddingLink(false)
      onRefreshProfiles()
      showToast('Đã thêm đường dẫn bảng tính mới vào kho.')
    } catch (e) {
      setErrMsg(e instanceof Error ? e.message : 'Không thể thêm đường dẫn mới')
    } finally {
      setSaving(false)
    }
  }

  async function handleUploadTemplate(file: File) {
    setErrMsg('')
    try {
      await putSheetOpsTemplateFile(cfg, file)
      onRefreshProfiles()
      showToast(`Đã tải lên mẫu "${file.name}".`)
    } catch (e) {
      setErrMsg(e instanceof Error ? e.message : 'Không thể tải lên mẫu Word')
    }
  }

  async function handleUploadWorkbook(file: File) {
    setErrMsg('')
    setUploadingWorkbook(true)
    try {
      await putSheetOpsWorkbookFile(cfg, file)
      onRefreshProfiles()
      showToast(`Đã lưu tệp Excel "${file.name}" vào kho tài liệu đơn vị.`)
    } catch (e) {
      setErrMsg(e instanceof Error ? e.message : 'Không thể tải lên tệp Excel')
    } finally {
      setUploadingWorkbook(false)
    }
  }

  async function handleDeleteWorkbook(name: string) {
    setErrMsg('')
    try {
      await deleteSheetOpsAsset(cfg, 'workbook', name)
      onRefreshProfiles()
      showToast(`Đã xóa tệp "${name}" khỏi kho tài liệu.`)
    } catch (e) {
      setErrMsg(e instanceof Error ? e.message : 'Không thể xóa tệp Excel')
    }
  }

  const filteredWorkbooks = useMemo(() => {
    const q = search.trim().toLowerCase()
    if (!q) return workbooks
    return workbooks.filter((w) => w.toLowerCase().includes(q))
  }, [search, workbooks])

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3 border-b border-line pb-3">
        <div className="flex flex-wrap gap-2">
          {[
            { id: 'links' as const, label: `Bảng tính & Nguồn dữ liệu (${sources.length + workbooks.length})`, icon: FileSpreadsheet },
            { id: 'templates' as const, label: `Mẫu văn bản Word (.docx) (${docxTemplates.length})`, icon: FileText },
            { id: 'history' as const, label: `Lịch sử gần đây (${history.length})`, icon: Clock },
          ].map((t) => {
            const Icon = t.icon
            const active = tab === t.id
            return (
              <button
                key={t.id}
                type="button"
                onClick={() => setTab(t.id)}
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

        {tab === 'links' && canManage && (
          <div className="flex flex-wrap items-center gap-2">
            <label className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg border border-line bg-surface hover:border-brand text-xs font-medium text-ink cursor-pointer">
              <Upload className="w-3.5 h-3.5" />
              {uploadingWorkbook ? 'Đang tải lên...' : 'Tải lên Excel (.xlsx)'}
              <input
                type="file"
                accept=".xlsx"
                className="hidden"
                disabled={uploadingWorkbook}
                onChange={(e) => {
                  const f = e.target.files?.[0]
                  if (f) void handleUploadWorkbook(f)
                  e.target.value = ''
                }}
              />
            </label>
            <Button variant="primary" size="sm" onClick={() => setAddingLink((v) => !v)}>
              <Plus className="w-3.5 h-3.5" /> Thêm link HTTPS
            </Button>
          </div>
        )}
      </div>

      {errMsg && <InlineAlert tone="danger">{errMsg}</InlineAlert>}
      {toastMsg && (
        <div className="rounded-xl border border-ok/35 bg-ok-soft px-4 py-2.5 text-xs font-medium text-ok flex items-center gap-2">
          <CheckCircle2 className="w-4 h-4 shrink-0" />
          <span>{toastMsg}</span>
        </div>
      )}

      {tab === 'links' && (
        <div className="space-y-4">
          {addingLink && (
            <div className="rounded-xl border border-line bg-surface p-4 space-y-3">
              <div className="text-xs font-semibold text-ink">Thêm bảng tính Google Sheets / Drive vào kho</div>
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <input
                  value={newName}
                  onChange={(e) => setNewName(e.target.value)}
                  placeholder="Tên hiển thị (VD: Báo cáo tổng hợp tháng 1)..."
                  className="rounded-lg border border-line bg-canvas px-3 py-2 text-xs text-ink"
                />
                <input
                  type="url"
                  value={newUrl}
                  onChange={(e) => setNewUrl(e.target.value)}
                  placeholder="https://docs.google.com/spreadsheets/d/..."
                  className="rounded-lg border border-line bg-canvas px-3 py-2 text-xs text-ink font-mono"
                />
              </div>
              <div className="flex justify-end gap-2">
                <Button variant="secondary" size="sm" onClick={() => setAddingLink(false)}>
                  Hủy
                </Button>
                <Button variant="primary" size="sm" loading={saving} disabled={!newName.trim() || !newUrl.trim()} onClick={() => void handleAddSource()}>
                  Lưu vào kho
                </Button>
              </div>
            </div>
          )}

          {filteredWorkbooks.length > 0 && (
            <div className="rounded-xl border border-line bg-surface overflow-hidden">
              <div className="px-4 py-2.5 border-b border-line bg-canvas flex items-center justify-between gap-2">
                <span className="text-xs font-semibold text-ink">
                  Tệp Excel (.xlsx) đã tải lên trong kho ({filteredWorkbooks.length})
                </span>
                <span className="text-[11px] text-ink-subtle">Lưu cách ly trong PostgreSQL của đơn vị</span>
              </div>
              <div className="divide-y divide-line">
                {filteredWorkbooks.map((name) => (
                  <div key={name} className="px-4 py-3 flex flex-wrap items-center justify-between gap-3 hover:bg-canvas/60">
                    <div className="flex items-center gap-2.5 min-w-0">
                      <FileSpreadsheet className="w-4 h-4 text-brand shrink-0" />
                      <span className="text-xs font-medium text-ink truncate">{name}</span>
                      <span className="text-[11px] px-2 py-0.5 rounded-md bg-ok-soft text-ok font-medium shrink-0">
                        Tệp tải lên
                      </span>
                    </div>
                    <div className="flex items-center gap-2 shrink-0">
                      <Button variant="primary" size="sm" onClick={() => onRunAuditAsset(name)}>
                        <Play className="w-3 h-3" /> Kiểm toán ngay
                      </Button>
                      {canManage && (
                        <button
                          type="button"
                          onClick={() => void handleDeleteWorkbook(name)}
                          className="p-1.5 rounded-lg border border-line text-ink-subtle hover:text-danger hover:border-danger/40 cursor-pointer"
                          title="Xóa tệp khỏi kho"
                        >
                          <Trash2 className="w-3.5 h-3.5" />
                        </button>
                      )}
                    </div>
                  </div>
                ))}
              </div>
            </div>
          )}

          <div className="rounded-xl border border-line bg-surface overflow-hidden">
            <div className="px-4 py-3 border-b border-line flex flex-wrap items-center justify-between gap-3">
              <div className="relative flex-1 min-w-[220px] max-w-md">
                <Search className="w-3.5 h-3.5 text-ink-subtle absolute left-3 top-1/2 -translate-y-1/2" />
                <input
                  value={search}
                  onChange={(e) => setSearch(e.target.value)}
                  placeholder="Tìm nhanh theo tên tài liệu..."
                  className="w-full rounded-lg border border-line bg-canvas pl-8 pr-3 py-1.5 text-xs text-ink focus:border-ink focus:bg-surface focus:outline-none"
                />
              </div>
              <span className="text-xs text-ink-subtle tabular-nums">
                Hiển thị {filteredSources.length} / {sources.length} nguồn (Chế độ Chỉ đọc)
              </span>
            </div>

            {filteredSources.length === 0 ? (
              <div className="py-10 text-center text-xs text-ink-subtle">Không tìm thấy bảng tính phù hợp.</div>
            ) : (
              <div className="overflow-x-auto">
                <table className="w-full text-xs text-left border-collapse">
                  <thead className="bg-canvas text-ink-muted border-b border-line">
                    <tr>
                      <th className="px-4 py-2.5 font-medium w-10 text-right">STT</th>
                      <th className="px-3 py-2.5 font-medium sticky left-0 bg-canvas z-10">Tên tài liệu</th>
                      <th className="px-3 py-2.5 font-medium whitespace-nowrap">Loại nguồn</th>
                      <th className="px-3 py-2.5 font-medium whitespace-nowrap">Chế độ</th>
                      <th className="px-4 py-2.5 font-medium text-right whitespace-nowrap">Thao tác</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-line">
                    {filteredSources.map((src, idx) => (
                      <tr key={idx} className="hover:bg-canvas/70">
                        <td className="px-4 py-3 font-mono tabular-nums text-right text-ink-subtle">{idx + 1}</td>
                        <td className="px-3 py-3 sticky left-0 bg-surface z-10">
                          <div className="font-medium text-ink">{src.name}</div>
                          <div className="text-[11px] font-mono text-ink-subtle truncate max-w-[340px]" title={src.url}>
                            {src.url}
                          </div>
                        </td>
                        <td className="px-3 py-3 whitespace-nowrap text-ink-muted">{detectLinkKind(src.url)}</td>
                        <td className="px-3 py-3 whitespace-nowrap">
                          <span className="inline-block px-2 py-0.5 rounded-md bg-ok-soft text-ok text-[11px] font-medium">
                            Chỉ đọc
                          </span>
                        </td>
                        <td className="px-4 py-3 text-right whitespace-nowrap">
                          <div className="inline-flex items-center gap-2">
                            <button
                              type="button"
                              title="Copy đường dẫn chia sẻ"
                              onClick={() => {
                                void copyToClipboard(src.url).then((ok) => {
                                  if (ok) showToast(`Đã copy link "${src.name}".`)
                                })
                              }}
                              className="p-1.5 rounded-control border border-line bg-surface text-ink-subtle hover:text-ink hover:border-ink/40 transition-colors cursor-pointer"
                            >
                              <Copy className="w-3.5 h-3.5" />
                            </button>
                            <a
                              href={src.url}
                              target="_blank"
                              rel="noopener noreferrer"
                              className="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-control border border-line-strong bg-surface text-xs font-medium text-ink hover:bg-surface-muted transition-colors"
                            >
                              Mở link gốc <ExternalLink className="w-3 h-3" />
                            </a>
                            <Button variant="primary" size="sm" onClick={() => onRunAuditUrl(src.url, src.name)}>
                              <Play className="w-3 h-3" /> Kiểm toán ngay
                            </Button>
                          </div>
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

      {tab === 'templates' && (
        <div className="grid grid-cols-1 lg:grid-cols-12 gap-5 items-start">
          <div className="lg:col-span-7 rounded-xl border border-line bg-surface p-5 space-y-4">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <h3 className="text-sm font-semibold text-ink">Mẫu văn bản Word đang sẵn sàng ({docxTemplates.length})</h3>
              {canManage && (
                <label className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-control bg-brand text-white text-xs font-medium hover:bg-brand-hover cursor-pointer">
                  <Upload className="w-3.5 h-3.5" /> Tải lên mẫu (.docx) mới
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
              )}
            </div>
            {docxTemplates.length === 0 ? (
              <p className="text-xs text-ink-subtle py-6 text-center">Chưa có mẫu Word nào được tải lên.</p>
            ) : (
              <div className="space-y-2">
                {docxTemplates.map((tpl) => (
                  <div key={tpl} className="rounded-lg border border-line bg-canvas text-xs overflow-hidden">
                    <div className="flex items-center justify-between gap-3 px-3.5 py-3">
                      <div className="flex items-center gap-2.5 min-w-0">
                        <FileText className="w-4 h-4 text-ink-muted shrink-0" />
                        <div className="min-w-0">
                          <div className="font-medium text-ink truncate">{prettyDocName(tpl)}</div>
                          <div className="text-[11px] font-mono text-ink-subtle truncate">{tpl}</div>
                        </div>
                      </div>
                      <div className="flex items-center gap-1.5 shrink-0">
                        <button
                          type="button"
                          onClick={() => {
                            if (tplVars[tpl]) {
                              setTplVars((prev) => {
                                const next = { ...prev }
                                delete next[tpl]
                                return next
                              })
                              return
                            }
                            setLoadingTpl(tpl)
                            void getSheetOpsTemplatePlaceholders(cfg, tpl)
                              .then((res) => setTplVars((prev) => ({ ...prev, [tpl]: res })))
                              .catch((e) => setErrMsg(e instanceof Error ? e.message : 'Không quét được biến trong mẫu Word'))
                              .finally(() => setLoadingTpl(''))
                          }}
                          className="px-2 py-1 rounded-md border border-line bg-surface hover:border-brand text-[11px] font-medium text-ink-muted hover:text-ink cursor-pointer"
                        >
                          {loadingTpl === tpl ? 'Đang quét...' : tplVars[tpl] ? 'Ẩn biến' : 'Xem biến {{...}}'}
                        </button>
                        {canManage && (
                          <button
                            type="button"
                            title="Xóa mẫu"
                            onClick={() =>
                              void deleteSheetOpsAsset(cfg, 'template', tpl).then(() => {
                                onRefreshProfiles()
                                showToast(`Đã xóa mẫu "${tpl}".`)
                              })
                            }
                            className="p-1.5 text-ink-subtle hover:text-danger cursor-pointer"
                          >
                            <Trash2 className="w-3.5 h-3.5" />
                          </button>
                        )}
                      </div>
                    </div>
                    {tplVars[tpl] && (
                      <div className="px-3.5 py-2.5 border-t border-line bg-surface space-y-1.5">
                        {tplVars[tpl].placeholders.length === 0 && tplVars[tpl].row_fields.length === 0 ? (
                          <div className="text-[11px] text-ink-subtle">Không phát hiện biến {'{{...}}'} nào trong mẫu này.</div>
                        ) : (
                          <>
                            {tplVars[tpl].placeholders.length > 0 && (
                              <div className="flex flex-wrap items-center gap-1.5">
                                <span className="text-[11px] text-ink-muted">Biến chung:</span>
                                {tplVars[tpl].placeholders.map((v) => (
                                  <code key={v} className="px-1.5 py-0.5 rounded bg-canvas border border-line text-[11px] font-mono text-ink">
                                    {`{{${v}}}`}
                                  </code>
                                ))}
                              </div>
                            )}
                            {tplVars[tpl].row_fields.length > 0 && (
                              <div className="flex flex-wrap items-center gap-1.5">
                                <span className="text-[11px] text-ink-muted">Biến dòng bảng:</span>
                                {tplVars[tpl].row_fields.map((v) => (
                                  <code key={v} className="px-1.5 py-0.5 rounded bg-canvas border border-line text-[11px] font-mono text-brand">
                                    {`{{row.${v}}}`}
                                  </code>
                                ))}
                              </div>
                            )}
                          </>
                        )}
                      </div>
                    )}
                  </div>
                ))}
              </div>
            )}
          </div>

          <div className="lg:col-span-5 rounded-xl border border-line bg-surface p-5 space-y-3">
            <h3 className="text-sm font-semibold text-ink">Thông tin tự điền vào mẫu Word</h3>
            <p className="text-xs text-ink-subtle">
              Các giá trị dưới đây được tự động điền khi xuất hồ sơ. Có thể thay đổi trong mục <strong>Cài đặt đơn vị</strong>.
            </p>
            <div className="divide-y divide-line border border-line rounded-lg bg-canvas">
              {Object.entries(vars).map(([k, v]) => (
                <div key={k} className="px-3 py-2 flex items-center justify-between gap-3 text-xs">
                  <span className="text-ink-muted">{VAR_LABELS[k] || k}</span>
                  <span className="font-medium text-ink text-right">{v || '—'}</span>
                </div>
              ))}
              {Object.keys(vars).length === 0 && (
                <div className="px-3 py-4 text-center text-xs text-ink-subtle">Chưa khai báo thông tin đơn vị.</div>
              )}
            </div>
          </div>
        </div>
      )}

      {tab === 'history' && (
        <div className="rounded-xl border border-line bg-surface overflow-hidden">
          {history.length === 0 ? (
            <div className="py-10 text-center text-xs text-ink-subtle">
              Chưa có lịch sử kiểm toán nào trong phiên này. Khi chạy kiểm toán một tệp hoặc link bảng tính, kết quả sẽ được lưu nhanh tại đây.
            </div>
          ) : (
            <>
            <div className="px-4 py-2.5 border-b border-line bg-canvas flex items-center justify-between gap-2">
              <span className="text-xs font-medium text-ink-muted tabular-nums">
                Lưu cục bộ {history.length} lần kiểm toán gần nhất
              </span>
              <button
                type="button"
                onClick={() => {
                  try {
                    localStorage.removeItem(HISTORY_KEY_PREFIX + (tenantKey || 'default'))
                  } catch {
                    // ignore
                  }
                  setHistory([])
                  showToast('Đã xóa lịch sử kiểm toán gần đây.')
                }}
                className="text-xs text-ink-subtle hover:text-danger inline-flex items-center gap-1 cursor-pointer"
              >
                <Trash2 className="w-3.5 h-3.5" /> Xóa lịch sử
              </button>
            </div>
            <div className="overflow-x-auto">
              <table className="w-full text-xs text-left border-collapse">
                <thead className="bg-canvas text-ink-muted border-b border-line">
                  <tr>
                    <th className="px-4 py-2.5 font-medium">Tài liệu</th>
                    <th className="px-3 py-2.5 font-medium whitespace-nowrap">Kết quả</th>
                    <th className="px-3 py-2.5 font-medium text-right whitespace-nowrap">Lỗi / Cảnh báo</th>
                    <th className="px-3 py-2.5 font-medium whitespace-nowrap">Thời gian</th>
                    <th className="px-4 py-2.5 font-medium text-right whitespace-nowrap">Thao tác</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-line">
                  {history.map((item) => (
                    <tr key={item.id} className="hover:bg-canvas/70">
                      <td className="px-4 py-3 font-medium text-ink">{item.title}</td>
                      <td className="px-3 py-3 whitespace-nowrap">
                        <span
                          className={`inline-flex items-center gap-1 px-2 py-0.5 rounded-md text-[11px] font-medium ${
                            item.ok ? 'bg-ok-soft text-ok' : 'bg-danger-soft text-danger'
                          }`}
                        >
                          {item.ok ? <CheckCircle2 className="w-3 h-3" /> : <ShieldAlert className="w-3 h-3" />}
                          {item.ok ? 'Đạt chuẩn' : 'Cần sửa'}
                        </span>
                      </td>
                      <td className="px-3 py-3 text-right font-mono tabular-nums text-ink-muted">
                        {item.errorCount} / {item.warningCount}
                      </td>
                      <td className="px-3 py-3 text-ink-subtle whitespace-nowrap">{item.checkedAt}</td>
                      <td className="px-4 py-3 text-right whitespace-nowrap">
                        {item.url ? (
                          <Button variant="secondary" size="sm" onClick={() => onRunAuditUrl(item.url!, item.title)}>
                            <Play className="w-3 h-3" /> Kiểm tra lại
                          </Button>
                        ) : (
                          <span className="text-[11px] text-ink-subtle">Tệp máy tính</span>
                        )}
                      </td>
                    </tr>
                  ))}
                  </tbody>
                </table>
              </div>
            </>
          )}
        </div>
      )}
    </div>
  )
}
