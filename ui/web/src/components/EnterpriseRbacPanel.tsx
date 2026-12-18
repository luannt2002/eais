import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { GitFork, Loader2, RefreshCw, Share2, ShieldAlert, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { ApiError, getTenantMembers } from '../api/client'
import {
  deleteOrgUnit,
  deleteResourceShare,
  explainRecordAccess,
  getOrgUnits,
  getResourceShares,
  upsertOrgUnit,
  upsertResourceShare,
} from '../api/rbac'
import type { OrgUnitRow, ResourceShareRow } from '../api/types'
import { useCan } from '../hooks/useAccess'
import { useSessionStore } from '../store/session'
import { Can } from './Can'
import { StatusBadge } from './StatusBadge'
import { Button } from './ui/Button'
import { ConfirmDialog } from './ui/ConfirmDialog'
import { InlineAlert } from './ui/InlineAlert'
import { SectionCard } from './ui/SectionCard'

const INPUT_CLS =
  'rounded-control border border-line bg-surface-muted px-3 py-1.5 text-xs text-ink focus:border-ink focus:bg-surface focus:outline-none'

function errorText(err: unknown, fallback: string): string {
  return err instanceof ApiError || err instanceof Error ? err.message : fallback
}

export function EnterpriseRbacPanel() {
  const { baseUrl, token, tenantHint } = useSessionStore()
  const cfg = { baseUrl, token, tenantHint }
  const qc = useQueryClient()
  const canManage = useCan('rbac.manage')
  const canListMembers = useCan('members.manage')

  const [unitId, setUnitId] = useState('')
  const [unitName, setUnitName] = useState('')
  const [unitPath, setUnitPath] = useState('')
  const [subAccess, setSubAccess] = useState<OrgUnitRow['subordinate_access'] | ''>('')

  const [resType, setResType] = useState<ResourceShareRow['resource_type'] | ''>('')
  const [resId, setResId] = useState('')
  const [grantee, setGrantee] = useState('')
  const [shareLevel, setShareLevel] = useState<ResourceShareRow['access_level'] | ''>('')
  const [shareReason, setShareReason] = useState('')

  const [expResId, setExpResId] = useState('')
  const [expOwner, setExpOwner] = useState('')
  const [expActorPath, setExpActorPath] = useState('')
  const [expOwnerPath, setExpOwnerPath] = useState('')
  const [pendingDeleteUnit, setPendingDeleteUnit] = useState<OrgUnitRow | null>(null)
  const [pendingDeleteShare, setPendingDeleteShare] = useState<ResourceShareRow | null>(null)

  const orgQuery = useQuery({
    queryKey: ['rbac-org-units', baseUrl, token, tenantHint],
    queryFn: () => getOrgUnits(cfg),
    enabled: token.trim().length > 0,
  })

  const sharesQuery = useQuery({
    queryKey: ['rbac-shares', baseUrl, token, tenantHint],
    queryFn: () => getResourceShares(cfg),
    enabled: token.trim().length > 0,
  })

  const membersQuery = useQuery({
    queryKey: ['tenant-members', baseUrl, token, tenantHint],
    queryFn: () => getTenantMembers(cfg),
    enabled: token.trim().length > 0 && canListMembers,
  })

  const saveUnit = useMutation({
    mutationFn: () => {
      if (!subAccess) throw new Error('Vui lòng chọn mức quyền cấp dưới.')
      return upsertOrgUnit(cfg, {
        unit_id: unitId.trim(),
        name: unitName.trim(),
        materialized_path: unitPath.trim(),
        subordinate_access: subAccess,
      })
    },
    onSuccess: () => {
      setUnitId('')
      setUnitName('')
      setUnitPath('')
      setSubAccess('')
      void qc.invalidateQueries({ queryKey: ['rbac-org-units'] })
    },
  })

  const removeUnit = useMutation({
    mutationFn: (id: string) => deleteOrgUnit(cfg, id),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ['rbac-org-units'] }),
  })

  const saveShare = useMutation({
    mutationFn: () => {
      if (!resType || !shareLevel) throw new Error('Vui lòng chọn loại tài nguyên và mức quyền.')
      return upsertResourceShare(cfg, {
        resource_type: resType,
        resource_id: resId.trim(),
        grantee_sub: grantee.trim(),
        access_level: shareLevel,
        reason: shareReason.trim(),
      })
    },
    onSuccess: () => {
      setResId('')
      setGrantee('')
      setShareReason('')
      setResType('')
      setShareLevel('')
      void qc.invalidateQueries({ queryKey: ['rbac-shares'] })
    },
  })

  const removeShare = useMutation({
    mutationFn: (id: string) => deleteResourceShare(cfg, id),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ['rbac-shares'] }),
  })

  const explainMut = useMutation({
    mutationFn: () =>
      explainRecordAccess(cfg, {
        resource_type: 'document',
        resource_id: expResId.trim(),
        required_level: 'READ',
        owner_id: expOwner.trim(),
        actor_org_path: expActorPath.trim(),
        owner_org_path: expOwnerPath.trim(),
        subordinate_access: 'READ',
      }),
  })

  const units = orgQuery.data?.units ?? []
  const shares = sharesQuery.data?.shares ?? []
  const members = membersQuery.data?.members ?? []

  return (
    <div className="space-y-6">
      <SectionCard
        icon={GitFork}
        title="Cây phân cấp tổ chức (Materialized Path)"
        description="Cấp trên xem được dữ liệu cấp dưới theo tiền tố đường dẫn (vd: /ceo/sales/ xem được /ceo/sales/team-a/)."
      >
        {saveUnit.isError && (
          <InlineAlert tone="danger">
            {errorText(saveUnit.error, 'Không thể lưu đơn vị tổ chức.')}
          </InlineAlert>
        )}
        <Can capability="rbac.manage">
          <div className="grid grid-cols-1 sm:grid-cols-5 gap-2">
            <input value={unitId} onChange={(e) => setUnitId(e.target.value)} placeholder="Mã đơn vị (vd: sales-hn)" className={INPUT_CLS} />
            <input value={unitName} onChange={(e) => setUnitName(e.target.value)} placeholder="Tên đơn vị" className={INPUT_CLS} />
            <input value={unitPath} onChange={(e) => setUnitPath(e.target.value)} placeholder="/ceo/sales/hn/" className={`${INPUT_CLS} font-mono`} />
            <select value={subAccess} onChange={(e) => setSubAccess(e.target.value as OrgUnitRow['subordinate_access'] | '')} className={INPUT_CLS}>
              <option value="">Mức quyền cấp dưới...</option>
              <option value="NONE">NONE</option>
              <option value="READ">READ</option>
              <option value="EDIT">EDIT</option>
              <option value="FULL">FULL</option>
            </select>
            <Button variant="primary" size="sm" disabled={!unitId.trim() || !unitName.trim() || !unitPath.trim() || !subAccess || saveUnit.isPending} onClick={() => saveUnit.mutate()}>
              Lưu đơn vị
            </Button>
          </div>
        </Can>

        {orgQuery.isLoading ? (
          <div className="py-4 flex items-center gap-2 text-xs text-ink-subtle">
            <Loader2 className="h-3.5 w-3.5 animate-spin" /> Đang tải cây đơn vị...
          </div>
        ) : orgQuery.isError ? (
          <div className="rounded-control border border-danger/30 bg-danger-soft px-3 py-2 text-xs text-danger flex items-center justify-between">
            <span>{errorText(orgQuery.error, 'Không tải được cây đơn vị.')}</span>
            <Button size="sm" variant="secondary" icon={<RefreshCw className="h-3 w-3" />} onClick={() => void orgQuery.refetch()}>
              Thử lại
            </Button>
          </div>
        ) : units.length === 0 ? (
          <p className="text-xs text-ink-subtle">Chưa có đơn vị tổ chức nào được khai báo.</p>
        ) : (
          <div className="space-y-2 text-xs max-h-72 overflow-y-auto pr-1">
            {units.map((u) => (
              <div key={u.unit_id} className="flex items-center justify-between rounded-control border border-line bg-surface px-3 py-2">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="font-semibold text-ink">{u.name}</span>
                  <span className="font-mono text-ink-subtle">{u.materialized_path}</span>
                  <StatusBadge tone="neutral">{u.subordinate_access}</StatusBadge>
                </div>
                {canManage && (
                  <button type="button" onClick={() => setPendingDeleteUnit(u)} className="text-danger hover:opacity-80 p-1" title="Xóa đơn vị">
                    <Trash2 className="h-3.5 w-3.5" />
                  </button>
                )}
              </div>
            ))}
          </div>
        )}
      </SectionCard>

      <SectionCard
        icon={Share2}
        title="Chia sẻ tay từng tài nguyên (Manual Record Share)"
        description="Cấp quyền bổ sung (READ / EDIT / FULL) cho một nhân viên cụ thể trên tài liệu, workspace hoặc báo cáo."
      >
        {saveShare.isError && (
          <InlineAlert tone="danger">
            {errorText(saveShare.error, 'Không thể chia sẻ tài nguyên.')}
          </InlineAlert>
        )}
        <Can capability="rbac.manage">
          <div className="grid grid-cols-1 sm:grid-cols-6 gap-2">
            <select value={resType} onChange={(e) => setResType(e.target.value as ResourceShareRow['resource_type'] | '')} className={INPUT_CLS}>
              <option value="">Loại tài nguyên...</option>
              <option value="document">document</option>
              <option value="workspace">workspace</option>
              <option value="report">report</option>
            </select>
            <input value={resId} onChange={(e) => setResId(e.target.value)} placeholder="Mã tài nguyên" className={`${INPUT_CLS} font-mono`} />
            {members.length > 0 ? (
              <select value={grantee} onChange={(e) => setGrantee(e.target.value)} className={`${INPUT_CLS} font-mono`}>
                <option value="">Chọn người nhận...</option>
                {members.map((m) => (
                  <option key={m.sso_sub} value={m.sso_sub}>
                    {m.sso_sub} ({m.roles.join(', ')})
                  </option>
                ))}
              </select>
            ) : (
              <input value={grantee} onChange={(e) => setGrantee(e.target.value)} placeholder="SSO sub người nhận" className={`${INPUT_CLS} font-mono`} />
            )}
            <select value={shareLevel} onChange={(e) => setShareLevel(e.target.value as ResourceShareRow['access_level'] | '')} className={INPUT_CLS}>
              <option value="">Mức quyền...</option>
              <option value="READ">READ</option>
              <option value="EDIT">EDIT</option>
              <option value="FULL">FULL</option>
            </select>
            <input value={shareReason} onChange={(e) => setShareReason(e.target.value)} placeholder="Lý do chia sẻ" className={INPUT_CLS} />
            <Button variant="primary" size="sm" disabled={!resType || !shareLevel || !resId.trim() || !grantee.trim() || saveShare.isPending} onClick={() => saveShare.mutate()}>
              Chia sẻ
            </Button>
          </div>
        </Can>

        {sharesQuery.isLoading ? (
          <div className="py-4 flex items-center gap-2 text-xs text-ink-subtle">
            <Loader2 className="h-3.5 w-3.5 animate-spin" /> Đang tải danh sách chia sẻ...
          </div>
        ) : sharesQuery.isError ? (
          <div className="rounded-control border border-danger/30 bg-danger-soft px-3 py-2 text-xs text-danger flex items-center justify-between">
            <span>{errorText(sharesQuery.error, 'Không tải được danh sách chia sẻ.')}</span>
            <Button size="sm" variant="secondary" icon={<RefreshCw className="h-3 w-3" />} onClick={() => void sharesQuery.refetch()}>
              Thử lại
            </Button>
          </div>
        ) : shares.length === 0 ? (
          <p className="text-xs text-ink-subtle">Chưa có bản ghi chia sẻ tay nào.</p>
        ) : (
          <div className="space-y-2 text-xs max-h-72 overflow-y-auto pr-1">
            {shares.map((sh) => (
              <div key={sh.share_id} className="flex items-center justify-between rounded-control border border-line bg-surface px-3 py-2">
                <div className="flex flex-wrap items-center gap-2">
                  <StatusBadge tone="info">{sh.resource_type}</StatusBadge>
                  <span className="font-mono font-semibold text-ink">{sh.resource_id}</span>
                  <span className="text-ink-subtle">→</span>
                  <span className="font-mono text-ink-muted">{sh.grantee_sub}</span>
                  <StatusBadge tone="success">{sh.access_level}</StatusBadge>
                </div>
                {canManage && (
                  <button type="button" onClick={() => setPendingDeleteShare(sh)} className="text-danger hover:opacity-80 p-1" title="Thu hồi chia sẻ">
                    <Trash2 className="h-3.5 w-3.5" />
                  </button>
                )}
              </div>
            ))}
          </div>
        )}
      </SectionCard>

      <SectionCard
        icon={ShieldAlert}
        title="Kiểm tra & Giải thích quyền bản ghi (Access Explain)"
        description="Chọn tài liệu, chủ sở hữu và đơn vị để xem lý do hệ thống cho phép hoặc từ chối."
      >
        <div className="grid grid-cols-1 sm:grid-cols-5 gap-2">
          <input value={expResId} onChange={(e) => setExpResId(e.target.value)} placeholder="Mã tài liệu" className={`${INPUT_CLS} font-mono`} />
          {members.length > 0 ? (
            <select value={expOwner} onChange={(e) => setExpOwner(e.target.value)} className={`${INPUT_CLS} font-mono`}>
              <option value="">Chọn chủ sở hữu...</option>
              {members.map((m) => (
                <option key={m.sso_sub} value={m.sso_sub}>{m.sso_sub}</option>
              ))}
            </select>
          ) : (
            <input value={expOwner} onChange={(e) => setExpOwner(e.target.value)} placeholder="Chủ sở hữu (sub)" className={`${INPUT_CLS} font-mono`} />
          )}
          <select value={expActorPath} onChange={(e) => setExpActorPath(e.target.value)} className={`${INPUT_CLS} font-mono`}>
            <option value="">Đơn vị người gọi...</option>
            {units.map((u) => (
              <option key={u.unit_id} value={u.materialized_path}>{u.name} ({u.materialized_path})</option>
            ))}
          </select>
          <select value={expOwnerPath} onChange={(e) => setExpOwnerPath(e.target.value)} className={`${INPUT_CLS} font-mono`}>
            <option value="">Đơn vị chủ sở hữu...</option>
            {units.map((u) => (
              <option key={u.unit_id} value={u.materialized_path}>{u.name} ({u.materialized_path})</option>
            ))}
          </select>
          <Button variant="primary" size="sm" disabled={!expResId.trim() || explainMut.isPending} onClick={() => explainMut.mutate()}>
            Kiểm tra quyền
          </Button>
        </div>
        {explainMut.isError && (
          <InlineAlert tone="danger">
            {errorText(explainMut.error, 'Không thể kiểm tra quyền bản ghi.')}
          </InlineAlert>
        )}
        {explainMut.data && (
          <div className="rounded-control border border-line bg-surface-muted px-3 py-2 text-xs flex flex-wrap items-center gap-3">
            <StatusBadge tone={explainMut.data.allowed ? 'success' : 'danger'}>
              {explainMut.data.allowed ? 'ĐƯỢC PHÉP' : 'TỪ CHỐI'} ({explainMut.data.level})
            </StatusBadge>
            <span className="font-mono font-semibold text-ink">granted_by: {explainMut.data.granted_by}</span>
            <span className="text-ink-muted">{explainMut.data.reason}</span>
          </div>
        )}
      </SectionCard>

      <ConfirmDialog
        open={Boolean(pendingDeleteUnit)}
        title={`Xóa đơn vị "${pendingDeleteUnit?.name ?? ''}"?`}
        description="Xóa đơn vị khỏi cây phân cấp có thể ảnh hưởng tới phạm vi xem dữ liệu cấp dưới."
        confirmLabel="Xóa đơn vị"
        loading={removeUnit.isPending}
        onCancel={() => setPendingDeleteUnit(null)}
        onConfirm={() => {
          if (pendingDeleteUnit) {
            removeUnit.mutate(pendingDeleteUnit.unit_id, { onSettled: () => setPendingDeleteUnit(null) })
          }
        }}
      />

      <ConfirmDialog
        open={Boolean(pendingDeleteShare)}
        title="Thu hồi chia sẻ tài nguyên?"
        description={`Người nhận "${pendingDeleteShare?.grantee_sub ?? ''}" sẽ mất quyền truy cập bổ sung trên "${pendingDeleteShare?.resource_id ?? ''}" ngay lập tức.`}
        confirmLabel="Thu hồi chia sẻ"
        loading={removeShare.isPending}
        onCancel={() => setPendingDeleteShare(null)}
        onConfirm={() => {
          if (pendingDeleteShare) {
            removeShare.mutate(pendingDeleteShare.share_id, { onSettled: () => setPendingDeleteShare(null) })
          }
        }}
      />
    </div>
  )
}
