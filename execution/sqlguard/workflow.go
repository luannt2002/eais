package sqlguard

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrTemplateNotFound    = errors.New("sqlguard: SQL report template not found")
	ErrMissingTemplateArg  = errors.New("sqlguard: missing required template parameter")
	ErrUnsafeTemplateValue = errors.New("sqlguard: unsafe parameter value for SQL template")
)

type EntityLookupSpec struct {
	Table       string   `json:"table"`
	IDColumn    string   `json:"id_column"`
	NameColumn  string   `json:"name_column"`
	MetaColumns []string `json:"meta_columns,omitempty"`
}

type EntityCandidate struct {
	ID    string            `json:"id"`
	Label string            `json:"label"`
	Meta  map[string]string `json:"meta,omitempty"`
}

type ClarificationQuestion struct {
	Slot     string   `json:"slot"`
	Question string   `json:"question"`
	Options  []string `json:"options,omitempty"`
}

type SQLWorkflowRequest struct {
	SessionID           string             `json:"session_id,omitempty"`
	Question            string             `json:"question"`
	AllowedTables       []string           `json:"allowed_tables"`
	RequiredSlots       []string           `json:"required_slots,omitempty"`
	SlotSpecs           []SlotSpec         `json:"slot_specs,omitempty"`
	EntityQuery         string             `json:"entity_query,omitempty"`
	EntityID            string             `json:"entity_id,omitempty"`
	EntityLookup        *EntityLookupSpec  `json:"entity_lookup,omitempty"`
	EntityLookups       []EntityLookupSpec `json:"entity_lookups,omitempty"`
	TimeText            string             `json:"time_text,omitempty"`
	TimeCleared         bool               `json:"time_cleared,omitempty"`
	Overrides           SessionOverrides   `json:"overrides,omitempty"`
	HasSessionHistory   bool               `json:"has_session_history,omitempty"`
	Filters             map[string]string  `json:"filters,omitempty"`
	RowScopeFilters     map[string]string  `json:"row_scope_filters,omitempty"`
	SensitiveColumns    []string           `json:"sensitive_columns,omitempty"`
	Breakdown           *BreakdownSpec     `json:"breakdown,omitempty"`
	RequireConfirmation bool               `json:"require_confirmation,omitempty"`
	Confirm             bool               `json:"confirm,omitempty"`
	MaxLimit            int                `json:"max_limit,omitempty"`
	DryRun              bool               `json:"dry_run"`
}

type SQLWorkflowPlan struct {
	SessionID      string                  `json:"session_id,omitempty"`
	Status         string                  `json:"status"`
	Clarifications []ClarificationQuestion `json:"clarifications,omitempty"`
	Candidates     []EntityCandidate       `json:"candidates,omitempty"`
	ResolvedEntity *EntityCandidate        `json:"resolved_entity,omitempty"`
	ResolvedDates  *DateRange              `json:"resolved_dates,omitempty"`
	TimeCleared    bool                    `json:"time_cleared,omitempty"`
	Overrides      SessionOverrides        `json:"overrides,omitempty"`
	Confirmation   *SQLConfirmation        `json:"confirmation,omitempty"`
	Diagnostic     *SQLDiagnostic          `json:"diagnostic,omitempty"`
	HumanLogic     string                  `json:"human_logic,omitempty"`
	SummaryText    string                  `json:"summary_text,omitempty"`
	SQL            string                  `json:"sql,omitempty"`
	Tables         []string                `json:"tables,omitempty"`
	Columns        []string                `json:"columns,omitempty"`
	Rows           []map[string]any        `json:"rows,omitempty"`
	RowCount       int                     `json:"row_count"`
	DryRun         bool                    `json:"dry_run"`
}

func latestUserUtterance(q string) string {
	if idx := strings.LastIndex(q, "CURRENT_USER_REQUEST:"); idx >= 0 {
		return q[idx:]
	}
	return q
}

func PlanSQLWorkflow(ctx context.Context, req SQLWorkflowRequest, snap SchemaSnapshot, gen SQLGenerator, runner ReadOnlyRunner, now time.Time) (SQLWorkflowPlan, error) {
	q := strings.TrimSpace(req.Question)
	if q == "" {
		return SQLWorkflowPlan{}, ErrEmptyQuestion
	}
	cur := latestUserUtterance(q)
	intent := ClassifyTurnIntent(cur, req.SensitiveColumns, req.Breakdown)
	if intent.BlockedReason != nil {
		return SQLWorkflowPlan{}, intent.BlockedReason
	}

	ov, dr, hasDate, linked := resolveTurnContext(req, q, cur, snap, intent, now)
	if clarifs := collectClarifications(req, q, cur, snap, linked, hasDate, ov); len(clarifs) > 0 {
		ov.ClarificationAsked = true
		return SQLWorkflowPlan{
			SessionID: req.SessionID, Status: "needs_clarification",
			Clarifications: clarifs, TimeCleared: ov.TimeCleared, Overrides: ov, DryRun: true,
		}, nil
	}

	resolvedEnt, earlyPlan, err := resolveEntityCandidate(ctx, req, ov, runner)
	if err != nil {
		return SQLWorkflowPlan{}, err
	}
	if earlyPlan != nil {
		earlyPlan.SessionID, earlyPlan.Overrides, earlyPlan.TimeCleared = req.SessionID, ov, ov.TimeCleared
		return *earlyPlan, nil
	}
	return executeAndBuildPlan(ctx, req, q, cur, linked, resolvedEnt, dr, hasDate, ov, gen, runner)
}

func resolveTurnContext(req SQLWorkflowRequest, q, cur string, snap SchemaSnapshot, intent TurnIntent, now time.Time) (SessionOverrides, DateRange, bool, SchemaSnapshot) {
	prevOv := req.Overrides
	if req.TimeCleared {
		prevOv.TimeCleared = true
	}
	_, curHasDate := ResolveDateRange(cur, now)
	ov := ResolveSessionOverrides(prevOv, intent, curHasDate)
	dr, hasDate, timeCleared := resolveTurnTimeRange(cur, req.TimeText, ov.TimeCleared, now)
	ov.TimeCleared = timeCleared

	allowedSnap := FilterSchema(snap, req.AllowedTables)
	linkQuery := q
	if cur != q && mentionsAnySchemaTable(cur, allowedSnap) {
		linkQuery = cur
	}
	return ov, dr, hasDate, SelectRelevantTables(allowedSnap, linkQuery, 8)
}

func executeAndBuildPlan(ctx context.Context, req SQLWorkflowRequest, q, cur string, linked SchemaSnapshot, resolvedEnt *EntityCandidate, dr DateRange, hasDate bool, ov SessionOverrides, gen SQLGenerator, runner ReadOnlyRunner) (SQLWorkflowPlan, error) {
	enrichedQ, logicParts := buildEnrichedPrompt(req, q, cur, linked, resolvedEnt, dr, hasDate, ov)
	dryRunForGen := req.DryRun || (req.RequireConfirmation && !req.Confirm)
	var wrappedRunner ReadOnlyRunner
	var tr *timedReadOnlyRunner
	if runner != nil {
		tr = &timedReadOnlyRunner{inner: runner}
		wrappedRunner = tr
	}
	genStart := time.Now()
	res, err := GenerateAndValidateSQL(ctx, NL2SQLRequest{
		Question:      enrichedQ,
		AllowedTables: tableNamesOf(linked),
		MaxLimit:      req.MaxLimit,
		DryRun:        dryRunForGen || len(req.RowScopeFilters) > 0,
	}, linked, gen, wrappedRunner)
	if err != nil {
		return SQLWorkflowPlan{}, err
	}
	if err := VerifyRowScope(res.SQL, req.RowScopeFilters); err != nil {
		return SQLWorkflowPlan{}, err
	}
	if !dryRunForGen && len(req.RowScopeFilters) > 0 && wrappedRunner != nil {
		cols, rows, qerr := wrappedRunner.QueryReadOnly(ctx, res.SQL)
		if qerr != nil {
			return SQLWorkflowPlan{}, qerr
		}
		res.Columns, res.Rows, res.RowCount, res.DryRun = cols, rows, len(rows), false
	}
	var dbMs int64
	if tr != nil {
		dbMs = tr.dbMs
	}
	llmMs := max(time.Since(genStart).Milliseconds()-dbMs, 0)
	for i, row := range res.Rows {
		res.Rows[i] = StripSensitiveRowWithExtra(row, req.SensitiveColumns)
	}
	humanLogic := strings.TrimSpace(res.Logic)
	if humanLogic == "" {
		humanLogic = strings.Join(logicParts, " | ")
	}
	plan := SQLWorkflowPlan{
		SessionID: req.SessionID, Status: "ready", ResolvedEntity: resolvedEnt,
		TimeCleared: ov.TimeCleared, Overrides: ov, HumanLogic: humanLogic,
		SQL: res.SQL, Tables: res.Tables, Columns: res.Columns, Rows: res.Rows, RowCount: res.RowCount, DryRun: res.DryRun,
		Diagnostic: &SQLDiagnostic{
			SelectedTables: tableNamesOf(linked), AppliedRulesCount: len(linked.BusinessRules),
			Attempts: res.Attempts, LLMDurationMs: llmMs, DBDurationMs: dbMs,
		},
	}
	if hasDate {
		plan.ResolvedDates = &dr
	}
	if req.RequireConfirmation && !req.Confirm {
		plan.Status, plan.DryRun = "needs_confirmation", true
		plan.Confirmation = &SQLConfirmation{Tables: res.Tables, Filters: req.Filters, Summary: plan.HumanLogic}
		return plan, nil
	}
	if !res.DryRun {
		plan.Status = "executed"
		plan.SummaryText = FormatBreakdownSummary(res.Rows, req.Breakdown)
	}
	return plan, nil
}

func buildEnrichedPrompt(req SQLWorkflowRequest, q, cur string, linked SchemaSnapshot, resolvedEnt *EntityCandidate, dr DateRange, hasDate bool, ov SessionOverrides) (string, []string) {
	enrichedQ := q
	logicParts := []string{fmt.Sprintf("Phạm vi bảng đã kiểm duyệt: [%s]", strings.Join(tableNamesOf(linked), ", "))}
	if resolvedEnt != nil {
		enrichedQ += fmt.Sprintf("\nFILTER_ENTITY: id=%s (%s)", resolvedEnt.ID, resolvedEnt.Label)
		logicParts = append(logicParts, fmt.Sprintf("Đối tượng: %s (ID=%s)", cmpLabel(resolvedEnt), resolvedEnt.ID))
	}
	if hasDate {
		enrichedQ += fmt.Sprintf("\nFILTER_DATE_RANGE: from=%s to=%s (%s)", dr.From, dr.To, dr.Label)
		logicParts = append(logicParts, fmt.Sprintf("Mốc thời gian: %s (%s -> %s)", dr.Label, dr.From, dr.To))
	}
	if ovTxt := FormatActiveOverrides(ov, req.Breakdown); ovTxt != "" && !strings.Contains(enrichedQ, "ACTIVE_OVERRIDES:") {
		enrichedQ += "\n" + strings.TrimSpace(ovTxt)
	}
	if len(linked.BusinessRules) > 0 {
		logicParts = append(logicParts, "Luật nghiệp vụ: "+strings.Join(linked.BusinessRules, "; "))
	}
	for k, v := range req.RowScopeFilters {
		if strings.TrimSpace(k) != "" && strings.TrimSpace(v) != "" {
			enrichedQ += fmt.Sprintf("\nMANDATORY_ROW_SCOPE: %s = '%s'", strings.TrimSpace(k), strings.ReplaceAll(strings.TrimSpace(v), "'", ""))
			logicParts = append(logicParts, fmt.Sprintf("Phạm vi dữ liệu: %s=%s", k, v))
		}
	}
	for k, v := range req.Filters {
		if strings.TrimSpace(k) != "" && strings.TrimSpace(v) != "" {
			enrichedQ += fmt.Sprintf("\nFILTER_%s: %s", strings.ToUpper(strings.TrimSpace(k)), strings.TrimSpace(v))
			logicParts = append(logicParts, fmt.Sprintf("Lọc %s=%s", k, v))
		}
	}
	if !ov.BreakdownCleared && !req.HasSessionHistory && len(req.Filters) == 0 && len(linked.Tables) == 1 {
		if dimCols := matchingBreakdownDims(req.Breakdown, cur, linked); len(dimCols) > 0 {
			enrichedQ += fmt.Sprintf("\nGROUP_BY_DIMENSIONS: %s", strings.Join(dimCols, ", "))
			logicParts = append(logicParts, "Phân nhóm theo: "+strings.Join(dimCols, ", "))
		}
	}
	return enrichedQ, logicParts
}
