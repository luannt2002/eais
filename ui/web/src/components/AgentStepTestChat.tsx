import {
  Activity,
  ArrowLeft,
  ArrowRight,
  Bot,
  Check,
  ClipboardList,
  Clock,
  Copy,
  FileText,
  Layers,
  Loader2,
  MessageSquarePlus,
  RotateCcw,
  ScanSearch,
  Send,
  Sparkles,
  UserPlus,
} from 'lucide-react'
import { useEffect, useMemo, useRef, useState } from 'react'
import type { ClientConfig } from '../api/http'
import { deleteRoomContext, getRoomContext, postAskStream, postRoomSummarize } from '../api/query'
import type { AgentRow, AskResponse } from '../api/types'
import { AgentAuditDashboard } from './AgentAuditDashboard'
import { AgentQAFeedbackBoard, type FeedbackDraftSeed } from './AgentQAFeedbackBoard'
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
  streamText?: string
  response?: AskResponse
  error?: string
}

const STREAM_STAGE_LABEL: Record<string, string> = {
  cache_hit: 'Trả lời tức thì từ bộ nhớ đệm...',
  s0_s3_guard: 'Đang kiểm tra yêu cầu...',
  s4_s9_pipeline: 'Bot đang tìm kiếm tài liệu và soạn câu trả lời...',
  s10_persist: 'Đang kiểm chứng số liệu & hoàn tất...',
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

function randomConnectId(): string {
  return Math.random().toString(36).slice(2, 8)
}

export function AgentStepTestChat({ cfg, workspaceId, agent, onPrevStep, onNextStep }: AgentStepTestChatProps) {
  const [customerSeq, setCustomerSeq] = useState(1)
  const [connectId, setConnectId] = useState(() => randomConnectId())
  const [turns, setTurns] = useState<ChatTurn[]>([])
  const [input, setInput] = useState('')
  const [sending, setSending] = useState(false)
  const [errMsg, setErrMsg] = useState('')
  const [xrayTraceId, setXrayTraceId] = useState<string | null>(null)
  const [feedbackSeed, setFeedbackSeed] = useState<FeedbackDraftSeed | null>(null)
  const [bottomTab, setBottomTab] = useState<'feedback' | 'audit'>('audit')
  const [auditRefresh, setAuditRefresh] = useState(0)
  const scrollRef = useRef<HTMLDivElement>(null)

  const roomId = `studio-${workspaceId}-${agent.agent_id}-u${customerSeq}-${connectId}`
  const scopedCfg = useMemo<ClientConfig>(
    () => ({ ...cfg, workspaceHint: workspaceId, agentHint: agent.agent_id }),
    [cfg, workspaceId, agent.agent_id],
  )

  useEffect(() => {
    setTurns([])
    setErrMsg('')
    setCustomerSeq(1)
    setConnectId(randomConnectId())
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
          onDelta: (delta) => {
            setTurns((prev) =>
              prev.map((t) => (t.id === turnId ? { ...t, streamText: (t.streamText ?? '') + delta } : t)),
            )
          },
        },
      )
      const elapsed = Math.round(performance.now() - started)
      setTurns((prev) =>
        prev.map((t) =>
          t.id === turnId ? { ...t, pending: false, stage: undefined, streamText: undefined, latencyMs: elapsed, response } : t,
        ),
      )
      setAuditRefresh((n) => n + 1)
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

  const handleNewConnectRoom = () => {
    setTurns([])
    setErrMsg('')
    setCustomerSeq((n) => n + 1)
    setConnectId(randomConnectId())
    setAuditRefresh((n) => n + 1)
  }

  const [roomSummary, setRoomSummary] = useState('')
  const [summarizedCount, setSummarizedCount] = useState(0)
  const [summarizing, setSummarizing] = useState(false)
  const [copiedTurnId, setCopiedTurnId] = useState<string | null>(null)

  const handleCopyAnswer = async (turnId: string, text: string) => {
    if (!text) return
    try {
      await navigator.clipboard.writeText(text)
    } catch {
      const ta = document.createElement('textarea')
      ta.value = text
      ta.style.position = 'fixed'
      ta.style.opacity = '0'
      document.body.appendChild(ta)
      ta.select()
      document.execCommand('copy')
      document.body.removeChild(ta)
    }
    setCopiedTurnId(turnId)
    window.setTimeout(() => setCopiedTurnId((cur) => (cur === turnId ? null : cur)), 1800)
  }

  useEffect(() => {
    setRoomSummary('')
    setSummarizedCount(0)
  }, [roomId])

  useEffect(() => {
    if (turns.length === 0 || sending) return
    void getRoomContext(scopedCfg, roomId)
      .then((snap) => {
        setRoomSummary(snap.summary ?? '')
        setSummarizedCount(snap.summarized_messages ?? 0)
      })
      .catch(() => undefined)
  }, [turns.length, sending, scopedCfg, roomId])

  const handleSummarizeNow = async () => {
    setSummarizing(true)
    setErrMsg('')
    try {
      const snap = await postRoomSummarize(scopedCfg, roomId)
      setRoomSummary(snap.summary ?? '')
      setSummarizedCount(snap.summarized_messages ?? 0)
    } catch (e) {
      setErrMsg(e instanceof Error ? e.message : 'Không tóm tắt được Room.')
    } finally {
      setSummarizing(false)
    }
  }

  const handleResetCurrentRoom = async () => {
    try {
      await deleteRoomContext(scopedCfg, roomId)
    } catch {
      // ignore if room was never persisted
    }
    setTurns([])
    setRoomSummary('')
    setSummarizedCount(0)
    setErrMsg('')
  }

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2 rounded-card border border-line bg-surface-muted px-3.5 py-2.5 text-xs">
        <div className="flex flex-wrap items-center gap-2 min-w-0">
          <Bot className="w-4 h-4 text-accent shrink-0" />
          <span className="font-medium text-ink truncate">
            Đang test trực tiếp: {agent.name}
          </span>
          <StatusBadge tone={agent.status === 'active' ? 'success' : 'warning'}>{agent.status}</StatusBadge>
          <span className="font-mono text-[11px] rounded bg-surface px-2 py-0.5 border border-line text-ink-muted">
            Khách #{customerSeq} · connect:{connectId}
          </span>
        </div>
        <div className="flex items-center gap-1.5">
          <Button
            variant="secondary"
            size="sm"
            onClick={handleNewConnectRoom}
            disabled={sending}
            title="Sinh Connect ID & người nhắn mới để mở Room chat độc lập (vẫn giữ lịch sử Room cũ để Audit)"
          >
            <UserPlus className="w-3.5 h-3.5 text-accent" />
            Tạo Connect ID / Room mới
          </Button>
          <Button
            variant="secondary"
            size="sm"
            onClick={() => void handleSummarizeNow()}
            disabled={sending || summarizing || turns.length === 0}
            title="Nén các lượt cũ thành bản tóm tắt lời khách (không tốn LLM)"
          >
            {summarizing ? <Loader2 className="w-3.5 h-3.5 animate-spin" /> : <Layers className="w-3.5 h-3.5 text-accent" />}
            Tóm tắt ngay
          </Button>
          <Button variant="ghost" size="sm" onClick={handleResetCurrentRoom} disabled={sending} title="Xóa ngữ cảnh Room hiện tại">
            <RotateCcw className="w-3.5 h-3.5" />
            Reset Room này
          </Button>
        </div>
      </div>

      {errMsg && <InlineAlert tone="danger">{errMsg}</InlineAlert>}

      {roomSummary && (
        <details className="rounded-card border border-line bg-surface-muted px-3.5 py-2 text-xs">
          <summary className="cursor-pointer font-medium text-ink">
            Bản tóm tắt lời khách của Room này{summarizedCount > 0 ? ` (đã nén ${summarizedCount} tin cũ · $0 LLM)` : ''}
          </summary>
          <pre className="mt-2 whitespace-pre-wrap text-[11px] text-ink-muted font-sans">{roomSummary}</pre>
        </details>
      )}

      <div
        ref={scrollRef}
        className="rounded-card border border-line bg-surface p-4 min-h-[360px] max-h-[520px] overflow-y-auto space-y-4"
      >
        {turns.length === 0 && !sending && (
          <div className="h-[300px] flex flex-col items-center justify-center text-center text-ink-muted space-y-2">
            <Sparkles className="w-7 h-7 text-accent/70" />
            <p className="text-sm font-medium text-ink">Hội thoại thử nghiệm riêng cho Bot "{agent.name}"</p>
            <p className="text-xs max-w-md">
              Mọi tin nhắn nạp trực tiếp toàn bộ kho tri thức sạch của Bot qua Prompt Cache, giữ mạch hội thoại nhiều lượt và hỗ trợ X-Ray Trace từng chặng.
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
                  <div className="space-y-1.5 py-0.5">
                    {turn.streamText && (
                      <p className="text-xs text-ink whitespace-pre-wrap leading-relaxed">{turn.streamText}</p>
                    )}
                    <div className="flex items-center gap-2 text-[11px] text-ink-muted">
                      <Loader2 className="w-3.5 h-3.5 animate-spin text-accent shrink-0" />
                      <span>{(turn.stage && STREAM_STAGE_LABEL[turn.stage]) || 'Bot đang suy luận...'}</span>
                    </div>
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
                      <div className="ml-auto flex items-center gap-2.5">
                        {turn.response?.answer && (
                          <button
                            type="button"
                            onClick={() => void handleCopyAnswer(turn.id, turn.response?.answer ?? '')}
                            className="inline-flex items-center gap-1 text-ink-muted hover:text-ink font-medium cursor-pointer"
                            title="Sao chép nội dung câu trả lời"
                          >
                            {copiedTurnId === turn.id ? (
                              <>
                                <Check className="w-3 h-3 text-success" />
                                <span className="text-success">Đã copy</span>
                              </>
                            ) : (
                              <>
                                <Copy className="w-3 h-3" />
                                Copy
                              </>
                            )}
                          </button>
                        )}
                        <button
                          type="button"
                          onClick={() => {
                            setBottomTab('feedback')
                            setFeedbackSeed({
                              trace_id: turn.response?.trace_id,
                              conversation_id: roomId,
                              question: turn.question,
                              answer: turn.response?.answer,
                              outcome: turn.response?.outcome,
                            })
                          }}
                          className="inline-flex items-center gap-1 text-warn hover:underline font-medium cursor-pointer"
                          title="Bày tỏ quan điểm, lưu bình luận QA & theo dõi fix vào Database"
                        >
                          <MessageSquarePlus className="w-3 h-3" />
                          Ghi nhận QA
                        </button>
                        {turn.response?.trace_id && (
                          <button
                            type="button"
                            onClick={() => setXrayTraceId(turn.response!.trace_id)}
                            className="inline-flex items-center gap-1 text-accent hover:underline font-medium cursor-pointer"
                          >
                            <ScanSearch className="w-3 h-3" />
                            X-Ray Trace
                          </button>
                        )}
                      </div>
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

      <div className="space-y-2.5 pt-1">
        <div className="flex flex-wrap items-center gap-1.5 border-b border-line pb-2">
          <button
            type="button"
            onClick={() => setBottomTab('audit')}
            className={`inline-flex items-center gap-1.5 rounded-control px-3 py-1.5 text-xs font-medium border cursor-pointer transition-colors ${
              bottomTab === 'audit'
                ? 'border-accent bg-accent-soft text-accent'
                : 'border-line bg-surface-muted text-ink-muted hover:text-ink'
            }`}
          >
            <Activity className="w-3.5 h-3.5" />
            Audit tất cả Room &amp; Trace
          </button>
          <button
            type="button"
            onClick={() => setBottomTab('feedback')}
            className={`inline-flex items-center gap-1.5 rounded-control px-3 py-1.5 text-xs font-medium border cursor-pointer transition-colors ${
              bottomTab === 'feedback'
                ? 'border-accent bg-accent-soft text-accent'
                : 'border-line bg-surface-muted text-ink-muted hover:text-ink'
            }`}
          >
            <ClipboardList className="w-3.5 h-3.5" />
            Sổ ghi nhận QA &amp; Trạng thái Fix
          </button>
        </div>

        {bottomTab === 'audit' ? (
          <AgentAuditDashboard
            cfg={scopedCfg}
            workspaceId={workspaceId}
            agentId={agent.agent_id}
            refreshTrigger={auditRefresh}
            onOpenTrace={(tid) => setXrayTraceId(tid)}
            onCreateFeedback={(seed) => {
              setFeedbackSeed(seed)
              setBottomTab('feedback')
            }}
          />
        ) : (
          <AgentQAFeedbackBoard
            cfg={scopedCfg}
            workspaceId={workspaceId}
            agentId={agent.agent_id}
            draftSeed={feedbackSeed}
            defaultSeed={(() => {
              for (let i = turns.length - 1; i >= 0; i--) {
                const t = turns[i]
                if (t?.response) {
                  return {
                    trace_id: t.response.trace_id,
                    conversation_id: roomId,
                    question: t.question,
                    answer: t.response.answer,
                    outcome: t.response.outcome,
                  }
                }
              }
              return roomId ? { conversation_id: roomId } : null
            })()}
            onClearSeed={() => setFeedbackSeed(null)}
            onOpenTrace={(tid) => setXrayTraceId(tid)}
          />
        )}
      </div>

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
