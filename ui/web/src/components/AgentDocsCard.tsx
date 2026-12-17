import { Check, Copy, Download, FileCode2 } from 'lucide-react'
import { useState } from 'react'
import { useSessionStore } from '../store/session'

function buildAgentMarkdown(apiOrigin: string, tenant: string): string {
  return `# EAIS Agent & MCP Integration Guide

- **API Base URL:** \`${apiOrigin}\`
- **MCP Endpoint:** \`${apiOrigin}/v1/mcp\`
- **Active Tenant:** \`${tenant || '<tenant-id>'}\`
- **Auth:** \`Authorization: Bearer <EAIS_AGENT_API_KEY>\`

## 1. MCP Server Configuration (Claude / Cursor / n8n)
\`\`\`json
{
  "mcpServers": {
    "eais": {
      "url": "${apiOrigin}/v1/mcp",
      "headers": {
        "Authorization": "Bearer <EAIS_AGENT_API_KEY>",
        "X-Tenant-Hint": "${tenant || '<tenant-id>'}"
      }
    }
  }
}
\`\`\`

## 2. REST Control Plane Endpoints
- \`POST ${apiOrigin}/v1/ask\` — Controlled Q&A through S0–S10 (RBAC, Hybrid RAG, S9 Numeric Fidelity & DLP Guard)
- \`POST ${apiOrigin}/v1/evidence\` — Retrieve raw cited evidence passages
- \`GET ${apiOrigin}/v1/documents\` — List tenant documents in PostgreSQL
- \`GET ${apiOrigin}/v1/audit/chain\` — Verify SHA-256 tamper-evident audit log
- \`POST ${apiOrigin}/v1/approvals\` — Submit 4-eyes HITL approval request

## 3. Security Rules
- Use a scoped Agent API Key (\`eais_ak_...\`) or short-lived Delegation Token (\`POST /v1/auth/delegate\`) instead of personal admin JWTs.
- Wildcard \`*\` scopes are rejected by EAIS policy.
`
}

export function AgentDocsCard({ activeTenant }: { activeTenant: string }) {
  const { baseUrl } = useSessionStore()
  const [copied, setCopied] = useState(false)

  const apiOrigin = (baseUrl.trim().replace(/\/+$/, '') || window.location.origin).replace(/\/+$/, '')
  const mcpSnippet = JSON.stringify(
    {
      mcpServers: {
        eais: {
          url: `${apiOrigin}/v1/mcp`,
          headers: {
            Authorization: 'Bearer <EAIS_AGENT_API_KEY>',
            'X-Tenant-Hint': activeTenant || '<tenant-id>',
          },
        },
      },
    },
    null,
    2,
  )

  const handleCopy = async () => {
    try {
      await navigator.clipboard.writeText(mcpSnippet)
      setCopied(true)
      setTimeout(() => setCopied(false), 1800)
    } catch {
      // Clipboard unavailable in restricted context
    }
  }

  const handleDownload = () => {
    const md = buildAgentMarkdown(apiOrigin, activeTenant)
    const blob = new Blob([md], { type: 'text/markdown;charset=utf-8' })
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = `eais-agent-guide-${activeTenant || 'tenant'}.md`
    a.click()
    URL.revokeObjectURL(url)
  }

  return (
    <div className="rounded-lg border border-slate-200 bg-white p-5 space-y-3">
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <FileCode2 className="h-4 w-4 text-slate-600" />
          <h2 className="text-sm font-semibold text-slate-900">Tài liệu kết nối Agent &amp; MCP</h2>
        </div>
        <button
          type="button"
          onClick={handleDownload}
          className="inline-flex items-center gap-1.5 rounded-md border border-slate-200 px-2.5 py-1 text-xs font-medium text-slate-700 hover:bg-slate-50 cursor-pointer"
        >
          <Download className="h-3.5 w-3.5" />
          Tải .md
        </button>
      </div>
      <p className="text-xs text-ink-subtle leading-relaxed">
        Dán cấu hình dưới đây vào Claude, Cursor hoặc n8n kèm khóa API dài hạn (<code className="font-mono">eais_ak_...</code>) hoặc token ủy quyền vừa tạo.
      </p>
      <div className="relative">
        <pre className="rounded-md border border-slate-200 bg-slate-50 p-3 text-[11px] font-mono text-slate-800 overflow-x-auto">
          {mcpSnippet}
        </pre>
        <button
          type="button"
          onClick={() => void handleCopy()}
          className="absolute top-2 right-2 inline-flex items-center gap-1 rounded border border-slate-200 bg-white px-2 py-1 text-[11px] text-slate-600 hover:text-slate-900 cursor-pointer"
        >
          {copied ? <Check className="h-3 w-3 text-emerald-600" /> : <Copy className="h-3 w-3" />}
          {copied ? 'Đã copy' : 'Copy JSON'}
        </button>
      </div>
    </div>
  )
}
