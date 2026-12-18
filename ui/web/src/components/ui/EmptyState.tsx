import type { LucideIcon } from 'lucide-react'
import type { ReactNode } from 'react'

export function EmptyState({
  icon: Icon,
  title,
  description,
  action,
}: {
  icon: LucideIcon
  title: string
  description: string
  action?: ReactNode
}) {
  return (
    <div className="rounded-card border border-dashed border-line-strong bg-surface-muted/40 px-6 py-8 text-center space-y-2">
      <div className="mx-auto flex h-10 w-10 items-center justify-center rounded-control bg-surface border border-line text-ink-subtle">
        <Icon className="h-5 w-5" />
      </div>
      <p className="text-sm font-semibold text-ink">{title}</p>
      <p className="text-xs text-ink-muted max-w-md mx-auto leading-relaxed">{description}</p>
      {action && <div className="pt-2 flex justify-center">{action}</div>}
    </div>
  )
}
