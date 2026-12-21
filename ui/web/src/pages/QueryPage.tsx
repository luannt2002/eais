import { useMutation, useQuery } from '@tanstack/react-query'
import { Check, ImagePlus, Link2, MessageSquareText, RotateCcw, Send, X } from 'lucide-react'
import { useEffect, useMemo, useRef, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { ApiError, deleteRoomContext, getRoomContext, postAsk, postAskStream } from '../api/client'
import { getTenantConfig } from '../api/governance'
import type { Attachment, OutputKind } from '../api/types'
import { attachmentPolicy, isAttachmentAllowed } from '../components/query/attachmentPolicy'
import { ConfirmActionCard } from '../components/query/ConfirmActionCard'
import { QueryMessageFeed } from '../components/query/QueryMessageFeed'
import { WorkingBriefPanel } from '../components/query/WorkingBriefPanel'
import { QueryEvidenceSidebar } from '../components/QueryEvidenceSidebar'
import { StatusBadge } from '../components/StatusBadge'
import { TraceXRayDrawer } from '../components/TraceXRayDrawer'
import { Button } from '../components/ui/Button'
import { InlineAlert } from '../components/ui/InlineAlert'
import { PageHeader } from '../components/ui/PageHeader'
import { SplitPane } from '../components/ui/SplitPane'
import { decodeJwtPayload, useSessionStore } from '../store/session'

const ROOM_PAGE_STEP = 10

export function QueryPage() {
  const { baseUrl, token, tenantHint, askHistory, addAskTurn, clearHistory } = useSessionStore()
  const [searchParams, setSearchParams] = useSearchParams()
  const [question, setQuestion] = useState('')
  const [selectedId, setSelectedId] = useState<string | null>(null)
  const [selectedRoomTraceId, setSelectedRoomTraceId] = useState<string | null>(null)
  const [copiedId, setCopiedId] = useState<string | null>(null)
  const [copiedLink, setCopiedLink] = useState(false)
  const [inspectTraceId, setInspectTraceId] = useState<string | null>(() => searchParams.get('trace'))
  const [useStream, setUseStream] = useState(true)
  const [streamStage, setStreamStage] = useState<string | null>(null)
  const [resetNotice, setResetNotice] = useState<string | null>(null)
  const [customRoomId, setCustomRoomId] = useState(() => searchParams.get('room') ?? '')
  const [attachments, setAttachments] = useState<Attachment[]>([])
  const [requestedOutput, setRequestedOutput] = useState<OutputKind | ''>('')
  const [rightTab, setRightTab] = useState<'evidence' | 'brief' | 'confirm'>('evidence')
  const [visibleRoomCount, setVisibleRoomCount] = useState(ROOM_PAGE_STEP)
  const fileInputRef = useRef<HTMLInputElement | null>(null)
  const chatEndRef = useRef<HTMLDivElement | null>(null)

  const claims = decodeJwtPayload(token)
  const activeTenant = tenantHint || claims?.tenant_id || 'default'
  const activeUser = claims?.sub || 'console-user'
  const defaultRoomId = `${activeTenant}:web:user:${activeUser}`
  const roomId = customRoomId.trim() || defaultRoomId

  const configQuery = useQuery({
    queryKey: ['tenant-config', baseUrl, activeTenant],
    queryFn: () => getTenantConfig({ baseUrl, token, tenantHint }),
    enabled: Boolean(token),
    staleTime: 15_000,
  })
  const policy = attachmentPolicy(configQuery.data?.bundle.capabilities)

  useEffect(() => {
    const next = new URLSearchParams(searchParams)
    let changed = false
    if (next.has('tenant')) {
      next.delete('tenant')
      changed = true
    }
    if (customRoomId.trim()) {
      if (next.get('room') !== customRoomId.trim()) {
        next.set('room', customRoomId.trim())
        changed = true
      }
    } else if (next.has('room')) {
      next.delete('room')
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
  }, [customRoomId, inspectTraceId, searchParams, setSearchParams])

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
      setSelectedRoomTraceId(null)
      setVisibleRoomCount(ROOM_PAGE_STEP)
      void roomContextQuery.refetch()
      setResetNotice(`Đã làm mới ngữ cảnh phòng (${data.reset_count} lần) — nhật ký kiểm toán vẫn được giữ nguyên.`)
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
      setSelectedRoomTraceId(null)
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

  const chronologicalTurns = useMemo(() => [...askHistory].reverse(), [askHistory])
  const allRoomMessages = roomContextQuery.data?.messages ?? []
  const hiddenRoomCount = Math.max(0, allRoomMessages.length - visibleRoomCount)
  const visibleRoomMessages = useMemo(
    () => allRoomMessages.slice(-visibleRoomCount),
    [allRoomMessages, visibleRoomCount],
  )

  useEffect(() => {
    chatEndRef.current?.scrollIntoView({ behavior: 'smooth' })
  }, [chronologicalTurns.length, askMutation.isPending])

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
      <PageHeader
        icon={MessageSquareText}
        title="Bot Playground (Admin Test)"
        subtitle="Truy vấn tài liệu & số liệu DB qua chuỗi kiểm định S0–S10."
        actions={
          <div className="flex flex-wrap items-center gap-2 text-xs">
            <input
              type="text"
              value={customRoomId}
              onChange={(e) => setCustomRoomId(e.target.value)}
              placeholder="Mã phòng tùy chỉnh..."
              title={`Mặc định: ${defaultRoomId}`}
              className="w-full sm:w-48 h-8 rounded-control border border-line bg-surface-muted px-2.5 font-mono text-xs text-ink placeholder:text-ink-subtle focus:border-ink focus:bg-surface focus:outline-none"
            />
            <Button
              variant="secondary"
              size="sm"
              icon={copiedLink ? <Check className="h-3.5 w-3.5 text-ok" /> : <Link2 className="h-3.5 w-3.5" />}
              onClick={() => {
                const url = new URL(window.location.href)
                url.searchParams.delete('tenant')
                if (customRoomId.trim()) url.searchParams.set('room', customRoomId.trim())
                const shareTrace = activeTurn?.response?.trace_id || selectedRoomTraceId
                if (shareTrace) url.searchParams.set('trace', shareTrace)
                void navigator.clipboard.writeText(url.toString())
                setCopiedLink(true)
                setTimeout(() => setCopiedLink(false), 1800)
              }}
            >
              {copiedLink ? 'Đã chép link' : 'Chép link'}
            </Button>
            <Button
              variant="secondary"
              size="sm"
              loading={resetRoomMutation.isPending}
              icon={<RotateCcw className="h-3.5 w-3.5" />}
              onClick={() => resetRoomMutation.mutate()}
            >
              Làm mới phòng
            </Button>
          </div>
        }
      />

      {resetNotice && (
        <div className="px-4 sm:px-6 pt-3">
          <InlineAlert tone="success">{resetNotice}</InlineAlert>
        </div>
      )}

      <div className="flex-1 min-h-0 overflow-y-auto lg:overflow-hidden p-4 sm:p-6">
        <div className="max-w-7xl mx-auto lg:h-[calc(100vh-9.5rem)] lg:min-h-[520px]">
          <SplitPane
            storageKey="eais.query.split"
            defaultWidth={600}
            minWidth={360}
            maxWidth={860}
            minRightWidth={320}
            className="lg:h-full gap-4 lg:gap-0"
            left={
              <div className="h-[68vh] lg:h-full rounded-card border border-line bg-surface shadow-card flex flex-col overflow-hidden">
                <div className="px-4 py-2.5 border-b border-line bg-surface-muted/40 flex items-center justify-between gap-2 shrink-0">
                  <div className="flex items-center gap-2 min-w-0 text-xs">
                    <span className="font-semibold text-ink whitespace-nowrap">Hội thoại</span>
                    <span className="font-mono text-[11px] text-ink-subtle truncate" title={roomId}>
                      {roomId}
                    </span>
                  </div>
                  <div className="flex items-center gap-1.5 shrink-0">
                    {allRoomMessages.length > 0 && (
                      <StatusBadge tone="neutral" mono>
                        {allRoomMessages.length} tin đã lưu
                      </StatusBadge>
                    )}
                    {askHistory.length > 0 && (
                      <StatusBadge tone="info" mono>
                        {askHistory.length} lượt phiên này
                      </StatusBadge>
                    )}
                  </div>
                </div>

                <div className="flex-1 min-h-0 overflow-y-auto p-4 space-y-3">
                  <QueryMessageFeed
                    chronologicalTurns={chronologicalTurns}
                    visibleRoomMessages={visibleRoomMessages}
                    hiddenRoomCount={hiddenRoomCount}
                    roomPageStep={ROOM_PAGE_STEP}
                    activeTurnId={activeTurn?.id ?? null}
                    selectedRoomTraceId={selectedRoomTraceId}
                    isPending={askMutation.isPending}
                    streamStage={streamStage}
                    chatEndRef={chatEndRef}
                    onLoadOlder={() => setVisibleRoomCount((c) => c + ROOM_PAGE_STEP)}
                    onSelectTurn={(id) => {
                      setSelectedId(id)
                      setSelectedRoomTraceId(null)
                    }}
                    onSelectRoomTrace={(tid) => setSelectedRoomTraceId(tid)}
                    onInspectTrace={(tid) => setInspectTraceId(tid)}
                    onPickClarification={(q) => setQuestion(q)}
                  />
                </div>

                <form
                  onSubmit={handleSubmit}
                  className="shrink-0 border-t border-line bg-surface p-3 space-y-2.5"
                >
                  {attachments.length > 0 && (
                    <div className="flex flex-wrap gap-1.5">
                      {attachments.map((att, idx) => (
                        <div
                          key={`${att.name ?? 'img'}-${idx}`}
                          className="inline-flex items-center gap-1.5 rounded-control border border-line bg-surface-muted px-2 py-1 text-xs text-ink"
                        >
                          {att.data_uri && (
                            <img src={att.data_uri} alt={att.name ?? 'attachment'} className="h-5 w-5 rounded object-cover" />
                          )}
                          <span className="max-w-32 truncate">{att.name ?? `Tệp #${idx + 1}`}</span>
                          <button
                            type="button"
                            onClick={() => setAttachments((prev) => prev.filter((_, i) => i !== idx))}
                            className="text-ink-subtle hover:text-danger cursor-pointer"
                          >
                            <X className="h-3 w-3" />
                          </button>
                        </div>
                      ))}
                    </div>
                  )}

                  <textarea
                    id="ask-input"
                    rows={2}
                    value={question}
                    onChange={(e) => setQuestion(e.target.value)}
                    onKeyDown={(e) => {
                      if (e.key === 'Enter' && !e.shiftKey) {
                        e.preventDefault()
                        handleSubmit(e)
                      }
                    }}
                    placeholder="Nhập câu hỏi truy vấn số liệu hoặc tài liệu... (Enter để gửi, Shift+Enter xuống dòng)"
                    className="w-full rounded-control border border-line-strong bg-surface-muted/40 px-3 py-2 text-sm text-ink placeholder:text-ink-subtle focus:border-ink focus:bg-surface focus:outline-none resize-none"
                  />

                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="flex flex-wrap items-center gap-2.5">
                      <label className="inline-flex items-center gap-1.5 text-xs text-ink-muted cursor-pointer select-none">
                        <input
                          type="checkbox"
                          checked={useStream}
                          onChange={(e) => setUseStream(e.target.checked)}
                          className="h-3.5 w-3.5 rounded border-line-strong accent-accent"
                        />
                        <span>Streaming SSE</span>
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
                          <Button
                            type="button"
                            variant="secondary"
                            size="sm"
                            disabled={attachments.length >= 4 || askMutation.isPending}
                            icon={<ImagePlus className="h-3.5 w-3.5" />}
                            onClick={() => fileInputRef.current?.click()}
                          >
                            {policy.buttonLabel} ({attachments.length}/4)
                          </Button>
                        </>
                      )}

                      {policy.outputKinds.length > 0 && (
                        <select
                          aria-label="Loại đầu ra yêu cầu"
                          value={requestedOutput}
                          onChange={(e) => setRequestedOutput(e.target.value as OutputKind | '')}
                          className="h-8 rounded-control border border-line bg-surface px-2 text-xs text-ink"
                        >
                          <option value="">Đầu ra: Văn bản</option>
                          {policy.outputKinds.map((k) => (
                            <option key={k} value={k}>
                              Đầu ra: {k === 'image' ? 'Ảnh' : k === 'file' ? 'Tệp' : 'Video'}
                            </option>
                          ))}
                        </select>
                      )}
                    </div>

                    <Button
                      type="submit"
                      variant="brand"
                      size="sm"
                      loading={askMutation.isPending}
                      disabled={askMutation.isPending || (!question.trim() && attachments.length === 0)}
                      icon={<Send className="h-3.5 w-3.5" />}
                    >
                      Gửi truy vấn
                    </Button>
                  </div>
                </form>
              </div>
            }
            right={
              <div className="min-h-[320px] lg:h-full lg:pl-2 flex flex-col gap-2">
                <div className="inline-flex rounded-control border border-line bg-surface-muted/50 p-0.5 self-start shrink-0">
                  {(
                    [
                      ['evidence', 'Bằng chứng'],
                      ['brief', 'Bộ nhớ (Brief)'],
                      ['confirm', 'Xác nhận'],
                    ] as const
                  ).map(([id, label]) => (
                    <button
                      key={id}
                      type="button"
                      onClick={() => setRightTab(id)}
                      className={`px-2.5 py-1 text-xs font-medium rounded-control cursor-pointer transition-colors ${
                        rightTab === id
                          ? 'bg-surface text-ink shadow-sm'
                          : 'text-ink-muted hover:text-ink'
                      }`}
                    >
                      {label}
                    </button>
                  ))}
                </div>
                <div className="flex-1 min-h-0">
                  {rightTab === 'evidence' && (
                    <QueryEvidenceSidebar
                      response={activeTurn?.response}
                      selectedTraceId={selectedRoomTraceId}
                      copiedId={copiedId}
                      onCopy={copyText}
                    />
                  )}
                  {rightTab === 'brief' && <WorkingBriefPanel />}
                  {rightTab === 'confirm' && <ConfirmActionCard />}
                </div>
              </div>
            }
          />
        </div>
      </div>

      <TraceXRayDrawer traceId={inspectTraceId} onClose={() => setInspectTraceId(null)} />
    </div>
  )
}
