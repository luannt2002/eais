package policy

import (
	"slices"
	"testing"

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
