package dataguard

import (
	"context"
	"strings"
	"testing"
)

type stubMetadataSource struct {
	snap GenericMetadataSnapshot
}

func (s stubMetadataSource) LoadGenericMetadata(_ context.Context) (GenericMetadataSnapshot, error) {
	return s.snap, nil
}

func sampleCRMSnapshot() GenericMetadataSnapshot {
	return GenericMetadataSnapshot{
		Modules: []GenericModuleDef{
			{
				Code:                "deals",
				Label:               "Sales Deals",
				PhysicalTable:       "crm_records",
				DiscriminatorColumn: "module_code",
				DiscriminatorValue:  "deals",
				Fields: []GenericFieldDef{
					{Code: "id", DataType: "integer", Storage: StorageColumn},
					{Code: "amount", DataType: "numeric", Storage: StorageJSONB, JSONColumn: "data", JSONKey: "deal_amount"},
					{Code: "stage", DataType: "text", Storage: StorageJSONB, JSONColumn: "data", JSONKey: "stage"},
					{Code: "secret_token", DataType: "text", Storage: StorageJSONB, JSONColumn: "data", Sensitive: true},
				},
			},
			{
				Code:                "contacts",
				Label:               "Contacts",
				PhysicalTable:       "crm_records",
				DiscriminatorColumn: "module_code",
				DiscriminatorValue:  "contacts",
				Fields: []GenericFieldDef{
					{Code: "id", DataType: "integer", Storage: StorageColumn},
					{Code: "full_name", DataType: "text", Storage: StorageJSONB, JSONColumn: "data"},
				},
			},
		},
		Relations: []LogicalRelation{
			{FromTable: "deals", FromField: "contact_id", ToTable: "contacts", ToField: "id", Kind: "many_to_one"},
		},
	}
}

func TestGenericMetadataAdapterCompilesDialectPhysicalPaths(t *testing.T) {
	cases := []struct {
		engine    EngineKind
		wantExpr  string
		wantSkill string
	}{
		{
			engine:    EnginePostgres,
			wantExpr:  "(data->>'deal_amount')::numeric",
			wantSkill: "postgres-sql",
		},
		{
			engine:    EngineMySQL,
			wantExpr:  "CAST(JSON_UNQUOTE(JSON_EXTRACT(data, '$.deal_amount')) AS DECIMAL(18,4))",
			wantSkill: "mysql-sql",
		},
		{
			engine:    EngineMongoDB,
			wantExpr:  "data.deal_amount",
			wantSkill: "mongodb-agg",
		},
	}

	for _, tc := range cases {
		t.Run(string(tc.engine), func(t *testing.T) {
			adapter, err := NewGenericMetadataAdapter(tc.engine, stubMetadataSource{snap: sampleCRMSnapshot()})
			if err != nil {
				t.Fatalf("NewGenericMetadataAdapter: %v", err)
			}
			schema, err := adapter.LoadSchema(context.Background(), []string{"deals"})
			if err != nil {
				t.Fatalf("LoadSchema: %v", err)
			}
			if len(schema.Tables) != 1 || schema.Tables[0].Name != "deals" {
				t.Fatalf("expected only deals table, got %+v", schema.Tables)
			}
			if schema.Tables[0].DiscriminatorColumn != "module_code" || schema.Tables[0].DiscriminatorValue != "deals" {
				t.Fatalf("missing discriminator on generic table: %+v", schema.Tables[0])
			}
			if len(schema.Relations) != 0 {
				t.Fatalf("expected relation to excluded table to be pruned, got %+v", schema.Relations)
			}

			var gotAmount string
			for _, f := range schema.Tables[0].Fields {
				if f.Name == "amount" {
					gotAmount = f.PhysicalPath
				}
			}
			if gotAmount != tc.wantExpr {
				t.Fatalf("engine=%s amount physical path = %q, want %q", tc.engine, gotAmount, tc.wantExpr)
			}

			composed, err := ComposeBotHarness(BotHarnessSpec{
				SystemPrompt:       "You are a CRM analytics assistant.",
				WorkspaceFacts:     []string{"In this workspace, closed deals have stage='won'."},
				AllowedCRUD:        []string{"read", "create"},
				RequireApprovalFor: []string{"create"},
				MaxRows:            200,
			}, schema)
			if err != nil {
				t.Fatalf("ComposeBotHarness: %v", err)
			}
			if !composed.HasGenericCRM {
				t.Fatalf("expected HasGenericCRM=true")
			}
			if !strings.Contains(composed.Prompt, tc.wantExpr) {
				t.Fatalf("composed prompt missing dialect physical expr %q:\n%s", tc.wantExpr, composed.Prompt)
			}
			if strings.Contains(composed.Prompt, "secret_token") {
				t.Fatalf("composed prompt leaked sensitive field secret_token")
			}
			if !strings.Contains(composed.Prompt, "filter=module_code='deals'") {
				t.Fatalf("composed prompt missing module discriminator filter")
			}
			hasDialect := false
			hasCRM := false
			for _, sk := range composed.ActiveSkills {
				if sk == tc.wantSkill {
					hasDialect = true
				}
				if sk == "generic-metadata-crm" {
					hasCRM = true
				}
			}
			if !hasDialect || !hasCRM {
				t.Fatalf("expected skills [%s, generic-metadata-crm], got %v", tc.wantSkill, composed.ActiveSkills)
			}
		})
	}
}

func TestComposeBotHarnessEnforcesBudgetCap(t *testing.T) {
	schema := LogicalSchema{
		Engine: EnginePostgres,
		Tables: []LogicalTable{{Name: "orders", Fields: []LogicalField{{Name: "id", DataType: "integer"}}}},
	}
	_, err := ComposeBotHarness(BotHarnessSpec{
		SystemPrompt:   strings.Repeat("a", 500),
		MaxPromptChars: 200,
	}, schema)
	if err == nil || !strings.Contains(err.Error(), "exceeding cap 200") {
		t.Fatalf("expected budget cap error, got %v", err)
	}
}

func TestComposeBotHarnessCompactsSchemaProgressively(t *testing.T) {
	fields := make([]LogicalField, 0, 25)
	for i := 0; i < 25; i++ {
		fields = append(fields, LogicalField{
			Name:         "field_" + strings.Repeat("x", 10),
			DataType:     "text",
			PhysicalPath: "(data->>'very_long_field_name')::text",
		})
	}
	schema := LogicalSchema{
		Engine: EnginePostgres,
		Tables: []LogicalTable{
			{Name: "deals", PhysicalTable: "crm_records", DiscriminatorColumn: "module_code", DiscriminatorValue: "deals", Fields: fields},
		},
	}
	composed, err := ComposeBotHarness(BotHarnessSpec{
		SystemPrompt:   "CRM assistant.",
		MaxPromptChars: 1200,
	}, schema)
	if err != nil {
		t.Fatalf("expected progressive compaction to fit budget, got err: %v", err)
	}
	if !composed.SchemaCompacted {
		t.Fatalf("expected SchemaCompacted=true")
	}
	if !strings.Contains(composed.Prompt, "LOGICAL_SCHEMA_OVERVIEW") || !strings.Contains(composed.Prompt, "fields=25") {
		t.Fatalf("expected compact logical schema overview, got:\n%s", composed.Prompt)
	}
}
