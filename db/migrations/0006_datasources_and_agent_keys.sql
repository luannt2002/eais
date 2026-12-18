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
