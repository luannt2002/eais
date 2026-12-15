import type { ReactNode } from 'react'

type Tone = 'neutral' | 'success' | 'warning' | 'danger' | 'info'

const TONE_CLASS: Record<Tone, string> = {
  neutral: 'bg-slate-100 text-slate-700 border-slate-200',
  success: 'bg-emerald-50 text-emerald-800 border-emerald-200',
  warning: 'bg-amber-50 text-amber-800 border-amber-200',
  danger: 'bg-rose-50 text-rose-800 border-rose-200',
  info: 'bg-sky-50 text-sky-800 border-sky-200',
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
