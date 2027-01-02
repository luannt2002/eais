CREATE TABLE IF NOT EXISTS public.eais_sheetops_runs (
    id text NOT NULL,
    tenant_id text NOT NULL,
    user_id text NOT NULL DEFAULT '',
    action text NOT NULL,
    source_name text NOT NULL DEFAULT '',
    file_sha256 text NOT NULL DEFAULT '',
    ok boolean NOT NULL DEFAULT true,
    error_count integer NOT NULL DEFAULT 0,
    warning_count integer NOT NULL DEFAULT 0,
    summary_json jsonb,
    status text NOT NULL DEFAULT 'done',
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT eais_sheetops_runs_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT eais_sheetops_runs_tenant_check CHECK (tenant_id <> ''),
    CONSTRAINT eais_sheetops_runs_action_check CHECK (action IN ('audit', 'diff', 'merge', 'aggregate', 'solve', 'autofix')),
    CONSTRAINT eais_sheetops_runs_status_check CHECK (status IN ('done', 'waiting_fix', 'resubmitted', 'approved'))
);

CREATE INDEX IF NOT EXISTS idx_eais_sheetops_runs_tenant_created
    ON public.eais_sheetops_runs USING btree (tenant_id, created_at DESC);

ALTER TABLE public.eais_sheetops_runs ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.eais_sheetops_runs FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS tenant_isolation ON public.eais_sheetops_runs;
CREATE POLICY tenant_isolation ON public.eais_sheetops_runs AS PERMISSIVE FOR ALL TO public
    USING ((tenant_id = current_setting('eais.tenant_id'::text, true)))
    WITH CHECK ((tenant_id = current_setting('eais.tenant_id'::text, true)));

GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE public.eais_sheetops_runs TO eais_app;

CREATE TABLE IF NOT EXISTS public.eais_sheetops_scenarios (
    id text NOT NULL,
    tenant_id text NOT NULL,
    label text NOT NULL,
    mode text NOT NULL,
    payload_json jsonb NOT NULL,
    result_json jsonb NOT NULL,
    status text NOT NULL DEFAULT 'draft',
    updated_by text NOT NULL DEFAULT '',
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT eais_sheetops_scenarios_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT eais_sheetops_scenarios_tenant_check CHECK (tenant_id <> ''),
    CONSTRAINT eais_sheetops_scenarios_mode_check CHECK (mode IN ('locked_balance', 'reverse_allocation')),
    CONSTRAINT eais_sheetops_scenarios_status_check CHECK (status IN ('draft', 'submitted', 'approved'))
);

CREATE INDEX IF NOT EXISTS idx_eais_sheetops_scenarios_tenant_updated
    ON public.eais_sheetops_scenarios USING btree (tenant_id, updated_at DESC);

ALTER TABLE public.eais_sheetops_scenarios ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.eais_sheetops_scenarios FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS tenant_isolation ON public.eais_sheetops_scenarios;
CREATE POLICY tenant_isolation ON public.eais_sheetops_scenarios AS PERMISSIVE FOR ALL TO public
    USING ((tenant_id = current_setting('eais.tenant_id'::text, true)))
    WITH CHECK ((tenant_id = current_setting('eais.tenant_id'::text, true)));

GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE public.eais_sheetops_scenarios TO eais_app;
