package httpapi

import (
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/policy"
)

func fullAccess(pol policy.Policy, pr contracts.Principal) bool {
	if pr.IsDelegated() {
		return false
	}
	all := map[string]bool{}
	for _, name := range pol.RoleNames() {
		rd, _ := pol.Role(name)
		for _, c := range rd.Capabilities {
			all[c] = true
		}
	}
	for _, role := range pr.Roles {
		rd, ok := pol.Role(role)
		if !ok || rd.Scope != "all" {
			continue
		}
		have := map[string]bool{}
		for _, c := range rd.Capabilities {
			have[c] = true
		}
		if len(have) == len(all) {
			return true
		}
	}
	return false
}
