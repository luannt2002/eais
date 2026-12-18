import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Database, FileText, Globe, Plug, Trash2 } from 'lucide-react'
import { deleteAgentSource, getAgentSources } from '../api/agents'
import type { ClientConfig } from '../api/http'
import type { AgentRow, DataSourceRow, DataSourceType } from '../api/types'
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

function sourceIcon(st: DataSourceType) {
  if (st === 'database') return <Database className="w-3.5 h-3.5 text-accent" />
  if (st === 'url') return <Globe className="w-3.5 h-3.5 text-accent" />
  return <FileText className="w-3.5 h-3.5 text-accent" />
}

function formatSourceSummary(src: DataSourceRow): string {
  const cfg = src.config ?? {}
  if (src.source_type === 'database') {
    const target = typeof cfg.db_target === 'string' ? cfg.db_target : ''
    const tables = Array.isArray(cfg.allowed_tables) ? cfg.allowed_tables.length : 0
    return [target ? `Đích: ${target}` : '', `${tables} bảng được phép đọc`].filter(Boolean).join(' · ')
  }
  if (src.source_type === 'url') {
    return typeof cfg.url === 'string' ? cfg.url : ''
  }
  const docs = Array.isArray(cfg.document_ids) ? cfg.document_ids.length : 0
  return `${docs} tài liệu đã gắn`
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
  })

  const deleteMut = useMutation({
    mutationFn: (sid: string) => deleteAgentSource(cfg, workspaceId, agent.agent_id, sid),
    onSuccess: (res) => {
      setErrorMsg(null)
      setFeedback(
        res.demoted_to_draft
          ? 'Đã gỡ nguồn dữ liệu cuối cùng — Bot tự động chuyển về trạng thái nháp (draft) để đảm bảo an toàn.'
          : 'Đã gỡ nguồn dữ liệu khỏi Bot.',
      )
      void qc.invalidateQueries({ queryKey: ['agent-sources', workspaceId, agent.agent_id] })
      if (res.demoted_to_draft) {
        void qc.invalidateQueries({ queryKey: ['workspace-agents', workspaceId] })
      }
    },
    onError: (err) => setErrorMsg(err instanceof Error ? err.message : 'Không thể gỡ nguồn dữ liệu.'),
  })

  const sources = sourcesQuery.data?.sources ?? []

  return (
    <div className="space-y-4">
      <div className="rounded-control bg-surface-muted border border-line px-3.5 py-2.5 text-xs text-ink-muted">
        {isDB ? (
          <>
            Bot <span className="font-mono font-medium text-ink">db_analyst</span>: nhập thông tin kết nối PostgreSQL (chỉ đọc, không phải superuser), bấm{' '}
            <strong className="text-ink">Test kết nối &amp; Tải danh sách bảng</strong>, tick chọn bảng được phép đọc rồi lưu (mã hóa AES-GCM).
          </>
        ) : (
          <>
            Bot <span className="font-mono font-medium text-ink">rag_chatbot</span>: tải lên tài liệu PDF/DOCX/XLSX trực tiếp, tick chọn tài liệu đã nạp hoặc gắn đường dẫn URL công khai.
          </>
        )}
      </div>

      {errorMsg && <InlineAlert tone="danger">{errorMsg}</InlineAlert>}
      {feedback && <InlineAlert tone="success">{feedback}</InlineAlert>}

      {canManage && !isDB && (
        <AgentSourceRagForm
          cfg={cfg}
          workspaceId={workspaceId}
          agentId={agent.agent_id}
          onFeedback={(msg) => {
            setErrorMsg(null)
            setFeedback(msg)
          }}
          onError={setErrorMsg}
        />
      )}

      {canManage && isDB && (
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
          Nguồn đã gắn trên Bot ({sources.length})
        </p>
        {sources.length === 0 ? (
          <EmptyState
            icon={Database}
            title="Chưa có nguồn dữ liệu nào"
            description="Bạn có thể bấm Tiếp tục để lưu nháp, nhưng cần gắn ít nhất 1 nguồn trước khi kích hoạt Bot ở Bước 3."
          />
        ) : (
          <div className="divide-y divide-line rounded-card border border-line bg-surface max-h-72 overflow-y-auto">
            {sources.map((src) => (
              <div key={src.source_id} className="p-3.5 flex flex-wrap items-center justify-between gap-3">
                <div className="space-y-1">
                  <div className="flex flex-wrap items-center gap-2">
                    {sourceIcon(src.source_type)}
                    <span className="text-sm font-medium text-ink">{src.name}</span>
                    <span className="text-xs font-mono text-ink-subtle">{src.source_id}</span>
                    <StatusBadge tone="neutral">{src.source_type}</StatusBadge>
                    {src.engine && <StatusBadge tone="info">{src.engine}</StatusBadge>}
                    {src.has_secret && <StatusBadge tone="success">Vault Encrypted</StatusBadge>}
                  </div>
                  {formatSourceSummary(src) && (
                    <p className="text-xs text-ink-muted">{formatSourceSummary(src)}</p>
                  )}
                </div>
                {canManage && (
                  <div className="flex items-center gap-1.5">
                    {src.source_type === 'database' && src.has_secret && (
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
