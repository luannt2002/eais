import type { IngestJob, ReingestResponse, UploadResponse } from './types'
import { authHeaders, buildUrl, type ClientConfig, parseResponse } from './http'

export async function postUploadDocument(
  cfg: ClientConfig,
  file: File,
  opts?: { validFrom?: string; validTo?: string },
): Promise<UploadResponse> {
  const form = new FormData()
  form.append('file', file)
  if (opts?.validFrom?.trim()) {
    form.append('valid_from', opts.validFrom.trim())
  }
  if (opts?.validTo?.trim()) {
    form.append('valid_to', opts.validTo.trim())
  }
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/ingest/upload'), {
    method: 'POST',
    headers: authHeaders(cfg),
    body: form,
  })
  return parseResponse<UploadResponse>(res)
}

export async function postReingest(cfg: ClientConfig): Promise<ReingestResponse> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/ingest'), {
    method: 'POST',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: '{}',
  })
  return parseResponse<ReingestResponse>(res)
}

export interface DocumentSummary {
  id: string
  title: string
  version: number
  status: string
  effective_from?: string
  acl?: string[]
}

export async function getDocuments(cfg: ClientConfig): Promise<{ documents: DocumentSummary[] }> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/documents'), {
    method: 'GET',
    headers: authHeaders(cfg),
  })
  return parseResponse<{ documents: DocumentSummary[] }>(res)
}

export async function deleteDocument(
  cfg: ClientConfig,
  docId: string,
): Promise<{ deleted: boolean; document_id: string }> {
  const res = await fetch(buildUrl(cfg.baseUrl, `/v1/documents/${encodeURIComponent(docId)}`), {
    method: 'DELETE',
    headers: authHeaders(cfg),
  })
  return parseResponse<{ deleted: boolean; document_id: string }>(res)
}

export interface DocumentInspectResponse {
  tenant_id: string
  document_id: string
  title: string
  version: number
  status: string
  acl?: string[]
  body_runes: number
  elapsed_ms: number
  inspect: {
    document_id: string
    title: string
    summary: string
    dry_run: {
      Status: string
      TotalChunks: number
      TinyChunks: number
      LowQualityChunks: number
      FloodCellsCleaned: number
      MinRunes: number
      MaxRunes: number
      Coverage: number
      Warnings?: string[] | null
      BlockReasons?: string[] | null
    }
    scorecard: {
      parse_status: string
      chunk_status: string
      coverage: number
      total_chunks: number
      table_chunks: number
      tiny_chunks: number
      low_quality_chunks: number
      flood_cells_cleaned: number
      min_runes: number
      p50_runes: number
      max_runes: number
      length_histogram?: Array<{ label: string; count: number }>
    }
    audit: {
      document_id: string
      verdict: string
      scores: {
        parse: number
        chunking: number
        embed_prep: number
        self_retrieval: number
        overall: number
      }
      self_recall_at_3: number
      probe_count: number
      defects: Array<{
        code: string
        severity: string
        chunk_id?: string
        detail: string
      }>
      certificate_hash: string
    }
    chunks: Array<{
      index: number
      id: string
      section?: string
      is_table?: boolean
      runes?: number
      canonical_text?: string
      embed_text?: string
      preview?: string
    }>
    chunks_capped?: boolean
  }
  vector_db: {
    hybrid_retrieval: boolean
    active_space: string
    spaces?: Array<{
      space: string
      vector_rows: number
      min_dim: number
      max_dim: number
    }> | null
  }
  rerank_config?: {
    model: string
    min_score: number
    chunk_floor: number
    min_ratio: number
  } | null
  answer_model: boolean
  dlp_profile: string
}

export async function getDocumentInspect(
  cfg: ClientConfig,
  docId: string,
): Promise<DocumentInspectResponse> {
  const res = await fetch(
    buildUrl(cfg.baseUrl, `/v1/documents/${encodeURIComponent(docId)}/inspect`),
    { headers: authHeaders(cfg) },
  )
  return parseResponse<DocumentInspectResponse>(res)
}

export async function getJob(cfg: ClientConfig, jobId: string): Promise<IngestJob> {
  const res = await fetch(buildUrl(cfg.baseUrl, `/v1/jobs/${encodeURIComponent(jobId)}`), {
    headers: authHeaders(cfg),
  })
  return parseResponse<IngestJob>(res)
}

export async function postSyncDocumentUrl(
  cfg: ClientConfig,
  req: { name: string; url: string },
): Promise<{ document_id: string; status: string; total_chunks: number }> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/ingest/sync-url'), {
    method: 'POST',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify(req),
  })
  return parseResponse<{ document_id: string; status: string; total_chunks: number }>(res)
}
