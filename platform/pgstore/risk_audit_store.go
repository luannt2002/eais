package pgstore

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/luannt2002/eais/core/contracts"
)

type FlaggedDecisionRow struct {
	TraceID     string    `json:"trace_id"`
	AskedAt     time.Time `json:"asked_at"`
	PrincipalID string    `json:"principal_id"`
	Question    string    `json:"question"`
	Outcome     string    `json:"outcome"`
	Route       string    `json:"route"`
	Verdict     string    `json:"verdict"`
}

type RiskSummary struct {
	Days                     int                  `json:"days"`
	CurrentTotal             int                  `json:"current_total"`
	CurrentFlagged           int                  `json:"current_flagged"`
	CurrentFlagRate          float64              `json:"current_flag_rate"`
	CurrentPrincipalsFlagged int                  `json:"current_principals_flagged"`
	PrevTotal                int                  `json:"prev_total"`
	PrevFlagged              int                  `json:"prev_flagged"`
	PrevFlagRate             float64              `json:"prev_flag_rate"`
	DeltaFlagRate            float64              `json:"delta_flag_rate"`
	ByCategory               map[string]int       `json:"by_category"`
	RecentFlagged            []FlaggedDecisionRow `json:"recent_flagged"`
}

func (s *Store) RiskAuditSummary(ctx context.Context, tenantID contracts.TenantID, days int) (RiskSummary, error) {
	if s == nil || s.pool == nil {
		return RiskSummary{}, fmt.Errorf("pgstore: store is not initialized")
	}
	if days <= 0 || days > 90 {
		days = 7
	}
	now := time.Now().UTC()
	curStart := now.Add(-time.Duration(days) * 24 * time.Hour)
	prevStart := curStart.Add(-time.Duration(days) * 24 * time.Hour)

	out := RiskSummary{
		Days:          days,
		ByCategory:    map[string]int{},
		RecentFlagged: []FlaggedDecisionRow{},
	}
	err := runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			SELECT
				COUNT(*) FILTER (WHERE asked_at >= $1),
				COUNT(*) FILTER (WHERE asked_at >= $1 AND outcome <> 'RESOLVED'),
				COUNT(DISTINCT principal_id) FILTER (WHERE asked_at >= $1 AND outcome <> 'RESOLVED'),
				COUNT(*) FILTER (WHERE asked_at >= $2 AND asked_at < $1),
				COUNT(*) FILTER (WHERE asked_at >= $2 AND asked_at < $1 AND outcome <> 'RESOLVED')
			FROM eais_decision_records
			WHERE asked_at >= $2`, curStart, prevStart).Scan(
			&out.CurrentTotal,
			&out.CurrentFlagged,
			&out.CurrentPrincipalsFlagged,
			&out.PrevTotal,
			&out.PrevFlagged,
		)
		if err != nil {
			return err
		}
		catRows, err := tx.Query(ctx, `
			SELECT outcome, COUNT(*)
			FROM eais_decision_records
			WHERE asked_at >= $1 AND outcome <> 'RESOLVED'
			GROUP BY outcome`, curStart)
		if err != nil {
			return err
		}
		defer catRows.Close()
		for catRows.Next() {
			var k string
			var n int
			if err := catRows.Scan(&k, &n); err != nil {
				return err
			}
			out.ByCategory[k] = n
		}
		if err := catRows.Err(); err != nil {
			return err
		}
		recRows, err := tx.Query(ctx, `
			SELECT trace_id, asked_at, principal_id, question, outcome, route, verdict
			FROM eais_decision_records
			WHERE asked_at >= $1 AND outcome <> 'RESOLVED'
			ORDER BY asked_at DESC
			LIMIT 20`, curStart)
		if err != nil {
			return err
		}
		defer recRows.Close()
		for recRows.Next() {
			var r FlaggedDecisionRow
			if err := recRows.Scan(&r.TraceID, &r.AskedAt, &r.PrincipalID, &r.Question, &r.Outcome, &r.Route, &r.Verdict); err != nil {
				return err
			}
			out.RecentFlagged = append(out.RecentFlagged, r)
		}
		return recRows.Err()
	})
	if err != nil {
		return RiskSummary{}, err
	}
	if out.CurrentTotal > 0 {
		out.CurrentFlagRate = float64(out.CurrentFlagged) / float64(out.CurrentTotal)
	}
	if out.PrevTotal > 0 {
		out.PrevFlagRate = float64(out.PrevFlagged) / float64(out.PrevTotal)
	}
	out.DeltaFlagRate = out.CurrentFlagRate - out.PrevFlagRate
	return out, nil
}
