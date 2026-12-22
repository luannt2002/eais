-- EAIS Initial Bootstrap Seed (Idempotent — safe to run on a brand-new database)
-- Seeds strictly the minimum required bootstrap rows so `eais serve` boots cleanly from a blank DB:
--   1) Active bootstrap tenant ('default')
--   2) Minimal valid DB-First tenant pack_files bundle in eais_config_versions
--   3) Initial bootstrap admin membership ('u-admin-01') matching scripts/dev/init-auth.sh
--   4) Default model pricing fallback row
-- Workspaces and Bots are created explicitly by users via Flow 1 & Flow 2 (zero hardcoded default workspace).

INSERT INTO eais_tenants (tenant_id, status, current_pack_version, current_prompt_version)
VALUES ('default', 'active', 'init-v1', 'init-v1')
ON CONFLICT (tenant_id) DO NOTHING;

INSERT INTO eais_config_versions (
    tenant_id,
    version,
    source,
    bundle,
    idempotency_key,
    published_by,
    reason,
    pack_version
)
VALUES (
    'default',
    1,
    'seed',
    jsonb_build_object(
        'pack_files', jsonb_build_object(
            'pack.json', '{"answer_model":true,"dlp_profile":"vn_standard","hybrid_retrieval":true,"id":"default-pack","knowledge_k":5,"language":"vi","lexical_scoring":"bm25","max_context_tokens":4000,"retrieval_cache_ttl_seconds":300,"tenant":"default","timezone":"Asia/Ho_Chi_Minh","version":"1.0.0","whole_tables":true}',
            'policy.json', '{"roles":{"admin":{"level":100,"scope":"all","capabilities":["ask","knowledge.read","metrics.read","agents.manage","approvals.decide","compliance.export","config.manage","documents.manage","keys.manage","members.manage","rbac.manage","reports.manage","sql.admin","tools.manage","workspaces.manage"]},"director":{"level":80,"scope":"all","capabilities":["ask","knowledge.read","metrics.read","approvals.decide","reports.manage","workspaces.manage","agents.manage"]},"approver":{"level":60,"scope":"all","capabilities":["ask","knowledge.read","metrics.read","approvals.decide"]},"auditor":{"level":50,"scope":"all","capabilities":["ask","knowledge.read","metrics.read","compliance.export"]},"member":{"level":10,"scope":"attribute","capabilities":["ask","knowledge.read"]}}}',
            'intents.json', '{"intents":[{"capability":"knowledge.read","keywords":["quy trình","chính sách","hướng dẫn","tài liệu","báo cáo"],"label":"tra cứu tài liệu và chính sách","name":"hoi_tai_lieu","priority":10,"route":"RAG","template":"knowledge_answer"}],"knowledge_fallback":"hoi_tai_lieu","knowledge_fallback_min_cover":0.25,"unmatched_route":"REJECT","unmatched_template":"out_of_scope"}',
            'lexicon.json', '{"terms":[],"units":[]}',
            'metrics.json', '{"metrics":[]}',
            'templates.json', '{"templates":{"clarify_intent":"Bạn muốn hỏi về nội dung nào trong tài liệu? Vui lòng nói rõ hơn.","clarify_missing":"Bạn vui lòng bổ sung thông tin còn thiếu để hệ thống tra cứu chính xác.","fallback_unverified":"Hệ thống chưa kiểm định được số liệu cho câu trả lời này nên chưa gửi.","forbidden":"Bạn không có quyền xem dữ liệu này.","hybrid_knowledge_error":"Hiện chưa tra cứu được tài liệu, vui lòng thử lại sau.","hybrid_knowledge_no_effective":"Tài liệu {title} chưa có bản nào đã duyệt và đang hiệu lực ({reason}).","hybrid_knowledge_version_conflict":"Tài liệu {title} đang có nhiều bản cùng hiệu lực ({reason}).","hybrid_no_knowledge":"Chưa có tài liệu bạn được xem trả lời được câu hỏi này.","knowledge_answer":"Theo tài liệu ({title}): {procedure}","knowledge_answer_model":"Theo {title}: {procedure}","knowledge_no_effective":"Tài liệu {title} chưa có bản nào đã duyệt và đang hiệu lực ({reason}).","knowledge_version_conflict":"Tài liệu {title} đang có nhiều bản cùng hiệu lực ({reason}).","no_knowledge":"Chưa có tài liệu bạn được xem trả lời được câu hỏi này.","out_of_scope":"Câu hỏi này nằm ngoài phạm vi trợ lý doanh nghiệp."}}'
        )
    ),
    'seed-default-init-v1',
    'system:seed',
    'Initial EAIS bootstrap tenant config',
    'init-v1'
)
ON CONFLICT (tenant_id, version) DO NOTHING;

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
