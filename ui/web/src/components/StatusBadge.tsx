import type { ReactNode } from 'react'

type Tone = 'neutral' | 'success' | 'warning' | 'danger' | 'info'

const TONE_CLASS: Record<Tone, string> = {
  neutral: 'bg-surface-muted text-ink-muted border-line',
  success: 'bg-ok-soft text-ok border-ok/25',
  warning: 'bg-warn-soft text-warn border-warn/25',
  danger: 'bg-danger-soft text-danger border-danger/25',
  info: 'bg-accent-soft text-accent border-accent/25',
}

export function StatusBadge({
  tone = 'neutral',
  mono = false,
  children,
}: {
  tone?: Tone
  mono?: boolean
  children: ReactNode
}) {
  return (
    <span
      className={`inline-flex items-center gap-1 rounded-md border px-2 py-0.5 text-xs font-medium ${TONE_CLASS[tone]} ${mono ? 'font-mono tabular-nums' : ''}`}
    >
      {children}
    </span>
  )
}

export function toneForOutcome(outcome?: string): Tone {
  if (!outcome) return 'neutral'
  const up = outcome.toUpperCase()
  if (up === 'ANSWERED' || up === 'GREEN' || up === 'COMPLETED' || up === 'OK') return 'success'
  if (up.includes('CLARIF') || up === 'YELLOW' || up === 'RUNNING' || up === 'QUEUED') return 'warning'
  if (
    up.includes('FAIL') ||
    up.includes('DENY') ||
    up.includes('CONFLICT') ||
    up === 'RED' ||
    up === 'INSUFFICIENT_EVIDENCE'
  ) {
    return 'danger'
  }
  return 'info'
}
