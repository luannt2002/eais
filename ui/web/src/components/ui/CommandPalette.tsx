import { Building2, CornerDownLeft, Search, X } from 'lucide-react'
import { type ComponentType, useEffect, useMemo, useRef, useState } from 'react'
import { useNavigate } from 'react-router-dom'

export interface PaletteNavItem {
  to: string
  label: string
  desc: string
  group: string
  icon: ComponentType<{ className?: string }>
}

export interface PaletteTenantItem {
  tenantId: string
  roles: string[]
  active: boolean
}

interface CommandPaletteProps {
  open: boolean
  onClose: () => void
  navItems: PaletteNavItem[]
  tenants: PaletteTenantItem[]
  onSelectTenant: (tenantId: string) => void
}

interface FlatOption {
  id: string
  kind: 'nav' | 'tenant'
  title: string
  subtitle: string
  group: string
  badge?: string
  icon: ComponentType<{ className?: string }>
  onSelect: () => void
}

export function CommandPalette({
  open,
  onClose,
  navItems,
  tenants,
  onSelectTenant,
}: CommandPaletteProps) {
  const navigate = useNavigate()
  const [query, setQuery] = useState('')
  const [activeIndex, setActiveIndex] = useState(0)
  const inputRef = useRef<HTMLInputElement | null>(null)

  useEffect(() => {
    if (!open) return
    setQuery('')
    setActiveIndex(0)
    const id = window.setTimeout(() => inputRef.current?.focus(), 10)
    return () => window.clearTimeout(id)
  }, [open])

  const options = useMemo<FlatOption[]>(() => {
    const q = query.trim().toLowerCase()
    const navOpts: FlatOption[] = navItems
      .filter(
        (item) =>
          !q ||
          item.label.toLowerCase().includes(q) ||
          item.desc.toLowerCase().includes(q) ||
          item.group.toLowerCase().includes(q) ||
          item.to.toLowerCase().includes(q),
      )
      .map((item) => ({
        id: `nav:${item.to}`,
        kind: 'nav',
        title: item.label,
        subtitle: item.desc,
        group: item.group,
        badge: item.to,
        icon: item.icon,
        onSelect: () => {
          navigate(item.to)
          onClose()
        },
      }))

    const tenantOpts: FlatOption[] =
      tenants.length > 1
        ? tenants
            .filter((t) => !q || t.tenantId.toLowerCase().includes(q))
            .map((t) => ({
              id: `tenant:${t.tenantId}`,
              kind: 'tenant',
              title: t.tenantId,
              subtitle: `Vai trò: ${t.roles.join(', ')}`,
              group: 'Chuyển tổ chức',
              badge: t.active ? 'đang chọn' : undefined,
              icon: Building2,
              onSelect: () => {
                onSelectTenant(t.tenantId)
                onClose()
              },
            }))
        : []

    return [...navOpts, ...tenantOpts]
  }, [navItems, tenants, query, navigate, onClose, onSelectTenant])

  useEffect(() => {
    setActiveIndex(0)
  }, [query])

  useEffect(() => {
    if (!open) return
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.preventDefault()
        onClose()
      } else if (e.key === 'ArrowDown') {
        e.preventDefault()
        setActiveIndex((i) => (options.length === 0 ? 0 : (i + 1) % options.length))
      } else if (e.key === 'ArrowUp') {
        e.preventDefault()
        setActiveIndex((i) =>
          options.length === 0 ? 0 : (i - 1 + options.length) % options.length,
        )
      } else if (e.key === 'Enter' && options[activeIndex]) {
        e.preventDefault()
        options[activeIndex].onSelect()
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [open, options, activeIndex, onClose])

  if (!open) return null

  return (
    <div
      className="fixed inset-0 z-50 flex items-start justify-center pt-[12vh] px-4"
      role="dialog"
      aria-modal="true"
      aria-label="Tìm nhanh menu và tổ chức"
    >
      <div
        className="fixed inset-0 bg-slate-900/40 backdrop-blur-[1px]"
        onClick={onClose}
        aria-hidden="true"
      />
      <div className="relative z-10 w-full max-w-lg rounded-pop border border-line bg-surface shadow-pop overflow-hidden">
        <div className="flex items-center gap-2.5 border-b border-line px-3.5 py-2.5">
          <Search className="h-4 w-4 text-ink-subtle shrink-0" />
          <input
            ref={inputRef}
            type="text"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Tìm trang, chức năng hoặc tổ chức..."
            className="w-full bg-transparent text-sm text-ink placeholder:text-ink-subtle focus:outline-none"
          />
          <button
            type="button"
            onClick={onClose}
            className="rounded p-1 text-ink-subtle hover:bg-surface-muted hover:text-ink cursor-pointer"
            aria-label="Đóng"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        <div className="max-h-80 overflow-y-auto p-2 space-y-1">
          {options.length === 0 ? (
            <div className="py-8 text-center text-xs text-ink-subtle">
              Không tìm thấy kết quả phù hợp với &ldquo;{query}&rdquo;.
            </div>
          ) : (
            options.map((opt, idx) => {
              const Icon = opt.icon
              const selected = idx === activeIndex
              return (
                <button
                  key={opt.id}
                  type="button"
                  onMouseEnter={() => setActiveIndex(idx)}
                  onClick={opt.onSelect}
                  className={`w-full flex items-center gap-3 rounded-control px-3 py-2 text-left transition-colors duration-150 cursor-pointer ${
                    selected
                      ? 'bg-accent-soft text-accent'
                      : 'text-ink hover:bg-surface-muted'
                  }`}
                >
                  <Icon className="h-4 w-4 shrink-0" />
                  <div className="min-w-0 flex-1">
                    <div className="text-sm font-medium truncate">{opt.title}</div>
                    <div className="text-[11px] text-ink-subtle truncate">
                      {opt.group} · {opt.subtitle}
                    </div>
                  </div>
                  {opt.badge && (
                    <span className="text-[11px] font-mono text-ink-subtle shrink-0">
                      {opt.badge}
                    </span>
                  )}
                  {selected && <CornerDownLeft className="h-3.5 w-3.5 shrink-0" />}
                </button>
              )
            })
          )}
        </div>

        <div className="flex items-center justify-between border-t border-line bg-surface-muted px-3.5 py-2 text-[11px] text-ink-subtle">
          <span>↑↓ di chuyển · Enter mở · Esc đóng</span>
          <span className="font-mono tabular-nums">{options.length} mục</span>
        </div>
      </div>
    </div>
  )
}
