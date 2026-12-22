import { Activity, ChevronUp, Eye, Loader2, MessageSquareText, ShieldAlert } from 'lucide-react'
import type { RefObject } from 'react'
import type { RoomContextMessage } from '../../api/query'
import type { AskTurn } from '../../store/session'
import { extractSafeImageUrls, MediaPreviewGallery } from '../MediaPreviewGallery'
import { StatusBadge, toneForOutcome } from '../StatusBadge'
import { Button } from '../ui/Button'

interface QueryMessageFeedProps {
  chronologicalTurns: AskTurn[]
  visibleRoomMessages: RoomContextMessage[]
  hiddenRoomCount: number
  roomPageStep: number
  activeTurnId: string | null
  selectedRoomTraceId: string | null
  isPending: boolean
  streamStage: string | null
  chatEndRef: RefObject<HTMLDivElement | null>
  onLoadOlder: () => void
  onSelectTurn: (id: string) => void
  onSelectRoomTrace: (traceId: string) => void
  onInspectTrace: (traceId: string) => void
  onPickClarification: (nextQuestion: string) => void
}

export function QueryMessageFeed({
  chronologicalTurns,
  visibleRoomMessages,
  hiddenRoomCount,
  roomPageStep,
  activeTurnId,
  selectedRoomTraceId,
  isPending,
  streamStage,
  chatEndRef,
  onLoadOlder,
  onSelectTurn,
  onSelectRoomTrace,
  onInspectTrace,
  onPickClarification,
}: QueryMessageFeedProps) {
  if (chronologicalTurns.length === 0 && visibleRoomMessages.length === 0) {
    return (
      <div className="h-full flex flex-col items-center justify-center text-center px-6 py-10 space-y-2">
        <MessageSquareText className="h-9 w-9 text-ink-subtle/60" />
        <div className="text-sm font-medium text-ink">Bắt đầu phiên hỏi đáp có kiểm soát</div>
        <p className="text-xs text-ink-muted max-w-md">
          Mọi câu trả lời đều đi qua chuỗi kiểm toán S0–S10 và hiển thị trích dẫn nguồn ở khung bên phải.
        </p>
      </div>
    )
  }

  return (
    <>
      {chronologicalTurns.length === 0 && hiddenRoomCount > 0 && (
        <div className="flex justify-center">
          <Button
            variant="secondary"
            size="sm"
            icon={<ChevronUp className="h-3.5 w-3.5" />}
            onClick={onLoadOlder}
          >
            Tải thêm {Math.min(roomPageStep, hiddenRoomCount)} tin cũ hơn (còn {hiddenRoomCount})
          </Button>
        </div>
      )}

      {chronologicalTurns.length === 0 &&
        visibleRoomMessages.map((msg, idx) => {
          const isUser = msg.role === 'user'
          const canSelect = !isUser && Boolean(msg.trace_id)
          const isSelected = Boolean(msg.trace_id && msg.trace_id === selectedRoomTraceId)
          return (
            <div
              key={`${msg.at ?? idx}-${idx}`}
              className={`flex flex-col ${isUser ? 'items-end' : 'items-start'}`}
            >
              <div
                onClick={() => canSelect && msg.trace_id && onSelectRoomTrace(msg.trace_id)}
                className={`max-w-[88%] rounded-2xl px-3.5 py-2.5 text-sm space-y-1.5 transition-colors ${
                  isUser
                    ? 'rounded-br-sm bg-accent-soft border border-accent/20 text-ink'
                    : isSelected
                      ? 'rounded-bl-sm bg-surface border border-accent/50 ring-1 ring-accent/20 text-ink cursor-pointer'
                      : `rounded-bl-sm bg-surface-muted/70 border border-line text-ink ${canSelect ? 'cursor-pointer hover:border-line-strong' : ''}`
                }`}
              >
                <div className="flex items-center justify-between gap-3 text-[11px] font-mono text-ink-subtle">
                  <span>{isUser ? 'Bạn' : 'Trợ lý EAIS'}</span>
                  {!isUser && msg.trace_id && (
                    <button
                      type="button"
                      onClick={(e) => {
                        e.stopPropagation()
                        onInspectTrace(msg.trace_id!)
                      }}
                      className="text-accent hover:underline cursor-pointer"
                    >
                      X-Ray ({msg.trace_id.slice(0, 8)})
                    </button>
                  )}
                </div>
                <div className="whitespace-pre-wrap leading-relaxed">{msg.text}</div>
              </div>
            </div>
          )
        })}

      {chronologicalTurns.map((turn) => {
        const isSelected = activeTurnId === turn.id
        return (
          <div key={turn.id} className="space-y-2.5">
            <div className="flex justify-end">
              <div className="max-w-[85%] rounded-2xl rounded-br-sm bg-accent-soft border border-accent/20 px-3.5 py-2.5 text-sm text-ink">
                <div className="text-[11px] font-mono text-accent mb-1">Bạn</div>
                <div className="whitespace-pre-wrap leading-relaxed">{turn.question}</div>
              </div>
            </div>

            <div className="flex justify-start">
              <div
                onClick={() => onSelectTurn(turn.id)}
                className={`max-w-[92%] rounded-2xl rounded-bl-sm border px-3.5 py-3 text-sm space-y-2.5 cursor-pointer transition-colors ${
                  isSelected
                    ? 'bg-surface border-accent/50 ring-1 ring-accent/20'
                    : 'bg-surface-muted/60 border-line hover:border-line-strong'
                }`}
              >
                <div className="flex flex-wrap items-center justify-between gap-2 text-[11px]">
                  <span className="font-mono font-medium text-ink-muted">Trợ lý EAIS</span>
                  <div className="flex flex-wrap items-center gap-1.5">
                    {turn.latencyMs > 0 && (
                      <StatusBadge tone="neutral" mono>
                        {turn.latencyMs} ms
                      </StatusBadge>
                    )}
                    {turn.response && (
                      <>
                        <StatusBadge tone={toneForOutcome(turn.response.outcome)} mono>
                          {turn.response.outcome}
                        </StatusBadge>
                        <StatusBadge tone="info" mono>
                          {turn.response.route}
                        </StatusBadge>
                      </>
                    )}
                    {turn.response?.trace_id && (
                      <button
                        type="button"
                        onClick={(e) => {
                          e.stopPropagation()
                          onInspectTrace(turn.response!.trace_id!)
                        }}
                        className="inline-flex items-center gap-1 rounded border border-accent/30 bg-accent-soft px-1.5 py-0.5 font-mono text-accent hover:opacity-80 cursor-pointer"
                      >
                        <Activity className="h-3 w-3" />
                        X-Ray
                      </button>
                    )}
                  </div>
                </div>

                {turn.error ? (
                  <div className="rounded-control border border-danger/30 bg-danger-soft p-3 text-xs text-danger flex items-start gap-2">
                    <ShieldAlert className="h-4 w-4 shrink-0 mt-0.5" />
                    <div className="space-y-0.5">
                      <div className="font-medium">{turn.error}</div>
                      {turn.fault && <div className="font-mono">fault: {turn.fault}</div>}
                    </div>
                  </div>
                ) : turn.response ? (
                  <>
                    <div className="leading-relaxed text-ink whitespace-pre-wrap">
                      {turn.response.answer || '(Không có nội dung câu trả lời)'}
                    </div>

                    {turn.response.observations && turn.response.observations.length > 0 && (
                      <div className="rounded-control border border-accent/25 bg-accent-soft/60 p-2.5 space-y-1.5 text-xs">
                        <div className="flex items-center gap-1.5 font-semibold text-accent">
                          <Eye className="h-3.5 w-3.5" />
                          Vision / OCR (S0 Pre-Processor)
                        </div>
                        {turn.response.observations.map((obs, idx) => (
                          <div key={idx} className="rounded border border-line bg-surface p-2 space-y-1">
                            <div className="flex items-center justify-between gap-2">
                              <span className="font-mono font-semibold text-ink">
                                {obs.name || `${obs.kind} #${idx + 1}`}
                              </span>
                              {obs.blocked && (
                                <StatusBadge tone="danger" mono>
                                  {obs.block_reason || 'BLOCKED'}
                                </StatusBadge>
                              )}
                            </div>
                            {obs.visual_summary && (
                              <div className="text-ink-muted">{obs.visual_summary}</div>
                            )}
                            {obs.ocr_text && (
                              <div className="font-mono text-[11px] text-ink-subtle whitespace-pre-wrap">
                                {obs.ocr_text}
                              </div>
                            )}
                          </div>
                        ))}
                      </div>
                    )}

                    {turn.response.clarification &&
                      (turn.response.clarification.question.trim() !== turn.response.answer.trim() ||
                        (turn.response.clarification.candidates?.length ?? 0) > 0) && (
                        <div className="rounded-control border border-warn/30 bg-warn-soft p-2.5 space-y-2 text-xs">
                          <div className="font-semibold text-warn">Cần làm rõ thông tin</div>
                          {turn.response.clarification.question.trim() !== turn.response.answer.trim() && (
                            <div className="text-ink">{turn.response.clarification.question}</div>
                          )}
                          {turn.response.clarification.candidates &&
                            turn.response.clarification.candidates.length > 0 && (
                              <div className="flex flex-wrap gap-1.5">
                                {turn.response.clarification.candidates.map((c) => (
                                  <button
                                    key={c.id}
                                    type="button"
                                    onClick={(e) => {
                                      e.stopPropagation()
                                      onPickClarification(`${turn.question} (${c.name})`)
                                    }}
                                    className="rounded border border-warn/40 bg-surface px-2 py-1 font-medium text-ink hover:bg-surface-muted cursor-pointer"
                                  >
                                    {c.name} <span className="font-mono text-ink-subtle">[{c.id}]</span>
                                  </button>
                                ))}
                              </div>
                            )}
                        </div>
                      )}

                    <MediaPreviewGallery urls={extractSafeImageUrls([turn.response.answer])} />
                  </>
                ) : null}
              </div>
            </div>
          </div>
        )
      })}

      {isPending && streamStage && (
        <div className="rounded-control border border-accent/30 bg-accent-soft px-3 py-2 flex flex-wrap items-center gap-2 text-[11px] text-accent">
          <Loader2 className="h-3.5 w-3.5 animate-spin shrink-0" />
          {[
            { id: 's0_s3_guard', label: 'S0–S3 Bảo mật' },
            { id: 's4_s9_pipeline', label: 'S4–S9 Chứng cứ & S9' },
            { id: 's10_persist', label: 'S10 Lưu vết SHA-256' },
          ].map((step) => (
            <span
              key={step.id}
              className={`rounded px-2 py-0.5 font-mono ${
                streamStage === step.id
                  ? 'bg-accent text-white font-semibold'
                  : 'bg-surface text-ink-muted'
              }`}
            >
              {step.label}
            </span>
          ))}
        </div>
      )}

      <div ref={chatEndRef} />
    </>
  )
}
