import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Check, Copy, FileText, Loader2, X } from 'lucide-react'
import { getDocumentInspect } from '../api/documents'
import { useSessionStore } from '../store/session'
import { StatusBadge } from './StatusBadge'
import { Button } from './ui/Button'
import { InlineAlert } from './ui/InlineAlert'

interface DocumentInspectDrawerProps {
  docId: string | null
  onClose: () => void
}

export function DocumentInspectDrawer({ docId, onClose }: DocumentInspectDrawerProps) {
  const { baseUrl, token, tenantHint, workspaceHint } = useSessionStore()
  const cfg = { baseUrl, token, tenantHint, workspaceHint }
  const [copied, setCopied] = useState(false)

  const inspectQuery = useQuery({
    queryKey: ['document-inspect', tenantHint, docId],
    queryFn: () => getDocumentInspect(cfg, docId!),
    enabled: Boolean(docId),
    retry: false,
  })

  if (!docId) return null

  const data = inspectQuery.data
  const body = data?.body ?? ''
  const bytes = data?.body_bytes ?? body.length
  const kb = (bytes / 1024).toFixed(1)
  const estTokens = Math.round(bytes / 4).toLocaleString('vi-VN')

  const handleCopy = () => {
    if (!body) return
    void navigator.clipboard.writeText(body)
    setCopied(true)
    setTimeout(() => setCopied(false), 1800)
  }

  return (
    <div className="fixed inset-0 z-50 flex justify-end bg-black/40 backdrop-blur-[1px]" onClick={onClose}>
      <div
        className="w-full max-w-3xl h-full bg-surface border-l border-line shadow-2xl flex flex-col overflow-hidden"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="px-5 py-4 border-b border-line flex items-start justify-between gap-3 bg-surface-muted/40">
          <div className="min-w-0 space-y-1">
            <div className="flex items-center gap-2">
              <FileText className="w-4 h-4 text-accent shrink-0" />
              <h2 className="text-sm font-semibold text-ink truncate">
                {data?.title || 'Xem trước nội dung sạch (Full Text)'}
              </h2>
              {data?.status && (
                <StatusBadge tone={data.status === 'active' ? 'success' : 'neutral'}>{data.status}</StatusBadge>
              )}
              {data?.version ? <StatusBadge tone="neutral">v{data.version}</StatusBadge> : null}
            </div>
            <p className="text-[11px] text-ink-subtle">
              Nội dung văn bản sạch lưu trong DB — được nạp nguyên văn vào khối tĩnh (Prompt Cache) khi khách hỏi.
            </p>
          </div>
          <div className="flex items-center gap-2 shrink-0">
            {body && (
              <Button variant="secondary" size="sm" onClick={handleCopy}>
                {copied ? <Check className="w-3.5 h-3.5 text-ok" /> : <Copy className="w-3.5 h-3.5" />}
                {copied ? 'Đã chép' : 'Chép nội dung'}
              </Button>
            )}
            <Button variant="ghost" size="sm" onClick={onClose}>
              <X className="w-4 h-4" />
            </Button>
          </div>
        </div>

        <div className="flex-1 overflow-y-auto p-5 space-y-4">
          {inspectQuery.isLoading ? (
            <div className="py-12 flex items-center justify-center gap-2 text-xs text-ink-subtle">
              <Loader2 className="w-4 h-4 animate-spin" />
              Đang tải nội dung tài liệu...
            </div>
          ) : inspectQuery.isError ? (
            <InlineAlert tone="danger">
              {inspectQuery.error instanceof Error ? inspectQuery.error.message : 'Không tải được nội dung tài liệu.'}
            </InlineAlert>
          ) : data ? (
            <>
              <div className="grid grid-cols-2 sm:grid-cols-4 gap-2.5 text-xs">
                <div className="rounded-control border border-line bg-surface-muted/40 px-3 py-2">
                  <div className="text-[11px] text-ink-subtle">Dung lượng sạch</div>
                  <div className="font-mono font-semibold text-ink mt-0.5">{kb} KB</div>
                </div>
                <div className="rounded-control border border-line bg-surface-muted/40 px-3 py-2">
                  <div className="text-[11px] text-ink-subtle">Token ước tính</div>
                  <div className="font-mono font-semibold text-ink mt-0.5">~{estTokens}</div>
                </div>
                <div className="rounded-control border border-line bg-surface-muted/40 px-3 py-2">
                  <div className="text-[11px] text-ink-subtle">Số ký tự</div>
                  <div className="font-mono font-semibold text-ink mt-0.5">
                    {(data.body_runes ?? 0).toLocaleString('vi-VN')}
                  </div>
                </div>
                <div className="rounded-control border border-line bg-surface-muted/40 px-3 py-2">
                  <div className="text-[11px] text-ink-subtle">Chế độ nạp</div>
                  <div className="font-semibold text-ok mt-0.5">Full Payload Cache</div>
                </div>
              </div>

              <div className="rounded-card border border-line bg-surface-muted/30 overflow-hidden">
                <div className="px-3.5 py-2 border-b border-line bg-surface-muted/60 text-[11px] font-medium text-ink-muted flex items-center justify-between">
                  <span>Văn bản sạch LLM sẽ đọc nguyên văn</span>
                  <span className="font-mono text-ink-subtle">{data.elapsed_ms} ms</span>
                </div>
                <pre className="p-4 text-xs font-mono text-ink whitespace-pre-wrap break-words leading-relaxed max-h-[65vh] overflow-y-auto">
                  {body || '(Tài liệu rỗng)'}
                </pre>
              </div>
            </>
          ) : null}
        </div>
      </div>
    </div>
  )
}
