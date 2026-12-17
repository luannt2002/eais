import type { ComponentType, ReactNode } from 'react'

interface EmptyStateProps {
  icon?: ComponentType<{ className?: string }>
  title: string
  description?: string
  action?: ReactNode
}

export function EmptyState({ icon: Icon, title, description, action }: EmptyStateProps) {
  return (
    <div className="rounded-control border border-dashed border-line-strong bg-surface-muted/40 px-4 py-8 text-center space-y-2">
      {Icon && (
        <div className="mx-auto h-9 w-9 rounded-full bg-surface border border-line flex items-center justify-center text-ink-subtle">
          <Icon className="h-4 w-4" />
        </div>
      )}
      <div className="text-sm font-medium text-ink">{title}</div>
      {description && <p className="text-xs text-ink-subtle max-w-md mx-auto">{description}</p>}
      {action && <div className="pt-2 flex justify-center">{action}</div>}
    </div>
  )
}
