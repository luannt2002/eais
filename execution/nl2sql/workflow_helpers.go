package nl2sql

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/luannt2002/eais/pkg/sqlguard"
)

func collectClarifications(req SQLWorkflowRequest, q, cur string, snap, linked SchemaSnapshot, hasDate bool, ov SessionOverrides) []ClarificationQuestion {
	if ov.NoClarification || ov.ClarificationAsked || req.HasSessionHistory {
		return nil
	}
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
			if !hasDate && !ov.TimeCleared && !hasImplicitTimeSkip(cur) {
				clarifications = append(clarifications, ClarificationQuestion{
					Slot:     "time_range",
					Question: "Bạn muốn thống kê trong khoảng thời gian nào?",
					Options:  []string{"hôm nay", "7 ngày gần nhất", "30 ngày gần nhất", "tháng này", "tháng trước"},
				})
			}
		case "entity", "target":
			if strings.TrimSpace(req.EntityID) == "" && strings.TrimSpace(req.EntityQuery) == "" && !ov.EntityAllScope && !hasAllScopeIntent(cur) && !hasExplicitQueryScope(q, cur, snap) {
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
	if !ov.BreakdownCleared && !req.HasSessionHistory && !hasExplicitQueryScope(q, cur, snap) && len(matchingBreakdownDims(req.Breakdown, cur, linked)) > 0 {
		if bc := BuildBreakdownClarification(req.Breakdown, cur, req.Filters); bc != nil {
			clarifications = append(clarifications, *bc)
		}
	}
	return clarifications
}

func resolveEntityCandidate(ctx context.Context, req SQLWorkflowRequest, ov SessionOverrides, runner sqlguard.ReadOnlyRunner) (*EntityCandidate, *SQLWorkflowPlan, error) {
	if ov.EntityAllScope {
		return nil, nil, nil
	}
	if strings.TrimSpace(req.EntityID) != "" {
		return &EntityCandidate{ID: strings.TrimSpace(req.EntityID), Label: strings.TrimSpace(req.EntityQuery)}, nil, nil
	}
	lookups := req.EntityLookups
	if req.EntityLookup != nil {
		lookups = append([]EntityLookupSpec{*req.EntityLookup}, lookups...)
	}
	if len(lookups) == 0 || strings.TrimSpace(req.EntityQuery) == "" || runner == nil {
		return nil, nil, nil
	}
	var cands []EntityCandidate
	for _, spec := range lookups {
		found, err := lookupEntityCandidates(ctx, spec, req.EntityQuery, runner)
		if err != nil {
			return nil, nil, err
		}
		cands = append(cands, found...)
	}
	switch len(cands) {
	case 0:
		return nil, &SQLWorkflowPlan{
			Status: "needs_clarification",
			Clarifications: []ClarificationQuestion{{
				Slot:     "entity",
				Question: fmt.Sprintf("Không tìm thấy bản ghi khớp %q. Vui lòng nhập chính xác tên hoặc ID.", req.EntityQuery),
			}},
			DryRun: true,
		}, nil
	case 1:
		return &cands[0], nil, nil
	default:
		return nil, &SQLWorkflowPlan{Status: "needs_disambiguation", Candidates: cands, DryRun: true}, nil
	}
}

func isASCIIIdent(s string) bool {
	if len(s) == 0 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		letter := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_'
		digit := c >= '0' && c <= '9'
		if i == 0 && !letter {
			return false
		}
		if !letter && !digit {
			return false
		}
	}
	return true
}

func lookupEntityCandidates(ctx context.Context, spec EntityLookupSpec, query string, runner sqlguard.ReadOnlyRunner) ([]EntityCandidate, error) {
	if !isASCIIIdent(spec.Table) || !isASCIIIdent(spec.IDColumn) || !isASCIIIdent(spec.NameColumn) {
		return nil, sqlguard.ErrInvalidParamCtx
	}
	cols := []string{spec.IDColumn, spec.NameColumn}
	for _, mc := range spec.MetaColumns {
		if !isASCIIIdent(mc) || sqlguard.IsSensitiveColumn(mc) {
			continue
		}
		cols = append(cols, mc)
	}
	clean := strings.TrimSpace(query)
	clean = strings.NewReplacer("'", "", ";", "", "\r", "", "\n", "", "\\", "\\\\", "%", "\\%", "_", "\\_").Replace(clean)
	rawSQL := fmt.Sprintf("SELECT %s FROM %s WHERE %s ILIKE '%%%s%%' ESCAPE '\\' LIMIT 10",
		strings.Join(cols, ", "), spec.Table, spec.NameColumn, clean)
	prep, err := sqlguard.Prepare(rawSQL, sqlguard.Options{DefaultLimit: 10, MaxLimit: 10})
	if err != nil {
		return nil, err
	}
	_, rows, err := runner.QueryReadOnly(ctx, sqlguard.WrapReadOnlyLimit(prep.SQL, 10, 10))
	if err != nil {
		return nil, err
	}
	out := make([]EntityCandidate, 0, len(rows))
	for _, r := range rows {
		clean := sqlguard.StripSensitiveRow(r)
		meta := make(map[string]string)
		for _, mc := range spec.MetaColumns {
			if v, ok := clean[mc]; ok && v != nil {
				meta[mc] = fmt.Sprint(v)
			}
		}
		out = append(out, EntityCandidate{ID: fmt.Sprint(clean[spec.IDColumn]), Label: fmt.Sprint(clean[spec.NameColumn]), Meta: meta})
	}
	return out, nil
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

func mentionsAnySchemaTable(text string, snap SchemaSnapshot) bool {
	low := strings.ToLower(text)
	for _, t := range snap.Tables {
		if name := strings.ToLower(strings.TrimSpace(t.Name)); name != "" && containsWholeIdent(low, name) {
			return true
		}
	}
	return false
}

func FilterSchemaWithSensitive(snap SchemaSnapshot, allowedTables, extraSensitive []string) SchemaSnapshot {
	out := FilterSchema(snap, allowedTables)
	if len(extraSensitive) == 0 {
		return out
	}
	extra := make(map[string]struct{}, len(extraSensitive))
	for _, c := range extraSensitive {
		if k := strings.ToLower(strings.Trim(strings.TrimSpace(c), `"`)); k != "" {
			extra[k] = struct{}{}
		}
	}
	if len(extra) == 0 {
		return out
	}
	tables := make([]TableSchema, 0, len(out.Tables))
	for _, tbl := range out.Tables {
		cols := make([]ColumnSchema, 0, len(tbl.Columns))
		for _, col := range tbl.Columns {
			if _, blocked := extra[strings.ToLower(strings.Trim(strings.TrimSpace(col.Name), `"`))]; blocked {
				continue
			}
			cols = append(cols, col)
		}
		if len(cols) > 0 {
			tbl.Columns = cols
			tables = append(tables, tbl)
		}
	}
	out.Tables = tables
	rels := make([]JoinRelation, 0, len(out.Relationships))
	for _, rel := range out.Relationships {
		_, bFrom := extra[strings.ToLower(strings.Trim(strings.TrimSpace(rel.FromColumn), `"`))]
		_, bTo := extra[strings.ToLower(strings.Trim(strings.TrimSpace(rel.ToColumn), `"`))]
		if !bFrom && !bTo {
			rels = append(rels, rel)
		}
	}
	out.Relationships = rels
	return out
}

func FormatBreakdownSummary(rows []map[string]any, spec *BreakdownSpec) string {
	if len(rows) == 0 {
		return ""
	}
	total := int64(0)
	hasCount := false
	var parts []string
	for _, r := range rows {
		cnt, okCnt := extractRowCount(r)
		if okCnt {
			hasCount = true
			total += cnt
		}
		var dims []string
		if spec != nil {
			for _, d := range spec.Dimensions {
				if v, ok := r[d.Column]; ok && v != nil {
					raw := fmt.Sprint(v)
					if lbl, ok := d.Values[raw]; ok && lbl != "" {
						dims = append(dims, fmt.Sprintf("%s=%s (%s)", d.Column, raw, lbl))
					} else {
						dims = append(dims, fmt.Sprintf("%s=%s", d.Column, raw))
					}
				}
			}
		}
		if len(dims) > 0 {
			parts = append(parts, fmt.Sprintf("%s: %d", strings.Join(dims, ", "), cnt))
		}
	}
	if len(parts) == 0 {
		if !hasCount {
			return ""
		}
		return fmt.Sprintf("Tổng: %d", total)
	}
	return fmt.Sprintf("Tổng: %d | %s", total, strings.Join(parts, "; "))
}

func extractRowCount(r map[string]any) (int64, bool) {
	for _, key := range []string{"cnt", "count", "total", "n"} {
		if v, ok := r[key]; ok && v != nil {
			if n, err := strconv.ParseInt(fmt.Sprint(v), 10, 64); err == nil {
				return n, true
			}
		}
	}
	for k, v := range r {
		low := strings.ToLower(k)
		if strings.Contains(low, "count") || strings.Contains(low, "total") {
			if n, err := strconv.ParseInt(fmt.Sprint(v), 10, 64); err == nil {
				return n, true
			}
		}
	}
	return 0, false
}
