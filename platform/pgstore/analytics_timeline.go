package pgstore

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/luannt2002/eais/core/contracts"
)

type HourlyBucket struct {
	Hour         int    `json:"hour"`
	Start        string `json:"start"`
	End          string `json:"end"`
	Total        int    `json:"total"`
	Resolved     int    `json:"resolved"`
	Blocked      int    `json:"blocked"`
	SystemFail   int    `json:"system_fail"`
	AvgLatencyMs int64  `json:"avg_latency_ms"`
	P95LatencyMs int64  `json:"p95_latency_ms"`
}

type BotHourlyTimeline struct {
	TenantID        string         `json:"tenant_id"`
	Date            string         `json:"date"`
	Timezone        string         `json:"timezone"`
	TotalRequests   int            `json:"total_requests"`
	ResolvedCount   int            `json:"resolved_count"`
	BlockedCount    int            `json:"blocked_count"`
	SystemFailCount int            `json:"system_fail_count"`
	Buckets         []HourlyBucket `json:"buckets"`
	ByFault         map[string]int `json:"by_fault"`
}

type KnowledgeGapRow struct {
	Question        string `json:"question"`
	Outcome         string `json:"outcome"`
	BlockLayer      string `json:"block_layer"`
	HitCount        int    `json:"hit_count"`
	UnreviewedCount int    `json:"unreviewed_count"`
	LastSeenAt      string `json:"last_seen_at"`
	LatestTraceID   string `json:"latest_trace_id"`
}

type QuotaStatus struct {
	TenantID      string `json:"tenant_id"`
	Period        string `json:"period"`
	Used          int64  `json:"used"`
	Blocked       int64  `json:"blocked"`
	WalletBalance int64  `json:"wallet_balance"`
	UpdatedAt     string `json:"updated_at,omitempty"`
}

func (s *Store) GetBotHourlyTimeline(ctx context.Context, tenantID contracts.TenantID, dateStr, tzName string) (BotHourlyTimeline, error) {
	if s == nil || s.pool == nil {
		return BotHourlyTimeline{}, fmt.Errorf("pgstore: store is not initialized")
	}
	tz := strings.TrimSpace(tzName)
	if tz == "" {
		tz = "UTC"
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return BotHourlyTimeline{}, fmt.Errorf("pgstore: invalid timezone %q: %w", tz, err)
	}
	nowLocal := time.Now().In(loc)
	day := time.Date(nowLocal.Year(), nowLocal.Month(), nowLocal.Day(), 0, 0, 0, 0, loc)
	if trimmed := strings.TrimSpace(dateStr); trimmed != "" {
		parsed, perr := time.ParseInLocation("2006-01-02", trimmed, loc)
		if perr != nil {
			return BotHourlyTimeline{}, fmt.Errorf("pgstore: invalid date %q (expected YYYY-MM-DD)", trimmed)
		}
		day = parsed
	}
	dayStartUTC := day.UTC()
	dayEndUTC := day.Add(24 * time.Hour).UTC()

	buckets := make([]HourlyBucket, 24)
	for h := range 24 {
		hStart := day.Add(time.Duration(h) * time.Hour)
		buckets[h] = HourlyBucket{
			Hour:  h,
			Start: hStart.UTC().Format(time.RFC3339),
			End:   hStart.Add(time.Hour).UTC().Format(time.RFC3339),
		}
	}
	out := BotHourlyTimeline{
		TenantID: string(tenantID),
		Date:     day.Format("2006-01-02"),
		Timezone: tz,
		Buckets:  buckets,
		ByFault:  map[string]int{},
	}

	err = runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		rows, qerr := tx.Query(ctx, `
			SELECT
				EXTRACT(HOUR FROM asked_at AT TIME ZONE $3)::int AS hr,
				COUNT(*)::int,
				COUNT(*) FILTER (WHERE outcome = 'RESOLVED')::int,
				COUNT(*) FILTER (WHERE outcome IN ('OUT_OF_SCOPE', 'DENIED', 'FORBIDDEN', 'INSUFFICIENT_EVIDENCE', 'CLARIFICATION_REQUIRED'))::int,
				COUNT(*) FILTER (WHERE outcome = 'SYSTEM_FAILURE')::int,
				COALESCE(AVG(total_ms), 0)::bigint,
				COALESCE(PERCENTILE_CONT(0.95) WITHIN GROUP (ORDER BY total_ms), 0)::bigint
			FROM eais_decision_records
			WHERE asked_at >= $1 AND asked_at < $2
			GROUP BY hr
			ORDER BY hr`,
			dayStartUTC, dayEndUTC, tz)
		if qerr != nil {
			return qerr
		}
		defer rows.Close()
		for rows.Next() {
			var hr, total, resolved, blocked, sysFail int
			var avgMs, p95Ms int64
			if serr := rows.Scan(&hr, &total, &resolved, &blocked, &sysFail, &avgMs, &p95Ms); serr != nil {
				return serr
			}
			if hr >= 0 && hr < 24 {
				out.Buckets[hr].Total = total
				out.Buckets[hr].Resolved = resolved
				out.Buckets[hr].Blocked = blocked
				out.Buckets[hr].SystemFail = sysFail
				out.Buckets[hr].AvgLatencyMs = avgMs
				out.Buckets[hr].P95LatencyMs = p95Ms
				out.TotalRequests += total
				out.ResolvedCount += resolved
				out.BlockedCount += blocked
				out.SystemFailCount += sysFail
			}
		}

		fRows, ferr := tx.Query(ctx, `
			SELECT fault, COUNT(*)::int
			FROM eais_decision_records
			WHERE asked_at >= $1 AND asked_at < $2 AND fault <> ''
			GROUP BY fault`,
			dayStartUTC, dayEndUTC)
		if ferr != nil {
			return ferr
		}
		defer fRows.Close()
		for fRows.Next() {
			var fault string
			var cnt int
			if serr := fRows.Scan(&fault, &cnt); serr == nil {
				out.ByFault[fault] = cnt
			}
		}
		return nil
	})
	return out, err
}

func (s *Store) GetKnowledgeGaps(ctx context.Context, tenantID contracts.TenantID, days, limit int) ([]KnowledgeGapRow, error) {
	if s == nil || s.pool == nil {
		return nil, fmt.Errorf("pgstore: store is not initialized")
	}
	if days <= 0 || days > 365 {
		days = 30
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	since := time.Now().UTC().Add(-time.Duration(days) * 24 * time.Hour)
	out := make([]KnowledgeGapRow, 0)
	err := runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		rows, qerr := tx.Query(ctx, `
			SELECT
				MIN(question) AS sample_question,
				outcome,
				block_layer,
				COUNT(*)::int AS hit_count,
				COUNT(*) FILTER (WHERE verdict = 'UNREVIEWED')::int AS unreviewed_count,
				MAX(created_at) AS last_seen_at,
				(ARRAY_AGG(trace_id ORDER BY created_at DESC))[1] AS latest_trace_id
			FROM eais_block_events
			WHERE created_at >= $1
			  AND outcome IN ('INSUFFICIENT_EVIDENCE', 'CLARIFICATION_REQUIRED')
			GROUP BY LOWER(TRIM(question)), outcome, block_layer
			ORDER BY hit_count DESC, last_seen_at DESC
			LIMIT $2`,
			since, limit)
		if qerr != nil {
			return qerr
		}
		defer rows.Close()
		for rows.Next() {
			var r KnowledgeGapRow
			var lastSeen time.Time
			if serr := rows.Scan(&r.Question, &r.Outcome, &r.BlockLayer, &r.HitCount, &r.UnreviewedCount, &lastSeen, &r.LatestTraceID); serr != nil {
				return serr
			}
			r.LastSeenAt = lastSeen.UTC().Format(time.RFC3339)
			out = append(out, r)
		}
		return nil
	})
	return out, err
}

func (s *Store) GetQuotaStatus(ctx context.Context, tenantID contracts.TenantID, period string) (QuotaStatus, error) {
	if s == nil || s.pool == nil {
		return QuotaStatus{}, fmt.Errorf("pgstore: store is not initialized")
	}
	p := strings.TrimSpace(period)
	if p == "" {
		p = time.Now().UTC().Format("2006-01")
	}
	out := QuotaStatus{TenantID: string(tenantID), Period: p}
	err := runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		var updated time.Time
		qerr := tx.QueryRow(ctx, `
			SELECT used, blocked, updated_at
			FROM eais_quota_usage
			WHERE tenant_id = $1 AND period = $2`,
			string(tenantID), p).Scan(&out.Used, &out.Blocked, &updated)
		if qerr != nil && !errors.Is(qerr, pgx.ErrNoRows) {
			return qerr
		}
		if qerr == nil {
			out.UpdatedAt = updated.UTC().Format(time.RFC3339)
		}
		werr := tx.QueryRow(ctx, `
			SELECT balance FROM eais_tenant_wallets WHERE tenant_id = $1`,
			string(tenantID)).Scan(&out.WalletBalance)
		if werr != nil && !errors.Is(werr, pgx.ErrNoRows) {
			return werr
		}
		return nil
	})
	return out, err
}
