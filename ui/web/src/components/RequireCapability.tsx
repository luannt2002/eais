import type { ReactNode } from 'react'
import { ShieldOff } from 'lucide-react'
import { useNavigate } from 'react-router-dom'
import { useAccess } from '../hooks/useAccess'
import { StatusBadge } from './StatusBadge'
import { Button } from './ui/Button'

interface RequireCapabilityProps {
  anyOf: string[]
  children: ReactNode
}

export function RequireCapability({ anyOf, children }: RequireCapabilityProps) {
  const navigate = useNavigate()
  const { isLoading, isFullScope, can, explain } = useAccess()

  if (isLoading) {
    return (
      <div className="flex-1 grid place-items-center p-6 text-sm text-ink-subtle">
        Đang kiểm tra quyền truy cập...
      </div>
    )
  }

  const allowed = isFullScope || anyOf.some((cap) => can(cap))
  if (allowed) {
    return <>{children}</>
  }

  return (
    <div className="flex-1 grid place-items-center bg-canvas p-6">
      <div className="max-w-md w-full rounded-card border border-line bg-surface p-6 shadow-card space-y-4">
        <div className="flex items-center gap-2.5 text-danger">
          <ShieldOff className="h-5 w-5 shrink-0" />
          <h1 className="text-base font-semibold text-ink">Không đủ quyền truy cập khu vực này</h1>
        </div>
        <p className="text-xs text-ink-muted leading-relaxed">
          Tài khoản hiện tại chưa được cấp một trong các quyền chức năng bắt buộc để mở trang này.
        </p>
        <div className="flex flex-wrap gap-1.5">
          {anyOf.map((cap) => (
            <StatusBadge key={cap} tone="neutral">
              {cap}
            </StatusBadge>
          ))}
        </div>
        {explain?.granted_by && (
          <div className="rounded-control border border-line bg-surface-muted px-3 py-2 text-xs text-ink-muted font-mono">
            granted_by: {explain.granted_by}
          </div>
        )}
        <div>
          <Button variant="primary" onClick={() => navigate('/', { replace: true })}>
            Quay về Trang chủ
          </Button>
        </div>
      </div>
    </div>
  )
}
