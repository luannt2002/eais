import { useMutation } from '@tanstack/react-query'
import { CheckCircle2, FileSearch, FlaskConical, Loader2, SearchCode } from 'lucide-react'
import { useState } from 'react'
import {
  ApiError,
  postInspectEvidence,
  postInspectIngest,
  postInspectVerify,
} from '../api/client'
import { useSessionStore } from '../store/session'

type LabTab = 'ingest' | 'evidence' | 'verify'

export function InspectorLabPanel() {
  const { baseUrl, token, tenantHint } = useSessionStore()
  const cfg = { baseUrl, token, tenantHint }

  const [tab, setTab] = useState<LabTab>('ingest')
  const [file, setFile] = useState<File | null>(null)
  const [acl, setAcl] = useState('')
  const [query, setQuery] = useState('')
  const [topK, setTopK] = useState(5)
  const [expectOod, setExpectOod] = useState(false)
  const [output, setOutput] = useState<Record<string, unknown> | null>(null)
  const [errMsg, setErrMsg] = useState<string | null>(null)

  const ingestMut = useMutation({
    mutationFn: () => postInspectIngest(cfg, file!, acl),
    onSuccess: (d) => {
      setErrMsg(null)
      setOutput(d)
    },
    onError: (e) => {
      setOutput(null)
      setErrMsg(e instanceof ApiError ? e.message : e instanceof Error ? e.message : 'Lỗi kiểm tra tệp.')
    },
  })

  const evMut = useMutation({
    mutationFn: () => postInspectEvidence(cfg, { text: query.trim(), k: topK }),
    onSuccess: (d) => {
      setErrMsg(null)
      setOutput(d)
    },
    onError: (e) => {
      setOutput(null)
      setErrMsg(e instanceof ApiError ? e.message : e instanceof Error ? e.message : 'Lỗi kiểm tra truy hồi.')
    },
  })

  const verifyMut = useMutation({
    mutationFn: () => postInspectVerify(cfg, file!, { acl, query, expectOod }),
    onSuccess: (d) => {
      setErrMsg(null)
      setOutput(d)
    },
    onError: (e) => {
      setOutput(null)
      setErrMsg(e instanceof ApiError ? e.message : e instanceof Error ? e.message : 'Lỗi xác minh luồng.')
    },
  })

  const busy = ingestMut.isPending || evMut.isPending || verifyMut.isPending

  return (
    <div className="rounded-lg border border-slate-200 bg-white p-5 space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h2 className="text-sm font-semibold text-slate-900 flex items-center gap-2">
            <FlaskConical className="h-4 w-4 text-blue-600" />
            Phòng Lab Kỹ thuật (Dry-Run Inspector — Không ghi vào DB)
          </h2>
          <p className="text-xs text-slate-500 mt-0.5">
            Công cụ cho kỹ sư &amp; QA soi trước quá trình Parse → Chunk → Audit, chi tiết xếp hạng truy hồi và xác minh toàn luồng S0–S9 trước khi nạp thật.
          </p>
        </div>
        <div className="inline-flex rounded-md border border-slate-200 bg-slate-50 p-0.5 text-xs">
          <button
            type="button"
            onClick={() => {
              setTab('ingest')
              setOutput(null)
              setErrMsg(null)
            }}
            className={`inline-flex items-center gap-1.5 rounded px-2.5 py-1 font-medium cursor-pointer ${
              tab === 'ingest' ? 'bg-white text-slate-900 shadow-2xs' : 'text-slate-600'
            }`}
          >
            <FileSearch className="h-3.5 w-3.5" />
            Inspect Ingest
          </button>
          <button
            type="button"
            onClick={() => {
              setTab('evidence')
              setOutput(null)
              setErrMsg(null)
            }}
            className={`inline-flex items-center gap-1.5 rounded px-2.5 py-1 font-medium cursor-pointer ${
              tab === 'evidence' ? 'bg-white text-slate-900 shadow-2xs' : 'text-slate-600'
            }`}
          >
            <SearchCode className="h-3.5 w-3.5" />
            Inspect Evidence
          </button>
          <button
            type="button"
            onClick={() => {
              setTab('verify')
              setOutput(null)
              setErrMsg(null)
            }}
            className={`inline-flex items-center gap-1.5 rounded px-2.5 py-1 font-medium cursor-pointer ${
              tab === 'verify' ? 'bg-white text-slate-900 shadow-2xs' : 'text-slate-600'
            }`}
          >
            <CheckCircle2 className="h-3.5 w-3.5" />
            Inspect Verify
          </button>
        </div>
      </div>

      {(tab === 'ingest' || tab === 'verify') && (
        <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
          <div>
            <label className="block text-[11px] font-medium text-slate-600 mb-1">
              Chọn tệp tài liệu (13 định dạng: PDF, DOCX, XLSX, CSV, MD...)
            </label>
            <input
              type="file"
              onChange={(e) => setFile(e.target.files?.[0] ?? null)}
              className="w-full rounded-md border border-slate-200 bg-slate-50 px-2.5 py-1.5 text-xs"
            />
          </div>
          <div>
            <label className="block text-[11px] font-medium text-slate-600 mb-1">
              ACL tùy chọn (phân tách dấu phẩy, để trống dùng vai của bạn)
            </label>
            <input
              value={acl}
              onChange={(e) => setAcl(e.target.value)}
              placeholder="vd: giam_doc, truong_phong"
              className="w-full rounded-md border border-slate-200 px-2.5 py-1.5 text-xs font-mono"
            />
          </div>
        </div>
      )}

      {(tab === 'evidence' || tab === 'verify') && (
        <div className="grid grid-cols-1 md:grid-cols-4 gap-3 items-end">
          <div className="md:col-span-3">
            <label className="block text-[11px] font-medium text-slate-600 mb-1">
              Câu hỏi thử nghiệm truy hồi
            </label>
            <input
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="Nhập câu hỏi để soi điểm BM25 / Vector / Rerank..."
              className="w-full rounded-md border border-slate-200 px-3 py-1.5 text-xs"
            />
          </div>
          {tab === 'evidence' ? (
            <div>
              <label className="block text-[11px] font-medium text-slate-600 mb-1">Top K</label>
              <input
                type="number"
                min={1}
                max={20}
                value={topK}
                onChange={(e) => setTopK(Math.max(1, parseInt(e.target.value || '5', 10) || 5))}
                className="w-full rounded-md border border-slate-200 px-2.5 py-1.5 text-xs font-mono"
              />
            </div>
          ) : (
            <label className="flex items-center gap-2 text-xs text-slate-700 pb-1.5 cursor-pointer">
              <input
                type="checkbox"
                checked={expectOod}
                onChange={(e) => setExpectOod(e.target.checked)}
                className="h-3.5 w-3.5 rounded border-slate-300"
              />
              Kỳ vọng ngoài phạm vi (OOD)
            </label>
          )}
        </div>
      )}

      <div className="flex justify-end">
        <button
          type="button"
          disabled={
            busy ||
            (tab === 'ingest' && !file) ||
            (tab === 'evidence' && !query.trim()) ||
            (tab === 'verify' && !file)
          }
          onClick={() => {
            if (tab === 'ingest') ingestMut.mutate()
            else if (tab === 'evidence') evMut.mutate()
            else verifyMut.mutate()
          }}
          className="inline-flex items-center gap-1.5 rounded-md bg-slate-900 px-4 py-2 text-xs font-medium text-white hover:bg-slate-800 disabled:opacity-50 cursor-pointer"
        >
          {busy && <Loader2 className="h-3.5 w-3.5 animate-spin" />}
          Chạy kiểm tra {tab === 'ingest' ? 'Ingest' : tab === 'evidence' ? 'Evidence' : 'Verify'}
        </button>
      </div>

      {errMsg && (
        <div className="rounded-md border border-rose-200 bg-rose-50 p-3 text-xs text-rose-700">
          {errMsg}
        </div>
      )}

      {output && (
        <pre className="rounded-md border border-slate-200 bg-slate-950 text-slate-100 p-4 text-[11px] font-mono overflow-x-auto max-h-[460px] leading-relaxed">
          {JSON.stringify(output, null, 2)}
        </pre>
      )}
    </div>
  )
}
