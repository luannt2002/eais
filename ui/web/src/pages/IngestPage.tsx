import { useMutation, useQuery } from '@tanstack/react-query'
import {
  Database,
  FileSearch,
  FileSpreadsheet,
  FileText,
  Loader2,
  RefreshCw,
  Search,
  Trash2,
  Upload,
} from 'lucide-react'
import { useMemo, useRef, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { ApiError, deleteDocument, getDocuments, getJob, postUploadDocument } from '../api/client'
import type { IngestJob, UploadResponse } from '../api/types'
import { DocumentInspectDrawer } from '../components/DocumentInspectDrawer'
import { StatusBadge, toneForOutcome } from '../components/StatusBadge'
import { SyncUrlCard } from '../components/SyncUrlCard'
import { Button } from '../components/ui/Button'
import { ConfirmDialog } from '../components/ui/ConfirmDialog'
import { EmptyState } from '../components/ui/EmptyState'
import { Field, TextInput } from '../components/ui/Field'
import { InlineAlert } from '../components/ui/InlineAlert'
import { PageHeader } from '../components/ui/PageHeader'
import { ListSearchBar, PaginationBar, useClientPagination } from '../components/ui/PaginationBar'
import { SectionCard } from '../components/ui/SectionCard'
import { useSessionStore } from '../store/session'

export function IngestPage() {
  const { baseUrl, token, tenantHint, recentJobs, addJob } = useSessionStore()
  const [searchParams, setSearchParams] = useSearchParams()
  const gapTopic = (searchParams.get('gap') ?? '').trim()
  const fileInputRef = useRef<HTMLInputElement>(null)
  const [selectedFile, setSelectedFile] = useState<File | null>(null)
  const [validFrom, setValidFrom] = useState('')
  const [validTo, setValidTo] = useState('')
  const [uploadResult, setUploadResult] = useState<UploadResponse | null>(null)
  const [uploadError, setUploadError] = useState<ApiError | null>(null)
  const [jobLookupId, setJobLookupId] = useState('')
  const [docSearch, setDocSearch] = useState('')
  const [pendingDeleteDocId, setPendingDeleteDocId] = useState<string | null>(null)
  const [inspectDocId, setInspectDocId] = useState<string | null>(() => searchParams.get('doc'))
  const [lookedUpJob, setLookedUpJob] = useState<IngestJob | null>(null)

  const setInspectDoc = (id: string | null) => {
    setInspectDocId(id)
    const next = new URLSearchParams(searchParams)
    if (id) next.set('doc', id)
    else next.delete('doc')
    setSearchParams(next, { replace: true })
  }

  const docsQuery = useQuery({
    queryKey: ['documents', baseUrl, token, tenantHint],
    queryFn: () => getDocuments({ baseUrl, token, tenantHint }),
    enabled: token.trim().length > 0,
  })

  const uploadMutation = useMutation({
    mutationFn: (file: File) =>
      postUploadDocument({ baseUrl, token, tenantHint }, file, { validFrom, validTo }),
    onSuccess: (res) => {
      setUploadError(null)
      setUploadResult(res)
      setSelectedFile(null)
      if (fileInputRef.current) fileInputRef.current.value = ''
      if (res.job) addJob(res.job)
      void docsQuery.refetch()
    },
    onError: (err) => {
      setUploadResult(null)
      setUploadError(err instanceof ApiError ? err : new ApiError(0, { error: String(err) }))
    },
  })

  const deleteMutation = useMutation({
    mutationFn: (docId: string) => deleteDocument({ baseUrl, token, tenantHint }, docId),
    onSuccess: () => {
      void docsQuery.refetch()
    },
  })

  const jobMutation = useMutation({
    mutationFn: (id: string) => getJob({ baseUrl, token, tenantHint }, id),
    onSuccess: (job) => {
      setLookedUpJob(job)
      addJob(job)
    },
  })

  function handleUpload() {
    if (!selectedFile || uploadMutation.isPending) return
    uploadMutation.mutate(selectedFile)
  }

  const documents = docsQuery.data?.documents ?? []
  const filteredDocs = useMemo(() => {
    const q = docSearch.trim().toLowerCase()
    if (!q) return documents
    return documents.filter(
      (d) =>
        d.id.toLowerCase().includes(q) ||
        (d.title || '').toLowerCase().includes(q) ||
        (d.status || '').toLowerCase().includes(q),
    )
  }, [documents, docSearch])

  const docPager = useClientPagination(filteredDocs, 10)

  return (
    <div className="flex-1 flex flex-col min-h-0">
      <PageHeader
        icon={Database}
        title="Kho tài liệu công ty"
        subtitle="Tải lên, đồng bộ URL và kiểm định chất lượng tài liệu theo chuẩn BiTemporal."
        actions={
          <Button
            variant="secondary"
            size="sm"
            loading={docsQuery.isFetching}
            icon={<RefreshCw className="h-3.5 w-3.5" />}
            onClick={() => void docsQuery.refetch()}
          >
            Làm mới ({documents.length})
          </Button>
        }
      />

      <div className="flex-1 overflow-y-auto p-4 sm:p-6">
        <div className="max-w-6xl mx-auto space-y-6">
          {gapTopic && (
            <InlineAlert tone="warning">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <span>
                  <strong>Bổ sung tài liệu cho khoảng trống tri thức:</strong> «{gapTopic}»
                </span>
                <button
                  type="button"
                  onClick={() => {
                    const next = new URLSearchParams(searchParams)
                    next.delete('gap')
                    setSearchParams(next, { replace: true })
                  }}
                  className="underline font-medium cursor-pointer"
                >
                  Đóng
                </button>
              </div>
            </InlineAlert>
          )}

          <div className="grid grid-cols-1 xl:grid-cols-12 gap-6 items-start">
            <section className="xl:col-span-7 space-y-5">
              <SectionCard
                icon={Upload}
                title="Tải lên tài liệu / bảng số liệu mới"
                description="Hỗ trợ Word, PDF, Excel, CSV, Markdown · Tối đa 20MB · Tự kiểm định chất lượng trước khi lưu vào PostgreSQL."
              >
                <div
                  onClick={() => fileInputRef.current?.click()}
                  className="cursor-pointer rounded-card border border-dashed border-line-strong bg-surface-muted/40 p-6 text-center hover:border-accent hover:bg-surface-muted transition-colors"
                >
                  <input
                    ref={fileInputRef}
                    type="file"
                    className="hidden"
                    onChange={(e) => setSelectedFile(e.target.files?.[0] ?? null)}
                  />
                  <FileSpreadsheet className="h-7 w-7 mx-auto text-ink-subtle" />
                  {selectedFile ? (
                    <div className="mt-2 space-y-0.5">
                      <div className="text-sm font-medium text-ink">{selectedFile.name}</div>
                      <div className="text-xs font-mono tabular-nums text-ink-subtle">
                        {(selectedFile.size / 1024).toFixed(1)} KB
                      </div>
                    </div>
                  ) : (
                    <div className="mt-2 text-xs text-ink-muted">
                      Nhấn để chọn tệp từ máy và chạy cổng kiểm định chất lượng tài liệu
                    </div>
                  )}
                </div>

                <p className="text-[11px] text-ink-subtle">
                  Lưu ý: Khung tải lên này nạp tài liệu tri thức RAG (<code>/v1/ingest/upload</code>). Dữ liệu bảng số liệu đối soát &amp; Quarantine chạy qua luồng nạp nguồn cấu hình (<code>/v1/ingest</code> + <code>sources.yaml</code>).
                </p>

                <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                  <Field label="Hiệu lực từ (BiTemporal valid_from, tùy chọn)">
                    <TextInput
                      type="date"
                      value={validFrom}
                      onChange={(e) => setValidFrom(e.target.value)}
                    />
                  </Field>
                  <Field label="Hiệu lực đến (BiTemporal valid_to, tùy chọn)">
                    <TextInput
                      type="date"
                      value={validTo}
                      onChange={(e) => setValidTo(e.target.value)}
                    />
                  </Field>
                </div>

                <div className="flex justify-end">
                  <Button
                    variant="brand"
                    size="sm"
                    loading={uploadMutation.isPending}
                    disabled={!selectedFile || uploadMutation.isPending}
                    icon={<Upload className="h-3.5 w-3.5" />}
                    onClick={handleUpload}
                  >
                    Tải lên &amp; Nạp dữ liệu
                  </Button>
                </div>
              </SectionCard>

              {uploadError && (
                <InlineAlert tone="danger">
                  <div className="space-y-1.5">
                    <div className="font-semibold">
                      Nạp thất bại (HTTP {uploadError.status || 'ERR'}): {uploadError.body.error}
                    </div>
                    {uploadError.body.fault && (
                      <div className="font-mono text-[11px]">fault: {uploadError.body.fault}</div>
                    )}
                    {uploadError.body.ingest_report && (
                      <pre className="rounded-control bg-surface p-2.5 text-[11px] font-mono text-ink overflow-auto max-h-48 border border-line">
                        {JSON.stringify(uploadError.body.ingest_report, null, 2)}
                      </pre>
                    )}
                  </div>
                </InlineAlert>
              )}

              <SyncUrlCard onSynced={() => void docsQuery.refetch()} />

              <SectionCard
                icon={FileText}
                title={`Tài liệu đang có trong kho (${documents.length})`}
                description="Bấm Soi kiểm định để xem báo cáo 4 chặng, từng chunk và trạng thái chỉ mục Vector DB."
              >
                {documents.length > 0 && (
                  <ListSearchBar
                    value={docSearch}
                    onChange={(v) => {
                      setDocSearch(v)
                      docPager.resetPage()
                    }}
                    placeholder="Tìm tài liệu theo tên, mã hoặc trạng thái..."
                  />
                )}

                {docsQuery.isLoading ? (
                  <div className="py-6 flex items-center justify-center gap-2 text-xs text-ink-subtle">
                    <Loader2 className="h-4 w-4 animate-spin" /> Đang tải danh sách tài liệu...
                  </div>
                ) : documents.length === 0 ? (
                  <EmptyState
                    icon={FileText}
                    title="Chưa có tài liệu nào trong kho"
                    description="Hãy tải lên tệp đầu tiên ở khung phía trên hoặc đồng bộ từ URL công khai."
                  />
                ) : filteredDocs.length === 0 ? (
                  <p className="py-6 text-center text-xs text-ink-subtle">Không tìm thấy tài liệu khớp từ khóa.</p>
                ) : (
                  <div className="space-y-3">
                    <div className="divide-y divide-line -mx-5 sm:-mx-6 border-t border-line">
                      {docPager.pageItems.map((doc) => (
                        <div
                          key={`${doc.id}@${doc.version}`}
                          className="px-5 sm:px-6 py-3.5 flex flex-wrap items-center justify-between gap-3 hover:bg-surface-muted/40 transition-colors"
                        >
                          <div className="min-w-0">
                            <div className="text-sm font-medium text-ink truncate">
                              {doc.title || doc.id}
                            </div>
                            <div className="text-[11px] text-ink-subtle mt-0.5 flex items-center gap-2 flex-wrap">
                              <span className="font-mono">{doc.id}</span>
                              <span>·</span>
                              <span>v{doc.version}</span>
                              {doc.acl && doc.acl.length > 0 && (
                                <>
                                  <span>·</span>
                                  <span>ACL: {doc.acl.join(', ')}</span>
                                </>
                              )}
                            </div>
                          </div>
                          <div className="flex items-center gap-1.5 shrink-0">
                            <StatusBadge tone={doc.status === 'effective' || doc.status === 'published' ? 'success' : 'neutral'}>
                              {doc.status === 'effective' || doc.status === 'published' ? 'Đang hiệu lực' : doc.status || 'Đã lưu'}
                            </StatusBadge>
                            <Button
                              variant="secondary"
                              size="sm"
                              icon={<FileSearch className="h-3 w-3" />}
                              onClick={() => setInspectDoc(doc.id)}
                            >
                              Soi kiểm định
                            </Button>
                            <Button
                              variant="ghost"
                              size="sm"
                              disabled={deleteMutation.isPending}
                              onClick={() => setPendingDeleteDocId(doc.id)}
                              title="Xóa tài liệu khỏi kho"
                            >
                              <Trash2 className="h-3.5 w-3.5 text-danger" />
                            </Button>
                          </div>
                        </div>
                      ))}
                    </div>
                    <PaginationBar
                      page={docPager.page}
                      totalPages={docPager.totalPages}
                      totalItems={docPager.totalItems}
                      startIndex={docPager.startIndex}
                      endIndex={docPager.endIndex}
                      onPageChange={docPager.setPage}
                    />
                  </div>
                )}
              </SectionCard>

              {uploadResult && (
                <SectionCard
                  title="Kết quả Upload & Doc Gate"
                  actions={
                    <div className="flex items-center gap-1.5">
                      <StatusBadge tone={toneForOutcome(uploadResult.ingest_report.status)} mono>
                        {uploadResult.ingest_report.status || 'OK'}
                      </StatusBadge>
                      <StatusBadge tone="info" mono>
                        {uploadResult.ingest_report.total_chunks ?? 0} chunks
                      </StatusBadge>
                    </div>
                  }
                >
                  <div className="text-xs font-mono text-ink-muted">
                    job_id: {uploadResult.job.job_id} · doc: {uploadResult.job.document_id || '-'}
                  </div>
                  <pre className="rounded-control border border-line bg-surface-muted p-3 text-xs font-mono text-ink overflow-auto max-h-72 whitespace-pre-wrap">
                    {uploadResult.markdown}
                  </pre>
                </SectionCard>
              )}
            </section>

            <aside className="xl:col-span-5 space-y-5">
              <SectionCard icon={Search} title="Tra cứu tiến trình nạp tài liệu">
                <form
                  onSubmit={(e) => {
                    e.preventDefault()
                    if (jobLookupId.trim() && !jobMutation.isPending) jobMutation.mutate(jobLookupId.trim())
                  }}
                  className="flex gap-2"
                >
                  <TextInput
                    value={jobLookupId}
                    onChange={(e) => setJobLookupId(e.target.value)}
                    placeholder="Nhập job_id..."
                    className="flex-1 font-mono"
                  />
                  <Button
                    type="submit"
                    variant="secondary"
                    size="sm"
                    loading={jobMutation.isPending}
                    disabled={jobMutation.isPending || !jobLookupId.trim()}
                    icon={<Search className="h-3.5 w-3.5" />}
                  >
                    Tra cứu
                  </Button>
                </form>
                {jobMutation.isError && (
                  <InlineAlert tone="danger">
                    {jobMutation.error instanceof ApiError
                      ? jobMutation.error.body.error
                      : 'Không tìm thấy job.'}
                  </InlineAlert>
                )}
                {lookedUpJob && (
                  <div className="rounded-control border border-line bg-surface-muted p-3 text-xs space-y-1 font-mono">
                    <div className="flex items-center justify-between gap-2">
                      <span className="font-semibold text-ink truncate">{lookedUpJob.job_id}</span>
                      <StatusBadge tone={toneForOutcome(lookedUpJob.status)} mono>
                        {lookedUpJob.status}
                      </StatusBadge>
                    </div>
                    <div className="text-ink-muted">source: {lookedUpJob.source}</div>
                    {lookedUpJob.error && <div className="text-danger">{lookedUpJob.error}</div>}
                  </div>
                )}
              </SectionCard>

              <SectionCard title={`Jobs trong phiên (${recentJobs.length})`}>
                {recentJobs.length === 0 ? (
                  <p className="text-xs text-ink-subtle">Chưa có job nào trong phiên này.</p>
                ) : (
                  <ul className="divide-y divide-line rounded-control border border-line bg-surface max-h-72 overflow-y-auto">
                    {recentJobs.map((j) => (
                      <li key={j.job_id} className="px-3.5 py-2.5 flex items-center justify-between gap-2">
                        <div className="min-w-0">
                          <div className="text-xs font-mono font-medium text-ink truncate">
                            {j.job_id}
                          </div>
                          <div className="text-xs text-ink-subtle truncate">{j.source}</div>
                        </div>
                        <StatusBadge tone={toneForOutcome(j.status)} mono>
                          {j.status}
                        </StatusBadge>
                      </li>
                    ))}
                  </ul>
                )}
              </SectionCard>
            </aside>
          </div>
        </div>
      </div>

      <DocumentInspectDrawer docId={inspectDocId} onClose={() => setInspectDoc(null)} />
      <ConfirmDialog
        open={Boolean(pendingDeleteDocId)}
        title={`Xóa tài liệu "${pendingDeleteDocId ?? ''}"?`}
        description="Tài liệu và các vector trích xuất tương ứng sẽ bị xóa khỏi kho tri thức của tổ chức."
        confirmLabel="Xóa tài liệu"
        loading={deleteMutation.isPending}
        onCancel={() => setPendingDeleteDocId(null)}
        onConfirm={() => {
          if (pendingDeleteDocId) {
            deleteMutation.mutate(pendingDeleteDocId, { onSettled: () => setPendingDeleteDocId(null) })
          }
        }}
      />
    </div>
  )
}
