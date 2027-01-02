package policy

import (
	"slices"
	"testing"

	"github.com/luannt2002/eais/core/contracts"
)

func TestPolicyValidate(t *testing.T) {
	valid := New(map[string]RoleDef{
		"director":     {Capabilities: []string{CapMetricsRead, "documents.read"}, Scope: ScopeAll},
		"site_manager": {Capabilities: []string{CapMetricsRead}, Scope: ScopeAttribute},
	})
	if err := valid.Validate(); err != nil {
		t.Fatalf("expected valid policy, got %v", err)
	}
	valid.Compile()
	if !valid.Allows(contracts.Principal{ID: "u-1", TenantID: "t-1", Kind: contracts.PrincipalUser, Roles: []string{"director"}}, CapMetricsRead) {
		t.Fatal("compiled O(1) policy index must allow director")
	}

	invalidCases := map[string]Policy{
		"empty roles":      {},
		"invalid scope":    New(map[string]RoleDef{"a": {Scope: "wildcard"}}),
		"empty role name":  New(map[string]RoleDef{" ": {Scope: ScopeAll}}),
		"blank capability": New(map[string]RoleDef{"a": {Capabilities: []string{" "}, Scope: ScopeAll}}),
	}
	for name, pol := range invalidCases {
		if err := pol.Validate(); err == nil {
			t.Errorf("%s: expected validation error", name)
		}
	}
}

func TestPolicyAllowsDefaultDenyAndDelegation(t *testing.T) {
	pol := New(map[string]RoleDef{
		"director": {Capabilities: []string{CapMetricsRead, "documents.read"}, Scope: ScopeAll},
		"viewer":   {Scope: ScopeAll},
	})
	pol.Compile()

	director := contracts.Principal{
		ID: "u-dir", TenantID: "t-1", Kind: contracts.PrincipalUser,
		Roles: []string{"director"},
	}
	if pol.Allows(director, "") {
		t.Fatal("empty capability must be denied (fail-closed)")
	}
	if !pol.Allows(director, CapMetricsRead) || !pol.Allows(director, "documents.read") {
		t.Fatal("director must be allowed metrics.read and documents.read")
	}
	if pol.Allows(director, "commands.write") {
		t.Fatal("unlisted capability must be denied")
	}

	delegated := director.Clone()
	delegated.ActedBy = &contracts.Actor{
		ID: "agent-1", Kind: contracts.PrincipalAgent, Scopes: []string{CapMetricsRead},
	}
	if !pol.Allows(delegated, CapMetricsRead) {
		t.Fatal("delegated agent must be allowed explicitly delegated scope")
	}
	if pol.Allows(delegated, "documents.read") {
		t.Fatal("delegated agent must be blocked outside delegated scopes even if subject has role")
	}
}

func TestPolicyHoldingPreventsCrossRoleScopeBorrowing(t *testing.T) {
	pol := New(map[string]RoleDef{
		"site_manager": {Capabilities: []string{CapMetricsRead}, Scope: ScopeAttribute},
		"viewer":       {Scope: ScopeAll},
	})
	pol.Compile()

	pr := contracts.Principal{
		ID: "u-a", TenantID: "t-1", Kind: contracts.PrincipalUser,
		Roles:      []string{"site_manager", "viewer"},
		Attributes: map[string]string{"entity_scope": "PRJ-A"},
	}

	held := pol.Holding(pr, CapMetricsRead)
	if !slices.Equal(held.Roles, []string{"site_manager"}) {
		t.Fatalf("expected only site_manager to remain, got %v", held.Roles)
	}
	if !pol.InScope(held, []string{"EX-03", "PRJ-A"}) {
		t.Fatal("PRJ-A equipment must be in scope")
	}
	if pol.InScope(held, []string{"EX-09", "PRJ-B"}) {
		t.Fatal("viewer scope:all must NOT leak into metrics.read for PRJ-B")
	}
}

func TestPolicyInScopeMultiAttribute(t *testing.T) {
	pol := New(map[string]RoleDef{
		"manager": {Capabilities: []string{CapMetricsRead}, Scope: ScopeAttribute},
	})
	pol.Compile()
	pr := contracts.Principal{
		ID: "u-m", TenantID: "t-1", Kind: contracts.PrincipalUser,
		Roles:      []string{"manager"},
		Attributes: map[string]string{"entity_scope": " PRJ-A , PRJ-C "},
	}
	if !pol.InScope(pr, []string{"EX-01", "PRJ-C"}) {
		t.Fatal("comma-separated entity_scope must allow PRJ-C")
	}
	if pol.InScope(pr, []string{"EX-02", "PRJ-B"}) {
		t.Fatal("PRJ-B must be out of scope")
	}
	if pol.InScope(contracts.Principal{Roles: []string{"manager"}}, []string{"PRJ-A"}) {
		t.Fatal("missing entity_scope must be fail-closed")
	}
}

func TestPolicyImmutabilityAndAccessors(t *testing.T) {
	input := map[string]RoleDef{
		"viewer": {Capabilities: []string{CapMetricsRead}, Scope: ScopeAttribute},
	}
	pol := New(input)
	input["viewer"] = RoleDef{Capabilities: []string{"admin.all"}, Scope: ScopeAll}

	if rd, ok := pol.Role("viewer"); !ok || rd.Scope != ScopeAttribute || len(rd.Capabilities) != 1 {
		t.Fatalf("Policy.New must defensively copy input roles, got %+v ok=%v", rd, ok)
	}
	if _, ok := pol.Role("missing"); ok {
		t.Fatal("missing role must return ok=false")
	}
	if names := pol.RoleNames(); !slices.Equal(names, []string{"viewer"}) {
		t.Fatalf("RoleNames got %v", names)
	}
}

func TestEffectiveRoleLevelFallbackAndMeetsZeroLevel(t *testing.T) {
	pol := New(map[string]RoleDef{
		"admin_implicit": {Scope: ScopeAll, Level: 0},
		"staff_implicit": {Scope: ScopeAttribute, Level: 0},
	})
	pol.Compile()

	adminPr := contracts.Principal{ID: "u-admin", Roles: []string{"admin_implicit"}}
	staffPr := contracts.Principal{ID: "u-staff", Roles: []string{"staff_implicit"}}

	if got := pol.RoleLevel(adminPr); got != 100 {
		t.Fatalf("ScopeAll role with Level=0 must default to 100, got %d", got)
	}
	if got := pol.RoleLevel(staffPr); got != 10 {
		t.Fatalf("non-ScopeAll role with Level=0 must default to 10, got %d", got)
	}
	if !pol.MeetsRoleLevel(contracts.Principal{ID: "anon"}, 0) {
		t.Fatal("MeetsRoleLevel with minLevel=0 must return true")
	}
	if pol.MeetsRoleLevel(staffPr, 50) {
		t.Fatal("staff level 10 must not meet minLevel 50")
	}
	if pol.Outranks(staffPr, staffPr) {
		t.Fatal("equal role levels must not outrank each other")
	}
}

func TestRegisterAndUnregisterDynamicCapabilities(t *testing.T) {
	const testCap = "custom_mod.execute"
	RegisterCapabilities(" ", testCap, testCap)
	t.Cleanup(func() { UnregisterCapabilities(testCap) })

	if !slices.Contains(AllAdminCapabilities(), testCap) {
		t.Fatalf("expected %q in AllAdminCapabilities", testCap)
	}
	pol := New(map[string]RoleDef{
		"admin": {Capabilities: []string{CapMetricsRead}, Scope: ScopeAll},
	})
	pol.Compile()
	admin := contracts.Principal{ID: "u-admin", Roles: []string{"admin"}}
	if !slices.Contains(pol.EffectiveCapabilities(admin), testCap) {
		t.Fatalf("expected %q in EffectiveCapabilities for ScopeAll admin", testCap)
	}

	UnregisterCapabilities(testCap)
	if slices.Contains(AllAdminCapabilities(), testCap) {
		t.Fatalf("expected %q removed after UnregisterCapabilities", testCap)
	}
}
