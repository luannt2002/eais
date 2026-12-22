import { useQuery, useQueryClient } from '@tanstack/react-query'
import {
  Activity,
  AlertTriangle,
  BarChart3,
  Bot,
  Compass,
  Database,
  FileSearch,
  FlaskConical,
  FolderKanban,
  KeyRound,
  Layers,
  LogOut,
  Menu,
  MessageSquareText,
  Scale,
  Search,
  ShieldCheck,
  X,
} from 'lucide-react'
import { useCallback, useEffect, useMemo, useState } from 'react'
import { NavLink, Outlet, useLocation, useNavigate } from 'react-router-dom'
import { getAuthMe, getHealth } from '../api/client'
import { getWorkspaces } from '../api/workspaces'
import { useIsAdmin } from '../hooks/useIsAdmin'
import { decodeJwtPayload, useSessionStore } from '../store/session'
import { StatusBadge } from './StatusBadge'
import { ThemeToggle } from './ThemeToggle'
import { CommandPalette, type PaletteNavItem } from './ui/CommandPalette'
import { ResizeHandle, useResizableWidth } from './ui/SplitPane'

type ConsoleNavMode = 'pilot' | 'lab'

const NAV_MODE_STORAGE_KEY = 'eais.console.nav_mode'

function readNavMode(): ConsoleNavMode {
  try {
    return localStorage.getItem(NAV_MODE_STORAGE_KEY) === 'lab' ? 'lab' : 'pilot'
  } catch {
    return 'pilot'
  }
}

interface NavGroup {
  label: string
  labOnly?: boolean
  items: (PaletteNavItem & { end: boolean; anyCapabilities?: string[] })[]
}

const NAV_GROUPS: NavGroup[] = [
  {
    label: 'Không gian & Quyền',
    items: [
      {
        to: '/workspaces',
        label: 'Workspaces',
        desc: 'Không gian dự án, Bot & thành viên',
        group: 'Không gian & Quyền',
        icon: FolderKanban,
        end: false,
      },
      {
        to: '/access',
        label: 'Tổ chức & Phân quyền',
        desc: 'Thành viên, Cây tổ chức & API Key',
        group: 'Không gian & Quyền',
        icon: KeyRound,
        end: false,
        anyCapabilities: ['members.manage', 'rbac.manage', 'keys.manage'],
      },
    ],
  },
  {
    label: 'Dữ liệu & Bot',
    items: [
      {
        to: '/ingest',
        label: 'Kho tài liệu',
        desc: 'Tải lên & kiểm định tài liệu',
        group: 'Dữ liệu & Bot',
        icon: Database,
        end: false,
      },
      {
        to: '/bots',
        label: 'Bot Studio',
        desc: 'Tạo Bot, Dữ liệu & API Key',
        group: 'Dữ liệu & Bot',
        icon: Bot,
        end: false,
        anyCapabilities: ['agents.manage', 'workspaces.manage'],
      },
    ],
  },
  {
    label: 'Hỏi Đáp',
    items: [
      {
        to: '/query',
        label: 'Bot Playground',
        desc: 'Kiểm thử Bot, RAG/SQL & X-Ray Trace',
        group: 'Hỏi Đáp',
        icon: MessageSquareText,
        end: false,
        anyCapabilities: ['agents.manage', 'workspaces.manage', 'config.manage'],
      },
    ],
  },
  {
    label: 'Quản trị & Duyệt',
    items: [
      {
        to: '/governance',
        label: 'Duyệt & Kiểm toán',
        desc: 'Cấu hình, 4 mắt & C0–C7',
        group: 'Quản trị & Duyệt',
        icon: Scale,
        end: false,
        anyCapabilities: ['approvals.decide', 'compliance.export', 'config.manage'],
      },
    ],
  },
  {
    label: 'Kỹ sư / Lab',
    labOnly: true,
    items: [
      {
        to: '/analytics',
        label: 'Thống kê & Chi phí',
        desc: 'Bot, WS, Token & Độ trễ',
        group: 'Kỹ sư / Lab',
        icon: BarChart3,
        end: false,
      },
      {
        to: '/evidence',
        label: 'Bằng chứng',
        desc: 'Nguồn trích & X-Ray Trace',
        group: 'Kỹ sư / Lab',
        icon: FileSearch,
        end: false,
      },
      {
        to: '/operations',
        label: 'Đối soát & Kết nối',
        desc: 'Báo cáo, Connectors & Gate',
        group: 'Kỹ sư / Lab',
        icon: Layers,
        end: false,
        anyCapabilities: ['reports.manage', 'sql.admin', 'tools.manage'],
      },
    ],
  },
]

export function AppShell() {
  const { baseUrl, token, tenantHint, workspaceHint, setTenantHint, setWorkspaceHint, logout } = useSessionStore()
  const qc = useQueryClient()
  const claims = decodeJwtPayload(token)
  const location = useLocation()
  const navigate = useNavigate()
  const [mobileOpen, setMobileOpen] = useState(false)
  const [paletteOpen, setPaletteOpen] = useState(false)
  const [navMode, setNavMode] = useState<ConsoleNavMode>(readNavMode)
  const [tenantAccessWarning, setTenantAccessWarning] = useState<string | null>(null)

  const handleSetNavMode = useCallback((next: ConsoleNavMode) => {
    setNavMode(next)
    try {
      localStorage.setItem(NAV_MODE_STORAGE_KEY, next)
    } catch {
      void 0
    }
  }, [])
  const sidebarResize = useResizableWidth({
    storageKey: 'eais.sidebar.width',
    defaultWidth: 256,
    minWidth: 210,
    maxWidth: 380,
  })

  useEffect(() => {
    setMobileOpen(false)
  }, [location.pathname, location.search])

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault()
        setPaletteOpen((v) => !v)
      } else if (e.key === 'Escape' && mobileOpen) {
        setMobileOpen(false)
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [mobileOpen])

  const meQuery = useQuery({
    queryKey: ['auth-me', baseUrl, token, tenantHint],
    queryFn: async () => {
      try {
        return await getAuthMe({ baseUrl, token, tenantHint })
      } catch (err) {
        if (tenantHint) {
          const fallbackTenant = String(claims?.tenant_id || '').trim()
          const nextTenant = fallbackTenant && fallbackTenant !== tenantHint ? fallbackTenant : ''
          setTenantAccessWarning(
            `Không thể chuyển sang tổ chức "${tenantHint}" (không có quyền hoặc tổ chức chưa sẵn sàng). Đã tự động quay về "${nextTenant || 'mặc định'}".`,
          )
          setTenantHint(nextTenant)
          return getAuthMe({ baseUrl, token, tenantHint: nextTenant })
        }
        throw err
      }
    },
    enabled: token.trim().length > 0,
    placeholderData: (prev) => prev,
    retry: false,
  })

  const health = useQuery({
    queryKey: ['healthz', baseUrl],
    queryFn: () => getHealth(baseUrl),
    refetchInterval: 20_000,
    retry: false,
  })

  const workspacesQuery = useQuery({
    queryKey: ['workspaces', baseUrl, token, tenantHint],
    queryFn: () => getWorkspaces({ baseUrl, token, tenantHint }),
    enabled: token.trim().length > 0 && Boolean(meQuery.data),
    retry: false,
  })
  const isAdmin = useIsAdmin()
  const visibleWorkspaces = useMemo(() => workspacesQuery.data?.workspaces ?? [], [workspacesQuery.data])

  useEffect(() => {
    if (!workspacesQuery.isSuccess) return
    if (visibleWorkspaces.length === 0) {
      if (workspaceHint) setWorkspaceHint('')
      return
    }
    const first = visibleWorkspaces[0]
    if (first && (!workspaceHint || !visibleWorkspaces.some((w) => w.workspace_id === workspaceHint))) {
      setWorkspaceHint(first.workspace_id)
    }
  }, [setWorkspaceHint, visibleWorkspaces, workspaceHint, workspacesQuery.isSuccess])

  const healthOk = health.data?.status === 'ok'
  const activeMemberships = useMemo(
    () => (meQuery.data?.memberships ?? []).filter((m) => m.active !== false),
    [meQuery.data],
  )
  const activeTenant = tenantHint || meQuery.data?.active_tenant || String(claims?.tenant_id || '')

  const handleSwitchTenant = useCallback(
    (nextTenant: string) => {
      const clean = nextTenant.trim()
      if (!clean) return
      setTenantAccessWarning(null)
      if (clean !== tenantHint) {
        qc.removeQueries({ predicate: (q) => q.queryKey[0] !== 'healthz' && q.queryKey[0] !== 'auth-me' })
        setTenantHint(clean)
      }
    },
    [qc, setTenantHint, tenantHint],
  )

  const handleLogout = useCallback(() => {
    qc.clear()
    logout()
  }, [logout, qc])

  useEffect(() => {
    if (!meQuery.data) return
    const allowed = new Set(activeMemberships.map((m) => m.tenant_id))
    if (tenantHint && !allowed.has(tenantHint) && meQuery.data.active_tenant) {
      setTenantHint(meQuery.data.active_tenant)
    }
  }, [activeMemberships, meQuery.data, setTenantHint, tenantHint])

  const visibleNavGroups = useMemo(() => {
    const me = meQuery.data
    const capSet = new Set(me?.capabilities ?? [])
    const fullScope = Boolean(me?.scope_all && !me?.delegated)
    return NAV_GROUPS.filter((g) => !g.labOnly || navMode === 'lab')
      .map((g) => ({
        ...g,
        items: g.items.filter((it) => {
          if (!it.anyCapabilities || it.anyCapabilities.length === 0) return true
          if (!me) return false
          return fullScope || it.anyCapabilities.some((cap) => capSet.has(cap))
        }),
      }))
      .filter((g) => g.items.length > 0)
  }, [meQuery.data, navMode])

  const flatNavItems = useMemo(() => visibleNavGroups.flatMap((g) => g.items), [visibleNavGroups])
  const paletteTenants = useMemo(
    () =>
      activeMemberships.map((m) => ({
        tenantId: m.tenant_id,
        roles: m.roles,
        active: m.tenant_id === activeTenant,
      })),
    [activeMemberships, activeTenant],
  )

  const sidebarContent = (
    <>
      <div className="h-14 px-5 border-b border-line flex items-center justify-between shrink-0">
        <div className="flex items-center gap-2.5">
          <div className="h-7 w-7 rounded-control bg-brand-gradient text-white shadow-brand flex items-center justify-center">
            <ShieldCheck className="h-4 w-4" />
          </div>
          <div>
            <div className="text-sm font-semibold tracking-tight leading-none text-ink">
              EAIS Console
            </div>
            <div className="text-[11px] text-ink-subtle mt-0.5">Control &amp; Truth Layer</div>
          </div>
        </div>
        <button
          type="button"
          onClick={() => setMobileOpen(false)}
          className="lg:hidden rounded-control p-1.5 text-ink-subtle hover:bg-surface-muted hover:text-ink cursor-pointer"
          aria-label="Đóng menu"
        >
          <X className="h-4 w-4" />
        </button>
      </div>

      <div className="px-3 pt-3 pb-1 shrink-0 space-y-2">
        <button
          type="button"
          onClick={() => setPaletteOpen(true)}
          className="w-full flex items-center justify-between gap-2 rounded-control border border-line bg-surface-muted px-2.5 py-1.5 text-xs text-ink-subtle hover:border-line-strong hover:text-ink transition-colors duration-150 cursor-pointer"
        >
          <span className="flex items-center gap-2 truncate">
            <Search className="h-3.5 w-3.5 shrink-0" />
            Tìm nhanh...
          </span>
          <kbd className="rounded border border-line bg-surface px-1.5 py-0.5 text-[10px] font-mono text-ink-subtle">
            Ctrl K
          </kbd>
        </button>
        <div
          role="radiogroup"
          aria-label="Chế độ hiển thị điều hướng"
          className="grid grid-cols-2 gap-0.5 rounded-control border border-line bg-surface-muted p-0.5"
        >
          <button
            type="button"
            role="radio"
            aria-checked={navMode === 'pilot'}
            title="Chế độ Pilot (mặc định) — 4 nhóm điều hướng lõi"
            onClick={() => handleSetNavMode('pilot')}
            className={`inline-flex items-center justify-center gap-1.5 rounded px-2 py-1 text-[11px] font-medium transition-colors duration-150 cursor-pointer ${
              navMode === 'pilot'
                ? 'bg-surface text-ink shadow-sm'
                : 'text-ink-subtle hover:text-ink'
            }`}
          >
            <Compass className="h-3 w-3 shrink-0" />
            <span className="truncate">Pilot</span>
          </button>
          <button
            type="button"
            role="radio"
            aria-checked={navMode === 'lab'}
            title="Chế độ Kỹ sư / Lab — hiển thị đầy đủ phân tích, bằng chứng và vận hành"
            onClick={() => handleSetNavMode('lab')}
            className={`inline-flex items-center justify-center gap-1.5 rounded px-2 py-1 text-[11px] font-medium transition-colors duration-150 cursor-pointer ${
              navMode === 'lab'
                ? 'bg-surface text-accent shadow-sm'
                : 'text-ink-subtle hover:text-ink'
            }`}
          >
            <FlaskConical className="h-3 w-3 shrink-0" />
            <span className="truncate">Kỹ sư / Lab</span>
          </button>
        </div>
      </div>

      <nav className="px-3 py-2 flex-1 min-h-0 space-y-3 overflow-y-auto" aria-label="Điều hướng chính">
        {visibleNavGroups.map((group) => (
          <div key={group.label} className="space-y-0.5">
            <div className="px-2.5 pb-1 text-xs font-medium uppercase tracking-wider text-ink-subtle">
              {group.label}
            </div>
            {group.items.map(({ to, label, icon: Icon, end }) => (
              <NavLink
                key={to}
                to={to}
                end={end}
                className={({ isActive }) =>
                  `flex items-center gap-2.5 rounded-control px-2.5 py-1.5 text-[13px] transition-colors duration-150 ${
                    isActive
                      ? 'bg-accent-soft text-accent border-l-2 border-accent font-medium'
                      : 'text-ink-muted hover:bg-surface-muted hover:text-ink'
                  }`
                }
              >
                {({ isActive }) => (
                  <>
                    <Icon className={`h-4 w-4 shrink-0 ${isActive ? 'text-accent' : 'text-ink-subtle'}`} />
                    <span className="truncate">{label}</span>
                  </>
                )}
              </NavLink>
            ))}
          </div>
        ))}
      </nav>

      <div className="p-3 border-t border-line space-y-2 bg-surface-muted/60 shrink-0">
        <div className="flex items-center justify-between text-xs">
          <span className="text-ink-muted flex items-center gap-1.5">
            <Activity className="h-3.5 w-3.5" />
            Backend
          </span>
          {health.isLoading ? (
            <StatusBadge tone="neutral">checking</StatusBadge>
          ) : healthOk ? (
            <StatusBadge tone="success">ok</StatusBadge>
          ) : (
            <StatusBadge tone="danger">offline</StatusBadge>
          )}
        </div>

        <div className="rounded-control border border-line bg-surface p-2.5 space-y-2 shadow-card">
          <div className="flex items-center justify-between gap-2 text-xs">
            <span className="font-medium text-ink truncate" title={String(claims?.sub || '')}>
              {claims?.sub ? String(claims.sub) : 'Phiên đăng nhập'}
            </span>
            <StatusBadge tone="success">hoạt động</StatusBadge>
          </div>
          {activeMemberships.length > 1 ? (
            <select
              aria-label="Chuyển tổ chức"
              value={tenantHint || meQuery.data?.active_tenant || ''}
              onChange={(e) => handleSwitchTenant(e.target.value)}
              className="w-full h-8 rounded border border-line bg-surface-muted px-2 text-xs text-ink truncate focus:border-ink focus:bg-surface focus:outline-none"
            >
              {activeMemberships.map((m) => (
                <option key={`${m.tenant_id}:${m.workspace_id || ''}`} value={m.tenant_id}>
                  {m.tenant_id} ({m.roles[0] ?? 'member'})
                </option>
              ))}
            </select>
          ) : (
            activeTenant && (
              <div className="text-xs text-ink-subtle truncate font-mono">
                {activeTenant}
              </div>
            )
          )}
          {visibleWorkspaces.length > 0 ? (
            <select
              aria-label="Chuyển Workspace"
              value={workspaceHint}
              onChange={(e) => {
                const nextWs = e.target.value
                setWorkspaceHint(nextWs)
                qc.removeQueries({
                  predicate: (q) => q.queryKey[0] !== 'healthz' && q.queryKey[0] !== 'auth-me' && q.queryKey[0] !== 'workspaces',
                })
                if (location.pathname.startsWith('/workspaces/') && nextWs) {
                  navigate(`/workspaces/${encodeURIComponent(nextWs)}${location.search}`)
                }
              }}
              className="w-full h-8 rounded border border-line bg-surface-muted px-2 text-xs font-mono text-ink truncate focus:border-ink focus:bg-surface focus:outline-none"
            >
              {visibleWorkspaces.map((w) => (
                <option key={w.workspace_id} value={w.workspace_id}>
                  WS: {w.name}
                </option>
              ))}
            </select>
          ) : (
            workspacesQuery.isSuccess && isAdmin && (
              <NavLink
                to="/workspaces"
                className="block rounded border border-warn/30 bg-warn-soft px-2 py-1 text-[11px] text-warn hover:opacity-90"
              >
                Chưa có Workspace — Tạo mới
              </NavLink>
            )
          )}
          <ThemeToggle />
          <button
            type="button"
            onClick={handleLogout}
            className="w-full inline-flex items-center justify-center gap-1.5 rounded-control border border-line px-2.5 py-1.5 text-xs font-medium text-ink-muted hover:bg-surface-muted hover:text-ink transition-colors duration-150 cursor-pointer"
          >
            <LogOut className="h-3.5 w-3.5" />
            Đăng xuất
          </button>
        </div>
      </div>
    </>
  )

  return (
    <div className="min-h-screen bg-canvas text-ink flex flex-col lg:flex-row">
      <header className="lg:hidden sticky top-0 z-30 h-14 px-4 border-b border-line bg-surface/95 backdrop-blur flex items-center justify-between gap-2">
        <div className="flex items-center gap-2.5 min-w-0">
          <button
            type="button"
            onClick={() => setMobileOpen(true)}
            className="rounded-control border border-line p-2 text-ink-muted hover:bg-surface-muted cursor-pointer"
            aria-label="Mở menu điều hướng"
          >
            <Menu className="h-4 w-4" />
          </button>
          <div className="flex items-center gap-2 min-w-0">
            <div className="h-6 w-6 rounded bg-brand-gradient text-white flex items-center justify-center shrink-0">
              <ShieldCheck className="h-3.5 w-3.5" />
            </div>
            <span className="text-sm font-semibold tracking-tight truncate">EAIS Console</span>
          </div>
        </div>
        <div className="flex items-center gap-2 shrink-0">
          <button
            type="button"
            onClick={() => setPaletteOpen(true)}
            className="rounded-control border border-line p-1.5 text-ink-muted hover:bg-surface-muted cursor-pointer"
            aria-label="Tìm nhanh"
          >
            <Search className="h-4 w-4" />
          </button>
          {activeTenant && (
            <span className="hidden sm:inline-block max-w-36 truncate rounded border border-line bg-surface-muted px-2 py-0.5 text-[11px] font-mono text-ink-muted">
              {activeTenant}
            </span>
          )}
          <StatusBadge tone={healthOk ? 'success' : 'danger'}>
            {healthOk ? 'ok' : 'offline'}
          </StatusBadge>
        </div>
      </header>

      {mobileOpen && (
        <div className="lg:hidden fixed inset-0 z-40 flex">
          <div
            className="fixed inset-0 bg-ink/40 backdrop-blur-[1px]"
            onClick={() => setMobileOpen(false)}
            aria-hidden="true"
          />
          <aside className="relative z-10 w-72 max-w-[85vw] bg-surface h-full border-r border-line flex flex-col shadow-pop">
            {sidebarContent}
          </aside>
        </div>
      )}

      <aside
        className="hidden lg:flex lg:sticky lg:top-0 lg:h-screen shrink-0 bg-surface flex-col"
        style={{ width: sidebarResize.width }}
      >
        {sidebarContent}
      </aside>
      <ResizeHandle
        dragging={sidebarResize.dragging}
        label="Kéo để thay đổi độ rộng thanh điều hướng (nhấp đúp để đặt lại 256px)"
        className="lg:sticky lg:top-0 lg:h-screen"
        {...sidebarResize.handleProps}
      />

      <main className="flex-1 min-w-0 flex flex-col">
        {tenantAccessWarning && (
          <div className="px-4 py-2.5 bg-warn-soft border-b border-warn/30 text-xs text-warn flex items-center justify-between gap-2">
            <span className="inline-flex items-center gap-2">
              <AlertTriangle className="h-4 w-4 shrink-0" />
              {tenantAccessWarning}
            </span>
            <button
              type="button"
              onClick={() => setTenantAccessWarning(null)}
              className="hover:opacity-75 cursor-pointer"
            >
              <X className="h-3.5 w-3.5" />
            </button>
          </div>
        )}
        <Outlet key={tenantHint || claims?.tenant_id || 'default'} />
      </main>

      <CommandPalette
        open={paletteOpen}
        onClose={() => setPaletteOpen(false)}
        navItems={flatNavItems}
        tenants={paletteTenants}
        onSelectTenant={handleSwitchTenant}
      />
    </div>
  )
}
