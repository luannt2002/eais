package httpapi

import (
	"context"
	"net/http"
	"regexp"
	"strings"

	"github.com/luannt2002/eais/core/contracts"
)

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
