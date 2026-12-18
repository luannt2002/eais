import { AlertCircle, CheckCircle2, Info, TriangleAlert } from 'lucide-react'
import type { ReactNode } from 'react'

type AlertTone = 'info' | 'success' | 'warning' | 'danger'

const TONE_CLS: Record<AlertTone, string> = {
  info: 'border-accent/30 bg-accent-soft text-accent',
  success: 'border-ok/30 bg-ok-soft text-ok',
  warning: 'border-warn/30 bg-warn-soft text-warn',
  danger: 'border-danger/30 bg-danger-soft text-danger',
}

function ToneIcon({ tone }: { tone: AlertTone }) {
  if (tone === 'success') return <CheckCircle2 className="h-4 w-4 shrink-0 mt-0.5" />
  if (tone === 'warning') return <TriangleAlert className="h-4 w-4 shrink-0 mt-0.5" />
  if (tone === 'danger') return <AlertCircle className="h-4 w-4 shrink-0 mt-0.5" />
  return <Info className="h-4 w-4 shrink-0 mt-0.5" />
}

export function InlineAlert({ tone = 'info', children }: { tone?: AlertTone; children: ReactNode }) {
  return (
    <div role="status" className={`flex items-start gap-2 rounded-control border px-3.5 py-2.5 text-xs leading-relaxed ${TONE_CLS[tone]}`}>
      <ToneIcon tone={tone} />
      <div className="min-w-0 flex-1">{children}</div>
    </div>
  )
}
