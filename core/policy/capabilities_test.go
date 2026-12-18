package policy

import (
	"slices"
	"testing"
	"time"

	"github.com/luannt2002/eais/core/contracts"
)

func TestCapabilitiesForAndHasScopeAllRespectDelegation(t *testing.T) {
	pol := &Policy{}
	pol.SetRole("admin", RoleDef{
		Scope:        ScopeAll,
		Capabilities: []string{"metrics.read", "ask.knowledge", "ingest.write"},
	})
	pol.SetRole("viewer", RoleDef{
		Scope:        ScopeAttribute,
		Capabilities: []string{"ask.knowledge"},
	})
	pol.Compile()

	humanAdmin := contracts.Principal{
		ID: "u-admin", TenantID: "t1", Kind: contracts.PrincipalUser,
		Roles: []string{"admin", "viewer"},
	}
	if !pol.HasScopeAll(humanAdmin) {
		t.Fatalf("expected human admin to have ScopeAll")
	}
	gotHuman := pol.CapabilitiesFor(humanAdmin)
	wantHuman := []string{"ask.knowledge", "ingest.write", "metrics.read"}
	if !slices.Equal(gotHuman, wantHuman) {
		t.Fatalf("human capabilities = %v, want %v", gotHuman, wantHuman)
	}

	delegatedNoScope := contracts.Principal{
		ID:       "u-admin",
		TenantID: "t1",
		Kind:     contracts.PrincipalUser,
		ActedBy:  &contracts.Actor{ID: "agent-1", Kind: contracts.PrincipalAgent},
		Roles:    []string{"admin"},
	}
	if pol.HasScopeAll(delegatedNoScope) || len(pol.CapabilitiesFor(delegatedNoScope)) != 0 {
		t.Fatalf("delegated agent with empty scopes must have 0 capabilities")
	}

	delegatedScoped := contracts.Principal{
		ID:       "u-admin",
		TenantID: "t1",
		Kind:     contracts.PrincipalUser,
		ActedBy: &contracts.Actor{
			ID:     "agent-1",
			Kind:   contracts.PrincipalAgent,
			Scopes: []string{"ask.knowledge"},
		},
		Roles: []string{"admin", "viewer"},
	}
	if pol.HasScopeAll(delegatedScoped) {
		t.Fatalf("delegated agent must NEVER inherit ScopeAll")
	}
	if pol.InScope(delegatedScoped, []string{"PRJ-A"}) {
		t.Fatalf("delegated agent without entity_scope must NOT bypass InScope via admin ScopeAll")
	}
	delegatedWithEntity := delegatedScoped.Clone()
	delegatedWithEntity.Attributes = map[string]string{"entity_scope": "PRJ-A"}
	if !pol.InScope(delegatedWithEntity, []string{"PRJ-A"}) || pol.InScope(delegatedWithEntity, []string{"PRJ-B"}) {
		t.Fatalf("delegated agent must strictly follow entity_scope in InScope")
	}
	gotAgent := pol.CapabilitiesFor(delegatedScoped)
	if !slices.Equal(gotAgent, []string{"ask.knowledge"}) {
		t.Fatalf("delegated agent capabilities = %v, want [ask.knowledge]", gotAgent)
	}

	emptyPr := contracts.Principal{ID: "u-none", TenantID: "t1", Kind: contracts.PrincipalUser}
	if len(pol.CapabilitiesFor(emptyPr)) != 0 || pol.HasScopeAll(emptyPr) {
		t.Fatalf("principal with no roles must have 0 capabilities and no ScopeAll")
	}
}

func TestExplainAccess(t *testing.T) {
	pol := New(map[string]RoleDef{
		"admin": {Scope: ScopeAll, Capabilities: []string{"metrics.read"}},
		"staff": {Scope: ScopeAttribute, Capabilities: []string{"ask.knowledge"}},
	})
	cases := []struct {
		name      string
		pr        contracts.Principal
		wantGrant string
		wantAll   bool
	}{
		{
			name:      "human admin gets ROLE_SCOPE_ALL",
			pr:        contracts.Principal{ID: "u1", TenantID: "t1", Kind: contracts.PrincipalUser, Roles: []string{"admin"}},
			wantGrant: "ROLE_SCOPE_ALL",
			wantAll:   true,
		},
		{
			name:      "staff with entity scope gets ATTRIBUTE_SCOPE",
			pr:        contracts.Principal{ID: "u2", TenantID: "t1", Kind: contracts.PrincipalUser, Roles: []string{"staff"}, Attributes: map[string]string{"entity_scope": "PRJ-A"}},
			wantGrant: "ATTRIBUTE_SCOPE",
			wantAll:   false,
		},
		{
			name:      "delegated agent gets DELEGATED_AGENT",
			pr:        contracts.Principal{ID: "u1", TenantID: "t1", Kind: contracts.PrincipalUser, Roles: []string{"admin"}, ActedBy: &contracts.Actor{ID: "bot-1", Kind: contracts.PrincipalAgent, Scopes: []string{"ask.knowledge"}}},
			wantGrant: "DELEGATED_AGENT",
			wantAll:   false,
		},
		{
			name:      "staff without entity scope gets TENANT_DEFAULT",
			pr:        contracts.Principal{ID: "u3", TenantID: "t1", Kind: contracts.PrincipalUser, Roles: []string{"staff"}},
			wantGrant: "TENANT_DEFAULT",
			wantAll:   false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := pol.ExplainAccess(tc.pr)
			if got.GrantedBy != tc.wantGrant || got.ScopeAll != tc.wantAll {
				t.Fatalf("ExplainAccess = %+v, want granted_by=%s scope_all=%v", got, tc.wantGrant, tc.wantAll)
			}
		})
	}
}

func TestCheckCapabilityAndRecordAccessEvaluator(t *testing.T) {
	pol := New(map[string]RoleDef{
		"admin":    {Scope: ScopeAll, Capabilities: []string{CapMetricsRead}},
		"approver": {Scope: ScopeAttribute, Capabilities: []string{CapApprovalsDecide, "documents.read"}},
		"staff":    {Scope: ScopeAttribute, Capabilities: []string{"documents.read"}},
	})
	adminPr := contracts.Principal{ID: "u-admin", TenantID: "t1", Kind: contracts.PrincipalUser, Roles: []string{"admin"}}
	approverPr := contracts.Principal{ID: "u-appr", TenantID: "t1", Kind: contracts.PrincipalUser, Roles: []string{"approver"}}
	staffPr := contracts.Principal{ID: "u-staff", TenantID: "t1", Kind: contracts.PrincipalUser, Roles: []string{"staff"}}

	if dec := pol.CheckCapability(approverPr, CapApprovalsDecide); !dec.Allowed || dec.GrantedBy != "EXPLICIT_CAPABILITY" {
		t.Fatalf("approver should have explicit approvals.decide: %+v", dec)
	}
	if dec := pol.CheckCapability(approverPr, CapMembersManage); dec.Allowed {
		t.Fatalf("approver must NOT have members.manage: %+v", dec)
	}
	if dec := pol.CheckCapability(adminPr, CapMembersManage); !dec.Allowed || dec.GrantedBy != "ROLE_SCOPE_ALL" {
		t.Fatalf("admin should get members.manage via ROLE_SCOPE_ALL: %+v", dec)
	}
	if !slices.Contains(pol.EffectiveCapabilities(adminPr), CapComplianceExport) {
		t.Fatalf("admin EffectiveCapabilities must include compliance.export")
	}

	if p, err := NormalizeOrgPath("ceo/sales"); err != nil || p != "/ceo/sales/" {
		t.Fatalf("NormalizeOrgPath = %q err=%v", p, err)
	}
	if _, err := NormalizeOrgPath("/ceo/../root/"); err == nil {
		t.Fatalf("expected error for path traversal")
	}
	if !IsSubordinatePath("/ceo/sales/", "/ceo/sales/team-a/") || IsSubordinatePath("/ceo/sales/", "/ceo/sales/") {
		t.Fatalf("IsSubordinatePath strict prefix check failed")
	}

	now := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	future := now.Add(time.Hour)
	past := now.Add(-time.Hour)

	cases := []struct {
		name      string
		in        RecordAccessInput
		wantAllow bool
		wantBy    string
		wantLvl   AccessLevel
	}{
		{
			name:      "layer 0 admin bypass",
			in:        RecordAccessInput{Principal: adminPr, RequiredCap: "documents.read", RequiredLevel: AccessFull, OwnerID: "other"},
			wantAllow: true, wantBy: "ADMIN_SCOPE_ALL", wantLvl: AccessFull,
		},
		{
			name:      "layer 1 module gate hard deny even if owner",
			in:        RecordAccessInput{Principal: staffPr, RequiredCap: CapApprovalsDecide, RequiredLevel: AccessRead, OwnerID: "u-staff"},
			wantAllow: false, wantBy: "MODULE_GATE_DENY", wantLvl: AccessNone,
		},
		{
			name:      "layer 2 owner full access",
			in:        RecordAccessInput{Principal: staffPr, RequiredCap: "documents.read", RequiredLevel: AccessEdit, OwnerID: "u-staff"},
			wantAllow: true, wantBy: "OWNER", wantLvl: AccessFull,
		},
		{
			name: "layer 3 hierarchy materialized path subordinate read",
			in: RecordAccessInput{
				Principal: staffPr, RequiredCap: "documents.read", RequiredLevel: AccessRead,
				OwnerID: "u-sub", ActorOrgPath: "/ceo/sales/", OwnerOrgPath: "/ceo/sales/team-a/", SubordinateAccess: AccessRead,
			},
			wantAllow: true, wantBy: "HIERARCHY", wantLvl: AccessRead,
		},
		{
			name: "layer 4 manual share highest wins over hierarchy",
			in: RecordAccessInput{
				Principal: staffPr, RequiredCap: "documents.read", RequiredLevel: AccessEdit,
				OwnerID: "u-sub", ActorOrgPath: "/ceo/sales/", OwnerOrgPath: "/ceo/sales/team-a/", SubordinateAccess: AccessRead,
				ManualShares: []ManualShareGrant{{GranteeSub: "u-staff", Level: AccessEdit, ExpiresAt: &future}},
				Now:          now,
			},
			wantAllow: true, wantBy: "MANUAL_SHARE", wantLvl: AccessEdit,
		},
		{
			name: "expired manual share ignored",
			in: RecordAccessInput{
				Principal: staffPr, RequiredCap: "documents.read", RequiredLevel: AccessRead,
				OwnerID: "u-other", ManualShares: []ManualShareGrant{{GranteeSub: "u-staff", Level: AccessFull, ExpiresAt: &past}},
				Now: now,
			},
			wantAllow: false, wantBy: "DENIED", wantLvl: AccessNone,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := pol.EvaluateRecordAccess(tc.in)
			if got.Allowed != tc.wantAllow || got.GrantedBy != tc.wantBy || got.Level != tc.wantLvl {
				t.Fatalf("EvaluateRecordAccess = %+v, want allow=%v by=%s lvl=%s", got, tc.wantAllow, tc.wantBy, tc.wantLvl)
			}
		})
	}

	rights, err := ValidateCRUDRights([]string{"read", "create", "read"})
	if err != nil || !slices.Equal(rights, []string{"create", "read"}) {
		t.Fatalf("ValidateCRUDRights = %v err=%v", rights, err)
	}
	if _, err := ValidateCRUDRights([]string{"drop"}); err == nil {
		t.Fatalf("expected invalid crud right to fail closed")
	}
	if !IsCRUDSubset([]string{"read"}, []string{"create", "read"}) || IsCRUDSubset([]string{"delete"}, []string{"create", "read"}) {
		t.Fatalf("IsCRUDSubset failed ceiling enforcement")
	}

	lvlPol := New(map[string]RoleDef{
		"director": {Scope: ScopeAll, Level: 100},
		"manager":  {Scope: ScopeAttribute, Level: 50},
		"staff":    {Scope: ScopeAttribute, Level: 10},
	})
	dirPr := contracts.Principal{ID: "u-dir", TenantID: "t1", Kind: contracts.PrincipalUser, Roles: []string{"director"}}
	mgrPr := contracts.Principal{ID: "u-mgr", TenantID: "t1", Kind: contracts.PrincipalUser, Roles: []string{"manager"}}
	stfPr := contracts.Principal{ID: "u-stf", TenantID: "t1", Kind: contracts.PrincipalUser, Roles: []string{"staff"}}
	if lvlPol.RoleLevel(mgrPr) != 50 || !lvlPol.MeetsRoleLevel(mgrPr, 50) || lvlPol.MeetsRoleLevel(stfPr, 50) {
		t.Fatalf("numeric RoleLevel / MeetsRoleLevel failed")
	}
	if !lvlPol.Outranks(dirPr, mgrPr) || !lvlPol.Outranks(mgrPr, stfPr) || lvlPol.Outranks(stfPr, mgrPr) {
		t.Fatalf("numeric Outranks hierarchy failed")
	}
}
