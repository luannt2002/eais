import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Loader2, Trash2, Users } from 'lucide-react'
import { useMemo, useState } from 'react'
import { ApiError, getTenantMembers } from '../api/client'
import { deleteWorkspaceMember, getWorkspaceMembers, saveWorkspaceMember } from '../api/workspaces'
import { useCan } from '../hooks/useAccess'
import { useSessionStore } from '../store/session'
import { Can } from './Can'
import { StatusBadge } from './StatusBadge'
import { Button } from './ui/Button'
import { ConfirmDialog } from './ui/ConfirmDialog'
import { EmptyState } from './ui/EmptyState'
import { Field, SelectInput, TextInput } from './ui/Field'
import { InlineAlert } from './ui/InlineAlert'
import { ListSearchBar, PaginationBar, useClientPagination } from './ui/PaginationBar'
import { SectionCard } from './ui/SectionCard'

const CRUD_OPTIONS = ['create', 'read', 'update', 'delete', 'export'] as const

function errMsg(err: unknown, fallback: string): string {
  return err instanceof ApiError || err instanceof Error ? err.message : fallback
}

export function WorkspaceMembersPanel({
  workspaceId,
  workspaceName,
  isArchived,
}: {
  workspaceId: string
  workspaceName?: string
  isArchived?: boolean
}) {
  const { baseUrl, token, tenantHint } = useSessionStore()
  const cfg = { baseUrl, token, tenantHint }
  const qc = useQueryClient()
  const canManage = useCan('workspaces.manage')
  const canListTenantMembers = useCan('members.manage')

  const [memSub, setMemSub] = useState('')
  const [memRoles, setMemRoles] = useState<string[]>([])
  const [memCrud, setMemCrud] = useState<string[]>([])
  const [search, setSearch] = useState('')
  const [pendingRemoveSub, setPendingRemoveSub] = useState<string | null>(null)

  const tenantMembersQuery = useQuery({
    queryKey: ['tenant-members', baseUrl, token, tenantHint],
    queryFn: () => getTenantMembers(cfg),
    enabled: token.trim().length > 0 && canListTenantMembers,
  })

  const memQuery = useQuery({
    queryKey: ['workspace-members', baseUrl, token, tenantHint, workspaceId],
    queryFn: () => getWorkspaceMembers(cfg, workspaceId),
    enabled: token.trim().length > 0 && Boolean(workspaceId),
  })

  const addMember = useMutation({
    mutationFn: () =>
      saveWorkspaceMember(cfg, workspaceId, {
        sso_sub: memSub.trim(),
        roles: memRoles,
        crud_rights: memCrud,
        entity_scope: '*',
        status: 'active',
      }),
    onSuccess: () => {
      setMemSub('')
      setMemRoles([])
      setMemCrud([])
      void qc.invalidateQueries({ queryKey: ['workspace-members', baseUrl, token, tenantHint, workspaceId] })
    },
  })

  const removeMember = useMutation({
    mutationFn: (sub: string) => deleteWorkspaceMember(cfg, workspaceId, sub),
    onSuccess: () =>
      void qc.invalidateQueries({ queryKey: ['workspace-members', baseUrl, token, tenantHint, workspaceId] }),
  })

  const toggleItem = (list: string[], val: string, setter: (next: string[]) => void) => {
    setter(list.includes(val) ? list.filter((x) => x !== val) : [...list, val])
  }

  const tenantMembers = tenantMembersQuery.data?.members ?? []
  const availableRoles = memQuery.data?.available_roles ?? []
  const members = memQuery.data?.members ?? []

  const filtered = useMemo(() => {
    const q = search.trim().toLowerCase()
    if (!q) return members
    return members.filter(
      (m) =>
        m.sso_sub.toLowerCase().includes(q) ||
        m.roles.some((r) => r.toLowerCase().includes(q)) ||
        m.crud_rights.some((c) => c.toLowerCase().includes(q)),
    )
  }, [members, search])

  const pager = useClientPagination(filtered, 10)

  return (
    <>
      <SectionCard
        icon={Users}
        title={`Thành viên & Trần quyền CRUD — ${workspaceName ?? workspaceId}`}
        description="Quyền CRUD gắn ở đây là trần quyền tối đa khi nhân viên tạo và vận hành Bot trong Workspace này."
      >
        {isArchived && (
          <InlineAlert tone="warning">
            Workspace đang ở trạng thái đóng băng (archived). Hãy mở lại sang trạng thái active nếu cần chỉnh sửa thành viên.
          </InlineAlert>
        )}
        {(addMember.isError || removeMember.isError) && (
          <InlineAlert tone="danger">
            {errMsg(addMember.error || removeMember.error, 'Thao tác thành viên workspace thất bại.')}
          </InlineAlert>
        )}

        <Can capability="workspaces.manage">
          <div className="space-y-3 rounded-control bg-surface-muted/50 p-4 text-xs">
            <div className="grid grid-cols-1 md:grid-cols-3 gap-3 items-end">
              <Field label="Thành viên trong tổ chức" required>
                {tenantMembers.length > 0 ? (
                  <SelectInput
                    value={memSub}
                    onChange={(e) => setMemSub(e.target.value)}
                    disabled={isArchived}
                    className="font-mono"
                  >
                    <option value="">Chọn thành viên...</option>
                    {tenantMembers.map((tm) => (
                      <option key={tm.sso_sub} value={tm.sso_sub}>
                        {tm.sso_sub} ({tm.roles.join(', ')})
                      </option>
                    ))}
                  </SelectInput>
                ) : (
                  <TextInput
                    value={memSub}
                    onChange={(e) => setMemSub(e.target.value)}
                    disabled={isArchived}
                    placeholder="SSO sub (vd: u-sales-01)"
                    className="font-mono"
                  />
                )}
              </Field>

              <Field label="Vai trò trong Workspace">
                <div className="flex flex-wrap items-center gap-1.5 min-h-[36px] py-1">
                  {availableRoles.length === 0 ? (
                    <span className="text-ink-subtle">Không có vai trò khả dụng</span>
                  ) : (
                    availableRoles.map((r) => (
                      <button
                        key={r}
                        type="button"
                        disabled={isArchived}
                        onClick={() => toggleItem(memRoles, r, setMemRoles)}
                        className={`rounded-control border px-2 py-1 font-mono text-[11px] transition-colors cursor-pointer ${
                          memRoles.includes(r)
                            ? 'border-accent bg-accent-soft text-accent font-medium'
                            : 'border-line bg-surface text-ink-muted hover:text-ink'
                        }`}
                      >
                        {r}
                      </button>
                    ))
                  )}
                </div>
              </Field>

              <div className="flex justify-end">
                <Button
                  variant="brand"
                  size="sm"
                  disabled={isArchived || !memSub.trim() || memCrud.length === 0 || addMember.isPending}
                  loading={addMember.isPending}
                  onClick={() => addMember.mutate()}
                >
                  Lưu thành viên
                </Button>
              </div>
            </div>

            <div className="flex flex-wrap items-center gap-1.5 pt-1 border-t border-line">
              <span className="text-ink-subtle font-medium mr-1">Trần quyền CRUD (bắt buộc chọn ≥ 1):</span>
              {CRUD_OPTIONS.map((c) => (
                <button
                  key={c}
                  type="button"
                  disabled={isArchived}
                  onClick={() => toggleItem(memCrud, c, setMemCrud)}
                  className={`rounded-control border px-2.5 py-1 font-mono text-[11px] uppercase transition-colors cursor-pointer ${
                    memCrud.includes(c)
                      ? 'border-accent bg-accent-soft text-accent font-semibold'
                      : 'border-line bg-surface text-ink-muted hover:text-ink'
                  }`}
                >
                  {c}
                </button>
              ))}
            </div>
          </div>
        </Can>

        {members.length > 0 && (
          <ListSearchBar
            value={search}
            onChange={(v) => {
              setSearch(v)
              pager.resetPage()
            }}
            placeholder="Tìm theo tài khoản, vai trò hoặc quyền CRUD..."
          />
        )}

        {memQuery.isLoading ? (
          <div className="py-4 flex items-center gap-2 text-xs text-ink-subtle">
            <Loader2 className="h-3.5 w-3.5 animate-spin" /> Đang tải danh sách thành viên...
          </div>
        ) : members.length === 0 ? (
          <EmptyState
            icon={Users}
            title="Chưa có thành viên riêng nào trong Workspace này"
            description="Thêm thành viên và gắn trần quyền CRUD ở khung phía trên để phân quyền tạo Bot."
          />
        ) : filtered.length === 0 ? (
          <p className="text-xs text-ink-subtle py-4 text-center">Không tìm thấy thành viên khớp với từ khóa.</p>
        ) : (
          <div className="space-y-3">
            <div className="divide-y divide-line -mx-5 sm:-mx-6 border-t border-line">
              {pager.pageItems.map((m) => (
                <div key={m.sso_sub} className="flex flex-wrap items-center justify-between gap-2 px-5 sm:px-6 py-3 text-sm hover:bg-surface-muted/40 transition-colors">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="font-mono font-semibold text-ink">{m.sso_sub}</span>
                    {m.roles.map((r) => (
                      <StatusBadge key={r} tone="info">
                        {r}
                      </StatusBadge>
                    ))}
                    {m.crud_rights.map((c) => (
                      <StatusBadge key={c} tone="neutral">
                        {c.toUpperCase()}
                      </StatusBadge>
                    ))}
                  </div>
                  {canManage && !isArchived && (
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() => setPendingRemoveSub(m.sso_sub)}
                      title="Gỡ khỏi workspace"
                    >
                      <Trash2 className="h-3.5 w-3.5 text-danger" />
                    </Button>
                  )}
                </div>
              ))}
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
        )}
      </SectionCard>

      <ConfirmDialog
        open={Boolean(pendingRemoveSub)}
        title={`Gỡ "${pendingRemoveSub ?? ''}" khỏi Workspace?`}
        description="Thành viên này sẽ mất quyền truy cập trực tiếp vào Workspace và trần quyền CRUD đi kèm."
        confirmLabel="Gỡ thành viên"
        loading={removeMember.isPending}
        onCancel={() => setPendingRemoveSub(null)}
        onConfirm={() => {
          if (pendingRemoveSub) {
            removeMember.mutate(pendingRemoveSub, { onSettled: () => setPendingRemoveSub(null) })
          }
        }}
      />
    </>
  )
}
