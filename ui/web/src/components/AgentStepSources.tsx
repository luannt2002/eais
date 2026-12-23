import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Database, Plug, Trash2 } from 'lucide-react'
import { deleteAgentSource, getAgentSources } from '../api/agents'
import type { ClientConfig } from '../api/http'
import type { AgentRow, DataSourceRow } from '../api/types'
import { AgentSourceDbForm } from './AgentSourceDbForm'
import { AgentSourceRagForm } from './AgentSourceRagForm'
import { StatusBadge } from './StatusBadge'
import { Button } from './ui/Button'
import { ConfirmDialog } from './ui/ConfirmDialog'
import { EmptyState } from './ui/EmptyState'
import { InlineAlert } from './ui/InlineAlert'

interface AgentStepSourcesProps {
  cfg: ClientConfig
  workspaceId: string
  agent: AgentRow
  canManage: boolean
}

function formatDbSummary(src: DataSourceRow): string {
  const cfg = src.config ?? {}
  const target = typeof cfg.db_target === 'string' ? cfg.db_target : ''
  const tables = Array.isArray(cfg.allowed_tables) ? cfg.allowed_tables.length : 0
  return [target ? `Đích: ${target}` : '', `${tables} bảng được phép đọc`].filter(Boolean).join(' · ')
}

export function AgentStepSources({ cfg, workspaceId, agent, canManage }: AgentStepSourcesProps) {
  const qc = useQueryClient()
  const isDB = agent.agent_type === 'db_analyst'
  const [editingSource, setEditingSource] = useState<DataSourceRow | null>(null)
  const [pendingDeleteSrc, setPendingDeleteSrc] = useState<DataSourceRow | null>(null)
  const [feedback, setFeedback] = useState<string | null>(null)
  const [errorMsg, setErrorMsg] = useState<string | null>(null)

  const sourcesQuery = useQuery({
    queryKey: ['agent-sources', workspaceId, agent.agent_id],
    queryFn: () => getAgentSources(cfg, workspaceId, agent.agent_id),
    enabled: isDB,
  })

  const deleteMut = useMutation({
    mutationFn: (sid: string) => deleteAgentSource(cfg, workspaceId, agent.agent_id, sid),
    onSuccess: (res) => {
      setErrorMsg(null)
      setFeedback(
        res.demoted_to_draft
          ? 'Đã gỡ nguồn dữ liệu cuối cùng — Bot tự động chuyển về trạng thái nháp (draft).'
          : 'Đã gỡ nguồn dữ liệu khỏi Bot.',
      )
      void qc.invalidateQueries({ queryKey: ['agent-sources', workspaceId, agent.agent_id] })
      if (res.demoted_to_draft) {
        void qc.invalidateQueries({ queryKey: ['workspace-agents', workspaceId] })
      }
    },
    onError: (err) => setErrorMsg(err instanceof Error ? err.message : 'Không thể gỡ nguồn dữ liệu.'),
  })

  if (!isDB) {
    return (
      <div className="space-y-4">
        {errorMsg && <InlineAlert tone="danger">{errorMsg}</InlineAlert>}
        {feedback && <InlineAlert tone="success">{feedback}</InlineAlert>}
        <AgentSourceRagForm
          cfg={cfg}
          workspaceId={workspaceId}
          agentId={agent.agent_id}
          agentName={agent.name}
          agentHarness={agent.harness_config}
          canManage={canManage}
          onFeedback={(msg) => {
            setErrorMsg(null)
            setFeedback(msg)
          }}
          onError={setErrorMsg}
        />
      </div>
    )
  }

  const sources = sourcesQuery.data?.sources ?? []

  return (
    <div className="space-y-4">
      <div className="rounded-control bg-surface-muted border border-line px-3.5 py-2.5 text-xs text-ink-muted">
        Bot <span className="font-mono font-medium text-ink">db_analyst</span>: nhập thông tin kết nối PostgreSQL (chỉ đọc, không phải superuser), bấm{' '}
        <strong className="text-ink">Test kết nối &amp; Tải danh sách bảng</strong>, tick chọn bảng được phép đọc rồi lưu (mã hóa AES-GCM).
      </div>

      {errorMsg && <InlineAlert tone="danger">{errorMsg}</InlineAlert>}
      {feedback && <InlineAlert tone="success">{feedback}</InlineAlert>}

      {canManage && (
        <AgentSourceDbForm
          cfg={cfg}
          workspaceId={workspaceId}
          agentId={agent.agent_id}
          editingSource={editingSource}
          onClearEditing={() => setEditingSource(null)}
          onFeedback={(msg) => {
            setErrorMsg(null)
            setFeedback(msg)
          }}
          onError={setErrorMsg}
        />
      )}

      <div className="space-y-2">
        <p className="text-xs font-semibold uppercase tracking-wide text-ink-subtle">
          Kết nối Database đã gắn trên Bot ({sources.length})
        </p>
        {sources.length === 0 ? (
          <EmptyState
            icon={Database}
            title="Chưa có kết nối Database nào"
            description="Hãy cấu hình kết nối Database chỉ đọc ở trên trước khi kích hoạt Bot."
          />
        ) : (
          <div className="divide-y divide-line rounded-card border border-line bg-surface max-h-72 overflow-y-auto">
            {sources.map((src) => (
              <div key={src.source_id} className="p-3.5 flex flex-wrap items-center justify-between gap-3">
                <div className="space-y-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <Database className="w-3.5 h-3.5 text-accent" />
                    <span className="text-sm font-medium text-ink">{src.name}</span>
                    <span className="text-xs font-mono text-ink-subtle">{src.source_id}</span>
                    {src.engine && <StatusBadge tone="info">{src.engine}</StatusBadge>}
                    {src.has_secret && <StatusBadge tone="success">Vault Encrypted</StatusBadge>}
                  </div>
                  {formatDbSummary(src) && <p className="text-xs text-ink-muted">{formatDbSummary(src)}</p>}
                </div>
                {canManage && (
                  <div className="flex items-center gap-1.5">
                    {src.has_secret && (
                      <Button variant="secondary" onClick={() => setEditingSource(src)}>
                        <Plug className="w-3.5 h-3.5" />
                        Chỉnh bảng
                      </Button>
                    )}
                    <Button variant="ghost" disabled={deleteMut.isPending} onClick={() => setPendingDeleteSrc(src)}>
                      <Trash2 className="w-3.5 h-3.5 text-danger" />
                      Gỡ
                    </Button>
                  </div>
                )}
              </div>
            ))}
          </div>
        )}
      </div>

      <ConfirmDialog
        open={Boolean(pendingDeleteSrc)}
        title={`Gỡ nguồn "${pendingDeleteSrc?.name ?? ''}"?`}
        description="Nếu đây là nguồn dữ liệu cuối cùng của Bot đang hoạt động, Bot sẽ tự động chuyển về trạng thái nháp (draft)."
        confirmLabel="Gỡ nguồn"
        loading={deleteMut.isPending}
        onCancel={() => setPendingDeleteSrc(null)}
        onConfirm={() => {
          if (pendingDeleteSrc) {
            deleteMut.mutate(pendingDeleteSrc.source_id, { onSettled: () => setPendingDeleteSrc(null) })
          }
        }}
      />
    </div>
  )
}
