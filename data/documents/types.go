package documents

import (
	"context"
	"strings"

	"github.com/luannt2002/eais/core/contracts"
)

const (
	StatusApproved    = "approved"
	StatusDraft       = "draft"
	StatusNeedsReview = "needs_review"
	StatusSuperseded  = "superseded"

	WorkspaceScopePrefix = "ws:"
	BotScopePrefix       = "bot:"
	URLScopePrefix       = "url:"
	FileScopePrefix      = "file:"
)

type Document struct {
	ID, Tenant, Title, Summary, Body string
	ACL                              []string
	Version                          int
	Status                           string
	EffectiveFrom, EffectiveTo       string
	Scope                            []string
	Hold                             string
	RemovedColumns                   []string
	Dropped                          []string
}

type (
	NoticeKind    = contracts.KnowledgeNoticeKind
	VersionInfo   = contracts.DocumentVersionInfo
	VersionNotice = contracts.KnowledgeNotice
)

const (
	NoticeConflict    = contracts.NoticeVersionConflict
	NoticeNoEffective = contracts.NoticeNoEffectiveVersion
)

type agentIDKey struct{}

func WithAgentID(ctx context.Context, agentID string) context.Context {
	id := strings.TrimSpace(agentID)
	if id == "" {
		return ctx
	}
	return context.WithValue(ctx, agentIDKey{}, id)
}

func AgentIDFrom(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	v, _ := ctx.Value(agentIDKey{}).(string)
	return strings.TrimSpace(v)
}
