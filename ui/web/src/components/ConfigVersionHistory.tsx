import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { History, RotateCcw } from 'lucide-react'
import { ApiError, getConfigVersions, postRollbackConfigVersion } from '../api/client'
import { useSessionStore } from '../store/session'
import { StatusBadge } from './StatusBadge'

interface Props {
  currentVersion?: number
  onRolledBack: (newVersion: number) => void
}

export function ConfigVersionHistory({ currentVersion, onRolledBack }: Props) {
  const { baseUrl, token, tenantHint } = useSessionStore()
  const qc = useQueryClient()

  const versions = useQuery({
    queryKey: ['config-versions', baseUrl, token, tenantHint],
    queryFn: () => getConfigVersions({ baseUrl, token, tenantHint }),
    enabled: token.trim().length > 0,
  })

  const rollback = useMutation({
    mutationFn: (ver: number) => postRollbackConfigVersion({ baseUrl, token, tenantHint }, ver),
    onSuccess: (res) => {
      void qc.invalidateQueries({ queryKey: ['tenant-config'] })
      void qc.invalidateQueries({ queryKey: ['config-versions'] })
      void qc.invalidateQueries({ queryKey: ['audit-chain'] })
      onRolledBack(res.version)
    },
  })

  return (
    <div className="rounded-lg border border-slate-200 bg-white p-4 space-y-3">
      <div className="flex items-center justify-between">
        <div className="flex items-center gap-2">
          <History className="h-4 w-4 text-slate-600" />
          <h3 className="text-xs font-semibold text-slate-900">Lịch sử phiên bản &amp; Rollback nhanh</h3>
        </div>
        <span className="text-[11px] text-slate-400">Lưu vĩnh viễn trong PostgreSQL</span>
      </div>

      {rollback.isError && (
        <div className="rounded-md border border-rose-200 bg-rose-50 p-2 text-xs text-rose-700">
          {rollback.error instanceof ApiError ? rollback.error.message : 'Rollback thất bại.'}
        </div>
      )}

      {versions.isLoading ? (
        <div className="text-xs text-slate-500">Đang tải lịch sử phiên bản...</div>
      ) : !versions.data?.versions.length ? (
        <div className="text-xs text-slate-500">Chưa có lịch sử phiên bản.</div>
      ) : (
        <div className="divide-y divide-slate-100 rounded-md border border-slate-200 max-h-48 overflow-y-auto">
          {versions.data.versions.map((v) => {
            const isLive = v.version === currentVersion
            return (
              <div key={v.version} className="px-3 py-2 flex items-center justify-between gap-2 text-xs">
                <div className="flex items-center gap-2 min-w-0">
                  <StatusBadge tone={isLive ? 'success' : 'neutral'}>v{v.version}</StatusBadge>
                  <span className="font-mono text-[11px] text-slate-600 truncate">{v.source}</span>
                  <span className="text-[11px] text-slate-400 shrink-0">
                    {new Date(v.created_at).toLocaleString('vi-VN')}
                  </span>
                </div>
                {isLive ? (
                  <span className="text-[11px] font-medium text-emerald-700">Đang chạy</span>
                ) : (
                  <button
                    type="button"
                    disabled={rollback.isPending}
                    onClick={() => rollback.mutate(v.version)}
                    className="inline-flex items-center gap-1 rounded border border-slate-200 px-2 py-0.5 text-[11px] text-slate-700 hover:bg-slate-50 disabled:opacity-50 cursor-pointer shrink-0"
                  >
                    <RotateCcw className="h-3 w-3" />
                    Khôi phục
                  </button>
                )}
              </div>
            )
          })}
        </div>
      )}
    </div>
  )
}
