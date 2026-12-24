package runtime

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/execution/dataguard"
	"github.com/luannt2002/eais/execution/nl2sql"
	"github.com/luannt2002/eais/intelligence/models"
	pgstore "github.com/luannt2002/eais/internal/store/pg"
	"github.com/luannt2002/eais/pkg/keyvault"
	"github.com/luannt2002/eais/pkg/sqlguard"
)

type sqlPackReader interface {
	GetSQLPack(ctx context.Context, tenantID contracts.TenantID, ws contracts.WorkspaceID) (nl2sql.SQLPack, bool, error)
	ListSQLTemplates(ctx context.Context, tenantID contracts.TenantID, ws contracts.WorkspaceID) ([]nl2sql.SQLReportTemplate, error)
	GetSQLSession(ctx context.Context, tenantID contracts.TenantID, ws contracts.WorkspaceID, sessionID string) (nl2sql.SQLSessionState, bool, error)
	SaveSQLSession(ctx context.Context, tenantID contracts.TenantID, ws contracts.WorkspaceID, st nl2sql.SQLSessionState) error
}

type sqlAuditRecorder interface {
	RecordSQLAudit(ctx context.Context, tenantID contracts.TenantID, action, actor string, meta map[string]any, at time.Time)
}

type ProjectDBExecutor struct {
	st          sqlPackReader
	model       models.Gateway
	audit       sqlAuditRecorder
	runner      sqlguard.ReadOnlyRunner
	drivers     *dataguard.DriverRegistry
	resultCache *nl2sql.TemplateResultCache
	packCache   *sqlPackCache
	now         func() time.Time
}

func NewProjectDBExecutor(st Store, model models.Gateway) *ProjectDBExecutor {
	sr, ok := any(st).(sqlPackReader)
	if !ok || sr == nil {
		return nil
	}
	aud, _ := any(st).(sqlAuditRecorder)
	return &ProjectDBExecutor{
		st:          sr,
		model:       model,
		audit:       aud,
		drivers:     NewDefaultDriverRegistry(),
		resultCache: nl2sql.NewTemplateResultCache(nl2sql.DefaultTemplateResultTTL),
		packCache:   newSQLPackCache(defaultSQLPackCacheTTL),
	}
}

func (e *ProjectDBExecutor) currentTime() time.Time {
	if e != nil && e.now != nil {
		return e.now()
	}
	return time.Now()
}

func (e *ProjectDBExecutor) InvalidateTenantCache(tenantID contracts.TenantID) {
	if e == nil {
		return
	}
	if e.resultCache != nil {
		e.resultCache.InvalidateTenant(string(tenantID))
	}
	e.packCache.invalidateTenant(string(tenantID))
}

func (e *ProjectDBExecutor) InvalidateScopeCache(tenantID contracts.TenantID, ws contracts.WorkspaceID) {
	if e == nil {
		return
	}
	scope := nl2sql.ScopeKey(string(tenantID), string(ws))
	if e.resultCache != nil {
		e.resultCache.InvalidateScope(scope)
	}
	e.packCache.invalidateScope(scope)
}

func (a *App) InvalidateSQLResultCacheTenant(tenantID contracts.TenantID) {
	if a == nil {
		return
	}
	ask := a.Ask()
	if ask == nil {
		return
	}
	if inv, ok := ask.Deps.StructuredQuery.(interface {
		InvalidateTenantCache(contracts.TenantID)
	}); ok {
		inv.InvalidateTenantCache(tenantID)
	}
}

func (a *App) InvalidateSQLResultCacheScope(tenantID contracts.TenantID, ws contracts.WorkspaceID) {
	if a == nil {
		return
	}
	ask := a.Ask()
	if ask == nil {
		return
	}
	if inv, ok := ask.Deps.StructuredQuery.(interface {
		InvalidateScopeCache(contracts.TenantID, contracts.WorkspaceID)
	}); ok {
		inv.InvalidateScopeCache(tenantID, ws)
	}
}

func (e *ProjectDBExecutor) DriverRegistry() *dataguard.DriverRegistry {
	if e == nil || e.drivers == nil {
		return NewDefaultDriverRegistry()
	}
	return e.drivers
}

type rawModelSQLGen struct {
	gw models.Gateway
}

func (g rawModelSQLGen) GenerateSQL(ctx context.Context, systemPrompt, userPrompt string) (string, error) {
	if g.gw == nil {
		return "", nl2sql.ErrNoGenerator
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

func hasSQLReadScope(pr contracts.Principal) bool {
	if !pr.IsDelegated() || pr.ActedBy == nil {
		return true
	}
	for _, sc := range pr.ActedBy.Scopes {
		switch strings.ToLower(strings.TrimSpace(sc)) {
		case contracts.ScopeInheritAll, "sql.read", "metrics.read":
			return true
		}
	}
	return false
}

func (e *ProjectDBExecutor) ShouldPreferStructuredQuery(ctx context.Context, pr contracts.Principal, question string) bool {
	if e == nil || e.st == nil || strings.TrimSpace(question) == "" || !hasSQLReadScope(pr) {
		return false
	}
	pack, ok, templates, err := e.packCache.load(ctx, e.st, pr.TenantID, pr.WorkspaceID, e.currentTime())
	if err != nil || !ok || len(pack.AllowedTables) == 0 {
		return false
	}
	_, matched := nl2sql.MatchTemplateForQuestion(templates, question)
	return matched
}

func (e *ProjectDBExecutor) TryStructuredQuery(ctx context.Context, pr contracts.Principal, sessionID, question string) (bool, string, error) {
	if e == nil || e.st == nil || strings.TrimSpace(question) == "" || !hasSQLReadScope(pr) {
		return false, "", nil
	}
	pack, ok, tpls, err := e.packCache.load(ctx, e.st, pr.TenantID, pr.WorkspaceID, e.currentTime())
	if err != nil || !ok || len(pack.AllowedTables) == 0 {
		return false, "", nil
	}
	rowScope := nl2sql.ExtractRowScopeFilters(pack.RowScopeRules, pr.Attributes)
	runner := e.runner
	if runner == nil {
		if dsn := decryptPackVaultDSN(pr, pack.EncryptedDSN); dsn != "" {
			runner = pgstore.ReadOnlySQLRunner{DirectDSN: dsn}
		} else if dsnEnv := strings.TrimSpace(pack.DSNEnv); dsnEnv != "" && strings.TrimSpace(os.Getenv(dsnEnv)) != "" {
			runner = pgstore.ReadOnlySQLRunner{DSNEnv: dsnEnv}
		}
	}
	if tpl, matched := nl2sql.MatchTemplateForQuestion(tpls, question); matched {
		now := e.currentTime()
		tplValues := map[string]string{"time_text": question}
		for _, rule := range pack.RowScopeRules {
			if claim := strings.TrimSpace(rule.Claim); claim != "" {
				if val := strings.TrimSpace(pr.Attributes[claim]); val != "" {
					tplValues[claim] = val
				}
			}
		}
		if sqlStr, logicStr, rerr := nl2sql.RenderTemplateSQL(tpl, tplValues, now); rerr == nil {
			if err := sqlguard.VerifyRowScope(sqlStr, rowScope); err != nil {
				e.logBlocked(ctx, pr, question, err)
				return true, fmt.Sprintf("Truy vấn bị từ chối bởi chính sách bảo mật: %v", err), nil
			}
			if runner != nil {
				cacheParams := make(map[string]string, 2)
				if dr, ok := nl2sql.ResolveDateRange(question, now); ok {
					cacheParams["from_date"] = dr.From
					cacheParams["to_date"] = dr.To
				} else {
					cacheParams["time_text"] = strings.Join(strings.Fields(strings.ToLower(question)), " ")
				}
				cacheKey := nl2sql.TemplateResultKey{
					TenantID:    string(pr.TenantID),
					WorkspaceID: string(pr.WorkspaceID),
					RowScope:    rowScope,
					TemplateID:  tpl.ID,
					Params:      cacheParams,
				}
				if e.resultCache != nil {
					if cached, hit := e.resultCache.Get(cacheKey, now); hit {
						return true, cached, nil
					}
				}
				_, rows, qerr := runner.QueryReadOnly(ctx, sqlStr)
				if qerr != nil {
					return true, "", qerr
				}
				for i, r := range rows {
					rows[i] = sqlguard.StripSensitiveRowWithExtra(r, pack.SensitiveColumns)
				}
				ans := nl2sql.FormatBreakdownSummary(rows, pack.Breakdown)
				if ans == "" {
					ans = fmt.Sprintf("%s (%d dòng dữ liệu)", logicStr, len(rows))
				}
				if e.resultCache != nil {
					e.resultCache.Set(cacheKey, ans, now)
				}
				return true, ans, nil
			}
			return true, logicStr, nil
		}
	}
	wfReq := nl2sql.SQLWorkflowRequest{
		SessionID:        sessionID,
		Question:         question,
		AllowedTables:    pack.AllowedTables,
		RequiredSlots:    pack.RequiredSlots,
		SlotSpecs:        pack.SlotSpecs,
		EntityLookups:    pack.EntityLookups,
		RowScopeFilters:  rowScope,
		SensitiveColumns: pack.SensitiveColumns,
		Breakdown:        pack.Breakdown,
		DryRun:           runner == nil,
	}
	var prevState nl2sql.SQLSessionState
	if sid := strings.TrimSpace(sessionID); sid != "" {
		if prev, found, serr := e.st.GetSQLSession(ctx, pr.TenantID, pr.WorkspaceID, sid); serr == nil && found {
			prevState = prev
			nl2sql.ApplySessionToRequest(prev, &wfReq)
		}
	}
	now := e.currentTime()
	plan, err := nl2sql.PlanSQLWorkflow(ctx, wfReq, pack.SchemaSnapshot(), rawModelSQLGen{gw: e.model}, runner, now)
	if err != nil {
		e.logBlocked(ctx, pr, question, err)
		return true, fmt.Sprintf("Truy vấn bị từ chối bởi chính sách bảo mật: %v", err), nil
	}
	if sid := strings.TrimSpace(sessionID); sid != "" {
		scope := nl2sql.ScopeKey(string(pr.TenantID), string(pr.WorkspaceID))
		_ = e.st.SaveSQLSession(ctx, pr.TenantID, pr.WorkspaceID, nl2sql.NextSessionState(prevState, scope, sid, question, wfReq, plan, now))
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
	case "needs_disambiguation":
		if len(plan.Candidates) > 0 {
			opts := make([]string, 0, min(len(plan.Candidates), 5))
			for _, cand := range plan.Candidates[:min(len(plan.Candidates), 5)] {
				opts = append(opts, fmt.Sprintf("%s (ID=%s)", cand.Label, cand.ID))
			}
			return true, "Tìm thấy nhiều đối tượng khớp, vui lòng chọn một: " + strings.Join(opts, ", "), nil
		}
	case "needs_confirmation":
		if plan.Confirmation != nil && strings.TrimSpace(plan.Confirmation.Summary) != "" {
			return true, "Vui lòng xác nhận trước khi thực thi truy vấn: " + plan.Confirmation.Summary, nil
		}
		return true, "Vui lòng xác nhận trước khi thực thi truy vấn.", nil
	case "executed":
		if plan.SummaryText != "" {
			return true, plan.SummaryText, nil
		}
		if strings.TrimSpace(plan.HumanLogic) != "" {
			return true, fmt.Sprintf("%s (%d dòng dữ liệu)", plan.HumanLogic, plan.RowCount), nil
		}
		return true, fmt.Sprintf("Đã truy vấn dữ liệu thành công (%d dòng dữ liệu)", plan.RowCount), nil
	case "ready":
		if strings.TrimSpace(plan.HumanLogic) != "" {
			return true, plan.HumanLogic, nil
		}
		return true, "Đã lập kế hoạch truy vấn dữ liệu cấu trúc.", nil
	}
	return false, "", nil
}

func decryptPackVaultDSN(pr contracts.Principal, ct string) string {
	ct = strings.TrimSpace(ct)
	kek := strings.TrimSpace(os.Getenv("EAIS_BYOK_KEK"))
	if ct == "" || kek == "" {
		return ""
	}
	ring, err := keyvault.NewKeyRing(1, map[int]string{1: kek})
	if err != nil {
		return ""
	}
	ws := string(pr.WorkspaceID)
	if strings.TrimSpace(ws) == "" {
		ws = "default"
	}
	plain, err := ring.Decrypt(ct, keyvault.BuildAAD(string(pr.TenantID), ws, "sql_dsn"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(plain)
}

func (e *ProjectDBExecutor) logBlocked(ctx context.Context, pr contracts.Principal, question string, err error) {
	if e.audit == nil {
		return
	}
	e.audit.RecordSQLAudit(ctx, pr.TenantID, "sql.plan.blocked", pr.ID, map[string]any{
		"scope":    nl2sql.ScopeKey(string(pr.TenantID), string(pr.WorkspaceID)),
		"question": question,
		"error":    err.Error(),
	}, time.Now().UTC())
}
