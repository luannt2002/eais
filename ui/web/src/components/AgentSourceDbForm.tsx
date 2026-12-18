import { useEffect, useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { CheckCircle2, Plug, Plus } from 'lucide-react'
import { testAgentDBSource, upsertAgentSource } from '../api/agents'
import type { ClientConfig } from '../api/http'
import type { DataSourceRow, DBConnectionInput, DBTestResult } from '../api/types'
import { toSlug } from '../lib/slug'
import { Button } from './ui/Button'

const INPUT_CLS =
  'w-full rounded-control border border-line bg-surface-muted px-3 py-1.5 text-xs text-ink focus:border-ink focus:bg-surface focus:outline-none'

interface AgentSourceDbFormProps {
  cfg: ClientConfig
  workspaceId: string
  agentId: string
  editingSource: DataSourceRow | null
  onClearEditing: () => void
  onFeedback: (msg: string) => void
  onError: (msg: string) => void
}

export function AgentSourceDbForm({
  cfg,
  workspaceId,
  agentId,
  editingSource,
  onClearEditing,
  onFeedback,
  onError,
}: AgentSourceDbFormProps) {
  const qc = useQueryClient()
  const [sourceId, setSourceId] = useState('')
  const [name, setName] = useState('')
  const [useRawDSN, setUseRawDSN] = useState(false)
  const [rawDSN, setRawDSN] = useState('')
  const [host, setHost] = useState('')
  const [port, setPort] = useState('')
  const [database, setDatabase] = useState('')
  const [dbUser, setDbUser] = useState('')
  const [password, setPassword] = useState('')
  const [sslmode, setSslmode] = useState('')
  const [replaceCreds, setReplaceCreds] = useState(false)
  const [dbTest, setDbTest] = useState<DBTestResult | null>(null)
  const [selectedTables, setSelectedTables] = useState<string[]>([])

  function buildDBInput(overrideSourceId?: string): DBConnectionInput {
    if (overrideSourceId) return { source_id: overrideSourceId }
    if (useRawDSN) return { dsn: rawDSN.trim() }
    const parsedPort = Number(port.trim())
    return {
      host: host.trim(),
      port: Number.isInteger(parsedPort) && parsedPort > 0 ? parsedPort : undefined,
      database: database.trim(),
      user: dbUser.trim(),
      password,
      sslmode,
    }
  }

  const testMut = useMutation({
    mutationFn: (overrideSourceId?: string) =>
      testAgentDBSource(cfg, workspaceId, agentId, buildDBInput(overrideSourceId)),
    onSuccess: (res) => {
      setDbTest(res)
      onFeedback(`Kết nối hợp lệ tới ${res.db_target} (user: ${res.db_user}) — tìm thấy ${(res.tables ?? []).length} bảng.`)
    },
    onError: (err) => {
      setDbTest(null)
      onError(err instanceof Error ? err.message : 'Không kết nối được Database.')
    },
  })

  useEffect(() => {
    if (!editingSource) return
    setSourceId(editingSource.source_id)
    setName(editingSource.name)
    setReplaceCreds(false)
    const existing = Array.isArray(editingSource.config?.allowed_tables)
      ? (editingSource.config.allowed_tables as unknown[]).filter((t): t is string => typeof t === 'string')
      : []
    setSelectedTables(existing)
    testMut.mutate(editingSource.source_id)
  }, [editingSource])

  const saveMut = useMutation({
    mutationFn: () => {
      const isEditingSaved = Boolean(editingSource && editingSource.source_id === sourceId.trim().toLowerCase() && !rawDSN.trim() && !host.trim())
      return upsertAgentSource(cfg, workspaceId, agentId, {
        source_id: sourceId.trim().toLowerCase(),
        name: name.trim(),
        source_type: 'database',
        engine: 'postgres',
        config: {
          db_target: dbTest?.db_target ?? `${host.trim()}:${port.trim()}/${database.trim()}`,
          db_user: dbTest?.db_user ?? dbUser.trim(),
          allowed_tables: selectedTables,
        },
        db_connection: isEditingSaved ? undefined : buildDBInput(),
        test_before_save: !isEditingSaved,
      })
    },
    onSuccess: (saved) => {
      onFeedback(`Đã lưu nguồn DB "${saved.name}" (${saved.source_id}) vào Bot.`)
      setSourceId('')
      setName('')
      setPassword('')
      setRawDSN('')
      setDbTest(null)
      setSelectedTables([])
      onClearEditing()
      void qc.invalidateQueries({ queryKey: ['agent-sources', workspaceId, agentId] })
    },
    onError: (err) => onError(err instanceof Error ? err.message : 'Không thể lưu nguồn DB.'),
  })

  return (
    <div className="rounded-card border border-line bg-surface p-4 space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <p className="text-xs font-semibold uppercase tracking-wide text-ink-subtle">Kết nối PostgreSQL (Read-Only)</p>
        <label className="inline-flex items-center gap-1.5 text-xs text-ink-muted cursor-pointer">
          <input type="checkbox" checked={useRawDSN} onChange={(e) => setUseRawDSN(e.target.checked)} />
          Nhập trực tiếp chuỗi DSN
        </label>
      </div>

      <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
        <label className="space-y-1 text-xs text-ink-muted">
          <span>Tên hiển thị *</span>
          <input
            className={INPUT_CLS}
            value={name}
            onChange={(e) => {
              const next = e.target.value
              setName(next)
              if (!editingSource && (!sourceId || sourceId === toSlug(name))) {
                setSourceId(toSlug(next))
              }
            }}
            placeholder="vd: DB Đơn hàng (Chỉ đọc)"
          />
        </label>
        <label className="space-y-1 text-xs text-ink-muted">
          <span>Mã nguồn (tự sinh) *</span>
          <input
            className={`${INPUT_CLS} font-mono`}
            value={sourceId}
            disabled={Boolean(editingSource)}
            onChange={(e) => setSourceId(e.target.value)}
            placeholder="vd: db-don-hang"
          />
        </label>
      </div>

      {editingSource && !replaceCreds ? (
        <div className="rounded-control border border-line bg-surface-muted px-3.5 py-2.5 flex flex-wrap items-center justify-between gap-2 text-xs">
          <span className="text-ink-muted">
            Đang chỉnh danh sách bảng cho <strong className="text-ink">{editingSource.name}</strong> — giữ nguyên chuỗi kết nối đã mã hóa trong két.
          </span>
          <div className="flex items-center gap-2">
            <Button variant="secondary" onClick={() => setReplaceCreds(true)}>
              Đổi thông tin kết nối
            </Button>
            <Button
              variant="ghost"
              onClick={() => {
                onClearEditing()
                setSourceId('')
                setName('')
                setDbTest(null)
                setSelectedTables([])
              }}
            >
              Hủy
            </Button>
          </div>
        </div>
      ) : useRawDSN ? (
        <label className="block space-y-1 text-xs text-ink-muted">
          <span>PostgreSQL DSN (mã hóa Vault khi lưu) *</span>
          <input
            type="password"
            className={INPUT_CLS}
            value={rawDSN}
            onChange={(e) => setRawDSN(e.target.value)}
            placeholder="postgres://readonly_user:password@db.internal:5432/sales_db?sslmode=disable"
          />
        </label>
      ) : (
        <div className="grid grid-cols-1 md:grid-cols-3 gap-3">
          <label className="space-y-1 text-xs text-ink-muted">
            <span>Host *</span>
            <input className={INPUT_CLS} value={host} onChange={(e) => setHost(e.target.value)} placeholder="127.0.0.1" />
          </label>
          <label className="space-y-1 text-xs text-ink-muted">
            <span>Port *</span>
            <input className={INPUT_CLS} value={port} onChange={(e) => setPort(e.target.value)} placeholder="vd: 5432" />
          </label>
          <label className="space-y-1 text-xs text-ink-muted">
            <span>Database *</span>
            <input className={INPUT_CLS} value={database} onChange={(e) => setDatabase(e.target.value)} placeholder="sales_db" />
          </label>
          <label className="space-y-1 text-xs text-ink-muted">
            <span>User (chỉ đọc, không phải superuser) *</span>
            <input className={INPUT_CLS} value={dbUser} onChange={(e) => setDbUser(e.target.value)} placeholder="eais_reader" />
          </label>
          <label className="space-y-1 text-xs text-ink-muted">
            <span>Mật khẩu (mã hóa Vault)</span>
            <input type="password" className={INPUT_CLS} value={password} onChange={(e) => setPassword(e.target.value)} placeholder="••••••••" />
          </label>
          <label className="space-y-1 text-xs text-ink-muted">
            <span>SSL Mode *</span>
            <select className={INPUT_CLS} value={sslmode} onChange={(e) => setSslmode(e.target.value)}>
              <option value="">-- Chọn SSL Mode --</option>
              <option value="disable">disable</option>
              <option value="prefer">prefer</option>
              <option value="require">require</option>
              <option value="verify-ca">verify-ca</option>
              <option value="verify-full">verify-full</option>
            </select>
          </label>
        </div>
      )}

      {dbTest?.ok && (
        <div className="rounded-control border border-ok/30 bg-ok-soft p-3 space-y-2">
          <div className="flex items-center gap-1.5 text-xs font-medium text-ok">
            <CheckCircle2 className="w-4 h-4" />
            <span>
              Kết nối hợp lệ: {dbTest.db_target} (user: {dbTest.db_user}) — chọn bảng cho phép AI đọc ({selectedTables.length}/{(dbTest.tables ?? []).length}):
            </span>
          </div>
          <div className="flex flex-wrap gap-1.5 max-h-36 overflow-y-auto">
            {(dbTest.tables ?? []).map((tbl) => (
              <button
                key={tbl}
                type="button"
                onClick={() =>
                  setSelectedTables((prev) => (prev.includes(tbl) ? prev.filter((x) => x !== tbl) : [...prev, tbl]))
                }
                className={`px-2.5 py-1 rounded-control text-xs font-mono border ${
                  selectedTables.includes(tbl) ? 'bg-accent-soft text-accent border-accent/30 font-medium' : 'bg-surface text-ink-muted border-line'
                }`}
              >
                {tbl}
              </button>
            ))}
          </div>
        </div>
      )}

      <div className="flex flex-wrap items-center justify-end gap-2">
        <Button variant="secondary" disabled={testMut.isPending} onClick={() => testMut.mutate(undefined)}>
          <Plug className="w-3.5 h-3.5" />
          {testMut.isPending ? 'Đang kiểm tra...' : 'Test kết nối & Tải danh sách bảng'}
        </Button>
        <Button variant="primary" disabled={saveMut.isPending || !sourceId.trim() || !name.trim() || !dbTest?.ok} onClick={() => saveMut.mutate()}>
          <Plus className="w-3.5 h-3.5" />
          {saveMut.isPending ? 'Đang lưu...' : 'Lưu nguồn DB vào Bot'}
        </Button>
      </div>
    </div>
  )
}
