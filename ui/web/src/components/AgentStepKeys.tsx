import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Copy, KeyRound, Plus, Trash2 } from 'lucide-react'
import { createScopedAgentKey, getScopedAgentKeys, revokeScopedAgentKey } from '../api/agents'
import type { ClientConfig } from '../api/http'
import type { AgentRow, CreatedScopedAgentKey, ScopedAgentKeyMeta } from '../api/types'
import { StatusBadge } from './StatusBadge'
import { Button } from './ui/Button'
import { ConfirmDialog } from './ui/ConfirmDialog'
import { EmptyState } from './ui/EmptyState'
import { InlineAlert } from './ui/InlineAlert'

interface AgentStepKeysProps {
  cfg: ClientConfig
  workspaceId: string
  agent: AgentRow
  canManage: boolean
}

const INPUT_CLS =
  'w-full rounded-control border border-line bg-surface-muted px-3 py-1.5 text-xs text-ink focus:border-ink focus:bg-surface focus:outline-none'

const CRUD_LABELS: Record<string, string> = {
  read: 'Đọc',
  create: 'Thêm',
  update: 'Sửa',
  delete: 'Xóa',
  export: 'Xuất',
}

export function AgentStepKeys({ cfg, workspaceId, agent, canManage }: AgentStepKeysProps) {
  const qc = useQueryClient()
  const [name, setName] = useState('')
  const [scopes, setScopes] = useState<string[]>([])
  const [createdKey, setCreatedKey] = useState<CreatedScopedAgentKey | null>(null)
  const [pendingRevoke, setPendingRevoke] = useState<ScopedAgentKeyMeta | null>(null)
  const [copied, setCopied] = useState(false)
  const [errorMsg, setErrorMsg] = useState<string | null>(null)

  const keysQuery = useQuery({
    queryKey: ['agent-scoped-keys', workspaceId, agent.agent_id],
    queryFn: () => getScopedAgentKeys(cfg, workspaceId, agent.agent_id),
  })

  const createMut = useMutation({
    mutationFn: () => createScopedAgentKey(cfg, workspaceId, agent.agent_id, { name: name.trim(), scopes }),
    onSuccess: (created) => {
      setErrorMsg(null)
      setCreatedKey(created)
      setName('')
      setCopied(false)
      void qc.invalidateQueries({ queryKey: ['agent-scoped-keys', workspaceId, agent.agent_id] })
    },
    onError: (err) => setErrorMsg(err instanceof Error ? err.message : 'Không thể xuất API Key cho Bot.'),
  })

  const revokeMut = useMutation({
    mutationFn: (keyId: string) => revokeScopedAgentKey(cfg, workspaceId, agent.agent_id, keyId),
    onSuccess: () => {
      setErrorMsg(null)
      void qc.invalidateQueries({ queryKey: ['agent-scoped-keys', workspaceId, agent.agent_id] })
    },
    onError: (err) => setErrorMsg(err instanceof Error ? err.message : 'Không thể thu hồi API Key.'),
  })

  function toggleScope(right: string) {
    if (!agent.crud_rights.includes(right)) return
    setScopes((prev) => (prev.includes(right) ? prev.filter((x) => x !== right) : [...prev, right]))
  }

  function copyText(text: string) {
    void navigator.clipboard.writeText(text)
    setCopied(true)
    setTimeout(() => setCopied(false), 1800)
  }

  const keys = keysQuery.data?.keys ?? []
  const baseUrl = cfg.baseUrl || window.location.origin
  const sampleCurl = `curl -X POST "${baseUrl}/v1/ask" \\\n  -H "Authorization: Bearer ${createdKey?.api_key ?? 'eais_ak_...'}" \\\n  -H "X-Workspace-Hint: ${workspaceId}" \\\n  -H "X-Agent-Hint: ${agent.agent_id}" \\\n  -H "Content-Type: application/json" \\\n  -d '{"conversation_id": "conv-1", "message_id": "msg-1", "text": "Xin chào"}'`

  return (
    <div className="space-y-4">
      <div className="rounded-control bg-surface-muted border border-line px-3.5 py-2.5 text-xs text-ink-muted">
        API Key gắn cứng vào <span className="font-mono text-ink">{workspaceId} / {agent.agent_id}</span>. Quyền của Key luôn bị khóa trần không vượt quá quyền CRUD của Bot (
        <span className="font-mono text-ink">{agent.crud_rights.join(', ')}</span>) và quyền hiện tại của chủ Bot.
      </div>

      {errorMsg && <InlineAlert tone="danger">{errorMsg}</InlineAlert>}

      {createdKey && (
        <div className="rounded-card border border-ok/30 bg-ok-soft p-4 space-y-2.5">
          <div className="flex items-center justify-between gap-2">
            <p className="text-xs font-semibold text-ok">
              API Key mới đã được tạo — chỉ hiển thị 1 lần duy nhất, hãy lưu lại ngay!
            </p>
            <Button variant="secondary" onClick={() => copyText(createdKey.api_key)}>
              <Copy className="w-3.5 h-3.5" />
              {copied ? 'Đã copy' : 'Copy Key'}
            </Button>
          </div>
          <code className="block rounded-control bg-surface border border-line px-3 py-2 text-xs font-mono break-all text-ink">
            {createdKey.api_key}
          </code>
        </div>
      )}

      {canManage && (
        <div className="rounded-card border border-line bg-surface p-4 space-y-3">
          <p className="text-xs font-semibold uppercase tracking-wide text-ink-subtle">Xuất API Key mới cho Bot</p>
          <div className="grid grid-cols-1 md:grid-cols-2 gap-3 items-end">
            <label className="space-y-1 text-xs text-ink-muted">
              <span>Tên gợi nhớ (vd: Webchat CSKH, Zalo OA)</span>
              <input className={INPUT_CLS} value={name} onChange={(e) => setName(e.target.value)} placeholder="vd: Kênh Webchat nội bộ" />
            </label>
            <div className="space-y-1 text-xs text-ink-muted">
              <span>Phạm vi quyền của Key (≤ quyền của Bot)</span>
              <div className="flex flex-wrap gap-1.5">
                {agent.crud_rights.map((r) => {
                  const active = scopes.includes(r)
                  return (
                    <button
                      key={r}
                      type="button"
                      onClick={() => toggleScope(r)}
                      className={`px-2.5 py-1.5 rounded-control text-xs border transition-colors ${
                        active
                          ? 'bg-accent-soft text-accent border-accent/30 font-medium'
                          : 'bg-surface-muted text-ink-muted border-line'
                      }`}
                    >
                      {CRUD_LABELS[r] ?? r}
                    </button>
                  )
                })}
              </div>
            </div>
          </div>
          <div className="flex justify-end">
            <Button
              variant="primary"
              disabled={createMut.isPending || !name.trim() || scopes.length === 0}
              onClick={() => createMut.mutate()}
            >
              <Plus className="w-3.5 h-3.5" />
              {createMut.isPending ? 'Đang tạo...' : 'Tạo API Key'}
            </Button>
          </div>
        </div>
      )}

      <div className="rounded-card border border-line bg-surface-muted p-3.5 space-y-2">
        <div className="flex items-center justify-between">
          <span className="text-xs font-semibold text-ink-muted">Lệnh gọi tích hợp nhanh (cURL)</span>
          <Button variant="ghost" onClick={() => copyText(sampleCurl)}>
            <Copy className="w-3.5 h-3.5" />
            Copy cURL
          </Button>
        </div>
        <pre className="text-xs font-mono text-ink overflow-x-auto whitespace-pre-wrap">{sampleCurl}</pre>
      </div>

      <div className="space-y-2">
        <p className="text-xs font-semibold uppercase tracking-wide text-ink-subtle">Danh sách API Key của Bot ({keys.length})</p>
        {keys.length === 0 ? (
          <EmptyState
            icon={KeyRound}
            title="Chưa xuất API Key nào"
            description="Tạo khóa API để kết nối con Bot này vào Webchat, Zalo, CRM hoặc ứng dụng nội bộ."
          />
        ) : (
          <div className="divide-y divide-line rounded-card border border-line bg-surface max-h-72 overflow-y-auto">
            {keys.map((k) => (
              <div key={k.id} className="p-3.5 flex flex-wrap items-center justify-between gap-3">
                <div className="space-y-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="text-sm font-medium text-ink">{k.name}</span>
                    <span className="text-xs font-mono text-ink-subtle">{k.key_prefix}***</span>
                    <StatusBadge tone={k.revoked_at ? 'danger' : 'success'}>
                      {k.revoked_at ? 'Đã thu hồi' : 'Đang hoạt động'}
                    </StatusBadge>
                  </div>
                  <p className="text-xs text-ink-muted">
                    Quyền: <span className="font-mono">{k.scopes.join(', ')}</span> · Chủ khóa: <span className="font-mono">{k.owner_sub}</span>
                  </p>
                </div>
                {canManage && !k.revoked_at && (
                  <Button variant="ghost" disabled={revokeMut.isPending} onClick={() => setPendingRevoke(k)}>
                    <Trash2 className="w-3.5 h-3.5 text-danger" />
                    Thu hồi
                  </Button>
                )}
              </div>
            ))}
          </div>
        )}
      </div>

      <ConfirmDialog
        open={Boolean(pendingRevoke)}
        title={`Thu hồi API Key "${pendingRevoke?.name ?? ''}"?`}
        description="Các kênh đang dùng khóa này sẽ ngừng hoạt động ngay lập tức và không thể khôi phục."
        confirmLabel="Thu hồi khóa"
        loading={revokeMut.isPending}
        onCancel={() => setPendingRevoke(null)}
        onConfirm={() => {
          if (pendingRevoke) {
            revokeMut.mutate(pendingRevoke.id, { onSettled: () => setPendingRevoke(null) })
          }
        }}
      />
    </div>
  )
}
