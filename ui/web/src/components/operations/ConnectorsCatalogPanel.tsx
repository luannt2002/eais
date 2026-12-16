import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link2, Plug, Plus, ShieldCheck, Trash2 } from 'lucide-react'
import { useState } from 'react'
import {
  ApiError,
  deleteToolBinding,
  deleteToolTemplate,
  getToolBindings,
  getToolTemplates,
  postToolTemplate,
  putToolBinding,
  type ToolTemplateItem,
} from '../../api/client'
import { postToolExecute, postToolTemplateTest, type ToolExecuteResp, type ToolTemplateTestResp } from '../../api/operations'
import { useSessionStore } from '../../store/session'
import { StatusBadge } from '../StatusBadge'
import { ChannelsBridgeCard } from './ChannelsBridgeCard'
import { MCPInspectorCard } from './MCPInspectorCard'
import { SQLGuardTesterCard } from './SQLGuardTesterCard'
import { ProjectAgentStudioCard } from './ProjectAgentStudioCard'

export function ConnectorsCatalogPanel() {
  const { baseUrl, token, tenantHint } = useSessionStore()
  const cfg = { baseUrl, token, tenantHint }
  const qc = useQueryClient()

  const [name, setName] = useState('')
  const [kind, setKind] = useState<ToolTemplateItem['kind']>('webhook')
  const [description, setDescription] = useState('')
  const [url, setUrl] = useState('https://')
  const [method, setMethod] = useState('POST')
  const [errMsg, setErrMsg] = useState<string | null>(null)
  const [testResult, setTestResult] = useState<ToolTemplateTestResp | null>(null)
  const [execResult, setExecResult] = useState<ToolExecuteResp | null>(null)

  const execBind = useMutation({
    mutationFn: (toolName: string) => postToolExecute(cfg, toolName, { dry_run: true, arguments: '{}' }),
    onSuccess: (res) => {
      setErrMsg(null)
      setExecResult(res)
    },
    onError: (e) => setErrMsg(e instanceof ApiError ? e.message : 'Thực thi workflow thất bại'),
  })

  const testTpl = useMutation({
    mutationFn: (tplName: string) => postToolTemplateTest(cfg, tplName),
    onSuccess: (res) => {
      setErrMsg(null)
      setTestResult(res)
    },
    onError: (e) => setErrMsg(e instanceof ApiError ? e.message : 'Kiểm tra SSRF thất bại'),
  })

  const templatesQuery = useQuery({
    queryKey: ['tool-templates', baseUrl, token, tenantHint],
    queryFn: () => getToolTemplates(cfg),
    enabled: Boolean(token.trim()),
  })

  const bindingsQuery = useQuery({
    queryKey: ['tool-bindings', baseUrl, token, tenantHint],
    queryFn: () => getToolBindings(cfg),
    enabled: Boolean(token.trim()),
  })

  const createTpl = useMutation({
    mutationFn: () => {
      const config: Record<string, unknown> =
        kind === 'email'
          ? { subject: 'Thông báo EAIS', body: '{{content}}' }
          : kind === 'mcp_tool'
            ? { server_url: url.trim(), remote_tool: name.trim() }
            : { url: url.trim(), method, timeout_ms: 10000, retry_max: 2 }
      return postToolTemplate(cfg, { name: name.trim(), kind, description: description.trim(), config })
    },
    onSuccess: () => {
      setErrMsg(null)
      setName('')
      setDescription('')
      void qc.invalidateQueries({ queryKey: ['tool-templates'] })
    },
    onError: (e) => setErrMsg(e instanceof ApiError ? e.message : 'Không thể tạo template'),
  })

  const delTpl = useMutation({
    mutationFn: (tplName: string) => deleteToolTemplate(cfg, tplName),
    onSuccess: () => {
      setErrMsg(null)
      void qc.invalidateQueries({ queryKey: ['tool-templates'] })
    },
    onError: (e) => setErrMsg(e instanceof ApiError ? e.message : 'Không thể xóa template'),
  })

  const bindTpl = useMutation({
    mutationFn: (tplName: string) => putToolBinding(cfg, { template_name: tplName, enabled: true }),
    onSuccess: () => {
      setErrMsg(null)
      void qc.invalidateQueries({ queryKey: ['tool-bindings'] })
      void qc.invalidateQueries({ queryKey: ['tool-templates'] })
    },
    onError: (e) => setErrMsg(e instanceof ApiError ? e.message : 'Không thể gắn công cụ vào tenant'),
  })

  const toggleBind = useMutation({
    mutationFn: (b: { tool_name: string; template_name: string; enabled: boolean }) =>
      putToolBinding(cfg, { tool_name: b.tool_name, template_name: b.template_name, enabled: !b.enabled }),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ['tool-bindings'] }),
  })

  const delBind = useMutation({
    mutationFn: (toolName: string) => deleteToolBinding(cfg, toolName),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['tool-bindings'] })
      void qc.invalidateQueries({ queryKey: ['tool-templates'] })
    },
  })

  const templates = templatesQuery.data?.templates ?? []
  const bindings = bindingsQuery.data?.bindings ?? []

  return (
    <div className="space-y-5">
      {errMsg && (
        <div className="rounded-control border border-rose-200 bg-rose-50 px-3 py-2 text-xs text-rose-800">
          {errMsg}
        </div>
      )}

      {testResult && (
        <div
          className={`rounded-control border px-3 py-2 text-xs flex flex-wrap items-center justify-between gap-2 ${
            testResult.ssrf_safe
              ? 'border-emerald-200 bg-emerald-50 text-emerald-900'
              : 'border-rose-200 bg-rose-50 text-rose-900'
          }`}
        >
          <span>
            <strong>Dry-Run {testResult.template}:</strong>{' '}
            {testResult.ssrf_safe
              ? `An toàn SSRF (${testResult.resolved_url || 'không cần URL'})`
              : `BỊ CHẶN SSRF — ${testResult.ssrf_error || 'URL nội bộ không được phép'}`}
          </span>
          <button
            type="button"
            onClick={() => setTestResult(null)}
            className="text-[11px] underline cursor-pointer"
          >
            Đóng
          </button>
        </div>
      )}

      <form
        onSubmit={(e) => {
          e.preventDefault()
          if (name.trim()) createTpl.mutate()
        }}
        className="rounded-card border border-line bg-surface p-4 shadow-card space-y-3"
      >
        <div className="flex items-center gap-2 text-xs font-semibold text-ink">
          <Plug className="h-4 w-4 text-accent" />
          Tạo Connector Template mới (viết 1 lần, gắn cho nhiều tenant)
        </div>
        <div className="grid grid-cols-1 md:grid-cols-5 gap-2">
          <input
            type="text"
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder="snake_case_name"
            className="rounded-control border border-line bg-surface px-2.5 py-1.5 text-xs font-mono text-ink"
          />
          <select
            value={kind}
            onChange={(e) => setKind(e.target.value as ToolTemplateItem['kind'])}
            className="rounded-control border border-line bg-surface px-2.5 py-1.5 text-xs text-ink"
          >
            <option value="webhook">webhook</option>
            <option value="http_query">http_query</option>
            <option value="email">email</option>
            <option value="mcp_tool">mcp_tool</option>
          </select>
          <input
            type="text"
            value={url}
            onChange={(e) => setUrl(e.target.value)}
            placeholder="https://api.example.com/..."
            disabled={kind === 'email'}
            className="rounded-control border border-line bg-surface px-2.5 py-1.5 text-xs font-mono text-ink disabled:opacity-50"
          />
          <input
            type="text"
            value={description}
            onChange={(e) => setDescription(e.target.value)}
            placeholder="Mô tả ngắn gọn..."
            className="rounded-control border border-line bg-surface px-2.5 py-1.5 text-xs text-ink"
          />
          <button
            type="submit"
            disabled={createTpl.isPending || !name.trim()}
            className="inline-flex items-center justify-center gap-1 rounded-control bg-slate-900 px-3 py-1.5 text-xs font-medium text-white hover:bg-slate-800 disabled:opacity-50 cursor-pointer"
          >
            <Plus className="h-3.5 w-3.5" />
            Lưu Template
          </button>
        </div>
        {kind !== 'email' && kind !== 'mcp_tool' && (
          <div className="flex items-center gap-2 text-[11px] text-ink-subtle">
            <span>HTTP Method:</span>
            {['GET', 'POST', 'PUT', 'PATCH'].map((m) => (
              <button
                key={m}
                type="button"
                onClick={() => setMethod(m)}
                className={`rounded border px-2 py-0.5 font-mono cursor-pointer ${
                  method === m ? 'border-accent bg-accent-soft text-accent' : 'border-line text-ink-muted'
                }`}
              >
                {m}
              </button>
            ))}
          </div>
        )}
      </form>

      <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
        <section className="rounded-card border border-line bg-surface shadow-card overflow-hidden">
          <div className="px-4 py-3 border-b border-line flex items-center justify-between">
            <span className="text-xs font-semibold text-ink">Thư viện Template ({templates.length})</span>
          </div>
          {templatesQuery.isLoading ? (
            <div className="p-5 text-xs text-ink-subtle">Đang tải danh sách template...</div>
          ) : templates.length === 0 ? (
            <div className="p-5 text-xs text-ink-subtle">Chưa có template nào. Tạo ở khung phía trên.</div>
          ) : (
            <div className="divide-y divide-line">
              {templates.map((t) => (
                <div key={t.name} className="p-3.5 flex items-center justify-between gap-2 text-xs">
                  <div className="min-w-0">
                    <div className="flex items-center gap-1.5 flex-wrap">
                      <span className="font-mono font-semibold text-ink">{t.name}</span>
                      <StatusBadge tone="info" mono>{t.kind}</StatusBadge>
                      <StatusBadge tone="neutral" mono>v{t.version} · {t.bindings} bind</StatusBadge>
                    </div>
                    {t.description && <div className="text-[11px] text-ink-subtle mt-0.5 truncate">{t.description}</div>}
                  </div>
                  <div className="flex items-center gap-1.5 shrink-0">
                    <button
                      type="button"
                      onClick={() => testTpl.mutate(t.name)}
                      disabled={testTpl.isPending}
                      className="inline-flex items-center gap-1 rounded-control border border-line px-2 py-1 text-[11px] text-ink-muted hover:bg-surface-muted hover:text-ink cursor-pointer"
                    >
                      <ShieldCheck className="h-3 w-3 text-emerald-600" /> Test SSRF
                    </button>
                    <button
                      type="button"
                      onClick={() => bindTpl.mutate(t.name)}
                      className="inline-flex items-center gap-1 rounded-control border border-line px-2 py-1 text-[11px] text-ink hover:bg-surface-muted cursor-pointer"
                    >
                      <Link2 className="h-3 w-3" /> Gắn tenant
                    </button>
                    <button
                      type="button"
                      onClick={() => delTpl.mutate(t.name)}
                      className="rounded-control border border-rose-200 p-1 text-rose-600 hover:bg-rose-50 cursor-pointer"
                      aria-label={`Xóa ${t.name}`}
                    >
                      <Trash2 className="h-3.5 w-3.5" />
                    </button>
                  </div>
                </div>
              ))}
            </div>
          )}
        </section>

        <section className="rounded-card border border-line bg-surface shadow-card overflow-hidden">
          <div className="px-4 py-3 border-b border-line flex items-center justify-between">
            <span className="text-xs font-semibold text-ink">Công cụ đang gắn cho Tenant ({bindings.length})</span>
          </div>
          {bindingsQuery.isLoading ? (
            <div className="p-5 text-xs text-ink-subtle">Đang tải liên kết công cụ...</div>
          ) : bindings.length === 0 ? (
            <div className="p-5 text-xs text-ink-subtle">Tenant hiện chưa gắn connector nào.</div>
          ) : (
            <div className="divide-y divide-line">
              {bindings.map((b) => (
                <div key={b.tool_name} className="p-3.5 flex items-center justify-between gap-2 text-xs">
                  <div className="min-w-0">
                    <div className="flex items-center gap-1.5">
                      <span className="font-mono font-semibold text-ink">{b.tool_name}</span>
                      <StatusBadge tone={b.enabled ? 'success' : 'neutral'}>
                        {b.enabled ? 'BẬT' : 'TẮT'}
                      </StatusBadge>
                    </div>
                    <div className="text-[11px] font-mono text-ink-subtle mt-0.5">
                      template: {b.template_name} ({b.kind})
                    </div>
                  </div>
                  <div className="flex items-center gap-1.5 shrink-0">
                    <button
                      type="button"
                      disabled={!b.enabled || execBind.isPending}
                      onClick={() => execBind.mutate(b.tool_name)}
                      className="rounded-control border border-line px-2 py-1 text-[11px] text-ink hover:bg-surface-muted disabled:opacity-40 cursor-pointer"
                    >
                      Chạy Workflow
                    </button>
                    <button
                      type="button"
                      onClick={() => toggleBind.mutate(b)}
                      className="rounded-control border border-line px-2 py-1 text-[11px] text-ink-muted hover:bg-surface-muted cursor-pointer"
                    >
                      {b.enabled ? 'Tắt' : 'Bật'}
                    </button>
                    <button
                      type="button"
                      onClick={() => delBind.mutate(b.tool_name)}
                      className="rounded-control border border-rose-200 p-1 text-rose-600 hover:bg-rose-50 cursor-pointer"
                      aria-label={`Gỡ ${b.tool_name}`}
                    >
                      <Trash2 className="h-3.5 w-3.5" />
                    </button>
                  </div>
                </div>
              ))}
            </div>
          )}
        </section>
      </div>
      {execResult && (
        <div className="rounded-control border border-emerald-200 bg-emerald-50 px-3 py-2 text-xs text-emerald-900 flex items-center justify-between gap-2">
          <span>
            <strong>Workflow {execResult.status}:</strong>{' '}
            {execResult.status === 'PENDING_APPROVAL'
              ? `Đã chuyển sang Phê duyệt 4 mắt (${execResult.approval_id})`
              : `Thực thi thành công (${JSON.stringify(execResult.result)})`}
          </span>
          <button type="button" onClick={() => setExecResult(null)} className="underline cursor-pointer">
            Đóng
          </button>
        </div>
      )}
      <SQLGuardTesterCard />
      <ProjectAgentStudioCard />
      <MCPInspectorCard />
      <ChannelsBridgeCard />
    </div>
  )
}
