import { AlertTriangle, ArrowRight, Compass, Copy, Search, ShieldCheck, Sparkles, X } from 'lucide-react'
import { useState } from 'react'
import type { ClientConfig } from '../../api/client'
import { postSheetOpsAssist, postSheetOpsRoute, type RouteDecision, type SheetOpsAssistResp, type TenantHarness } from '../../api/sheetops'
import { copyToClipboard } from '../../lib/clipboard'
import { Button } from '../ui/Button'

interface SheetOpsIntentBarProps {
  cfg: ClientConfig
  harness?: TenantHarness
  onSelectFlow: (flow: 'audit' | 'solve') => void
}

function renderInlineFormatted(line: string) {
  const cleaned = line
    .replace(/\$\\rightarrow\$/g, '→')
    .replace(/\$\\le\$/g, '≤')
    .replace(/\$\\ge\$/g, '≥')
  const parts = cleaned.split(/(\*\*[^*]+\*\*|`[^`]+`)/g)
  return parts.map((part, idx) => {
    if (part.startsWith('**') && part.endsWith('**')) {
      return <strong key={idx} className="font-semibold text-ink">{part.slice(2, -2)}</strong>
    }
    if (part.startsWith('`') && part.endsWith('`')) {
      return <code key={idx} className="font-mono text-[11px] px-1 py-0.5 rounded bg-surface-muted text-ink">{part.slice(1, -1)}</code>
    }
    return <span key={idx}>{part}</span>
  })
}

function FormattedAnswer({ text }: { text: string }) {
  const lines = text.split('\n')
  return (
    <div className="space-y-1.5 text-xs text-ink leading-relaxed">
      {lines.map((raw, i) => {
        const line = raw.trim()
        if (!line || line === '---') return <div key={i} className="h-1" />
        if (line.startsWith('### ')) {
          return <h4 key={i} className="text-xs font-semibold text-ink pt-1">{renderInlineFormatted(line.slice(4))}</h4>
        }
        if (line.startsWith('## ')) {
          return <h3 key={i} className="text-[13px] font-semibold text-ink pt-1">{renderInlineFormatted(line.slice(3))}</h3>
        }
        if (line.startsWith('* ') || line.startsWith('- ')) {
          return (
            <div key={i} className="flex items-start gap-1.5 pl-1">
              <span className="text-accent mt-0.5">•</span>
              <span className="flex-1">{renderInlineFormatted(line.slice(2))}</span>
            </div>
          )
        }
        return <p key={i}>{renderInlineFormatted(line)}</p>
      })}
    </div>
  )
}

export function SheetOpsIntentBar({ cfg, harness, onSelectFlow }: SheetOpsIntentBarProps) {
  const [query, setQuery] = useState('')
  const [loadingRoute, setLoadingRoute] = useState(false)
  const [loadingAI, setLoadingAI] = useState(false)
  const [decision, setDecision] = useState<RouteDecision | null>(null)
  const [aiResp, setAiResp] = useState<SheetOpsAssistResp | null>(null)
  const [aiErr, setAiErr] = useState('')
  const [copied, setCopied] = useState(false)

  const quickIntents = (harness?.intent_routes ?? []).slice(0, 5)
  if (!harness || ((harness.roles?.length ?? 0) === 0 && (harness.skills?.length ?? 0) === 0)) {
    return null
  }

  async function runRoute(text: string) {
    const clean = text.trim()
    if (!clean) return
    setQuery(clean)
    setAiErr('')
    setAiResp(null)
    setLoadingRoute(true)
    try {
      setDecision(await postSheetOpsRoute(cfg, { query: clean }))
    } catch {
      setDecision(null)
    } finally {
      setLoadingRoute(false)
    }
  }

  async function runAssist() {
    const clean = query.trim()
    if (!clean) return
    setAiErr('')
    setLoadingAI(true)
    try {
      const res = await postSheetOpsAssist(cfg, { query: clean })
      setAiResp(res)
      setDecision(res.route)
    } catch (e) {
      setAiErr(e instanceof Error ? e.message : 'Không thể gọi trợ lý AI EAIS')
    } finally {
      setLoadingAI(false)
    }
  }

  return (
    <div className="mb-5 rounded-card border border-line bg-surface p-3.5 shadow-xs space-y-2.5">
      <div className="flex flex-col sm:flex-row gap-2 items-stretch sm:items-center">
        <div className="relative flex-1">
          <Search className="w-4 h-4 text-ink-subtle absolute left-3 top-1/2 -translate-y-1/2" />
          <input
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter') {
                e.preventDefault()
                void runRoute(query)
              }
            }}
            placeholder="Nhập chỉ đạo nhanh, tên biểu mẫu hoặc câu hỏi pháp lý..."
            className="w-full rounded-control border border-line bg-canvas pl-9 pr-3 py-2 text-xs text-ink"
          />
        </div>
        <div className="flex items-center gap-2 shrink-0">
          <Button variant="secondary" size="sm" disabled={!query.trim() || loadingRoute || loadingAI} onClick={() => void runRoute(query)}>
            <Compass className="w-3.5 h-3.5" />
            {loadingRoute ? 'Đang tra...' : 'Định tuyến nhanh'}
          </Button>
          <Button variant="primary" size="sm" disabled={!query.trim() || loadingAI || loadingRoute} onClick={() => void runAssist()}>
            <Sparkles className="w-3.5 h-3.5" />
            {loadingAI ? 'AI đang xử lý...' : 'Hỏi AI (EAIS)'}
          </Button>
        </div>
      </div>

      {quickIntents.length > 0 && !decision && !aiResp && (
        <div className="flex flex-wrap items-center gap-1.5">
          <span className="text-[11px] text-ink-subtle">Lệnh nhanh:</span>
          {quickIntents.map((it, idx) => (
            <button
              key={idx}
              type="button"
              onClick={() => void runRoute(it.phrase)}
              className="text-[11px] px-2 py-0.5 rounded-full border border-line bg-surface-muted/40 hover:border-accent hover:text-accent text-ink-muted transition-colors"
            >
              {it.phrase}
            </button>
          ))}
        </div>
      )}

      {aiErr && (
        <div className="rounded-control border border-danger/40 bg-danger-soft/40 px-3 py-2 text-xs text-danger">
          {aiErr}
        </div>
      )}

      {(decision || aiResp) && (
        <div className="rounded-control border border-line bg-surface-muted/30 p-3 space-y-2.5 text-xs">
          <div className="flex items-start justify-between gap-2">
            <div className="flex flex-wrap items-center gap-1.5">
              {decision?.matched ? (
                <>
                  <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded bg-accent-soft text-accent font-semibold">
                    <ShieldCheck className="w-3.5 h-3.5" />
                    {decision.role?.id || 'ROLE'} · {decision.role?.name || 'Định tuyến chuẩn'}
                  </span>
                  {decision.skill && (
                    <span className="px-2 py-0.5 rounded bg-surface border border-line font-mono text-[11px] text-ink">
                      {decision.skill.id}: {decision.skill.slug}
                    </span>
                  )}
                </>
              ) : (
                <span className="text-ink-muted">Chế độ tổng quát (System Harness)</span>
              )}
              {aiResp?.model && (
                <span className="px-2 py-0.5 rounded bg-surface border border-line font-mono text-[10px] text-ink-subtle">
                  AI: {aiResp.model}
                </span>
              )}
              {aiResp?.dlp_redacted && (
                <span className="px-2 py-0.5 rounded bg-ok-soft text-ok text-[10px] font-medium">
                  DLP đã ẩn PII
                </span>
              )}
            </div>
            <button
              type="button"
              onClick={() => {
                setDecision(null)
                setAiResp(null)
              }}
              className="text-ink-subtle hover:text-ink p-0.5"
            >
              <X className="w-3.5 h-3.5" />
            </button>
          </div>

          {decision?.action_summary && !aiResp && <div className="text-ink leading-relaxed">{decision.action_summary}</div>}
          {decision?.skill?.gates && decision.skill.gates.length > 0 && (
            <div className="flex flex-wrap gap-1.5">
              {decision.skill.gates.map((g, i) => (
                <span key={i} className="font-mono text-[10px] px-1.5 py-0.5 rounded bg-surface border border-line text-ink-muted">
                  {g}
                </span>
              ))}
            </div>
          )}

          {(decision?.superseded_alerts?.length ?? 0) > 0 && (
            <div className="rounded border border-warn/40 bg-warn-soft/50 px-2.5 py-1.5 text-warn flex items-start gap-1.5">
              <AlertTriangle className="w-3.5 h-3.5 shrink-0 mt-0.5" />
              <div>
                {decision?.superseded_alerts?.map((a, i) => (
                  <div key={i}>
                    <strong>Cảnh báo văn bản cũ ({a.matched_ref}):</strong> {a.alert_note}
                  </div>
                ))}
              </div>
            </div>
          )}

          {aiResp?.answer && (
            <div className="rounded-control border border-line bg-surface p-3 space-y-2">
              <div className="max-h-[260px] overflow-y-auto pr-1">
                <FormattedAnswer text={aiResp.answer} />
              </div>
              <div className="flex justify-end pt-1 border-t border-line">
                <Button
                  variant="secondary"
                  size="sm"
                  onClick={() => {
                    void copyToClipboard(aiResp.answer).then((ok) => {
                      if (ok) {
                        setCopied(true)
                        setTimeout(() => setCopied(false), 1800)
                      }
                    })
                  }}
                >
                  <Copy className="w-3.5 h-3.5" />
                  {copied ? 'Đã copy!' : 'Copy nội dung'}
                </Button>
              </div>
            </div>
          )}

          {decision?.matched && (decision.flow_target === 'audit' || decision.flow_target === 'solve') && (
            <div className="pt-0.5">
              <Button variant="secondary" size="sm" onClick={() => onSelectFlow(decision.flow_target as 'audit' | 'solve')}>
                Mở luồng {decision.flow_target === 'audit' ? '1. Soát lỗi bảng tính' : '2. Chỉnh số & Xuất hồ sơ'}
                <ArrowRight className="w-3.5 h-3.5" />
              </Button>
            </div>
          )}
        </div>
      )}
    </div>
  )
}
