export interface ErrBody {
  error: string
  fault?: string
  trace_id?: string
  ingest_report?: IngestQualityReport
}

export interface HealthResponse {
  status: string
  reason?: string
}

export type MediaKind = 'image' | 'file' | 'audio' | 'video'
export type OutputKind = 'text' | 'image' | 'file' | 'video'

export interface BotCapabilities {
  input: {
    text: boolean
    image: boolean
    file: boolean
    audio: boolean
  }
  output: {
    text: boolean
    image: boolean
    file: boolean
    video: boolean
  }
}

export interface Attachment {
  kind: MediaKind
  name?: string
  mime_type?: string
  url?: string
  data_uri?: string
  text?: string
}

export interface MediaObservation {
  kind: MediaKind
  name?: string
  model?: string
  ocr_text?: string
  visual_summary?: string
  fields?: Record<string, string>
  blocked?: boolean
  block_reason?: string
}

export interface GeneratedArtifact {
  kind: OutputKind
  name?: string
  mime_type?: string
  url?: string
}

export interface AskRequest {
  text: string
  conversation_id: string
  message_id: string
  attachments?: Attachment[]
  requested_output?: OutputKind
}

export interface SourceRef {
  source_id?: string
  source_type: string
  name: string
  document_id?: string
  document_version?: number
  uri?: string
}

export interface Citation {
  evidence_id: string
  source: SourceRef
}

export interface SourceValue {
  source_type: string
  number: string
  unit: string
  evidence_ids?: string[]
}

export interface Conflict {
  key: string
  evidence_ids: string[]
  policy: string
  chosen_id: string
  needs_review: boolean
  reason: string
  others?: SourceValue[]
}

export interface EntityRef {
  id: string
  type: string
  key: string
  name: string
  mention?: string
  confidence?: number
}

export interface Clarification {
  question: string
  missing?: string[]
  candidates?: EntityRef[]
}

export interface Violation {
  validator: string
  code: string
  severity: string
  detail: string
}

export interface Verdict {
  pass: boolean
  violations?: Violation[]
  action: string
}

export interface AskResponse {
  answer: string
  outcome: string
  route: string
  intent: string
  citations?: Citation[]
  conflicts?: Conflict[]
  clarification?: Clarification
  quick_replies?: string[]
  observations?: MediaObservation[]
  artifacts?: GeneratedArtifact[]
  verdict: Verdict
  pack_version: string
  trace_id: string
}

export interface EvidenceItem {
  id: string
  kind: string
  text: string
  source: SourceRef
  authority: number
  observed_at: string
  confidence: number
  formula?: string
  subject?: string
  metric?: string
  period?: string
}

export interface EvidenceRequest {
  text: string
  k: number
}

export interface EvidenceResponse {
  evidence: EvidenceItem[]
  report?: Record<string, unknown>
}

export interface IngestJob {
  job_id: string
  tenant_id: string
  source: string
  status: 'queued' | 'running' | 'completed' | 'failed'
  document_id?: string
  total_chunks?: number
  error?: string
  created_at: string
  completed_at?: string
}

export interface IngestQualityReport {
  status?: 'GREEN' | 'YELLOW' | 'RED' | string
  total_chunks?: number
  block_reasons?: string[]
  warnings?: string[]
  [key: string]: unknown
}

export interface UploadResponse {
  job: IngestJob
  markdown: string
  reloaded: boolean
  ingest_report: IngestQualityReport
}

export interface ReingestResponse {
  load_id?: string
  data_version?: string
  pack_version?: string
  observations?: number
  quarantined?: number
  new_quarantine?: number
  held?: number
  kept_published?: string[]
  elapsed_ms?: number
  [key: string]: unknown
}

export interface TraceResponse {
  record: {
    decision?: Record<string, unknown>
    steps?: Array<Record<string, unknown>>
    spans?: Array<Record<string, unknown>>
    total_ms?: number
    unaccounted_ms?: number
    [key: string]: unknown
  }
}

export interface DelegateRequest {
  agent_id: string
  scopes: string[]
  ttl_seconds?: number
}

export interface DelegateResponse {
  delegation_id?: string
  access_token?: string
  token?: string
  expires_at?: string
  [key: string]: unknown
}

export interface AuthMembership {
  tenant_id: string
  workspace_id?: string
  roles: string[]
  entity_scope?: string
  active: boolean
}

export interface AccessExplanation {
  execution_mode: string
  role_level?: number
  scope_all: boolean
  scope_roles?: string[]
  entity_scope?: string
  granted_by: string
}

export interface WorkspaceRow {
  tenant_id?: string
  workspace_id: string
  name: string
  description?: string
  owner_org_path?: string
  status: 'active' | 'archived'
  created_by?: string
  granted_by?: string
  created_at?: string
  updated_at?: string
}

export interface WorkspaceMemberRow {
  tenant_id?: string
  workspace_id?: string
  sso_sub: string
  roles: string[]
  crud_rights: string[]
  entity_scope: string
  org_unit_path?: string
  status: 'active' | 'suspended'
  updated_by?: string
  updated_at?: string
}

export interface OrgUnitRow {
  tenant_id?: string
  unit_id: string
  name: string
  parent_id?: string
  materialized_path: string
  subordinate_access: 'NONE' | 'READ' | 'EDIT' | 'FULL'
  updated_by?: string
  updated_at?: string
}

export interface ResourceShareRow {
  tenant_id?: string
  share_id: string
  resource_type: 'document' | 'workspace' | 'report'
  resource_id: string
  grantee_sub: string
  access_level: 'READ' | 'EDIT' | 'FULL'
  expires_at?: string
  granted_by?: string
  reason?: string
  created_at?: string
}

export interface RecordAccessDecision {
  allowed: boolean
  level: 'NONE' | 'READ' | 'EDIT' | 'FULL'
  granted_by: string
  reason: string
}

export type AgentType = 'rag_chatbot' | 'db_analyst'

export interface AgentHarnessConfig {
  model_tier: 'auto' | 'fast' | 'strong'
  max_rows: number
  timeout_ms: number
  require_approval_for: string[]
  engine?: '' | 'postgres' | 'mysql' | 'mongodb'
  schema_mode?: 'physical' | 'generic_metadata'
  workspace_facts?: string[]
  tool_guidance?: string[]
  enabled_skills?: string[]
  max_prompt_chars?: number
  pii_mask_mode?: '' | 'partial' | 'full' | 'off'
  out_of_scope_message?: string
  no_knowledge_message?: string
  catalog_override?: string
  verification_mode?: '' | 'strict_audit' | 'commercial_grounded'
  no_cjk_leak?: boolean
}

export interface AgentRow {
  tenant_id?: string
  workspace_id: string
  agent_id: string
  name: string
  description?: string
  agent_type: AgentType
  system_prompt?: string
  harness_config: AgentHarnessConfig
  crud_rights: string[]
  status: 'draft' | 'active' | 'paused' | 'archived'
  owner_sub: string
  owner_role_level: number
  granted_by?: string
  created_at?: string
  updated_at?: string
}

export interface AuthMeResponse {
  principal_id: string
  kind: string
  execution_mode: string
  active_tenant: string
  active_workspace?: string
  roles: string[]
  capabilities: string[]
  scope_all: boolean
  access_explain?: AccessExplanation
  attributes?: Record<string, string>
  delegated: boolean
  memberships: AuthMembership[]
}

export type ApprovalStatus = 'pending' | 'approved' | 'rejected'

export interface ApprovalRecord {
  id: string
  tenant_id: string
  action: string
  summary: string
  payload?: Record<string, unknown>
  requested_by: string
  status: ApprovalStatus
  decided_by?: string
  reason?: string
  created_at: string
  decided_at?: string
}

export interface ApprovalsListResponse {
  tenant_id: string
  count: number
  items: ApprovalRecord[]
}

export interface SubmitApprovalRequest {
  action: string
  summary: string
  payload?: Record<string, unknown>
}

export interface DecideApprovalRequest {
  decision: 'approve' | 'reject'
  reason?: string
}

export interface AuditChainRow {
  id: string
  tenant_id: string
  action: string
  payload?: Record<string, unknown>
  created_at: string
  prev_hash: string
  row_hash: string
}

export interface AuditChainResponse {
  tenant_id: string
  count: number
  valid: boolean
  head_hash: string
  mismatches?: Array<Record<string, unknown>>
  rows: AuditChainRow[]
}

export interface TenantMetricsSnapshot {
  total_requests: number
  error_count: number
  error_rate: number
  p50_latency_ms: number
  p95_latency_ms: number
  by_outcome: Record<string, number>
}

export type DataSourceType = 'file' | 'url' | 'database'

export interface DBConnectionInput {
  source_id?: string
  dsn?: string
  host?: string
  port?: number
  database?: string
  user?: string
  password?: string
  sslmode?: string
}

export interface DBTestResult {
  ok: boolean
  db_target?: string
  db_user?: string
  tables?: string[]
  error?: string
}

export interface DataSourceRow {
  tenant_id: string
  workspace_id: string
  agent_id: string
  source_id: string
  name: string
  source_type: DataSourceType
  engine?: string
  config: Record<string, unknown>
  has_secret: boolean
  status: 'active' | 'disabled'
  created_by: string
  created_at: string
  updated_at: string
}

export interface ScopedAgentKeyMeta {
  id: string
  tenant_id: string
  workspace_id?: string
  agent_id?: string
  owner_sub: string
  name: string
  key_prefix: string
  scopes: string[]
  created_at: string
  last_used_at?: string
  revoked_at?: string
}

export interface CreatedScopedAgentKey extends ScopedAgentKeyMeta {
  api_key: string
}
