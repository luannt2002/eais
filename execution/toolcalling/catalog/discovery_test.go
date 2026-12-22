package catalog

import (
	"strings"
	"testing"
)

func TestBuildToolIndex_CompactAndSorted(t *testing.T) {
	templates := []Template{
		{Name: "send_invoice_email", Kind: KindEmail, Description: strings.Repeat("word ", 40)},
		{Name: "crm_lookup", Kind: KindMCPTool, Description: "Lookup CRM customer by phone or code"},
	}
	idx := BuildToolIndex(templates)
	if len(idx) != 2 || idx[0].Name != "crm_lookup" || idx[1].Name != "send_invoice_email" {
		t.Fatalf("expected sorted tool index, got %+v", idx)
	}
	if !strings.HasSuffix(idx[1].Description, "...") {
		t.Fatalf("expected long description truncated, got %q", idx[1].Description)
	}
	prompt := FormatToolIndexPrompt(idx)
	if !strings.Contains(prompt, "AVAILABLE_TOOLS (2;") || !strings.Contains(prompt, "- crm_lookup [mcp_tool]:") {
		t.Fatalf("unexpected tool index prompt:\n%s", prompt)
	}
}

func TestSearchTools_ReturnsTopKOnDemand(t *testing.T) {
	templates := []Template{
		{Name: "crm_lookup", Kind: KindMCPTool, Description: "Lookup customer profile in CRM"},
		{Name: "erp_invoice_fetch", Kind: KindHTTPQuery, Description: "Fetch invoice totals from ERP"},
		{Name: "slack_notify", Kind: KindWebhook, Description: "Send alert to Slack channel"},
		{Name: "email_dispatch", Kind: KindEmail, Description: "Send notification email"},
	}
	hits := SearchTools(templates, "lookup customer crm", 2)
	if len(hits) != 1 || hits[0].Name != "crm_lookup" {
		t.Fatalf("expected crm_lookup first, got %+v", hits)
	}
	hits2 := SearchTools(templates, "send", 1)
	if len(hits2) != 1 {
		t.Fatalf("expected maxResults=1 enforced, got %d", len(hits2))
	}
}
