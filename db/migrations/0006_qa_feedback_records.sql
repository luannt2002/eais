CREATE TABLE IF NOT EXISTS public.eais_qa_feedback (
    tenant_id text NOT NULL,
    feedback_id text NOT NULL,
    workspace_id text NOT NULL,
    agent_id text NOT NULL,
    trace_id text NOT NULL DEFAULT '',
    conversation_id text NOT NULL DEFAULT '',
    question text NOT NULL DEFAULT '',
    answer text NOT NULL DEFAULT '',
    outcome text NOT NULL DEFAULT '',
    verdict text NOT NULL DEFAULT 'issue',
    category text NOT NULL DEFAULT 'wrong_answer',
    severity text NOT NULL DEFAULT 'P2',
    comment text NOT NULL,
    status text NOT NULL DEFAULT 'open',
    handler_note text NOT NULL DEFAULT '',
    created_by text NOT NULL DEFAULT '',
    updated_by text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT eais_qa_feedback_pkey PRIMARY KEY (tenant_id, feedback_id),
    CONSTRAINT eais_qa_feedback_tenant_check CHECK (tenant_id <> ''),
    CONSTRAINT eais_qa_feedback_id_check CHECK (feedback_id <> ''),
    CONSTRAINT eais_qa_feedback_comment_check CHECK (comment <> ''),
    CONSTRAINT eais_qa_feedback_verdict_check CHECK (verdict IN ('pass', 'issue', 'suggestion')),
    CONSTRAINT eais_qa_feedback_severity_check CHECK (severity IN ('P0', 'P1', 'P2', 'P3')),
    CONSTRAINT eais_qa_feedback_status_check CHECK (status IN ('open', 'in_progress', 'fixed', 'wont_fix'))
);

CREATE INDEX IF NOT EXISTS idx_eais_qa_feedback_scope
    ON public.eais_qa_feedback USING btree (tenant_id, workspace_id, agent_id, created_at DESC);

ALTER TABLE public.eais_qa_feedback ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.eais_qa_feedback FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS tenant_isolation ON public.eais_qa_feedback;
CREATE POLICY tenant_isolation ON public.eais_qa_feedback AS PERMISSIVE FOR ALL TO public
    USING ((tenant_id = current_setting('eais.tenant_id'::text, true)))
    WITH CHECK ((tenant_id = current_setting('eais.tenant_id'::text, true)));

GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE public.eais_qa_feedback TO eais_app;
