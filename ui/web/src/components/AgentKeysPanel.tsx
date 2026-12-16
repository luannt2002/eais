import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Check, Copy, Database, FileText, KeyRound, ShieldOff } from 'lucide-react'
import { useState } from 'react'
import { ApiError, deleteAgentKey, getAgentKeys, postCreateAgentKey } from '../api/client'
import { useIsAdmin } from '../hooks/useIsAdmin'
import { useSessionStore } from '../store/session'
import { StatusBadge } from './StatusBadge'

const ONBOARDING_MD_TEMPLATE = `# Phỏng vấn kết nối Project Agent (EAIS)
1. Tenant / Workspace slug: ...
2. Tên biến ENV chứa chuỗi kết nối DB chỉ đọc (SELECT-only, không dùng superuser): ...
3. Danh sách bảng lõi được phép đọc (tối đa ~15 bảng): ...
4. Đối tượng chính & cột phân biệt trùng tên (ID, tên, SĐT/kênh): ...
5. Ý nghĩa từng bảng & cột quan trọng (tables_semantic, enum_values): ...
6. Đường nối (JOIN) chuẩn giữa các bảng (relationships): ...
7. Định nghĩa nghiệp vụ cố định (business_rules, soft-delete, trạng thái hợp lệ): ...
8. 3-5 báo cáo hay hỏi nhất kèm SQL mẫu đã duyệt (sql_templates): ...
9. Cột nhạy cảm cần che/loại bỏ (mật khẩu, token, CCCD, SĐT): ...
10. Chính sách ghi: read_only (chỉ đọc) hay templated_with_approval (duyệt 4 mắt); DELETE luôn bị cấm.`

export function AgentKeysPanel() {
  const { baseUrl, token, tenantHint } = useSessionStore()
  const qc = useQueryClient()
  const isAdmin = useIsAdmin()
  const [name, setName] = useState('')
  const [scopesText, setScopesText] = useState('')
  const [createdKey, setCreatedKey] = useState('')
  const [copied, setCopied] = useState(false)
  const [copiedTemplate, setCopiedTemplate] = useState(false)

  const keysQuery = useQuery({
    queryKey: ['agent-keys', baseUrl, token, tenantHint],
    queryFn: () => getAgentKeys({ baseUrl, token, tenantHint }),
    enabled: token.trim().length > 0 && isAdmin,
  })

  const createMutation = useMutation({
    mutationFn: () => {
      const scopes = scopesText
        .split(',')
        .map((s) => s.trim())
        .filter(Boolean)
      return postCreateAgentKey({ baseUrl, token, tenantHint }, { name: name.trim(), scopes })
    },
    onSuccess: (res) => {
      setName('')
      setScopesText('')
      setCreatedKey(res.api_key)
      setCopied(false)
      void qc.invalidateQueries({ queryKey: ['agent-keys'] })
      void qc.invalidateQueries({ queryKey: ['audit-chain'] })
    },
  })

  const revokeMutation = useMutation({
    mutationFn: (id: string) => deleteAgentKey({ baseUrl, token, tenantHint }, id),
    onSuccess: () => {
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
      // ignore
    }
  }

  const handleCopyTemplate = async () => {
    try {
      await navigator.clipboard.writeText(ONBOARDING_MD_TEMPLATE)
      setCopiedTemplate(true)
      setTimeout(() => setCopiedTemplate(false), 1800)
    } catch {
      // ignore
    }
  }

  if (!isAdmin) {
    return (
      <div className="rounded-lg border border-slate-200 bg-slate-50 p-4 text-sm text-slate-600">
        Khu vực này chỉ dành cho quản trị viên (vai trò admin).
      </div>
    )
  }

  return (
    <div className="rounded-lg border border-slate-200 bg-white p-5 space-y-4">
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <KeyRound className="h-4 w-4 text-slate-600" />
          <div>
            <h2 className="text-sm font-semibold text-slate-900">
              Khóa API dài hạn cho AI Agent / MCP (Hash-Only SHA-256 · Live Re-check)
            </h2>
            <p className="text-xs text-slate-500">
              Dạng <code className="font-mono">eais_ak_...</code>, chỉ hiển thị bản rõ đúng 1 lần lúc tạo; thu hồi có hiệu lực tức thì.
            </p>
          </div>
        </div>
        <div className="flex items-center gap-2">
          <button
            type="button"
            onClick={() => void handleCopyTemplate()}
            className="inline-flex items-center gap-1.5 rounded border border-slate-200 bg-slate-50 px-2.5 py-1 text-[11px] font-medium text-slate-700 hover:bg-slate-100 cursor-pointer"
          >
            {copiedTemplate ? <Check className="h-3 w-3 text-emerald-600" /> : <FileText className="h-3 w-3" />}
            {copiedTemplate ? 'Đã copy .md' : 'Copy Template .md phỏng vấn'}
          </button>
          <StatusBadge tone="info">{keysQuery.data?.keys.length ?? 0} khóa</StatusBadge>
        </div>
      </div>

      {createdKey && (
        <div className="rounded-md border border-amber-300 bg-amber-50 p-3 space-y-2 text-xs">
          <div className="font-semibold text-amber-900">
            Sao chép khóa ngay bây giờ — hệ thống chỉ lưu SHA-256 và không thể hiển thị lại!
          </div>
          <div className="flex items-center gap-2">
            <code className="flex-1 rounded bg-white border border-amber-200 px-2.5 py-1.5 font-mono text-[11px] break-all">
              {createdKey}
            </code>
            <button
              type="button"
              onClick={() => void handleCopy()}
              className="inline-flex items-center gap-1 rounded bg-slate-900 px-2.5 py-1.5 text-white text-[11px] cursor-pointer"
            >
              {copied ? <Check className="h-3 w-3" /> : <Copy className="h-3 w-3" />}
              {copied ? 'Đã copy' : 'Copy'}
            </button>
          </div>
        </div>
      )}

      {createMutation.isError && (
        <div className="rounded-md border border-rose-200 bg-rose-50 p-2.5 text-xs text-rose-700">
          {createMutation.error instanceof ApiError ? createMutation.error.message : 'Tạo khóa Agent thất bại.'}
        </div>
      )}

      <div className="grid grid-cols-1 md:grid-cols-12 gap-2">
        <input
          type="text"
          value={name}
          onChange={(e) => setName(e.target.value)}
          placeholder="Tên khóa (vd: n8n-rag-bot)"
          className="md:col-span-4 rounded-md border border-slate-200 bg-slate-50 px-3 py-1.5 text-xs focus:border-slate-900 focus:bg-white focus:outline-none"
        />
        <input
          type="text"
          value={scopesText}
          onChange={(e) => setScopesText(e.target.value)}
          placeholder="Quyền (vd: knowledge.read, metrics.read — cấm *)"
          className="md:col-span-6 rounded-md border border-slate-200 bg-slate-50 px-3 py-1.5 text-xs font-mono focus:border-slate-900 focus:bg-white focus:outline-none"
        />
        <button
          type="button"
          disabled={!name.trim() || !scopesText.trim() || createMutation.isPending}
          onClick={() => {
            setCreatedKey('')
            createMutation.mutate()
          }}
          className="md:col-span-2 rounded-md bg-slate-900 px-3 py-1.5 text-xs font-medium text-white hover:bg-slate-800 disabled:opacity-50 cursor-pointer"
        >
          Tạo khóa
        </button>
      </div>

      {keysQuery.data?.keys.length ? (
        <div className="divide-y divide-slate-100 rounded-md border border-slate-200">
          {keysQuery.data.keys.map((k) => {
            const revoked = Boolean(k.revoked_at)
            return (
              <div key={k.id} className="px-3 py-2.5 flex flex-wrap items-center justify-between gap-2 text-xs">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="font-semibold text-slate-900">{k.name}</span>
                  <code className="font-mono text-[11px] text-slate-600">{k.key_prefix}…</code>
                  <StatusBadge tone={revoked ? 'danger' : 'success'}>
                    {revoked ? 'Đã thu hồi' : 'Đang hoạt động'}
                  </StatusBadge>
                  <StatusBadge tone={k.scopes.some((s) => s.includes('sql') || s.includes('db')) ? 'info' : 'neutral'}>
                    <span className="inline-flex items-center gap-1">
                      <Database className="h-3 w-3" />
                      {k.scopes.some((s) => s.includes('sql') || s.includes('db')) ? 'DB Read-Only (qua dsn_env)' : 'Không chạm DB'}
                    </span>
                  </StatusBadge>
                  <span className="font-mono text-[11px] text-slate-500">[{k.scopes.join(', ')}]</span>
                </div>
                {!revoked && (
                  <button
                    type="button"
                    onClick={() => revokeMutation.mutate(k.id)}
                    disabled={revokeMutation.isPending}
                    className="inline-flex items-center gap-1 rounded border border-rose-200 px-2 py-0.5 text-[11px] text-rose-700 hover:bg-rose-50 cursor-pointer"
                  >
                    <ShieldOff className="h-3 w-3" />
                    Thu hồi
                  </button>
                )}
              </div>
            )
          })}
        </div>
      ) : (
        <div className="text-xs text-slate-500">Chưa tạo khóa API dài hạn nào cho AI Agent.</div>
      )}
    </div>
  )
}
