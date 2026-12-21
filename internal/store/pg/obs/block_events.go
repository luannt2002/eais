package obs

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/observability/traces"
)

func (s *ObsRepo) UpsertBlockEvent(ctx context.Context, tenantID contracts.TenantID, ev traces.BlockEvent) error {
	if s == nil || !s.db.Ready() {
		return fmt.Errorf("pgstore: store is not initialized")
	}
	return s.db.RunTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO eais_block_events
				(tenant_id, trace_id, question, outcome, route, block_layer, heuristic, heuristic_reason, pre_llm_summary, verdict, note, reviewed_by)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
			ON CONFLICT (tenant_id, trace_id) DO UPDATE SET
				question = EXCLUDED.question,
				outcome = EXCLUDED.outcome,
				route = EXCLUDED.route,
				block_layer = EXCLUDED.block_layer,
				heuristic = EXCLUDED.heuristic,
				heuristic_reason = EXCLUDED.heuristic_reason,
				pre_llm_summary = EXCLUDED.pre_llm_summary`,
			string(tenantID), ev.TraceID, ev.Question, ev.Outcome, ev.Route,
			ev.BlockLayer, string(ev.Heuristic), ev.HeuristicReason, ev.PreLLMSummary,
			string(ev.Verdict), ev.Note, ev.ReviewedBy,
		)
		return err
	})
}

func (s *ObsRepo) SetBlockEventVerdict(ctx context.Context, tenantID contracts.TenantID, traceID string, verdict traces.BlockVerdict, note, actor string) (traces.BlockEvent, bool, error) {
	if s == nil || !s.db.Ready() {
		return traces.BlockEvent{}, false, fmt.Errorf("pgstore: store is not initialized")
	}
	var out traces.BlockEvent
	found := false
	err := s.db.RunTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		var createdAt time.Time
		var reviewedAt *time.Time
		var heur, verd string
		err := tx.QueryRow(ctx, `
			UPDATE eais_block_events
			SET verdict = $3, note = $4, reviewed_by = $5, reviewed_at = now()
			WHERE tenant_id = $1 AND trace_id = $2
			RETURNING trace_id, question, outcome, route, block_layer, heuristic, heuristic_reason,
			          pre_llm_summary, verdict, note, reviewed_by, reviewed_at, created_at`,
			string(tenantID), traceID, string(verdict), strings.TrimSpace(note), strings.TrimSpace(actor),
		).Scan(
			&out.TraceID, &out.Question, &out.Outcome, &out.Route, &out.BlockLayer,
			&heur, &out.HeuristicReason, &out.PreLLMSummary, &verd, &out.Note,
			&out.ReviewedBy, &reviewedAt, &createdAt,
		)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		out.TenantID = tenantID
		out.Heuristic = traces.BlockHeuristic(heur)
		out.Verdict = traces.BlockVerdict(verd)
		out.Timestamp = createdAt.UTC().Format(time.RFC3339)
		if reviewedAt != nil {
			out.ReviewedAt = reviewedAt.UTC().Format(time.RFC3339)
		}
		found = true
		return nil
	})
	return out, found, err
}

func (s *ObsRepo) BlockEventsSnapshot(ctx context.Context, tenantID contracts.TenantID, filter string, limit int) (traces.BlockMonitorSnapshot, error) {
	snap := traces.BlockMonitorSnapshot{
		TenantID: string(tenantID),
		ByLayer:  make(map[string]int),
		Events:   make([]traces.BlockEvent, 0),
	}
	if s == nil || !s.db.Ready() {
		return snap, fmt.Errorf("pgstore: store is not initialized")
	}
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	f := strings.ToLower(strings.TrimSpace(filter))

	err := s.db.RunTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT trace_id, question, outcome, route, block_layer, heuristic, heuristic_reason,
			       pre_llm_summary, verdict, note, reviewed_by, reviewed_at, created_at
			FROM eais_block_events
			WHERE tenant_id = $1
			ORDER BY created_at DESC
			LIMIT 500`, string(tenantID))
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var ev traces.BlockEvent
			var heur, verd string
			var createdAt time.Time
			var reviewedAt *time.Time
			if err := rows.Scan(
				&ev.TraceID, &ev.Question, &ev.Outcome, &ev.Route, &ev.BlockLayer,
				&heur, &ev.HeuristicReason, &ev.PreLLMSummary, &verd, &ev.Note,
				&ev.ReviewedBy, &reviewedAt, &createdAt,
			); err != nil {
				return err
			}
			ev.TenantID = tenantID
			ev.Heuristic = traces.BlockHeuristic(heur)
			ev.Verdict = traces.BlockVerdict(verd)
			ev.Timestamp = createdAt.UTC().Format(time.RFC3339)
			if reviewedAt != nil {
				ev.ReviewedAt = reviewedAt.UTC().Format(time.RFC3339)
			}
			snap.TotalBlocks++
			snap.ByLayer[ev.BlockLayer]++
			if ev.Heuristic == traces.HeuristicSuspectedFalse {
				snap.SuspectedFalseBlocks++
			}
			switch ev.Verdict {
			case traces.VerdictTrueBlock:
				snap.TrueBlocks++
			case traces.VerdictFalseBlock:
				snap.FalseBlocks++
			default:
				snap.Unreviewed++
			}
			if len(snap.Events) < limit && matchBlockFilter(ev, f) {
				snap.Events = append(snap.Events, ev)
			}
		}
		return rows.Err()
	})
	reviewed := snap.TrueBlocks + snap.FalseBlocks
	if reviewed > 0 {
		snap.FalseBlockRatePct = math.Round(float64(snap.FalseBlocks)*1000/float64(reviewed)) / 10
	}
	return snap, err
}

func matchBlockFilter(ev traces.BlockEvent, f string) bool {
	switch f {
	case "", "all":
		return true
	case "suspected":
		return ev.Heuristic == traces.HeuristicSuspectedFalse
	case "false":
		return ev.Verdict == traces.VerdictFalseBlock
	case "true":
		return ev.Verdict == traces.VerdictTrueBlock
	case "unreviewed":
		return ev.Verdict == traces.VerdictUnreviewed
	default:
		return true
	}
}
