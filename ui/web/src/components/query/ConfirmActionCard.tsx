import { useMutation } from '@tanstack/react-query'
import { CheckCircle2, KeyRound, Plus, ShieldCheck, Trash2 } from 'lucide-react'
import { useMemo, useState } from 'react'
import { issueConfirmToken, redeemConfirmToken } from '../../api/brief'
import { ApiError } from '../../api/http'
import { useSessionStore } from '../../store/session'
import { StatusBadge } from '../StatusBadge'
import { Button } from '../ui/Button'
import { InlineAlert } from '../ui/InlineAlert'

interface ParamRow {
  id: string
  key: string
  value: string
}

function serializeParams(action: string, rows: ParamRow[]): { map: Record<string, string>; sig: string } {
  const map: Record<string, string> = {}
  for (const r of rows) {
    const k = r.key.trim()
    if (k) {
      map[k] = r.value
    }
  }
  const sortedKeys = Object.keys(map).sort()
  const sig = JSON.stringify({ action: action.trim(), params: sortedKeys.map((k) => [k, map[k]]) })
  return { map, sig }
}

export function ConfirmActionCard() {
  const { baseUrl, token: authToken, tenantHint } = useSessionStore()
  const cfg = { baseUrl, token: authToken, tenantHint }

  const [action, setAction] = useState('book_viewing')
  const [rows, setRows] = useState<ParamRow[]>([
    { id: '1', key: 'target', value: 'L001' },
    { id: '2', key: 'slot', value: '09:00' },
  ])
  const [issued, setIssued] = useState<{ token: string; expiresAt: string; sig: string } | null>(null)
  const [invalidatedMsg, setInvalidatedMsg] = useState<string | null>(null)
  const [result, setResult] = useState<{ tone: 'success' | 'danger' | 'warning'; text: string } | null>(null)

  const current = useMemo(() => serializeParams(action, rows), [action, rows])

  const markEdited = () => {
    setResult(null)
    if (issued) {
      setIssued(null)
      setInvalidatedMsg('Tham số đã thay đổi — mã xác nhận cũ đã bị hủy. Vui lòng tạo mã xác nhận mới.')
    }
  }

  const issueMut = useMutation({
    mutationFn: () => issueConfirmToken(cfg, action.trim(), current.map),
    onSuccess: (res) => {
      setIssued({ token: res.token, expiresAt: res.expires_at, sig: current.sig })
      setInvalidatedMsg(null)
      setResult(null)
    },
    onError: (err) => {
      if (err instanceof ApiError && err.status === 404) {
        setResult({
          tone: 'warning',
          text: 'Tính năng ConfirmToken chưa bật trên máy chủ (thiếu EAIS_CONFIRM_TOKEN_SECRET >= 32 byte).',
        })
      } else {
        setResult({ tone: 'danger', text: err instanceof Error ? err.message : 'Không thể tạo mã xác nhận.' })
      }
    },
  })

  const redeemMut = useMutation({
    mutationFn: () => {
      if (!issued) {
        throw new Error('Chưa có mã xác nhận.')
      }
      return redeemConfirmToken(cfg, issued.token, action.trim(), current.map)
    },
    onSuccess: () => {
      setIssued(null)
      setInvalidatedMsg(null)
      setResult({ tone: 'success', text: 'Xác nhận hợp lệ và đã tiêu thụ mã dùng một lần.' })
    },
    onError: (err) => {
      setIssued(null)
      if (err instanceof ApiError && err.status === 409) {
        setResult({ tone: 'warning', text: 'Tham số không khớp chữ ký backend — mã cũ đã bị hủy, hãy xác nhận lại.' })
      } else if (err instanceof ApiError && err.status === 410) {
        setResult({ tone: 'warning', text: 'Mã xác nhận đã hết hạn.' })
      } else {
        setResult({ tone: 'danger', text: err instanceof Error ? err.message : 'Xác nhận thất bại.' })
      }
    },
  })

  const tokenMatches = issued !== null && issued.sig === current.sig

  return (
    <div className="h-full rounded-card border border-line bg-surface shadow-card flex flex-col overflow-hidden">
      <div className="px-4 py-2.5 border-b border-line bg-surface-muted/40 flex items-center justify-between gap-2 shrink-0">
        <div className="flex items-center gap-2 min-w-0 text-xs">
          <ShieldCheck className="h-4 w-4 text-ok shrink-0" />
          <span className="font-semibold text-ink truncate">Thẻ xác nhận hành động (1 lần)</span>
        </div>
        <StatusBadge tone={tokenMatches ? 'success' : 'neutral'}>
          {tokenMatches ? 'Sẵn sàng thực thi' : 'Chưa xác nhận'}
        </StatusBadge>
      </div>

      <div className="flex-1 min-h-0 overflow-y-auto p-4 space-y-3 text-xs">
        <div className="text-ink-muted leading-relaxed">
          Mã xác nhận HMAC được gắn chặt với đúng bộ tham số bên dưới và chỉ dùng một lần. Nếu bạn sửa bất kỳ trường
          nào sau khi tạo mã, mã cũ tự động bị vô hiệu.
        </div>

        {invalidatedMsg && <InlineAlert tone="warning">{invalidatedMsg}</InlineAlert>}
        {result && <InlineAlert tone={result.tone}>{result.text}</InlineAlert>}

        <div className="space-y-1">
          <label htmlFor="confirm-action-input" className="font-semibold text-ink block">
            Hành động
          </label>
          <input
            id="confirm-action-input"
            type="text"
            value={action}
            onChange={(e) => {
              setAction(e.target.value)
              markEdited()
            }}
            className="w-full h-8 rounded-control border border-line bg-surface-muted/30 px-2.5 font-mono text-xs text-ink focus:border-ink focus:bg-surface focus:outline-none"
          />
        </div>

        <div className="space-y-2">
          <div className="flex items-center justify-between">
            <span className="font-semibold text-ink">Tham số cam kết</span>
            <button
              type="button"
              onClick={() => {
                setRows((prev) => [...prev, { id: String(Date.now()), key: '', value: '' }])
                markEdited()
              }}
              className="inline-flex items-center gap-1 text-[11px] text-accent hover:underline cursor-pointer"
            >
              <Plus className="h-3 w-3" />
              Thêm trường
            </button>
          </div>
          {rows.map((row) => (
            <div key={row.id} className="grid grid-cols-[1fr_1fr_auto] gap-1.5 items-center">
              <input
                type="text"
                value={row.key}
                placeholder="tên trường"
                onChange={(e) => {
                  const val = e.target.value
                  setRows((prev) => prev.map((r) => (r.id === row.id ? { ...r, key: val } : r)))
                  markEdited()
                }}
                className="h-8 rounded-control border border-line bg-surface px-2 font-mono text-xs text-ink focus:border-ink focus:outline-none"
              />
              <input
                type="text"
                value={row.value}
                placeholder="giá trị"
                onChange={(e) => {
                  const val = e.target.value
                  setRows((prev) => prev.map((r) => (r.id === row.id ? { ...r, value: val } : r)))
                  markEdited()
                }}
                className="h-8 rounded-control border border-line bg-surface px-2 text-xs text-ink focus:border-ink focus:outline-none"
              />
              <button
                type="button"
                aria-label="Xóa tham số"
                onClick={() => {
                  setRows((prev) => prev.filter((r) => r.id !== row.id))
                  markEdited()
                }}
                className="p-1.5 rounded text-ink-subtle hover:text-danger cursor-pointer"
              >
                <Trash2 className="h-3.5 w-3.5" />
              </button>
            </div>
          ))}
        </div>

        {issued && (
          <div className="rounded-control border border-ok/30 bg-ok-soft p-2.5 space-y-1">
            <div className="text-[11px] font-semibold text-ok">Mã xác nhận đang chờ thực thi</div>
            <div className="font-mono text-[11px] text-ink break-all">
              {issued.token.slice(0, 18)}…{issued.token.slice(-10)}
            </div>
            <div className="text-[11px] text-ink-subtle">
              Hết hạn: {new Date(issued.expiresAt).toLocaleTimeString('vi-VN')}
            </div>
          </div>
        )}

        <div className="flex flex-wrap items-center gap-2 pt-2 border-t border-line">
          <Button
            size="sm"
            variant="secondary"
            loading={issueMut.isPending}
            disabled={!authToken.trim() || !action.trim()}
            icon={<KeyRound className="h-3.5 w-3.5" />}
            onClick={() => issueMut.mutate()}
          >
            Tạo mã xác nhận
          </Button>
          <Button
            size="sm"
            variant="brand"
            loading={redeemMut.isPending}
            disabled={!tokenMatches}
            icon={<CheckCircle2 className="h-3.5 w-3.5" />}
            onClick={() => redeemMut.mutate()}
          >
            Xác nhận thực thi
          </Button>
        </div>
      </div>
    </div>
  )
}
