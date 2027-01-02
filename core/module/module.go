package module

import (
	"context"
	"io/fs"
	"net/http"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/pkg/guardrails"
)

type GenerateRequest struct {
	Question  string
	Role      string
	RawPrompt bool
}

type Row interface {
	Scan(dest ...any) error
}

type Rows interface {
	Next() bool
	Scan(dest ...any) error
	Err() error
	Close()
}

type TenantTx interface {
	Exec(ctx context.Context, sql string, args ...any) (int64, error)
	Query(ctx context.Context, sql string, args ...any) (Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) Row
}

type TenantTxRunner interface {
	RunTenantTx(ctx context.Context, tenantID contracts.TenantID, fn func(TenantTx) error) error
	Ready() bool
}

type RouteGuard func(capability string, h func(http.ResponseWriter, *http.Request, contracts.Principal)) http.HandlerFunc

type AuthHandler func(h func(http.ResponseWriter, *http.Request, contracts.Principal)) http.HandlerFunc

type PrincipalRateLimiter func(h func(http.ResponseWriter, *http.Request, contracts.Principal)) func(http.ResponseWriter, *http.Request, contracts.Principal)

type AuditRecorder func(ctx context.Context, tenantID contracts.TenantID, action, actorID string, detail map[string]any, at time.Time)

type ApprovalSubmitter func(ctx context.Context, tenantID contracts.TenantID, actorID, action, title string, payload map[string]any) (string, error)

type TenantChecker func(pr contracts.Principal) bool

type ModelCaller func(ctx context.Context, pr contracts.Principal, req GenerateRequest) (contracts.Draft, string, error)

type DLPResolver func(pr contracts.Principal) *guardrails.DLPGuard

type NavItem struct {
	ID           string   `json:"id"`
	Label        string   `json:"label"`
	Path         string   `json:"path"`
	Icon         string   `json:"icon,omitempty"`
	RequiredCaps []string `json:"required_caps,omitempty"`
}

type Manifest struct {
	Name         string    `json:"name"`
	Label        string    `json:"label"`
	Routes       []string  `json:"routes"`
	NavItems     []NavItem `json:"nav_items"`
	RequiredCaps []string  `json:"required_caps"`
}

type CoreDeps struct {
	DB             TenantTxRunner
	RequireCap     RouteGuard
	Authed         AuthHandler
	AdminOnly      AuthHandler
	LimitPrincipal PrincipalRateLimiter
	HasTenant      TenantChecker
	RecordAudit    AuditRecorder
	SubmitApproval ApprovalSubmitter
	CallModel      ModelCaller
	ResolveDLP     DLPResolver
	DefaultDLP     *guardrails.DLPGuard
	AskTimeout     time.Duration
	TenantsDir     string
}

type Module interface {
	Name() string
	Manifest() Manifest
	Capabilities() []string
	Migrations() fs.FS
	RegisterRoutes(mux *http.ServeMux, deps CoreDeps) error
	HealthCheck(ctx context.Context) error
}
