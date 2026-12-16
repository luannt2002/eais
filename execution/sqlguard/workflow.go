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

func PlanSQLWorkflow(ctx context.Context, req SQLWorkflowRequest, snap SchemaSnapshot, gen SQLGenerator, runner ReadOnlyRunner, now time.Time) (SQLWorkflowPlan, error) {
	q := strings.TrimSpace(req.Question)
	if q == "" {
		return SQLWorkflowPlan{}, ErrEmptyQuestion
	}
	timeInput := strings.TrimSpace(req.TimeText)
	if timeInput == "" {
		timeInput = q
	}
	dr, hasDate := ResolveDateRange(timeInput, now)

	slotByName := make(map[string]SlotSpec, len(req.SlotSpecs))
	for _, sp := range req.SlotSpecs {
		if k := strings.ToLower(strings.TrimSpace(sp.Slot)); k != "" {
			slotByName[k] = sp
		}
	}
	var clarifications []ClarificationQuestion
	for _, slot := range req.RequiredSlots {
		lowSlot := strings.ToLower(strings.TrimSpace(slot))
		if sp, ok := slotByName[lowSlot]; ok {
			if strings.TrimSpace(req.Filters[slot]) == "" && strings.TrimSpace(req.Filters[lowSlot]) == "" {
				clarifications = append(clarifications, ClarificationQuestion(sp))
			}
			continue
		}
		switch lowSlot {
		case "time_range", "date_range":
			if !hasDate {
				clarifications = append(clarifications, ClarificationQuestion{
					Slot:     "time_range",
					Question: "Bạn muốn thống kê trong khoảng thời gian nào?",
					Options:  []string{"hôm nay", "7 ngày gần nhất", "30 ngày gần nhất", "tháng này", "tháng trước"},
				})
			}
		case "entity", "target":
			if strings.TrimSpace(req.EntityID) == "" && strings.TrimSpace(req.EntityQuery) == "" {
				clarifications = append(clarifications, ClarificationQuestion{
					Slot:     "entity",
					Question: "Bạn muốn áp dụng cho đối tượng nào? (nhập tên, mã định danh hoặc ID)",
				})
			}
		default:
			if strings.TrimSpace(req.Filters[slot]) == "" && strings.TrimSpace(req.Filters[lowSlot]) == "" && strings.TrimSpace(req.EntityID) == "" {
				clarifications = append(clarifications, ClarificationQuestion{
					Slot:     slot,
					Question: fmt.Sprintf("Vui lòng cung cấp thông tin cho %s.", slot),
				})
			}
		}
	}
	if bc := BuildBreakdownClarification(req.Breakdown, q, req.Filters); bc != nil {
		clarifications = append(clarifications, *bc)
	}
	if len(clarifications) > 0 {
		return SQLWorkflowPlan{SessionID: req.SessionID, Status: "needs_clarification", Clarifications: clarifications, DryRun: true}, nil
	}

	lookups := req.EntityLookups
	if req.EntityLookup != nil {
		lookups = append([]EntityLookupSpec{*req.EntityLookup}, lookups...)
	}
	var resolvedEnt *EntityCandidate
	if strings.TrimSpace(req.EntityID) != "" {
		resolvedEnt = &EntityCandidate{ID: strings.TrimSpace(req.EntityID), Label: strings.TrimSpace(req.EntityQuery)}
	} else if len(lookups) > 0 && strings.TrimSpace(req.EntityQuery) != "" && runner != nil {
		var cands []EntityCandidate
		for _, spec := range lookups {
			found, err := lookupEntityCandidates(ctx, spec, req.EntityQuery, runner)
			if err != nil {
				return SQLWorkflowPlan{}, err
			}
			cands = append(cands, found...)
		}
		switch len(cands) {
		case 0:
			return SQLWorkflowPlan{
				Status: "needs_clarification",
				Clarifications: []ClarificationQuestion{{
					Slot:     "entity",
					Question: fmt.Sprintf("Không tìm thấy bản ghi khớp %q. Vui lòng nhập chính xác tên hoặc ID.", req.EntityQuery),
				}},
				DryRun: true,
			}, nil
		case 1:
			resolvedEnt = &cands[0]
		default:
			return SQLWorkflowPlan{Status: "needs_disambiguation", Candidates: cands, DryRun: true}, nil
		}
	}

	linked := SelectRelevantTables(FilterSchema(snap, req.AllowedTables), q, 8)
	enrichedQ := q
	var logicParts []string
	logicParts = append(logicParts, fmt.Sprintf("Phạm vi bảng đã kiểm duyệt: [%s]", strings.Join(tableNamesOf(linked), ", ")))
	if resolvedEnt != nil {
		enrichedQ += fmt.Sprintf("\nFILTER_ENTITY: id=%s (%s)", resolvedEnt.ID, resolvedEnt.Label)
		logicParts = append(logicParts, fmt.Sprintf("Đối tượng: %s (ID=%s)", cmpLabel(resolvedEnt), resolvedEnt.ID))
	}
	if hasDate {
		enrichedQ += fmt.Sprintf("\nFILTER_DATE_RANGE: from=%s to=%s (%s)", dr.From, dr.To, dr.Label)
		logicParts = append(logicParts, fmt.Sprintf("Mốc thời gian: %s (%s -> %s)", dr.Label, dr.From, dr.To))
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
	if req.Breakdown != nil && len(req.Breakdown.Dimensions) > 0 && len(req.Filters) == 0 {
		var dimCols []string
		for _, d := range req.Breakdown.Dimensions {
			dimCols = append(dimCols, d.Column)
		}
		enrichedQ += fmt.Sprintf("\nGROUP_BY_DIMENSIONS: %s (include COUNT(*) AS cnt)", strings.Join(dimCols, ", "))
		logicParts = append(logicParts, "Phân nhóm theo: "+strings.Join(dimCols, ", "))
	}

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
		res.Columns = cols
		res.Rows = rows
		res.RowCount = len(rows)
		res.DryRun = false
	}
	var dbMs int64
	if tr != nil {
		dbMs = tr.dbMs
	}
	llmMs := time.Since(genStart).Milliseconds() - dbMs
	if llmMs < 0 {
		llmMs = 0
	}

	for i, row := range res.Rows {
		res.Rows[i] = StripSensitiveRowWithExtra(row, req.SensitiveColumns)
	}
	plan := SQLWorkflowPlan{
		SessionID:      req.SessionID,
		Status:         "ready",
		ResolvedEntity: resolvedEnt,
		Diagnostic: &SQLDiagnostic{
			SelectedTables:    tableNamesOf(linked),
			AppliedRulesCount: len(linked.BusinessRules),
			Attempts:          res.Attempts,
			LLMDurationMs:     llmMs,
			DBDurationMs:      dbMs,
		},
		HumanLogic: strings.Join(logicParts, " | "),
		SQL:        res.SQL,
		Tables:     res.Tables,
		Columns:    res.Columns,
		Rows:       res.Rows,
		RowCount:   res.RowCount,
		DryRun:     res.DryRun,
	}
	if hasDate {
		plan.ResolvedDates = &dr
	}
	if req.RequireConfirmation && !req.Confirm {
		plan.Status = "needs_confirmation"
		plan.DryRun = true
		plan.Confirmation = &SQLConfirmation{
			Tables:  res.Tables,
			Filters: req.Filters,
			Summary: plan.HumanLogic,
		}
		return plan, nil
	}
	if !res.DryRun {
		plan.Status = "executed"
		plan.SummaryText = FormatBreakdownSummary(res.Rows, req.Breakdown)
	}
	return plan, nil
}

func cmpLabel(c *EntityCandidate) string {
	if c.Label != "" {
		return c.Label
	}
	return c.ID
}

func tableNamesOf(s SchemaSnapshot) []string {
	out := make([]string, 0, len(s.Tables))
	for _, t := range s.Tables {
		out = append(out, t.Name)
	}
	return out
}

func lookupEntityCandidates(ctx context.Context, spec EntityLookupSpec, query string, runner ReadOnlyRunner) ([]EntityCandidate, error) {
	if !identColRE.MatchString(spec.Table) || !identColRE.MatchString(spec.IDColumn) || !identColRE.MatchString(spec.NameColumn) {
		return nil, ErrInvalidParamCtx
	}
	cols := []string{spec.IDColumn, spec.NameColumn}
	for _, mc := range spec.MetaColumns {
		if !identColRE.MatchString(mc) || IsSensitiveColumn(mc) {
			continue
		}
		cols = append(cols, mc)
	}
	safeTerm := strings.ReplaceAll(strings.TrimSpace(query), "'", "")
	safeTerm = strings.ReplaceAll(safeTerm, ";", "")
	rawSQL := fmt.Sprintf("SELECT %s FROM %s WHERE %s ILIKE '%%%s%%' LIMIT 10",
		strings.Join(cols, ", "), spec.Table, spec.NameColumn, safeTerm)
	prep, err := Prepare(rawSQL, Options{DefaultLimit: 10, MaxLimit: 10})
	if err != nil {
		return nil, err
	}
	_, rows, err := runner.QueryReadOnly(ctx, WrapReadOnlyLimit(prep.SQL, 10, 10))
	if err != nil {
		return nil, err
	}
	out := make([]EntityCandidate, 0, len(rows))
	for _, r := range rows {
		clean := StripSensitiveRow(r)
		id := fmt.Sprint(clean[spec.IDColumn])
		label := fmt.Sprint(clean[spec.NameColumn])
		meta := make(map[string]string)
		for _, mc := range spec.MetaColumns {
			if v, ok := clean[mc]; ok && v != nil {
				meta[mc] = fmt.Sprint(v)
			}
		}
		out = append(out, EntityCandidate{ID: id, Label: label, Meta: meta})
	}
	return out, nil
}
