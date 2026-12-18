import type { ReactNode } from 'react'
import { useCan } from '../hooks/useAccess'

interface CanProps {
  capability: string
  fallback?: ReactNode
  children: ReactNode
}

export function Can({ capability, fallback = null, children }: CanProps) {
  const allowed = useCan(capability)
  return <>{allowed ? children : fallback}</>
}
