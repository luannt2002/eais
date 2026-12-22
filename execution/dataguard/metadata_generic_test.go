package dataguard

import (
	"errors"
	"strings"
	"testing"
)

func TestCompilePhysicalPathAllEnginesAndStorageKinds(t *testing.T) {
	if got := normalizeStorageKind(EngineMongoDB, ""); got != StorageDocument {
		t.Fatalf("mongodb default storage=%q want document", got)
	}
	if got := normalizeStorageKind(EnginePostgres, ""); got != StorageColumn {
		t.Fatalf("postgres default storage=%q want column", got)
	}

	cases := []struct {
		engine  EngineKind
		storage StorageKind
		field   GenericFieldDef
		want    string
	}{
		{EnginePostgres, StorageColumn, GenericFieldDef{Code: "amount"}, "amount"},
		{EngineMongoDB, StorageDocument, GenericFieldDef{Code: "total", JSONColumn: "payload"}, "payload.total"},
		{EngineMongoDB, StorageDocument, GenericFieldDef{Code: "total", JSONColumn: "."}, "total"},
		{EnginePostgres, StorageEAV, GenericFieldDef{Code: "margin"}, "eav:margin"},
		{EnginePostgres, StorageJSONB, GenericFieldDef{Code: "amt", DataType: "money"}, "(data->>'amt')::numeric"},
		{EnginePostgres, StorageJSONB, GenericFieldDef{Code: "cnt", DataType: "bigint"}, "(data->>'cnt')::bigint"},
		{EnginePostgres, StorageJSONB, GenericFieldDef{Code: "ok", DataType: "boolean"}, "(data->>'ok')::boolean"},
		{EnginePostgres, StorageJSONB, GenericFieldDef{Code: "dt", DataType: "date"}, "(data->>'dt')::date"},
		{EnginePostgres, StorageJSONB, GenericFieldDef{Code: "ts", DataType: "timestamptz"}, "(data->>'ts')::timestamptz"},
		{EnginePostgres, StorageJSONB, GenericFieldDef{Code: "note", DataType: "varchar"}, "(data->>'note')"},
		{EngineMySQL, StorageJSONB, GenericFieldDef{Code: "amt", DataType: "decimal"}, "CAST(JSON_UNQUOTE(JSON_EXTRACT(data, '$.amt')) AS DECIMAL(18,4))"},
		{EngineMySQL, StorageJSONB, GenericFieldDef{Code: "cnt", DataType: "int"}, "CAST(JSON_UNQUOTE(JSON_EXTRACT(data, '$.cnt')) AS SIGNED)"},
		{EngineMySQL, StorageJSONB, GenericFieldDef{Code: "dt", DataType: "date"}, "CAST(JSON_UNQUOTE(JSON_EXTRACT(data, '$.dt')) AS DATE)"},
		{EngineMySQL, StorageJSONB, GenericFieldDef{Code: "ts", DataType: "datetime"}, "CAST(JSON_UNQUOTE(JSON_EXTRACT(data, '$.ts')) AS DATETIME)"},
		{EngineMySQL, StorageJSONB, GenericFieldDef{Code: "note", DataType: "text"}, "JSON_UNQUOTE(JSON_EXTRACT(data, '$.note'))"},
		{EngineMongoDB, StorageJSONB, GenericFieldDef{Code: "amt"}, "data.amt"},
	}
	for _, tc := range cases {
		got, err := CompilePhysicalPath(tc.engine, tc.storage, tc.field)
		if err != nil || got != tc.want {
			t.Errorf("CompilePhysicalPath(%s,%s,%+v) = (%q, %v), want %q", tc.engine, tc.storage, tc.field, got, err, tc.want)
		}
	}

	badCases := []struct {
		engine  EngineKind
		storage StorageKind
		field   GenericFieldDef
	}{
		{EnginePostgres, StorageColumn, GenericFieldDef{Code: "bad;drop"}},
		{EngineMongoDB, StorageDocument, GenericFieldDef{Code: "bad$key"}},
		{EnginePostgres, StorageEAV, GenericFieldDef{Code: "bad key"}},
		{EnginePostgres, StorageJSONB, GenericFieldDef{Code: "a'b"}},
		{EngineKind("oracle"), StorageJSONB, GenericFieldDef{Code: "ok"}},
		{EnginePostgres, StorageKind("xml"), GenericFieldDef{Code: "ok"}},
	}
	for _, tc := range badCases {
		if _, err := CompilePhysicalPath(tc.engine, tc.storage, tc.field); err == nil {
			t.Errorf("expected error for %+v", tc)
		}
	}
}

func TestComposeBotHarnessEdgesAndPromptCap(t *testing.T) {
	schema := LogicalSchema{
		Engine: EngineMySQL,
		Tables: []LogicalTable{
			{
				Name:                "deals",
				PhysicalTable:       "crm_entities",
				DiscriminatorColumn: "module_code",
				DiscriminatorValue:  "deals",
				Fields: []LogicalField{
					{Name: "amount", DataType: "numeric", Storage: StorageJSONB, PhysicalPath: "CAST(data AS DECIMAL)"},
					{Name: "secret_cost", DataType: "numeric", Sensitive: true},
					{Name: "stage", DataType: "text", Picklist: []PicklistOption{{Value: "won", Label: "Won"}, {Value: "lost", Label: "lost"}}},
				},
			},
		},
		Relations: []LogicalRelation{{FromTable: "deals", FromField: "owner_id", ToTable: "users", ToField: "id"}},
	}

	spec := BotHarnessSpec{
		SystemPrompt:       "Analyst",
		WorkspaceFacts:     []string{"Fiscal year starts Jan 1"},
		AllowedCRUD:        []string{"read"},
		RequireApprovalFor: []string{"update"},
		MaxRows:            50,
		Templates:          []BotTemplateHint{{ID: "rev", Description: "Revenue", Parameters: []string{"month"}}},
		Skills: []BotSkill{
			{Name: "", Body: "ignored"},
			{Name: "pg-only", Engines: []EngineKind{EnginePostgres}, Body: "pg"},
			{Name: "mysql-crm", Engines: []EngineKind{EngineMySQL}, RequireMeta: true, Body: "crm"},
			{Name: "mysql-crm", Engines: []EngineKind{EngineMySQL}, Body: "dup"},
		},
	}

	res, err := ComposeBotHarness(spec, schema)
	if err != nil {
		t.Fatalf("ComposeBotHarness failed: %v", err)
	}
	if !res.HasGenericCRM || strings.Contains(res.Prompt, "secret_cost") || !strings.Contains(res.Prompt, "won=Won|lost") {
		t.Fatalf("unexpected composed prompt:\n%s", res.Prompt)
	}
	if strings.Contains(res.Prompt, "pg-only") || !strings.Contains(res.Prompt, "mysql-crm") {
		t.Fatalf("unexpected active skills: %v", res.ActiveSkills)
	}

	spec.MaxPromptChars = 20
	if _, err := ComposeBotHarness(spec, schema); err == nil {
		t.Fatal("expected error when prompt exceeds MaxPromptChars")
	}
	if _, err := ComposeBotHarness(spec, LogicalSchema{Engine: EngineKind("invalid")}); !errors.Is(err, ErrInvalidEngine) {
		t.Fatalf("expected ErrInvalidEngine, got %v", err)
	}
}
