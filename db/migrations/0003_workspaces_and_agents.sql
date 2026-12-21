CREATE TABLE IF NOT EXISTS eais_workspaces (
    tenant_id   text NOT NULL,
    workspace_id text NOT NULL,
    name        text NOT NULL,
    description text NOT NULL DEFAULT ''::text,
    status      text NOT NULL DEFAULT 'active'::text,
    created_by  text NOT NULL,
    created_at  timestamp with time zone NOT NULL DEFAULT now(),
    updated_at  timestamp with time zone NOT NULL DEFAULT now(),
    CONSTRAINT eais_workspaces_pkey PRIMARY KEY (tenant_id, workspace_id),
    CONSTRAINT eais_workspaces_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES eais_tenants(tenant_id) ON DELETE CASCADE,
    CONSTRAINT eais_workspaces_workspace_id_check CHECK (workspace_id <> ''::text),
    CONSTRAINT eais_workspaces_name_check CHECK (name <> ''::text),
    CONSTRAINT eais_workspaces_status_check CHECK (status = ANY (ARRAY['active'::text, 'suspended'::text, 'archived'::text]))
);

CREATE TABLE IF NOT EXISTS eais_workspace_members (
    tenant_id    text NOT NULL,
    workspace_id text NOT NULL,
    subject      text NOT NULL,
    role         text NOT NULL,
    crud_ceiling jsonb NOT NULL DEFAULT '{"create": false, "read": true, "update": false, "delete": false, "export": false}'::jsonb,
    status       text NOT NULL DEFAULT 'active'::text,
    created_at   timestamp with time zone NOT NULL DEFAULT now(),
    updated_at   timestamp with time zone NOT NULL DEFAULT now(),
    CONSTRAINT eais_workspace_members_pkey PRIMARY KEY (tenant_id, workspace_id, subject),
    CONSTRAINT eais_workspace_members_workspace_fkey FOREIGN KEY (tenant_id, workspace_id) REFERENCES eais_workspaces(tenant_id, workspace_id) ON DELETE CASCADE,
    CONSTRAINT eais_workspace_members_subject_check CHECK (subject <> ''::text),
    CONSTRAINT eais_workspace_members_role_check CHECK (role <> ''::text),
    CONSTRAINT eais_workspace_members_status_check CHECK (status = ANY (ARRAY['active'::text, 'suspended'::text]))
);

CREATE TABLE IF NOT EXISTS eais_data_sources (
    tenant_id      text NOT NULL,
    workspace_id   text NOT NULL,
    data_source_id text NOT NULL,
    name           text NOT NULL,
    kind           text NOT NULL,
    engine         text NOT NULL DEFAULT ''::text,
    config         jsonb NOT NULL DEFAULT '{}'::jsonb,
    status         text NOT NULL DEFAULT 'active'::text,
    created_by     text NOT NULL,
    created_at     timestamp with time zone NOT NULL DEFAULT now(),
    updated_at     timestamp with time zone NOT NULL DEFAULT now(),
    CONSTRAINT eais_data_sources_pkey PRIMARY KEY (tenant_id, workspace_id, data_source_id),
    CONSTRAINT eais_data_sources_workspace_fkey FOREIGN KEY (tenant_id, workspace_id) REFERENCES eais_workspaces(tenant_id, workspace_id) ON DELETE CASCADE,
    CONSTRAINT eais_data_sources_id_check CHECK (data_source_id <> ''::text),
    CONSTRAINT eais_data_sources_name_check CHECK (name <> ''::text),
    CONSTRAINT eais_data_sources_kind_check CHECK (kind = ANY (ARRAY['file'::text, 'url'::text, 'database'::text, 'api'::text])),
    CONSTRAINT eais_data_sources_engine_check CHECK (engine = ''::text OR engine = ANY (ARRAY['postgres'::text, 'mysql'::text, 'mongodb'::text])),
    CONSTRAINT eais_data_sources_status_check CHECK (status = ANY (ARRAY['active'::text, 'disabled'::text]))
);

CREATE TABLE IF NOT EXISTS eais_agents (
    tenant_id       text NOT NULL,
    workspace_id    text NOT NULL,
    agent_id        text NOT NULL,
    owner_sub       text NOT NULL,
    name            text NOT NULL,
    description     text NOT NULL DEFAULT ''::text,
    system_prompt   text NOT NULL DEFAULT ''::text,
    harness_config  jsonb NOT NULL DEFAULT '{}'::jsonb,
    crud_policy     jsonb NOT NULL DEFAULT '{"create": false, "read": true, "update": false, "delete": false, "export": false, "require_four_eyes": true}'::jsonb,
    data_source_ids jsonb NOT NULL DEFAULT '[]'::jsonb,
    status          text NOT NULL DEFAULT 'active'::text,
    created_at      timestamp with time zone NOT NULL DEFAULT now(),
    updated_at      timestamp with time zone NOT NULL DEFAULT now(),
    CONSTRAINT eais_agents_pkey PRIMARY KEY (tenant_id, workspace_id, agent_id),
    CONSTRAINT eais_agents_workspace_fkey FOREIGN KEY (tenant_id, workspace_id) REFERENCES eais_workspaces(tenant_id, workspace_id) ON DELETE CASCADE,
    CONSTRAINT eais_agents_id_check CHECK (agent_id <> ''::text),
    CONSTRAINT eais_agents_owner_check CHECK (owner_sub <> ''::text),
    CONSTRAINT eais_agents_name_check CHECK (name <> ''::text),
    CONSTRAINT eais_agents_status_check CHECK (status = ANY (ARRAY['active'::text, 'suspended'::text, 'archived'::text]))
);

CREATE INDEX IF NOT EXISTS idx_eais_workspaces_status
    ON public.eais_workspaces USING btree (tenant_id, status);

DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = current_schema() AND table_name = 'eais_workspace_members' AND column_name = 'sso_sub'
    ) THEN
        EXECUTE 'CREATE INDEX IF NOT EXISTS idx_eais_workspace_members_sub ON public.eais_workspace_members USING btree (tenant_id, sso_sub, status)';
    ELSIF EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = current_schema() AND table_name = 'eais_workspace_members' AND column_name = 'subject'
    ) THEN
        EXECUTE 'CREATE INDEX IF NOT EXISTS idx_eais_workspace_members_subject ON public.eais_workspace_members USING btree (tenant_id, subject, status)';
    END IF;

    IF EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = current_schema() AND table_name = 'eais_data_sources' AND column_name = 'source_type'
    ) THEN
        EXECUTE 'CREATE INDEX IF NOT EXISTS idx_eais_data_sources_type ON public.eais_data_sources USING btree (tenant_id, workspace_id, source_type, status)';
    ELSIF EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = current_schema() AND table_name = 'eais_data_sources' AND column_name = 'kind'
    ) THEN
        EXECUTE 'CREATE INDEX IF NOT EXISTS idx_eais_data_sources_kind ON public.eais_data_sources USING btree (tenant_id, workspace_id, kind, status)';
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_eais_agents_owner
    ON public.eais_agents USING btree (tenant_id, workspace_id, owner_sub, status);

ALTER TABLE eais_workspaces ENABLE ROW LEVEL SECURITY;
ALTER TABLE eais_workspaces FORCE ROW LEVEL SECURITY;
ALTER TABLE eais_workspace_members ENABLE ROW LEVEL SECURITY;
ALTER TABLE eais_workspace_members FORCE ROW LEVEL SECURITY;
ALTER TABLE eais_data_sources ENABLE ROW LEVEL SECURITY;
ALTER TABLE eais_data_sources FORCE ROW LEVEL SECURITY;
ALTER TABLE eais_agents ENABLE ROW LEVEL SECURITY;
ALTER TABLE eais_agents FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS tenant_isolation ON eais_workspaces;
CREATE POLICY tenant_isolation ON eais_workspaces AS PERMISSIVE FOR ALL TO public
    USING ((tenant_id = current_setting('eais.tenant_id'::text, true)))
    WITH CHECK ((tenant_id = current_setting('eais.tenant_id'::text, true)));

DROP POLICY IF EXISTS tenant_isolation ON eais_workspace_members;
CREATE POLICY tenant_isolation ON eais_workspace_members AS PERMISSIVE FOR ALL TO public
    USING ((tenant_id = current_setting('eais.tenant_id'::text, true)))
    WITH CHECK ((tenant_id = current_setting('eais.tenant_id'::text, true)));

DROP POLICY IF EXISTS tenant_isolation ON eais_data_sources;
CREATE POLICY tenant_isolation ON eais_data_sources AS PERMISSIVE FOR ALL TO public
    USING ((tenant_id = current_setting('eais.tenant_id'::text, true)))
    WITH CHECK ((tenant_id = current_setting('eais.tenant_id'::text, true)));

DROP POLICY IF EXISTS tenant_isolation ON eais_agents;
CREATE POLICY tenant_isolation ON eais_agents AS PERMISSIVE FOR ALL TO public
    USING ((tenant_id = current_setting('eais.tenant_id'::text, true)))
    WITH CHECK ((tenant_id = current_setting('eais.tenant_id'::text, true)));
