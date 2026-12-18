-- EAIS Initial Bootstrap Seed (Idempotent — safe to run on a brand-new database)
-- Seeds strictly the minimum required bootstrap rows (active default tenant, initial admin membership, default pricing).
-- Workspaces and Bots are created explicitly by users via Flow 1 & Flow 2 (zero hardcoded default workspace).

INSERT INTO eais_tenants (tenant_id, status, current_pack_version, current_prompt_version)
VALUES ('default', 'active', '', '')
ON CONFLICT (tenant_id) DO NOTHING;

INSERT INTO eais_tenant_members (tenant_id, sso_sub, workspace_id, roles, entity_scope, org_unit_path, status, updated_by)
VALUES (
    'default',
    'u-admin-01',
    'default',
    '["admin","approver","auditor","director"]'::jsonb,
    '*',
    '',
    'active',
    'system:seed'
)
ON CONFLICT (tenant_id, sso_sub) DO NOTHING;

INSERT INTO eais_model_pricing (model_id, input_per_1m_usd, output_per_1m_usd, cache_read_per_1m_usd, fx_vnd_usd)
VALUES ('default', 0.0, 0.0, 0.0, 25500)
ON CONFLICT (model_id) DO NOTHING;
