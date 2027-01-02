package httpapi

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/module"
	"github.com/luannt2002/eais/intelligence/models"
	"github.com/luannt2002/eais/internal/config"
	"github.com/luannt2002/eais/internal/runtime"
	"github.com/luannt2002/eais/pkg/guardrails"
)

func NewHandlerWithModules(a *runtime.App, principals map[string]contracts.Principal, log *slog.Logger, cfg config.Config, mods []module.Module) (http.Handler, error) {
	if log == nil {
		log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	srv, err := newServerWithConfig(a, principals, log, cfg)
	if err != nil {
		return nil, err
	}
	reg, err := module.NewRegistry(mods, cfg.Features.EnabledModules)
	if err != nil {
		return nil, err
	}
	srv.modules = reg
	return srv.handler(), nil
}

type tenantRunnerProvider interface {
	TenantRunner() module.TenantTxRunner
}

func (s *server) buildModuleDeps() module.CoreDeps {
	var dbRunner module.TenantTxRunner
	if prov, ok := any(s.st).(tenantRunnerProvider); ok {
		dbRunner = prov.TenantRunner()
	}
	return module.CoreDeps{
		DB:         dbRunner,
		RequireCap: s.requireCap,
		Authed:     s.authed,
		AdminOnly:  s.adminOnly,
		LimitPrincipal: func(h func(http.ResponseWriter, *http.Request, contracts.Principal)) func(http.ResponseWriter, *http.Request, contracts.Principal) {
			return s.limitPrincipal(s.askLimiter, h)
		},
		HasTenant: func(pr contracts.Principal) bool {
			_, ok := s.appFor(pr)
			return ok
		},
		RecordAudit: s.recordAudit,
		SubmitApproval: func(ctx context.Context, tenantID contracts.TenantID, actorID, action, title string, payload map[string]any) (string, error) {
			if s.approvals == nil {
				return "", nil
			}
			rec, err := s.approvals.Submit(ctx, tenantID, actorID, action, title, payload)
			if err != nil {
				return "", err
			}
			return rec.ID, nil
		},
		CallModel: func(ctx context.Context, pr contracts.Principal, req module.GenerateRequest) (contracts.Draft, string, error) {
			app, ok := s.appFor(pr)
			if !ok || app.Model == nil {
				return contracts.Draft{}, "", fmt.Errorf("máy chủ chưa cấu hình LLM gateway cho tenant này")
			}
			draft, err := app.Model.Generate(ctx, models.Request{
				Question:  req.Question,
				Role:      req.Role,
				RawPrompt: req.RawPrompt,
			})
			if err != nil {
				return contracts.Draft{}, "", err
			}
			name := draft.Model
			if name == "" {
				name = app.Model.Name
			}
			return draft, name, nil
		},
		ResolveDLP: func(pr contracts.Principal) *guardrails.DLPGuard {
			if app, ok := s.appFor(pr); ok && app.DLP != nil {
				return app.DLP
			}
			return s.toolDLP
		},
		DefaultDLP: s.toolDLP,
		AskTimeout: s.askTimeout,
		TenantsDir: s.tenantsDir,
	}
}

func (s *server) capabilitiesGet(w http.ResponseWriter, _ *http.Request, pr contracts.Principal) {
	manifests := s.modules.Manifests()
	enabled := s.modules.Names()
	var principalCaps []string
	if a, ok := s.appFor(pr); ok && a.RT != nil {
		principalCaps = a.RT.Policy.EffectiveCapabilities(pr)
	}
	if principalCaps == nil {
		principalCaps = []string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"tenant_id":              pr.TenantID,
		"enabled_modules":        enabled,
		"modules":                manifests,
		"principal_capabilities": principalCaps,
		"generated_at":           time.Now().UTC().Format(time.RFC3339),
	})
}
