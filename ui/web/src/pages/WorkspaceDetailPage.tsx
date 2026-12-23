import { useQuery } from '@tanstack/react-query'
import { ArrowLeft, ChevronRight, Database, FileText, FolderKanban, Loader2 } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router-dom'
import { getWorkspaceAgents } from '../api/agents'
import { getDocuments } from '../api/documents'
import { getWorkspaces } from '../api/workspaces'
import { AgentsStudioPanel } from '../components/AgentsStudioPanel'
import { StatusBadge } from '../components/StatusBadge'
import { Button } from '../components/ui/Button'
import { EmptyState } from '../components/ui/EmptyState'
import { InlineAlert } from '../components/ui/InlineAlert'
import { PageHeader } from '../components/ui/PageHeader'
import { ListSearchBar, PaginationBar, useClientPagination } from '../components/ui/PaginationBar'
import { SectionCard } from '../components/ui/SectionCard'
import { TabNav } from '../components/ui/TabNav'
import { WorkspaceMembersPanel } from '../components/WorkspaceMembersPanel'
import { useSessionStore } from '../store/session'

type DetailTab = 'bots' | 'members' | 'documents'

const DETAIL_TABS: { key: DetailTab; label: string }[] = [
  { key: 'bots', label: 'Danh sách Bot' },
  { key: 'members', label: 'Thành viên & Trần quyền' },
  { key: 'documents', label: 'Kho tài liệu' },
]

export function WorkspaceDetailPage() {
  const { workspaceId = '', botId = '' } = useParams<{ workspaceId: string; botId?: string }>()
  const [searchParams, setSearchParams] = useSearchParams()
  const navigate = useNavigate()
  const { baseUrl, token, tenantHint, workspaceHint, setWorkspaceHint } = useSessionStore()
  const cfg = { baseUrl, token, tenantHint, workspaceHint: workspaceId }
  const [docSearch, setDocSearch] = useState('')

  useEffect(() => {
    if (workspaceId && workspaceId !== workspaceHint) {
      setWorkspaceHint(workspaceId)
    }
  }, [workspaceId, workspaceHint, setWorkspaceHint])

  const rawTab = searchParams.get('tab') as DetailTab | null
  const tab: DetailTab = botId
    ? 'bots'
    : rawTab && DETAIL_TABS.some((t) => t.key === rawTab)
      ? rawTab
      : 'bots'

  const setTab = (next: DetailTab) => {
    if (botId) {
      navigate(`/workspaces/${encodeURIComponent(workspaceId)}?tab=${next}`)
      return
    }
    setSearchParams({ tab: next }, { replace: true })
  }

  const wsQuery = useQuery({
    queryKey: ['workspaces', baseUrl, token, tenantHint],
    queryFn: () => getWorkspaces(cfg),
    enabled: token.trim().length > 0,
  })

  const workspace = useMemo(
    () => (wsQuery.data?.workspaces ?? []).find((w) => w.workspace_id === workspaceId),
    [wsQuery.data, workspaceId],
  )

  const botAgentsQuery = useQuery({
    queryKey: ['workspace-agents', workspaceId],
    queryFn: () => getWorkspaceAgents(cfg, workspaceId),
    enabled: token.trim().length > 0 && Boolean(workspaceId) && Boolean(botId),
  })
  const activeBot = useMemo(
    () => (botAgentsQuery.data?.agents ?? []).find((a) => a.agent_id === botId),
    [botAgentsQuery.data, botId],
  )

  const docsQuery = useQuery({
    queryKey: ['workspace-documents', baseUrl, token, tenantHint, workspaceId],
    queryFn: () => getDocuments(cfg, { workspaceId }),
    enabled: token.trim().length > 0 && tab === 'documents',
  })

  const docs = docsQuery.data?.documents ?? []
  const filteredDocs = useMemo(() => {
    const q = docSearch.trim().toLowerCase()
    if (!q) return docs
    return docs.filter(
      (d) =>
        d.id.toLowerCase().includes(q) ||
        (d.title || '').toLowerCase().includes(q) ||
        (d.status || '').toLowerCase().includes(q),
    )
  }, [docs, docSearch])

  const docPager = useClientPagination(filteredDocs, 10)

  if (!workspaceId) {
    return (
      <div className="p-6 max-w-4xl mx-auto">
        <EmptyState
          icon={FolderKanban}
          title="Không xác định được Workspace"
          description="Hãy chọn một Workspace từ danh sách."
          action={
            <Button variant="primary" onClick={() => navigate('/workspaces')}>
              Về danh sách Workspaces
            </Button>
          }
        />
      </div>
    )
  }

  return (
    <div className="flex-1 flex flex-col min-h-0">
      <div className="px-4 sm:px-6 pt-3 pb-1 border-b border-line bg-surface flex flex-wrap items-center gap-1.5 text-xs text-ink-muted">
        <Link to="/workspaces" className="inline-flex items-center gap-1 hover:text-ink transition-colors">
          <ArrowLeft className="h-3.5 w-3.5" />
          Workspaces
        </Link>
        <ChevronRight className="h-3.5 w-3.5 text-ink-subtle" />
        {botId ? (
          <>
            <Link
              to={`/workspaces/${encodeURIComponent(workspaceId)}`}
              className="hover:text-ink transition-colors truncate"
            >
              {workspace?.name ?? 'Workspace'}
            </Link>
            <ChevronRight className="h-3.5 w-3.5 text-ink-subtle" />
            <span className="font-medium text-ink truncate">{activeBot?.name ?? 'Cấu hình Bot'}</span>
          </>
        ) : (
          <span className="font-medium text-ink truncate">{workspace?.name ?? 'Workspace'}</span>
        )}
        {workspace && (
          <StatusBadge tone={workspace.status === 'active' ? 'success' : 'warning'}>
            {workspace.status}
          </StatusBadge>
        )}
      </div>

      <PageHeader
        icon={FolderKanban}
        title={workspace?.name ?? 'Workspace'}
        subtitle={
          workspace?.description ||
          'Quản lý tập trung toàn bộ Bot AI, thành viên & trần quyền CRUD và tài liệu trong Workspace này.'
        }
        actions={<TabNav items={DETAIL_TABS} value={tab} onChange={setTab} />}
      />

      <div className="flex-1 overflow-y-auto p-4 sm:p-6">
        <div className="max-w-7xl w-full mx-auto space-y-5">
          {wsQuery.isSuccess && !workspace && (
            <InlineAlert tone="warning">
              Không tìm thấy thông tin Workspace này trong danh sách quyền hiện tại.
            </InlineAlert>
          )}

          {tab === 'bots' && (
            <AgentsStudioPanel
              workspaceIdOverride={workspaceId}
              workspaceName={workspace?.name}
              botIdOverride={botId || undefined}
            />
          )}

          {tab === 'members' && (
            <WorkspaceMembersPanel
              workspaceId={workspaceId}
              workspaceName={workspace?.name}
              isArchived={workspace?.status === 'archived'}
            />
          )}

          {tab === 'documents' && (
            <SectionCard
              icon={Database}
              title={`Kho tài liệu khả dụng — ${workspace?.name ?? workspaceId}`}
              description="Các tài liệu văn bản thuần đã nạp vào hệ thống, sẵn sàng dùng cho Bot Full-Text Prompt Cache trong Workspace."
              actions={
                <Button variant="secondary" size="sm" onClick={() => setTab('bots')}>
                  Vào Bot để nạp tài liệu
                </Button>
              }
            >
              {docs.length > 0 && (
                <ListSearchBar
                  value={docSearch}
                  onChange={(v) => {
                    setDocSearch(v)
                    docPager.resetPage()
                  }}
                  placeholder="Tìm tài liệu theo mã, tên file hoặc loại nguồn..."
                />
              )}
              {docsQuery.isLoading ? (
                <div className="py-6 flex items-center gap-2 text-xs text-ink-subtle">
                  <Loader2 className="h-3.5 w-3.5 animate-spin" /> Đang tải danh sách tài liệu...
                </div>
              ) : docs.length === 0 ? (
                <EmptyState
                  icon={FileText}
                  title="Chưa có tài liệu nào được nạp"
                  description="Tải lên PDF, Word, Excel tại trang Kho tài liệu hoặc trực tiếp ở Bước 2 khi cấu hình Bot."
                  action={
                    <Button variant="brand" onClick={() => setTab('bots')}>
                      Chọn Bot để tải tài liệu
                    </Button>
                  }
                />
              ) : filteredDocs.length === 0 ? (
                <p className="text-xs text-ink-subtle py-4 text-center">Không tìm thấy tài liệu khớp từ khóa.</p>
              ) : (
                <div className="space-y-3">
                  <div className="divide-y divide-line -mx-5 sm:-mx-6 border-t border-line">
                    {docPager.pageItems.map((d) => (
                      <div key={d.id} className="px-5 sm:px-6 py-3 flex flex-wrap items-center justify-between gap-2 text-sm hover:bg-surface-muted/40 transition-colors">
                        <div className="min-w-0 space-y-0.5">
                          <div className="font-medium text-ink truncate">{d.title || d.id}</div>
                          <div className="font-mono text-[11px] text-ink-subtle">{d.id}</div>
                        </div>
                        <div className="flex items-center gap-2 shrink-0">
                          <StatusBadge tone={d.status === 'active' ? 'success' : 'neutral'}>{d.status}</StatusBadge>
                          <StatusBadge tone="info">v{d.version}</StatusBadge>
                          {d.effective_from && (
                            <span className="text-ink-subtle font-mono text-[11px]">{d.effective_from}</span>
                          )}
                        </div>
                      </div>
                    ))}
                  </div>
                  <PaginationBar
                    page={docPager.page}
                    totalPages={docPager.totalPages}
                    totalItems={docPager.totalItems}
                    startIndex={docPager.startIndex}
                    endIndex={docPager.endIndex}
                    onPageChange={docPager.setPage}
                  />
                </div>
              )}
            </SectionCard>
          )}
        </div>
      </div>
    </div>
  )
}
