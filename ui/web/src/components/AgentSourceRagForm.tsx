import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { AlertTriangle, ExternalLink, FileText, Globe, Layers, Loader2, Trash2, Upload } from 'lucide-react'
import { deleteDocument, getDocuments, postSyncDocumentUrl, postUploadDocument, type DocumentSummary } from '../api/documents'
import type { ClientConfig } from '../api/http'
import type { AgentHarnessConfig } from '../api/types'
import { DocumentInspectDrawer } from './DocumentInspectDrawer'
import { StatusBadge } from './StatusBadge'
import { Button } from './ui/Button'
import { ConfirmDialog } from './ui/ConfirmDialog'
import { EmptyState } from './ui/EmptyState'

const INPUT_CLS =
  'w-full rounded-control border border-line bg-surface-muted px-3 py-2 text-xs text-ink focus:border-ink focus:bg-surface focus:outline-none'

interface AgentSourceRagFormProps {
  cfg: ClientConfig
  workspaceId: string
  agentId: string
  agentName?: string
  agentHarness?: AgentHarnessConfig
  canManage: boolean
  onFeedback: (msg: string) => void
  onError: (msg: string) => void
}

export function AgentSourceRagForm({ cfg, workspaceId, agentId, agentName, canManage, onFeedback, onError }: AgentSourceRagFormProps) {
  const qc = useQueryClient()
  const [ingestTab, setIngestTab] = useState<'file' | 'url'>('file')
  const [docName, setDocName] = useState('')
  const [urlValue, setUrlValue] = useState('')
  const [pendingDelete, setPendingDelete] = useState<DocumentSummary | null>(null)
  const [inspectDocId, setInspectDocId] = useState<string | null>(null)

  const queryKey = ['bot-documents', cfg.tenantHint, workspaceId, agentId]
  const docsQuery = useQuery({
    queryKey,
    queryFn: () => getDocuments(cfg, { workspaceId, agentId }),
  })

  const uploadMut = useMutation({
    mutationFn: (file: File) => postUploadDocument(cfg, file, { agentId }),
    onSuccess: (_res, file) => {
      onFeedback(`Đã tải lên "${file.name}" vào kho tri thức Bot "${agentId}".`)
      void qc.invalidateQueries({ queryKey })
      void qc.invalidateQueries({ queryKey: ['workspace-documents'] })
    },
    onError: (err) => onError(err instanceof Error ? err.message : 'Tải lên tài liệu thất bại.'),
  })

  const syncMut = useMutation({
    mutationFn: () =>
      postSyncDocumentUrl(cfg, {
        name: docName.trim(),
        title: docName.trim(),
        url: urlValue.trim(),
        agent_id: agentId,
      }),
    onSuccess: () => {
      onFeedback(`Đã đồng bộ "${docName.trim()}" vào kho tri thức Bot "${agentId}".`)
      setDocName('')
      setUrlValue('')
      void qc.invalidateQueries({ queryKey })
      void qc.invalidateQueries({ queryKey: ['workspace-documents'] })
    },
    onError: (err) => onError(err instanceof Error ? err.message : 'Đồng bộ URL thất bại.'),
  })

  const deleteMut = useMutation({
    mutationFn: (docId: string) => deleteDocument(cfg, docId),
    onSuccess: (res) => {
      onFeedback(`Đã xóa tài liệu "${res.document_id}" khỏi kho dữ liệu.`)
      void qc.invalidateQueries({ queryKey })
      void qc.invalidateQueries({ queryKey: ['workspace-documents'] })
    },
    onError: (err) => onError(err instanceof Error ? err.message : 'Không thể xóa tài liệu.'),
  })

  const docs = docsQuery.data?.documents ?? []
  const corpusMode = docsQuery.data?.corpus_mode
  const corpusBytes = docsQuery.data?.corpus_bytes ?? 0
  const corpusWarnBytes = docsQuery.data?.corpus_warn_bytes ?? 600 * 1024
  const corpusLimitBytes = docsQuery.data?.corpus_limit_bytes ?? 800 * 1024
  const corpusKB = (corpusBytes / 1024).toFixed(1)
  const rawEstTokens = docsQuery.data?.corpus_est_tokens ?? Math.round(corpusBytes / 4)
  const estTokens = rawEstTokens.toLocaleString('vi-VN')
  const usagePct = corpusLimitBytes > 0 ? Math.min(100, Math.round((corpusBytes / corpusLimitBytes) * 100)) : 0
  const isOverflow = corpusMode === 'over_limit' || corpusBytes > corpusLimitBytes
  const isNearLimit = !isOverflow && corpusBytes >= corpusWarnBytes

  return (
    <div className="space-y-4">
      {corpusMode && corpusMode !== 'empty' && (
        <div
          className={`rounded-control border px-3.5 py-2.5 text-xs text-ink space-y-2 ${
            isOverflow
              ? 'border-danger/40 bg-danger-soft/30'
              : isNearLimit
                ? 'border-warn/30 bg-warn-soft/25'
                : 'border-ok/30 bg-ok/5'
          }`}
        >
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex flex-wrap items-center gap-2">
              <StatusBadge tone={isOverflow ? 'danger' : isNearLimit ? 'warning' : 'success'}>
                {isOverflow
                  ? 'Vượt trần 200K tokens (800 KB)'
                  : isNearLimit
                    ? 'Full-Text Cache · Gần trần 200K'
                    : 'Full-Text + Prompt Cache'}
              </StatusBadge>
              <span className="text-ink-muted">
                Chữ thuần UTF-8: <strong className="text-ink">{corpusKB} KB</strong> (~{estTokens} tokens)
                {isOverflow
                  ? ' — hệ thống chỉ nạp tối đa 800 KB (~200K tokens) vào Prompt Cache để khóa Short-Tier (tránh nhân 2x giá); hãy xóa bớt tài liệu cũ/trùng.'
                  : isNearLimit
                    ? ' — sắp chạm trần 800 KB (~200K tokens), nên giữ kho gọn để tránh Context Rot.'
                    : ' — nạp nguyên văn 100% vào Prompt Cache (0 ms truy hồi, không cắt chunk, không Vector/Rerank).'}
              </span>
            </div>
            <span className="font-mono text-[11px] text-ink-subtle shrink-0">
              {usagePct}% / 800 KB (~200K tokens)
            </span>
          </div>
          <div className="h-1.5 w-full rounded-full bg-surface-muted overflow-hidden">
            <div
              className={`h-full rounded-full transition-all ${
                isOverflow ? 'bg-danger' : isNearLimit ? 'bg-warn' : 'bg-ok'
              }`}
              style={{ width: `${usagePct}%` }}
            />
          </div>
          <p className="text-[11px] text-ink-subtle">
            Quy tắc ước lượng: ~4 KB văn bản thuần UTF-8 ≈ 1.000 tokens (tính trên chữ sau bóc tách, không tính dung lượng file nén .docx hay ảnh trong .pdf).
          </p>
        </div>
      )}
      {canManage && (
        <div className="rounded-card border border-line bg-surface p-4 space-y-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-1.5">
              <button
                type="button"
                onClick={() => setIngestTab('file')}
                className={`inline-flex items-center gap-1.5 px-3 py-1.5 rounded-control text-xs border transition-colors cursor-pointer ${
                  ingestTab === 'file'
                    ? 'bg-accent-soft text-accent border-accent/30 font-medium'
                    : 'bg-surface-muted text-ink-muted border-line hover:text-ink'
                }`}
              >
                <Upload className="w-3.5 h-3.5" />
                Tải file lên Bot này
              </button>
              <button
                type="button"
                onClick={() => setIngestTab('url')}
                className={`inline-flex items-center gap-1.5 px-3 py-1.5 rounded-control text-xs border transition-colors cursor-pointer ${
                  ingestTab === 'url'
                    ? 'bg-accent-soft text-accent border-accent/30 font-medium'
                    : 'bg-surface-muted text-ink-muted border-line hover:text-ink'
                }`}
              >
                <Globe className="w-3.5 h-3.5" />
                Đồng bộ từ Link URL (Google Docs / Sheets)
              </button>
            </div>
            <span className="text-[11px] text-ink-subtle">
              Tài liệu tải lên sẽ gắn riêng cho Bot <strong className="text-ink">{agentName || 'này'}</strong>
            </span>
          </div>

          {ingestTab === 'file' ? (
            <label className="flex flex-col sm:flex-row items-center justify-between gap-3 rounded-control border border-dashed border-line-strong bg-surface-muted/50 px-4 py-4 cursor-pointer hover:bg-surface-muted transition-colors">
              <div className="flex items-center gap-3 text-xs">
                <div className="h-9 w-9 rounded-control bg-accent-soft text-accent flex items-center justify-center shrink-0">
                  {uploadMut.isPending ? <Loader2 className="w-4 h-4 animate-spin" /> : <Upload className="w-4 h-4" />}
                </div>
                <div>
                  <p className="font-medium text-ink">
                    {uploadMut.isPending ? 'Đang làm sạch tài liệu & lưu vào kho tri thức...' : 'Chọn tệp tài liệu từ máy tính để nạp thẳng vào Bot này'}
                  </p>
                  <p className="text-[11px] text-ink-subtle mt-0.5">
                    Hỗ trợ PDF, DOCX, XLSX, CSV, TXT, Markdown (tối đa 20MB). Tự động làm sạch văn bản &amp; lưu thẳng cho Full Data Caching.
                  </p>
                </div>
              </div>
              <span className="shrink-0 rounded-control border border-line bg-surface px-3 py-1.5 text-xs font-medium text-ink">
                Chọn file
              </span>
              <input
                type="file"
                accept=".pdf,.docx,.xlsx,.csv,.txt,.md"
                className="hidden"
                disabled={uploadMut.isPending}
                onChange={(e) => {
                  const f = e.target.files?.[0]
                  if (f) uploadMut.mutate(f)
                  e.target.value = ''
                }}
              />
            </label>
          ) : (
            <div className="space-y-3">
              <div className="grid grid-cols-1 md:grid-cols-3 gap-3">
                <label className="space-y-1 text-xs text-ink-muted">
                  <span>Tên tài liệu hiển thị *</span>
                  <input
                    className={INPUT_CLS}
                    value={docName}
                    onChange={(e) => setDocName(e.target.value)}
                    placeholder="vd: Bảng giá dịch vụ Spa 2026"
                  />
                </label>
                <label className="space-y-1 text-xs text-ink-muted md:col-span-2">
                  <span>Link nguồn https:// (Google Sheets / Google Docs / CSV / MD) *</span>
                  <input
                    className={`${INPUT_CLS} font-mono`}
                    value={urlValue}
                    onChange={(e) => setUrlValue(e.target.value)}
                    placeholder="https://docs.google.com/spreadsheets/d/..."
                  />
                </label>
              </div>
              <div className="flex justify-end">
                <Button
                  variant="primary"
                  disabled={syncMut.isPending || !docName.trim() || !urlValue.trim()}
                  onClick={() => syncMut.mutate()}
                >
                  {syncMut.isPending ? <Loader2 className="w-3.5 h-3.5 animate-spin" /> : <Globe className="w-3.5 h-3.5" />}
                  {syncMut.isPending ? 'Đang tải & làm sạch văn bản...' : 'Đồng bộ URL vào Bot'}
                </Button>
              </div>
            </div>
          )}
        </div>
      )}

      <div className="space-y-2">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <p className="text-xs font-semibold uppercase tracking-wide text-ink-subtle">
            Tài liệu thuộc Bot {agentName ? `"${agentName}"` : ''} ({docs.length})
          </p>
          <span className="text-[11px] text-ink-subtle">
            Bấm <strong className="text-ink">Xem nội dung</strong> để kiểm tra văn bản sạch nguyên văn nạp vào Prompt Cache
          </span>
        </div>

        {docsQuery.isLoading ? (
          <div className="rounded-card border border-line bg-surface p-6 flex items-center gap-2 text-xs text-ink-subtle">
            <Loader2 className="w-4 h-4 animate-spin" />
            Đang tải danh sách tài liệu của Bot...
          </div>
        ) : docs.length === 0 ? (
          <EmptyState
            icon={FileText}
            title="Bot chưa có tài liệu nào"
            description="Hãy tải file lên hoặc dán link Google Docs / Sheets ở khung phía trên để nạp tri thức cho riêng Bot này."
          />
        ) : (
          <div className="divide-y divide-line rounded-card border border-line bg-surface overflow-hidden">
            {docs.map((d) => {
              const isUrl = d.source_kind === 'url' || Boolean(d.source_url)
              const statusLabel = d.status || 'active'
              return (
                <div
                  key={d.id}
                  className="px-4 py-3 flex flex-col sm:flex-row sm:items-center justify-between gap-3 hover:bg-surface-muted/40 transition-colors"
                >
                  <div className="min-w-0 space-y-1">
                    <div className="flex flex-wrap items-center gap-2">
                      {isUrl ? (
                        <Globe className="w-4 h-4 text-accent shrink-0" />
                      ) : (
                        <FileText className="w-4 h-4 text-accent shrink-0" />
                      )}
                      <span className="text-sm font-medium text-ink truncate">{d.title || 'Tài liệu chưa đặt tên'}</span>
                      <StatusBadge tone={isUrl ? 'info' : 'neutral'}>
                        {isUrl ? 'Đồng bộ Link URL' : 'Tải file máy tính'}
                      </StatusBadge>
                      <StatusBadge tone={statusLabel === 'active' ? 'success' : 'neutral'}>{statusLabel}</StatusBadge>
                      {d.version > 0 && <StatusBadge tone="neutral">v{d.version}</StatusBadge>}
                    </div>
                    <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-[11px] text-ink-subtle">
                      {d.source_url ? (
                        <a
                          href={d.source_url}
                          target="_blank"
                          rel="noreferrer"
                          className="inline-flex items-center gap-1 text-accent hover:underline truncate max-w-xl"
                        >
                          <ExternalLink className="w-3 h-3 shrink-0" />
                          <span className="truncate">{d.source_url}</span>
                        </a>
                      ) : d.source_filename ? (
                        <span>Tên tệp: <strong className="font-medium text-ink-muted">{d.source_filename}</strong></span>
                      ) : (
                        <span>Nguồn: Tải lên trực tiếp từ máy tính</span>
                      )}
                    </div>
                    {(d.near_duplicate_of || d.structure_advice) && (
                      <div className="space-y-1 pt-1">
                        {d.near_duplicate_of && (
                          <div className="inline-flex flex-wrap items-center gap-1.5 rounded-control border border-warn/30 bg-warn-soft/50 px-2 py-1 text-[11px] text-warn">
                            <AlertTriangle className="w-3.5 h-3.5 shrink-0" />
                            <span>
                              Có thể trùng / thay thế tài liệu <strong>"{d.near_duplicate_of}"</strong> — hãy kiểm tra để tránh Bot lấy nhầm dữ liệu cũ.
                            </span>
                            {canManage && d.near_duplicate_id && (
                              <button
                                type="button"
                                disabled={deleteMut.isPending}
                                onClick={() => {
                                  const dupDoc = docs.find((x) => x.id === d.near_duplicate_id)
                                  if (dupDoc) setPendingDelete(dupDoc)
                                }}
                                className="ml-1 rounded px-1.5 py-0.5 text-[10px] font-semibold bg-warn/15 hover:bg-warn/25 text-warn border border-warn/40 transition"
                              >
                                Xóa bản cũ này
                              </button>
                            )}
                          </div>
                        )}
                        {d.structure_advice && (
                          <div className="inline-flex items-start gap-1.5 rounded-control border border-warn/30 bg-warn-soft/40 px-2 py-1 text-[11px] text-ink-muted">
                            <AlertTriangle className="w-3.5 h-3.5 text-warn shrink-0 mt-0.5" />
                            <span>{d.structure_advice}</span>
                          </div>
                        )}
                      </div>
                    )}
                  </div>
                  <div className="flex items-center gap-2 shrink-0">
                    <Button
                      variant="secondary"
                      size="sm"
                      onClick={() => setInspectDocId(d.id)}
                      title="Xem trước nội dung văn bản sạch mà Bot sẽ đọc"
                    >
                      <Layers className="w-3.5 h-3.5 text-accent" />
                      Xem nội dung
                    </Button>
                    {canManage && (
                      <Button variant="ghost" size="sm" disabled={deleteMut.isPending} onClick={() => setPendingDelete(d)}>
                        <Trash2 className="w-3.5 h-3.5 text-danger" />
                        Xóa
                      </Button>
                    )}
                  </div>
                </div>
              )
            })}
          </div>
        )}
      </div>

      <ConfirmDialog
        open={Boolean(pendingDelete)}
        title={`Xóa tài liệu "${pendingDelete?.title || pendingDelete?.id || ''}"?`}
        description="Tài liệu sẽ bị xóa khỏi kho tri thức và tự động làm mới Prompt Cache của Bot."
        confirmLabel="Xóa tài liệu"
        loading={deleteMut.isPending}
        onCancel={() => setPendingDelete(null)}
        onConfirm={() => {
          if (pendingDelete) {
            deleteMut.mutate(pendingDelete.id, { onSettled: () => setPendingDelete(null) })
          }
        }}
      />

      <DocumentInspectDrawer
        docId={inspectDocId}
        onClose={() => setInspectDocId(null)}
      />
    </div>
  )
}
