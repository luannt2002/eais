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
