import type { ComponentType, ReactNode } from 'react'

interface SectionCardProps {
  title?: string
  description?: string
  icon?: ComponentType<{ className?: string }>
  actions?: ReactNode
  children: ReactNode
  className?: string
}

export function SectionCard({
  title,
  description,
  icon: Icon,
  actions,
  children,
  className = '',
}: SectionCardProps) {
  return (
    <section className={`rounded-card border border-line bg-surface p-5 sm:p-6 shadow-card space-y-5 ${className}`}>
      {(title || actions) && (
        <div className="flex flex-wrap items-start justify-between gap-4">
          <div className="flex items-start gap-2.5 min-w-0">
            {Icon && <Icon className="h-4 w-4 text-accent shrink-0 mt-1" />}
            <div className="min-w-0">
              {title && <h2 className="text-[15px] font-semibold tracking-tight text-ink">{title}</h2>}
              {description && <p className="text-xs text-ink-muted mt-1 leading-relaxed">{description}</p>}
            </div>
          </div>
          {actions && <div className="flex flex-wrap items-center gap-2 shrink-0">{actions}</div>}
        </div>
      )}
      {children}
    </section>
  )
}
