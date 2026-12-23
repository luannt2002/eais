import { authHeaders, buildUrl, type ClientConfig, parseResponse } from './http'
import type {
  AgentHarnessConfig,
  AgentRow,
  AgentType,
  CreatedScopedAgentKey,
  DataSourceRow,
  DataSourceType,
  DBConnectionInput,
  DBTestResult,
  ScopedAgentKeyMeta,
} from './types'

export async function getWorkspaceAgents(
  cfg: ClientConfig,
  workspaceId: string,
): Promise<{ workspace_id: string; caller_crud_rights?: string[]; agents: AgentRow[] }> {
  const res = await fetch(buildUrl(cfg.baseUrl, `/v1/workspaces/${encodeURIComponent(workspaceId)}/agents`), {
    headers: authHeaders(cfg),
  })
  return parseResponse<{ workspace_id: string; caller_crud_rights?: string[]; agents: AgentRow[] }>(res)
}

export async function createWorkspaceAgent(
  cfg: ClientConfig,
  workspaceId: string,
  payload: {
    agent_id?: string
    name: string
    agent_type: AgentType
    description?: string
    system_prompt?: string
    harness_config?: Partial<AgentHarnessConfig>
  },
): Promise<AgentRow> {
  const res = await fetch(buildUrl(cfg.baseUrl, `/v1/workspaces/${encodeURIComponent(workspaceId)}/agents`), {
    method: 'POST',
    headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
    body: JSON.stringify(payload),
  })
  return parseResponse<AgentRow>(res)
}

export async function updateWorkspaceAgent(
  cfg: ClientConfig,
  workspaceId: string,
  agentId: string,
  payload: {
    name?: string
    description?: string
    system_prompt?: string
    crud_rights?: string[]
    harness_config?: AgentHarnessConfig
    status?: AgentRow['status']
  },
): Promise<AgentRow> {
  const res = await fetch(
    buildUrl(cfg.baseUrl, `/v1/workspaces/${encodeURIComponent(workspaceId)}/agents/${encodeURIComponent(agentId)}`),
    {
      method: 'PUT',
      headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
      body: JSON.stringify(payload),
    },
  )
  return parseResponse<AgentRow>(res)
}

export async function deleteWorkspaceAgent(
  cfg: ClientConfig,
  workspaceId: string,
  agentId: string,
): Promise<{ deleted: boolean }> {
  const res = await fetch(
    buildUrl(cfg.baseUrl, `/v1/workspaces/${encodeURIComponent(workspaceId)}/agents/${encodeURIComponent(agentId)}`),
    { method: 'DELETE', headers: authHeaders(cfg) },
  )
  return parseResponse<{ deleted: boolean }>(res)
}

export async function getAgentSources(
  cfg: ClientConfig,
  workspaceId: string,
  agentId: string,
): Promise<{ sources: DataSourceRow[] }> {
  const res = await fetch(
    buildUrl(cfg.baseUrl, `/v1/workspaces/${encodeURIComponent(workspaceId)}/agents/${encodeURIComponent(agentId)}/sources`),
    { headers: authHeaders(cfg) },
  )
  return parseResponse<{ sources: DataSourceRow[] }>(res)
}

export async function upsertAgentSource(
  cfg: ClientConfig,
  workspaceId: string,
  agentId: string,
  payload: {
    source_id: string
    name: string
    source_type: DataSourceType
    engine?: string
    config?: Record<string, unknown>
    secret?: string
    db_connection?: DBConnectionInput
    test_before_save?: boolean
    status?: 'active' | 'disabled'
  },
): Promise<DataSourceRow> {
  const res = await fetch(
    buildUrl(cfg.baseUrl, `/v1/workspaces/${encodeURIComponent(workspaceId)}/agents/${encodeURIComponent(agentId)}/sources`),
    {
      method: 'POST',
      headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
      body: JSON.stringify(payload),
    },
  )
  return parseResponse<DataSourceRow>(res)
}

export async function testAgentDBSource(
  cfg: ClientConfig,
  workspaceId: string,
  agentId: string,
  payload: DBConnectionInput,
): Promise<DBTestResult> {
  const res = await fetch(
    buildUrl(
      cfg.baseUrl,
      `/v1/workspaces/${encodeURIComponent(workspaceId)}/agents/${encodeURIComponent(agentId)}/sources/test-db`,
    ),
    {
      method: 'POST',
      headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
      body: JSON.stringify(payload),
    },
  )
  return parseResponse<DBTestResult>(res)
}

export async function deleteAgentSource(
  cfg: ClientConfig,
  workspaceId: string,
  agentId: string,
  sourceId: string,
): Promise<{ deleted: boolean; demoted_to_draft?: boolean }> {
  const res = await fetch(
    buildUrl(
      cfg.baseUrl,
      `/v1/workspaces/${encodeURIComponent(workspaceId)}/agents/${encodeURIComponent(agentId)}/sources/${encodeURIComponent(sourceId)}`,
    ),
    { method: 'DELETE', headers: authHeaders(cfg) },
  )
  return parseResponse<{ deleted: boolean; demoted_to_draft?: boolean }>(res)
}

export async function getScopedAgentKeys(
  cfg: ClientConfig,
  workspaceId: string,
  agentId: string,
): Promise<{ keys: ScopedAgentKeyMeta[] }> {
  const res = await fetch(
    buildUrl(cfg.baseUrl, `/v1/workspaces/${encodeURIComponent(workspaceId)}/agents/${encodeURIComponent(agentId)}/keys`),
    { headers: authHeaders(cfg) },
  )
  return parseResponse<{ keys: ScopedAgentKeyMeta[] }>(res)
}

export async function createScopedAgentKey(
  cfg: ClientConfig,
  workspaceId: string,
  agentId: string,
  payload: { name: string; scopes: string[] },
): Promise<CreatedScopedAgentKey> {
  const res = await fetch(
    buildUrl(cfg.baseUrl, `/v1/workspaces/${encodeURIComponent(workspaceId)}/agents/${encodeURIComponent(agentId)}/keys`),
    {
      method: 'POST',
      headers: authHeaders(cfg, { 'Content-Type': 'application/json' }),
      body: JSON.stringify(payload),
    },
  )
  return parseResponse<CreatedScopedAgentKey>(res)
}

export async function revokeScopedAgentKey(
  cfg: ClientConfig,
  workspaceId: string,
  agentId: string,
  keyId: string,
): Promise<{ revoked: boolean }> {
  const res = await fetch(
    buildUrl(
      cfg.baseUrl,
      `/v1/workspaces/${encodeURIComponent(workspaceId)}/agents/${encodeURIComponent(agentId)}/keys/${encodeURIComponent(keyId)}`,
    ),
    { method: 'DELETE', headers: authHeaders(cfg) },
  )
  return parseResponse<{ revoked: boolean }>(res)
}

export interface DraftAgentPromptResponse {
  system_prompt: string
  doc_count: number
  catalog_preview: string
  model: string
}

export async function draftAgentPrompt(
  cfg: ClientConfig,
  workspaceId: string,
  agentId: string,
): Promise<DraftAgentPromptResponse> {
  const res = await fetch(
    buildUrl(
      cfg.baseUrl,
      `/v1/workspaces/${encodeURIComponent(workspaceId)}/agents/${encodeURIComponent(agentId)}/draft-prompt`,
    ),
    { method: 'POST', headers: authHeaders(cfg) },
  )
  return parseResponse<DraftAgentPromptResponse>(res)
}
