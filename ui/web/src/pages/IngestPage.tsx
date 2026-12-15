import { useMutation, useQuery } from '@tanstack/react-query'
import {
  FileSearch,
  FileSpreadsheet,
  FileText,
  Loader2,
  RefreshCw,
  Search,
  Trash2,
  Upload,
  XCircle,
} from 'lucide-react'
import { useRef, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { ApiError, deleteDocument, getDocuments, getJob, postUploadDocument } from '../api/client'
import type { IngestJob, UploadResponse } from '../api/types'
import { DocumentInspectDrawer } from '../components/DocumentInspectDrawer'
import { StatusBadge, toneForOutcome } from '../components/StatusBadge'
import { SyncUrlCard } from '../components/SyncUrlCard'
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
  const [inspectDocId, setInspectDocId] = useState<string | null>(() => searchParams.get('doc'))
  const setInspectDoc = (id: string | null) => {
    setInspectDocId(id)
    const next = new URLSearchParams(searchParams)
    if (id) next.set('doc', id)
    else next.delete('doc')
    setSearchParams(next, { replace: true })
  }
  const [lookedUpJob, setLookedUpJob] = useState<IngestJob | null>(null)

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

  return (
    <div className="flex-1 flex flex-col min-h-0">
      <header className="min-h-14 px-4 sm:px-6 py-2.5 border-b border-slate-200 bg-white flex flex-wrap items-center justify-between gap-2">
        <h1 className="text-base font-semibold text-slate-900">Kho tài liệu công ty</h1>
        <button
          type="button"
          onClick={() => docsQuery.refetch()}
          disabled={docsQuery.isFetching}
          className="inline-flex items-center gap-1.5 rounded-md border border-slate-200 bg-white px-3 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-50 cursor-pointer"
        >
          <RefreshCw className={`h-3.5 w-3.5 ${docsQuery.isFetching ? 'animate-spin' : ''}`} />
          Làm mới danh sách ({documents.length})
        </button>
      </header>

      <div className="p-6 space-y-6">
        {gapTopic && (
          <div className="rounded-lg border border-amber-200 bg-amber-50 px-4 py-3 flex flex-wrap items-center justify-between gap-2 text-xs text-amber-900">
            <div>
              <strong>Bổ sung tài liệu cho Khoảng trống tri thức (A8):</strong> «{gapTopic}»
            </div>
            <button
              type="button"
              onClick={() => {
                searchParams.delete('gap')
                setSearchParams(searchParams, { replace: true })
              }}
              className="underline font-medium cursor-pointer"
            >
              Đóng
            </button>
          </div>
        )}
        <div className="grid grid-cols-1 xl:grid-cols-12 gap-6 items-start">
          <section className="xl:col-span-7 space-y-4">
            <div className="rounded-lg border border-slate-200 bg-white p-5 space-y-4">
              <div className="flex items-center justify-between">
                <div>
                  <h2 className="text-sm font-semibold text-slate-900">
                    Tải lên tài liệu / bảng số liệu mới
                  </h2>
                  <p className="text-xs text-slate-500 mt-0.5">
                    Hỗ trợ 13 định dạng (Word, PDF, Excel, CSV, Markdown…) · Tối đa 20MB · Tự kiểm định chất lượng trước khi lưu vào cơ sở dữ liệu
                  </p>
                </div>
              </div>

              <div
                onClick={() => fileInputRef.current?.click()}
                className="cursor-pointer rounded-lg border border-dashed border-slate-300 bg-slate-50/70 p-6 text-center hover:border-slate-400 hover:bg-slate-50 transition-colors"
              >
                <input
                  ref={fileInputRef}
                  type="file"
                  className="hidden"
                  onChange={(e) => setSelectedFile(e.target.files?.[0] ?? null)}
                />
                <FileSpreadsheet className="h-7 w-7 mx-auto text-slate-400" />
                {selectedFile ? (
                  <div className="mt-2 space-y-0.5">
                    <div className="text-sm font-medium text-slate-900">{selectedFile.name}</div>
                    <div className="text-xs font-mono tabular-nums text-slate-500">
                      {(selectedFile.size / 1024).toFixed(1)} KB
                    </div>
                  </div>
                ) : (
                  <div className="mt-2 text-sm text-slate-600">
                    Chọn tệp từ máy để chạy cổng kiểm định chất lượng và nạp vào kho tenant
                  </div>
                )}
              </div>

              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3 text-xs">
                <label className="space-y-1">
                  <span className="block font-medium text-slate-600">Hiệu lực từ (BiTemporal valid_from, tùy chọn)</span>
                  <input
                    type="date"
                    value={validFrom}
                    onChange={(e) => setValidFrom(e.target.value)}
                    className="w-full rounded-md border border-slate-200 bg-white px-2.5 py-1.5 text-xs text-slate-800"
                  />
                </label>
                <label className="space-y-1">
                  <span className="block font-medium text-slate-600">Hiệu lực đến (BiTemporal valid_to, tùy chọn)</span>
                  <input
                    type="date"
                    value={validTo}
                    onChange={(e) => setValidTo(e.target.value)}
                    className="w-full rounded-md border border-slate-200 bg-white px-2.5 py-1.5 text-xs text-slate-800"
                  />
                </label>
              </div>

              <div className="flex justify-end">
                <button
                  type="button"
                  onClick={handleUpload}
                  disabled={!selectedFile || uploadMutation.isPending}
                  className="inline-flex items-center gap-2 rounded-md bg-slate-900 px-4 py-2 text-sm font-medium text-white hover:bg-slate-800 disabled:opacity-50"
                >
                  {uploadMutation.isPending ? (
                    <Loader2 className="h-4 w-4 animate-spin" />
                  ) : (
                    <Upload className="h-4 w-4" />
                  )}
                  Tải lên &amp; Nạp dữ liệu
                </button>
              </div>
            </div>

            {uploadError && (
              <div className="rounded-lg border border-rose-200 bg-rose-50 p-4 space-y-2">
                <div className="flex items-center gap-2 text-sm font-semibold text-rose-900">
                  <XCircle className="h-4 w-4 text-rose-600" />
                  Nạp thất bại (HTTP {uploadError.status || 'ERR'})
                </div>
                <div className="text-sm text-rose-800">{uploadError.body.error}</div>
                {uploadError.body.fault && (
                  <div className="text-xs font-mono text-rose-700">
                    fault: {uploadError.body.fault}
                  </div>
                )}
                {uploadError.body.ingest_report && (
                  <pre className="mt-2 rounded bg-white/80 p-3 text-xs font-mono text-rose-950 overflow-auto max-h-56 border border-rose-200">
                    {JSON.stringify(uploadError.body.ingest_report, null, 2)}
                  </pre>
                )}
              </div>
            )}

            <SyncUrlCard onSynced={() => void docsQuery.refetch()} />

            <div className="rounded-lg border border-slate-200 bg-white overflow-hidden">
              <div className="px-4 py-3 border-b border-slate-200 flex items-center justify-between">
                <div className="flex items-center gap-2 text-sm font-semibold text-slate-900">
                  <FileText className="h-4 w-4 text-slate-500" />
                  Tài liệu đang có trong kho ({documents.length})
                </div>
                {docsQuery.isLoading && <Loader2 className="h-3.5 w-3.5 animate-spin text-slate-400" />}
              </div>
              {documents.length === 0 ? (
                <div className="p-6 text-center text-xs text-slate-500">
                  Chưa có tài liệu nào trong kho của tổ chức này. Hãy tải lên file đầu tiên ở khung phía trên.
                </div>
              ) : (
                <div className="divide-y divide-slate-100">
                  {documents.map((doc) => (
                    <div
                      key={`${doc.id}@${doc.version}`}
                      className="px-4 py-3 flex items-center justify-between gap-3 hover:bg-slate-50/70"
                    >
                      <div className="min-w-0">
                        <div className="text-sm font-medium text-slate-900 truncate">
                          {doc.title || doc.id}
                        </div>
                        <div className="text-[11px] text-slate-500 mt-0.5 flex items-center gap-2 flex-wrap">
                          <span className="font-mono">{doc.id}</span>
                          <span>·</span>
                          <span>Phiên bản v{doc.version}</span>
                          {doc.acl && doc.acl.length > 0 && (
                            <>
                              <span>·</span>
                              <span>Quyền xem: {doc.acl.join(', ')}</span>
                            </>
                          )}
                        </div>
                      </div>
                      <div className="flex items-center gap-2 shrink-0">
                        <StatusBadge tone={doc.status === 'effective' || doc.status === 'published' ? 'success' : 'neutral'}>
                          {doc.status === 'effective' || doc.status === 'published' ? 'Đang hiệu lực' : doc.status || 'Đã lưu'}
                        </StatusBadge>
                        <button
                          type="button"
                          onClick={() => setInspectDoc(doc.id)}
                          title="Soi kiểm định 4 chặng, từng chunk & Vector DB"
                          className="inline-flex items-center gap-1 rounded border border-blue-200 bg-blue-50 px-2 py-1 text-[11px] font-medium text-blue-700 hover:bg-blue-100 cursor-pointer"
                        >
                          <FileSearch className="h-3 w-3" />
                          Soi kiểm định
                        </button>
                        <button
                          type="button"
                          onClick={() => deleteMutation.mutate(doc.id)}
                          disabled={deleteMutation.isPending}
                          title="Xóa tài liệu khỏi kho"
                          className="inline-flex items-center gap-1 rounded border border-rose-200 bg-rose-50 px-2 py-1 text-[11px] font-medium text-rose-700 hover:bg-rose-100 disabled:opacity-50 cursor-pointer"
                        >
                          <Trash2 className="h-3 w-3" />
                          Xóa
                        </button>
                      </div>
                    </div>
                  ))}
                </div>
              )}
            </div>

            {uploadResult && (
              <div className="rounded-lg border border-slate-200 bg-white divide-y divide-slate-200">
                <div className="p-4 flex items-center justify-between">
                  <div className="text-sm font-semibold text-slate-900">
                    Kết quả Upload &amp; Doc Gate
                  </div>
                  <div className="flex items-center gap-2">
                    <StatusBadge tone={toneForOutcome(uploadResult.ingest_report.status)} mono>
                      {uploadResult.ingest_report.status || 'OK'}
                    </StatusBadge>
                    <StatusBadge tone="info" mono>
                      {uploadResult.ingest_report.total_chunks ?? 0} chunks
                    </StatusBadge>
                  </div>
                </div>
                <div className="p-4 space-y-3">
                  <div className="text-xs font-mono text-slate-600">
                    job_id: {uploadResult.job.job_id} · doc: {uploadResult.job.document_id || '-'}
                  </div>
                  <div className="text-xs font-medium uppercase tracking-wide text-slate-500">
                    Markdown đã chuẩn hóa
                  </div>
                  <pre className="rounded-md border border-slate-200 bg-slate-50 p-3 text-xs font-mono text-slate-800 overflow-auto max-h-72 whitespace-pre-wrap">
                    {uploadResult.markdown}
                  </pre>
                </div>
              </div>
            )}
          </section>

          <aside className="xl:col-span-5 space-y-4">
            <div className="rounded-lg border border-slate-200 bg-white p-4 space-y-3">
              <h2 className="text-xs font-semibold uppercase tracking-wide text-slate-600">
                Tra cứu tiến trình nạp tài liệu
              </h2>
              <div className="flex gap-2">
                <input
                  type="text"
                  value={jobLookupId}
                  onChange={(e) => setJobLookupId(e.target.value)}
                  placeholder="Nhập job_id..."
                  className="flex-1 rounded-md border border-slate-200 bg-slate-50 px-3 py-1.5 text-sm font-mono focus:border-slate-900 focus:bg-white focus:outline-none"
                />
                <button
                  type="button"
                  onClick={() => jobLookupId.trim() && jobMutation.mutate(jobLookupId.trim())}
                  disabled={jobMutation.isPending || !jobLookupId.trim()}
                  className="inline-flex items-center gap-1.5 rounded-md border border-slate-200 bg-white px-3 py-1.5 text-xs font-medium text-slate-800 hover:bg-slate-50 disabled:opacity-50"
                >
                  <Search className="h-3.5 w-3.5" />
                  Tra cứu
                </button>
              </div>
              {jobMutation.isError && (
                <div className="text-xs text-rose-700">
                  {jobMutation.error instanceof ApiError
                    ? jobMutation.error.body.error
                    : 'Không tìm thấy job'}
                </div>
              )}
              {lookedUpJob && (
                <div className="rounded-md border border-slate-200 bg-slate-50 p-3 text-xs space-y-1 font-mono">
                  <div className="flex items-center justify-between">
                    <span className="font-semibold text-slate-900">{lookedUpJob.job_id}</span>
                    <StatusBadge tone={toneForOutcome(lookedUpJob.status)} mono>
                      {lookedUpJob.status}
                    </StatusBadge>
                  </div>
                  <div className="text-slate-600">source: {lookedUpJob.source}</div>
                  {lookedUpJob.error && <div className="text-rose-700">{lookedUpJob.error}</div>}
                </div>
              )}
            </div>

            <div className="rounded-lg border border-slate-200 bg-white">
              <div className="px-4 py-3 border-b border-slate-200 text-xs font-semibold uppercase tracking-wide text-slate-600">
                Jobs trong phiên ({recentJobs.length})
              </div>
              {recentJobs.length === 0 ? (
                <div className="p-4 text-xs text-slate-400">Chưa có job nào trong phiên này.</div>
              ) : (
                <ul className="divide-y divide-slate-100">
                  {recentJobs.map((j) => (
                    <li key={j.job_id} className="px-4 py-3 flex items-center justify-between gap-2">
                      <div className="min-w-0">
                        <div className="text-xs font-mono font-medium text-slate-900 truncate">
                          {j.job_id}
                        </div>
                        <div className="text-xs text-slate-500 truncate">{j.source}</div>
                      </div>
                      <StatusBadge tone={toneForOutcome(j.status)} mono>
                        {j.status}
                      </StatusBadge>
                    </li>
                  ))}
                </ul>
              )}
            </div>
          </aside>
        </div>
      </div>
      <DocumentInspectDrawer docId={inspectDocId} onClose={() => setInspectDoc(null)} />
    </div>
  )
}
