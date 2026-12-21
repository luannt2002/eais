CREATE TABLE IF NOT EXISTS public.eais_working_briefs (
    tenant_id text NOT NULL,
    workspace_id text NOT NULL DEFAULT '',
    user_id text NOT NULL,
    slots jsonb NOT NULL DEFAULT '{}'::jsonb,
    conflicts jsonb NOT NULL DEFAULT '{}'::jsonb,
    result_refs jsonb NOT NULL DEFAULT '[]'::jsonb,
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT eais_working_briefs_pkey PRIMARY KEY (tenant_id, workspace_id, user_id),
    CONSTRAINT eais_working_briefs_tenant_check CHECK (tenant_id <> ''),
    CONSTRAINT eais_working_briefs_user_check CHECK (user_id <> ''),
    CONSTRAINT eais_working_briefs_size_check CHECK (pg_column_size(slots) < 65536 AND pg_column_size(conflicts) < 16384)
);

CREATE TABLE IF NOT EXISTS public.eais_confirm_tokens (
    tenant_id text NOT NULL,
    nonce text NOT NULL,
    user_id text NOT NULL,
    action text NOT NULL,
    expires_at timestamptz NOT NULL,
    used_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT eais_confirm_tokens_pkey PRIMARY KEY (tenant_id, nonce),
    CONSTRAINT eais_confirm_tokens_tenant_check CHECK (tenant_id <> ''),
    CONSTRAINT eais_confirm_tokens_action_check CHECK (action <> '')
);

CREATE INDEX IF NOT EXISTS idx_eais_confirm_tokens_expiry
    ON public.eais_confirm_tokens USING btree (expires_at);

ALTER TABLE public.eais_working_briefs ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.eais_working_briefs FORCE ROW LEVEL SECURITY;
ALTER TABLE public.eais_confirm_tokens ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.eais_confirm_tokens FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS tenant_isolation ON public.eais_working_briefs;
CREATE POLICY tenant_isolation ON public.eais_working_briefs AS PERMISSIVE FOR ALL TO public
    USING ((tenant_id = current_setting('eais.tenant_id'::text, true)))
    WITH CHECK ((tenant_id = current_setting('eais.tenant_id'::text, true)));

DROP POLICY IF EXISTS tenant_isolation ON public.eais_confirm_tokens;
CREATE POLICY tenant_isolation ON public.eais_confirm_tokens AS PERMISSIVE FOR ALL TO public
    USING ((tenant_id = current_setting('eais.tenant_id'::text, true)))
    WITH CHECK ((tenant_id = current_setting('eais.tenant_id'::text, true)));

GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE public.eais_working_briefs TO eais_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE public.eais_confirm_tokens TO eais_app;
