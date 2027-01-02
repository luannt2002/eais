package policy

import (
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/luannt2002/eais/core/contracts"
)

const DefaultRoleLevel = 10

const (
	CapDocumentsManage  = "documents.manage"
	CapConfigManage     = "config.manage"
	CapMembersManage    = "members.manage"
	CapApprovalsDecide  = "approvals.decide"
	CapComplianceExport = "compliance.export"
	CapSQLAdmin         = "sql.admin"
	CapToolsManage      = "tools.manage"
	CapKeysManage       = "keys.manage"
	CapRBACManage       = "rbac.manage"
	CapReportsManage    = "reports.manage"
	CapWorkflowsManage  = "workflows.manage"
	CapWorkspacesManage = "workspaces.manage"
	CapAgentsManage     = "agents.manage"
)

var validCRUDRights = map[string]struct{}{
	"create": {},
	"read":   {},
	"update": {},
	"delete": {},
	"export": {},
}

func ValidateCRUDRights(raw []string) ([]string, error) {
	if len(raw) == 0 {
		return []string{"read"}, nil
	}
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		right := strings.ToLower(strings.TrimSpace(item))
		if _, ok := validCRUDRights[right]; !ok {
			return nil, fmt.Errorf("invalid crud right %q (allowed: create, read, update, delete, export)", item)
		}
		if _, dup := seen[right]; !dup {
			seen[right] = struct{}{}
			out = append(out, right)
		}
	}
	slices.Sort(out)
	return out, nil
}

func IsCRUDSubset(child, parent []string) bool {
	if len(child) == 0 {
		return true
	}
	allowed := make(map[string]struct{}, len(parent))
	for _, r := range parent {
		allowed[strings.ToLower(strings.TrimSpace(r))] = struct{}{}
	}
	for _, r := range child {
		if _, ok := allowed[strings.ToLower(strings.TrimSpace(r))]; !ok {
			return false
		}
	}
	return true
}

var (
	dynCapMu             sync.RWMutex
	dynamicAdminCaps     = map[string]struct{}{}
	allAdminCapabilities = []string{
		CapApprovalsDecide,
		CapComplianceExport,
		CapConfigDraftTest,
		CapConfigManage,
		CapDocumentsManage,
		CapKeysManage,
		CapMembersManage,
		CapMetricsRead,
		CapRBACManage,
		CapReportsManage,
		CapSQLAdmin,
		CapToolsManage,
		CapWorkflowsManage,
		CapWorkspacesManage,
		CapAgentsManage,
	}
)

func RegisterCapabilities(caps ...string) {
	dynCapMu.Lock()
	defer dynCapMu.Unlock()
	for _, c := range caps {
		t := strings.TrimSpace(c)
		if t != "" {
			dynamicAdminCaps[t] = struct{}{}
		}
	}
}

func UnregisterCapabilities(caps ...string) {
	dynCapMu.Lock()
	defer dynCapMu.Unlock()
	for _, c := range caps {
		delete(dynamicAdminCaps, strings.TrimSpace(c))
	}
}

func AllAdminCapabilities() []string {
	dynCapMu.RLock()
	defer dynCapMu.RUnlock()
	seen := make(map[string]struct{}, len(allAdminCapabilities)+len(dynamicAdminCaps))
	for _, c := range allAdminCapabilities {
		seen[c] = struct{}{}
	}
	for c := range dynamicAdminCaps {
		seen[c] = struct{}{}
	}
	out := make([]string, 0, len(seen))
	for c := range seen {
		out = append(out, c)
	}
	slices.Sort(out)
	return out
}

type CapabilityDecision struct {
	Allowed    bool   `json:"allowed"`
	Capability string `json:"capability"`
	GrantedBy  string `json:"granted_by"`
	Reason     string `json:"reason"`
}

func (p Policy) CheckCapability(pr contracts.Principal, capability string) CapabilityDecision {
	if capability == "" {
		return CapabilityDecision{
			Allowed:   true,
			GrantedBy: "OPEN_AUTHENTICATED",
			Reason:    "no capability gate required",
		}
	}
	if p.Allows(pr, capability) {
		grantedBy := "EXPLICIT_CAPABILITY"
		if pr.IsDelegated() {
			grantedBy = "DELEGATED_CAPABILITY"
		}
		return CapabilityDecision{
			Allowed:    true,
			Capability: capability,
			GrantedBy:  grantedBy,
			Reason:     "granted by role capability",
		}
	}
	if p.HasScopeAll(pr) {
		return CapabilityDecision{
			Allowed:    true,
			Capability: capability,
			GrantedBy:  "ROLE_SCOPE_ALL",
			Reason:     "granted by full-scope administrative role",
		}
	}
	return CapabilityDecision{
		Allowed:    false,
		Capability: capability,
		GrantedBy:  "DENIED",
		Reason:     "missing required capability: " + capability,
	}
}

func (p Policy) EffectiveCapabilities(pr contracts.Principal) []string {
	base := p.CapabilitiesFor(pr)
	if !p.HasScopeAll(pr) {
		return base
	}
	adminCaps := AllAdminCapabilities()
	seen := make(map[string]struct{}, len(base)+len(adminCaps))
	for _, c := range base {
		seen[c] = struct{}{}
	}
	for _, c := range adminCaps {
		seen[c] = struct{}{}
	}
	out := make([]string, 0, len(seen))
	for c := range seen {
		out = append(out, c)
	}
	slices.Sort(out)
	return out
}
