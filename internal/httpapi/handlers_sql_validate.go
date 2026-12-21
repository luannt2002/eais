package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/observability/traces"
	"github.com/luannt2002/eais/pkg/sqlguard"
)

type sqlValidateBody struct {
	SQL              string   `json:"sql"`
	AllowedTables    []string `json:"allowed_tables,omitempty"`
	WritePolicy      string   `json:"write_policy,omitempty"`
	SensitiveColumns []string `json:"sensitive_columns,omitempty"`
}

func requireDelegatedScope(w http.ResponseWriter, pr contracts.Principal, allowed ...string) bool {
	if !pr.IsDelegated() || pr.ActedBy == nil {
		return true
	}
	for _, have := range pr.ActedBy.Scopes {
		clean := strings.TrimSpace(have)
		if clean == contracts.ScopeInheritAll {
			return true
		}
		for _, want := range allowed {
			if strings.EqualFold(clean, want) {
				return true
			}
		}
	}
	writeJSON(w, http.StatusForbidden, errBody{Error: "khóa Agent thiếu quyền thực hiện thao tác này", Fault: contracts.FaultPolicy})
	return false
}

func (s *server) toolSQLValidate(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	if !requireDelegatedScope(w, pr, "sql.read", "metrics.read") {
		return
	}
	var body sqlValidateBody
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "JSON kiểm tra SQL không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	extraSens := body.SensitiveColumns
	if len(extraSens) == 0 {
		pack, ok, pErr := s.loadSQLPack(r.Context(), pr)
		if pErr != nil {
			fault, msg := traces.SanitizeError(pErr)
			writeJSON(w, contracts.HTTPStatus(pErr), errBody{Error: msg, Fault: publicFault(fault)})
			return
		}
		if ok {
			extraSens = pack.SensitiveColumns
			if len(body.AllowedTables) == 0 {
				body.AllowedTables = pack.AllowedTables
			}
			if strings.TrimSpace(body.WritePolicy) == "" {
				body.WritePolicy = string(pack.WritePolicy)
			}
		}
	}
	wp, err := sqlguard.ParseWritePolicy(body.WritePolicy)
	if err != nil {
		s.recordAudit(r.Context(), pr.TenantID, "sql.validate.blocked", pr.ID, map[string]any{"reason": err.Error()}, time.Now())
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"ok":    false,
			"error": err.Error(),
			"fault": contracts.FaultPolicy,
		})
		return
	}
	prep, err := sqlguard.ValidateSQLWithPolicy(body.SQL, wp, body.AllowedTables, sqlguard.DefaultLimit, extraSens...)
	if err != nil {
		s.recordAudit(r.Context(), pr.TenantID, "sql.validate.blocked", pr.ID, map[string]any{"write_policy": string(wp), "reason": err.Error()}, time.Now())
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"ok":    false,
			"error": err.Error(),
			"fault": contracts.FaultPolicy,
		})
		return
	}
	s.recordAudit(r.Context(), pr.TenantID, "sql.validate", pr.ID, map[string]any{
		"write_policy": string(wp),
		"tables":       prep.Tables,
	}, time.Now())
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"write_policy": string(wp),
		"prepared_sql": sqlguard.WrapReadOnlyLimit(prep.SQL, sqlguard.DefaultLimit, sqlguard.MaxLimit),
		"tables":       prep.Tables,
		"has_star":     prep.HasStar,
	})
}
