import {
  Activity,
  AlertTriangle,
  ChevronDown,
  ChevronRight,
  Clock,
  Loader2,
  MessageSquarePlus,
  RefreshCw,
  ScanSearch,
  Sparkles,
} from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'
import type { ClientConfig } from '../api/http'
import { getAgentAuditRooms, type AuditRoomsReport } from '../api/qaFeedback'
import type { FeedbackDraftSeed } from './AgentQAFeedbackBoard'
import { StatusBadge } from './StatusBadge'
import { Button } from './ui/Button'
import { InlineAlert } from './ui/InlineAlert'

interface AgentAuditDashboardProps {
  cfg: ClientConfig
  workspaceId: string
  agentId: string
  refreshTrigger: number
  onOpenTrace: (traceId: string) => void
  onCreateFeedback: (seed: FeedbackDraftSeed) => void
}

function outcomeTone(outcome: string): 'success' | 'warning' | 'danger' | 'neutral' {
  if (outcome === 'RESOLVED') return 'success'
  if (outcome === 'CLARIFICATION_REQUIRED') return 'warning'
  if (outcome === 'OUT_OF_SCOPE' || outcome === 'INSUFFICIENT_EVIDENCE') return 'neutral'
  return 'danger'
}

function shortRoomLabel(roomId: string): string {
  const idx = roomId.lastIndexOf('-u')
  if (idx > 0) {
    return roomId.slice(idx + 1)
  }
  const sIdx = roomId.lastIndexOf('-s')
  if (sIdx > 0) {
    return `Phiên ${roomId.slice(sIdx + 2)}`
  }
  return roomId.slice(-16)
}

export function AgentAuditDashboard({
  cfg,
  workspaceId,
  agentId,
  refreshTrigger,
  onOpenTrace,
  onCreateFeedback,
}: AgentAuditDashboardProps) {
  const [report, setReport] = useState<AuditRoomsReport | null>(null)
  const [loading, setLoading] = useState(false)
  const [errMsg, setErrMsg] = useState('')
  const [expandedRoom, setExpandedRoom] = useState<string | null>(null)

  const reload = useCallback(async () => {
    setLoading(true)
    setErrMsg('')
    try {
      const data = await getAgentAuditRooms(
        { baseUrl: cfg.baseUrl, token: cfg.token, tenantHint: cfg.tenantHint },
        workspaceId,
        agentId,
      )
      setReport(data)
      if (data.rooms.length > 0 && !expandedRoom) {
        setExpandedRoom(data.rooms[0]?.room_id ?? null)
      }
    } catch (e) {
      setErrMsg(e instanceof Error ? e.message : 'Không tải được dữ liệu Audit Room & Trace.')
    } finally {
      setLoading(false)
    }
  }, [cfg.baseUrl, cfg.token, cfg.tenantHint, workspaceId, agentId, expandedRoom])

  useEffect(() => {
    void reload()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [cfg.baseUrl, cfg.token, cfg.tenantHint, workspaceId, agentId, refreshTrigger])

  const sum = report?.summary
  const rooms = report?.rooms ?? []

  return (
    <div className="rounded-card border border-line bg-surface p-3.5 space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <Activity className="w-4 h-4 text-accent" />
          <h4 className="text-xs font-semibold text-ink">
            Audit toàn bộ Room Chat, Timeline từng bước &amp; Chi phí Token
          </h4>
        </div>
        <Button variant="ghost" size="sm" onClick={() => void reload()} disabled={loading}>
          <RefreshCw className={`w-3.5 h-3.5 ${loading ? 'animate-spin' : ''}`} />
          Làm mới Audit
        </Button>
      </div>

      {errMsg && <InlineAlert tone="danger">{errMsg}</InlineAlert>}

      {sum && (
        <div className="grid grid-cols-2 lg:grid-cols-4 gap-2 text-xs">
          <div className="rounded-control border border-line bg-surface-muted/50 px-3 py-2">
            <div className="text-[10px] text-ink-subtle uppercase">Rooms / Lượt hỏi</div>
            <div className="text-sm font-semibold text-ink mt-0.5">
              {sum.total_rooms} rooms · {sum.total_turns} lượt
            </div>
          </div>
          <div className="rounded-control border border-line bg-surface-muted/50 px-3 py-2">
            <div className="text-[10px] text-ink-subtle uppercase">Avg Latency (EAIS vs API)</div>
            <div className="text-sm font-semibold text-ink mt-0.5">
              {sum.avg_total_ms}ms
            </div>
            <div className="text-[10px] text-ink-muted font-mono">
              EAIS: {sum.avg_eais_ms}ms · ExtAPI: {sum.avg_ext_ms}ms
            </div>
          </div>
          <div className="rounded-control border border-line bg-surface-muted/50 px-3 py-2">
            <div className="text-[10px] text-ink-subtle uppercase">Token &amp; Prompt Cache</div>
            <div className="text-sm font-semibold text-ink mt-0.5">
              Cache {sum.cache_hit_pct}%
            </div>
            <div className="text-[10px] text-ink-muted font-mono">
              In {sum.total_in_tokens.toLocaleString('vi-VN')} · Out {sum.total_out_tokens.toLocaleString('vi-VN')}
            </div>
          </div>
          <div className="rounded-control border border-line bg-surface-muted/50 px-3 py-2">
            <div className="text-[10px] text-ink-subtle uppercase">Cảnh báo bất thường</div>
            <div className={`text-sm font-semibold mt-0.5 ${sum.anomaly_count > 0 ? 'text-warn' : 'text-ok'}`}>
              {sum.anomaly_count} lượt
            </div>
            <div className="text-[10px] text-ink-muted">
              {sum.anomaly_count > 0 ? 'SLOW_INTENT / REPAIR / FALLBACK' : '0 cảnh báo hiệu năng'}
            </div>
          </div>
        </div>
      )}

      {loading && rooms.length === 0 ? (
        <div className="flex items-center gap-2 text-xs text-ink-muted py-4">
          <Loader2 className="w-3.5 h-3.5 animate-spin" />
          Đang tổng hợp toàn bộ Room &amp; Trace từ PostgreSQL...
        </div>
      ) : rooms.length === 0 ? (
        <p className="text-xs text-ink-subtle py-2">
          Chưa có lịch sử Room chat nào cho Bot này. Hãy gửi câu hỏi ở khung chat phía trên hoặc bấm "Tạo Connect ID / Room mới" để test nhiều khách hàng độc lập.
        </p>
      ) : (
        <div className="space-y-2 max-h-[460px] overflow-y-auto pr-0.5">
          {rooms.map((rm) => {
            const isOpen = expandedRoom === rm.room_id
            return (
              <div key={rm.room_id} className="rounded-control border border-line bg-surface-muted/30 overflow-hidden">
                <button
                  type="button"
                  onClick={() => setExpandedRoom(isOpen ? null : rm.room_id)}
                  className="w-full px-3 py-2 flex flex-wrap items-center justify-between gap-2 text-left hover:bg-surface-muted/70 transition-colors cursor-pointer"
                >
                  <div className="flex items-center gap-2 min-w-0">
                    {isOpen ? <ChevronDown className="w-3.5 h-3.5 text-ink-subtle" /> : <ChevronRight className="w-3.5 h-3.5 text-ink-subtle" />}
                    <span className="text-xs font-semibold text-ink font-mono">{shortRoomLabel(rm.room_id)}</span>
                    <StatusBadge tone="info">{rm.turn_count} lượt</StatusBadge>
                    {rm.anomaly_count > 0 && (
                      <StatusBadge tone="warning">
                        <AlertTriangle className="w-3 h-3" />
                        {rm.anomaly_count} cảnh báo
                      </StatusBadge>
                    )}
                  </div>
                  <div className="flex items-center gap-3 text-[11px] text-ink-subtle">
                    <span className="inline-flex items-center gap-1 font-mono">
                      <Clock className="w-3 h-3" />
                      avg {rm.avg_ms}ms
                    </span>
                    <span>{new Date(rm.last_at).toLocaleString('vi-VN')}</span>
                  </div>
                </button>

                {isOpen && (
                  <div className="divide-y divide-line border-t border-line bg-surface">
                    {rm.turns.map((t, idx) => (
                      <div key={`${t.trace_id || idx}-${t.recorded_at}`} className="p-3 space-y-2 text-xs">
                        <div className="flex flex-wrap items-center gap-1.5 text-[11px]">
                          <StatusBadge tone={outcomeTone(t.outcome)}>{t.outcome}</StatusBadge>
                          <span className="font-mono text-ink-muted">
                            {t.total_ms}ms (EAIS {t.eais_ms}ms · API {t.ext_ms}ms)
                          </span>
                          {t.model && (
                            <span className="font-mono text-[10px] rounded bg-surface-muted px-1.5 py-0.5 border border-line text-ink-muted">
                              {t.model}
                            </span>
                          )}
                          {t.input_tokens > 0 && (
                            <span className="font-mono text-[10px] text-ink-subtle">
                              {t.input_tokens} in / {t.output_tokens} out{t.cache_read > 0 ? ` / ${t.cache_read} cache` : ''}
                            </span>
                          )}
                          <div className="ml-auto flex items-center gap-2">
                            <button
                              type="button"
                              onClick={() =>
                                onCreateFeedback({
                                  trace_id: t.trace_id,
                                  conversation_id: t.room_id,
                                  question: t.question,
                                  answer: t.answer,
                                  outcome: t.outcome,
                                })
                              }
                              className="inline-flex items-center gap-1 text-warn hover:underline font-medium cursor-pointer"
                            >
                              <MessageSquarePlus className="w-3 h-3" />
                              Ghi nhận QA
                            </button>
                            {t.trace_id && (
                              <button
                                type="button"
                                onClick={() => onOpenTrace(t.trace_id)}
                                className="inline-flex items-center gap-1 text-accent hover:underline font-medium cursor-pointer"
                              >
                                <ScanSearch className="w-3 h-3" />
                                X-Ray Trace
                              </button>
                            )}
                          </div>
                        </div>

                        {t.flags && t.flags.length > 0 && (
                          <div className="flex flex-wrap gap-1.5">
                            {t.flags.map((fl) => (
                              <StatusBadge key={fl} tone="warning">
                                {fl}
                              </StatusBadge>
                            ))}
                          </div>
                        )}

                        <div className="space-y-1 text-[11px]">
                          <p className="text-ink">
                            <span className="font-semibold text-ink-muted">Khách:</span> {t.question}
                          </p>
                          <p className="text-ink-muted line-clamp-2">
                            <span className="font-semibold">Bot:</span> {t.answer}
                          </p>
                        </div>

                        {t.spans && t.spans.length > 0 && (
                          <div className="flex flex-wrap gap-1.5 pt-1">
                            {t.spans
                              .filter((sp) => sp.ms > 0 || sp.name === 'retrieve' || sp.name === 'generate')
                              .map((sp, si) => (
                                <span
                                  key={`${sp.name}-${si}`}
                                  className="inline-flex items-center gap-1 rounded bg-surface-muted px-1.5 py-0.5 text-[10px] font-mono text-ink-muted border border-line/70"
                                >
                                  <Sparkles className="w-2.5 h-2.5 text-accent" />
                                  {sp.name}: {sp.ms}ms
                                  {typeof sp.start_ms === 'number' && typeof sp.end_ms === 'number'
                                    ? ` (${sp.start_ms}→${sp.end_ms})`
                                    : ''}
                                </span>
                              ))}
                          </div>
                        )}
                      </div>
                    ))}
                  </div>
                )}
              </div>
            )
          })}
        </div>
      )}
    </div>
  )
}
