package httpapi

import (
	"testing"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/policy"
)

func TestFullAccessDeniesDelegatedPrincipal(t *testing.T) {
	var pol policy.Policy
	pol.SetRole("admin", policy.RoleDef{Capabilities: []string{"knowledge.read", "metrics.read"}, Scope: "all"})
	humanAdmin := contracts.Principal{ID: "u-admin", TenantID: "t1", Kind: contracts.PrincipalUser, Roles: []string{"admin"}}
	if !fullAccess(pol, humanAdmin) {
		t.Fatal("human admin must have fullAccess")
	}
	delegatedAdmin := contracts.Principal{
		ID:       "u-admin",
		TenantID: "t1",
		Kind:     contracts.PrincipalUser,
		Roles:    []string{"admin"},
		ActedBy:  &contracts.Actor{ID: "ak-1", Kind: contracts.PrincipalAgent, Scopes: []string{"knowledge.read"}},
	}
	if fullAccess(pol, delegatedAdmin) {
		t.Fatal("delegated principal or agent key must never have fullAccess")
	}
}

func TestAnswerCacheKeyIsolatesScopeAndWorkspace(t *testing.T) {
	pA := contracts.Principal{
		ID: "u1", TenantID: "t1", WorkspaceID: "ws-a", Roles: []string{"staff"},
		Attributes: map[string]string{"entity_scope": "branch-a"},
	}
	pB := contracts.Principal{
		ID: "u2", TenantID: "t1", WorkspaceID: "ws-a", Roles: []string{"staff"},
		Attributes: map[string]string{"entity_scope": "branch-b"},
	}
	pWS := contracts.Principal{
		ID: "u1", TenantID: "t1", WorkspaceID: "ws-b", Roles: []string{"staff"},
		Attributes: map[string]string{"entity_scope": "branch-a"},
	}
	kA := answerCacheKey(pA, "dv1", "pv1", "ch1", "gia dich vu")
	kB := answerCacheKey(pB, "dv1", "pv1", "ch1", "gia dich vu")
	kWS := answerCacheKey(pWS, "dv1", "pv1", "ch1", "gia dich vu")
	if kA == kB {
		t.Fatal("cache key collided across different entity_scope attributes")
	}
	if kA == kWS {
		t.Fatal("cache key collided across different workspaces")
	}
}

func TestPlatformAdminFailClosedInProd(t *testing.T) {
	t.Setenv("EAIS_PLATFORM_ADMINS", "")
	t.Setenv("EAIS_ENV", "prod")
	tenantAdmin := contracts.Principal{ID: "u-tenant-admin", TenantID: "t1", Roles: []string{"admin"}}
	if isPlatformAdminAllowed(tenantAdmin) {
		t.Fatal("prod with empty EAIS_PLATFORM_ADMINS must fail-closed for tenant admins")
	}
	superAdmin := contracts.Principal{ID: "u-super", TenantID: "t1", Roles: []string{"platform_super_admin"}}
	if !isPlatformAdminAllowed(superAdmin) {
		t.Fatal("platform_super_admin role must be allowed")
	}
	delegatedSuper := contracts.Principal{
		ID: "u-super", TenantID: "t1", Roles: []string{"platform_super_admin"},
		ActedBy: &contracts.Actor{ID: "ak-1", Kind: contracts.PrincipalAgent},
	}
	if isPlatformAdminAllowed(delegatedSuper) {
		t.Fatal("delegated principal must never pass platform admin check")
	}
	t.Setenv("EAIS_PLATFORM_ADMINS", "u-root, u-tenant-admin")
	if !isPlatformAdminAllowed(tenantAdmin) {
		t.Fatal("listed platform admin must be allowed")
	}
	otherAdmin := contracts.Principal{ID: "u-other", TenantID: "t2", Roles: []string{"admin"}}
	if isPlatformAdminAllowed(otherAdmin) {
		t.Fatal("unlisted tenant admin must be denied when EAIS_PLATFORM_ADMINS is set")
	}
}
