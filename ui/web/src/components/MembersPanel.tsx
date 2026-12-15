import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Trash2, UserPlus, Users } from 'lucide-react'
import { useState } from 'react'
import { ApiError, deleteTenantMember, getTenantMembers, putTenantMember } from '../api/client'
import { useIsAdmin } from '../hooks/useIsAdmin'
import { useSessionStore } from '../store/session'
import { StatusBadge } from './StatusBadge'

export function MembersPanel({ currentPrincipalId }: { currentPrincipalId?: string }) {
  const { baseUrl, token, tenantHint } = useSessionStore()
  const qc = useQueryClient()
  const isAdmin = useIsAdmin()
  const [ssoSub, setSsoSub] = useState('')
  const [rolesInput, setRolesInput] = useState('')
  const [entityScope, setEntityScope] = useState('')
  const [status, setStatus] = useState<'active' | 'suspended'>('active')
  const [notice, setNotice] = useState('')

  const membersQuery = useQuery({
    queryKey: ['tenant-members', baseUrl, token, tenantHint],
    queryFn: () => getTenantMembers({ baseUrl, token, tenantHint }),
    enabled: token.trim().length > 0 && isAdmin,
  })

  const saveMember = useMutation({
    mutationFn: () => {
      const roles = rolesInput
        .split(',')
        .map((r) => r.trim())
        .filter(Boolean)
      return putTenantMember(
        { baseUrl, token, tenantHint },
        { sso_sub: ssoSub.trim(), roles, entity_scope: entityScope.trim(), status },
      )
    },
    onSuccess: (m) => {
      setSsoSub('')
      setRolesInput('')
      setEntityScope('')
      setNotice(`Đã lưu phân quyền cho thành viên ${m.sso_sub} (${m.roles.join(', ')}).`)
      void qc.invalidateQueries({ queryKey: ['tenant-members'] })
      void qc.invalidateQueries({ queryKey: ['audit-chain'] })
    },
  })

  const removeMember = useMutation({
    mutationFn: (sub: string) => deleteTenantMember({ baseUrl, token, tenantHint }, sub),
    onSuccess: (res) => {
      setNotice(`Đã gỡ thành viên ${res.sso_sub} khỏi tổ chức.`)
      void qc.invalidateQueries({ queryKey: ['tenant-members'] })
      void qc.invalidateQueries({ queryKey: ['audit-chain'] })
    },
  })

  if (!isAdmin) {
    return (
      <div className="rounded-lg border border-slate-200 bg-slate-50 p-4 text-sm text-slate-600">
        Khu vực này chỉ dành cho quản trị viên (vai trò admin).
      </div>
    )
  }

  return (
    <div className="rounded-lg border border-slate-200 bg-white p-5 space-y-4">
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <Users className="h-4 w-4 text-slate-600" />
          <h2 className="text-sm font-semibold text-slate-900">
            Quản lý Thành viên &amp; Phạm vi dữ liệu (Organization → Members)
          </h2>
        </div>
        <StatusBadge tone="info">{membersQuery.data?.members.length ?? 0} thành viên</StatusBadge>
      </div>

      {notice && (
        <div className="rounded-md border border-emerald-200 bg-emerald-50 p-2.5 text-xs text-emerald-800">
          {notice}
        </div>
      )}
      {saveMember.isError && (
        <div className="rounded-md border border-rose-200 bg-rose-50 p-2.5 text-xs text-rose-700">
          {saveMember.error instanceof ApiError ? saveMember.error.message : 'Lưu thành viên thất bại.'}
        </div>
      )}
      {removeMember.isError && (
        <div className="rounded-md border border-rose-200 bg-rose-50 p-2.5 text-xs text-rose-700">
          {removeMember.error instanceof ApiError ? removeMember.error.message : 'Xóa thành viên thất bại.'}
        </div>
      )}

      <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-2">
        <input
          type="text"
          value={ssoSub}
          onChange={(e) => setSsoSub(e.target.value)}
          placeholder="Mã SSO (vd: u-sales-01)"
          className="rounded-md border border-slate-200 bg-slate-50 px-3 py-1.5 text-xs font-mono focus:border-slate-900 focus:bg-white focus:outline-none"
        />
        <input
          type="text"
          value={rolesInput}
          onChange={(e) => setRolesInput(e.target.value)}
          placeholder="Vai trò (vd: admin hoặc staff)"
          className="rounded-md border border-slate-200 bg-slate-50 px-3 py-1.5 text-xs font-mono focus:border-slate-900 focus:bg-white focus:outline-none"
        />
        <input
          type="text"
          value={entityScope}
          onChange={(e) => setEntityScope(e.target.value)}
          placeholder="Phạm vi (vd: * hoặc HN-01)"
          className="rounded-md border border-slate-200 bg-slate-50 px-3 py-1.5 text-xs font-mono focus:border-slate-900 focus:bg-white focus:outline-none"
        />
        <div className="flex gap-2">
          <select
            value={status}
            onChange={(e) => setStatus(e.target.value as 'active' | 'suspended')}
            className="rounded-md border border-slate-200 bg-slate-50 px-2 py-1.5 text-xs focus:border-slate-900 focus:bg-white focus:outline-none"
          >
            <option value="active">Hoạt động</option>
            <option value="suspended">Tạm khóa</option>
          </select>
          <button
            type="button"
            disabled={!ssoSub.trim() || !rolesInput.trim() || saveMember.isPending}
            onClick={() => {
              setNotice('')
              saveMember.mutate()
            }}
            className="flex-1 inline-flex items-center justify-center gap-1 rounded-md bg-slate-900 px-3 py-1.5 text-xs font-medium text-white hover:bg-slate-800 disabled:opacity-50 cursor-pointer"
          >
            <UserPlus className="h-3.5 w-3.5" />
            Lưu
          </button>
        </div>
      </div>

      {membersQuery.isLoading ? (
        <div className="text-xs text-slate-500">Đang tải danh sách thành viên...</div>
      ) : membersQuery.data?.members.length ? (
        <div className="divide-y divide-slate-100 rounded-md border border-slate-200">
          {membersQuery.data.members.map((m) => {
            const isSelf = m.sso_sub === currentPrincipalId
            return (
              <div key={m.sso_sub} className="px-3 py-2.5 flex flex-wrap items-center justify-between gap-2 text-xs">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="font-mono font-semibold text-slate-900">{m.sso_sub}</span>
                  <StatusBadge tone={m.status === 'active' ? 'success' : 'danger'}>
                    {m.status === 'active' ? 'Hoạt động' : 'Tạm khóa'}
                  </StatusBadge>
                  <span className="font-mono text-slate-600">roles: [{m.roles.join(', ')}]</span>
                  <span className="font-mono text-slate-500">scope: {m.entity_scope || '(mặc định)'}</span>
                </div>
                {!isSelf ? (
                  <button
                    type="button"
                    onClick={() => removeMember.mutate(m.sso_sub)}
                    disabled={removeMember.isPending}
                    className="inline-flex items-center gap-1 rounded border border-rose-200 px-2 py-0.5 text-[11px] text-rose-700 hover:bg-rose-50 cursor-pointer"
                  >
                    <Trash2 className="h-3 w-3" />
                    Xóa
                  </button>
                ) : (
                  <span className="text-[11px] text-slate-400">Tài khoản hiện tại</span>
                )}
              </div>
            )
          })}
        </div>
      ) : (
        <div className="text-xs text-slate-500">Chưa có thành viên nào trong tổ chức.</div>
      )}
    </div>
  )
}
