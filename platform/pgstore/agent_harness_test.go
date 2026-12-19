package pgstore

import "testing"

func TestNormalizeHarnessConfigSupportsMultiDBAndGenericSchema(t *testing.T) {
	cfg, err := normalizeHarnessConfig(AgentHarnessConfig{
		ModelTier:      "strong",
		Engine:         "MySQL",
		SchemaMode:     "generic_metadata",
		WorkspaceFacts: []string{"  In this workspace, deals live in crm_records  ", ""},
		ToolGuidance:   []string{"Always filter by module_code"},
		EnabledSkills:  []string{"mysql-sql", "generic-metadata-crm", "mysql-sql"},
		MaxPromptChars: 15000,
	})
	if err != nil {
		t.Fatalf("normalizeHarnessConfig failed: %v", err)
	}
	if cfg.Engine != "mysql" || cfg.SchemaMode != "generic_metadata" {
		t.Fatalf("unexpected engine/schema_mode: %+v", cfg)
	}
	if len(cfg.WorkspaceFacts) != 1 || cfg.WorkspaceFacts[0] != "In this workspace, deals live in crm_records" {
		t.Fatalf("unexpected workspace_facts: %+v", cfg.WorkspaceFacts)
	}
	if len(cfg.EnabledSkills) != 2 {
		t.Fatalf("expected deduplicated skills, got %+v", cfg.EnabledSkills)
	}
	if cfg.MaxPromptChars != 15000 {
		t.Fatalf("expected max_prompt_chars=15000, got %d", cfg.MaxPromptChars)
	}

	if _, err := normalizeHarnessConfig(AgentHarnessConfig{Engine: "oracle"}); err == nil {
		t.Fatalf("expected unsupported engine to fail closed")
	}
	if _, err := normalizeHarnessConfig(AgentHarnessConfig{SchemaMode: "magic"}); err == nil {
		t.Fatalf("expected unsupported schema_mode to fail closed")
	}
	if _, err := normalizeHarnessConfig(AgentHarnessConfig{EnabledSkills: []string{"bad skill!"}}); err == nil {
		t.Fatalf("expected invalid skill slug to fail closed")
	}
}
