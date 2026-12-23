import type { IngestJob, ReingestResponse, UploadResponse } from './types'
import { authHeaders, buildUrl, type ClientConfig, parseResponse } from './http'

export async function postUploadDocument(
  cfg: ClientConfig,
  file: File,
  opts?: { validFrom?: string; validTo?: string; agentId?: string },
): Promise<UploadResponse> {
  const form = new FormData()
  form.append('file', file)
  if (opts?.validFrom?.trim()) {
    form.append('valid_from', opts.validFrom.trim())
  }
  if (opts?.validTo?.trim()) {
    form.append('valid_to', opts.validTo.trim())
  }
  const extra: Record<string, string> = {}
  if (opts?.agentId?.trim()) {
    extra['X-Agent-Hint'] = opts.agentId.trim()
  }
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/ingest/upload'), {
    method: 'POST',
    headers: authHeaders(cfg, extra),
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
  scope?: string[]
  workspace_id?: string
  agent_id?: string
  source_kind?: 'url' | 'file'
  source_url?: string
  source_filename?: string
  chunk_count?: number
  structure_status?: 'structured_ok' | 'flat_large_table' | 'unstructured_long'
  structure_advice?: string
  near_duplicate_of?: string
  near_duplicate_id?: string
}

export interface DocumentsListResponse {
  documents: DocumentSummary[]
  corpus_mode?: 'empty' | 'direct_cached' | 'over_limit'
  corpus_bytes?: number
  corpus_est_tokens?: number
  corpus_warn_bytes?: number
  corpus_limit_bytes?: number
}

export async function getDocuments(
  cfg: ClientConfig,
  opts?: { workspaceId?: string; agentId?: string },
): Promise<DocumentsListResponse> {
  const params = new URLSearchParams()
  if (opts?.workspaceId?.trim()) params.set('workspace_id', opts.workspaceId.trim())
  if (opts?.agentId?.trim()) params.set('agent_id', opts.agentId.trim())
  const qs = params.toString()
  const res = await fetch(buildUrl(cfg.baseUrl, qs ? `/v1/documents?${qs}` : '/v1/documents'), {
    method: 'GET',
    headers: authHeaders(cfg),
  })
  return parseResponse<DocumentsListResponse>(res)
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
  body?: string
  body_bytes?: number
  body_runes: number
  elapsed_ms: number
  inspect?: {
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
  req: { name: string; title?: string; url: string; agent_id?: string },
): Promise<{ document_id: string; status: string; total_chunks: number }> {
  const extra: Record<string, string> = { 'Content-Type': 'application/json' }
  if (req.agent_id?.trim()) {
    extra['X-Agent-Hint'] = req.agent_id.trim()
  }
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/ingest/sync-url'), {
    method: 'POST',
    headers: authHeaders(cfg, extra),
    body: JSON.stringify(req),
  })
  return parseResponse<{ document_id: string; status: string; total_chunks: number }>(res)
}

export interface RuntimeModelsInfo {
  answer_model: string
  answer_fallback_model: string
  answer_reasoning_effort: string
  answer_max_tokens: number
  vision_provider: string
  vision_model: string
  audio_provider?: string
  audio_model?: string
  knowledge_mode?: string
  corpus_limit_bytes?: number
  working_brief_enabled: boolean
}

export async function getRuntimeModels(cfg: ClientConfig): Promise<RuntimeModelsInfo> {
  const res = await fetch(buildUrl(cfg.baseUrl, '/v1/runtime/models'), {
    method: 'GET',
    headers: authHeaders(cfg),
  })
  return parseResponse<RuntimeModelsInfo>(res)
}
