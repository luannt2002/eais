package sheetops

import "testing"

func TestRouteTenantIntentMatchesColloquialPhraseAndSupersededRef(t *testing.T) {
	h := TenantHarness{
		Roles: []HarnessRole{
			{ID: "R1", Name: "Budget Analyst", SkillIDs: []string{"S1"}},
			{ID: "R2", Name: "Asset Officer", SkillIDs: []string{"S2"}},
		},
		Skills: []HarnessSkill{
			{ID: "S1", Slug: "budget-cap", Name: "Budget Cap Allocator", RoleID: "R1", Triggers: []string{"cap", "allocation"}, RuleProfile: "cap_rule.json", FlowTarget: "solve"},
			{ID: "S2", Slug: "asset-audit", Name: "Asset Depreciation Audit", RoleID: "R2", Triggers: []string{"depreciation", "asset_sheet"}, RuleProfile: "asset_rule.json", FlowTarget: "audit"},
		},
		IntentRoutes: []HarnessIntentRoute{
			{
				Phrase:        "stay strictly under cap",
				RoleID:        "R1",
				SkillID:       "S1",
				FlowTarget:    "solve",
				ActionSummary: "Apply floor rounding under cap",
				Params:        map[string]any{"mode": "reverse_allocation"},
			},
		},
		LegalRefs: []HarnessLegalRef{
			{
				Category:   "Asset Rules",
				ActiveDocs: []string{"Policy-2026"},
				Superseded: []string{"OldPolicy-2023"},
				AlertNote:  "OldPolicy-2023 was replaced by Policy-2026",
			},
		},
	}

	res := RouteTenantIntent(h, "please stay strictly under cap", "")
	if !res.Matched || res.MatchSource != "intent_route" || res.Skill == nil || res.Skill.ID != "S1" || res.Role == nil || res.Role.ID != "R1" {
		t.Fatalf("unexpected intent route decision: %+v", res)
	}

	resFile := RouteTenantIntent(h, "check OldPolicy-2023", "asset_sheet_2026.xlsx")
	if !resFile.Matched || resFile.MatchSource != "skill_trigger" || resFile.Skill == nil || resFile.Skill.ID != "S2" {
		t.Fatalf("unexpected filename route decision: %+v", resFile)
	}
	if len(resFile.SupersededAlerts) != 1 || resFile.SupersededAlerts[0].MatchedRef != "OldPolicy-2023" {
		t.Fatalf("expected superseded policy alert, got %+v", resFile.SupersededAlerts)
	}
}

func TestDetectWorkflowHandlerMatchesSheetAndFileExtension(t *testing.T) {
	h := TenantHarness{
		Handlers: []WorkflowHandler{
			{ID: "budget", Title: "Budget Rebalance", Mode: "solve", SignatureSheets: []string{"Education", "StateBlock"}},
			{ID: "pdf_doc", Title: "PDF Scanner", Mode: "assist", FileExts: []string{"pdf"}},
		},
	}

	detXlsx := DetectWorkflowHandler(h, "report_2027.xlsx", []string{"StateBlock", "Education"}, nil, "")
	if !detXlsx.Matched || detXlsx.Handler == nil || detXlsx.Handler.ID != "budget" {
		t.Fatalf("expected budget handler, got %+v", detXlsx)
	}

	detPDF := DetectWorkflowHandler(h, "notice_scan.pdf", nil, nil, "")
	if !detPDF.Matched || detPDF.Handler == nil || detPDF.Handler.ID != "pdf_doc" {
		t.Fatalf("expected pdf_doc handler, got %+v", detPDF)
	}
}
