CREATE TABLE IF NOT EXISTS public.eais_sheetops_assets (
    tenant_id text NOT NULL,
    asset_kind text NOT NULL,
    asset_name text NOT NULL,
    content_json jsonb,
    content_bytes bytea,
    updated_by text NOT NULL DEFAULT '',
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT eais_sheetops_assets_pkey PRIMARY KEY (tenant_id, asset_kind, asset_name),
    CONSTRAINT eais_sheetops_assets_tenant_check CHECK (tenant_id <> ''),
    CONSTRAINT eais_sheetops_assets_kind_check CHECK (asset_kind IN ('config', 'master_data', 'rule', 'template', 'harness', 'workbook')),
    CONSTRAINT eais_sheetops_assets_name_check CHECK (asset_name <> '')
);

CREATE INDEX IF NOT EXISTS idx_eais_sheetops_assets_kind
    ON public.eais_sheetops_assets USING btree (tenant_id, asset_kind, asset_name);

ALTER TABLE public.eais_sheetops_assets ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.eais_sheetops_assets FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS tenant_isolation ON public.eais_sheetops_assets;
CREATE POLICY tenant_isolation ON public.eais_sheetops_assets AS PERMISSIVE FOR ALL TO public
    USING ((tenant_id = current_setting('eais.tenant_id'::text, true)))
    WITH CHECK ((tenant_id = current_setting('eais.tenant_id'::text, true)));

GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE public.eais_sheetops_assets TO eais_app;
