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
