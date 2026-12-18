import { Activity, RotateCcw, Send } from 'lucide-react'
import { useState } from 'react'
import { ApiError, postAsk } from '../api/client'
import type { AskResponse } from '../api/types'
import { useSessionStore } from '../store/session'
import { extractSafeImageUrls, MediaPreviewGallery } from './MediaPreviewGallery'
import { StatusBadge } from './StatusBadge'
import { TraceXRayDrawer } from './TraceXRayDrawer'

interface ChatEntry {
  id: string
  question: string
  latencyMs: number
  response?: AskResponse
  error?: string
}

export function SplitTestChat({
  hasDraft = false,
  renderMedia = true,
}: {
  hasDraft?: boolean
  renderMedia?: boolean
}) {
  const { baseUrl, token, tenantHint } = useSessionStore()
  const [input, setInput] = useState('')
  const [detailedMode, setDetailedMode] = useState(true)
  const [useDraft, setUseDraft] = useState(false)
  const [sending, setSending] = useState(false)
  const [entries, setEntries] = useState<ChatEntry[]>([])
  const [inspectTraceId, setInspectTraceId] = useState<string | null>(null)

  const [convId] = useState(() => `test-${crypto.randomUUID().slice(0, 8)}`)

  const sendQuestion = async () => {
    const q = input.trim()
    if (!q || sending || !token.trim()) return
    setSending(true)
    setInput('')
    const start = performance.now()
    try {
      const response = await postAsk(
        { baseUrl, token, tenantHint },
        { conversation_id: convId, message_id: `msg-${Date.now()}`, text: q },
        { useDraft: hasDraft && useDraft },
      )
      setEntries((prev) => [
        ...prev,
        { id: crypto.randomUUID(), question: q, latencyMs: Math.round(performance.now() - start), response },
      ])
    } catch (err: unknown) {
      const msg = err instanceof ApiError ? err.message : err instanceof Error ? err.message : 'Lỗi kết nối.'
      setEntries((prev) => [
        ...prev,
        { id: crypto.randomUUID(), question: q, latencyMs: Math.round(performance.now() - start), error: msg },
      ])
    } finally {
      setSending(false)
    }
  }

  return (
    <div className="rounded-lg border border-line bg-surface flex flex-col h-[520px] sm:h-[580px] xl:sticky xl:top-4">
      <div className="px-4 py-3 border-b border-line flex flex-wrap items-center justify-between gap-2">
        <div>
          <h3 className="text-sm font-semibold text-ink">Test trực tiếp sau khi lưu cấu hình</h3>
          <p className="text-[11px] text-ink-subtle">Chạy qua đúng tầng kiểm soát S0–S10 &amp; RLS của EAIS</p>
        </div>
        <div className="flex items-center gap-3">
          {hasDraft && (
            <label className="flex items-center gap-1.5 text-xs text-warn font-medium cursor-pointer select-none">
              <input
                type="checkbox"
                checked={useDraft}
                onChange={(e) => setUseDraft(e.target.checked)}
                className="h-3.5 w-3.5 rounded border-warn/40 text-warn"
              />
              Use draft
            </label>
          )}
          <label className="flex items-center gap-1.5 text-xs text-ink-muted cursor-pointer select-none">
            <input
              type="checkbox"
              checked={detailedMode}
              onChange={(e) => setDetailedMode(e.target.checked)}
              className="h-3.5 w-3.5 rounded border-line-strong text-accent"
            />
            Detailed mode
          </label>
          <button
            type="button"
            onClick={() => setEntries([])}
            title="Xóa lịch sử test"
            className="rounded-md border border-line p-1.5 text-ink-subtle hover:text-ink hover:bg-surface-muted cursor-pointer"
          >
            <RotateCcw className="h-3.5 w-3.5" />
          </button>
        </div>
      </div>

      <div className="flex-1 overflow-y-auto p-4 space-y-3 bg-surface-muted/50">
        {entries.length === 0 ? (
          <div className="h-full grid place-items-center text-center text-xs text-ink-subtle px-6">
            Nhập câu hỏi bên dưới để kiểm tra trực tiếp hành vi AI, kiểm định số liệu S9 và quyền truy cập dữ liệu của tổ chức hiện tại.
          </div>
        ) : (
          entries.map((entry) => (
            <div key={entry.id} className="space-y-2">
              <div className="flex justify-end">
                <div className="max-w-[85%] rounded-lg bg-blue-600 text-white px-3 py-2 text-xs">
                  {entry.question}
                </div>
              </div>
              <div className="flex justify-start">
                <div className="max-w-[92%] rounded-lg border border-line bg-surface px-3.5 py-2.5 text-xs space-y-2 shadow-xs">
                  {entry.error ? (
                    <div className="text-danger">{entry.error}</div>
                  ) : entry.response ? (
                    <>
                      <div className="text-ink whitespace-pre-wrap leading-relaxed">
                        {entry.response.answer || '(Không có nội dung phản hồi)'}
                      </div>
                      <MediaPreviewGallery
                        enabled={renderMedia}
                        urls={extractSafeImageUrls([entry.response.answer])}
                      />
                      {detailedMode && (
                        <div className="pt-2 border-t border-line flex flex-wrap items-center gap-1.5 text-[11px] font-mono text-ink-subtle">
                          <StatusBadge tone={entry.response.outcome === 'RESOLVED' ? 'success' : 'warning'}>
                            {entry.response.outcome}
                          </StatusBadge>
                          {entry.response.route && <span>route:{entry.response.route}</span>}
                          {entry.response.intent && <span>intent:{entry.response.intent}</span>}
                          <span>{entry.latencyMs}ms</span>
                          {entry.response.trace_id && (
                            <button
                              type="button"
                              onClick={() => setInspectTraceId(entry.response!.trace_id!)}
                              className="inline-flex items-center gap-1 rounded border border-accent/30 bg-accent-soft px-1.5 py-0.5 text-accent hover:bg-accent-soft cursor-pointer"
                              title="Mở X-Ray S0–S10 ngay tại chỗ"
                            >
                              <Activity className="h-3 w-3" />
                              trace:{entry.response.trace_id.slice(0, 8)}
                            </button>
                          )}
                        </div>
                      )}
                    </>
                  ) : null}
                </div>
              </div>
            </div>
          ))
        )}
      </div>

      <form
        onSubmit={(e) => {
          e.preventDefault()
          void sendQuestion()
        }}
        className="p-3 border-t border-line flex items-center gap-2 bg-surface rounded-b-lg"
      >
        <input
          type="text"
          value={input}
          onChange={(e) => setInput(e.target.value)}
          placeholder="Nhập câu hỏi test trực tiếp..."
          className="flex-1 rounded-md border border-line bg-surface-muted px-3 py-2 text-xs focus:border-ink focus:bg-surface focus:outline-none"
        />
        <button
          type="submit"
          disabled={sending || !input.trim()}
          className="inline-flex items-center gap-1.5 rounded-md bg-ink px-3.5 py-2 text-xs font-medium text-surface hover:opacity-90 disabled:opacity-50 cursor-pointer"
        >
          <Send className="h-3.5 w-3.5" />
          {sending ? 'Đang chạy...' : 'Gửi'}
        </button>
      </form>
      <TraceXRayDrawer traceId={inspectTraceId} onClose={() => setInspectTraceId(null)} />
    </div>
  )
}
