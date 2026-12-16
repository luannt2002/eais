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
