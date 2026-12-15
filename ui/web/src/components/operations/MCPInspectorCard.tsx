import { useMutation } from '@tanstack/react-query'
import { Cpu, Play, RefreshCw } from 'lucide-react'
import { useState } from 'react'
import { ApiError } from '../../api/client'
import { postMCPRequest, type MCPJsonRpcResp } from '../../api/operations'
import { useSessionStore } from '../../store/session'
import { StatusBadge } from '../StatusBadge'

interface MCPToolDef {
  name: string
  description?: string
}

export function MCPInspectorCard() {
  const { baseUrl, token, tenantHint } = useSessionStore()
  const cfg = { baseUrl, token, tenantHint }
  const [tools, setTools] = useState<MCPToolDef[]>([])
  const [selectedTool, setSelectedTool] = useState('')
  const [argsJson, setArgsJson] = useState('{"query":"bảo hành","k":3}')
  const [callResp, setCallResp] = useState<MCPJsonRpcResp | null>(null)
  const [errMsg, setErrMsg] = useState<string | null>(null)

  const listMut = useMutation({
    mutationFn: () => postMCPRequest(cfg, 'tools/list', {}),
    onSuccess: (res) => {
      setErrMsg(null)
      const list = Array.isArray(res.result?.tools) ? (res.result.tools as MCPToolDef[]) : []
      setTools(list)
      const first = list[0]
      if (first && !selectedTool) setSelectedTool(first.name)
    },
    onError: (e) => setErrMsg(e instanceof ApiError ? e.message : 'Không tải được danh sách MCP tools'),
  })

  const callMut = useMutation({
    mutationFn: () => {
      const parsed = JSON.parse(argsJson) as Record<string, unknown>
      return postMCPRequest(cfg, 'tools/call', { name: selectedTool, arguments: parsed })
    },
    onSuccess: (res) => {
      setErrMsg(null)
      setCallResp(res)
    },
    onError: (e) => setErrMsg(e instanceof Error ? e.message : 'Gọi MCP tool thất bại'),
  })

  return (
    <section className="rounded-card border border-line bg-surface p-4 shadow-card space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2 text-xs font-semibold text-ink">
          <Cpu className="h-4 w-4 text-accent" />
          MCP JSON-RPC Inspector (<code className="font-mono">POST /v1/mcp</code> · có RBAC + DLP)
          {tools.length > 0 && <StatusBadge tone="info" mono>{tools.length} tools</StatusBadge>}
        </div>
        <button
          type="button"
          disabled={listMut.isPending}
          onClick={() => listMut.mutate()}
          className="inline-flex items-center gap-1 rounded-control border border-line px-2.5 py-1 text-xs text-ink-muted hover:bg-surface-muted cursor-pointer"
        >
          <RefreshCw className={`h-3.5 w-3.5 ${listMut.isPending ? 'animate-spin' : ''}`} />
          Tải tools/list
        </button>
      </div>

      {errMsg && (
        <div className="rounded-control border border-rose-200 bg-rose-50 px-3 py-2 text-xs text-rose-800">
          {errMsg}
        </div>
      )}

      {tools.length > 0 && (
        <div className="grid grid-cols-1 md:grid-cols-[200px_1fr_auto] gap-2">
          <select
            value={selectedTool}
            onChange={(e) => setSelectedTool(e.target.value)}
            className="rounded-control border border-line bg-surface px-2.5 py-1.5 text-xs font-mono text-ink"
          >
            {tools.map((t) => (
              <option key={t.name} value={t.name}>{t.name}</option>
            ))}
          </select>
          <input
            type="text"
            value={argsJson}
            onChange={(e) => setArgsJson(e.target.value)}
            className="rounded-control border border-line bg-surface px-2.5 py-1.5 text-xs font-mono text-ink"
          />
          <button
            type="button"
            disabled={callMut.isPending || !selectedTool}
            onClick={() => callMut.mutate()}
            className="inline-flex items-center gap-1 rounded-control bg-slate-900 px-3 py-1.5 text-xs font-medium text-white hover:bg-slate-800 disabled:opacity-50 cursor-pointer"
          >
            <Play className="h-3.5 w-3.5" />
            Gọi tools/call
          </button>
        </div>
      )}

      {callResp && (
        <pre className="rounded-control border border-line bg-surface-muted p-3 text-[11px] font-mono text-ink overflow-x-auto max-h-56">
          {JSON.stringify(callResp, null, 2)}
        </pre>
      )}
    </section>
  )
}
