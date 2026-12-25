import { AlertTriangle, Copy, FileText, Send, ShieldCheck, Sparkles, Upload, X } from 'lucide-react'
import { useState } from 'react'
import type { ClientConfig } from '../../api/client'
import { postSheetOpsAssist, type SheetOpsAssistResp } from '../../api/sheetops'
import { copyToClipboard } from '../../lib/clipboard'
import { Button } from '../ui/Button'
import { InlineAlert } from '../ui/InlineAlert'

interface SheetOpsAssistantViewProps {
  cfg: ClientConfig
  initialPrompt?: string
  initialFile?: File | null
}

const SUGGESTED_QUESTIONS = [
  'Tóm tắt văn bản đính kèm thành 5 ý chính ngắn gọn để gửi Zalo / Email',
  'Liệt kê toàn bộ mốc thời hạn, đầu việc và người phụ trách trong tài liệu',
  'Kiểm tra các điều khoản, định mức hoặc quy định có nguy cơ đã hết hiệu lực',
  'Soạn nhanh tin nhắn nhắc tiến độ nộp báo cáo chuyên nghiệp, lịch sự',
]

function renderInline(line: string) {
  const cleaned = line
    .replace(/\$\\rightarrow\$/g, '→')
    .replace(/\$\\le\$/g, '≤')
    .replace(/\$\\ge\$/g, '≥')
  const parts = cleaned.split(/(\*\*[^*]+\*\*|`[^`]+`|<u>[^<]+<\/u>|\*[^*]+\*)/g)
  return parts.map((part, idx) => {
    if (part.startsWith('**') && part.endsWith('**')) {
      return (
        <strong key={idx} className="font-semibold text-ink">
          {part.slice(2, -2)}
        </strong>
      )
    }
    if (part.startsWith('`') && part.endsWith('`')) {
      return (
        <code key={idx} className="font-mono text-[11px] px-1 py-0.5 rounded bg-surface-muted text-ink">
          {part.slice(1, -1)}
        </code>
      )
    }
    if (part.startsWith('<u>') && part.endsWith('</u>')) {
      return (
        <span key={idx} className="underline">
          {part.slice(3, -4)}
        </span>
      )
    }
    if (part.startsWith('*') && part.endsWith('*') && part.length > 2) {
      return (
        <em key={idx} className="italic text-ink-muted">
          {part.slice(1, -1)}
        </em>
      )
    }
    return <span key={idx}>{part}</span>
  })
}

function parsePipeRow(line: string): string[] {
  return line
    .replace(/^\|/, '')
    .replace(/\|$/, '')
    .split('|')
    .map((c) => c.trim())
}

function isPipeSeparator(line: string): boolean {
  return /^\|?[\s:-]+\|[\s|:-]*$/.test(line.trim())
}

function FormattedAnswer({ text }: { text: string }) {
  const lines = text.split('\n')
  const blocks: Array<{ kind: 'table'; rows: string[][] } | { kind: 'line'; raw: string }> = []

  let i = 0
  while (i < lines.length) {
    const curr = lines[i] ?? ''
    const next = lines[i + 1] ?? ''
    const trimmed = curr.trim()
    if (trimmed.startsWith('|') && i + 1 < lines.length && isPipeSeparator(next)) {
      const rows: string[][] = [parsePipeRow(trimmed)]
      i += 2
      while (i < lines.length && (lines[i] ?? '').trim().startsWith('|')) {
        rows.push(parsePipeRow((lines[i] ?? '').trim()))
        i++
      }
      blocks.push({ kind: 'table', rows })
    } else {
      blocks.push({ kind: 'line', raw: curr })
      i++
    }
  }

  return (
    <div className="space-y-1.5 text-sm text-ink leading-relaxed">
      {blocks.map((blk, idx) => {
        if (blk.kind === 'table') {
          const header = blk.rows[0] ?? []
          const body = blk.rows.slice(1)
          return (
            <div key={idx} className="overflow-x-auto rounded-lg border border-line my-2">
              <table className="w-full text-xs text-left border-collapse">
                <thead className="bg-canvas text-ink-muted border-b border-line">
                  <tr>
                    {header.map((h, hi) => (
                      <th key={hi} className="px-3 py-2 font-semibold whitespace-nowrap">
                        {renderInline(h)}
                      </th>
                    ))}
                  </tr>
                </thead>
                <tbody className="divide-y divide-line">
                  {body.map((r, ri) => (
                    <tr key={ri} className="hover:bg-canvas/60 align-top">
                      {r.map((cell, ci) => (
                        <td key={ci} className="px-3 py-2 text-ink">
                          {renderInline(cell)}
                        </td>
                      ))}
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )
        }
        const line = blk.raw.trim()
        if (!line || line === '---') return <div key={idx} className="h-1.5" />
        if (line.startsWith('### ')) {
          return (
            <h4 key={idx} className="text-xs font-semibold uppercase tracking-wide text-ink pt-1.5">
              {renderInline(line.slice(4))}
            </h4>
          )
        }
        if (line.startsWith('## ')) {
          return (
            <h3 key={idx} className="text-sm font-semibold text-ink pt-1.5">
              {renderInline(line.slice(3))}
            </h3>
          )
        }
        if (line.startsWith('* ') || line.startsWith('- ')) {
          return (
            <div key={idx} className="flex items-start gap-2 pl-1">
              <span className="text-accent mt-0.5 shrink-0">•</span>
              <span className="flex-1">{renderInline(line.slice(2))}</span>
            </div>
          )
        }
        return <p key={idx}>{renderInline(line)}</p>
      })}
    </div>
  )
}

export function SheetOpsAssistantView({ cfg, initialPrompt = '', initialFile = null }: SheetOpsAssistantViewProps) {
  const [query, setQuery] = useState(initialPrompt)
  const [pdfFile, setPdfFile] = useState<File | null>(initialFile)
  const [loading, setLoading] = useState(false)
  const [errMsg, setErrMsg] = useState('')
  const [resp, setResp] = useState<SheetOpsAssistResp | null>(null)
  const [copied, setCopied] = useState(false)

  async function handleAsk(customQuery?: string) {
    const q = (customQuery ?? query).trim()
    if (!q || loading) return
    if (customQuery) setQuery(customQuery)
    setErrMsg('')
    setLoading(true)
    try {
      setResp(await postSheetOpsAssist(cfg, { query: q, filename: pdfFile?.name, file: pdfFile }))
    } catch (e) {
      setErrMsg(e instanceof Error ? e.message : 'Không thể kết nối trợ lý AI EAIS')
    } finally {
      setLoading(false)
    }
  }

  return (
    <div className="grid grid-cols-1 lg:grid-cols-12 gap-5 items-start">
      <div className="lg:col-span-5 space-y-4">
        <div className="rounded-xl border border-line bg-surface p-5 space-y-4">
          <div className="flex items-center gap-2.5">
            <div className="h-9 w-9 rounded-lg bg-brand text-white flex items-center justify-center shrink-0">
              <Sparkles className="w-4 h-4" />
            </div>
            <div>
              <h2 className="text-sm font-semibold text-ink">Hỏi đáp Văn bản &amp; Soạn thảo</h2>
              <p className="text-xs text-ink-subtle">Tự động ẩn CCCD / SĐT / STK qua lớp bảo vệ DLP</p>
            </div>
          </div>

          <textarea
            rows={4}
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter' && !e.shiftKey) {
                e.preventDefault()
                void handleAsk()
              }
            }}
            placeholder="Nhập câu hỏi tra cứu, yêu cầu tóm tắt tài liệu hoặc soạn nhanh email / tin nhắn Zalo (Enter để gửi)..."
            className="w-full rounded-lg border border-line bg-canvas px-3 py-2.5 text-xs text-ink leading-relaxed resize-y focus:border-ink focus:bg-surface focus:outline-none"
          />

          <div className="flex items-center gap-2">
            <label className="flex-1 min-w-0 flex items-center justify-between gap-2 rounded-lg border border-dashed border-line bg-canvas px-3 py-2.5 text-xs text-ink-muted hover:border-ink/40 cursor-pointer">
              <span className="flex items-center gap-2 truncate">
                <Upload className="w-3.5 h-3.5 shrink-0" />
                <span className="truncate">{pdfFile ? `Đã đính kèm: ${pdfFile.name}` : 'Tải lên PDF (kể cả bản scan), ảnh chụp hoặc TXT tài liệu'}</span>
              </span>
              <input
                type="file"
                accept=".pdf,.png,.jpg,.jpeg,.txt,.md"
                className="hidden"
                onChange={(e) => {
                  const f = e.target.files?.[0] ?? null
                  setPdfFile(f)
                  if (f && !query.trim()) {
                    setQuery(`Tóm tắt 5 ý chính để gửi Zalo/Email và liệt kê toàn bộ hạn nộp trong tài liệu "${f.name}"`)
                  }
                }}
              />
            </label>
            {pdfFile && (
              <button
                type="button"
                onClick={() => setPdfFile(null)}
                className="p-2 rounded-lg border border-line bg-canvas text-ink-subtle hover:text-danger cursor-pointer"
                title="Gỡ tệp đính kèm"
              >
                <X className="w-3.5 h-3.5" />
              </button>
            )}
          </div>

          {pdfFile && (
            <div className="flex flex-wrap gap-1.5">
              {[
                { label: 'Tóm tắt 5 ý gửi Zalo', prompt: `Tóm tắt 5 ý chính ngắn gọn để gửi Zalo/Email từ tài liệu "${pdfFile.name}"` },
                { label: 'Lọc hạn nộp & đầu việc', prompt: `Liệt kê dạng bảng toàn bộ mốc thời hạn, đầu việc và người/bộ phận phụ trách trong "${pdfFile.name}"` },
                { label: 'Soát rủi ro & số liệu', prompt: `Rà soát các con số, điều khoản và điểm cần lưu ý hoặc dễ sai sót trong "${pdfFile.name}"` },
              ].map((chip) => (
                <button
                  key={chip.label}
                  type="button"
                  onClick={() => void handleAsk(chip.prompt)}
                  className="px-2.5 py-1 rounded-md border border-line bg-canvas hover:border-brand text-[11px] font-medium text-ink-muted hover:text-ink transition-colors cursor-pointer"
                >
                  {chip.label}
                </button>
              ))}
            </div>
          )}

          {errMsg && <InlineAlert tone="danger">{errMsg}</InlineAlert>}

          <Button variant="primary" size="md" loading={loading} disabled={!query.trim()} className="w-full justify-center" onClick={() => void handleAsk()}>
            <Send className="w-4 h-4" />
            {loading ? 'Đang tra cứu & soạn phản hồi...' : 'Gửi câu hỏi'}
          </Button>
        </div>

        <div className="rounded-xl border border-line bg-surface p-5 space-y-2.5">
          <div className="text-xs font-semibold text-ink">Gợi ý tra cứu nhanh</div>
          <div className="space-y-1.5">
            {SUGGESTED_QUESTIONS.map((q) => (
              <button
                key={q}
                type="button"
                onClick={() => void handleAsk(q)}
                className="w-full text-left px-3 py-2 rounded-lg border border-line bg-canvas hover:border-ink/40 text-xs text-ink-muted hover:text-ink transition-colors cursor-pointer"
              >
                {q}
              </button>
            ))}
          </div>
        </div>
      </div>

      <div className="lg:col-span-7">
        <div className="rounded-xl border border-line bg-surface p-5 space-y-4">
          {!resp && !loading ? (
            <div className="py-12 text-center space-y-2">
              <FileText className="w-8 h-8 text-ink-subtle mx-auto" />
              <h3 className="text-sm font-semibold text-ink">Sẵn sàng hỗ trợ tra cứu văn bản &amp; soạn thảo</h3>
              <p className="text-xs text-ink-subtle max-w-md mx-auto leading-relaxed">
                Hệ thống tự động kiểm tra cảnh báo văn bản đã hết hiệu lực và che thông tin cá nhân trước khi gửi yêu cầu.
              </p>
            </div>
          ) : loading ? (
            <div className="py-12 text-center text-xs text-ink-subtle">Đang tra cứu kho văn bản hiệu lực của đơn vị...</div>
          ) : (
            resp && (
              <>
                <div className="flex flex-wrap items-center justify-between gap-2 pb-3 border-b border-line">
                  <div className="flex flex-wrap items-center gap-1.5 text-[11px]">
                    {resp.route?.matched && resp.route.role && (
                      <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded-md bg-ok-soft text-ok font-medium">
                        <ShieldCheck className="w-3 h-3" />
                        {resp.route.role.name}
                      </span>
                    )}
                    {resp.dlp_redacted && (
                      <span className="px-2 py-0.5 rounded-md bg-ok-soft text-ok font-medium">
                        DLP đã ẩn PII
                      </span>
                    )}
                  </div>
                  <Button
                    variant="secondary"
                    size="sm"
                    onClick={() => {
                      void copyToClipboard(resp.answer).then((ok) => {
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

                {(resp.route?.superseded_alerts?.length ?? 0) > 0 && (
                  <div className="rounded-lg border border-warn/40 bg-warn-soft px-3.5 py-2.5 text-xs text-warn space-y-1">
                    {resp.route.superseded_alerts?.map((a, i) => (
                      <div key={i} className="flex items-start gap-2">
                        <AlertTriangle className="w-4 h-4 shrink-0 mt-0.5" />
                        <div>
                          <strong>Cảnh báo văn bản hết hiệu lực ({a.matched_ref}):</strong> {a.alert_note}
                        </div>
                      </div>
                    ))}
                  </div>
                )}

                <FormattedAnswer text={resp.answer} />
              </>
            )
          )}
        </div>
      </div>
    </div>
  )
}
