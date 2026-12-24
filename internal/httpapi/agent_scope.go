package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/documents"
	"github.com/luannt2002/eais/execution/pipeline"
	"github.com/luannt2002/eais/observability/traces"
)

type cachedCatalogEntry struct {
	text      string
	expiresAt time.Time
}

var (
	catalogCacheMu sync.RWMutex
	catalogCache   = map[string]cachedCatalogEntry{}
)

func invalidateCatalogCacheForTenant(tenantID contracts.TenantID) {
	prefix := string(tenantID) + "|"
	catalogCacheMu.Lock()
	for k := range catalogCache {
		if strings.HasPrefix(k, prefix) {
			delete(catalogCache, k)
		}
	}
	catalogCacheMu.Unlock()
	invalidateDirectCorpusCacheForTenant(tenantID)
}

func principalCatalogACLKey(pr contracts.Principal, full bool) string {
	if full {
		return "full"
	}
	roles := slices.Clone(pr.Roles)
	slices.Sort(roles)
	sum := sha256.Sum256([]byte(pr.ID + "\x00" + strings.Join(roles, ",")))
	return hex.EncodeToString(sum[:8])
}

var safeAgentHintRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$`)

func sanitizeAgentHint(raw string) string {
	v := strings.TrimSpace(raw)
	if !safeAgentHintRe.MatchString(v) {
		return ""
	}
	return v
}

func resolveRequestAgentID(r *http.Request, pr contracts.Principal) string {
	if pr.ActedBy != nil {
		if bound := sanitizeAgentHint(pr.ActedBy.ID); bound != "" {
			return bound
		}
	}
	if r == nil {
		return ""
	}
	return sanitizeAgentHint(r.Header.Get("X-Agent-Hint"))
}

func sanitizeScopeMeta(raw string, maxLen int) string {
	v := strings.TrimSpace(raw)
	v = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, v)
	if len(v) > maxLen {
		v = v[:maxLen]
	}
	return v
}

func (s *server) canAccessDocumentWorkspace(ctx context.Context, pr contracts.Principal, docWorkspaceID string) bool {
	if s.fullAccess(pr) {
		return true
	}
	docWS := strings.TrimSpace(docWorkspaceID)
	if docWS == "" {
		return true
	}
	if prWS := strings.TrimSpace(string(pr.WorkspaceID)); prWS != "" {
		return prWS == docWS
	}
	ws, ok := any(s.st).(workspaceStore)
	if !ok {
		return false
	}
	a, okApp := s.appFor(pr)
	if !okApp {
		return false
	}
	return s.ensureWorkspaceAccess(ctx, ws, pr, a.RT.Policy.RoleLevel(pr), docWS)
}

type workspaceAgentRuntimeCfg struct {
	rolePrompt       string
	piiMode          string
	outOfScopeMsg    string
	noKnowledgeMsg   string
	catalogOverride  string
	verificationMode string
	noCJKLeak        bool
}

func (c workspaceAgentRuntimeCfg) configHash() string {
	cjk := "0"
	if c.noCJKLeak {
		cjk = "1"
	}
	raw := c.rolePrompt + "\x00" + c.piiMode + "\x00" + c.outOfScopeMsg + "\x00" + c.noKnowledgeMsg + "\x00" + c.catalogOverride + "\x00" + c.verificationMode + "\x00" + cjk
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:8])
}

func (s *server) resolveWorkspaceAgentConfig(ctx context.Context, pr contracts.Principal) workspaceAgentRuntimeCfg {
	wid := strings.TrimSpace(string(pr.WorkspaceID))
	if wid == "" {
		return workspaceAgentRuntimeCfg{}
	}
	as, ok := s.st.(agentStore)
	if !ok {
		return workspaceAgentRuntimeCfg{}
	}
	rows, err := as.ListVisibleAgents(ctx, pr.TenantID, wid, pr.ID, 100, true)
	if err != nil {
		return workspaceAgentRuntimeCfg{}
	}
	targetAgentID := documents.AgentIDFrom(ctx)
	var fb workspaceAgentRuntimeCfg
	var hasFB bool
	for _, ag := range rows {
		st := strings.ToLower(strings.TrimSpace(ag.Status))
		if st == "disabled" || st == "archived" || st == "inactive" {
			continue
		}
		cfg := workspaceAgentRuntimeCfg{
			rolePrompt:       strings.TrimSpace(ag.SystemPrompt),
			piiMode:          strings.TrimSpace(ag.HarnessConfig.PIIMaskMode),
			outOfScopeMsg:    strings.TrimSpace(ag.HarnessConfig.OutOfScopeMessage),
			noKnowledgeMsg:   strings.TrimSpace(ag.HarnessConfig.NoKnowledgeMessage),
			catalogOverride:  strings.TrimSpace(ag.HarnessConfig.CatalogOverride),
			verificationMode: strings.TrimSpace(ag.HarnessConfig.VerificationMode),
			noCJKLeak:        ag.HarnessConfig.NoCJKLeak,
		}
		hasAny := cfg.rolePrompt != "" || cfg.piiMode != "" || cfg.outOfScopeMsg != "" || cfg.noKnowledgeMsg != "" || cfg.catalogOverride != "" || cfg.verificationMode != "" || cfg.noCJKLeak
		if targetAgentID != "" && ag.AgentID == targetAgentID {
			return cfg
		}
		if (st == "" || st == "active") && hasAny && targetAgentID == "" {
			return cfg
		}
		if !hasFB && hasAny {
			fb = cfg
			hasFB = true
		}
	}
	if targetAgentID != "" {
		return workspaceAgentRuntimeCfg{}
	}
	return fb
}

func (s *server) enrichAskContext(ctx context.Context, pr contracts.Principal, conversationID string) (context.Context, string, string) {
	if conversationID != "" {
		ctx = traces.WithConversationID(ctx, conversationID)
	}
	acfg := s.resolveWorkspaceAgentConfig(ctx, pr)
	if acfg.rolePrompt != "" {
		ctx = pipeline.WithAgentRole(ctx, acfg.rolePrompt)
	}
	if acfg.piiMode != "" {
		ctx = pipeline.WithPIIMaskMode(ctx, acfg.piiMode)
	} else if acfg.rolePrompt != "" {
		ctx = pipeline.WithPIIMaskMode(ctx, pipeline.PIIMaskOff)
	}
	if acfg.verificationMode != "" {
		ctx = pipeline.WithVerificationMode(ctx, acfg.verificationMode)
	}
	if acfg.noCJKLeak {
		ctx = pipeline.WithNoCJKLeak(ctx, true)
	}
	turns, summary := s.roomHistory(ctx, pr.TenantID, conversationID, 20)
	ctx = pipeline.WithRoomHistory(ctx, turns)
	ctx = pipeline.WithRoomSummary(ctx, summary)
	if strings.TrimSpace(string(pr.WorkspaceID)) != "" || documents.AgentIDFrom(ctx) != "" {
		ctx = pipeline.WithFullTextOnly(ctx, true)
	}
	if directEv := s.buildBotDirectCorpus(ctx, pr); len(directEv) > 0 {
		ctx = pipeline.WithDirectCorpus(ctx, directEv)
	}
	return ctx, acfg.outOfScopeMsg, acfg.noKnowledgeMsg
}
