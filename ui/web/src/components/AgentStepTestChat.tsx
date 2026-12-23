import { ArrowLeft, ArrowRight, Bot, Clock, FileText, Loader2, RotateCcw, ScanSearch, Send, Sparkles } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import type { ClientConfig } from '../api/http'
import { deleteRoomContext, postAskStream } from '../api/query'
import type { AgentRow, AskResponse } from '../api/types'
import { StatusBadge } from './StatusBadge'
import { TraceXRayDrawer } from './TraceXRayDrawer'
import { TurnEvidencePanel } from './TurnEvidencePanel'
import { Button } from './ui/Button'
import { InlineAlert } from './ui/InlineAlert'

interface ChatTurn {
  id: string
  question: string
  latencyMs: number
  pending?: boolean
  stage?: string
  response?: AskResponse
  error?: string
}

const STREAM_STAGE_LABEL: Record<string, string> = {
  s0_s3_guard: 'Đang kiểm tra yêu cầu...',
  s4_s9_pipeline: 'Bot đang tìm kiếm tài liệu và soạn câu trả lời...',
  s10_persist: 'Đang hoàn tất phản hồi...',
}

interface AgentStepTestChatProps {
  cfg: ClientConfig
  workspaceId: string
  agent: AgentRow
  onPrevStep: () => void
  onNextStep: () => void
}

function outcomeTone(outcome?: string): 'success' | 'warning' | 'danger' | 'neutral' {
  if (outcome === 'RESOLVED') return 'success'
  if (outcome === 'CLARIFICATION_REQUIRED') return 'warning'
  if (outcome === 'OUT_OF_SCOPE' || outcome === 'INSUFFICIENT_EVIDENCE') return 'neutral'
  return 'danger'
}

export function AgentStepTestChat({ cfg, workspaceId, agent, onPrevStep, onNextStep }: AgentStepTestChatProps) {
  const [sessionSeq, setSessionSeq] = useState(1)
  const [turns, setTurns] = useState<ChatTurn[]>([])
  const [input, setInput] = useState('')
  const [sending, setSending] = useState(false)
  const [errMsg, setErrMsg] = useState('')
  const [xrayTraceId, setXrayTraceId] = useState<string | null>(null)
  const scrollRef = useRef<HTMLDivElement>(null)

  const roomId = `studio-${workspaceId}-${agent.agent_id}-s${sessionSeq}`
  const scopedCfg: ClientConfig = { ...cfg, workspaceHint: workspaceId, agentHint: agent.agent_id }

  useEffect(() => {
    setTurns([])
    setErrMsg('')
    setSessionSeq((n) => n + 1)
  }, [workspaceId, agent.agent_id])

  useEffect(() => {
    if (scrollRef.current) {
      scrollRef.current.scrollTop = scrollRef.current.scrollHeight
    }
  }, [turns, sending])

  const sendQuestion = async (rawText: string) => {
    const text = rawText.trim()
    if (!text || sending) return
    setInput('')
    setErrMsg('')
    setSending(true)
    const turnId = `t-${Date.now()}-${Math.random().toString(36).slice(2, 6)}`
    const started = performance.now()
    setTurns((prev) => [...prev, { id: turnId, question: text, latencyMs: 0, pending: true }])
    try {
      const response = await postAskStream(
        scopedCfg,
        {
          text,
          conversation_id: roomId,
          message_id: turnId,
        },
        {
          onStatus: (stage) => {
            setTurns((prev) => prev.map((t) => (t.id === turnId ? { ...t, stage } : t)))
          },
        },
      )
      const elapsed = Math.round(performance.now() - started)
      setTurns((prev) =>
        prev.map((t) => (t.id === turnId ? { ...t, pending: false, stage: undefined, latencyMs: elapsed, response } : t)),
      )
    } catch (e) {
      const msg = e instanceof Error ? e.message : 'Không thể gửi câu hỏi tới Bot.'
      setErrMsg(msg)
      const elapsed = Math.round(performance.now() - started)
      setTurns((prev) =>
        prev.map((t) => (t.id === turnId ? { ...t, pending: false, latencyMs: elapsed, error: msg } : t)),
      )
    } finally {
      setSending(false)
    }
  }

  const handleNewSession = async () => {
    try {
      await deleteRoomContext(scopedCfg, roomId)
    } catch {
      // ignore if room was never persisted
    }
    setTurns([])
    setErrMsg('')
    setSessionSeq((n) => n + 1)
  }

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2 rounded-card border border-line bg-surface-muted px-3.5 py-2.5 text-xs">
        <div className="flex items-center gap-2 min-w-0">
          <Bot className="w-4 h-4 text-accent shrink-0" />
          <span className="font-medium text-ink truncate">
            Đang test trực tiếp: {agent.name}
          </span>
          <StatusBadge tone={agent.status === 'active' ? 'success' : 'warning'}>{agent.status}</StatusBadge>
        </div>
        <Button variant="ghost" size="sm" onClick={handleNewSession} disabled={sending}>
          <RotateCcw className="w-3.5 h-3.5" />
          Phiên mới
        </Button>
      </div>

      {errMsg && <InlineAlert tone="danger">{errMsg}</InlineAlert>}

      <div
        ref={scrollRef}
        className="rounded-card border border-line bg-surface p-4 min-h-[360px] max-h-[520px] overflow-y-auto space-y-4"
      >
        {turns.length === 0 && !sending && (
          <div className="h-[300px] flex flex-col items-center justify-center text-center text-ink-muted space-y-2">
            <Sparkles className="w-7 h-7 text-accent/70" />
            <p className="text-sm font-medium text-ink">Hội thoại thử nghiệm riêng cho Bot "{agent.name}"</p>
            <p className="text-xs max-w-md">
              Mọi tin nhắn được gắn cứng vào kho tri thức của Bot này, giữ mạch hội thoại nhiều lượt và cho phép xem trực tiếp chunks đưa vào LLM cùng X-Ray Trace từng chặng.
            </p>
          </div>
        )}

        {turns.map((turn) => (
          <div key={turn.id} className="space-y-2.5">
            <div className="flex justify-end">
              <div className="max-w-[82%] rounded-card bg-accent text-white px-3.5 py-2 text-xs whitespace-pre-wrap">
                {turn.question}
              </div>
            </div>

            <div className="flex justify-start">
              <div className="max-w-[92%] w-full sm:w-auto rounded-card border border-line bg-surface-muted px-3.5 py-2.5 space-y-2">
                {turn.pending ? (
                  <div className="flex items-center gap-2 text-xs text-ink-muted py-0.5">
                    <Loader2 className="w-3.5 h-3.5 animate-spin text-accent shrink-0" />
                    <span>{(turn.stage && STREAM_STAGE_LABEL[turn.stage]) || 'Bot đang suy luận...'}</span>
                  </div>
                ) : turn.error ? (
                  <p className="text-xs text-danger">{turn.error}</p>
                ) : (
                  <>
                    <div className="flex flex-wrap items-center gap-1.5 text-[11px] text-ink-subtle">
                      <StatusBadge tone={outcomeTone(turn.response?.outcome)}>
                        {turn.response?.outcome ?? 'UNKNOWN'}
                      </StatusBadge>
                      <span className="inline-flex items-center gap-1">
                        <Clock className="w-3 h-3" />
                        {turn.latencyMs}ms
                      </span>
                      {turn.response?.trace_id && (
                        <button
                          type="button"
                          onClick={() => setXrayTraceId(turn.response!.trace_id)}
                          className="ml-auto inline-flex items-center gap-1 text-accent hover:underline font-medium cursor-pointer"
                        >
                          <ScanSearch className="w-3 h-3" />
                          X-Ray Trace
                        </button>
                      )}
                    </div>

                    <p className="text-xs text-ink whitespace-pre-wrap leading-relaxed">
                      {turn.response?.answer || '(Không có nội dung phản hồi)'}
                    </p>

                    {turn.response?.quick_replies && turn.response.quick_replies.length > 0 && (
                      <div className="flex flex-wrap gap-1.5 pt-1">
                        {turn.response.quick_replies.map((qr) => (
                          <button
                            key={qr}
                            type="button"
                            disabled={sending}
                            onClick={() => sendQuestion(qr)}
                            className="px-2.5 py-1 rounded-full border border-accent/40 bg-surface text-accent text-xs hover:bg-accent-soft transition-colors cursor-pointer"
                          >
                            {qr}
                          </button>
                        ))}
                      </div>
                    )}

                    {turn.response?.citations && turn.response.citations.length > 0 && (
                      <div className="flex flex-wrap gap-1.5 pt-1 border-t border-line/60">
                        {turn.response.citations.map((c) => (
                          <span
                            key={c.evidence_id}
                            className="inline-flex items-center gap-1 rounded bg-surface px-1.5 py-0.5 text-[10px] text-ink-muted border border-line"
                          >
                            <FileText className="w-2.5 h-2.5" />
                            {c.source?.name || 'Tài liệu'}
                          </span>
                        ))}
                      </div>
                    )}

                    {turn.response && <TurnEvidencePanel cfg={scopedCfg} response={turn.response} />}
                  </>
                )}
              </div>
            </div>
          </div>
        ))}
      </div>

      <form
        onSubmit={(e) => {
          e.preventDefault()
          void sendQuestion(input)
        }}
        className="flex items-center gap-2"
      >
        <input
          className="flex-1 rounded-control border border-line bg-surface px-3 py-2 text-xs text-ink focus:border-ink focus:outline-none"
          placeholder={`Nhập câu hỏi test như khách hàng thật cho "${agent.name}"...`}
          value={input}
          disabled={sending}
          onChange={(e) => setInput(e.target.value)}
        />
        <Button type="submit" variant="primary" disabled={sending || !input.trim()}>
          {sending ? <Loader2 className="w-3.5 h-3.5 animate-spin" /> : <Send className="w-3.5 h-3.5" />}
          Gửi
        </Button>
      </form>

      <div className="flex items-center justify-between pt-2 border-t border-line">
        <Button variant="ghost" onClick={onPrevStep}>
          <ArrowLeft className="w-3.5 h-3.5" />
          Quay lại Bước 3 (Harness)
        </Button>
        <Button variant="secondary" onClick={onNextStep}>
          Tiếp tục Bước 5 (API Key)
          <ArrowRight className="w-3.5 h-3.5" />
        </Button>
      </div>

      <TraceXRayDrawer
        traceId={xrayTraceId}
        onClose={() => setXrayTraceId(null)}
      />
    </div>
  )
}
