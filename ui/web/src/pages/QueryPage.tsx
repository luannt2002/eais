import { useMutation, useQuery } from '@tanstack/react-query'
import {
  Activity,
  Check,
  Eye,
  ImagePlus,
  Link2,
  Loader2,
  RotateCcw,
  Send,
  ShieldAlert,
  X,
} from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { getTenantConfig } from '../api/governance'
import { ApiError, deleteRoomContext, getRoomContext, postAsk, postAskStream } from '../api/client'
import type { Attachment, OutputKind } from '../api/types'
import { extractSafeImageUrls, MediaPreviewGallery } from '../components/MediaPreviewGallery'
import { attachmentPolicy, isAttachmentAllowed } from '../components/query/attachmentPolicy'
import { QueryEvidenceSidebar } from '../components/QueryEvidenceSidebar'
import { StatusBadge, toneForOutcome } from '../components/StatusBadge'
import { TraceXRayDrawer } from '../components/TraceXRayDrawer'
import { decodeJwtPayload, useSessionStore } from '../store/session'

export function QueryPage() {
  const { baseUrl, token, tenantHint, askHistory, addAskTurn, clearHistory } = useSessionStore()
  const [searchParams, setSearchParams] = useSearchParams()
  const [question, setQuestion] = useState('')
  const [selectedId, setSelectedId] = useState<string | null>(null)
  const [copiedId, setCopiedId] = useState<string | null>(null)
  const [copiedLink, setCopiedLink] = useState(false)
  const [inspectTraceId, setInspectTraceId] = useState<string | null>(() => searchParams.get('trace'))
  const [useStream, setUseStream] = useState(true)
  const [streamStage, setStreamStage] = useState<string | null>(null)
  const [resetNotice, setResetNotice] = useState<string | null>(null)
  const [customRoomId, setCustomRoomId] = useState(() => searchParams.get('room') ?? '')
  const [attachments, setAttachments] = useState<Attachment[]>([])
  const [requestedOutput, setRequestedOutput] = useState<OutputKind | ''>('')
  const fileInputRef = useRef<HTMLInputElement | null>(null)

  const claims = decodeJwtPayload(token)
  const activeBot = tenantHint || claims?.tenant_id || 'default'
  const activeUser = claims?.sub || 'console-user'
  const defaultRoomId = `${activeBot}:web:user:${activeUser}`
  const roomId = customRoomId.trim() || defaultRoomId

  const configQuery = useQuery({
    queryKey: ['tenant-config', baseUrl, activeBot],
    queryFn: () => getTenantConfig({ baseUrl, token, tenantHint }),
    enabled: Boolean(token),
    staleTime: 15_000,
  })
  const policy = attachmentPolicy(configQuery.data?.bundle.capabilities)

  useEffect(() => {
    const next = new URLSearchParams(searchParams)
    let changed = false
    if (next.get('tenant') !== activeBot) {
      next.set('tenant', activeBot)
      changed = true
    }
    if (next.get('room') !== roomId) {
      next.set('room', roomId)
      changed = true
    }
    if (inspectTraceId) {
      if (next.get('trace') !== inspectTraceId) {
        next.set('trace', inspectTraceId)
        changed = true
      }
    } else if (next.has('trace')) {
      next.delete('trace')
      changed = true
    }
    if (changed) {
      setSearchParams(next, { replace: true })
    }
  }, [activeBot, inspectTraceId, roomId, searchParams, setSearchParams])

  const roomContextQuery = useQuery({
    queryKey: ['room-context', baseUrl, token, tenantHint, roomId],
    queryFn: () => getRoomContext({ baseUrl, token, tenantHint }, roomId),
    enabled: Boolean(token.trim() && roomId),
    retry: false,
  })

  const resetRoomMutation = useMutation({
    mutationFn: () => deleteRoomContext({ baseUrl, token, tenantHint }, roomId),
    onSuccess: (data) => {
      clearHistory()
      setSelectedId(null)
      setResetNotice(`Đã làm mới ngữ cảnh phòng ${roomId} (${data.reset_count} lần) — giữ nguyên log kiểm toán.`)
      setTimeout(() => setResetNotice(null), 5000)
    },
  })

  const askMutation = useMutation({
    mutationFn: async ({ text, files }: { text: string; files: Attachment[] }) => {
      const started = performance.now()
      const msgId = `msg_${Date.now()}`
      const payload = {
        text,
        conversation_id: roomId,
        message_id: msgId,
        ...(files.length > 0 ? { attachments: files } : {}),
        ...(requestedOutput && policy.outputKinds.includes(requestedOutput) ? { requested_output: requestedOutput } : {}),
      }
      setStreamStage(useStream ? 'connecting' : null)
      const res = useStream
        ? await postAskStream({ baseUrl, token, tenantHint }, payload, {
            onStatus: (stage) => setStreamStage(stage),
          })
        : await postAsk({ baseUrl, token, tenantHint }, payload)
      setStreamStage(null)
      return { res, latencyMs: Math.round(performance.now() - started), text: text || `[${files.length} ảnh đính kèm]`, msgId }
    },
    onSuccess: ({ res, latencyMs, text, msgId }) => {
      addAskTurn({
        id: msgId,
        question: text,
        askedAt: new Date().toISOString(),
        latencyMs,
        response: res,
      })
      setSelectedId(msgId)
      setQuestion('')
      setAttachments([])
    },
    onError: (err, vars) => {
      const msgId = `err_${Date.now()}`
      const apiErr = err instanceof ApiError ? err : null
      addAskTurn({
        id: msgId,
        question: vars.text || `[${vars.files.length} ảnh đính kèm]`,
        askedAt: new Date().toISOString(),
        latencyMs: 0,
        error: apiErr ? apiErr.body.error : err instanceof Error ? err.message : 'Request failed',
        fault: apiErr?.body.fault,
      })
      setSelectedId(msgId)
    },
  })

  const activeTurn =
    askHistory.find((t) => t.id === selectedId) ?? (askHistory.length > 0 ? askHistory[0] : null)

  function handleAttachImages(e: React.ChangeEvent<HTMLInputElement>) {
    const selected = Array.from(e.target.files ?? [])
      .filter((file) => isAttachmentAllowed(policy, file.type))
      .slice(0, 4 - attachments.length)
    selected.forEach((file) => {
      const isImage = file.type.startsWith('image/')
      const reader = new FileReader()
      reader.onload = () => {
        if (typeof reader.result === 'string') {
          setAttachments((prev) =>
            prev.length >= 4
              ? prev
              : [
                  ...prev,
                  {
                    kind: isImage ? 'image' : 'file',
                    name: file.name,
                    mime_type: file.type || (isImage ? 'image/png' : 'application/octet-stream'),
                    data_uri: reader.result as string,
                  },
                ],
          )
        }
      }
      reader.readAsDataURL(file)
    })
    e.target.value = ''
  }

  function handleSubmit(e: React.FormEvent) {
    e.preventDefault()
    const trimmed = question.trim()
    if ((!trimmed && attachments.length === 0) || askMutation.isPending) return
    askMutation.mutate({
      text: trimmed,
      files: attachments.filter((att) => isAttachmentAllowed(policy, att.mime_type ?? '')),
    })
  }

  function copyText(value: string) {
    void navigator.clipboard.writeText(value)
    setCopiedId(value)
    setTimeout(() => setCopiedId(null), 1500)
  }

  return (
    <div className="flex-1 flex flex-col min-h-0">
      <header className="min-h-14 px-4 sm:px-6 py-2.5 border-b border-slate-200 bg-white flex flex-wrap items-center justify-between gap-2">
        <div>
          <h1 className="text-base font-semibold text-slate-900">Hỏi đáp AI có kiểm soát</h1>
        </div>
        <div className="flex flex-wrap items-center gap-2 text-xs text-slate-500">
          <input
            type="text"
            value={customRoomId}
            onChange={(e) => setCustomRoomId(e.target.value)}
            placeholder={defaultRoomId}
            title="Nhập Room ID tùy chỉnh (VD: room-khach-01-minh) hoặc để trống dùng mặc định 4 chiều"
            className="w-56 sm:w-64 rounded-md border border-slate-200 bg-slate-50 px-2.5 py-1 font-mono text-[11px] text-slate-700 focus:border-slate-900 focus:bg-white focus:outline-none"
          />
          <button
            type="button"
            onClick={() => {
              const url = new URL(window.location.href)
              url.searchParams.set('tenant', activeBot)
              url.searchParams.set('room', roomId)
              if (activeTurn?.response?.trace_id) {
                url.searchParams.set('trace', activeTurn.response.trace_id)
              }
              void navigator.clipboard.writeText(url.toString())
              setCopiedLink(true)
              setTimeout(() => setCopiedLink(false), 1800)
            }}
            title="Sao chép đường dẫn chi tiết tới phòng chat và bot hiện tại"
            className="inline-flex items-center gap-1 rounded-md border border-slate-200 bg-white px-2.5 py-1 text-xs font-medium text-slate-700 hover:bg-slate-50 cursor-pointer"
          >
            {copiedLink ? <Check className="h-3.5 w-3.5 text-emerald-600" /> : <Link2 className="h-3.5 w-3.5" />}
            {copiedLink ? 'Đã chép link' : 'Sao chép link phòng'}
          </button>
          {roomContextQuery.data && roomContextQuery.data.messages.length > 0 && (
            <StatusBadge tone="neutral" mono>
              {roomContextQuery.data.messages.length} tin trong phòng
            </StatusBadge>
          )}
          <button
            type="button"
            disabled={resetRoomMutation.isPending}
            onClick={() => resetRoomMutation.mutate()}
            className="inline-flex items-center gap-1 rounded-md border border-slate-200 bg-white px-2.5 py-1 text-xs font-medium text-slate-700 hover:bg-slate-50 cursor-pointer disabled:opacity-40"
          >
            {resetRoomMutation.isPending ? (
              <Loader2 className="h-3.5 w-3.5 animate-spin" />
            ) : (
              <RotateCcw className="h-3.5 w-3.5" />
            )}
            Làm mới ngữ cảnh
          </button>
        </div>
      </header>
      {resetNotice && (
        <div className="px-4 sm:px-6 py-2 bg-emerald-50 border-b border-emerald-200 text-xs text-emerald-800">
          {resetNotice}
        </div>
      )}

      <div className="p-4 sm:p-6 flex-1 grid grid-cols-1 xl:grid-cols-12 gap-4 sm:gap-6 items-start">
        <section className="xl:col-span-7 space-y-4">
          <form
            onSubmit={handleSubmit}
            className="rounded-lg border border-slate-200 bg-white p-4 space-y-3"
          >
            <label htmlFor="ask-input" className="block text-xs font-medium uppercase tracking-wide text-slate-500">
              Câu hỏi truy vấn số liệu hoặc tri thức
            </label>
            <textarea
              id="ask-input"
              rows={3}
              value={question}
              onChange={(e) => setQuestion(e.target.value)}
              placeholder="Ví dụ: Doanh thu CN Hà Nội hôm qua bao nhiêu?"
              className="w-full rounded-md border border-slate-200 bg-slate-50/60 px-3 py-2 text-sm text-slate-900 placeholder:text-slate-400 focus:border-slate-900 focus:bg-white focus:outline-none resize-none"
            />
            {attachments.length > 0 && (
              <div className="flex flex-wrap gap-2">
                {attachments.map((att, idx) => (
                  <div
                    key={`${att.name ?? 'img'}-${idx}`}
                    className="inline-flex items-center gap-1.5 rounded-md border border-slate-200 bg-slate-50 px-2 py-1 text-xs text-slate-700"
                  >
                    {att.data_uri && (
                      <img src={att.data_uri} alt={att.name ?? 'attachment'} className="h-6 w-6 rounded object-cover" />
                    )}
                    <span className="max-w-36 truncate">{att.name ?? `Ảnh #${idx + 1}`}</span>
                    <button
                      type="button"
                      onClick={() => setAttachments((prev) => prev.filter((_, i) => i !== idx))}
                      className="text-slate-400 hover:text-rose-600 cursor-pointer"
                    >
                      <X className="h-3.5 w-3.5" />
                    </button>
                  </div>
                ))}
              </div>
            )}
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex flex-wrap items-center gap-3">
                <label className="inline-flex items-center gap-2 text-xs text-slate-600 cursor-pointer select-none">
                  <input
                    type="checkbox"
                    checked={useStream}
                    onChange={(e) => setUseStream(e.target.checked)}
                    className="h-3.5 w-3.5 rounded border-slate-300 text-slate-900"
                  />
                  <span>Streaming SSE (`/v1/ask/stream`)</span>
                </label>
                {policy.enabled && (
                  <>
                    <input
                      ref={fileInputRef}
                      type="file"
                      accept={policy.accept}
                      multiple
                      onChange={handleAttachImages}
                      className="hidden"
                    />
                    <button
                      type="button"
                      disabled={attachments.length >= 4 || askMutation.isPending}
                      onClick={() => fileInputRef.current?.click()}
                      className="inline-flex items-center gap-1.5 rounded-md border border-slate-200 bg-white px-2.5 py-1 text-xs font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-40 cursor-pointer"
                    >
                      <ImagePlus className="h-3.5 w-3.5" />
                      {policy.buttonLabel} ({attachments.length}/4)
                    </button>
                  </>
                )}
                {policy.outputKinds.length > 0 && (
                  <select
                    aria-label="Loại đầu ra yêu cầu"
                    value={requestedOutput}
                    onChange={(e) => setRequestedOutput(e.target.value as OutputKind | '')}
                    className="rounded-md border border-slate-200 bg-white px-2 py-1 text-xs text-slate-700"
                  >
                    <option value="">Đầu ra: Văn bản</option>
                    {policy.outputKinds.map((k) => (
                      <option key={k} value={k}>
                        Đầu ra: {k === 'image' ? 'Ảnh' : k === 'file' ? 'Tệp' : 'Video'}
                      </option>
                    ))}
                  </select>
                )}
                <span className="text-[11px] text-slate-500" data-testid="bot-capability-summary">
                  Bot hỗ trợ: {policy.summary.join(' · ')}
                </span>
              </div>
              <button
                type="submit"
                disabled={askMutation.isPending || (!question.trim() && attachments.length === 0)}
                className="inline-flex items-center gap-2 rounded-md bg-slate-900 px-3.5 py-2 text-sm font-medium text-white hover:bg-slate-800 disabled:opacity-50 disabled:cursor-not-allowed transition-colors cursor-pointer"
              >
                {askMutation.isPending ? (
                  <Loader2 className="h-4 w-4 animate-spin" />
                ) : (
                  <Send className="h-4 w-4" />
                )}
                Gửi truy vấn
              </button>
            </div>
            {askMutation.isPending && streamStage && (
              <div className="rounded-md border border-blue-200 bg-blue-50/70 px-3 py-2 flex flex-wrap items-center gap-2 text-[11px] text-blue-900">
                <Loader2 className="h-3.5 w-3.5 animate-spin text-blue-600 shrink-0" />
                {[
                  { id: 's0_s3_guard', label: 'S0–S3 Bảo mật & Hạn mức' },
                  { id: 's4_s9_pipeline', label: 'S4–S9 Chứng cứ & Kiểm định S9' },
                  { id: 's10_persist', label: 'S10 Lưu vết SHA-256' },
                ].map((step) => {
                  const active = streamStage === step.id
                  return (
                    <span
                      key={step.id}
                      className={`rounded px-2 py-0.5 font-mono ${
                        active ? 'bg-blue-600 text-white font-semibold' : 'bg-white/80 text-blue-700'
                      }`}
                    >
                      {step.label}
                    </span>
                  )
                })}
              </div>
            )}
          </form>

          {activeTurn ? (
            <div className="rounded-lg border border-slate-200 bg-white divide-y divide-slate-200">
              <div className="p-4 flex flex-wrap items-center justify-between gap-2">
                <div className="text-sm font-medium text-slate-900">{activeTurn.question}</div>
                <div className="flex items-center gap-2">
                  {activeTurn.latencyMs > 0 && (
                    <StatusBadge tone="neutral" mono>
                      {activeTurn.latencyMs} ms
                    </StatusBadge>
                  )}
                  {activeTurn.response && (
                    <>
                      <StatusBadge tone={toneForOutcome(activeTurn.response.outcome)} mono>
                        {activeTurn.response.outcome}
                      </StatusBadge>
                      <StatusBadge tone="info" mono>
                        {activeTurn.response.route}
                      </StatusBadge>
                    </>
                  )}
                </div>
              </div>

              <div className="p-5 space-y-4">
                {activeTurn.error ? (
                  <div className="rounded-md border border-rose-200 bg-rose-50 p-3.5 text-sm text-rose-900 flex items-start gap-2.5">
                    <ShieldAlert className="h-4 w-4 mt-0.5 shrink-0 text-rose-600" />
                    <div className="space-y-1">
                      <div className="font-medium">{activeTurn.error}</div>
                      {activeTurn.fault && (
                        <div className="text-xs font-mono text-rose-700">
                          fault: {activeTurn.fault}
                        </div>
                      )}
                    </div>
                  </div>
                ) : activeTurn.response ? (
                  <>
                    <div className="text-sm leading-relaxed text-slate-800 whitespace-pre-wrap">
                      {activeTurn.response.answer || '(Không có nội dung câu trả lời)'}
                    </div>

                    {activeTurn.response.observations && activeTurn.response.observations.length > 0 && (
                      <div className="rounded-md border border-sky-200 bg-sky-50/70 p-3.5 space-y-2">
                        <div className="flex items-center gap-1.5 text-xs font-semibold uppercase tracking-wide text-sky-900">
                          <Eye className="h-3.5 w-3.5" />
                          Kiểm toán Node Vision/OCR (S0 Pre-Processor)
                        </div>
                        {activeTurn.response.observations.map((obs, idx) => (
                          <div key={idx} className="rounded border border-sky-200/80 bg-white p-2.5 text-xs space-y-1">
                            <div className="flex flex-wrap items-center justify-between gap-2">
                              <span className="font-mono font-semibold text-slate-800">
                                {obs.name || `${obs.kind} #${idx + 1}`}
                              </span>
                              <div className="flex items-center gap-1.5">
                                {obs.model && (
                                  <StatusBadge tone="info" mono>
                                    {obs.model}
                                  </StatusBadge>
                                )}
                                {obs.blocked && (
                                  <StatusBadge tone="danger" mono>
                                    {obs.block_reason || 'BLOCKED'}
                                  </StatusBadge>
                                )}
                              </div>
                            </div>
                            {obs.visual_summary && (
                              <div className="text-slate-700">
                                <strong>Mô tả:</strong> {obs.visual_summary}
                              </div>
                            )}
                            {obs.ocr_text && (
                              <div className="text-slate-600 font-mono text-[11px] whitespace-pre-wrap">
                                <strong>OCR (đã DLP scrub):</strong> {obs.ocr_text}
                              </div>
                            )}
                          </div>
                        ))}
                      </div>
                    )}

                    {activeTurn.response.clarification && (
                      <div className="rounded-md border border-amber-200 bg-amber-50 p-3.5 space-y-2">
                        <div className="text-xs font-semibold uppercase tracking-wide text-amber-800">
                          Cần làm rõ (Clarification)
                        </div>
                        <div className="text-sm text-amber-950">
                          {activeTurn.response.clarification.question}
                        </div>
                        {activeTurn.response.clarification.candidates &&
                          activeTurn.response.clarification.candidates.length > 0 && (
                            <div className="flex flex-wrap gap-1.5 pt-1">
                              {activeTurn.response.clarification.candidates.map((c) => (
                                <button
                                  key={c.id}
                                  type="button"
                                  onClick={() => setQuestion(`${activeTurn.question} (${c.name})`)}
                                  className="rounded border border-amber-300 bg-white px-2 py-1 text-xs font-medium text-amber-900 hover:bg-amber-100"
                                >
                                  {c.name} <span className="font-mono text-amber-700">[{c.id}]</span>
                                </button>
                              ))}
                            </div>
                          )}
                      </div>
                    )}

                    <div className="pt-2 flex flex-wrap items-center gap-3 text-xs text-slate-500">
                      <span>
                        Intent:{' '}
                        <code className="font-mono text-slate-800">
                          {activeTurn.response.intent || '-'}
                        </code>
                      </span>
                      <span>
                        Verdict:{' '}
                        <StatusBadge
                          tone={activeTurn.response.verdict.pass ? 'success' : 'danger'}
                          mono
                        >
                          {activeTurn.response.verdict.pass ? 'PASS' : 'BLOCK'} /{' '}
                          {activeTurn.response.verdict.action}
                        </StatusBadge>
                      </span>
                      {activeTurn.response.pack_version && (
                        <span className="font-mono">
                          pack: {activeTurn.response.pack_version.slice(0, 12)}
                        </span>
                      )}
                      {activeTurn.response.trace_id && (
                        <button
                          type="button"
                          onClick={() => setInspectTraceId(activeTurn.response!.trace_id!)}
                          className="inline-flex items-center gap-1 rounded border border-blue-200 bg-blue-50 px-2 py-0.5 font-mono text-blue-700 hover:bg-blue-100 cursor-pointer"
                        >
                          <Activity className="h-3 w-3" />
                          X-Ray S0–S10 ({activeTurn.response.trace_id.slice(0, 8)})
                        </button>
                      )}
                    </div>
                    <MediaPreviewGallery
                      urls={extractSafeImageUrls([activeTurn.response.answer])}
                    />
                  </>
                ) : null}
              </div>
            </div>
          ) : roomContextQuery.data && roomContextQuery.data.messages.length > 0 ? (
            <div className="rounded-lg border border-slate-200 bg-white divide-y divide-slate-100">
              <div className="px-4 py-2.5 text-xs font-medium uppercase tracking-wide text-slate-500">
                Lịch sử phòng ({roomContextQuery.data.messages.length} tin)
              </div>
              {roomContextQuery.data.messages.map((msg, idx) => (
                <div key={`${msg.at ?? idx}-${idx}`} className="px-4 py-3 space-y-1 text-sm">
                  <div className="flex items-center justify-between gap-2 text-[11px] font-mono text-slate-500">
                    <span>{msg.role}</span>
                    {msg.trace_id && (
                      <button
                        type="button"
                        onClick={() => setInspectTraceId(msg.trace_id!)}
                        className="text-blue-600 hover:underline cursor-pointer"
                      >
                        X-Ray ({msg.trace_id.slice(0, 8)})
                      </button>
                    )}
                  </div>
                  <div className="whitespace-pre-wrap text-slate-800">{msg.text}</div>
                </div>
              ))}
            </div>
          ) : (
            <div className="rounded-lg border border-dashed border-slate-300 bg-white/60 p-8 text-center text-sm text-slate-500">
              Nhập câu hỏi ở trên để kiểm tra luồng Phase 1 → Phase 2 → Phase 3 và xem chuỗi bằng chứng.
            </div>
          )}

          {askHistory.length > 1 && (
            <div className="rounded-lg border border-slate-200 bg-white">
              <div className="px-4 py-2.5 border-b border-slate-200 text-xs font-medium uppercase tracking-wide text-slate-500">
                Lịch sử phiên ({askHistory.length})
              </div>
              <ul className="divide-y divide-slate-100">
                {askHistory.map((item) => (
                  <li key={item.id}>
                    <button
                      type="button"
                      onClick={() => setSelectedId(item.id)}
                      className={`w-full px-4 py-2.5 text-left flex items-center justify-between gap-3 text-sm hover:bg-slate-50 ${
                        activeTurn?.id === item.id ? 'bg-slate-50 font-medium' : ''
                      }`}
                    >
                      <span className="truncate text-slate-800">{item.question}</span>
                      <div className="flex items-center gap-2 shrink-0">
                        {item.response ? (
                          <StatusBadge tone={toneForOutcome(item.response.outcome)} mono>
                            {item.response.outcome}
                          </StatusBadge>
                        ) : (
                          <StatusBadge tone="danger" mono>
                            ERROR
                          </StatusBadge>
                        )}
                      </div>
                    </button>
                  </li>
                ))}
              </ul>
            </div>
          )}
        </section>

        <QueryEvidenceSidebar
          response={activeTurn?.response}
          copiedId={copiedId}
          onCopy={copyText}
        />
      </div>
      <TraceXRayDrawer traceId={inspectTraceId} onClose={() => setInspectTraceId(null)} />
    </div>
  )
}
