import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Plus, Upload } from 'lucide-react'
import { upsertAgentSource } from '../api/agents'
import { getDocuments, postUploadDocument } from '../api/documents'
import type { ClientConfig } from '../api/http'
import { toSlug } from '../lib/slug'
import { Button } from './ui/Button'

const INPUT_CLS =
  'w-full rounded-control border border-line bg-surface-muted px-3 py-1.5 text-xs text-ink focus:border-ink focus:bg-surface focus:outline-none'

interface AgentSourceRagFormProps {
  cfg: ClientConfig
  workspaceId: string
  agentId: string
  onFeedback: (msg: string) => void
  onError: (msg: string) => void
}

export function AgentSourceRagForm({ cfg, workspaceId, agentId, onFeedback, onError }: AgentSourceRagFormProps) {
  const qc = useQueryClient()
  const [ragMode, setRagMode] = useState<'file' | 'url'>('file')
  const [sourceId, setSourceId] = useState('')
  const [name, setName] = useState('')
  const [urlValue, setUrlValue] = useState('')
  const [selectedDocs, setSelectedDocs] = useState<string[]>([])

  const docsQuery = useQuery({
    queryKey: ['tenant-documents-for-agent', cfg.tenantHint],
    queryFn: () => getDocuments(cfg),
  })

  const uploadMut = useMutation({
    mutationFn: (file: File) => postUploadDocument(cfg, file),
    onSuccess: (res, file) => {
      if (res.job.document_id) {
        const docId = res.job.document_id
        setSelectedDocs((prev) => (prev.includes(docId) ? prev : [...prev, docId]))
      }
      onFeedback(`Đã tải lên "${file.name}" (job: ${res.job.job_id}). Danh sách tài liệu đã được làm mới.`)
      void qc.invalidateQueries({ queryKey: ['tenant-documents-for-agent', cfg.tenantHint] })
    },
    onError: (err) => onError(err instanceof Error ? err.message : 'Tải lên tài liệu thất bại.'),
  })

  const saveMut = useMutation({
    mutationFn: () =>
      ragMode === 'url'
        ? upsertAgentSource(cfg, workspaceId, agentId, {
            source_id: sourceId.trim().toLowerCase(),
            name: name.trim(),
            source_type: 'url',
            engine: 'web',
            config: { url: urlValue.trim() },
          })
        : upsertAgentSource(cfg, workspaceId, agentId, {
            source_id: sourceId.trim().toLowerCase(),
            name: name.trim(),
            source_type: 'file',
            engine: 'rag_docs',
            config: { document_ids: selectedDocs },
          }),
    onSuccess: (saved) => {
      onFeedback(`Đã gắn nguồn "${saved.name}" (${saved.source_id}) vào Bot.`)
      setSourceId('')
      setName('')
      setUrlValue('')
      setSelectedDocs([])
      void qc.invalidateQueries({ queryKey: ['agent-sources', workspaceId, agentId] })
    },
    onError: (err) => onError(err instanceof Error ? err.message : 'Không thể lưu nguồn dữ liệu.'),
  })

  const docs = docsQuery.data?.documents ?? []

  return (
    <div className="rounded-card border border-line bg-surface p-4 space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex gap-1.5">
          <button
            type="button"
            onClick={() => setRagMode('file')}
            className={`px-3 py-1.5 rounded-control text-xs border ${
              ragMode === 'file' ? 'bg-accent-soft text-accent border-accent/30 font-medium' : 'bg-surface-muted text-ink-muted border-line'
            }`}
          >
            Tài liệu (Upload / Chọn có sẵn)
          </button>
          <button
            type="button"
            onClick={() => setRagMode('url')}
            className={`px-3 py-1.5 rounded-control text-xs border ${
              ragMode === 'url' ? 'bg-accent-soft text-accent border-accent/30 font-medium' : 'bg-surface-muted text-ink-muted border-line'
            }`}
          >
            Đường dẫn Website (URL)
          </button>
        </div>
        {ragMode === 'file' && (
          <label className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-control border border-line bg-surface-muted text-xs font-medium text-ink cursor-pointer hover:bg-surface">
            <Upload className="w-3.5 h-3.5" />
            {uploadMut.isPending ? 'Đang tải lên...' : 'Upload file mới (PDF/DOCX/XLSX)'}
            <input
              type="file"
              accept=".pdf,.docx,.xlsx,.txt,.md"
              className="hidden"
              disabled={uploadMut.isPending}
              onChange={(e) => {
                const f = e.target.files?.[0]
                if (f) uploadMut.mutate(f)
                e.target.value = ''
              }}
            />
          </label>
        )}
      </div>

      <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
        <label className="space-y-1 text-xs text-ink-muted">
          <span>Tên hiển thị *</span>
          <input
            className={INPUT_CLS}
            value={name}
            onChange={(e) => {
              const next = e.target.value
              setName(next)
              if (!sourceId || sourceId === toSlug(name)) {
                setSourceId(toSlug(next))
              }
            }}
            placeholder="vd: Bộ tài liệu chính sách"
          />
        </label>
        <label className="space-y-1 text-xs text-ink-muted">
          <span>Mã nguồn (tự sinh) *</span>
          <input className={`${INPUT_CLS} font-mono`} value={sourceId} onChange={(e) => setSourceId(e.target.value)} placeholder="vd: bo-tai-lieu-chinh-sach" />
        </label>
      </div>

      {ragMode === 'file' ? (
        <div className="space-y-2">
          <p className="text-xs text-ink-muted">Chọn tài liệu đã nạp để gắn vào Bot ({selectedDocs.length} đã chọn):</p>
          {docs.length === 0 ? (
            <p className="text-xs text-ink-subtle italic">Chưa có tài liệu nào trong kho — bấm &ldquo;Upload file mới&rdquo; ở góc trên phải.</p>
          ) : (
            <div className="max-h-40 overflow-y-auto divide-y divide-line rounded-control border border-line bg-surface-muted/40">
              {docs.map((d) => (
                <label key={d.id} className="flex items-center gap-2.5 px-3 py-2 text-xs cursor-pointer hover:bg-surface">
                  <input
                    type="checkbox"
                    checked={selectedDocs.includes(d.id)}
                    onChange={() =>
                      setSelectedDocs((prev) => (prev.includes(d.id) ? prev.filter((x) => x !== d.id) : [...prev, d.id]))
                    }
                  />
                  <span className="font-medium text-ink">{d.title || d.id}</span>
                  <span className="font-mono text-ink-subtle">{d.id}</span>
                </label>
              ))}
            </div>
          )}
        </div>
      ) : (
        <label className="block space-y-1 text-xs text-ink-muted">
          <span>Địa chỉ URL công khai (chống SSRF) *</span>
          <input className={INPUT_CLS} value={urlValue} onChange={(e) => setUrlValue(e.target.value)} placeholder="https://docs.company.com/handbook" />
        </label>
      )}

      <div className="flex justify-end">
        <Button
          variant="primary"
          disabled={saveMut.isPending || !sourceId.trim() || !name.trim() || (ragMode === 'file' ? selectedDocs.length === 0 : !urlValue.trim())}
          onClick={() => saveMut.mutate()}
        >
          <Plus className="w-3.5 h-3.5" />
          {saveMut.isPending ? 'Đang lưu...' : 'Gắn nguồn vào Bot'}
        </Button>
      </div>
    </div>
  )
}
