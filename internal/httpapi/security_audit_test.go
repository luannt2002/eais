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
