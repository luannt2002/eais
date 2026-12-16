package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
	gw models.Gateway
}

func (g modelSQLGenerator) GenerateSQL(ctx context.Context, systemPrompt, userPrompt string) (string, error) {
	temp := 0.0
	draft, err := g.gw.Generate(ctx, models.Request{
		Question:    userPrompt,
		Role:        systemPrompt,
		RawPrompt:   true,
		Temperature: &temp,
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
	snap, err := pgstore.IntrospectSchemaFromEnv(r.Context(), body.DSNEnv, body.AllowedTables)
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

func enrichSQLDiagnostic(diag *sqlguard.SQLDiagnostic, usage contracts.Usage) {
	total := usage.InputTokens + usage.OutputTokens
	if diag == nil || total <= 0 {
		return
	}
	diag.Tokens = total
	if cost, ok := sqlguard.EstimateSQLRequestCostUSD(usage.InputTokens, usage.OutputTokens, "0.15", "0.60"); ok {
		diag.CostUSD = cost
	}
}
