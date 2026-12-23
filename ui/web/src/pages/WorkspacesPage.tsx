import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  Archive,
  ArrowRight,
  CheckCircle2,
  FolderKanban,
  Loader2,
  Plus,
  RefreshCw,
  RotateCcw,
  Trash2,
  X,
} from 'lucide-react'
import { useMemo, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { ApiError } from '../api/client'
import { getOrgUnits } from '../api/rbac'
import type { WorkspaceRow } from '../api/types'
import { deleteWorkspace, getWorkspaces, saveWorkspace } from '../api/workspaces'
import { Can } from '../components/Can'
import { StatusBadge } from '../components/StatusBadge'
import { Button } from '../components/ui/Button'
import { ConfirmDialog } from '../components/ui/ConfirmDialog'
import { EmptyState } from '../components/ui/EmptyState'
import { Field, SelectInput, TextInput } from '../components/ui/Field'
import { InlineAlert } from '../components/ui/InlineAlert'
import { PageHeader } from '../components/ui/PageHeader'
import { CursorPaginationBar, ListSearchBar } from '../components/ui/PaginationBar'
import { SectionCard } from '../components/ui/SectionCard'
import { useCan } from '../hooks/useAccess'
import { useSessionStore } from '../store/session'

function errMsg(err: unknown, fallback: string): string {
  return err instanceof ApiError || err instanceof Error ? err.message : fallback
}

export function WorkspacesPage() {
  const { baseUrl, token, tenantHint, workspaceHint, setWorkspaceHint } = useSessionStore()
  const cfg = { baseUrl, token, tenantHint }
  const qc = useQueryClient()
  const navigate = useNavigate()
  const canManage = useCan('workspaces.manage')

  const [showCreate, setShowCreate] = useState(false)
  const [wsName, setWsName] = useState('')
  const [wsDesc, setWsDesc] = useState('')
  const [wsOrgPath, setWsOrgPath] = useState('')

  const [search, setSearch] = useState('')
  const [statusFilter, setStatusFilter] = useState<'all' | 'active' | 'archived'>('all')
  const [pendingDeleteWs, setPendingDeleteWs] = useState<WorkspaceRow | null>(null)
  const [cursorStack, setCursorStack] = useState<string[]>([])
  const activeCursor = cursorStack.length > 0 ? cursorStack[cursorStack.length - 1] : ''
  const PAGE_LIMIT = 9

  const wsQuery = useQuery({
    queryKey: ['workspaces', baseUrl, token, tenantHint, activeCursor],
    queryFn: () => getWorkspaces(cfg, { limit: PAGE_LIMIT, cursor: activeCursor || undefined }),
    enabled: token.trim().length > 0,
  })

  const orgQuery = useQuery({
    queryKey: ['rbac-org-units', baseUrl, token, tenantHint],
    queryFn: () => getOrgUnits(cfg),
    enabled: token.trim().length > 0 && showCreate,
  })

  const createWs = useMutation({
    mutationFn: () =>
      saveWorkspace(cfg, {
        name: wsName.trim(),
        description: wsDesc.trim(),
        owner_org_path: wsOrgPath.trim(),
        status: 'active',
      }),
    onSuccess: (created) => {
      setWsName('')
      setWsDesc('')
      setWsOrgPath('')
      setShowCreate(false)
      setWorkspaceHint(created.workspace_id)
      void qc.invalidateQueries({ queryKey: ['workspaces'] })
      navigate(`/workspaces/${encodeURIComponent(created.workspace_id)}`)
    },
  })

  const toggleStatus = useMutation({
    mutationFn: (w: WorkspaceRow) =>
      saveWorkspace(cfg, {
        workspace_id: w.workspace_id,
        name: w.name,
        description: w.description || '',
        owner_org_path: w.owner_org_path || '',
        status: w.status === 'active' ? 'archived' : 'active',
      }),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ['workspaces'] }),
  })

  const removeWs = useMutation({
    mutationFn: (id: string) => deleteWorkspace(cfg, id),
    onSuccess: (_data, deletedId) => {
      if (workspaceHint === deletedId) setWorkspaceHint('')
      void qc.invalidateQueries({ queryKey: ['workspaces'] })
    },
  })

  const workspaces = wsQuery.data?.workspaces ?? []
  const units = orgQuery.data?.units ?? []

  const filtered = useMemo(() => {
    const q = search.trim().toLowerCase()
    return workspaces.filter((w) => {
      if (statusFilter !== 'all' && w.status !== statusFilter) return false
      if (!q) return true
      return (
        w.name.toLowerCase().includes(q) ||
        (w.description || '').toLowerCase().includes(q)
      )
    })
  }, [workspaces, search, statusFilter])

  const resetCursor = () => setCursorStack([])

  function openWorkspace(w: WorkspaceRow) {
    if (w.status === 'active') {
      setWorkspaceHint(w.workspace_id)
    }
    navigate(`/workspaces/${encodeURIComponent(w.workspace_id)}`)
  }

  return (
    <div className="flex-1 flex flex-col min-h-0">
      <PageHeader
        icon={FolderKanban}
        title="Workspaces"
        subtitle="Chọn một Workspace để quản lý danh sách Bot, thành viên & trần quyền CRUD và kho tài liệu riêng."
        actions={
          canManage ? (
            <Button
              variant={showCreate ? 'secondary' : 'brand'}
              icon={showCreate ? <X className="h-3.5 w-3.5" /> : <Plus className="h-3.5 w-3.5" />}
              onClick={() => setShowCreate((v) => !v)}
            >
              {showCreate ? 'Đóng biểu mẫu' : 'Tạo Workspace'}
            </Button>
          ) : undefined
        }
      />

      <div className="flex-1 overflow-y-auto p-4 sm:p-6">
        <div className="max-w-6xl mx-auto space-y-5">
          {(createWs.isError || toggleStatus.isError || removeWs.isError) && (
            <InlineAlert tone="danger">
              {errMsg(createWs.error || toggleStatus.error || removeWs.error, 'Thao tác workspace thất bại.')}
            </InlineAlert>
          )}

          {showCreate && (
            <Can capability="workspaces.manage">
              <SectionCard
                icon={Plus}
                title="Khởi tạo Workspace mới"
                description="Mỗi Workspace cô lập Bot, nguồn dữ liệu và trần quyền CRUD của từng dự án hoặc phòng ban."
              >
                <div className="grid grid-cols-1 md:grid-cols-3 gap-3">
                  <Field label="Tên Workspace" required>
                    <TextInput
                      value={wsName}
                      onChange={(e) => setWsName(e.target.value)}
                      placeholder="vd: Kinh doanh 2026"
                    />
                  </Field>
                  <Field label="Mô tả ngắn">
                    <TextInput
                      value={wsDesc}
                      onChange={(e) => setWsDesc(e.target.value)}
                      placeholder="Phạm vi dự án / phòng ban"
                    />
                  </Field>
                  <Field label="Đơn vị sở hữu">
                    <SelectInput value={wsOrgPath} onChange={(e) => setWsOrgPath(e.target.value)}>
                      <option value="">Không gắn đơn vị</option>
                      {units.map((u) => (
                        <option key={u.unit_id} value={u.materialized_path}>
                          {u.name}
                        </option>
                      ))}
                    </SelectInput>
                  </Field>
                </div>
                <p className="text-[11px] text-ink-subtle">
                  Record ID của Workspace sẽ được hệ thống tự động sinh chuẩn UUIDv7 khi khởi tạo.
                </p>
                <div className="flex justify-end gap-2 pt-2">
                  <Button variant="ghost" size="sm" onClick={() => setShowCreate(false)}>
                    Hủy
                  </Button>
                  <Button
                    variant="brand"
                    size="sm"
                    loading={createWs.isPending}
                    disabled={!wsName.trim() || createWs.isPending}
                    onClick={() => createWs.mutate()}
                  >
                    Tạo &amp; Mở Workspace
                  </Button>
                </div>
              </SectionCard>
            </Can>
          )}

          <ListSearchBar
            value={search}
            onChange={(v) => {
              setSearch(v)
              resetCursor()
            }}
            placeholder="Tìm Workspace theo tên hoặc mô tả..."
            right={
              <div className="flex items-center gap-1 rounded-control border border-line bg-surface p-0.5 text-xs">
                {(
                  [
                    { key: 'all', label: 'Tất cả' },
                    { key: 'active', label: 'Hoạt động' },
                    { key: 'archived', label: 'Đóng băng' },
                  ] as const
                ).map((item) => (
                  <button
                    key={item.key}
                    type="button"
                    onClick={() => {
                      setStatusFilter(item.key)
                      resetCursor()
                    }}
                    className={`rounded px-2.5 py-1 font-medium transition-colors cursor-pointer ${
                      statusFilter === item.key
                        ? 'bg-accent-soft text-accent'
                        : 'text-ink-muted hover:text-ink'
                    }`}
                  >
                    {item.label}
                  </button>
                ))}
              </div>
            }
          />

          {wsQuery.isLoading ? (
            <div className="py-12 flex items-center justify-center gap-2 text-xs text-ink-subtle">
              <Loader2 className="h-4 w-4 animate-spin" /> Đang tải danh sách Workspace...
            </div>
          ) : wsQuery.isError ? (
            <InlineAlert tone="danger">
              <div className="flex items-center justify-between gap-2">
                <span>{errMsg(wsQuery.error, 'Không tải được danh sách Workspace.')}</span>
                <Button size="sm" variant="secondary" icon={<RefreshCw className="h-3 w-3" />} onClick={() => void wsQuery.refetch()}>
                  Thử lại
                </Button>
              </div>
            </InlineAlert>
          ) : workspaces.length === 0 ? (
            <EmptyState
              icon={FolderKanban}
              title="Chưa có Workspace nào trong tổ chức"
              description="Tạo Workspace đầu tiên để tách biệt dự án, phân trần quyền CRUD cho thành viên và khởi tạo Bot AI."
              action={
                canManage ? (
                  <Button variant="brand" icon={<Plus className="h-3.5 w-3.5" />} onClick={() => setShowCreate(true)}>
                    Tạo Workspace đầu tiên
                  </Button>
                ) : undefined
              }
            />
          ) : filtered.length === 0 ? (
            <EmptyState
              icon={FolderKanban}
              title="Không tìm thấy Workspace phù hợp"
              description="Thử thay đổi từ khóa tìm kiếm hoặc bộ lọc trạng thái."
            />
          ) : (
            <div className="space-y-4">
              <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-4">
                {filtered.map((w) => {
                  const inUse = w.workspace_id === workspaceHint
                  return (
                    <div
                      key={w.workspace_id}
                      onClick={() => openWorkspace(w)}
                      className={`group rounded-card border p-4 bg-surface shadow-card transition-all cursor-pointer flex flex-col justify-between gap-3 ${
                        inUse
                          ? 'border-accent/50 ring-1 ring-accent/15'
                          : 'border-line hover:border-line-strong'
                      }`}
                    >
                      <div className="space-y-2">
                        <div className="flex items-start justify-between gap-2">
                          <div className="min-w-0">
                            <div className="flex items-center gap-1.5">
                              <h3 className="text-sm font-semibold text-ink truncate group-hover:text-accent transition-colors">
                                {w.name}
                              </h3>
                              {inUse && <CheckCircle2 className="h-3.5 w-3.5 text-ok shrink-0" />}
                            </div>
                          </div>
                          <div className="flex items-center gap-0.5 shrink-0" onClick={(e) => e.stopPropagation()}>
                            {canManage && (
                              <>
                                <button
                                  type="button"
                                  onClick={() => toggleStatus.mutate(w)}
                                  className="rounded p-1.5 text-ink-muted hover:bg-surface-muted hover:text-ink cursor-pointer"
                                  title={w.status === 'active' ? 'Đóng băng (archived)' : 'Mở lại (active)'}
                                >
                                  {w.status === 'active' ? (
                                    <Archive className="h-3.5 w-3.5" />
                                  ) : (
                                    <RotateCcw className="h-3.5 w-3.5" />
                                  )}
                                </button>
                                <button
                                  type="button"
                                  onClick={() => setPendingDeleteWs(w)}
                                  className="rounded p-1.5 text-danger hover:bg-danger-soft cursor-pointer"
                                  title="Xóa workspace"
                                >
                                  <Trash2 className="h-3.5 w-3.5" />
                                </button>
                              </>
                            )}
                          </div>
                        </div>

                        {w.description && (
                          <p className="text-xs text-ink-muted line-clamp-2">{w.description}</p>
                        )}

                        <div className="flex flex-wrap items-center gap-1.5 pt-1">
                          <StatusBadge tone={w.status === 'active' ? 'success' : 'warning'}>{w.status}</StatusBadge>
                          {w.granted_by && <StatusBadge tone="info">{w.granted_by}</StatusBadge>}
                          {w.owner_org_path && (
                            <span className="font-mono text-[11px] text-ink-subtle truncate max-w-[140px]">
                              {w.owner_org_path}
                            </span>
                          )}
                        </div>
                      </div>

                      <div className="pt-2.5 border-t border-line flex items-center justify-between text-xs">
                        <span className="text-ink-subtle">
                          {inUse ? 'Đang làm việc' : 'Nhấn để mở không gian'}
                        </span>
                        <span className="inline-flex items-center gap-1 font-medium text-accent group-hover:translate-x-0.5 transition-transform">
                          Mở Workspace
                          <ArrowRight className="h-3.5 w-3.5" />
                        </span>
                      </div>
                    </div>
                  )
                })}
              </div>

              <CursorPaginationBar
                itemCount={filtered.length}
                total={wsQuery.data?.total}
                pageIndex={cursorStack.length}
                hasPrev={cursorStack.length > 0}
                hasNext={Boolean(wsQuery.data?.has_more && wsQuery.data?.next_cursor)}
                loading={wsQuery.isFetching}
                onPrev={() => setCursorStack((prev) => prev.slice(0, -1))}
                onNext={() => {
                  const next = wsQuery.data?.next_cursor
                  if (next) setCursorStack((prev) => [...prev, next])
                }}
              />
            </div>
          )}
        </div>
      </div>

      <ConfirmDialog
        open={Boolean(pendingDeleteWs)}
        title={`Xóa Workspace "${pendingDeleteWs?.name ?? ''}"?`}
        description="Toàn bộ Bot AI, nguồn dữ liệu và cấu hình thành viên thuộc Workspace này sẽ bị xóa vĩnh viễn và không thể hoàn tác."
        confirmLabel="Xóa vĩnh viễn"
        loading={removeWs.isPending}
        onCancel={() => setPendingDeleteWs(null)}
        onConfirm={() => {
          if (pendingDeleteWs) {
            removeWs.mutate(pendingDeleteWs.workspace_id, { onSettled: () => setPendingDeleteWs(null) })
          }
        }}
      />
    </div>
  )
}
