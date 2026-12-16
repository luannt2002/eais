import { useQuery, useQueryClient } from '@tanstack/react-query'
import {
  Activity,
  AlertTriangle,
  BarChart3,
  Database,
  FileSearch,
  Home,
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
import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { NavLink, Outlet, useLocation, useSearchParams } from 'react-router-dom'
import { getAuthMe, getHealth } from '../api/client'
import { decodeJwtPayload, useSessionStore } from '../store/session'
import { StatusBadge } from './StatusBadge'
import { ThemeToggle } from './ThemeToggle'
import { CommandPalette, type PaletteNavItem } from './ui/CommandPalette'

const NAV_GROUPS: { label: string; items: (PaletteNavItem & { end: boolean; adminOnly?: boolean })[] }[] = [
  {
    label: 'Tổng quan',
    items: [
      { to: '/', label: 'Tổng quan', desc: 'Danh bạ Bot & bắt đầu', group: 'Tổng quan', icon: Home, end: true },
      { to: '/analytics', label: 'Thống kê & Chi phí', desc: 'Bot, WS, Token & Độ trễ', group: 'Tổng quan', icon: BarChart3, end: false },
    ],
  },
  {
    label: 'Vận hành',
    items: [
      { to: '/query', label: 'Hỏi đáp AI', desc: 'Trả lời có kiểm soát', group: 'Vận hành', icon: MessageSquareText, end: false },
      { to: '/ingest', label: 'Kho tài liệu', desc: 'Tải lên & kiểm định', group: 'Vận hành', icon: Database, end: false },
      { to: '/evidence', label: 'Bằng chứng', desc: 'Nguồn trích & Lab', group: 'Vận hành', icon: FileSearch, end: false },
      { to: '/operations', label: 'Đối soát & Kết nối', desc: 'Báo cáo, Connectors & Gate', group: 'Vận hành', icon: Layers, end: false, adminOnly: true },
    ],
  },
  {
    label: 'Quản trị',
    items: [
      { to: '/governance', label: 'Duyệt & Kiểm toán', desc: 'Cấu hình, 4 mắt & C0–C7', group: 'Quản trị', icon: Scale, end: false, adminOnly: true },
      { to: '/access', label: 'Quyền & Ủy quyền', desc: 'Thành viên & Agent', group: 'Quản trị', icon: KeyRound, end: false, adminOnly: true },
    ],
  },
]

export function AppShell() {
  const { baseUrl, token, tenantHint, setTenantHint, logout } = useSessionStore()
  const qc = useQueryClient()
  const claims = decodeJwtPayload(token)
  const location = useLocation()
  const [searchParams, setSearchParams] = useSearchParams()
  const [mobileOpen, setMobileOpen] = useState(false)
  const [paletteOpen, setPaletteOpen] = useState(false)
  const [tenantAccessWarning, setTenantAccessWarning] = useState<string | null>(null)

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

  const lastUrlTenantRef = useRef<string>('')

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
          lastUrlTenantRef.current = nextTenant
          setTenantHint(nextTenant)
          setSearchParams(
            (prev) => {
              const fixed = new URLSearchParams(prev)
              if (nextTenant) fixed.set('tenant', nextTenant)
              else fixed.delete('tenant')
              return fixed
            },
            { replace: true },
          )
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
      lastUrlTenantRef.current = clean
      if (clean !== tenantHint) {
        qc.removeQueries({ predicate: (q) => q.queryKey[0] !== 'healthz' && q.queryKey[0] !== 'auth-me' })
        setTenantHint(clean)
      }
      setSearchParams(
        (prev) => {
          const next = new URLSearchParams(prev)
          next.set('tenant', clean)
          return next
        },
        { replace: true },
      )
    },
    [qc, setSearchParams, setTenantHint, tenantHint],
  )

  const handleLogout = useCallback(() => {
    qc.clear()
    logout()
  }, [logout, qc])

  const urlTenantParam = (searchParams.get('tenant') || '').trim()

  useEffect(() => {
    if (!meQuery.isError || !tenantHint) return
    const fallbackTenant = String(claims?.tenant_id || '').trim()
    const nextTenant = fallbackTenant && fallbackTenant !== tenantHint ? fallbackTenant : ''
    setTenantAccessWarning(
      `Không thể chuyển sang tổ chức "${tenantHint}" (không có quyền hoặc tổ chức chưa sẵn sàng). Đã tự động quay về "${nextTenant || 'mặc định'}".`,
    )
    lastUrlTenantRef.current = nextTenant
    setTenantHint(nextTenant)
    setSearchParams(
      (prev) => {
        const fixed = new URLSearchParams(prev)
        if (nextTenant) fixed.set('tenant', nextTenant)
        else fixed.delete('tenant')
        return fixed
      },
      { replace: true },
    )
  }, [claims?.tenant_id, meQuery.isError, setSearchParams, setTenantHint, tenantHint])

  useEffect(() => {
    if (!meQuery.data) return
    const allowed = new Set(activeMemberships.map((m) => m.tenant_id))
    if (urlTenantParam) {
      if (urlTenantParam === lastUrlTenantRef.current) return
      lastUrlTenantRef.current = urlTenantParam
      if (allowed.has(urlTenantParam)) {
        setTenantAccessWarning(null)
        if (urlTenantParam !== tenantHint) {
          qc.removeQueries({ predicate: (q) => q.queryKey[0] !== 'healthz' && q.queryKey[0] !== 'auth-me' })
          setTenantHint(urlTenantParam)
        }
      } else {
        setTenantAccessWarning(
          `Tài khoản hiện tại không có quyền truy cập tổ chức "${urlTenantParam}". Đã tự động chuyển về "${meQuery.data.active_tenant}".`,
        )
        lastUrlTenantRef.current = meQuery.data.active_tenant
        setSearchParams(
          (prev) => {
            const fixed = new URLSearchParams(prev)
            fixed.set('tenant', meQuery.data!.active_tenant)
            return fixed
          },
          { replace: true },
        )
        if (tenantHint && !allowed.has(tenantHint)) {
          setTenantHint(meQuery.data.active_tenant)
        }
      }
    } else if (meQuery.data.active_tenant) {
      const target = tenantHint && allowed.has(tenantHint) ? tenantHint : meQuery.data.active_tenant
      if (tenantHint && !allowed.has(tenantHint)) {
        setTenantHint(target)
      }
      lastUrlTenantRef.current = target
      setSearchParams(
        (prev) => {
          const next = new URLSearchParams(prev)
          next.set('tenant', target)
          return next
        },
        { replace: true },
      )
    }
  }, [activeMemberships, meQuery.data, qc, setSearchParams, setTenantHint, tenantHint, urlTenantParam])

  const isPrivileged = useMemo(() => {
    const roles = meQuery.data?.roles ?? claims?.roles ?? []
    if (roles.length === 0) return true
    return roles.some((r) => ['admin', 'director', 'reviewer', 'approver', 'auditor', 'platform_super_admin'].includes(String(r).toLowerCase()))
  }, [claims?.roles, meQuery.data?.roles])

  const visibleNavGroups = useMemo(
    () =>
      NAV_GROUPS.map((g) => ({
        ...g,
        items: g.items.filter((it) => !it.adminOnly || isPrivileged),
      })).filter((g) => g.items.length > 0),
    [isPrivileged],
  )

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
          <div className="h-7 w-7 rounded-control bg-slate-900 text-white flex items-center justify-center">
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

      <div className="px-3 pt-3 pb-1 shrink-0">
        <button
          type="button"
          onClick={() => setPaletteOpen(true)}
          className="w-full flex items-center justify-between gap-2 rounded-control border border-line bg-surface-muted px-2.5 py-1.5 text-xs text-ink-subtle hover:border-line-strong hover:text-ink transition-colors duration-150 cursor-pointer"
        >
          <span className="flex items-center gap-2 truncate">
            <Search className="h-3.5 w-3.5 shrink-0" />
            Tìm menu...
          </span>
          <kbd className="rounded border border-line bg-surface px-1.5 py-0.5 text-[10px] font-mono text-ink-subtle">
            Ctrl K
          </kbd>
        </button>
      </div>

      <nav className="p-3 flex-1 space-y-4 overflow-y-auto" aria-label="Điều hướng chính">
        {visibleNavGroups.map((group) => (
          <div key={group.label} className="space-y-1">
            <div className="px-2.5 pb-1 text-[11px] font-medium uppercase tracking-wider text-ink-subtle">
              {group.label}
            </div>
            {group.items.map(({ to, label, desc, icon: Icon, end }) => (
              <NavLink
                key={to}
                to={activeTenant ? `${to}?tenant=${encodeURIComponent(activeTenant)}` : to}
                end={end}
                className={({ isActive }) =>
                  `flex items-center gap-3 rounded-control px-2.5 py-2 text-sm transition-colors duration-150 ${
                    isActive
                      ? 'bg-accent-soft text-accent border-l-2 border-accent font-medium'
                      : 'text-ink-muted hover:bg-surface-muted hover:text-ink'
                  }`
                }
              >
                {({ isActive }) => (
                  <>
                    <Icon className={`h-4 w-4 shrink-0 ${isActive ? 'text-accent' : 'text-ink-subtle'}`} />
                    <div className="min-w-0 flex-1">
                      <div className="font-medium leading-tight truncate">{label}</div>
                      <div className="text-[11px] truncate mt-0.5 text-ink-subtle">{desc}</div>
                    </div>
                  </>
                )}
              </NavLink>
            ))}
          </div>
        ))}
      </nav>

      <div className="p-4 border-t border-line space-y-3 bg-surface-muted/60 shrink-0">
        <div className="flex items-center justify-between">
          <span className="text-xs text-ink-muted flex items-center gap-1.5">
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
          <div className="flex items-center justify-between text-[11px]">
            <span className="text-ink-subtle">Phiên đăng nhập</span>
            <StatusBadge tone="success">đang hoạt động</StatusBadge>
          </div>
          {claims?.sub && (
            <div className="text-xs font-medium text-ink truncate" title={String(claims.sub)}>
              {String(claims.sub)}
            </div>
          )}
          {activeMemberships.length > 1 ? (
            <div className="space-y-1">
              <label className="block text-[11px] text-ink-subtle">Chuyển tổ chức</label>
              <select
                value={tenantHint || meQuery.data?.active_tenant || ''}
                onChange={(e) => handleSwitchTenant(e.target.value)}
                className="w-full rounded border border-line bg-surface-muted px-2 py-1 text-xs text-ink focus:border-ink focus:bg-surface focus:outline-none"
              >
                {activeMemberships.map((m) => (
                  <option key={`${m.tenant_id}:${m.workspace_id || ''}`} value={m.tenant_id}>
                    {m.tenant_id} ({m.roles.join(', ')})
                  </option>
                ))}
              </select>
            </div>
          ) : (
            activeTenant && (
              <div className="text-[11px] text-ink-subtle truncate font-mono">
                Tổ chức: {activeTenant}
              </div>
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
            <div className="h-6 w-6 rounded bg-slate-900 text-white flex items-center justify-center shrink-0">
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
            className="fixed inset-0 bg-slate-900/40 backdrop-blur-[1px]"
            onClick={() => setMobileOpen(false)}
            aria-hidden="true"
          />
          <aside className="relative z-10 w-72 max-w-[85vw] bg-surface h-full border-r border-line flex flex-col shadow-pop">
            {sidebarContent}
          </aside>
        </div>
      )}

      <aside className="hidden lg:flex lg:sticky lg:top-0 lg:h-screen w-64 shrink-0 border-r border-line bg-surface flex-col">
        {sidebarContent}
      </aside>

      <main className="flex-1 min-w-0 flex flex-col">
        {tenantAccessWarning && (
          <div className="px-4 py-2.5 bg-amber-50 border-b border-amber-200 text-xs text-amber-900 flex items-center justify-between gap-2">
            <span className="inline-flex items-center gap-2">
              <AlertTriangle className="h-4 w-4 shrink-0 text-amber-600" />
              {tenantAccessWarning}
            </span>
            <button
              type="button"
              onClick={() => setTenantAccessWarning(null)}
              className="text-amber-700 hover:text-amber-950 cursor-pointer"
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
