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
