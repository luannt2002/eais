package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/execution/sqlguard"
	"github.com/luannt2002/eais/intelligence/models"
	"github.com/luannt2002/eais/platform/pgstore"
)

type nl2sqlHTTPRequest struct {
	Question      string                  `json:"question"`
	DSNEnv        string                  `json:"dsn_env,omitempty"`
	Schema        sqlguard.SchemaSnapshot `json:"schema"`
	AllowedTables []string                `json:"allowed_tables"`
	MaxLimit      int                     `json:"max_limit,omitempty"`
	DryRun        *bool                   `json:"dry_run,omitempty"`
}

type sqlIntrospectHTTPRequest struct {
	DSNEnv        string   `json:"dsn_env"`
	AllowedTables []string `json:"allowed_tables"`
}

type modelSQLGenerator struct {
	gw        models.Gateway
	maxTokens int
}

func (g modelSQLGenerator) GenerateSQL(ctx context.Context, systemPrompt, userPrompt string) (string, error) {
	temp := 0.0
	draft, err := g.gw.Generate(ctx, models.Request{
		Question:    userPrompt,
		Role:        systemPrompt,
		RawPrompt:   true,
		Temperature: &temp,
		MaxTokens:   g.maxTokens,
	})
	if err != nil {
		return "", err
	}
	if draft.Model == "extractive" {
		return "", errors.New("chưa cấu hình model LLM sinh SQL (tenant đang chạy chế độ extractive)")
	}
	if strings.TrimSpace(draft.Text) == "" {
		return "", fmt.Errorf("model %q trả về phản hồi rỗng khi sinh SQL", draft.Model)
	}
	return draft.Text, nil
}

func (s *server) toolSQLIntrospect(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	var body sqlIntrospectHTTPRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "JSON introspect schema không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	var snap sqlguard.SchemaSnapshot
	var err error
	pack, ok, pErr := s.loadSQLPack(r.Context(), pr)
	if pErr != nil {
		s.writeSQLStoreError(w, pErr)
		return
	}
	if ok && strings.TrimSpace(body.DSNEnv) == "" {
		if directDSN, hasVault, derr := decryptSQLPackDSN(pr, pack); derr == nil && hasVault {
			snap, err = pgstore.IntrospectSchemaFromDSN(r.Context(), directDSN, body.AllowedTables)
		} else {
			snap, err = pgstore.IntrospectSchemaFromEnv(r.Context(), pack.DSNEnv, body.AllowedTables)
		}
	} else {
		snap, err = pgstore.IntrospectSchemaFromEnv(r.Context(), body.DSNEnv, body.AllowedTables)
	}
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"ok":    false,
			"error": err.Error(),
			"fault": contracts.FaultPolicy,
		})
		return
	}
	s.recordAudit(r.Context(), pr.TenantID, "sql.introspect", pr.ID, map[string]any{
		"tables": len(snap.Tables),
		"joins":  len(snap.Relationships),
	}, time.Now())
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"schema": snap,
	})
}

func (s *server) toolSQLGenerate(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	app, ok := s.appFor(pr)
	if !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	var body nl2sqlHTTPRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128<<10)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "JSON sinh SQL không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	if app.Model == nil {
		writeJSON(w, http.StatusServiceUnavailable, errBody{Error: "chưa cấu hình model LLM (EAIS_ANSWER_*) để sinh SQL", Fault: contracts.FaultCode})
		return
	}
	snap := body.Schema
	var runner sqlguard.ReadOnlyRunner
	if dsnEnv := strings.TrimSpace(body.DSNEnv); dsnEnv != "" {
		liveSnap, err := pgstore.IntrospectSchemaFromEnv(r.Context(), dsnEnv, body.AllowedTables)
		if err != nil {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
				"ok":    false,
				"error": err.Error(),
				"fault": contracts.FaultPolicy,
			})
			return
		}
		snap = sqlguard.MergeSchemaSemantic(liveSnap, body.Schema)
		runner = pgstore.ReadOnlySQLRunner{DSNEnv: dsnEnv}
	}
	dryRun := true
	if body.DryRun != nil {
		dryRun = *body.DryRun
	}
	res, err := sqlguard.GenerateAndValidateSQL(r.Context(), sqlguard.NL2SQLRequest{
		Question:      body.Question,
		AllowedTables: body.AllowedTables,
		MaxLimit:      body.MaxLimit,
		DryRun:        dryRun,
	}, snap, modelSQLGenerator{gw: app.Model}, runner)
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"ok":    false,
			"error": err.Error(),
			"fault": contracts.FaultPolicy,
		})
		return
	}
	s.recordAudit(r.Context(), pr.TenantID, "sql.generate", pr.ID, map[string]any{
		"tables":    res.Tables,
		"dry_run":   res.DryRun,
		"row_count": res.RowCount,
	}, time.Now())
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"result": res,
	})
}

type sqlPlanHTTPRequest struct {
	SessionID           string                     `json:"session_id,omitempty"`
	Question            string                     `json:"question"`
	DSNEnv              string                     `json:"dsn_env,omitempty"`
	Schema              sqlguard.SchemaSnapshot    `json:"schema"`
	AllowedTables       []string                   `json:"allowed_tables"`
	RequiredSlots       []string                   `json:"required_slots,omitempty"`
	EntityQuery         string                     `json:"entity_query,omitempty"`
	EntityID            string                     `json:"entity_id,omitempty"`
	EntityLookup        *sqlguard.EntityLookupSpec `json:"entity_lookup,omitempty"`
	TimeText            string                     `json:"time_text,omitempty"`
	Filters             map[string]string          `json:"filters,omitempty"`
	Breakdown           *sqlguard.BreakdownSpec    `json:"breakdown,omitempty"`
	RequireConfirmation bool                       `json:"require_confirmation,omitempty"`
	Confirm             bool                       `json:"confirm,omitempty"`
	MaxLimit            int                        `json:"max_limit,omitempty"`
	DryRun              *bool                      `json:"dry_run,omitempty"`
}

type sqlTemplateRunBody struct {
	DSNEnv string            `json:"dsn_env,omitempty"`
	Params map[string]string `json:"params"`
	DryRun *bool             `json:"dry_run,omitempty"`
}

type sqlCostPricing struct {
	promptPer1M     string
	completionPer1M string
}

const (
	defaultSQLPromptCostPer1M     = "0.15"
	defaultSQLCompletionCostPer1M = "0.60"
)

func loadSQLPricingFromEnv(getenv func(string) string) sqlCostPricing {
	pick := func(key, def string) string {
		if getenv == nil {
			return def
		}
		raw := strings.TrimSpace(getenv(key))
		if raw == "" {
			return def
		}
		if r, ok := new(big.Rat).SetString(raw); ok && r.Sign() >= 0 {
			return raw
		}
		return def
	}
	return sqlCostPricing{
		promptPer1M:     pick("EAIS_SQL_PROMPT_COST_PER_1M", defaultSQLPromptCostPer1M),
		completionPer1M: pick("EAIS_SQL_COMPLETION_COST_PER_1M", defaultSQLCompletionCostPer1M),
	}
}

func enrichSQLDiagnostic(diag *sqlguard.SQLDiagnostic, usage contracts.Usage, pricing sqlCostPricing) {
	total := usage.InputTokens + usage.OutputTokens
	if diag == nil || total <= 0 {
		return
	}
	pRate := pricing.promptPer1M
	if pRate == "" {
		pRate = defaultSQLPromptCostPer1M
	}
	cRate := pricing.completionPer1M
	if cRate == "" {
		cRate = defaultSQLCompletionCostPer1M
	}
	diag.Tokens = total
	if cost, ok := sqlguard.EstimateSQLRequestCostUSD(usage.InputTokens, usage.OutputTokens, pRate, cRate); ok {
		diag.CostUSD = cost
	}
}
