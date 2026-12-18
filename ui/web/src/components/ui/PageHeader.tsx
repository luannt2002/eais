import type { ComponentType, ReactNode } from 'react'

interface PageHeaderProps {
  title: string
  subtitle?: string
  icon?: ComponentType<{ className?: string }>
  breadcrumb?: ReactNode
  actions?: ReactNode
}

export function PageHeader({
  title,
  subtitle,
  icon: Icon,
  breadcrumb,
  actions,
}: PageHeaderProps) {
  return (
    <div className="border-b border-line bg-surface px-4 sm:px-6 py-4 space-y-2">
      {breadcrumb && <div className="text-xs text-ink-subtle">{breadcrumb}</div>}
      <div className="flex flex-col xl:flex-row xl:items-center xl:justify-between gap-3">
        <div className="flex items-start sm:items-center gap-3 min-w-0">
          {Icon && (
            <div className="h-9 w-9 rounded-control bg-brand-gradient text-white shadow-brand flex items-center justify-center shrink-0">
              <Icon className="h-4 w-4" />
            </div>
          )}
          <div className="min-w-0">
            <h1 className="text-lg font-semibold tracking-tight text-ink flex items-center gap-1.5 flex-wrap">
              <span>{title}</span>
              <span className="brand-dot shrink-0" aria-hidden="true" />
            </h1>
            {subtitle && (
              <p className="text-xs text-ink-subtle mt-0.5 leading-relaxed">{subtitle}</p>
            )}
          </div>
        </div>
        {actions && <div className="flex flex-wrap items-center gap-2 max-w-full min-w-0">{actions}</div>}
      </div>
    </div>
  )
}
