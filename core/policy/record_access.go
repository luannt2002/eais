package policy

import (
	"fmt"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
)

type AccessLevel string

const (
	AccessNone AccessLevel = "NONE"
	AccessRead AccessLevel = "READ"
	AccessEdit AccessLevel = "EDIT"
	AccessFull AccessLevel = "FULL"
)

var accessLevelRank = map[AccessLevel]int{
	AccessNone: 0,
	AccessRead: 1,
	AccessEdit: 2,
	AccessFull: 3,
}

func ParseAccessLevel(raw string) (AccessLevel, bool) {
	lvl := AccessLevel(strings.ToUpper(strings.TrimSpace(raw)))
	_, ok := accessLevelRank[lvl]
	return lvl, ok
}

func (l AccessLevel) Rank() int {
	return accessLevelRank[l]
}

func (l AccessLevel) Satisfies(required AccessLevel) bool {
	return l.Rank() >= required.Rank() && required.Rank() > 0
}

func NormalizeOrgPath(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", fmt.Errorf("org path must not be empty")
	}
	if !strings.HasPrefix(trimmed, "/") {
		trimmed = "/" + trimmed
	}
	if !strings.HasSuffix(trimmed, "/") {
		trimmed += "/"
	}
	if strings.Contains(trimmed, "//") || strings.Contains(trimmed, "..") {
		return "", fmt.Errorf("invalid org path %q", raw)
	}
	parts := strings.Split(strings.Trim(trimmed, "/"), "/")
	for _, seg := range parts {
		if seg == "" {
			return "", fmt.Errorf("invalid org path segment in %q", raw)
		}
		for i := 0; i < len(seg); i++ {
			c := seg[i]
			ok := (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' || c == '_'
			if !ok {
				return "", fmt.Errorf("org path segment %q must be lowercase [a-z0-9_-]", seg)
			}
		}
	}
	return trimmed, nil
}

func IsSubordinatePath(managerPath, targetPath string) bool {
	if managerPath == "" || targetPath == "" {
		return false
	}
	if !strings.HasPrefix(managerPath, "/") || !strings.HasSuffix(managerPath, "/") {
		return false
	}
	if !strings.HasPrefix(targetPath, "/") || !strings.HasSuffix(targetPath, "/") {
		return false
	}
	return len(targetPath) > len(managerPath) && strings.HasPrefix(targetPath, managerPath)
}

type ManualShareGrant struct {
	GranteeSub string
	Level      AccessLevel
	ExpiresAt  *time.Time
}

type RecordAccessInput struct {
	Principal         contracts.Principal
	RequiredCap       string
	RequiredLevel     AccessLevel
	OwnerID           string
	ActorOrgPath      string
	OwnerOrgPath      string
	SubordinateAccess AccessLevel
	ManualShares      []ManualShareGrant
	Now               time.Time
}

type RecordAccessDecision struct {
	Allowed   bool        `json:"allowed"`
	Level     AccessLevel `json:"level"`
	GrantedBy string      `json:"granted_by"`
	Reason    string      `json:"reason"`
}

func (p Policy) EvaluateRecordAccess(in RecordAccessInput) RecordAccessDecision {
	reqLevel := in.RequiredLevel
	if reqLevel == "" {
		reqLevel = AccessRead
	}
	if p.HasScopeAll(in.Principal) {
		return RecordAccessDecision{
			Allowed:   true,
			Level:     AccessFull,
			GrantedBy: "ADMIN_SCOPE_ALL",
			Reason:    "full-scope administrative role bypass",
		}
	}
	if in.RequiredCap != "" && !p.Allows(in.Principal, in.RequiredCap) {
		return RecordAccessDecision{
			Allowed:   false,
			Level:     AccessNone,
			GrantedBy: "MODULE_GATE_DENY",
			Reason:    "missing module capability: " + in.RequiredCap,
		}
	}
	if in.OwnerID != "" && in.OwnerID == in.Principal.ID {
		return RecordAccessDecision{
			Allowed:   AccessFull.Satisfies(reqLevel),
			Level:     AccessFull,
			GrantedBy: "OWNER",
			Reason:    "principal owns the record",
		}
	}
	bestLevel := AccessNone
	bestBy := "DENIED"
	bestReason := "no matching hierarchy or manual share grant"

	if IsSubordinatePath(in.ActorOrgPath, in.OwnerOrgPath) && in.SubordinateAccess.Rank() > bestLevel.Rank() {
		bestLevel = in.SubordinateAccess
		bestBy = "HIERARCHY"
		bestReason = "manager org path covers subordinate record"
	}
	now := in.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	for _, share := range in.ManualShares {
		if share.GranteeSub != in.Principal.ID {
			continue
		}
		if share.ExpiresAt != nil && !share.ExpiresAt.After(now) {
			continue
		}
		if share.Level.Rank() > bestLevel.Rank() {
			bestLevel = share.Level
			bestBy = "MANUAL_SHARE"
			bestReason = "explicit manual share grant"
		}
	}
	return RecordAccessDecision{
		Allowed:   bestLevel.Satisfies(reqLevel),
		Level:     bestLevel,
		GrantedBy: bestBy,
		Reason:    bestReason,
	}
}
