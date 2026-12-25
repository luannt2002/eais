import { useQuery } from '@tanstack/react-query'
import {
  ArrowLeft,
  CalendarClock,
  CheckCircle2,
  FileSpreadsheet,
  FolderOpen,
  GitCompareArrows,
  LayoutGrid,
  LogOut,
  Menu,
  Settings2,
  Sparkles,
  X,
} from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { useLocation, useNavigate } from 'react-router-dom'
import { getAuthMe } from '../api/client'
import {
  getSheetOpsAsset,
  getSheetOpsProfiles,
  type TenantHarness,
  type WorkflowHandler,
} from '../api/sheetops'
import { SheetOpsAssistantView } from '../components/sheetops/SheetOpsAssistantView'
import { SheetOpsAuditTab } from '../components/sheetops/SheetOpsAuditTab'
import { SheetOpsSettingsView } from '../components/sheetops/SheetOpsSettingsView'
import { SheetOpsSolveTab } from '../components/sheetops/SheetOpsSolveTab'
import { getUpcomingDeadlines, SheetOpsTaskHub } from '../components/sheetops/SheetOpsTaskHub'
import { SheetOpsToolsView } from '../components/sheetops/SheetOpsToolsView'
import { SheetOpsVaultView } from '../components/sheetops/SheetOpsVaultView'
import { resolveTenantWorkbenchLayout } from '../components/sheetops/workbenchRegistry'
import { useSessionStore } from '../store/session'

type WorkbenchSection = 'home' | 'tools' | 'vault' | 'assistant' | 'settings'
type MainFlow = 'audit' | 'solve'

const SECTION_TITLES: Record<WorkbenchSection, string> = {
  home: 'Làm việc nhanh',
  tools: 'So sánh & Gộp file',
  vault: 'Kho tài liệu & Nguồn dữ liệu',
  assistant: 'Trợ lý Văn bản & PDF',
  settings: 'Cài đặt đơn vị',
}

function parseSheetOpsRoute(pathname: string): { section: WorkbenchSection; taskId: string } {
  const rel = pathname.replace(/^\/sheetops\/?/, '').replace(/\/+$/, '')
  if (rel === 'tools') return { section: 'tools', taskId: '' }
  if (rel === 'vault') return { section: 'vault', taskId: '' }
  if (rel === 'assistant') return { section: 'assistant', taskId: '' }
  if (rel === 'settings') return { section: 'settings', taskId: '' }
  if (rel.startsWith('task/')) {
    return { section: 'home', taskId: decodeURIComponent(rel.slice('task/'.length)) }
  }
  return { section: 'home', taskId: '' }
}

export function SheetOpsPage() {
  const navigate = useNavigate()
  const location = useLocation()
  const { baseUrl, token, tenantHint, logout } = useSessionStore()
  const cfg = { baseUrl, token, tenantHint }

  const { section: urlSection, taskId: urlTaskId } = parseSheetOpsRoute(location.pathname)
  const [mobileNavOpen, setMobileNavOpen] = useState(false)
  const [deadlinesOpen, setDeadlinesOpen] = useState(false)
  const [flow, setFlow] = useState<MainFlow>('audit')
  const [transientHandler, setTransientHandler] = useState<WorkflowHandler | null>(null)
  const [detectedBanner, setDetectedBanner] = useState('')
  const [prefillFile, setPrefillFile] = useState<File | null>(null)
  const [prefillUrl, setPrefillUrl] = useState('')
  const [prefillAssetName, setPrefillAssetName] = useState('')
  const [prefillNonce, setPrefillNonce] = useState(0)
  const [assistantPrompt, setAssistantPrompt] = useState('')
  const [assistantFile, setAssistantFile] = useState<File | null>(null)
  const [assistantNonce, setAssistantNonce] = useState(0)

  const meQuery = useQuery({
    queryKey: ['auth-me', baseUrl, token, tenantHint],
    queryFn: () => getAuthMe(cfg),
    enabled: token.trim().length > 0,
    retry: false,
  })

  const canManage = Boolean(
    (meQuery.data?.scope_all && !meQuery.data?.delegated) ||
      (meQuery.data?.capabilities ?? []).includes('sheetops.manage'),
  )

  const profilesQuery = useQuery({
    queryKey: ['sheetops-profiles', cfg.baseUrl, cfg.tenantHint],
    queryFn: () => getSheetOpsProfiles(cfg),
  })

  const harnessQuery = useQuery({
    queryKey: ['sheetops-harness', cfg.baseUrl, cfg.tenantHint],
    queryFn: async () => {
      try {
        const res = await getSheetOpsAsset<TenantHarness>(cfg, 'harness', 'default')
        return res.content_json
      } catch {
        return undefined
      }
    },
  })

  const tenantCfg = profilesQuery.data?.config
  const ruleProfiles = profilesQuery.data?.rule_profiles ?? []
  const ruleLabels = profilesQuery.data?.rule_labels ?? {}
  const docxTemplates = profilesQuery.data?.docx_templates ?? []
  const workbooks = profilesQuery.data?.workbooks ?? []
  const harness = harnessQuery.data
  const layout = resolveTenantWorkbenchLayout(tenantCfg, harness)
  const hasTaskHub = layout.showTaskHub && (harness?.handlers?.length ?? 0) > 0
  const tenantKey = meQuery.data?.active_tenant || tenantHint || 'default'
  const pinnedCount = (tenantCfg?.reference_sources ?? []).filter((s) => Boolean(s.url?.trim())).length + workbooks.length

  const section: WorkbenchSection = urlSection === 'settings' && !canManage ? 'home' : urlSection
  const activeHandler: WorkflowHandler | null = useMemo(() => {
    if (section !== 'home' || !urlTaskId) return null
    const fromHarness = harness?.handlers?.find((h) => h.id === urlTaskId)
    if (fromHarness) return fromHarness
    if (transientHandler && transientHandler.id === urlTaskId) return transientHandler
    return null
  }, [section, urlTaskId, harness?.handlers, transientHandler])

  useEffect(() => {
    if (activeHandler) {
      setFlow(activeHandler.mode === 'solve' ? 'solve' : 'audit')
    }
  }, [activeHandler?.id, activeHandler?.mode])

  useEffect(() => {
    const pageTitle = section === 'home' && activeHandler ? activeHandler.title : SECTION_TITLES[section]
    document.title = `${pageTitle} · EAIS`
  }, [section, activeHandler])

  const upcomingDeadlines = useMemo(
    () => getUpcomingDeadlines(harness?.deadlines ?? []),
    [harness?.deadlines],
  )

  function handleEnterHandler(wh: WorkflowHandler, detected?: { reason?: string; file?: File; sheetUrl?: string; assetName?: string }) {
    setDeadlinesOpen(false)
    setMobileNavOpen(false)
    if (wh.mode === 'assist') {
      setTransientHandler(null)
      setAssistantFile(detected?.file ?? null)
      setAssistantPrompt(
        detected?.file
          ? `Tóm tắt nhanh tài liệu "${detected.file.name}" theo 5 ý chính để gửi Zalo/Email và liệt kê các mốc thời hạn cần lưu ý`
          : '',
      )
      setAssistantNonce((n) => n + 1)
      navigate('/sheetops/assistant')
      return
    }
    setTransientHandler(wh)
    setDetectedBanner(detected?.reason || '')
    setPrefillFile(detected?.file ?? null)
    setPrefillUrl(detected?.sheetUrl ?? '')
    setPrefillAssetName(detected?.assetName ?? '')
    setPrefillNonce((n) => n + 1)
    setFlow(wh.mode === 'solve' ? 'solve' : 'audit')
    navigate(`/sheetops/task/${encodeURIComponent(wh.id)}`)
  }

  function handleRunAuditUrlFromVault(url: string, label: string) {
    const urlHandler =
      harness?.handlers?.find((h) => h.source_mode === 'url') ??
      harness?.handlers?.find((h) => h.mode === 'audit') ?? {
        id: 'vault-audit',
        title: label,
        mode: 'audit' as const,
        source_mode: 'url' as const,
      }
    handleEnterHandler(urlHandler, { reason: label, sheetUrl: url })
  }

  function handleRunAuditAssetFromVault(assetName: string) {
    const fileHandler =
      harness?.handlers?.find((h) => h.mode === 'audit' && h.source_mode !== 'url') ??
      harness?.handlers?.find((h) => h.mode === 'audit') ?? {
        id: 'vault-file-audit',
        title: assetName,
        mode: 'audit' as const,
        source_mode: 'file' as const,
      }
    handleEnterHandler(fileHandler, { reason: `Tệp trong kho: ${assetName}`, assetName })
  }

  function switchSection(next: WorkbenchSection) {
    setMobileNavOpen(false)
    setDeadlinesOpen(false)
    if (next === 'home') {
      setTransientHandler(null)
      setDetectedBanner('')
      navigate('/sheetops')
      return
    }
    navigate(`/sheetops/${next}`)
  }

  const navItems: Array<{
    id: WorkbenchSection
    label: string
    icon: typeof LayoutGrid
    badge?: number
    hidden?: boolean
  }> = [
    { id: 'home', label: 'Làm việc nhanh', icon: LayoutGrid },
    { id: 'tools', label: 'So sánh & Gộp file', icon: GitCompareArrows },
    { id: 'vault', label: 'Kho tài liệu & Nguồn dữ liệu', icon: FolderOpen, badge: pinnedCount > 0 ? pinnedCount : undefined },
    { id: 'assistant', label: 'Trợ lý Văn bản & PDF', icon: Sparkles },
    { id: 'settings', label: 'Cài đặt đơn vị', icon: Settings2, hidden: !canManage },
  ]

  const sidebarContent = (
    <div className="flex flex-col h-full bg-surface border-r border-line">
      <div className="h-14 px-4 border-b border-line flex items-center justify-between gap-2 shrink-0">
        <div className="flex items-center gap-2.5 min-w-0">
          <div className="h-8 w-8 rounded-lg bg-brand text-white flex items-center justify-center shrink-0">
            <FileSpreadsheet className="w-4 h-4" />
          </div>
          <div className="min-w-0">
            <div className="text-xs font-semibold text-ink truncate">
              {tenantCfg?.title || 'Bàn làm việc Số liệu'}
            </div>
            <div className="text-[11px] text-ink-subtle truncate">
              {tenantCfg?.default_sheet_filter || tenantKey}
            </div>
          </div>
        </div>
        <button
          type="button"
          onClick={() => setMobileNavOpen(false)}
          className="lg:hidden p-1.5 rounded-md text-ink-subtle hover:text-ink cursor-pointer"
          aria-label="Đóng menu"
        >
          <X className="w-4 h-4" />
        </button>
      </div>

      <nav className="flex-1 p-3 space-y-1">
        {navItems
          .filter((it) => !it.hidden)
          .map((it) => {
            const Icon = it.icon
            const active = section === it.id
            return (
              <button
                key={it.id}
                type="button"
                onClick={() => switchSection(it.id)}
                className={`w-full flex items-center justify-between gap-2 px-3 py-2.5 rounded-lg text-xs font-medium transition-colors cursor-pointer ${
                  active
                    ? 'bg-brand text-white'
                    : 'text-ink-muted hover:bg-canvas hover:text-ink'
                }`}
              >
                <span className="flex items-center gap-2.5 min-w-0">
                  <Icon className="w-4 h-4 shrink-0" />
                  <span className="truncate">{it.label}</span>
                </span>
                {it.badge !== undefined && (
                  <span
                    className={`px-1.5 py-0.5 rounded text-[10px] font-mono tabular-nums shrink-0 ${
                      active ? 'bg-surface/20 text-white' : 'bg-canvas border border-line text-ink-subtle'
                    }`}
                  >
                    {it.badge}
                  </span>
                )}
              </button>
            )
          })}
      </nav>

      <div className="p-3 border-t border-line space-y-2 shrink-0">
        <div className="px-2 py-1">
          <div className="text-xs font-medium text-ink truncate">{meQuery.data?.principal_id || 'Tài khoản đơn vị'}</div>
          <div className="text-[11px] text-ink-subtle truncate">{tenantKey}</div>
        </div>
        <button
          type="button"
          onClick={() => {
            logout()
            navigate('/login', { replace: true })
          }}
          className="w-full flex items-center justify-center gap-1.5 px-3 py-1.5 rounded-lg border border-line bg-canvas text-xs text-ink-muted hover:text-danger hover:border-danger/40 transition-colors cursor-pointer"
        >
          <LogOut className="w-3.5 h-3.5" />
          Đăng xuất
        </button>
      </div>
    </div>
  )

  return (
    <div className="min-h-full bg-canvas flex">
      <aside className="hidden lg:block w-[244px] shrink-0 sticky top-0 h-screen">
        {sidebarContent}
      </aside>

      {mobileNavOpen && (
        <div className="fixed inset-0 z-40 lg:hidden flex">
          <div className="w-[240px] max-w-[80vw] h-full shadow-xl">{sidebarContent}</div>
          <button
            type="button"
            aria-label="Đóng menu nền"
            onClick={() => setMobileNavOpen(false)}
            className="flex-1 bg-ink/30 cursor-pointer"
          />
        </div>
      )}

      <div className="flex-1 min-w-0 flex flex-col">
        <header className="sticky top-0 z-20 h-14 border-b border-line bg-surface px-4 sm:px-6 flex items-center justify-between gap-3">
          <div className="flex items-center gap-2.5 min-w-0">
            <button
              type="button"
              onClick={() => setMobileNavOpen(true)}
              className="lg:hidden p-1.5 rounded-lg border border-line bg-canvas text-ink cursor-pointer"
              aria-label="Mở menu điều hướng"
            >
              <Menu className="w-4 h-4" />
            </button>
            <h1 className="text-sm sm:text-base font-semibold tracking-tight text-ink truncate">
              {section === 'home' && activeHandler ? activeHandler.title : SECTION_TITLES[section]}
            </h1>
          </div>

          {upcomingDeadlines.length > 0 && (
            <div className="relative shrink-0">
              <button
                type="button"
                onClick={() => setDeadlinesOpen((v) => !v)}
                className="inline-flex items-center gap-1.5 px-2.5 py-1.5 rounded-lg border border-warn/40 bg-warn-soft text-warn text-xs font-medium hover:border-warn transition-colors cursor-pointer"
              >
                <CalendarClock className="w-3.5 h-3.5" />
                <span className="tabular-nums">{upcomingDeadlines.length} mốc sắp tới</span>
              </button>

              {deadlinesOpen && (
                <div className="absolute right-0 mt-2 w-80 max-w-[90vw] rounded-xl border border-line bg-surface shadow-lg p-3 space-y-2 z-30">
                  <div className="flex items-center justify-between pb-2 border-b border-line">
                    <span className="text-xs font-semibold text-ink">Lịch khóa sổ &amp; hạn nộp sắp tới</span>
                    <button
                      type="button"
                      onClick={() => setDeadlinesOpen(false)}
                      className="text-ink-subtle hover:text-ink cursor-pointer"
                      aria-label="Đóng lịch hạn"
                    >
                      <X className="w-3.5 h-3.5" />
                    </button>
                  </div>
                  <div className="space-y-1.5">
                    {upcomingDeadlines.slice(0, 6).map((d, idx) => {
                      const linked = harness?.handlers?.find((h) => h.id === d.handler_id)
                      const badge =
                        d.daysLeft !== null
                          ? d.daysLeft === 0
                            ? 'Hôm nay'
                            : `Còn ${d.daysLeft} ngày`
                          : d.schedule
                      return (
                        <button
                          key={idx}
                          type="button"
                          disabled={!linked}
                          onClick={() => linked && handleEnterHandler(linked)}
                          className={`w-full text-left px-2.5 py-2 rounded-lg border border-line bg-canvas text-xs flex items-start justify-between gap-2 ${
                            linked ? 'hover:border-brand cursor-pointer' : 'cursor-default opacity-80'
                          }`}
                        >
                          <span className="text-ink leading-snug">{d.title}</span>
                          <span className="font-mono text-[11px] font-semibold text-warn tabular-nums shrink-0">
                            {badge}
                          </span>
                        </button>
                      )
                    })}
                  </div>
                </div>
              )}
            </div>
          )}
        </header>

        <div className="flex-1 w-full max-w-[1440px] mx-auto px-4 sm:px-6 lg:px-8 py-5">
          {section === 'home' && (
            <>
              {hasTaskHub && !activeHandler && harness && (
                <SheetOpsTaskHub
                  cfg={cfg}
                  harness={harness}
                  canManage={canManage}
                  onManageHandlers={() => navigate('/sheetops/settings?mode=advanced&tab=playbook')}
                  onOpenTools={(mode) => navigate(mode === 'diff' ? '/sheetops/tools' : `/sheetops/tools?mode=${mode}`)}
                  onSelectHandler={handleEnterHandler}
                />
              )}

              {(!hasTaskHub || activeHandler) && (
                <div className="space-y-4">
                  {activeHandler ? (
                    <div className="flex flex-wrap items-center justify-between gap-2 pb-3 border-b border-line text-xs">
                      <div className="flex flex-wrap items-center gap-2 min-w-0">
                        <button
                          type="button"
                          onClick={() => {
                            setTransientHandler(null)
                            setDetectedBanner('')
                            navigate('/sheetops')
                          }}
                          className="inline-flex items-center gap-1 font-medium text-ink-muted hover:text-ink cursor-pointer"
                        >
                          <ArrowLeft className="w-3.5 h-3.5" />
                          Quay lại Làm việc nhanh
                        </button>
                        <span className="text-ink-subtle">/</span>
                        <span className="font-semibold text-ink truncate">{activeHandler.title}</span>
                      </div>
                      {detectedBanner && (
                        <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded-md bg-ok-soft text-ok text-[11px] font-medium">
                          <CheckCircle2 className="w-3 h-3 shrink-0" />
                          {detectedBanner}
                        </span>
                      )}
                    </div>
                  ) : (
                    <div className="inline-flex rounded-lg border border-line bg-surface p-0.5 text-xs font-medium">
                      <button
                        type="button"
                        onClick={() => setFlow('audit')}
                        className={`px-3 py-1.5 rounded-md cursor-pointer ${
                          flow === 'audit' ? 'bg-brand text-white' : 'text-ink-muted hover:text-ink'
                        }`}
                      >
                        Soát lỗi bảng tính
                      </button>
                      <button
                        type="button"
                        onClick={() => setFlow('solve')}
                        className={`px-3 py-1.5 rounded-md cursor-pointer ${
                          flow === 'solve' ? 'bg-brand text-white' : 'text-ink-muted hover:text-ink'
                        }`}
                      >
                        Chỉnh số &amp; Xuất hồ sơ
                      </button>
                    </div>
                  )}

                  {flow === 'audit' ? (
                    <SheetOpsAuditTab
                      cfg={cfg}
                      tenantKey={tenantKey}
                      tenantCfg={tenantCfg}
                      ruleProfiles={ruleProfiles}
                      ruleLabels={ruleLabels}
                      prefillSourceKind={activeHandler?.source_mode}
                      prefillFile={prefillFile}
                      prefillUrl={prefillUrl}
                      prefillAssetName={prefillAssetName}
                      prefillNonce={prefillNonce}
                      onSendToSolve={(file) => {
                        const solveHandler = harness?.handlers?.find((h) => h.mode === 'solve') ?? {
                          id: 'solve-from-audit',
                          title: 'Cân đối phương án',
                          mode: 'solve' as const,
                          solve_mode: 'locked_balance' as const,
                          source_mode: 'file' as const,
                        }
                        handleEnterHandler(solveHandler, { reason: `Chuyển từ Kiểm toán: ${file.name}`, file })
                      }}
                    />
                  ) : (
                    <SheetOpsSolveTab
                      cfg={cfg}
                      tenantCfg={tenantCfg}
                      docxTemplates={docxTemplates}
                      lockedMode={activeHandler?.solve_mode}
                      prefillMode={activeHandler?.solve_mode}
                      prefillFile={prefillFile}
                      prefillUrl={prefillUrl}
                      prefillNonce={prefillNonce}
                    />
                  )}
                </div>
              )}
            </>
          )}

          {section === 'tools' && (
            <SheetOpsToolsView
              cfg={cfg}
              onSendToAudit={(file, reason) => {
                const auditHandler =
                  harness?.handlers?.find((h) => h.mode === 'audit' && h.source_mode !== 'url') ??
                  harness?.handlers?.find((h) => h.mode === 'audit') ?? {
                    id: 'audit-from-merge',
                    title: 'Kiểm toán bản tổng hợp',
                    mode: 'audit' as const,
                    source_mode: 'file' as const,
                  }
                handleEnterHandler(auditHandler, { reason, file })
              }}
            />
          )}

          {section === 'vault' && (
            <SheetOpsVaultView
              cfg={cfg}
              tenantKey={tenantKey}
              tenantCfg={tenantCfg}
              docxTemplates={docxTemplates}
              workbooks={workbooks}
              canManage={canManage}
              onRunAuditUrl={handleRunAuditUrlFromVault}
              onRunAuditAsset={handleRunAuditAssetFromVault}
              onRefreshProfiles={() => void profilesQuery.refetch()}
            />
          )}

          {section === 'assistant' && (
            <SheetOpsAssistantView key={assistantNonce} cfg={cfg} initialPrompt={assistantPrompt} initialFile={assistantFile} />
          )}

          {section === 'settings' && canManage && (
            <SheetOpsSettingsView
              cfg={cfg}
              tenantCfg={tenantCfg}
              harness={harness}
              ruleProfiles={ruleProfiles}
              ruleLabels={ruleLabels}
              docxTemplates={docxTemplates}
              onRefreshProfiles={() => void profilesQuery.refetch()}
              onRefreshHarness={() => void harnessQuery.refetch()}
            />
          )}
        </div>
      </div>
    </div>
  )
}
