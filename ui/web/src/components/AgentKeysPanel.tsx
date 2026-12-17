import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Check, Copy, Database, KeyRound, Loader2, Plus, ShieldOff } from 'lucide-react'
import { useMemo, useState } from 'react'
import { ApiError, deleteAgentKey, getAgentKeys, postCreateAgentKey, type AgentKeyMeta } from '../api/client'
import { useIsAdmin } from '../hooks/useIsAdmin'
import { useSessionStore } from '../store/session'
import { StatusBadge } from './StatusBadge'
import { Button } from './ui/Button'
import { EmptyState } from './ui/EmptyState'
import { Modal } from './ui/Modal'
import { SectionCard } from './ui/SectionCard'

type CrudKey = 'read' | 'create' | 'update'

const CRUD_OPTIONS: {
  key: CrudKey
  label: string
  desc: string
  scopes: string[]
}[] = [
  {
    key: 'read',
    label: 'Đọc (Read)',
    desc: 'Tra cứu tài liệu, số liệu & đọc dữ liệu DB',
    scopes: ['knowledge.read', 'documents.read', 'metrics.read', 'sql.read'],
  },
  {
    key: 'create',
    label: 'Thêm (Create)',
    desc: 'Nạp tài liệu mới, tạo phiếu hoặc thêm bản ghi',
    scopes: ['documents.create', 'tickets.create', 'sql.create'],
  },
  {
    key: 'update',
    label: 'Sửa (Update · 4 mắt)',
    desc: 'Gửi yêu cầu cập nhật dữ liệu (luôn qua duyệt 4 mắt)',
    scopes: ['documents.update', 'sql.update', 'sql.write'],
  },
]

function summarizeCrudLabels(scopes: string[]): string[] {
  const labels: string[] = []
  if (scopes.some((s) => s.endsWith('.read') || s === 'read')) labels.push('Đọc')
  if (scopes.some((s) => s.endsWith('.create') || s === 'create')) labels.push('Thêm')
  if (scopes.some((s) => s.endsWith('.update') || s === 'update')) labels.push('Sửa')
  if (scopes.some((s) => s.endsWith('.delete') || s === 'delete')) labels.push('Xóa')
  return labels.length > 0 ? labels : scopes
}

export function AgentKeysPanel() {
  const { baseUrl, token, tenantHint } = useSessionStore()
  const qc = useQueryClient()
  const isAdmin = useIsAdmin()
  const [createOpen, setCreateOpen] = useState(false)
  const [name, setName] = useState('')
  const [selectedCrud, setSelectedCrud] = useState<CrudKey[]>(['read'])
  const [createdKey, setCreatedKey] = useState('')
  const [copied, setCopied] = useState(false)
  const [onlyActive, setOnlyActive] = useState(false)
  const [revokeTarget, setRevokeTarget] = useState<AgentKeyMeta | null>(null)

  const keysQuery = useQuery({
    queryKey: ['agent-keys', baseUrl, token, tenantHint],
    queryFn: () => getAgentKeys({ baseUrl, token, tenantHint }),
    enabled: token.trim().length > 0 && isAdmin,
  })

  const effectiveScopes = useMemo(() => {
    const out: string[] = []
    for (const opt of CRUD_OPTIONS) {
      if (selectedCrud.includes(opt.key)) {
        out.push(...opt.scopes)
      }
    }
    return Array.from(new Set(out))
  }, [selectedCrud])

  const createMutation = useMutation({
    mutationFn: () =>
      postCreateAgentKey({ baseUrl, token, tenantHint }, { name: name.trim(), scopes: effectiveScopes }),
    onSuccess: (res) => {
      setName('')
      setSelectedCrud(['read'])
      setCreatedKey(res.api_key)
      setCopied(false)
      setCreateOpen(false)
      void qc.invalidateQueries({ queryKey: ['agent-keys'] })
      void qc.invalidateQueries({ queryKey: ['audit-chain'] })
    },
  })

  const revokeMutation = useMutation({
    mutationFn: (id: string) => deleteAgentKey({ baseUrl, token, tenantHint }, id),
    onSuccess: () => {
      setRevokeTarget(null)
      void qc.invalidateQueries({ queryKey: ['agent-keys'] })
      void qc.invalidateQueries({ queryKey: ['audit-chain'] })
    },
  })

  const handleCopy = async () => {
    if (!createdKey) return
    try {
      await navigator.clipboard.writeText(createdKey)
      setCopied(true)
      setTimeout(() => setCopied(false), 1800)
    } catch {
      // ignore clipboard errors
    }
  }

  const toggleCrud = (key: CrudKey) => {
    setSelectedCrud((prev) =>
      prev.includes(key) ? prev.filter((k) => k !== key) : [...prev, key],
    )
  }

  const keys = keysQuery.data?.keys ?? []
  const filteredKeys = useMemo(
    () => (onlyActive ? keys.filter((k) => !k.revoked_at) : keys),
    [keys, onlyActive],
  )

  if (!isAdmin) {
    return (
      <SectionCard title="Khóa API dài hạn cho AI Agent" icon={KeyRound}>
        <p className="text-xs text-ink-muted">
          Khu vực này chỉ dành cho quản trị viên toàn phạm vi.
        </p>
      </SectionCard>
    )
  }

  return (
    <SectionCard
      title="Khóa API dài hạn cho AI Agent"
      description="Khóa dạng eais_ak_... chỉ hiển thị 1 lần lúc tạo; thu hồi có hiệu lực tức thì."
      icon={KeyRound}
      actions={
        <>
          <StatusBadge tone="info">{keys.length} khóa</StatusBadge>
          <Button
            variant="primary"
            icon={<Plus className="h-3.5 w-3.5" />}
            onClick={() => {
              createMutation.reset()
              setCreateOpen(true)
            }}
          >
            Tạo khóa mới
          </Button>
        </>
      }
    >
      {createdKey && (
        <div className="rounded-control border border-amber-300 bg-amber-50 p-3 space-y-2 text-xs">
          <div className="font-semibold text-amber-900">
            Sao chép khóa ngay bây giờ — hệ thống chỉ lưu mã băm và không thể hiển thị lại!
          </div>
          <div className="flex items-center gap-2">
            <code className="flex-1 rounded bg-surface border border-amber-200 px-2.5 py-1.5 font-mono text-xs break-all text-ink">
              {createdKey}
            </code>
            <Button
              variant="primary"
              icon={copied ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
              onClick={() => void handleCopy()}
            >
              {copied ? 'Đã copy' : 'Copy'}
            </Button>
          </div>
        </div>
      )}

      {keys.length > 0 && (
        <div className="flex items-center justify-between gap-2 text-xs">
          <label className="inline-flex items-center gap-2 text-ink-muted cursor-pointer">
            <input
              type="checkbox"
              checked={onlyActive}
              onChange={(e) => setOnlyActive(e.target.checked)}
              className="rounded border-line-strong"
            />
            Chỉ hiện khóa đang hoạt động
          </label>
        </div>
      )}

      {keysQuery.isLoading ? (
        <div className="py-6 flex items-center justify-center gap-2 text-xs text-ink-subtle">
          <Loader2 className="h-4 w-4 animate-spin" />
          Đang tải danh sách khóa Agent...
        </div>
      ) : keysQuery.isError ? (
        <div className="rounded-control border border-rose-200 bg-rose-50 p-3 text-xs text-rose-700">
          {keysQuery.error instanceof ApiError
            ? keysQuery.error.message
            : 'Không thể tải danh sách khóa Agent.'}
        </div>
      ) : filteredKeys.length > 0 ? (
        <div className="overflow-x-auto max-h-80 overflow-y-auto rounded-control border border-line">
          <table className="w-full text-left text-xs border-collapse">
            <thead className="bg-surface-muted text-ink-muted sticky top-0 border-b border-line">
              <tr>
                <th className="py-2.5 px-3 font-medium">Tên khóa</th>
                <th className="py-2.5 px-3 font-medium">Tiền tố</th>
                <th className="py-2.5 px-3 font-medium">Quyền (CRUD)</th>
                <th className="py-2.5 px-3 font-medium">Trạng thái</th>
                <th className="py-2.5 px-3 font-medium text-right">Thao tác</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-line">
              {filteredKeys.map((k) => {
                const revoked = Boolean(k.revoked_at)
                const hasDb = k.scopes.some((s) => s.includes('sql') || s.includes('db'))
                const crudLabels = summarizeCrudLabels(k.scopes)
                return (
                  <tr key={k.id} className="hover:bg-surface-muted/40">
                    <td className="py-2.5 px-3 font-medium text-ink max-w-44 truncate" title={k.name}>
                      {k.name}
                    </td>
                    <td className="py-2.5 px-3 font-mono text-ink-muted whitespace-nowrap">
                      {k.key_prefix}…
                    </td>
                    <td className="py-2.5 px-3" title={k.scopes.join(', ')}>
                      <div className="flex flex-wrap items-center gap-1.5">
                        {crudLabels.map((lbl) => (
                          <StatusBadge key={lbl} tone="neutral">
                            {lbl}
                          </StatusBadge>
                        ))}
                        {hasDb && (
                          <StatusBadge tone="info">
                            <span className="inline-flex items-center gap-1">
                              <Database className="h-3 w-3" />
                              DB
                            </span>
                          </StatusBadge>
                        )}
                      </div>
                    </td>
                    <td className="py-2.5 px-3 whitespace-nowrap">
                      <StatusBadge tone={revoked ? 'danger' : 'success'}>
                        {revoked ? 'Đã thu hồi' : 'Đang hoạt động'}
                      </StatusBadge>
                    </td>
                    <td className="py-2.5 px-3 text-right whitespace-nowrap">
                      {!revoked && (
                        <Button
                          variant="danger"
                          icon={<ShieldOff className="h-3 w-3" />}
                          onClick={() => {
                            revokeMutation.reset()
                            setRevokeTarget(k)
                          }}
                        >
                          Thu hồi
                        </Button>
                      )}
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
      ) : (
        <EmptyState
          icon={KeyRound}
          title={onlyActive ? 'Không có khóa nào đang hoạt động' : 'Chưa có khóa API dài hạn'}
          description="Tạo khóa eais_ak_... để kết nối CLI, n8n, Cursor hoặc các AI Agent bên ngoài."
          action={
            !onlyActive ? (
              <Button
                variant="secondary"
                icon={<Plus className="h-3.5 w-3.5" />}
                onClick={() => {
                  createMutation.reset()
                  setCreateOpen(true)
                }}
              >
                Tạo khóa đầu tiên
              </Button>
            ) : undefined
          }
        />
      )}

      <Modal
        open={createOpen}
        onClose={() => setCreateOpen(false)}
        title="Tạo khóa API dài hạn cho AI Agent"
        description="Chọn quyền thao tác (CRUD) cho phép khóa này thực hiện."
        footer={
          <>
            <Button variant="secondary" onClick={() => setCreateOpen(false)}>
              Hủy
            </Button>
            <Button
              variant="primary"
              loading={createMutation.isPending}
              disabled={!name.trim() || effectiveScopes.length === 0}
              onClick={() => {
                setCreatedKey('')
                createMutation.mutate()
              }}
            >
              Tạo khóa
            </Button>
          </>
        }
      >
        <div className="space-y-4 text-xs">
          {createMutation.isError && (
            <div className="rounded-control border border-rose-200 bg-rose-50 p-2.5 text-rose-700">
              {createMutation.error instanceof ApiError
                ? createMutation.error.message
                : 'Tạo khóa Agent thất bại.'}
            </div>
          )}

          <div>
            <label className="block font-medium text-ink-muted mb-1">Tên khóa</label>
            <input
              type="text"
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="vd: agent-cli-bot"
              className="w-full rounded-control border border-line bg-surface-muted px-3 py-2 text-xs text-ink focus:border-ink focus:bg-surface focus:outline-none"
            />
          </div>

          <div className="space-y-2">
            <label className="block font-medium text-ink-muted">Phạm vi quyền (CRUD)</label>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
              {CRUD_OPTIONS.map((opt) => {
                const active = selectedCrud.includes(opt.key)
                return (
                  <button
                    key={opt.key}
                    type="button"
                    onClick={() => toggleCrud(opt.key)}
                    className={`rounded-control border p-3 text-left transition-colors ${
                      active
                        ? 'border-slate-900 bg-slate-900 text-white'
                        : 'border-line bg-surface-muted text-ink hover:border-line-strong'
                    }`}
                  >
                    <div className="font-semibold text-xs">{opt.label}</div>
                    <div className={`text-xs mt-0.5 ${active ? 'text-slate-300' : 'text-ink-subtle'}`}>
                      {opt.desc}
                    </div>
                  </button>
                )
              })}
            </div>
          </div>
        </div>
      </Modal>

      <Modal
        open={Boolean(revokeTarget)}
        onClose={() => setRevokeTarget(null)}
        title="Xác nhận thu hồi khóa API"
        description="Hành động này có hiệu lực tức thì và không thể hoàn tác."
        footer={
          <>
            <Button variant="secondary" onClick={() => setRevokeTarget(null)}>
              Hủy
            </Button>
            <Button
              variant="danger"
              loading={revokeMutation.isPending}
              onClick={() => revokeTarget && revokeMutation.mutate(revokeTarget.id)}
            >
              Xác nhận thu hồi
            </Button>
          </>
        }
      >
        {revokeTarget && (
          <div className="space-y-2 text-xs text-ink-muted">
            {revokeMutation.isError && (
              <div className="rounded-control border border-rose-200 bg-rose-50 p-2.5 text-rose-700">
                {revokeMutation.error instanceof ApiError
                  ? revokeMutation.error.message
                  : 'Thu hồi khóa thất bại.'}
              </div>
            )}
            <p>
              Bạn chắc chắn muốn thu hồi khóa{' '}
              <strong className="text-ink">{revokeTarget.name}</strong> (
              <code className="font-mono">{revokeTarget.key_prefix}…</code>)? Mọi Agent đang dùng khóa này sẽ nhận lỗi HTTP 401 ngay lập tức.
            </p>
          </div>
        )}
      </Modal>
    </SectionCard>
  )
}
