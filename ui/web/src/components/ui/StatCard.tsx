import type { ComponentType } from 'react'

type StatTone = 'neutral' | 'success' | 'warning' | 'danger' | 'info'

const TOP_BAR: Record<StatTone, string> = {
  neutral: 'border-t-line-strong',
  success: 'border-t-ok',
  warning: 'border-t-warn',
  danger: 'border-t-danger',
  info: 'border-t-accent',
}

const ICON_CHIP: Record<StatTone, string> = {
  neutral: 'bg-surface-muted text-ink-muted',
  success: 'bg-ok-soft text-ok',
  warning: 'bg-warn-soft text-warn',
  danger: 'bg-danger-soft text-danger',
  info: 'bg-accent-soft text-accent',
}

interface StatCardProps {
  label: string
  value: string | number
  sublabel?: string
  tone?: StatTone
  icon?: ComponentType<{ className?: string }>
}

export function StatCard({
  label,
  value,
  sublabel,
  tone = 'neutral',
  icon: Icon,
}: StatCardProps) {
  return (
    <div
      className={`rounded-card border border-line border-t-2 ${TOP_BAR[tone]} bg-surface p-4 shadow-card`}
    >
      <div className="flex items-start justify-between gap-2">
        <span className="text-xs font-medium text-ink-muted">{label}</span>
        {Icon && (
          <span
            className={`h-7 w-7 rounded-control inline-flex items-center justify-center shrink-0 ${ICON_CHIP[tone]}`}
          >
            <Icon className="h-3.5 w-3.5" />
          </span>
        )}
      </div>
      <div className="mt-2 text-2xl font-semibold tracking-tight text-ink tabular-nums">
        {value}
      </div>
      {sublabel && (
        <div className="mt-1 text-[11px] text-ink-subtle tabular-nums">{sublabel}</div>
      )}
    </div>
  )
}
