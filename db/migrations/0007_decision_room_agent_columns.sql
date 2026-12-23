ALTER TABLE public.eais_decision_records
    ADD COLUMN IF NOT EXISTS workspace_id text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS agent_id text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS conversation_id text NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS idx_eais_decision_records_agent_room
    ON public.eais_decision_records USING btree (tenant_id, workspace_id, agent_id, conversation_id, recorded_at DESC);
