import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Loader2, LogOut, Trash2, UserPlus, Users } from 'lucide-react'
import { useMemo, useState } from 'react'
import {
  ApiError,
  deleteTenantMember,
  getTenantMembers,
  postRevokeSubjectSessions,
  putTenantMember,
} from '../api/client'
import { getOrgUnits } from '../api/rbac'
import { useCan } from '../hooks/useAccess'
import { useSessionStore } from '../store/session'
import { StatusBadge } from './StatusBadge'
import { Button } from './ui/Button'
import { EmptyState } from './ui/EmptyState'
import { InlineAlert } from './ui/InlineAlert'
import { Modal } from './ui/Modal'
import { ListSearchBar, PaginationBar, useClientPagination } from './ui/PaginationBar'
import { SectionCard } from './ui/SectionCard'

export function MembersPanel({ currentPrincipalId }: { currentPrincipalId?: string }) {
  const { baseUrl, token, tenantHint } = useSessionStore()
  const qc = useQueryClient()
  const canManage = useCan('members.manage')
  const [addOpen, setAddOpen] = useState(false)
  const [ssoSub, setSsoSub] = useState('')
  const [selectedRoles, setSelectedRoles] = useState<string[]>([])
  const [scopeMode, setScopeMode] = useState<'all' | 'custom'>('all')
  const [entityScope, setEntityScope] = useState('')
  const [orgUnitPath, setOrgUnitPath] = useState('')
  const [status, setStatus] = useState<'active' | 'suspended'>('active')
  const [notice, setNotice] = useState('')
  const [revokeTarget, setRevokeTarget] = useState<string | null>(null)
  const [removeTarget, setRemoveTarget] = useState<string | null>(null)
  const [search, setSearch] = useState('')

  const membersQuery = useQuery({
    queryKey: ['tenant-members', baseUrl, token, tenantHint],
    queryFn: () => getTenantMembers({ baseUrl, token, tenantHint }),
    enabled: token.trim().length > 0 && canManage,
  })

  const orgUnitsQuery = useQuery({
    queryKey: ['rbac-org-units', baseUrl, token, tenantHint],
    queryFn: () => getOrgUnits({ baseUrl, token, tenantHint }),
    enabled: token.trim().length > 0 && canManage,
  })

  const availableRoles = membersQuery.data?.available_roles ?? []

  const saveMember = useMutation({
    mutationFn: () =>
      putTenantMember(
        { baseUrl, token, tenantHint },
        {
          sso_sub: ssoSub.trim(),
          roles: selectedRoles,
          entity_scope: scopeMode === 'all' ? '*' : entityScope.trim(),
          org_unit_path: orgUnitPath.trim(),
          status,
        },
      ),
    onSuccess: (m) => {
      setSsoSub('')
      setSelectedRoles([])
      setScopeMode('all')
      setEntityScope('*')
      setOrgUnitPath('')
      setAddOpen(false)
      setNotice(`Đã lưu phân quyền cho thành viên ${m.sso_sub} (${m.roles.join(', ')}).`)
      void qc.invalidateQueries({ queryKey: ['tenant-members'] })
      void qc.invalidateQueries({ queryKey: ['audit-chain'] })
    },
  })

  const removeMember = useMutation({
    mutationFn: (sub: string) => deleteTenantMember({ baseUrl, token, tenantHint }, sub),
    onSuccess: (res) => {
      setRemoveTarget(null)
      setNotice(`Đã gỡ thành viên ${res.sso_sub} khỏi tổ chức.`)
      void qc.invalidateQueries({ queryKey: ['tenant-members'] })
      void qc.invalidateQueries({ queryKey: ['audit-chain'] })
    },
  })

  const revokeSession = useMutation({
    mutationFn: (subject: string) =>
      postRevokeSubjectSessions({ baseUrl, token, tenantHint }, subject),
    onSuccess: (data) => {
      setRevokeTarget(null)
      setNotice(`Đã thu hồi toàn bộ phiên đăng nhập của ${data.subject} lúc ${data.revoked_at}.`)
      void qc.invalidateQueries({ queryKey: ['audit-chain'] })
    },
  })

  const toggleRole = (role: string) => {
    setSelectedRoles((prev) =>
      prev.includes(role) ? prev.filter((r) => r !== role) : [...prev, role],
    )
  }

  const members = membersQuery.data?.members ?? []
  const filteredMembers = useMemo(() => {
    const q = search.trim().toLowerCase()
    if (!q) return members
    return members.filter(
      (m) =>
        m.sso_sub.toLowerCase().includes(q) ||
        m.roles.some((r) => r.toLowerCase().includes(q)) ||
        (m.entity_scope || '').toLowerCase().includes(q),
    )
  }, [members, search])
  const pager = useClientPagination(filteredMembers, 10)

  if (!canManage) {
    return (
      <SectionCard title="Thành viên & Phạm vi dữ liệu" icon={Users}>
        <p className="text-xs text-ink-muted">Cần quyền members.manage để quản lý thành viên tổ chức.</p>
      </SectionCard>
    )
  }

  return (
    <SectionCard
      title="Thành viên & Phạm vi dữ liệu"
      description="Quản lý vai trò RBAC, phạm vi chi nhánh/dự án và thu hồi phiên đăng nhập tức thì."
      icon={Users}
      actions={
        <>
          <StatusBadge tone="info">{members.length} thành viên</StatusBadge>
          <Button
            variant="brand"
            icon={<UserPlus className="h-3.5 w-3.5" />}
            onClick={() => {
              saveMember.reset()
              setAddOpen(true)
            }}
          >
            Thêm thành viên
          </Button>
        </>
      }
    >
      {notice && <InlineAlert tone="success">{notice}</InlineAlert>}

      {members.length > 0 && (
        <ListSearchBar
          value={search}
          onChange={(v) => {
            setSearch(v)
            pager.resetPage()
          }}
          placeholder="Tìm thành viên theo SSO sub, vai trò hoặc phạm vi..."
        />
      )}

      {membersQuery.isLoading ? (
        <div className="py-6 flex items-center justify-center gap-2 text-xs text-ink-subtle">
          <Loader2 className="h-4 w-4 animate-spin" />
          Đang tải danh sách thành viên...
        </div>
      ) : membersQuery.isError ? (
        <InlineAlert tone="danger">
          {membersQuery.error instanceof ApiError
            ? membersQuery.error.message
            : 'Không thể tải danh sách thành viên.'}
        </InlineAlert>
      ) : members.length > 0 ? (
        filteredMembers.length === 0 ? (
          <p className="py-6 text-center text-xs text-ink-subtle">Không tìm thấy thành viên khớp với từ khóa.</p>
        ) : (
        <div className="space-y-3">
        <div className="overflow-x-auto rounded-control border border-line">
          <table className="w-full text-left text-xs border-collapse">
            <thead className="bg-surface-muted text-ink-muted border-b border-line">
              <tr>
                <th className="py-2.5 px-3 font-medium">Mã tài khoản (SSO)</th>
                <th className="py-2.5 px-3 font-medium">Vai trò</th>
                <th className="py-2.5 px-3 font-medium">Phạm vi</th>
                <th className="py-2.5 px-3 font-medium">Trạng thái</th>
                <th className="py-2.5 px-3 font-medium text-right">Thao tác</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-line">
              {pager.pageItems.map((m) => {
                const isSelf = m.sso_sub === currentPrincipalId
                return (
                  <tr key={m.sso_sub} className="hover:bg-surface-muted/40">
                    <td className="py-2.5 px-3 font-mono font-semibold text-ink whitespace-nowrap">
                      {m.sso_sub}
                      {isSelf && (
                        <span className="ml-2 font-sans font-normal text-ink-subtle">(Bạn)</span>
                      )}
                    </td>
                    <td className="py-2.5 px-3">
                      <div className="flex flex-wrap gap-1">
                        {m.roles.map((r) => (
                          <StatusBadge key={r} tone="info">
                            {r}
                          </StatusBadge>
                        ))}
                      </div>
                    </td>
                    <td className="py-2.5 px-3 font-mono text-ink-muted whitespace-nowrap">
                      {m.entity_scope === '*' ? 'Toàn công ty (*)' : m.entity_scope || '(mặc định)'}
                    </td>
                    <td className="py-2.5 px-3 whitespace-nowrap">
                      <StatusBadge tone={m.status === 'active' ? 'success' : 'danger'}>
                        {m.status === 'active' ? 'Hoạt động' : 'Tạm khóa'}
                      </StatusBadge>
                    </td>
                    <td className="py-2.5 px-3 text-right whitespace-nowrap">
                      <div className="inline-flex items-center gap-1.5">
                        <Button
                          variant="secondary"
                          icon={<LogOut className="h-3 w-3" />}
                          onClick={() => {
                            revokeSession.reset()
                            setRevokeTarget(m.sso_sub)
                          }}
                        >
                          Thu hồi phiên
                        </Button>
                        {!isSelf && (
                          <Button
                            variant="danger"
                            icon={<Trash2 className="h-3 w-3" />}
                            onClick={() => {
                              removeMember.reset()
                              setRemoveTarget(m.sso_sub)
                            }}
                          >
                            Gỡ
                          </Button>
                        )}
                      </div>
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
        <PaginationBar
          page={pager.page}
          totalPages={pager.totalPages}
          totalItems={pager.totalItems}
          startIndex={pager.startIndex}
          endIndex={pager.endIndex}
          onPageChange={pager.setPage}
        />
        </div>
        )
      ) : (
        <EmptyState
          icon={Users}
          title="Chưa có thành viên nào"
          description="Thêm thành viên SSO để cấp vai trò và giới hạn phạm vi dữ liệu trong tổ chức."
        />
      )}

      <Modal
        open={addOpen}
        onClose={() => setAddOpen(false)}
        title="Thêm hoặc cập nhật thành viên"
        description="Chọn vai trò và phạm vi truy cập cho tài khoản SSO."
        footer={
          <>
            <Button variant="secondary" onClick={() => setAddOpen(false)}>
              Hủy
            </Button>
            <Button
              variant="primary"
              loading={saveMember.isPending}
              disabled={!ssoSub.trim() || selectedRoles.length === 0}
              onClick={() => {
                setNotice('')
                saveMember.mutate()
              }}
            >
              Lưu thành viên
            </Button>
          </>
        }
      >
        <div className="space-y-4 text-xs">
          {saveMember.isError && (
            <div className="rounded-control border border-danger/30 bg-danger-soft p-2.5 text-danger">
              {saveMember.error instanceof ApiError
                ? saveMember.error.message
                : 'Lưu thành viên thất bại.'}
            </div>
          )}

          <div>
            <label className="block font-medium text-ink-muted mb-1">Mã tài khoản SSO (sub)</label>
            <input
              type="text"
              value={ssoSub}
              onChange={(e) => setSsoSub(e.target.value)}
              placeholder="vd: u-sales-01"
              className="w-full rounded-control border border-line bg-surface-muted px-3 py-2 font-mono text-xs text-ink focus:border-ink focus:bg-surface focus:outline-none"
            />
          </div>

          <div className="space-y-2">
            <label className="block font-medium text-ink-muted">Vai trò (theo chính sách tổ chức)</label>
            <div className="flex flex-wrap gap-1.5">
              {availableRoles.length === 0 ? (
                <p className="text-xs text-ink-subtle">Chưa có vai trò nào trong chính sách tổ chức.</p>
              ) : (
                availableRoles.map((role) => {
                  const active = selectedRoles.includes(role)
                  return (
                    <button
                      key={role}
                      type="button"
                      onClick={() => toggleRole(role)}
                      className={`rounded-control border px-2.5 py-1 font-mono text-xs transition-colors ${
                        active
                          ? 'border-ink bg-ink text-surface'
                          : 'border-line bg-surface-muted text-ink-muted hover:text-ink'
                      }`}
                    >
                      {role}
                    </button>
                  )
                })
              )}
            </div>
          </div>

          <div>
            <label className="block font-medium text-ink-muted mb-1">Đơn vị tổ chức (Cây phân cấp)</label>
            <select
              value={orgUnitPath}
              onChange={(e) => setOrgUnitPath(e.target.value)}
              className="w-full rounded-control border border-line bg-surface-muted px-3 py-2 text-xs text-ink focus:border-ink focus:bg-surface focus:outline-none"
            >
              <option value="">— Không gắn đơn vị —</option>
              {(orgUnitsQuery.data?.units ?? []).map((u) => (
                <option key={u.unit_id} value={u.materialized_path}>
                  {u.name} ({u.materialized_path})
                </option>
              ))}
            </select>
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <div>
              <label className="block font-medium text-ink-muted mb-1">Phạm vi dữ liệu</label>
              <select
                value={scopeMode}
                onChange={(e) => setScopeMode(e.target.value as 'all' | 'custom')}
                className="w-full rounded-control border border-line bg-surface-muted px-3 py-2 text-xs text-ink focus:border-ink focus:bg-surface focus:outline-none"
              >
                <option value="all">Toàn công ty (*)</option>
                <option value="custom">Giới hạn mã chi nhánh / dự án</option>
              </select>
            </div>
            <div>
              <label className="block font-medium text-ink-muted mb-1">Trạng thái</label>
              <select
                value={status}
                onChange={(e) => setStatus(e.target.value as 'active' | 'suspended')}
                className="w-full rounded-control border border-line bg-surface-muted px-3 py-2 text-xs text-ink focus:border-ink focus:bg-surface focus:outline-none"
              >
                <option value="active">Hoạt động</option>
                <option value="suspended">Tạm khóa</option>
              </select>
            </div>
          </div>

          {scopeMode === 'custom' && (
            <div>
              <label className="block font-medium text-ink-muted mb-1">Mã phạm vi cụ thể</label>
              <input
                type="text"
                value={entityScope === '*' ? '' : entityScope}
                onChange={(e) => setEntityScope(e.target.value)}
                placeholder="vd: BRANCH-HN, PRJ-A"
                className="w-full rounded-control border border-line bg-surface-muted px-3 py-2 font-mono text-xs text-ink focus:border-ink focus:bg-surface focus:outline-none"
              />
            </div>
          )}
        </div>
      </Modal>

      <Modal
        open={Boolean(revokeTarget)}
        onClose={() => setRevokeTarget(null)}
        title="Xác nhận thu hồi phiên đăng nhập"
        description="Vô hiệu hóa mọi JWT hiện tại và hủy toàn bộ ủy quyền đang mở của tài khoản này."
        footer={
          <>
            <Button variant="secondary" onClick={() => setRevokeTarget(null)}>
              Hủy
            </Button>
            <Button
              variant="danger"
              loading={revokeSession.isPending}
              onClick={() => revokeTarget && revokeSession.mutate(revokeTarget)}
            >
              Xác nhận thu hồi phiên
            </Button>
          </>
        }
      >
        {revokeTarget && (
          <div className="space-y-2 text-xs text-ink-muted">
            {revokeSession.isError && (
              <div className="rounded-control border border-danger/30 bg-danger-soft p-2.5 text-danger">
                {revokeSession.error instanceof ApiError
                  ? revokeSession.error.message
                  : 'Thu hồi phiên thất bại.'}
              </div>
            )}
            <p>
              Bạn chắc chắn muốn buộc đăng xuất toàn bộ thiết bị của tài khoản{' '}
              <code className="font-mono font-semibold text-ink">{revokeTarget}</code>?
            </p>
          </div>
        )}
      </Modal>

      <Modal
        open={Boolean(removeTarget)}
        onClose={() => setRemoveTarget(null)}
        title="Xác nhận gỡ thành viên"
        description="Tài khoản này sẽ không còn quyền truy cập tổ chức hiện tại."
        footer={
          <>
            <Button variant="secondary" onClick={() => setRemoveTarget(null)}>
              Hủy
            </Button>
            <Button
              variant="danger"
              loading={removeMember.isPending}
              onClick={() => removeTarget && removeMember.mutate(removeTarget)}
            >
              Xác nhận gỡ
            </Button>
          </>
        }
      >
        {removeTarget && (
          <div className="space-y-2 text-xs text-ink-muted">
            {removeMember.isError && (
              <div className="rounded-control border border-danger/30 bg-danger-soft p-2.5 text-danger">
                {removeMember.error instanceof ApiError
                  ? removeMember.error.message
                  : 'Gỡ thành viên thất bại.'}
              </div>
            )}
            <p>
              Bạn chắc chắn muốn gỡ thành viên{' '}
              <code className="font-mono font-semibold text-ink">{removeTarget}</code> khỏi tổ chức?
            </p>
          </div>
        )}
      </Modal>
    </SectionCard>
  )
}
