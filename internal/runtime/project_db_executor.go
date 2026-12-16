package runtime

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/execution/sqlguard"
	"github.com/luannt2002/eais/intelligence/models"
	"github.com/luannt2002/eais/platform/pgstore"
)

type sqlPackReader interface {
	GetSQLPack(ctx context.Context, tenantID contracts.TenantID, ws contracts.WorkspaceID) (sqlguard.SQLPack, bool, error)
	ListSQLTemplates(ctx context.Context, tenantID contracts.TenantID, ws contracts.WorkspaceID) ([]sqlguard.SQLReportTemplate, error)
	GetSQLSession(ctx context.Context, tenantID contracts.TenantID, ws contracts.WorkspaceID, sessionID string) (sqlguard.SQLSessionState, bool, error)
	SaveSQLSession(ctx context.Context, tenantID contracts.TenantID, ws contracts.WorkspaceID, st sqlguard.SQLSessionState) error
}

type sqlAuditRecorder interface {
	RecordSQLAudit(ctx context.Context, tenantID contracts.TenantID, action, actor string, meta map[string]any, at time.Time)
}

type ProjectDBExecutor struct {
	st     sqlPackReader
	model  models.Gateway
	audit  sqlAuditRecorder
	runner sqlguard.ReadOnlyRunner
}

func NewProjectDBExecutor(st Store, model models.Gateway) *ProjectDBExecutor {
	sr, ok := any(st).(sqlPackReader)
	if !ok || sr == nil {
		return nil
	}
	aud, _ := any(st).(sqlAuditRecorder)
	return &ProjectDBExecutor{st: sr, model: model, audit: aud}
}

type rawModelSQLGen struct {
	gw models.Gateway
}

func (g rawModelSQLGen) GenerateSQL(ctx context.Context, systemPrompt, userPrompt string) (string, error) {
	if g.gw == nil {
		return "", sqlguard.ErrNoGenerator
	}
	temp := 0.0
	d, err := g.gw.Generate(ctx, models.Request{
		Question:    userPrompt,
		Role:        systemPrompt,
		RawPrompt:   true,
		Temperature: &temp,
	})
	if err != nil {
		return "", err
	}
	if d.Model == "extractive" {
		return "", fmt.Errorf("chưa cấu hình model LLM sinh SQL (chế độ extractive)")
	}
	return d.Text, nil
}

func (e *ProjectDBExecutor) TryStructuredQuery(ctx context.Context, pr contracts.Principal, sessionID, question string) (bool, string, error) {
	if e == nil || e.st == nil || strings.TrimSpace(question) == "" {
		return false, "", nil
	}
	pack, ok, err := e.st.GetSQLPack(ctx, pr.TenantID, pr.WorkspaceID)
	if err != nil || !ok || len(pack.AllowedTables) == 0 {
		return false, "", nil
	}
	rowScope := sqlguard.ExtractRowScopeFilters(pack.RowScopeRules, pr.Attributes)
	runner := e.runner
	if runner == nil && strings.TrimSpace(pack.DSNEnv) != "" {
		runner = pgstore.ReadOnlySQLRunner{DSNEnv: pack.DSNEnv}
	}
	tpls, _ := e.st.ListSQLTemplates(ctx, pr.TenantID, pr.WorkspaceID)
	if tpl, matched := sqlguard.MatchTemplateForQuestion(tpls, question); matched {
		if sqlStr, logicStr, rerr := sqlguard.RenderTemplateSQL(tpl, map[string]string{"time_text": question}, time.Now()); rerr == nil {
			if err := sqlguard.VerifyRowScope(sqlStr, rowScope); err != nil {
				e.logBlocked(ctx, pr, question, err)
				return true, fmt.Sprintf("Truy vấn bị từ chối bởi chính sách bảo mật: %v", err), nil
			}
			if runner != nil {
				if _, rows, qerr := runner.QueryReadOnly(ctx, sqlStr); qerr == nil {
					for i, r := range rows {
						rows[i] = sqlguard.StripSensitiveRowWithExtra(r, pack.SensitiveColumns)
					}
					if sum := sqlguard.FormatBreakdownSummary(rows, pack.Breakdown); sum != "" {
						return true, sum, nil
					}
					return true, fmt.Sprintf("%s (rows=%d)\nSQL: %s", logicStr, len(rows), sqlStr), nil
				}
			}
			return true, fmt.Sprintf("%s\nSQL: %s", logicStr, sqlStr), nil
		}
	}
	var prevEntityID, prevEntityQuery, prevTimeText string
	prevBreakdown := pack.Breakdown
	if strings.TrimSpace(sessionID) != "" {
		if prev, found, serr := e.st.GetSQLSession(ctx, pr.TenantID, pr.WorkspaceID, sessionID); serr == nil && found {
			prevEntityID = prev.EntityID
			prevEntityQuery = prev.EntityQuery
			prevTimeText = prev.TimeText
			if prev.Breakdown != nil {
				prevBreakdown = prev.Breakdown
			}
		}
	}
	plan, err := sqlguard.PlanSQLWorkflow(ctx, sqlguard.SQLWorkflowRequest{
		SessionID:        sessionID,
		Question:         question,
		AllowedTables:    pack.AllowedTables,
		RequiredSlots:    pack.RequiredSlots,
		SlotSpecs:        pack.SlotSpecs,
		EntityID:         prevEntityID,
		EntityQuery:      prevEntityQuery,
		TimeText:         prevTimeText,
		EntityLookups:    pack.EntityLookups,
		RowScopeFilters:  rowScope,
		SensitiveColumns: pack.SensitiveColumns,
		Breakdown:        prevBreakdown,
		DryRun:           runner == nil,
	}, pack.SchemaSnapshot(), rawModelSQLGen{gw: e.model}, runner, time.Now())
	if err != nil {
		e.logBlocked(ctx, pr, question, err)
		return true, fmt.Sprintf("Truy vấn bị từ chối bởi chính sách bảo mật: %v", err), nil
	}
	if strings.TrimSpace(sessionID) != "" {
		_ = e.st.SaveSQLSession(ctx, pr.TenantID, pr.WorkspaceID, sqlguard.SQLSessionState{
			SessionID:    sessionID,
			TenantID:     sqlguard.ScopeKey(string(pr.TenantID), string(pr.WorkspaceID)),
			LastQuestion: question,
			EntityID:     prevEntityID,
			EntityQuery:  prevEntityQuery,
			TimeText:     prevTimeText,
			Breakdown:    prevBreakdown,
			UpdatedAt:    time.Now().UTC(),
		})
	}
	switch plan.Status {
	case "needs_clarification":
		if len(plan.Clarifications) > 0 {
			c := plan.Clarifications[0]
			if len(c.Options) > 0 {
				return true, fmt.Sprintf("%s (%s)", c.Question, strings.Join(c.Options, ", ")), nil
			}
			return true, c.Question, nil
		}
	case "executed":
		if plan.SummaryText != "" {
			return true, plan.SummaryText, nil
		}
	case "ready":
		return true, fmt.Sprintf("%s\nSQL: %s", plan.HumanLogic, plan.SQL), nil
	}
	return false, "", nil
}

func (e *ProjectDBExecutor) logBlocked(ctx context.Context, pr contracts.Principal, question string, err error) {
	if e.audit == nil {
		return
	}
	e.audit.RecordSQLAudit(ctx, pr.TenantID, "sql.plan.blocked", pr.ID, map[string]any{
		"scope":    sqlguard.ScopeKey(string(pr.TenantID), string(pr.WorkspaceID)),
		"question": question,
		"error":    err.Error(),
	}, time.Now().UTC())
}
