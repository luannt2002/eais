package policy

import (
	"fmt"
	"slices"
	"strings"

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

type AgentType string

const (
	AgentRAGChatbot AgentType = "rag_chatbot"
	AgentDBAnalyst  AgentType = "db_analyst"
)

var validAgentTypes = map[AgentType]struct{}{
	AgentRAGChatbot: {},
	AgentDBAnalyst:  {},
}

func ParseAgentType(raw string) (AgentType, bool) {
	t := AgentType(strings.ToLower(strings.TrimSpace(raw)))
	_, ok := validAgentTypes[t]
	return t, ok
}

type AgentStatus string

const (
	AgentStatusDraft    AgentStatus = "draft"
	AgentStatusActive   AgentStatus = "active"
	AgentStatusPaused   AgentStatus = "paused"
	AgentStatusArchived AgentStatus = "archived"
)

var validAgentStatuses = map[AgentStatus]struct{}{
	AgentStatusDraft:    {},
	AgentStatusActive:   {},
	AgentStatusPaused:   {},
	AgentStatusArchived: {},
}

func ParseAgentStatus(raw string) (AgentStatus, bool) {
	s := AgentStatus(strings.ToLower(strings.TrimSpace(raw)))
	_, ok := validAgentStatuses[s]
	return s, ok
}

type SourceType string

const (
	SourceFile     SourceType = "file"
	SourceURL      SourceType = "url"
	SourceDatabase SourceType = "database"
)

var validSourceTypes = map[SourceType]struct{}{
	SourceFile:     {},
	SourceURL:      {},
	SourceDatabase: {},
}

func ParseSourceType(raw string) (SourceType, bool) {
	t := SourceType(strings.ToLower(strings.TrimSpace(raw)))
	_, ok := validSourceTypes[t]
	return t, ok
}

var allowedSourcesByAgentType = map[AgentType]map[SourceType]struct{}{
	AgentRAGChatbot: {SourceFile: {}, SourceURL: {}},
	AgentDBAnalyst:  {SourceDatabase: {}},
}

func AgentAllowsSourceType(at AgentType, st SourceType) bool {
	allowed, ok := allowedSourcesByAgentType[at]
	if !ok {
		return false
	}
	_, match := allowed[st]
	return match
}

func CheckAgentReadiness(at AgentType, activeSources []SourceType) error {
	has := make(map[SourceType]bool, len(activeSources))
	for _, st := range activeSources {
		has[st] = true
	}
	switch at {
	case AgentRAGChatbot:
		if !has[SourceFile] && !has[SourceURL] {
			return fmt.Errorf("Bot loại rag_chatbot cần gắn ít nhất 1 nguồn Tài liệu (file) hoặc Đường dẫn (url) trước khi kích hoạt")
		}
	case AgentDBAnalyst:
		if !has[SourceDatabase] {
			return fmt.Errorf("Bot loại db_analyst cần gắn ít nhất 1 nguồn Database (trạng thái active) trước khi kích hoạt")
		}
	default:
		return fmt.Errorf("loại Bot không hợp lệ: %q (chỉ hỗ trợ rag_chatbot, db_analyst)", at)
	}
	return nil
}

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

var allAdminCapabilities = []string{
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
	seen := make(map[string]struct{}, len(base)+len(allAdminCapabilities))
	for _, c := range base {
		seen[c] = struct{}{}
	}
	for _, c := range allAdminCapabilities {
		seen[c] = struct{}{}
	}
	out := make([]string, 0, len(seen))
	for c := range seen {
		out = append(out, c)
	}
	slices.Sort(out)
	return out
}
