package org

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/luannt2002/eais/core/contracts"
	storecontracts "github.com/luannt2002/eais/internal/store/contracts"
)

func (s *OrgRepo) ListAgentAuditRooms(ctx context.Context, tenantID contracts.TenantID, workspaceID, agentID string, limit int) (storecontracts.AuditRoomsReport, error) {
	if s == nil || !s.db.Ready() {
		return storecontracts.AuditRoomsReport{}, fmt.Errorf("pgstore: store is not initialized")
	}
	if limit <= 0 || limit > 200 {
		limit = 80
	}
	wid := strings.ToLower(strings.TrimSpace(workspaceID))
	aid := strings.ToLower(strings.TrimSpace(agentID))
	roomPrefix := fmt.Sprintf("studio-%s-%s-%%", wid, aid)

	var turns []storecontracts.AuditTurnItem
	err := s.db.RunTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT
				d.trace_id,
				CASE WHEN d.conversation_id <> '' THEN d.conversation_id ELSE 'direct' END AS room_id,
				d.recorded_at,
				d.question,
				LEFT(COALESCE(d.answer, ''), 360) AS answer,
				d.outcome,
				d.route,
				d.total_ms,
				COALESCE(d.spans::text, '[]') AS spans_json,
				COALESCE(d.steps::text, '[]') AS steps_json,
				COALESCE(u.model, '') AS model,
				COALESCE(u.input_tokens, 0) AS in_tok,
				COALESCE(u.output_tokens, 0) AS out_tok,
				COALESCE(u.cache_read, 0) AS cache_tok
			FROM eais_decision_records d
			LEFT JOIN LATERAL (
				SELECT ur.model,
				       SUM(ur.input_tokens)::bigint AS input_tokens,
				       SUM(ur.output_tokens)::bigint AS output_tokens,
				       SUM(ur.cache_read)::bigint AS cache_read
				FROM eais_usage_records ur
				WHERE ur.tenant_id = d.tenant_id AND ur.trace_id = d.trace_id
				GROUP BY ur.model
				ORDER BY SUM(ur.input_tokens) DESC
				LIMIT 1
			) u ON true
			WHERE d.tenant_id = $1
			  AND (
				(d.workspace_id = $2 AND d.agent_id = $3)
				OR d.conversation_id LIKE $4
			  )
			ORDER BY d.recorded_at DESC
			LIMIT $5`,
			string(tenantID), wid, aid, roomPrefix, limit,
		)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var t storecontracts.AuditTurnItem
			var spansJSON, stepsJSON string
			if err := rows.Scan(
				&t.TraceID, &t.RoomID, &t.RecordedAt, &t.Question, &t.Answer,
				&t.Outcome, &t.Route, &t.TotalMs, &spansJSON, &stepsJSON,
				&t.Model, &t.InputTokens, &t.OutputTokens, &t.CacheRead,
			); err != nil {
				return err
			}
			enrichAuditTurnSpans(&t, spansJSON, stepsJSON)
			turns = append(turns, t)
		}
		return rows.Err()
	})
	if err != nil {
		return storecontracts.AuditRoomsReport{}, err
	}
	return aggregateAuditRooms(turns), nil
}

func enrichAuditTurnSpans(t *storecontracts.AuditTurnItem, spansJSON, stepsJSON string) {
	var spans []storecontracts.AuditSpanItem
	_ = json.Unmarshal([]byte(spansJSON), &spans)
	t.Spans = spans
	var flags []string
	retrieveCnt, genCnt := 0, 0
	for _, sp := range spans {
		switch sp.Name {
		case "retrieve", "generate", "generate_repair", "generate_escalate":
			t.ExtMs += sp.Ms
		default:
			t.EaisMs += sp.Ms
		}
		if sp.Name == "retrieve" {
			retrieveCnt++
		}
		if sp.Name == "generate" || sp.Name == "generate_repair" || sp.Name == "generate_escalate" {
			genCnt++
		}
		if sp.Name == "intent" && sp.Ms > 100 {
			flags = append(flags, fmt.Sprintf("SLOW_INTENT(%dms)", sp.Ms))
		}
		if sp.Name == "generate_repair" {
			flags = append(flags, fmt.Sprintf("S9_REPAIR(%dms)", sp.Ms))
		}
	}
	if retrieveCnt > 1 {
		flags = append(flags, fmt.Sprintf("MULTI_RETRIEVE(%dx)", retrieveCnt))
	}
	if genCnt > 1 {
		flags = append(flags, fmt.Sprintf("MULTI_LLM(%dx)", genCnt))
	}
	if strings.HasPrefix(t.Model, "extractive") || strings.Contains(stepsJSON, `"extractive"`) {
		flags = append(flags, "EXTRACTIVE_FALLBACK")
	}
	t.Flags = flags
}

func aggregateAuditRooms(turns []storecontracts.AuditTurnItem) storecontracts.AuditRoomsReport {
	byRoom := make(map[string]*storecontracts.AuditRoomGroup)
	order := make([]string, 0)
	var sum storecontracts.AuditRoomsSummary
	var totalMsAcc, eaisMsAcc, extMsAcc int64

	for _, t := range turns {
		rid := strings.TrimSpace(t.RoomID)
		if rid == "" {
			rid = "default"
		}
		grp, ok := byRoom[rid]
		if !ok {
			grp = &storecontracts.AuditRoomGroup{RoomID: rid, LastAt: t.RecordedAt}
			byRoom[rid] = grp
			order = append(order, rid)
		}
		if t.RecordedAt.After(grp.LastAt) {
			grp.LastAt = t.RecordedAt
		}
		grp.Turns = append(grp.Turns, t)
		grp.TurnCount++
		grp.AvgMs += t.TotalMs
		if len(t.Flags) > 0 {
			grp.AnomalyCount++
			sum.AnomalyCount++
		}
		sum.TotalTurns++
		totalMsAcc += t.TotalMs
		eaisMsAcc += t.EaisMs
		extMsAcc += t.ExtMs
		sum.TotalInTok += t.InputTokens
		sum.TotalOutTok += t.OutputTokens
		sum.TotalCacheTok += t.CacheRead
	}

	rooms := make([]storecontracts.AuditRoomGroup, 0, len(order))
	for _, rid := range order {
		g := byRoom[rid]
		if g.TurnCount > 0 {
			g.AvgMs = g.AvgMs / int64(g.TurnCount)
		}
		rooms = append(rooms, *g)
	}
	sum.TotalRooms = len(rooms)
	if sum.TotalTurns > 0 {
		sum.AvgTotalMs = totalMsAcc / int64(sum.TotalTurns)
		sum.AvgEaisMs = eaisMsAcc / int64(sum.TotalTurns)
		sum.AvgExtMs = extMsAcc / int64(sum.TotalTurns)
	}
	if sum.TotalInTok > 0 {
		sum.CacheHitPct = math.Round(float64(sum.TotalCacheTok)*1000.0/float64(sum.TotalInTok)) / 10.0
	}
	if rooms == nil {
		rooms = []storecontracts.AuditRoomGroup{}
	}
	return storecontracts.AuditRoomsReport{Summary: sum, Rooms: rooms}
}
