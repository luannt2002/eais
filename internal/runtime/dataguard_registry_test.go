package runtime

import (
	"context"
	"strings"
	"testing"

	"github.com/luannt2002/eais/execution/dataguard"
	"github.com/luannt2002/eais/platform/pgstore"
)

type stubCRMMetadata struct{}

func (stubCRMMetadata) LoadGenericMetadata(_ context.Context) (dataguard.GenericMetadataSnapshot, error) {
	return dataguard.GenericMetadataSnapshot{
		Modules: []dataguard.GenericModuleDef{
			{
				Code:          "opportunities",
				Label:         "Opportunities",
				PhysicalTable: "opportunities",
				Fields: []dataguard.GenericFieldDef{
					{Code: "id", DataType: "text", Storage: dataguard.StorageColumn},
					{
						Code:     "stage",
						DataType: "text",
						Storage:  dataguard.StorageColumn,
						Picklist: []dataguard.PicklistOption{
							{Value: "won", Label: "Đã chốt"},
							{Value: "lost", Label: "Thất bại"},
						},
					},
					{
						Code:       "cf_contract_value",
						DataType:   "numeric",
						Storage:    dataguard.StorageJSONB,
						JSONColumn: "customFields",
						JSONKey:    "cf_contract_value",
					},
				},
			},
		},
	}, nil
}

func TestBuildBotHarnessFromAgentHybridCRMAndRelational(t *testing.T) {
	adapter, err := dataguard.NewGenericMetadataAdapter(dataguard.EnginePostgres, stubCRMMetadata{})
	if err != nil {
		t.Fatalf("NewGenericMetadataAdapter: %v", err)
	}
	schema, err := adapter.LoadSchema(context.Background(), []string{"opportunities"})
	if err != nil {
		t.Fatalf("LoadSchema: %v", err)
	}
	composed, err := BuildBotHarnessFromAgent(pgstore.AgentRow{
		SystemPrompt: "Bạn là trợ lý phân tích doanh thu CRM.",
		CRUDRights:   []string{"read", "update"},
		HarnessConfig: pgstore.AgentHarnessConfig{
			Engine:             "postgres",
			SchemaMode:         "generic_metadata",
			MaxRows:            200,
			RequireApprovalFor: []string{"update"},
			WorkspaceFacts:     []string{"In this workspace, soft-deleted rows have deletedAt IS NOT NULL."},
			ToolGuidance:       []string{"Use picklist DB values verbatim in WHERE clauses."},
		},
	}, schema)
	if err != nil {
		t.Fatalf("BuildBotHarnessFromAgent: %v", err)
	}
	for _, want := range []string{
		"(customFields->>'cf_contract_value')::numeric",
		"{won=Đã chốt|lost=Thất bại}",
		"Four-eyes approval required before executing: update",
	} {
		if !strings.Contains(composed.Prompt, want) {
			t.Fatalf("composed prompt missing %q:\n%s", want, composed.Prompt)
		}
	}
	if !composed.HasGenericCRM {
		t.Fatalf("expected HasGenericCRM=true for JSONB customFields schema")
	}
}

func TestDefaultDriverRegistryCoversAllThreeEngines(t *testing.T) {
	reg := NewDefaultDriverRegistry()
	engines := reg.Engines()
	if len(engines) != 3 {
		t.Fatalf("expected 3 registered engines, got %v", engines)
	}

	pgRes, err := ValidateQueryForEngine(reg, dataguard.EnginePostgres, "SELECT id FROM deals LIMIT 10", dataguard.QueryPolicy{DefaultLimit: 50, MaxLimit: 100})
	if err != nil || !pgRes.Allowed {
		t.Fatalf("postgres valid query failed: res=%+v err=%v", pgRes, err)
	}

	if _, err := ValidateQueryForEngine(reg, dataguard.EngineMySQL, "SELECT SLEEP(5)", dataguard.QueryPolicy{}); err == nil {
		t.Fatalf("mysql SLEEP should be blocked")
	}

	mongoRes, err := ValidateQueryForEngine(reg, dataguard.EngineMongoDB, `[{"$match":{"module_code":"deals"}},{"$limit":20}]`, dataguard.QueryPolicy{
		MandatoryRowScopes: []dataguard.ScopeFilter{{Column: "module_code", Value: "deals"}},
	})
	if err != nil || !mongoRes.Allowed {
		t.Fatalf("mongodb valid pipeline failed: res=%+v err=%v", mongoRes, err)
	}
	if _, err := ValidateQueryForEngine(reg, dataguard.EngineMongoDB, `[{"$out":"evil"}]`, dataguard.QueryPolicy{}); err == nil {
		t.Fatalf("mongodb $out should be blocked")
	}
}
