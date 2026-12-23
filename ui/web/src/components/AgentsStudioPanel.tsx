import { useEffect, useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ArrowLeft, ArrowRight, Bot, Check, FolderKanban, Pencil, Plus, Trash2 } from 'lucide-react'
import { useNavigate, useSearchParams } from 'react-router-dom'
import { createWorkspaceAgent, deleteWorkspaceAgent, getWorkspaceAgents, updateWorkspaceAgent } from '../api/agents'
import type { AgentHarnessConfig, AgentRow, AgentType } from '../api/types'
import { useCan } from '../hooks/useAccess'
import { useSessionStore } from '../store/session'
import type { BotDomainPreset } from '../config/botPresets'
import { AgentStepBaseInfo } from './AgentStepBaseInfo'
import { AgentStepHarness } from './AgentStepHarness'
import { AgentStepKeys } from './AgentStepKeys'
import { AgentStepSources } from './AgentStepSources'
import { AgentStepTestChat } from './AgentStepTestChat'
import { StatusBadge } from './StatusBadge'
import { Button } from './ui/Button'
import { ConfirmDialog } from './ui/ConfirmDialog'
import { EmptyState } from './ui/EmptyState'
import { InlineAlert } from './ui/InlineAlert'
import { ListSearchBar, PaginationBar, useClientPagination } from './ui/PaginationBar'
import { SectionCard } from './ui/SectionCard'

const STEPS = [
  { id: 1 as const, label: '1. Thông tin cơ bản' },
  { id: 2 as const, label: '2. Dữ liệu đầu vào' },
  { id: 3 as const, label: '3. Harness & Kích hoạt' },
  { id: 4 as const, label: '4. Test Bot (Chat thử)' },
  { id: 5 as const, label: '5. Xuất API Key' },
]

type StudioStep = 1 | 2 | 3 | 4 | 5

export function AgentsStudioPanel({
  workspaceIdOverride,
  workspaceName,
  botIdOverride,
}: {
  workspaceIdOverride?: string
  workspaceName?: string
  botIdOverride?: string
} = {}) {
  const baseUrl = useSessionStore((s) => s.baseUrl)
  const token = useSessionStore((s) => s.token)
  const tenantHint = useSessionStore((s) => s.tenantHint)
  const workspaceHint = useSessionStore((s) => s.workspaceHint)
  const activeWorkspaceId = workspaceIdOverride || workspaceHint
  const cfg = useMemo(() => ({ baseUrl, token, tenantHint, workspaceHint: activeWorkspaceId }), [baseUrl, token, tenantHint, activeWorkspaceId])
  const qc = useQueryClient()
  const navigate = useNavigate()
  const [searchParams, setSearchParams] = useSearchParams()
  const canManage = useCan('agents.manage')

  const rawStep = Number(searchParams.get('step') || '1')
  const urlStep: StudioStep = rawStep >= 1 && rawStep <= 5 ? (rawStep as StudioStep) : 1

  const [view, setView] = useState<'list' | 'studio'>(botIdOverride ? 'studio' : 'list')
  const [step, setStepState] = useState<StudioStep>(urlStep)
  const [selectedId, setSelectedId] = useState<string | null>(botIdOverride || null)

  const setStep = (next: StudioStep) => {
    setStepState(next)
    if (botIdOverride) {
      setSearchParams({ step: String(next) }, { replace: true })
    }
  }
  const [search, setSearch] = useState('')
  const [typeFilter, setTypeFilter] = useState<'all' | AgentType>('all')

  const [newName, setNewName] = useState('')
  const [newType, setNewType] = useState<AgentType | ''>('')
  const [newDesc, setNewDesc] = useState('')
  const [newPrompt, setNewPrompt] = useState('')
  const [selectedPresetId, setSelectedPresetId] = useState<BotDomainPreset['id'] | ''>('')
  const [newHarness, setNewHarness] = useState<Partial<AgentHarnessConfig> | undefined>(undefined)

  const handleSelectPreset = (preset: BotDomainPreset) => {
    setSelectedPresetId(preset.id)
    setNewType(preset.agentType)
    if (!newDesc.trim()) setNewDesc(preset.description)
    setNewPrompt(preset.systemPrompt)
    setNewHarness(preset.harnessPatch)
  }

  const [editName, setEditName] = useState('')
  const [editDesc, setEditDesc] = useState('')
  const [editPrompt, setEditPrompt] = useState('')
  const [editCRUD, setEditCRUD] = useState<string[]>([])
  const [editStatus, setEditStatus] = useState<AgentRow['status']>('draft')
  const [editHarness, setEditHarness] = useState<AgentHarnessConfig | null>(null)
  const [feedback, setFeedback] = useState<string | null>(null)
  const [errorMsg, setErrorMsg] = useState<string | null>(null)
  const [pendingDeleteAgent, setPendingDeleteAgent] = useState<AgentRow | null>(null)

  useEffect(() => {
    if (!botIdOverride) {
      setView('list')
      setSelectedId(null)
      setStepState(1)
    } else {
      setView('studio')
      setSelectedId(botIdOverride)
      setStepState(urlStep)
    }
    setFeedback(null)
    setErrorMsg(null)
    setSearch('')
  }, [activeWorkspaceId, botIdOverride, urlStep])

  const agentsQuery = useQuery({
    queryKey: ['workspace-agents', activeWorkspaceId],
    queryFn: () => getWorkspaceAgents(cfg, activeWorkspaceId),
    enabled: Boolean(activeWorkspaceId),
  })

  const agents = agentsQuery.data?.agents ?? []
  const filteredAgents = useMemo(() => {
    const q = search.trim().toLowerCase()
    return agents.filter((a) => {
      if (typeFilter !== 'all' && a.agent_type !== typeFilter) return false
      if (!q) return true
      return (
        a.name.toLowerCase().includes(q) ||
        a.agent_id.toLowerCase().includes(q) ||
        a.owner_sub.toLowerCase().includes(q)
      )
    })
  }, [agents, search, typeFilter])
  const agentPager = useClientPagination(filteredAgents, 8)
  const callerCRUD = useMemo(() => new Set(agentsQuery.data?.caller_crud_rights ?? ['read']), [agentsQuery.data?.caller_crud_rights])
  const selectedAgent = useMemo(() => agents.find((a) => a.agent_id === selectedId) ?? null, [agents, selectedId])

  useEffect(() => {
    if (botIdOverride && selectedAgent && editName !== selectedAgent.name && editHarness === null) {
      setEditName(selectedAgent.name)
      setEditDesc(selectedAgent.description ?? '')
      setEditPrompt(selectedAgent.system_prompt ?? '')
      setEditCRUD(selectedAgent.crud_rights ?? ['read'])
      setEditStatus(selectedAgent.status)
      setEditHarness(selectedAgent.harness_config)
    }
  }, [botIdOverride, selectedAgent, editName, editHarness])

  function hydrateEditor(a: AgentRow) {
    setSelectedId(a.agent_id)
    setEditName(a.name)
    setEditDesc(a.description ?? '')
    setEditPrompt(a.system_prompt ?? '')
    setEditCRUD(a.crud_rights ?? ['read'])
    setEditStatus(a.status)
    setEditHarness(a.harness_config)
  }

  function backToList() {
    setErrorMsg(null)
    setFeedback(null)
    if (workspaceIdOverride && botIdOverride) {
      navigate(`/workspaces/${encodeURIComponent(activeWorkspaceId)}`)
      return
    }
    setView('list')
    setSelectedId(null)
  }

  function openCreateWizard() {
    setSelectedId(null)
    setNewName('')
    setNewType('')
    setNewDesc('')
    setNewPrompt('')
    setFeedback(null)
    setErrorMsg(null)
    setStepState(1)
    setView('studio')
  }

  function openEditStudio(a: AgentRow) {
    hydrateEditor(a)
    setFeedback(null)
    setErrorMsg(null)
    if (workspaceIdOverride) {
      navigate(`/workspaces/${encodeURIComponent(activeWorkspaceId)}/bots/${encodeURIComponent(a.agent_id)}`)
      return
    }
    setStepState(1)
    setView('studio')
  }

  const createMut = useMutation({
    mutationFn: () => {
      if (!newType) throw new Error('Vui lòng chọn loại Bot.')
      return createWorkspaceAgent(cfg, activeWorkspaceId, {
        name: newName.trim(),
        agent_type: newType,
        description: newDesc.trim() || undefined,
        system_prompt: newPrompt.trim() || undefined,
        harness_config: newHarness,
      })
    },
    onSuccess: (saved) => {
      setErrorMsg(null)
      setFeedback(`Đã tạo Bot "${saved.name}" (${saved.agent_id}) ở trạng thái nháp. Tiếp tục Bước 2 để nạp dữ liệu đầu vào.`)
      hydrateEditor(saved)
      void qc.invalidateQueries({ queryKey: ['workspace-agents', activeWorkspaceId] })
      if (workspaceIdOverride) {
        navigate(`/workspaces/${encodeURIComponent(activeWorkspaceId)}/bots/${encodeURIComponent(saved.agent_id)}?step=2`)
      } else {
        setStepState(2)
      }
    },
    onError: (err) => setErrorMsg(err instanceof Error ? err.message : 'Không thể tạo Bot.'),
  })

  const updateMut = useMutation({
    mutationFn: (overrideStatus?: AgentRow['status']) => {
      if (!selectedId) throw new Error('Chưa chọn Bot.')
      return updateWorkspaceAgent(cfg, activeWorkspaceId, selectedId, {
        name: editName.trim(),
        description: editDesc.trim(),
        system_prompt: editPrompt,
        crud_rights: editCRUD,
        harness_config: editHarness ?? undefined,
        status: overrideStatus ?? editStatus,
      })
    },
    onSuccess: (saved) => {
      setErrorMsg(null)
      hydrateEditor(saved)
      setFeedback(`Đã lưu Bot "${saved.name}" (trạng thái: ${saved.status}).`)
      void qc.invalidateQueries({ queryKey: ['workspace-agents', activeWorkspaceId] })
    },
    onError: (err) => setErrorMsg(err instanceof Error ? err.message : 'Không thể cập nhật Bot.'),
  })

  const deleteMut = useMutation({
    mutationFn: (agentId: string) => deleteWorkspaceAgent(cfg, activeWorkspaceId, agentId),
    onSuccess: (_, agentId) => {
      setErrorMsg(null)
      if (selectedId === agentId) {
        setSelectedId(null)
        setView('list')
      }
      setFeedback(`Đã xóa Bot "${agentId}".`)
      void qc.invalidateQueries({ queryKey: ['workspace-agents', activeWorkspaceId] })
    },
    onError: (err) => setErrorMsg(err instanceof Error ? err.message : 'Không thể xóa Bot.'),
  })

  if (!activeWorkspaceId) {
    return (
      <EmptyState
        icon={FolderKanban}
        title="Chưa có Workspace đang chọn"
        description="Mỗi Bot luôn thuộc về một Workspace cụ thể để cô lập dữ liệu và trần quyền CRUD. Hãy tạo hoặc chọn một Workspace để bắt đầu."
        action={
          <Button variant="primary" onClick={() => navigate('/workspaces')}>
            Đi tới danh sách Workspaces
            <ArrowRight className="w-3.5 h-3.5" />
          </Button>
        }
      />
    )
  }

  if (view === 'list') {
    return (
      <>
      <SectionCard
        title={workspaceName ? `Danh sách Bot — ${workspaceName}` : 'Danh sách Bot'}
        description="Mỗi Bot có quy trình 5 bước: Thông tin cơ bản → Dữ liệu đầu vào → Harness & Kích hoạt → Test Bot → Xuất API Key."
        actions={
          canManage ? (
            <Button variant="brand" onClick={openCreateWizard}>
              <Plus className="w-3.5 h-3.5" />
              Tạo Bot mới
            </Button>
          ) : undefined
        }
      >
        <div className="space-y-3">
          {errorMsg && <InlineAlert tone="danger">{errorMsg}</InlineAlert>}
          {feedback && <InlineAlert tone="success">{feedback}</InlineAlert>}
          {agents.length > 0 && (
            <ListSearchBar
              value={search}
              onChange={(v) => {
                setSearch(v)
                agentPager.resetPage()
              }}
              placeholder="Tìm Bot theo tên, mã hoặc chủ sở hữu..."
              right={
                <div className="flex items-center gap-1 rounded-control border border-line bg-surface p-0.5 text-xs">
                  {(
                    [
                      { key: 'all', label: 'Tất cả' },
                      { key: 'rag_chatbot', label: 'Tài liệu (Full-Text)' },
                      { key: 'db_analyst', label: 'DB Analyst' },
                    ] as const
                  ).map((item) => (
                    <button
                      key={item.key}
                      type="button"
                      onClick={() => {
                        setTypeFilter(item.key)
                        agentPager.resetPage()
                      }}
                      className={`rounded px-2.5 py-1 font-medium transition-colors cursor-pointer ${
                        typeFilter === item.key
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
          )}
          {agents.length === 0 ? (
            <EmptyState
              icon={Bot}
              title="Chưa có Bot nào trong Workspace này"
              description="Bấm Tạo Bot mới để khởi tạo Bot tư vấn tri thức (Full Payload Caching) theo quy trình 4 bước."
              action={
                canManage ? (
                  <Button variant="brand" onClick={openCreateWizard}>
                    <Plus className="w-3.5 h-3.5" />
                    Tạo Bot đầu tiên
                  </Button>
                ) : undefined
              }
            />
          ) : filteredAgents.length === 0 ? (
            <p className="py-6 text-center text-xs text-ink-subtle">Không tìm thấy Bot nào khớp với bộ lọc hiện tại.</p>
          ) : (
            <div className="space-y-3">
              <div className="divide-y divide-line -mx-5 sm:-mx-6 border-t border-line">
                {agentPager.pageItems.map((a) => (
                  <div
                    key={a.agent_id}
                    onClick={() => openEditStudio(a)}
                    className="group px-5 sm:px-6 py-3.5 flex flex-wrap items-center justify-between gap-3 hover:bg-surface-muted/50 transition-colors cursor-pointer"
                  >
                    <div className="space-y-1 min-w-0">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="text-sm font-semibold text-ink group-hover:text-accent transition-colors">{a.name}</span>
                        <StatusBadge tone="info">{a.agent_type === 'rag_chatbot' ? 'Hỏi đáp tài liệu' : 'Phân tích DB'}</StatusBadge>
                        <StatusBadge tone={a.status === 'active' ? 'success' : a.status === 'draft' ? 'warning' : 'neutral'}>{a.status}</StatusBadge>
                      </div>
                      {a.description && <p className="text-xs text-ink-muted line-clamp-1">{a.description}</p>}
                    </div>
                    <div className="flex items-center gap-2 shrink-0" onClick={(e) => e.stopPropagation()}>
                      <Button variant="secondary" size="sm" onClick={() => openEditStudio(a)}>
                        <Pencil className="w-3.5 h-3.5" />
                        Cấu hình
                      </Button>
                      {canManage && (
                        <Button variant="ghost" size="sm" disabled={deleteMut.isPending} onClick={() => setPendingDeleteAgent(a)}>
                          <Trash2 className="w-3.5 h-3.5 text-danger" />
                        </Button>
                      )}
                    </div>
                  </div>
                ))}
              </div>
              <PaginationBar
                page={agentPager.page}
                totalPages={agentPager.totalPages}
                totalItems={agentPager.totalItems}
                startIndex={agentPager.startIndex}
                endIndex={agentPager.endIndex}
                onPageChange={agentPager.setPage}
              />
            </div>
          )}
        </div>
      </SectionCard>
      <ConfirmDialog
        open={Boolean(pendingDeleteAgent)}
        title={`Xóa Bot "${pendingDeleteAgent?.name ?? ''}"?`}
        description="Toàn bộ nguồn dữ liệu gắn trên Bot này sẽ bị xóa vĩnh viễn và không thể hoàn tác."
        confirmLabel="Xóa Bot"
        loading={deleteMut.isPending}
        onCancel={() => setPendingDeleteAgent(null)}
        onConfirm={() => {
          if (pendingDeleteAgent) {
            deleteMut.mutate(pendingDeleteAgent.agent_id, { onSettled: () => setPendingDeleteAgent(null) })
          }
        }}
      />
      </>
    )
  }

  const isCreating = !selectedAgent

  return (
    <SectionCard
      title={isCreating ? `Tạo Bot mới${workspaceName ? ` — ${workspaceName}` : ''}` : `Cấu hình Bot: ${selectedAgent.name}`}
      description={isCreating ? 'Hoàn tất Bước 1 để tạo bản nháp Bot trong hệ thống, sau đó mở khóa Bước 2–5.' : 'Bấm chuyển tự do giữa 5 bước để cập nhật cấu hình, nạp tài liệu và test chat trực tiếp.'}
      actions={
        <Button variant="ghost" onClick={backToList}>
          <ArrowLeft className="w-3.5 h-3.5" />
          Quay lại danh sách
        </Button>
      }
    >
      <div className="space-y-4">
        <div className="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-5 gap-2">
          {STEPS.map((st) => {
            const locked = isCreating && st.id > 1
            const current = step === st.id
            const completed = !isCreating && st.id < step
            return (
              <button
                key={st.id}
                type="button"
                disabled={locked}
                onClick={() => !locked && setStep(st.id)}
                className={`flex items-center justify-between gap-1.5 px-3 py-2.5 rounded-control border text-xs font-medium text-left transition-colors cursor-pointer ${
                  current
                    ? 'bg-accent-soft border-accent/40 text-accent shadow-sm'
                    : locked
                      ? 'bg-surface-muted border-line text-ink-subtle opacity-55 cursor-not-allowed'
                      : 'bg-surface border-line text-ink-muted hover:bg-surface-muted hover:text-ink'
                }`}
              >
                <span className="truncate">{st.label}</span>
                {completed && <Check className="w-3.5 h-3.5 text-ok shrink-0" />}
              </button>
            )
          })}
        </div>

        {errorMsg && <InlineAlert tone="danger">{errorMsg}</InlineAlert>}
        {feedback && <InlineAlert tone="success">{feedback}</InlineAlert>}

        {step === 1 && (
          <AgentStepBaseInfo
            cfg={cfg}
            workspaceId={activeWorkspaceId}
            selectedAgent={selectedAgent}
            canManage={canManage}
            isPending={createMut.isPending || updateMut.isPending}
            newName={newName}
            newType={newType}
            newDesc={newDesc}
            newPrompt={newPrompt}
            selectedPresetId={selectedPresetId}
            onSelectPreset={handleSelectPreset}
            onNewName={setNewName}
            onNewType={setNewType}
            onNewDesc={setNewDesc}
            onNewPrompt={setNewPrompt}
            onCreate={() => createMut.mutate()}
            editName={editName}
            editDesc={editDesc}
            editPrompt={editPrompt}
            onEditName={setEditName}
            onEditDesc={setEditDesc}
            onEditPrompt={setEditPrompt}
            onSaveEdit={() => updateMut.mutate(undefined)}
            onNextStep={() => setStep(2)}
          />
        )}

        {step === 2 && selectedAgent && (
          <div className="space-y-4">
            <AgentStepSources cfg={cfg} workspaceId={activeWorkspaceId} agent={selectedAgent} canManage={canManage} />
            <div className="flex items-center justify-between pt-2 border-t border-line">
              <Button variant="ghost" onClick={() => setStep(1)}>
                <ArrowLeft className="w-3.5 h-3.5" />
                Quay lại Bước 1
              </Button>
              <Button variant="primary" onClick={() => setStep(3)}>
                Tiếp tục Bước 3 (Harness)
                <ArrowRight className="w-3.5 h-3.5" />
              </Button>
            </div>
          </div>
        )}

        {step === 3 && selectedAgent && editHarness && (
          <AgentStepHarness
            cfg={cfg}
            agent={selectedAgent}
            canManage={canManage}
            isPending={updateMut.isPending}
            callerCRUD={callerCRUD}
            editCRUD={editCRUD}
            editStatus={editStatus}
            editHarness={editHarness}
            onToggleCRUD={(code) => {
              if (!callerCRUD.has(code)) return
              setEditCRUD((prev) => (prev.includes(code) ? prev.filter((x) => x !== code) : [...prev, code]))
            }}
            onChangeStatus={setEditStatus}
            onChangeHarness={setEditHarness}
            onSave={(override) => updateMut.mutate(override)}
            onPrevStep={() => setStep(2)}
            onNextStep={() => setStep(4)}
          />
        )}

        {step === 4 && selectedAgent && (
          <AgentStepTestChat
            cfg={cfg}
            workspaceId={activeWorkspaceId}
            agent={selectedAgent}
            onPrevStep={() => setStep(3)}
            onNextStep={() => setStep(5)}
          />
        )}

        {step === 5 && selectedAgent && (
          <div className="space-y-4">
            <AgentStepKeys cfg={cfg} workspaceId={activeWorkspaceId} agent={selectedAgent} canManage={canManage} />
            <div className="flex items-center justify-between pt-2 border-t border-line">
              <Button variant="ghost" onClick={() => setStep(4)}>
                <ArrowLeft className="w-3.5 h-3.5" />
                Quay lại Bước 4 (Test Bot)
              </Button>
              <Button variant="primary" onClick={backToList}>
                Hoàn tất & Về danh sách Bot
              </Button>
            </div>
          </div>
        )}
      </div>
    </SectionCard>
  )
}
