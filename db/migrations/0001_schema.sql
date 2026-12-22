-- EAIS Consolidated Database Schema (PostgreSQL 17 / pgvector / FORCE RLS)
CREATE EXTENSION IF NOT EXISTS vector;
DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'eais_app') THEN
    CREATE ROLE eais_app NOLOGIN;
  END IF;
END $$;

CREATE TABLE IF NOT EXISTS eais_audit_log (
    tenant_id text NOT NULL,
    id bigint GENERATED ALWAYS AS IDENTITY,
    at timestamp with time zone DEFAULT now() NOT NULL,
    outcome text NOT NULL,
    reason_code text DEFAULT ''::text NOT NULL,
    reason_detail text DEFAULT ''::text NOT NULL,
    caller_id text NOT NULL,
    caller_roles text[] DEFAULT '{}'::text[] NOT NULL,
    entity_scope text DEFAULT ''::text NOT NULL,
    command_id text NOT NULL,
    action text NOT NULL,
    subject_key text NOT NULL,
    metric text NOT NULL,
    day date NOT NULL,
    ticket_id text DEFAULT ''::text NOT NULL,
    fingerprint text NOT NULL,
    pack_version text NOT NULL,
    code_version text NOT NULL,
    trace_id text DEFAULT ''::text NOT NULL,
    CONSTRAINT eais_audit_log_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT eais_audit_log_check CHECK (outcome <> 'EXECUTED'::text OR ticket_id <> ''::text),
    CONSTRAINT eais_audit_log_fingerprint_check CHECK (fingerprint ~ '^[0-9a-f]{64}$'::text),
    CONSTRAINT eais_audit_log_outcome_check CHECK (outcome = ANY (ARRAY['EXECUTED'::text, 'REPLAYED'::text, 'REFUSED'::text, 'VERIFY_FAILED'::text])),
    CONSTRAINT eais_audit_log_tenant_khong_rong CHECK (tenant_id <> ''::text)
);

CREATE TABLE IF NOT EXISTS eais_discrepancy_tickets (
    tenant_id text NOT NULL,
    id text NOT NULL,
    status text NOT NULL,
    entity_id text NOT NULL,
    subject_key text NOT NULL,
    metric text NOT NULL,
    day date NOT NULL,
    left_metric text NOT NULL,
    left_value numeric NOT NULL,
    left_unit text NOT NULL,
    right_metric text NOT NULL,
    right_value numeric NOT NULL,
    right_unit text NOT NULL,
    diff numeric NOT NULL,
    approx boolean NOT NULL,
    formula text NOT NULL,
    evidence jsonb NOT NULL,
    created_by text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    pack_version text NOT NULL,
    code_version text NOT NULL,
    command_id text NOT NULL,
    CONSTRAINT eais_discrepancy_tickets_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT eais_discrepancy_tickets_check CHECK (id <> ''::text AND subject_key <> ''::text AND metric <> ''::text AND created_by <> ''::text AND command_id <> ''::text),
    CONSTRAINT eais_discrepancy_tickets_evidence_check CHECK (jsonb_typeof(evidence) = 'array'::text),
    CONSTRAINT eais_discrepancy_tickets_status_check CHECK (status = ANY (ARRAY['OPEN'::text, 'RESOLVED'::text])),
    CONSTRAINT eais_discrepancy_tickets_tenant_khong_rong CHECK (tenant_id <> ''::text)
);

CREATE TABLE IF NOT EXISTS eais_commands (
    tenant_id text NOT NULL,
    caller_id text NOT NULL,
    command_id text NOT NULL,
    fingerprint text NOT NULL,
    ticket_id text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT eais_commands_pkey PRIMARY KEY (tenant_id, caller_id, command_id),
    CONSTRAINT eais_commands_check CHECK (caller_id <> ''::text AND command_id <> ''::text),
    CONSTRAINT eais_commands_fingerprint_check CHECK (fingerprint ~ '^[0-9a-f]{64}$'::text),
    CONSTRAINT eais_commands_tenant_khong_rong CHECK (tenant_id <> ''::text),
    CONSTRAINT eais_commands_tenant_id_ticket_id_fkey FOREIGN KEY (tenant_id, ticket_id) REFERENCES eais_discrepancy_tickets(tenant_id, id)
);

CREATE TABLE IF NOT EXISTS eais_decision_records (
    tenant_id text NOT NULL,
    trace_id text NOT NULL,
    recorded_at timestamp with time zone DEFAULT now() NOT NULL,
    asked_at timestamp with time zone NOT NULL,
    principal_id text NOT NULL,
    principal_kind text DEFAULT ''::text NOT NULL,
    question text NOT NULL,
    intent text DEFAULT ''::text NOT NULL,
    route text DEFAULT ''::text NOT NULL,
    outcome text DEFAULT ''::text NOT NULL,
    verdict text DEFAULT ''::text NOT NULL,
    answer text DEFAULT ''::text NOT NULL,
    fault text DEFAULT ''::text NOT NULL,
    error_message text DEFAULT ''::text NOT NULL,
    pack_version text DEFAULT ''::text NOT NULL,
    code_version text DEFAULT ''::text NOT NULL,
    data_version text DEFAULT ''::text NOT NULL,
    total_ms bigint DEFAULT 0 NOT NULL,
    unaccounted_ms bigint DEFAULT 0 NOT NULL,
    decision jsonb NOT NULL,
    steps jsonb DEFAULT '[]'::jsonb NOT NULL,
    spans jsonb DEFAULT '[]'::jsonb NOT NULL,
    content_sha256 text NOT NULL,
    CONSTRAINT eais_decision_records_pkey PRIMARY KEY (tenant_id, trace_id),
    CONSTRAINT eais_decision_records_check CHECK (jsonb_typeof(decision) = 'object'::text AND jsonb_typeof(steps) = 'array'::text AND jsonb_typeof(spans) = 'array'::text),
    CONSTRAINT eais_decision_records_content_sha256_check CHECK (content_sha256 ~ '^[0-9a-f]{64}$'::text),
    CONSTRAINT eais_decision_records_tenant_khong_rong CHECK (tenant_id <> ''::text),
    CONSTRAINT eais_decision_records_trace_id_check CHECK (trace_id <> ''::text)
);

CREATE TABLE IF NOT EXISTS eais_report_records (
    tenant_id text NOT NULL,
    unit_key text NOT NULL,
    channel text DEFAULT ''::text NOT NULL,
    source_type text DEFAULT ''::text NOT NULL,
    sender_id text DEFAULT ''::text NOT NULL,
    sent_at timestamp with time zone,
    occurred_on date,
    entity text DEFAULT ''::text NOT NULL,
    metric text DEFAULT ''::text NOT NULL,
    value_number text DEFAULT ''::text NOT NULL,
    value_unit text DEFAULT ''::text NOT NULL,
    approx boolean DEFAULT false NOT NULL,
    kind text NOT NULL,
    corrects text DEFAULT ''::text NOT NULL,
    raw bytea NOT NULL,
    attachments jsonb DEFAULT '[]'::jsonb NOT NULL,
    note text DEFAULT ''::text NOT NULL,
    disposition text NOT NULL,
    reason text DEFAULT ''::text NOT NULL,
    detail text DEFAULT ''::text NOT NULL,
    recipient text DEFAULT ''::text NOT NULL,
    duplicate_of text DEFAULT ''::text NOT NULL,
    superseded_by text DEFAULT ''::text NOT NULL,
    version integer NOT NULL,
    decided_by text DEFAULT ''::text NOT NULL,
    decided_at timestamp with time zone,
    decision text DEFAULT ''::text NOT NULL,
    reviewed_pairs text[] DEFAULT '{}'::text[] NOT NULL,
    pack_version text DEFAULT ''::text NOT NULL,
    trace_id text DEFAULT ''::text NOT NULL,
    fingerprint text NOT NULL,
    content_sha256 text NOT NULL,
    CONSTRAINT eais_report_records_pkey PRIMARY KEY (tenant_id, unit_key),
    CONSTRAINT eais_report_records_attachments_check CHECK (jsonb_typeof(attachments) = 'array'::text),
    CONSTRAINT eais_report_records_check CHECK (disposition <> 'HELD'::text OR (reason = ANY (ARRAY['ambiguous_entity'::text, 'number_reading_uncertain'::text, 'sender_not_authorized'::text, 'date_conflict'::text, 'correction_unconfirmed'::text, 'possible_duplicate'::text, 'ambiguous_kind'::text, 'id_conflict'::text]))),
    CONSTRAINT eais_report_records_check1 CHECK (disposition <> 'QUARANTINED'::text OR (reason = ANY (ARRAY['missing_value'::text, 'unknown_entity'::text, 'out_of_range'::text, 'unit_dimension'::text, 'unparseable'::text, 'multiple_items'::text, 'unsupported_media'::text, 'unrecognized_line'::text, 'unreadable_file'::text, 'unknown_sender'::text]))),
    CONSTRAINT eais_report_records_check2 CHECK ((disposition <> ALL (ARRAY['HELD'::text, 'QUARANTINED'::text])) OR detail <> ''::text AND recipient <> ''::text),
    CONSTRAINT eais_report_records_check3 CHECK (disposition <> 'ACCEPTED'::text OR reason = ''::text AND entity <> ''::text AND occurred_on IS NOT NULL AND value_number <> ''::text AND value_unit <> ''::text),
    CONSTRAINT eais_report_records_check4 CHECK (disposition <> 'REJECTED'::text OR decision <> 'MARK_DUPLICATE'::text OR duplicate_of <> ''::text),
    CONSTRAINT eais_report_records_decision_check CHECK (decision = ANY (ARRAY[''::text, 'KEEP_BOTH'::text, 'MARK_DUPLICATE'::text, 'REJECT'::text, 'CHOOSE'::text, 'CORRECT'::text, 'AUTHORIZE'::text, 'APPLY'::text])),
    CONSTRAINT eais_report_records_disposition_check CHECK (disposition = ANY (ARRAY['ACCEPTED'::text, 'HELD'::text, 'QUARANTINED'::text, 'SUPERSEDED'::text, 'RETRACTED'::text, 'REJECTED'::text])),
    CONSTRAINT eais_report_records_kind_check CHECK (kind = ANY (ARRAY['OCCURRED'::text, 'PLAN'::text, 'CORRECTION'::text])),
    CONSTRAINT eais_report_records_reason_check CHECK (reason = ''::text OR (reason = ANY (ARRAY['missing_value'::text, 'unknown_entity'::text, 'ambiguous_entity'::text, 'out_of_range'::text, 'unit_dimension'::text, 'unparseable'::text, 'multiple_items'::text, 'number_reading_uncertain'::text, 'unsupported_media'::text, 'unrecognized_line'::text, 'unreadable_file'::text, 'unknown_sender'::text, 'sender_not_authorized'::text, 'date_conflict'::text, 'correction_unconfirmed'::text, 'possible_duplicate'::text, 'ambiguous_kind'::text, 'id_conflict'::text]))),
    CONSTRAINT eais_report_records_tenant_khong_rong CHECK (tenant_id <> ''::text),
    CONSTRAINT eais_report_records_unit_key_check CHECK (unit_key <> ''::text),
    CONSTRAINT eais_report_records_version_check CHECK (version >= 1)
);

CREATE TABLE IF NOT EXISTS eais_delivery_ledger (
    tenant_id text NOT NULL,
    batch_id text NOT NULL,
    ordinal integer NOT NULL,
    unit_key text NOT NULL,
    outcome text NOT NULL,
    reason text DEFAULT ''::text NOT NULL,
    detail text DEFAULT ''::text NOT NULL,
    record_ref text NOT NULL,
    pack_version text DEFAULT ''::text NOT NULL,
    trace_id text DEFAULT ''::text NOT NULL,
    recorded_at timestamp with time zone NOT NULL,
    CONSTRAINT eais_delivery_ledger_pkey PRIMARY KEY (tenant_id, batch_id, ordinal),
    CONSTRAINT eais_delivery_ledger_check CHECK (ordinal >= 1 AND batch_id <> ''::text AND unit_key <> ''::text AND record_ref <> ''::text),
    CONSTRAINT eais_delivery_ledger_check1 CHECK (outcome <> 'ACCEPTED'::text OR reason = ''::text),
    CONSTRAINT eais_delivery_ledger_check2 CHECK (outcome = 'ACCEPTED'::text OR reason <> ''::text AND detail <> ''::text),
    CONSTRAINT eais_delivery_ledger_check3 CHECK (outcome <> 'DUPLICATE'::text OR (reason = ANY (ARRAY['duplicate_key'::text, 'duplicate_fingerprint'::text]))),
    CONSTRAINT eais_delivery_ledger_check4 CHECK (outcome = 'DUPLICATE'::text OR (reason <> ALL (ARRAY['duplicate_key'::text, 'duplicate_fingerprint'::text]))),
    CONSTRAINT eais_delivery_ledger_outcome_check CHECK (outcome = ANY (ARRAY['ACCEPTED'::text, 'HELD'::text, 'QUARANTINED'::text, 'DUPLICATE'::text])),
    CONSTRAINT eais_delivery_ledger_reason_check CHECK (reason = ''::text OR (reason = ANY (ARRAY['missing_value'::text, 'unknown_entity'::text, 'ambiguous_entity'::text, 'out_of_range'::text, 'unit_dimension'::text, 'unparseable'::text, 'multiple_items'::text, 'number_reading_uncertain'::text, 'unsupported_media'::text, 'unrecognized_line'::text, 'unreadable_file'::text, 'unknown_sender'::text, 'sender_not_authorized'::text, 'date_conflict'::text, 'correction_unconfirmed'::text, 'possible_duplicate'::text, 'ambiguous_kind'::text, 'id_conflict'::text, 'duplicate_key'::text, 'duplicate_fingerprint'::text]))),
    CONSTRAINT eais_delivery_ledger_tenant_khong_rong CHECK (tenant_id <> ''::text),
    CONSTRAINT eais_delivery_ledger_tenant_id_record_ref_fkey FOREIGN KEY (tenant_id, record_ref) REFERENCES eais_report_records(tenant_id, unit_key)
);

CREATE TABLE IF NOT EXISTS eais_document_vectors (
    tenant_id text NOT NULL,
    space text NOT NULL,
    text_hash text NOT NULL,
    vec real[] NOT NULL,
    CONSTRAINT eais_document_vectors_pkey PRIMARY KEY (tenant_id, space, text_hash),
    CONSTRAINT eais_document_vectors_space_check CHECK (space <> ''::text),
    CONSTRAINT eais_document_vectors_tenant_khong_rong CHECK (tenant_id <> ''::text),
    CONSTRAINT eais_document_vectors_text_hash_check CHECK (text_hash ~ '^[0-9a-f]{64}$'::text),
    CONSTRAINT eais_document_vectors_vec_check CHECK (cardinality(vec) > 0)
);

CREATE TABLE IF NOT EXISTS eais_document_vectors_pgv (
    tenant_id text NOT NULL,
    space text NOT NULL,
    text_hash text NOT NULL,
    vec vector NOT NULL,
    CONSTRAINT eais_document_vectors_pgv_pkey PRIMARY KEY (tenant_id, space, text_hash),
    CONSTRAINT eais_document_vectors_pgv_space_check CHECK (space <> ''::text),
    CONSTRAINT eais_document_vectors_pgv_tenant_non_empty CHECK (tenant_id <> ''::text),
    CONSTRAINT eais_document_vectors_pgv_text_hash_check CHECK (text_hash ~ '^[0-9a-f]{64}$'::text)
);

CREATE INDEX IF NOT EXISTS idx_eais_document_vectors_pgv_tenant_space
    ON public.eais_document_vectors_pgv USING btree (tenant_id, space);

CREATE TABLE IF NOT EXISTS eais_documents (
    tenant_id text NOT NULL,
    id text NOT NULL,
    title text NOT NULL,
    body text NOT NULL,
    acl text[] DEFAULT '{}'::text[] NOT NULL,
    version integer DEFAULT 0 NOT NULL,
    status text DEFAULT ''::text NOT NULL,
    effective_from text DEFAULT ''::text NOT NULL,
    effective_to text DEFAULT ''::text NOT NULL,
    scope text[] DEFAULT '{}'::text[] NOT NULL,
    hold text DEFAULT ''::text NOT NULL,
    CONSTRAINT eais_documents_pkey PRIMARY KEY (tenant_id, id, version),
    CONSTRAINT eais_documents_effective_from_check CHECK (effective_from ~ '^([0-9]{4}-[0-9]{2}-[0-9]{2})?$'::text),
    CONSTRAINT eais_documents_effective_to_check CHECK (effective_to ~ '^([0-9]{4}-[0-9]{2}-[0-9]{2})?$'::text),
    CONSTRAINT eais_documents_tenant_khong_rong CHECK (tenant_id <> ''::text),
    CONSTRAINT eais_documents_version_check CHECK (version >= 0)
);

CREATE TABLE IF NOT EXISTS eais_agent_keys (
    id text NOT NULL,
    tenant_id text NOT NULL,
    owner_sub text NOT NULL,
    name text NOT NULL,
    key_prefix text NOT NULL,
    key_hash text NOT NULL,
    scopes jsonb DEFAULT '[]'::jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    last_used_at timestamp with time zone,
    revoked_at timestamp with time zone,
    CONSTRAINT eais_agent_keys_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT eais_agent_keys_key_hash_key UNIQUE (key_hash),
    CONSTRAINT eais_agent_keys_id_check CHECK (id <> ''::text),
    CONSTRAINT eais_agent_keys_key_hash_check CHECK (key_hash ~ '^[0-9a-f]{64}$'::text),
    CONSTRAINT eais_agent_keys_key_prefix_check CHECK (key_prefix <> ''::text),
    CONSTRAINT eais_agent_keys_name_check CHECK (name <> ''::text),
    CONSTRAINT eais_agent_keys_owner_sub_check CHECK (owner_sub <> ''::text),
    CONSTRAINT eais_agent_keys_tenant_id_check CHECK (tenant_id <> ''::text)
);

CREATE TABLE IF NOT EXISTS eais_approvals (
    tenant_id text NOT NULL,
    id text NOT NULL,
    action text NOT NULL,
    summary text NOT NULL,
    payload jsonb DEFAULT '{}'::jsonb NOT NULL,
    requested_by text NOT NULL,
    status text DEFAULT 'pending'::text NOT NULL,
    decided_by text DEFAULT ''::text NOT NULL,
    reason text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    decided_at timestamp with time zone,
    CONSTRAINT eais_approvals_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT eais_approvals_action_check CHECK (action <> ''::text),
    CONSTRAINT eais_approvals_id_check CHECK (id <> ''::text),
    CONSTRAINT eais_approvals_requested_by_check CHECK (requested_by <> ''::text),
    CONSTRAINT eais_approvals_status_check CHECK (status = ANY (ARRAY['pending'::text, 'approved'::text, 'rejected'::text])),
    CONSTRAINT eais_approvals_summary_check CHECK (summary <> ''::text),
    CONSTRAINT eais_approvals_tenant_id_check CHECK (tenant_id <> ''::text)
);

CREATE TABLE IF NOT EXISTS eais_async_jobs (
    job_id text NOT NULL,
    tenant_id text NOT NULL,
    job_type text NOT NULL,
    status text DEFAULT 'queued'::text NOT NULL,
    payload jsonb DEFAULT '{}'::jsonb NOT NULL,
    result jsonb DEFAULT '{}'::jsonb NOT NULL,
    error_text text DEFAULT ''::text NOT NULL,
    lease_owner text DEFAULT ''::text NOT NULL,
    lease_until timestamp with time zone,
    attempts integer DEFAULT 0 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT eais_async_jobs_pkey PRIMARY KEY (job_id),
    CONSTRAINT eais_async_jobs_job_id_check CHECK (job_id <> ''::text),
    CONSTRAINT eais_async_jobs_job_type_check CHECK (job_type <> ''::text),
    CONSTRAINT eais_async_jobs_status_check CHECK (status = ANY (ARRAY['queued'::text, 'running'::text, 'completed'::text, 'failed'::text])),
    CONSTRAINT eais_async_jobs_tenant_id_check CHECK (tenant_id <> ''::text)
);

CREATE TABLE IF NOT EXISTS eais_audit_chain (
    seq bigserial NOT NULL,
    tenant_id text NOT NULL,
    row_id text NOT NULL,
    action text NOT NULL,
    payload jsonb DEFAULT '{}'::jsonb NOT NULL,
    prev_hash text DEFAULT ''::text NOT NULL,
    row_hash text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT eais_audit_chain_pkey PRIMARY KEY (seq),
    CONSTRAINT eais_audit_chain_action_check CHECK (action <> ''::text),
    CONSTRAINT eais_audit_chain_row_hash_check CHECK (row_hash <> ''::text),
    CONSTRAINT eais_audit_chain_row_id_check CHECK (row_id <> ''::text),
    CONSTRAINT eais_audit_chain_tenant_id_check CHECK (tenant_id <> ''::text)
);

CREATE TABLE IF NOT EXISTS eais_audit_logs (
    id text NOT NULL,
    tenant_id text NOT NULL,
    actor_id text NOT NULL,
    actor_kind text DEFAULT 'user'::text NOT NULL,
    action text NOT NULL,
    target text DEFAULT ''::text NOT NULL,
    reason text DEFAULT ''::text NOT NULL,
    metadata_json jsonb DEFAULT '{}'::jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT eais_audit_logs_pkey PRIMARY KEY (id),
    CONSTRAINT eais_audit_logs_action_check CHECK (action <> ''::text),
    CONSTRAINT eais_audit_logs_actor_id_check CHECK (actor_id <> ''::text),
    CONSTRAINT eais_audit_logs_id_check CHECK (id <> ''::text),
    CONSTRAINT eais_audit_logs_tenant_id_check CHECK (tenant_id <> ''::text)
);

CREATE TABLE IF NOT EXISTS eais_block_events (
    tenant_id text NOT NULL,
    trace_id text NOT NULL,
    question text DEFAULT ''::text NOT NULL,
    outcome text NOT NULL,
    route text DEFAULT ''::text NOT NULL,
    block_layer text DEFAULT ''::text NOT NULL,
    heuristic text DEFAULT 'NEEDS_REVIEW'::text NOT NULL,
    heuristic_reason text DEFAULT ''::text NOT NULL,
    pre_llm_summary text DEFAULT ''::text NOT NULL,
    verdict text DEFAULT 'UNREVIEWED'::text NOT NULL,
    note text DEFAULT ''::text NOT NULL,
    reviewed_by text DEFAULT ''::text NOT NULL,
    reviewed_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT eais_block_events_pkey PRIMARY KEY (tenant_id, trace_id),
    CONSTRAINT eais_block_events_outcome_check CHECK (outcome <> ''::text),
    CONSTRAINT eais_block_events_tenant_id_check CHECK (tenant_id <> ''::text),
    CONSTRAINT eais_block_events_trace_id_check CHECK (trace_id <> ''::text),
    CONSTRAINT eais_block_events_verdict_check CHECK (verdict = ANY (ARRAY['UNREVIEWED'::text, 'TRUE_BLOCK'::text, 'FALSE_BLOCK'::text]))
);

CREATE TABLE IF NOT EXISTS eais_byok_keys (
    tenant_id text NOT NULL,
    provider text NOT NULL,
    label text DEFAULT ''::text NOT NULL,
    ciphertext text NOT NULL,
    last4 text DEFAULT '****'::text NOT NULL,
    fingerprint text NOT NULL,
    updated_by text DEFAULT ''::text NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT eais_byok_keys_pkey PRIMARY KEY (tenant_id, provider),
    CONSTRAINT eais_byok_keys_ciphertext_check CHECK (ciphertext <> ''::text),
    CONSTRAINT eais_byok_keys_fingerprint_check CHECK (fingerprint <> ''::text),
    CONSTRAINT eais_byok_keys_provider_check CHECK (provider <> ''::text),
    CONSTRAINT eais_byok_keys_tenant_id_check CHECK (tenant_id <> ''::text)
);

CREATE TABLE IF NOT EXISTS eais_config_drafts (
    tenant_id text NOT NULL,
    base_version integer NOT NULL,
    bundle jsonb NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT eais_config_drafts_pkey PRIMARY KEY (tenant_id),
    CONSTRAINT eais_config_drafts_base_version_check CHECK (base_version >= 0),
    CONSTRAINT eais_config_drafts_tenant_id_check CHECK (tenant_id <> ''::text)
);

CREATE TABLE IF NOT EXISTS eais_config_versions (
    tenant_id text NOT NULL,
    version integer NOT NULL,
    source text NOT NULL,
    bundle jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    idempotency_key text DEFAULT ''::text NOT NULL,
    published_by text DEFAULT ''::text NOT NULL,
    reason text DEFAULT ''::text NOT NULL,
    pack_version text DEFAULT ''::text NOT NULL,
    CONSTRAINT eais_config_versions_pkey PRIMARY KEY (tenant_id, version),
    CONSTRAINT eais_config_versions_tenant_id_check CHECK (tenant_id <> ''::text),
    CONSTRAINT eais_config_versions_version_check CHECK (version > 0)
);

CREATE TABLE IF NOT EXISTS eais_consents (
    id text NOT NULL,
    tenant_id text NOT NULL,
    subject text NOT NULL,
    purpose text NOT NULL,
    granted boolean DEFAULT true NOT NULL,
    note text DEFAULT ''::text NOT NULL,
    recorded_by text DEFAULT ''::text NOT NULL,
    recorded_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT eais_consents_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT eais_consents_id_check CHECK (id <> ''::text),
    CONSTRAINT eais_consents_purpose_check CHECK (purpose <> ''::text),
    CONSTRAINT eais_consents_subject_check CHECK (subject <> ''::text),
    CONSTRAINT eais_consents_tenant_id_check CHECK (tenant_id <> ''::text)
);

CREATE TABLE IF NOT EXISTS eais_conversation_history (
    seq bigserial NOT NULL,
    tenant_id text NOT NULL,
    principal_id text NOT NULL,
    conversation_id text NOT NULL,
    question text NOT NULL,
    answer text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT eais_conversation_history_pkey PRIMARY KEY (seq),
    CONSTRAINT eais_conversation_history_conversation_id_check CHECK (conversation_id <> ''::text),
    CONSTRAINT eais_conversation_history_principal_id_check CHECK (principal_id <> ''::text),
    CONSTRAINT eais_conversation_history_tenant_id_check CHECK (tenant_id <> ''::text)
);

CREATE TABLE IF NOT EXISTS eais_tenants (
    tenant_id text NOT NULL,
    status text DEFAULT 'active'::text NOT NULL,
    current_pack_version text DEFAULT ''::text NOT NULL,
    current_prompt_version text DEFAULT ''::text NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT eais_tenants_pkey PRIMARY KEY (tenant_id),
    CONSTRAINT eais_tenants_status_check CHECK (status = ANY (ARRAY['active'::text, 'suspended'::text])),
    CONSTRAINT eais_tenants_tenant_id_check CHECK (tenant_id <> ''::text)
);

CREATE TABLE IF NOT EXISTS eais_delegations (
    delegation_id text NOT NULL,
    tenant_id text NOT NULL,
    subject_sub text NOT NULL,
    agent_id text NOT NULL,
    scopes jsonb DEFAULT '[]'::jsonb NOT NULL,
    issued_at timestamp with time zone DEFAULT now() NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    revoked_at timestamp with time zone,
    CONSTRAINT eais_delegations_pkey PRIMARY KEY (delegation_id),
    CONSTRAINT eais_delegations_agent_id_check CHECK (agent_id <> ''::text),
    CONSTRAINT eais_delegations_delegation_id_check CHECK (delegation_id <> ''::text),
    CONSTRAINT eais_delegations_subject_sub_check CHECK (subject_sub <> ''::text),
    CONSTRAINT eais_delegations_tenant_id_not_empty CHECK (tenant_id <> ''::text),
    CONSTRAINT eais_delegations_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES eais_tenants(tenant_id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS eais_ingest_jobs (
    tenant_id text NOT NULL,
    job_id text NOT NULL,
    filename text NOT NULL,
    status text NOT NULL,
    error_msg text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT eais_ingest_jobs_pkey PRIMARY KEY (tenant_id, job_id),
    CONSTRAINT eais_ingest_jobs_job_id_check CHECK (job_id <> ''::text),
    CONSTRAINT eais_ingest_jobs_tenant_id_check CHECK (tenant_id <> ''::text)
);

CREATE TABLE IF NOT EXISTS eais_model_pricing (
    model_id text NOT NULL,
    input_per_1m_usd double precision DEFAULT 0 NOT NULL,
    output_per_1m_usd double precision DEFAULT 0 NOT NULL,
    cache_read_per_1m_usd double precision DEFAULT 0 NOT NULL,
    fx_vnd_usd double precision DEFAULT 25500 NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT eais_model_pricing_pkey PRIMARY KEY (model_id),
    CONSTRAINT eais_model_pricing_model_id_check CHECK (model_id <> ''::text)
);

CREATE TABLE IF NOT EXISTS eais_quota_usage (
    tenant_id text NOT NULL,
    period text NOT NULL,
    used bigint DEFAULT 0 NOT NULL,
    blocked bigint DEFAULT 0 NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT eais_quota_usage_pkey PRIMARY KEY (tenant_id, period),
    CONSTRAINT eais_quota_usage_blocked_check CHECK (blocked >= 0),
    CONSTRAINT eais_quota_usage_period_check CHECK (period <> ''::text),
    CONSTRAINT eais_quota_usage_tenant_id_check CHECK (tenant_id <> ''::text),
    CONSTRAINT eais_quota_usage_used_check CHECK (used >= 0)
);

CREATE TABLE IF NOT EXISTS eais_rate_limits (
    bucket_key text NOT NULL,
    window_start timestamp with time zone NOT NULL,
    hit_count bigint DEFAULT 1 NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    CONSTRAINT eais_rate_limits_pkey PRIMARY KEY (bucket_key),
    CONSTRAINT eais_rate_limits_bucket_key_check CHECK (bucket_key <> ''::text)
);

CREATE TABLE IF NOT EXISTS eais_room_contexts (
    tenant_id text NOT NULL,
    room_id text NOT NULL,
    channel text DEFAULT 'web'::text NOT NULL,
    peer_type text DEFAULT 'user'::text NOT NULL,
    peer_id text DEFAULT ''::text NOT NULL,
    messages jsonb DEFAULT '[]'::jsonb NOT NULL,
    reset_count integer DEFAULT 0 NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT eais_room_contexts_pkey PRIMARY KEY (tenant_id, room_id),
    CONSTRAINT eais_room_contexts_reset_count_check CHECK (reset_count >= 0),
    CONSTRAINT eais_room_contexts_room_id_check CHECK (room_id <> ''::text),
    CONSTRAINT eais_room_contexts_tenant_id_check CHECK (tenant_id <> ''::text)
);

CREATE TABLE IF NOT EXISTS eais_subject_revocations (
    tenant_id text NOT NULL,
    subject text NOT NULL,
    revoked_before timestamp with time zone DEFAULT now() NOT NULL,
    revoked_by text DEFAULT ''::text NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT eais_subject_revocations_pkey PRIMARY KEY (tenant_id, subject),
    CONSTRAINT eais_subject_revocations_subject_check CHECK (subject <> ''::text),
    CONSTRAINT eais_subject_revocations_tenant_id_check CHECK (tenant_id <> ''::text)
);

CREATE TABLE IF NOT EXISTS eais_tenant_members (
    tenant_id text NOT NULL,
    sso_sub text NOT NULL,
    workspace_id text DEFAULT 'default'::text NOT NULL,
    roles jsonb DEFAULT '[]'::jsonb NOT NULL,
    entity_scope text DEFAULT ''::text NOT NULL,
    status text DEFAULT 'active'::text NOT NULL,
    updated_by text DEFAULT ''::text NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT eais_tenant_members_pkey PRIMARY KEY (tenant_id, sso_sub),
    CONSTRAINT eais_tenant_members_sso_sub_check CHECK (sso_sub <> ''::text),
    CONSTRAINT eais_tenant_members_status_check CHECK (status = ANY (ARRAY['active'::text, 'suspended'::text])),
    CONSTRAINT eais_tenant_members_tenant_id_not_empty CHECK (tenant_id <> ''::text),
    CONSTRAINT eais_tenant_members_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES eais_tenants(tenant_id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS eais_tool_templates (
    name text NOT NULL,
    kind text NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    config jsonb DEFAULT '{}'::jsonb NOT NULL,
    version integer DEFAULT 1 NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT eais_tool_templates_pkey PRIMARY KEY (name),
    CONSTRAINT eais_tool_templates_kind_check CHECK (kind = ANY (ARRAY['webhook'::text, 'http_query'::text, 'email'::text, 'mcp_tool'::text])),
    CONSTRAINT eais_tool_templates_name_check CHECK (name ~ '^[a-z][a-z0-9_]{0,99}$'::text),
    CONSTRAINT eais_tool_templates_version_check CHECK (version > 0)
);

CREATE TABLE IF NOT EXISTS eais_tenant_tool_bindings (
    tenant_id text NOT NULL,
    tool_name text NOT NULL,
    template_name text NOT NULL,
    override_config jsonb DEFAULT '{}'::jsonb NOT NULL,
    enabled boolean DEFAULT true NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT eais_tenant_tool_bindings_pkey PRIMARY KEY (tenant_id, tool_name),
    CONSTRAINT eais_tenant_tool_bindings_tenant_id_check CHECK (tenant_id <> ''::text),
    CONSTRAINT eais_tenant_tool_bindings_tool_name_check CHECK (tool_name ~ '^[a-z][a-z0-9_]{0,99}$'::text),
    CONSTRAINT eais_tenant_tool_bindings_template_name_fkey FOREIGN KEY (template_name) REFERENCES eais_tool_templates(name) ON DELETE RESTRICT
);

CREATE TABLE IF NOT EXISTS eais_tenant_wallets (
    tenant_id text NOT NULL,
    balance bigint DEFAULT 0 NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT eais_tenant_wallets_pkey PRIMARY KEY (tenant_id),
    CONSTRAINT eais_tenant_wallets_balance_check CHECK (balance >= 0),
    CONSTRAINT eais_tenant_wallets_tenant_id_check CHECK (tenant_id <> ''::text)
);

CREATE TABLE IF NOT EXISTS eais_workflow_runs (
    run_id text NOT NULL,
    tenant_id text NOT NULL,
    graph_id text NOT NULL,
    status text DEFAULT 'running'::text NOT NULL,
    checkpoint_json jsonb DEFAULT '{}'::jsonb NOT NULL,
    approval_id text DEFAULT ''::text NOT NULL,
    error_text text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT eais_workflow_runs_pkey PRIMARY KEY (run_id),
    CONSTRAINT eais_workflow_runs_graph_id_check CHECK (graph_id <> ''::text),
    CONSTRAINT eais_workflow_runs_run_id_check CHECK (run_id <> ''::text),
    CONSTRAINT eais_workflow_runs_status_check CHECK (status = ANY (ARRAY['running'::text, 'paused_approval'::text, 'resumed'::text, 'rejected'::text, 'completed'::text, 'failed'::text])),
    CONSTRAINT eais_workflow_runs_tenant_id_check CHECK (tenant_id <> ''::text)
);

CREATE TABLE IF NOT EXISTS eais_entities (
    tenant_id text NOT NULL,
    id text NOT NULL,
    type text NOT NULL,
    key text NOT NULL,
    name text NOT NULL,
    parent_id text,
    ord integer NOT NULL,
    CONSTRAINT eais_entities_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT eais_entities_tenant_khong_rong CHECK (tenant_id <> ''::text)
);

CREATE TABLE IF NOT EXISTS eais_entity_aliases (
    tenant_id text NOT NULL,
    entity_id text NOT NULL,
    alias text NOT NULL,
    source text DEFAULT ''::text NOT NULL,
    ord integer NOT NULL,
    CONSTRAINT eais_entity_aliases_tenant_khong_rong CHECK (tenant_id <> ''::text),
    CONSTRAINT eais_entity_aliases_tenant_id_entity_id_fkey FOREIGN KEY (tenant_id, entity_id) REFERENCES eais_entities(tenant_id, id)
);

CREATE TABLE IF NOT EXISTS eais_facts (
    tenant_id text NOT NULL,
    id text NOT NULL,
    metric text NOT NULL,
    entity_id text NOT NULL,
    occurred_on date NOT NULL,
    value numeric NOT NULL,
    unit text NOT NULL,
    approx boolean DEFAULT false NOT NULL,
    source_type text NOT NULL,
    source_ref text DEFAULT ''::text NOT NULL,
    raw text DEFAULT ''::text NOT NULL,
    observed_at timestamp with time zone,
    reported_by text DEFAULT ''::text NOT NULL,
    ord bigint NOT NULL,
    note text,
    CONSTRAINT eais_facts_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT eais_facts_tenant_khong_rong CHECK (tenant_id <> ''::text)
);

CREATE TABLE IF NOT EXISTS eais_load_records (
    tenant_id text NOT NULL,
    id bigint GENERATED ALWAYS AS IDENTITY,
    load_id text NOT NULL,
    data_version text NOT NULL,
    loaded_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT eais_load_records_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT eais_load_records_check CHECK ((data_version = ''::text) = (load_id = ''::text)),
    CONSTRAINT eais_load_records_data_version_check CHECK (data_version = ''::text OR data_version ~ '^[0-9a-f]{64}$'::text),
    CONSTRAINT eais_load_records_tenant_khong_rong CHECK (tenant_id <> ''::text)
);

CREATE TABLE IF NOT EXISTS eais_quarantine_records (
    tenant_id text NOT NULL,
    load_id text NOT NULL,
    record_key text NOT NULL,
    reason text NOT NULL,
    source text DEFAULT ''::text NOT NULL,
    detail text DEFAULT ''::text NOT NULL,
    recorded_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT eais_quarantine_records_pkey PRIMARY KEY (tenant_id, load_id, record_key, reason),
    CONSTRAINT eais_quarantine_records_check CHECK (load_id <> ''::text AND record_key <> ''::text AND reason <> ''::text),
    CONSTRAINT eais_quarantine_records_tenant_khong_rong CHECK (tenant_id <> ''::text)
);

CREATE TABLE IF NOT EXISTS eais_report_history (
    tenant_id text NOT NULL,
    unit_key text NOT NULL,
    seq integer NOT NULL,
    at timestamp with time zone NOT NULL,
    actor text NOT NULL,
    event text NOT NULL,
    from_disposition text DEFAULT ''::text NOT NULL,
    to_disposition text NOT NULL,
    reason text DEFAULT ''::text NOT NULL,
    detail text DEFAULT ''::text NOT NULL,
    version integer NOT NULL,
    duplicate_of text DEFAULT ''::text NOT NULL,
    decision text DEFAULT ''::text NOT NULL,
    pack_version text DEFAULT ''::text NOT NULL,
    CONSTRAINT eais_report_history_pkey PRIMARY KEY (tenant_id, unit_key, seq),
    CONSTRAINT eais_report_history_check CHECK (seq >= 1 AND actor <> ''::text AND event <> ''::text),
    CONSTRAINT eais_report_history_tenant_khong_rong CHECK (tenant_id <> ''::text),
    CONSTRAINT eais_report_history_tenant_id_unit_key_fkey FOREIGN KEY (tenant_id, unit_key) REFERENCES eais_report_records(tenant_id, unit_key)
);

CREATE TABLE IF NOT EXISTS eais_report_versions (
    tenant_id text NOT NULL,
    unit_key text NOT NULL,
    version integer NOT NULL,
    content_sha256 text NOT NULL,
    fingerprint text NOT NULL,
    raw bytea NOT NULL,
    snapshot jsonb NOT NULL,
    CONSTRAINT eais_report_versions_pkey PRIMARY KEY (tenant_id, unit_key, version),
    CONSTRAINT eais_report_versions_check CHECK (version >= 1 AND jsonb_typeof(snapshot) = 'object'::text),
    CONSTRAINT eais_report_versions_tenant_khong_rong CHECK (tenant_id <> ''::text),
    CONSTRAINT eais_report_versions_tenant_id_unit_key_fkey FOREIGN KEY (tenant_id, unit_key) REFERENCES eais_report_records(tenant_id, unit_key)
);

CREATE TABLE IF NOT EXISTS eais_usage_records (
    tenant_id text NOT NULL,
    trace_id text NOT NULL,
    model text NOT NULL,
    calls integer NOT NULL,
    input_tokens bigint NOT NULL,
    output_tokens bigint NOT NULL,
    cache_read bigint NOT NULL,
    cache_write bigint NOT NULL,
    recorded_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT eais_usage_records_pkey PRIMARY KEY (tenant_id, trace_id, model),
    CONSTRAINT eais_usage_records_check CHECK (calls >= 0 AND input_tokens >= 0 AND output_tokens >= 0 AND cache_read >= 0 AND cache_write >= 0),
    CONSTRAINT eais_usage_records_model_check CHECK (model <> ''::text),
    CONSTRAINT eais_usage_records_tenant_khong_rong CHECK (tenant_id <> ''::text),
    CONSTRAINT eais_usage_records_tenant_id_trace_id_fkey FOREIGN KEY (tenant_id, trace_id) REFERENCES eais_decision_records(tenant_id, trace_id)
);

-- Indexes
CREATE INDEX IF NOT EXISTS eais_audit_log_by_command ON public.eais_audit_log USING btree (tenant_id, caller_id, command_id);
CREATE INDEX IF NOT EXISTS idx_decision_records_tenant_asked_at ON public.eais_decision_records USING btree (tenant_id, asked_at DESC) INCLUDE (outcome, route, total_ms);
CREATE UNIQUE INDEX IF NOT EXISTS eais_discrepancy_tickets_open_key ON public.eais_discrepancy_tickets USING btree (tenant_id, subject_key, metric, day) WHERE (status = 'OPEN'::text);
CREATE INDEX IF NOT EXISTS idx_eais_agent_keys_tenant_created ON public.eais_agent_keys USING btree (tenant_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_eais_approvals_tenant_status_created ON public.eais_approvals USING btree (tenant_id, status, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_eais_async_jobs_claim ON public.eais_async_jobs USING btree (tenant_id, status, created_at) WHERE (status = ANY (ARRAY['queued'::text, 'running'::text]));
CREATE INDEX IF NOT EXISTS idx_eais_audit_chain_tenant_seq ON public.eais_audit_chain USING btree (tenant_id, seq DESC);
CREATE INDEX IF NOT EXISTS idx_eais_audit_logs_tenant_action ON public.eais_audit_logs USING btree (tenant_id, action, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_eais_audit_logs_tenant_created ON public.eais_audit_logs USING btree (tenant_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_eais_block_events_tenant_created ON public.eais_block_events USING btree (tenant_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_eais_block_events_tenant_verdict ON public.eais_block_events USING btree (tenant_id, verdict, created_at DESC);
CREATE UNIQUE INDEX IF NOT EXISTS idx_eais_config_versions_idempotency ON public.eais_config_versions USING btree (tenant_id, idempotency_key) WHERE (idempotency_key <> ''::text);
CREATE INDEX IF NOT EXISTS idx_eais_consents_tenant_recorded ON public.eais_consents USING btree (tenant_id, recorded_at DESC);
CREATE INDEX IF NOT EXISTS idx_eais_conversation_history_recent ON public.eais_conversation_history USING btree (tenant_id, principal_id, conversation_id, created_at DESC, seq DESC);
CREATE INDEX IF NOT EXISTS idx_eais_delegations_active ON public.eais_delegations USING btree (delegation_id, expires_at, revoked_at);
CREATE INDEX IF NOT EXISTS idx_eais_delegations_tenant_subject ON public.eais_delegations USING btree (tenant_id, subject_sub);
CREATE INDEX IF NOT EXISTS idx_eais_rate_limits_expires ON public.eais_rate_limits USING btree (expires_at);
CREATE INDEX IF NOT EXISTS idx_eais_room_contexts_tenant_updated ON public.eais_room_contexts USING btree (tenant_id, updated_at DESC);
CREATE INDEX IF NOT EXISTS idx_eais_tenant_members_sub_tenant ON public.eais_tenant_members USING btree (sso_sub, tenant_id);
CREATE INDEX IF NOT EXISTS idx_eais_tenant_tool_bindings_template ON public.eais_tenant_tool_bindings USING btree (template_name);
CREATE INDEX IF NOT EXISTS idx_eais_tenants_status ON public.eais_tenants USING btree (status);
CREATE INDEX IF NOT EXISTS idx_eais_workflow_runs_approval ON public.eais_workflow_runs USING btree (tenant_id, approval_id) WHERE (approval_id <> ''::text);
CREATE INDEX IF NOT EXISTS eais_facts_lookup ON public.eais_facts USING btree (tenant_id, metric, entity_id, occurred_on);
CREATE INDEX IF NOT EXISTS idx_quarantine_records_tenant_load_recorded ON public.eais_quarantine_records USING btree (tenant_id, load_id, recorded_at DESC);
CREATE INDEX IF NOT EXISTS eais_report_records_slot ON public.eais_report_records USING btree (tenant_id, entity, occurred_on);
CREATE INDEX IF NOT EXISTS eais_report_versions_fingerprint ON public.eais_report_versions USING btree (tenant_id, fingerprint);

-- Security-Definer & Helper Functions
CREATE OR REPLACE FUNCTION public.eais_list_active_tenants()
 RETURNS TABLE(tenant_id text)
 LANGUAGE plpgsql
 STABLE SECURITY DEFINER
 SET search_path TO 'pg_catalog', 'public'
AS $function$
BEGIN
    RETURN QUERY
    SELECT DISTINCT t.tenant_id
    FROM public.eais_tenants AS t
    JOIN public.eais_config_versions AS c ON c.tenant_id = t.tenant_id
    WHERE t.status = 'active'
      AND jsonb_typeof(c.bundle -> 'pack_files') = 'object'
      AND c.bundle -> 'pack_files' <> '{}'::jsonb
    ORDER BY t.tenant_id;
END;
$function$;
REVOKE ALL ON FUNCTION public.eais_list_active_tenants() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.eais_list_active_tenants() TO eais_app;

CREATE OR REPLACE FUNCTION public.eais_list_memberships(p_sso_sub text)
 RETURNS TABLE(tenant_id text, workspace_id text, sso_sub text, roles jsonb, entity_scope text, status text)
 LANGUAGE plpgsql
 STABLE SECURITY DEFINER
 SET search_path TO 'pg_catalog', 'public'
AS $function$
DECLARE
    v_sub TEXT;
BEGIN
    v_sub := NULLIF(btrim(p_sso_sub), '');
    IF v_sub IS NULL THEN
        RETURN;
    END IF;

    RETURN QUERY
    SELECT m.tenant_id, m.workspace_id, m.sso_sub, m.roles, m.entity_scope, m.status
    FROM public.eais_tenant_members AS m
    JOIN public.eais_tenants AS t ON t.tenant_id = m.tenant_id
    WHERE m.sso_sub = v_sub
      AND m.status = 'active'
      AND t.status = 'active'
    ORDER BY m.tenant_id, m.workspace_id;
END;
$function$;
REVOKE ALL ON FUNCTION public.eais_list_memberships(p_sso_sub text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.eais_list_memberships(p_sso_sub text) TO eais_app;

CREATE OR REPLACE FUNCTION public.eais_lookup_member(p_sso_sub text, p_tenant_hint text DEFAULT NULL::text)
 RETURNS TABLE(tenant_id text, workspace_id text, sso_sub text, roles jsonb, entity_scope text, status text)
 LANGUAGE plpgsql
 STABLE SECURITY DEFINER
 SET search_path TO 'pg_catalog', 'public'
AS $function$
DECLARE
    v_sub  TEXT;
    v_hint TEXT;
    v_cnt  INTEGER;
BEGIN
    v_sub  := NULLIF(btrim(p_sso_sub), '');
    v_hint := NULLIF(btrim(p_tenant_hint), '');

    IF v_sub IS NULL THEN
        RETURN;
    END IF;

    IF v_hint IS NOT NULL THEN
        RETURN QUERY
        SELECT m.tenant_id, m.workspace_id, m.sso_sub, m.roles, m.entity_scope, m.status
        FROM public.eais_tenant_members AS m
        WHERE m.sso_sub = v_sub
          AND m.tenant_id = v_hint
          AND m.status = 'active';
        RETURN;
    END IF;

    SELECT count(*) INTO v_cnt
    FROM public.eais_tenant_members AS m
    WHERE m.sso_sub = v_sub
      AND m.status = 'active';

    IF v_cnt = 0 THEN
        RETURN;
    END IF;

    IF v_cnt > 1 THEN
        RAISE EXCEPTION 'ambiguous_tenant'
            USING ERRCODE = 'P0001',
                  DETAIL = 'multiple active tenant memberships require explicit tenant hint';
    END IF;

    RETURN QUERY
    SELECT m.tenant_id, m.workspace_id, m.sso_sub, m.roles, m.entity_scope, m.status
    FROM public.eais_tenant_members AS m
    WHERE m.sso_sub = v_sub
      AND m.status = 'active';
END;
$function$;
REVOKE ALL ON FUNCTION public.eais_lookup_member(p_sso_sub text, p_tenant_hint text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.eais_lookup_member(p_sso_sub text, p_tenant_hint text) TO eais_app;

CREATE OR REPLACE FUNCTION public.eais_upsert_tenant_active(p_tenant_id text, p_pack_version text)
 RETURNS void
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'pg_catalog', 'public'
AS $function$
DECLARE
    v_tid TEXT;
BEGIN
    v_tid := NULLIF(btrim(p_tenant_id), '');
    IF v_tid IS NULL THEN
        RETURN;
    END IF;

    INSERT INTO public.eais_tenants (tenant_id, status, current_pack_version, updated_at)
    VALUES (v_tid, 'active', COALESCE(p_pack_version, ''), now())
    ON CONFLICT (tenant_id) DO UPDATE
    SET current_pack_version = CASE
            WHEN COALESCE(EXCLUDED.current_pack_version, '') <> '' THEN EXCLUDED.current_pack_version
            ELSE public.eais_tenants.current_pack_version
        END,
        updated_at = now();
END;
$function$;
REVOKE ALL ON FUNCTION public.eais_upsert_tenant_active(p_tenant_id text, p_pack_version text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.eais_upsert_tenant_active(p_tenant_id text, p_pack_version text) TO eais_app;

-- Row Level Security
ALTER TABLE eais_audit_log ENABLE ROW LEVEL SECURITY;
ALTER TABLE eais_audit_log FORCE ROW LEVEL SECURITY;
ALTER TABLE eais_commands ENABLE ROW LEVEL SECURITY;
ALTER TABLE eais_commands FORCE ROW LEVEL SECURITY;
ALTER TABLE eais_decision_records ENABLE ROW LEVEL SECURITY;
ALTER TABLE eais_decision_records FORCE ROW LEVEL SECURITY;
ALTER TABLE eais_delivery_ledger ENABLE ROW LEVEL SECURITY;
ALTER TABLE eais_delivery_ledger FORCE ROW LEVEL SECURITY;
ALTER TABLE eais_discrepancy_tickets ENABLE ROW LEVEL SECURITY;
ALTER TABLE eais_discrepancy_tickets FORCE ROW LEVEL SECURITY;
ALTER TABLE eais_document_vectors ENABLE ROW LEVEL SECURITY;
ALTER TABLE eais_document_vectors FORCE ROW LEVEL SECURITY;
ALTER TABLE eais_document_vectors_pgv ENABLE ROW LEVEL SECURITY;
ALTER TABLE eais_document_vectors_pgv FORCE ROW LEVEL SECURITY;
ALTER TABLE eais_documents ENABLE ROW LEVEL SECURITY;
ALTER TABLE eais_documents FORCE ROW LEVEL SECURITY;
ALTER TABLE eais_agent_keys ENABLE ROW LEVEL SECURITY;
ALTER TABLE eais_agent_keys FORCE ROW LEVEL SECURITY;
ALTER TABLE eais_approvals ENABLE ROW LEVEL SECURITY;
ALTER TABLE eais_approvals FORCE ROW LEVEL SECURITY;
ALTER TABLE eais_async_jobs ENABLE ROW LEVEL SECURITY;
ALTER TABLE eais_async_jobs FORCE ROW LEVEL SECURITY;
ALTER TABLE eais_audit_chain ENABLE ROW LEVEL SECURITY;
ALTER TABLE eais_audit_chain FORCE ROW LEVEL SECURITY;
ALTER TABLE eais_audit_logs ENABLE ROW LEVEL SECURITY;
ALTER TABLE eais_audit_logs FORCE ROW LEVEL SECURITY;
ALTER TABLE eais_block_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE eais_block_events FORCE ROW LEVEL SECURITY;
ALTER TABLE eais_byok_keys ENABLE ROW LEVEL SECURITY;
ALTER TABLE eais_byok_keys FORCE ROW LEVEL SECURITY;
ALTER TABLE eais_config_drafts ENABLE ROW LEVEL SECURITY;
ALTER TABLE eais_config_drafts FORCE ROW LEVEL SECURITY;
ALTER TABLE eais_config_versions ENABLE ROW LEVEL SECURITY;
ALTER TABLE eais_config_versions FORCE ROW LEVEL SECURITY;
ALTER TABLE eais_consents ENABLE ROW LEVEL SECURITY;
ALTER TABLE eais_consents FORCE ROW LEVEL SECURITY;
ALTER TABLE eais_conversation_history ENABLE ROW LEVEL SECURITY;
ALTER TABLE eais_conversation_history FORCE ROW LEVEL SECURITY;
ALTER TABLE eais_delegations ENABLE ROW LEVEL SECURITY;
ALTER TABLE eais_delegations FORCE ROW LEVEL SECURITY;
ALTER TABLE eais_ingest_jobs ENABLE ROW LEVEL SECURITY;
ALTER TABLE eais_ingest_jobs FORCE ROW LEVEL SECURITY;
ALTER TABLE eais_quota_usage ENABLE ROW LEVEL SECURITY;
ALTER TABLE eais_quota_usage FORCE ROW LEVEL SECURITY;
ALTER TABLE eais_room_contexts ENABLE ROW LEVEL SECURITY;
ALTER TABLE eais_room_contexts FORCE ROW LEVEL SECURITY;
ALTER TABLE eais_subject_revocations ENABLE ROW LEVEL SECURITY;
ALTER TABLE eais_subject_revocations FORCE ROW LEVEL SECURITY;
ALTER TABLE eais_tenant_members ENABLE ROW LEVEL SECURITY;
ALTER TABLE eais_tenant_members FORCE ROW LEVEL SECURITY;
ALTER TABLE eais_tenant_tool_bindings ENABLE ROW LEVEL SECURITY;
ALTER TABLE eais_tenant_tool_bindings FORCE ROW LEVEL SECURITY;
ALTER TABLE eais_tenant_wallets ENABLE ROW LEVEL SECURITY;
ALTER TABLE eais_tenant_wallets FORCE ROW LEVEL SECURITY;
ALTER TABLE eais_tenants ENABLE ROW LEVEL SECURITY;
ALTER TABLE eais_tenants FORCE ROW LEVEL SECURITY;
ALTER TABLE eais_workflow_runs ENABLE ROW LEVEL SECURITY;
ALTER TABLE eais_workflow_runs FORCE ROW LEVEL SECURITY;
ALTER TABLE eais_entities ENABLE ROW LEVEL SECURITY;
ALTER TABLE eais_entities FORCE ROW LEVEL SECURITY;
ALTER TABLE eais_entity_aliases ENABLE ROW LEVEL SECURITY;
ALTER TABLE eais_entity_aliases FORCE ROW LEVEL SECURITY;
ALTER TABLE eais_facts ENABLE ROW LEVEL SECURITY;
ALTER TABLE eais_facts FORCE ROW LEVEL SECURITY;
ALTER TABLE eais_load_records ENABLE ROW LEVEL SECURITY;
ALTER TABLE eais_load_records FORCE ROW LEVEL SECURITY;
ALTER TABLE eais_quarantine_records ENABLE ROW LEVEL SECURITY;
ALTER TABLE eais_quarantine_records FORCE ROW LEVEL SECURITY;
ALTER TABLE eais_report_history ENABLE ROW LEVEL SECURITY;
ALTER TABLE eais_report_history FORCE ROW LEVEL SECURITY;
ALTER TABLE eais_report_records ENABLE ROW LEVEL SECURITY;
ALTER TABLE eais_report_records FORCE ROW LEVEL SECURITY;
ALTER TABLE eais_report_versions ENABLE ROW LEVEL SECURITY;
ALTER TABLE eais_report_versions FORCE ROW LEVEL SECURITY;
ALTER TABLE eais_usage_records ENABLE ROW LEVEL SECURITY;
ALTER TABLE eais_usage_records FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS tenant_isolation ON eais_audit_log;
CREATE POLICY tenant_isolation ON eais_audit_log AS PERMISSIVE FOR ALL TO public USING ((tenant_id = current_setting('eais.tenant_id'::text, true))) WITH CHECK ((tenant_id = current_setting('eais.tenant_id'::text, true)));
DROP POLICY IF EXISTS tenant_isolation ON eais_commands;
CREATE POLICY tenant_isolation ON eais_commands AS PERMISSIVE FOR ALL TO public USING ((tenant_id = current_setting('eais.tenant_id'::text, true))) WITH CHECK ((tenant_id = current_setting('eais.tenant_id'::text, true)));
DROP POLICY IF EXISTS tenant_isolation ON eais_decision_records;
CREATE POLICY tenant_isolation ON eais_decision_records AS PERMISSIVE FOR ALL TO public USING ((tenant_id = current_setting('eais.tenant_id'::text, true))) WITH CHECK ((tenant_id = current_setting('eais.tenant_id'::text, true)));
DROP POLICY IF EXISTS tenant_isolation ON eais_delivery_ledger;
CREATE POLICY tenant_isolation ON eais_delivery_ledger AS PERMISSIVE FOR ALL TO public USING ((tenant_id = current_setting('eais.tenant_id'::text, true))) WITH CHECK ((tenant_id = current_setting('eais.tenant_id'::text, true)));
DROP POLICY IF EXISTS tenant_isolation ON eais_discrepancy_tickets;
CREATE POLICY tenant_isolation ON eais_discrepancy_tickets AS PERMISSIVE FOR ALL TO public USING ((tenant_id = current_setting('eais.tenant_id'::text, true))) WITH CHECK ((tenant_id = current_setting('eais.tenant_id'::text, true)));
DROP POLICY IF EXISTS tenant_isolation ON eais_document_vectors;
CREATE POLICY tenant_isolation ON eais_document_vectors AS PERMISSIVE FOR ALL TO public USING ((tenant_id = current_setting('eais.tenant_id'::text, true))) WITH CHECK ((tenant_id = current_setting('eais.tenant_id'::text, true)));
DROP POLICY IF EXISTS tenant_isolation ON eais_document_vectors_pgv;
CREATE POLICY tenant_isolation ON eais_document_vectors_pgv AS PERMISSIVE FOR ALL TO public USING ((tenant_id = current_setting('eais.tenant_id'::text, true))) WITH CHECK ((tenant_id = current_setting('eais.tenant_id'::text, true)));
DROP POLICY IF EXISTS tenant_isolation ON eais_documents;
CREATE POLICY tenant_isolation ON eais_documents AS PERMISSIVE FOR ALL TO public USING ((tenant_id = current_setting('eais.tenant_id'::text, true))) WITH CHECK ((tenant_id = current_setting('eais.tenant_id'::text, true)));
DROP POLICY IF EXISTS p_eais_agent_keys_rls ON eais_agent_keys;
CREATE POLICY p_eais_agent_keys_rls ON eais_agent_keys AS PERMISSIVE FOR ALL TO public USING ((tenant_id = current_setting('eais.tenant_id'::text, true))) WITH CHECK ((tenant_id = current_setting('eais.tenant_id'::text, true)));
DROP POLICY IF EXISTS tenant_isolation ON eais_approvals;
CREATE POLICY tenant_isolation ON eais_approvals AS PERMISSIVE FOR ALL TO public USING ((tenant_id = current_setting('eais.tenant_id'::text, true))) WITH CHECK ((tenant_id = current_setting('eais.tenant_id'::text, true)));
DROP POLICY IF EXISTS p_eais_async_jobs_rls ON eais_async_jobs;
CREATE POLICY p_eais_async_jobs_rls ON eais_async_jobs AS PERMISSIVE FOR ALL TO public USING ((tenant_id = current_setting('eais.tenant_id'::text, true))) WITH CHECK ((tenant_id = current_setting('eais.tenant_id'::text, true)));
DROP POLICY IF EXISTS tenant_isolation ON eais_audit_chain;
CREATE POLICY tenant_isolation ON eais_audit_chain AS PERMISSIVE FOR ALL TO public USING ((tenant_id = current_setting('eais.tenant_id'::text, true))) WITH CHECK ((tenant_id = current_setting('eais.tenant_id'::text, true)));
DROP POLICY IF EXISTS p_eais_audit_logs_rls ON eais_audit_logs;
CREATE POLICY p_eais_audit_logs_rls ON eais_audit_logs AS PERMISSIVE FOR ALL TO public USING ((tenant_id = current_setting('eais.tenant_id'::text, true))) WITH CHECK ((tenant_id = current_setting('eais.tenant_id'::text, true)));
DROP POLICY IF EXISTS p_eais_block_events_rls ON eais_block_events;
CREATE POLICY p_eais_block_events_rls ON eais_block_events AS PERMISSIVE FOR ALL TO public USING ((tenant_id = current_setting('eais.tenant_id'::text, true))) WITH CHECK ((tenant_id = current_setting('eais.tenant_id'::text, true)));
DROP POLICY IF EXISTS p_eais_byok_keys_rls ON eais_byok_keys;
CREATE POLICY p_eais_byok_keys_rls ON eais_byok_keys AS PERMISSIVE FOR ALL TO public USING ((tenant_id = current_setting('eais.tenant_id'::text, true))) WITH CHECK ((tenant_id = current_setting('eais.tenant_id'::text, true)));
DROP POLICY IF EXISTS tenant_isolation ON eais_config_drafts;
CREATE POLICY tenant_isolation ON eais_config_drafts AS PERMISSIVE FOR ALL TO public USING ((tenant_id = current_setting('eais.tenant_id'::text, true))) WITH CHECK ((tenant_id = current_setting('eais.tenant_id'::text, true)));
DROP POLICY IF EXISTS tenant_isolation ON eais_config_versions;
CREATE POLICY tenant_isolation ON eais_config_versions AS PERMISSIVE FOR ALL TO public USING ((tenant_id = current_setting('eais.tenant_id'::text, true))) WITH CHECK ((tenant_id = current_setting('eais.tenant_id'::text, true)));
DROP POLICY IF EXISTS p_eais_consents_rls ON eais_consents;
CREATE POLICY p_eais_consents_rls ON eais_consents AS PERMISSIVE FOR ALL TO public USING ((tenant_id = current_setting('eais.tenant_id'::text, true))) WITH CHECK ((tenant_id = current_setting('eais.tenant_id'::text, true)));
DROP POLICY IF EXISTS tenant_isolation ON eais_conversation_history;
CREATE POLICY tenant_isolation ON eais_conversation_history AS PERMISSIVE FOR ALL TO public USING ((tenant_id = current_setting('eais.tenant_id'::text, true))) WITH CHECK ((tenant_id = current_setting('eais.tenant_id'::text, true)));
DROP POLICY IF EXISTS p_eais_delegations_rls ON eais_delegations;
CREATE POLICY p_eais_delegations_rls ON eais_delegations AS PERMISSIVE FOR ALL TO public USING ((tenant_id = current_setting('eais.tenant_id'::text, true))) WITH CHECK ((tenant_id = current_setting('eais.tenant_id'::text, true)));
DROP POLICY IF EXISTS tenant_isolation ON eais_ingest_jobs;
CREATE POLICY tenant_isolation ON eais_ingest_jobs AS PERMISSIVE FOR ALL TO public USING ((tenant_id = current_setting('eais.tenant_id'::text, true))) WITH CHECK ((tenant_id = current_setting('eais.tenant_id'::text, true)));
DROP POLICY IF EXISTS tenant_isolation ON eais_quota_usage;
CREATE POLICY tenant_isolation ON eais_quota_usage AS PERMISSIVE FOR ALL TO public USING ((tenant_id = current_setting('eais.tenant_id'::text, true))) WITH CHECK ((tenant_id = current_setting('eais.tenant_id'::text, true)));
DROP POLICY IF EXISTS p_eais_room_contexts_rls ON eais_room_contexts;
CREATE POLICY p_eais_room_contexts_rls ON eais_room_contexts AS PERMISSIVE FOR ALL TO public USING ((tenant_id = current_setting('eais.tenant_id'::text, true))) WITH CHECK ((tenant_id = current_setting('eais.tenant_id'::text, true)));
DROP POLICY IF EXISTS p_eais_subject_revocations_rls ON eais_subject_revocations;
CREATE POLICY p_eais_subject_revocations_rls ON eais_subject_revocations AS PERMISSIVE FOR ALL TO public USING ((tenant_id = current_setting('eais.tenant_id'::text, true))) WITH CHECK ((tenant_id = current_setting('eais.tenant_id'::text, true)));
DROP POLICY IF EXISTS p_eais_tenant_members_rls ON eais_tenant_members;
CREATE POLICY p_eais_tenant_members_rls ON eais_tenant_members AS PERMISSIVE FOR ALL TO public USING ((tenant_id = current_setting('eais.tenant_id'::text, true))) WITH CHECK ((tenant_id = current_setting('eais.tenant_id'::text, true)));
DROP POLICY IF EXISTS p_eais_tenant_tool_bindings_rls ON eais_tenant_tool_bindings;
CREATE POLICY p_eais_tenant_tool_bindings_rls ON eais_tenant_tool_bindings AS PERMISSIVE FOR ALL TO public USING ((tenant_id = current_setting('eais.tenant_id'::text, true))) WITH CHECK ((tenant_id = current_setting('eais.tenant_id'::text, true)));
DROP POLICY IF EXISTS tenant_isolation ON eais_tenant_wallets;
CREATE POLICY tenant_isolation ON eais_tenant_wallets AS PERMISSIVE FOR ALL TO public USING ((tenant_id = current_setting('eais.tenant_id'::text, true))) WITH CHECK ((tenant_id = current_setting('eais.tenant_id'::text, true)));
DROP POLICY IF EXISTS p_eais_tenants_rls ON eais_tenants;
CREATE POLICY p_eais_tenants_rls ON eais_tenants AS PERMISSIVE FOR ALL TO public USING ((tenant_id = current_setting('eais.tenant_id'::text, true)));
DROP POLICY IF EXISTS p_eais_workflow_runs_rls ON eais_workflow_runs;
CREATE POLICY p_eais_workflow_runs_rls ON eais_workflow_runs AS PERMISSIVE FOR ALL TO public USING ((tenant_id = current_setting('eais.tenant_id'::text, true))) WITH CHECK ((tenant_id = current_setting('eais.tenant_id'::text, true)));
DROP POLICY IF EXISTS tenant_isolation ON eais_entities;
CREATE POLICY tenant_isolation ON eais_entities AS PERMISSIVE FOR ALL TO public USING ((tenant_id = current_setting('eais.tenant_id'::text, true))) WITH CHECK ((tenant_id = current_setting('eais.tenant_id'::text, true)));
DROP POLICY IF EXISTS tenant_isolation ON eais_entity_aliases;
CREATE POLICY tenant_isolation ON eais_entity_aliases AS PERMISSIVE FOR ALL TO public USING ((tenant_id = current_setting('eais.tenant_id'::text, true))) WITH CHECK ((tenant_id = current_setting('eais.tenant_id'::text, true)));
DROP POLICY IF EXISTS tenant_isolation ON eais_facts;
CREATE POLICY tenant_isolation ON eais_facts AS PERMISSIVE FOR ALL TO public USING ((tenant_id = current_setting('eais.tenant_id'::text, true))) WITH CHECK ((tenant_id = current_setting('eais.tenant_id'::text, true)));
DROP POLICY IF EXISTS tenant_isolation ON eais_load_records;
CREATE POLICY tenant_isolation ON eais_load_records AS PERMISSIVE FOR ALL TO public USING ((tenant_id = current_setting('eais.tenant_id'::text, true))) WITH CHECK ((tenant_id = current_setting('eais.tenant_id'::text, true)));
DROP POLICY IF EXISTS tenant_isolation ON eais_quarantine_records;
CREATE POLICY tenant_isolation ON eais_quarantine_records AS PERMISSIVE FOR ALL TO public USING ((tenant_id = current_setting('eais.tenant_id'::text, true))) WITH CHECK ((tenant_id = current_setting('eais.tenant_id'::text, true)));
DROP POLICY IF EXISTS tenant_isolation ON eais_report_history;
CREATE POLICY tenant_isolation ON eais_report_history AS PERMISSIVE FOR ALL TO public USING ((tenant_id = current_setting('eais.tenant_id'::text, true))) WITH CHECK ((tenant_id = current_setting('eais.tenant_id'::text, true)));
DROP POLICY IF EXISTS tenant_isolation ON eais_report_records;
CREATE POLICY tenant_isolation ON eais_report_records AS PERMISSIVE FOR ALL TO public USING ((tenant_id = current_setting('eais.tenant_id'::text, true))) WITH CHECK ((tenant_id = current_setting('eais.tenant_id'::text, true)));
DROP POLICY IF EXISTS tenant_isolation ON eais_report_versions;
CREATE POLICY tenant_isolation ON eais_report_versions AS PERMISSIVE FOR ALL TO public USING ((tenant_id = current_setting('eais.tenant_id'::text, true))) WITH CHECK ((tenant_id = current_setting('eais.tenant_id'::text, true)));
DROP POLICY IF EXISTS tenant_isolation ON eais_usage_records;
CREATE POLICY tenant_isolation ON eais_usage_records AS PERMISSIVE FOR ALL TO public USING ((tenant_id = current_setting('eais.tenant_id'::text, true))) WITH CHECK ((tenant_id = current_setting('eais.tenant_id'::text, true)));

-- Role Privileges (eais_app)
GRANT USAGE ON SCHEMA public TO eais_app;
REVOKE ALL ON TABLE eais_audit_log FROM PUBLIC;
REVOKE ALL ON TABLE eais_audit_log FROM eais_app;
GRANT INSERT ON TABLE eais_audit_log TO eais_app;
GRANT SELECT (action, at, caller_id, caller_roles, code_version, command_id, day, entity_scope, fingerprint, id, metric, outcome, pack_version, reason_code, subject_key, tenant_id, ticket_id, trace_id) ON TABLE eais_audit_log TO eais_app;
REVOKE ALL ON TABLE eais_discrepancy_tickets FROM PUBLIC;
REVOKE ALL ON TABLE eais_discrepancy_tickets FROM eais_app;
GRANT INSERT, SELECT ON TABLE eais_discrepancy_tickets TO eais_app;
GRANT UPDATE (status) ON TABLE eais_discrepancy_tickets TO eais_app;
REVOKE ALL ON TABLE eais_commands FROM PUBLIC;
REVOKE ALL ON TABLE eais_commands FROM eais_app;
GRANT INSERT, SELECT ON TABLE eais_commands TO eais_app;
REVOKE ALL ON TABLE eais_decision_records FROM PUBLIC;
REVOKE ALL ON TABLE eais_decision_records FROM eais_app;
GRANT INSERT, SELECT ON TABLE eais_decision_records TO eais_app;
REVOKE ALL ON TABLE eais_report_records FROM PUBLIC;
REVOKE ALL ON TABLE eais_report_records FROM eais_app;
GRANT INSERT, SELECT ON TABLE eais_report_records TO eais_app;
GRANT UPDATE (approx, attachments, channel, content_sha256, corrects, decided_at, decided_by, decision, detail, disposition, duplicate_of, entity, fingerprint, kind, metric, note, occurred_on, pack_version, raw, reason, recipient, reviewed_pairs, sender_id, sent_at, source_type, superseded_by, trace_id, value_number, value_unit, version) ON TABLE eais_report_records TO eais_app;
REVOKE ALL ON TABLE eais_delivery_ledger FROM PUBLIC;
REVOKE ALL ON TABLE eais_delivery_ledger FROM eais_app;
GRANT INSERT, SELECT ON TABLE eais_delivery_ledger TO eais_app;
REVOKE ALL ON TABLE eais_document_vectors FROM PUBLIC;
REVOKE ALL ON TABLE eais_document_vectors FROM eais_app;
GRANT DELETE, INSERT, SELECT ON TABLE eais_document_vectors TO eais_app;
REVOKE ALL ON TABLE eais_document_vectors_pgv FROM PUBLIC;
REVOKE ALL ON TABLE eais_document_vectors_pgv FROM eais_app;
GRANT DELETE, INSERT, SELECT ON TABLE eais_document_vectors_pgv TO eais_app;
REVOKE ALL ON TABLE eais_documents FROM PUBLIC;
REVOKE ALL ON TABLE eais_documents FROM eais_app;
GRANT DELETE, INSERT, SELECT ON TABLE eais_documents TO eais_app;
REVOKE ALL ON TABLE eais_agent_keys FROM PUBLIC;
REVOKE ALL ON TABLE eais_agent_keys FROM eais_app;
GRANT INSERT, SELECT, UPDATE ON TABLE eais_agent_keys TO eais_app;
REVOKE ALL ON TABLE eais_approvals FROM PUBLIC;
REVOKE ALL ON TABLE eais_approvals FROM eais_app;
GRANT INSERT, SELECT, UPDATE ON TABLE eais_approvals TO eais_app;
REVOKE ALL ON TABLE eais_async_jobs FROM PUBLIC;
REVOKE ALL ON TABLE eais_async_jobs FROM eais_app;
GRANT DELETE, INSERT, SELECT, UPDATE ON TABLE eais_async_jobs TO eais_app;
REVOKE ALL ON TABLE eais_audit_chain FROM PUBLIC;
REVOKE ALL ON TABLE eais_audit_chain FROM eais_app;
GRANT INSERT, SELECT ON TABLE eais_audit_chain TO eais_app;
REVOKE ALL ON TABLE eais_audit_logs FROM PUBLIC;
REVOKE ALL ON TABLE eais_audit_logs FROM eais_app;
GRANT INSERT, SELECT ON TABLE eais_audit_logs TO eais_app;
REVOKE ALL ON TABLE eais_block_events FROM PUBLIC;
REVOKE ALL ON TABLE eais_block_events FROM eais_app;
GRANT DELETE, INSERT, SELECT, UPDATE ON TABLE eais_block_events TO eais_app;
REVOKE ALL ON TABLE eais_byok_keys FROM PUBLIC;
REVOKE ALL ON TABLE eais_byok_keys FROM eais_app;
GRANT DELETE, INSERT, SELECT, UPDATE ON TABLE eais_byok_keys TO eais_app;
REVOKE ALL ON TABLE eais_config_drafts FROM PUBLIC;
REVOKE ALL ON TABLE eais_config_drafts FROM eais_app;
GRANT DELETE, INSERT, SELECT, UPDATE ON TABLE eais_config_drafts TO eais_app;
REVOKE ALL ON TABLE eais_config_versions FROM PUBLIC;
REVOKE ALL ON TABLE eais_config_versions FROM eais_app;
GRANT INSERT, SELECT, UPDATE ON TABLE eais_config_versions TO eais_app;
REVOKE ALL ON TABLE eais_consents FROM PUBLIC;
REVOKE ALL ON TABLE eais_consents FROM eais_app;
GRANT INSERT, SELECT ON TABLE eais_consents TO eais_app;
REVOKE ALL ON TABLE eais_conversation_history FROM PUBLIC;
REVOKE ALL ON TABLE eais_conversation_history FROM eais_app;
GRANT INSERT, SELECT ON TABLE eais_conversation_history TO eais_app;
REVOKE ALL ON TABLE eais_tenants FROM PUBLIC;
REVOKE ALL ON TABLE eais_tenants FROM eais_app;
GRANT SELECT ON TABLE eais_tenants TO eais_app;
REVOKE ALL ON TABLE eais_delegations FROM PUBLIC;
REVOKE ALL ON TABLE eais_delegations FROM eais_app;
GRANT INSERT, SELECT, UPDATE ON TABLE eais_delegations TO eais_app;
REVOKE ALL ON TABLE eais_ingest_jobs FROM PUBLIC;
REVOKE ALL ON TABLE eais_ingest_jobs FROM eais_app;
GRANT INSERT, SELECT, UPDATE ON TABLE eais_ingest_jobs TO eais_app;
REVOKE ALL ON TABLE eais_model_pricing FROM PUBLIC;
REVOKE ALL ON TABLE eais_model_pricing FROM eais_app;
GRANT DELETE, INSERT, SELECT, UPDATE ON TABLE eais_model_pricing TO eais_app;
REVOKE ALL ON TABLE eais_quota_usage FROM PUBLIC;
REVOKE ALL ON TABLE eais_quota_usage FROM eais_app;
GRANT INSERT, SELECT, UPDATE ON TABLE eais_quota_usage TO eais_app;
REVOKE ALL ON TABLE eais_rate_limits FROM PUBLIC;
REVOKE ALL ON TABLE eais_rate_limits FROM eais_app;
GRANT DELETE, INSERT, SELECT, UPDATE ON TABLE eais_rate_limits TO eais_app;
REVOKE ALL ON TABLE eais_room_contexts FROM PUBLIC;
REVOKE ALL ON TABLE eais_room_contexts FROM eais_app;
GRANT DELETE, INSERT, SELECT, UPDATE ON TABLE eais_room_contexts TO eais_app;
REVOKE ALL ON TABLE eais_subject_revocations FROM PUBLIC;
REVOKE ALL ON TABLE eais_subject_revocations FROM eais_app;
GRANT DELETE, INSERT, SELECT, UPDATE ON TABLE eais_subject_revocations TO eais_app;
REVOKE ALL ON TABLE eais_tenant_members FROM PUBLIC;
REVOKE ALL ON TABLE eais_tenant_members FROM eais_app;
GRANT DELETE, INSERT, SELECT, UPDATE ON TABLE eais_tenant_members TO eais_app;
REVOKE ALL ON TABLE eais_tool_templates FROM PUBLIC;
REVOKE ALL ON TABLE eais_tool_templates FROM eais_app;
GRANT DELETE, INSERT, SELECT, UPDATE ON TABLE eais_tool_templates TO eais_app;
REVOKE ALL ON TABLE eais_tenant_tool_bindings FROM PUBLIC;
REVOKE ALL ON TABLE eais_tenant_tool_bindings FROM eais_app;
GRANT DELETE, INSERT, SELECT, UPDATE ON TABLE eais_tenant_tool_bindings TO eais_app;
REVOKE ALL ON TABLE eais_tenant_wallets FROM PUBLIC;
REVOKE ALL ON TABLE eais_tenant_wallets FROM eais_app;
GRANT INSERT, SELECT, UPDATE ON TABLE eais_tenant_wallets TO eais_app;
REVOKE ALL ON TABLE eais_workflow_runs FROM PUBLIC;
REVOKE ALL ON TABLE eais_workflow_runs FROM eais_app;
GRANT DELETE, INSERT, SELECT, UPDATE ON TABLE eais_workflow_runs TO eais_app;
REVOKE ALL ON TABLE eais_entities FROM PUBLIC;
REVOKE ALL ON TABLE eais_entities FROM eais_app;
GRANT DELETE, INSERT, SELECT ON TABLE eais_entities TO eais_app;
REVOKE ALL ON TABLE eais_entity_aliases FROM PUBLIC;
REVOKE ALL ON TABLE eais_entity_aliases FROM eais_app;
GRANT DELETE, INSERT, SELECT ON TABLE eais_entity_aliases TO eais_app;
REVOKE ALL ON TABLE eais_facts FROM PUBLIC;
REVOKE ALL ON TABLE eais_facts FROM eais_app;
GRANT DELETE, INSERT, SELECT ON TABLE eais_facts TO eais_app;
REVOKE ALL ON TABLE eais_load_records FROM PUBLIC;
REVOKE ALL ON TABLE eais_load_records FROM eais_app;
GRANT INSERT, SELECT ON TABLE eais_load_records TO eais_app;
REVOKE ALL ON TABLE eais_quarantine_records FROM PUBLIC;
REVOKE ALL ON TABLE eais_quarantine_records FROM eais_app;
GRANT INSERT, SELECT ON TABLE eais_quarantine_records TO eais_app;
REVOKE ALL ON TABLE eais_report_history FROM PUBLIC;
REVOKE ALL ON TABLE eais_report_history FROM eais_app;
GRANT INSERT, SELECT ON TABLE eais_report_history TO eais_app;
REVOKE ALL ON TABLE eais_report_versions FROM PUBLIC;
REVOKE ALL ON TABLE eais_report_versions FROM eais_app;
GRANT INSERT, SELECT ON TABLE eais_report_versions TO eais_app;
REVOKE ALL ON TABLE eais_usage_records FROM PUBLIC;
REVOKE ALL ON TABLE eais_usage_records FROM eais_app;
GRANT INSERT, SELECT ON TABLE eais_usage_records TO eais_app;
GRANT USAGE, SELECT ON SEQUENCE eais_audit_log_id_seq TO eais_app;
GRANT USAGE, SELECT ON SEQUENCE eais_audit_chain_seq_seq TO eais_app;
GRANT USAGE, SELECT ON SEQUENCE eais_conversation_history_seq_seq TO eais_app;
GRANT USAGE, SELECT ON SEQUENCE eais_load_records_id_seq TO eais_app;

-- Idempotent self-healing guards for existing installations
ALTER TABLE eais_facts ADD COLUMN IF NOT EXISTS note text NOT NULL DEFAULT '';
ALTER TABLE eais_documents ADD COLUMN IF NOT EXISTS version integer NOT NULL DEFAULT 0;
ALTER TABLE eais_documents ADD COLUMN IF NOT EXISTS status text NOT NULL DEFAULT 'approved';
ALTER TABLE eais_documents ADD COLUMN IF NOT EXISTS effective_from text NOT NULL DEFAULT '';
ALTER TABLE eais_documents ADD COLUMN IF NOT EXISTS effective_to text NOT NULL DEFAULT '';
ALTER TABLE eais_documents ADD COLUMN IF NOT EXISTS scope text[] NOT NULL DEFAULT '{}'::text[];
ALTER TABLE eais_documents ADD COLUMN IF NOT EXISTS hold text NOT NULL DEFAULT '';
DO $$
DECLARE
    tbl text;
    cname text;
BEGIN
    FOREACH tbl IN ARRAY ARRAY[
        'eais_decision_records','eais_document_vectors','eais_documents','eais_entities',
        'eais_entity_aliases','eais_facts','eais_quarantine_records','eais_usage_records'
    ] LOOP
        cname := tbl || '_tenant_khong_rong';
        IF NOT EXISTS (
            SELECT 1 FROM pg_constraint
            WHERE conrelid = format('%I.%I', current_schema(), tbl)::regclass
              AND contype = 'c'
              AND (conname = cname OR pg_get_constraintdef(oid) LIKE '%tenant_id <> ''''%')
        ) THEN
            EXECUTE format('ALTER TABLE %I.%I ADD CONSTRAINT %I CHECK (tenant_id <> '''')', current_schema(), tbl, cname);
        END IF;
    END LOOP;
END $$;

CREATE TABLE IF NOT EXISTS eais_sql_packs (
    tenant_id    text NOT NULL CHECK (tenant_id <> ''),
    workspace_id text NOT NULL DEFAULT 'default',
    pack         jsonb NOT NULL,
    updated_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, workspace_id)
);

CREATE TABLE IF NOT EXISTS eais_sql_templates (
    tenant_id    text NOT NULL CHECK (tenant_id <> ''),
    workspace_id text NOT NULL DEFAULT 'default',
    template_id  text NOT NULL CHECK (template_id <> ''),
    template     jsonb NOT NULL,
    updated_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, workspace_id, template_id)
);

CREATE TABLE IF NOT EXISTS eais_sql_sessions (
    tenant_id    text NOT NULL CHECK (tenant_id <> ''),
    workspace_id text NOT NULL DEFAULT 'default',
    session_id   text NOT NULL CHECK (session_id <> ''),
    state        jsonb NOT NULL,
    updated_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, workspace_id, session_id)
);

ALTER TABLE eais_sql_packs ENABLE ROW LEVEL SECURITY;
ALTER TABLE eais_sql_packs FORCE ROW LEVEL SECURITY;
ALTER TABLE eais_sql_templates ENABLE ROW LEVEL SECURITY;
ALTER TABLE eais_sql_templates FORCE ROW LEVEL SECURITY;
ALTER TABLE eais_sql_sessions ENABLE ROW LEVEL SECURITY;
ALTER TABLE eais_sql_sessions FORCE ROW LEVEL SECURITY;

DO $$
DECLARE
    tbl text;
BEGIN
    FOREACH tbl IN ARRAY ARRAY['eais_sql_packs', 'eais_sql_templates', 'eais_sql_sessions'] LOOP
        IF NOT EXISTS (
            SELECT 1 FROM pg_policies
            WHERE schemaname = current_schema() AND tablename = tbl AND policyname = 'tenant_isolation'
        ) THEN
            EXECUTE format(
                'CREATE POLICY tenant_isolation ON %I AS PERMISSIVE FOR ALL TO public USING ((tenant_id = current_setting(''eais.tenant_id''::text, true))) WITH CHECK ((tenant_id = current_setting(''eais.tenant_id''::text, true)))',
                tbl
            );
        END IF;
        IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'eais_app') THEN
            EXECUTE format('REVOKE ALL ON TABLE %I FROM eais_app', tbl);
            EXECUTE format('GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE %I TO eais_app', tbl);
        END IF;
    END LOOP;
END $$;

CREATE TABLE IF NOT EXISTS eais_org_units (
    tenant_id          text NOT NULL CHECK (tenant_id <> ''),
    unit_id            text NOT NULL CHECK (unit_id <> ''),
    name               text NOT NULL CHECK (name <> ''),
    parent_id          text NOT NULL DEFAULT '',
    materialized_path  text NOT NULL CHECK (materialized_path LIKE '/%/'),
    subordinate_access text NOT NULL DEFAULT 'READ' CHECK (subordinate_access IN ('NONE', 'READ', 'EDIT', 'FULL')),
    updated_by         text NOT NULL DEFAULT '',
    updated_at         timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, unit_id)
);

CREATE INDEX IF NOT EXISTS idx_eais_org_units_path
    ON eais_org_units (tenant_id, materialized_path text_pattern_ops);

CREATE TABLE IF NOT EXISTS eais_resource_shares (
    tenant_id     text NOT NULL CHECK (tenant_id <> ''),
    share_id      text NOT NULL CHECK (share_id <> ''),
    resource_type text NOT NULL CHECK (resource_type IN ('document', 'workspace', 'report')),
    resource_id   text NOT NULL CHECK (resource_id <> ''),
    grantee_sub   text NOT NULL CHECK (grantee_sub <> ''),
    access_level  text NOT NULL DEFAULT 'READ' CHECK (access_level IN ('READ', 'EDIT', 'FULL')),
    expires_at    timestamptz,
    granted_by    text NOT NULL CHECK (granted_by <> ''),
    reason        text NOT NULL DEFAULT '',
    created_at    timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, share_id)
);

CREATE INDEX IF NOT EXISTS idx_eais_resource_shares_lookup
    ON eais_resource_shares (tenant_id, grantee_sub, resource_type, resource_id);

ALTER TABLE eais_tenant_members
    ADD COLUMN IF NOT EXISTS org_unit_path text NOT NULL DEFAULT '';

ALTER TABLE eais_org_units ENABLE ROW LEVEL SECURITY;
ALTER TABLE eais_org_units FORCE ROW LEVEL SECURITY;
ALTER TABLE eais_resource_shares ENABLE ROW LEVEL SECURITY;
ALTER TABLE eais_resource_shares FORCE ROW LEVEL SECURITY;

DO $$
DECLARE
    tbl text;
BEGIN
    FOREACH tbl IN ARRAY ARRAY['eais_org_units', 'eais_resource_shares'] LOOP
        IF NOT EXISTS (
            SELECT 1 FROM pg_policies
            WHERE schemaname = current_schema() AND tablename = tbl AND policyname = 'tenant_isolation'
        ) THEN
            EXECUTE format(
                'CREATE POLICY tenant_isolation ON %I AS PERMISSIVE FOR ALL TO public USING ((tenant_id = current_setting(''eais.tenant_id''::text, true))) WITH CHECK ((tenant_id = current_setting(''eais.tenant_id''::text, true)))',
                tbl
            );
        END IF;
        IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'eais_app') THEN
            EXECUTE format('REVOKE ALL ON TABLE %I FROM eais_app', tbl);
            EXECUTE format('GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE %I TO eais_app', tbl);
        END IF;
    END LOOP;
END $$;

CREATE TABLE IF NOT EXISTS eais_workspaces (
    tenant_id        text NOT NULL CHECK (tenant_id <> ''),
    workspace_id     text NOT NULL CHECK (workspace_id <> ''),
    name             text NOT NULL CHECK (name <> ''),
    description      text NOT NULL DEFAULT '',
    owner_org_path   text NOT NULL DEFAULT '',
    owner_role_level integer NOT NULL DEFAULT 10,
    status           text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'archived')),
    created_by       text NOT NULL CHECK (created_by <> ''),
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, workspace_id)
);

CREATE INDEX IF NOT EXISTS idx_eais_workspaces_org_path
    ON eais_workspaces (tenant_id, owner_org_path text_pattern_ops);

CREATE INDEX IF NOT EXISTS idx_eais_workspaces_status
    ON eais_workspaces (tenant_id, status);

CREATE TABLE IF NOT EXISTS eais_workspace_members (
    tenant_id     text NOT NULL CHECK (tenant_id <> ''),
    workspace_id  text NOT NULL CHECK (workspace_id <> ''),
    sso_sub       text NOT NULL CHECK (sso_sub <> ''),
    roles         jsonb NOT NULL DEFAULT '[]'::jsonb,
    role_level    integer NOT NULL DEFAULT 10,
    crud_rights   jsonb NOT NULL DEFAULT '["read"]'::jsonb,
    entity_scope  text NOT NULL DEFAULT '',
    org_unit_path text NOT NULL DEFAULT '',
    status        text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'suspended')),
    updated_by    text NOT NULL DEFAULT '',
    updated_at    timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, workspace_id, sso_sub),
    FOREIGN KEY (tenant_id, workspace_id)
        REFERENCES eais_workspaces (tenant_id, workspace_id)
        ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_eais_workspace_members_sub
    ON eais_workspace_members (tenant_id, sso_sub, status);

ALTER TABLE eais_workspaces ENABLE ROW LEVEL SECURITY;
ALTER TABLE eais_workspaces FORCE ROW LEVEL SECURITY;
ALTER TABLE eais_workspace_members ENABLE ROW LEVEL SECURITY;
ALTER TABLE eais_workspace_members FORCE ROW LEVEL SECURITY;

DO $$
DECLARE
    tbl text;
BEGIN
    FOREACH tbl IN ARRAY ARRAY['eais_workspaces', 'eais_workspace_members'] LOOP
        IF NOT EXISTS (
            SELECT 1 FROM pg_policies
            WHERE schemaname = current_schema() AND tablename = tbl AND policyname = 'tenant_isolation'
        ) THEN
            EXECUTE format(
                'CREATE POLICY tenant_isolation ON %I AS PERMISSIVE FOR ALL TO public USING ((tenant_id = current_setting(''eais.tenant_id''::text, true))) WITH CHECK ((tenant_id = current_setting(''eais.tenant_id''::text, true)))',
                tbl
            );
        END IF;
        IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'eais_app') THEN
            EXECUTE format('REVOKE ALL ON TABLE %I FROM eais_app', tbl);
            EXECUTE format('GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE %I TO eais_app', tbl);
        END IF;
    END LOOP;
END $$;

CREATE TABLE IF NOT EXISTS eais_agents (
    tenant_id        text NOT NULL CHECK (tenant_id <> ''),
    workspace_id     text NOT NULL CHECK (workspace_id <> ''),
    agent_id         text NOT NULL CHECK (agent_id <> ''),
    name             text NOT NULL CHECK (name <> ''),
    description      text NOT NULL DEFAULT '',
    agent_type       text NOT NULL CHECK (agent_type IN ('rag_chatbot', 'db_analyst')),
    system_prompt    text NOT NULL DEFAULT '',
    harness_config   jsonb NOT NULL DEFAULT '{"model_tier":"auto","max_rows":100,"timeout_ms":10000,"require_approval_for":["create","update","delete"]}'::jsonb,
    crud_rights      jsonb NOT NULL DEFAULT '["read"]'::jsonb,
    status           text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'active', 'paused', 'archived')),
    owner_sub        text NOT NULL CHECK (owner_sub <> ''),
    owner_role_level integer NOT NULL DEFAULT 10,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, workspace_id, agent_id),
    FOREIGN KEY (tenant_id, workspace_id)
        REFERENCES eais_workspaces (tenant_id, workspace_id)
        ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_eais_agents_ws_type
    ON eais_agents (tenant_id, workspace_id, agent_type, status);

CREATE INDEX IF NOT EXISTS idx_eais_agents_owner
    ON eais_agents (tenant_id, workspace_id, owner_sub, status);

ALTER TABLE eais_agents ENABLE ROW LEVEL SECURITY;
ALTER TABLE eais_agents FORCE ROW LEVEL SECURITY;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_policies
        WHERE schemaname = current_schema() AND tablename = 'eais_agents' AND policyname = 'tenant_isolation'
    ) THEN
        CREATE POLICY tenant_isolation ON eais_agents AS PERMISSIVE FOR ALL TO public
            USING ((tenant_id = current_setting('eais.tenant_id'::text, true)))
            WITH CHECK ((tenant_id = current_setting('eais.tenant_id'::text, true)));
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'eais_app') THEN
        REVOKE ALL ON TABLE eais_agents FROM eais_app;
        GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE eais_agents TO eais_app;
    END IF;
END $$;

CREATE TABLE IF NOT EXISTS eais_data_sources (
    tenant_id        text NOT NULL CHECK (tenant_id <> ''),
    workspace_id     text NOT NULL CHECK (workspace_id <> ''),
    agent_id         text NOT NULL CHECK (agent_id <> ''),
    source_id        text NOT NULL CHECK (source_id <> ''),
    name             text NOT NULL CHECK (name <> ''),
    source_type      text NOT NULL CHECK (source_type IN ('file', 'url', 'database')),
    engine           text NOT NULL DEFAULT '',
    config           jsonb NOT NULL DEFAULT '{}'::jsonb,
    encrypted_secret text NOT NULL DEFAULT '',
    has_secret       boolean NOT NULL DEFAULT false,
    status           text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
    created_by       text NOT NULL CHECK (created_by <> ''),
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, workspace_id, agent_id, source_id),
    FOREIGN KEY (tenant_id, workspace_id, agent_id)
        REFERENCES eais_agents (tenant_id, workspace_id, agent_id)
        ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_eais_data_sources_agent
    ON eais_data_sources (tenant_id, workspace_id, agent_id, source_type, status);

CREATE INDEX IF NOT EXISTS idx_eais_data_sources_type
    ON eais_data_sources (tenant_id, workspace_id, source_type, status);

ALTER TABLE eais_data_sources ENABLE ROW LEVEL SECURITY;
ALTER TABLE eais_data_sources FORCE ROW LEVEL SECURITY;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_policies
        WHERE schemaname = current_schema() AND tablename = 'eais_data_sources' AND policyname = 'tenant_isolation'
    ) THEN
        CREATE POLICY tenant_isolation ON eais_data_sources AS PERMISSIVE FOR ALL TO public
            USING ((tenant_id = current_setting('eais.tenant_id'::text, true)))
            WITH CHECK ((tenant_id = current_setting('eais.tenant_id'::text, true)));
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'eais_app') THEN
        REVOKE ALL ON TABLE eais_data_sources FROM eais_app;
        GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE eais_data_sources TO eais_app;
    END IF;
END $$;

ALTER TABLE eais_agent_keys
    ADD COLUMN IF NOT EXISTS workspace_id text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS agent_id     text NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS idx_eais_agent_keys_ws_agent
    ON eais_agent_keys (tenant_id, workspace_id, agent_id)
    WHERE agent_id <> '';

DROP FUNCTION IF EXISTS public.eais_lookup_agent_key(text);
CREATE OR REPLACE FUNCTION public.eais_lookup_agent_key(p_key_hash text)
 RETURNS TABLE(id text, tenant_id text, workspace_id text, agent_id text, owner_sub text, name text, scopes jsonb)
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public'
AS $function$
BEGIN
  RETURN QUERY
  SELECT k.id, k.tenant_id, COALESCE(k.workspace_id, ''), COALESCE(k.agent_id, ''), k.owner_sub, k.name, k.scopes
  FROM public.eais_agent_keys k
  WHERE k.key_hash = p_key_hash
    AND k.revoked_at IS NULL
  LIMIT 1;
END;
$function$;
REVOKE ALL ON FUNCTION public.eais_lookup_agent_key(p_key_hash text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.eais_lookup_agent_key(p_key_hash text) TO eais_app;
