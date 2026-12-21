package pgstore

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/luannt2002/eais/core/contracts"
	storecontracts "github.com/luannt2002/eais/internal/store/contracts"
)

type BotOverviewRow = storecontracts.BotOverviewRow

type StageLatencyBreakdown = storecontracts.StageLatencyBreakdown

type BotRequestRow = storecontracts.BotRequestRow

type BotAnalyticsFilter = storecontracts.BotAnalyticsFilter

type BotDetailAnalytics = storecontracts.BotDetailAnalytics

func estimateTokenCostUSD(model string, inTok, outTok, cacheRead int64) float64 {
	if strings.HasSuffix(strings.ToLower(strings.TrimSpace(model)), ":free") {
		return 0
	}
	uncachedIn := max(int64(0), inTok-cacheRead)
	usd := float64(uncachedIn)*DefaultInputPer1MUSD/1_000_000.0 +
		float64(cacheRead)*DefaultCacheReadPer1MUSD/1_000_000.0 +
		float64(outTok)*DefaultOutputPer1MUSD/1_000_000.0
	return math.Round(usd*100000) / 100000
}

func (s *Store) GetBotOverview(ctx context.Context, tenantID contracts.TenantID, workspaceID string, days int) (BotOverviewRow, error) {
	return s.getBotOverviewWithPricing(ctx, tenantID, workspaceID, days, s.loadPricingMap(ctx))
}

func (s *Store) getBotOverviewWithPricing(ctx context.Context, tenantID contracts.TenantID, workspaceID string, days int, pricing map[string]ModelPricing) (BotOverviewRow, error) {
	if days <= 0 || days > 365 {
		days = 30
	}
	since := time.Now().UTC().Add(-time.Duration(days) * 24 * time.Hour)
	out := BotOverviewRow{TenantID: string(tenantID), WorkspaceID: workspaceID}
	if out.WorkspaceID == "" {
		out.WorkspaceID = "default"
	}
	if s == nil || s.pool == nil {
		return out, fmt.Errorf("pgstore: store is not initialized")
	}

	err := runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		var avgMs, p95Ms float64
		var lastAt *time.Time
		err := tx.QueryRow(ctx, `
			SELECT
				COUNT(*),
				COUNT(*) FILTER (WHERE outcome = 'RESOLVED'),
				COUNT(*) FILTER (WHERE outcome IN ('OUT_OF_SCOPE', 'DENIED', 'FORBIDDEN', 'INSUFFICIENT_EVIDENCE', 'CLARIFICATION_REQUIRED')),
				COUNT(*) FILTER (WHERE outcome = 'SYSTEM_FAILURE'),
				COALESCE(AVG(total_ms), 0),
				COALESCE(PERCENTILE_CONT(0.95) WITHIN GROUP (ORDER BY total_ms), 0),
				MAX(asked_at)
			FROM eais_decision_records
			WHERE asked_at >= $1`, since,
		).Scan(&out.TotalRequests, &out.ResolvedCount, &out.BlockedCount, &out.SystemFailCount, &avgMs, &p95Ms, &lastAt)
		if err != nil {
			return err
		}
		out.AvgLatencyMs = int64(math.Round(avgMs))
		out.P95LatencyMs = int64(math.Round(p95Ms))
		if lastAt != nil {
			out.LastActivityAt = lastAt.UTC().Format(time.RFC3339)
		}
		if out.TotalRequests > 0 {
			out.SuccessRatePct = math.Round(float64(out.ResolvedCount)*1000/float64(out.TotalRequests)) / 10
		}

		rows, err := tx.Query(ctx, `
			SELECT u.model, COALESCE(SUM(u.input_tokens), 0), COALESCE(SUM(u.output_tokens), 0), COALESCE(SUM(u.cache_read), 0)
			FROM eais_usage_records u
			JOIN eais_decision_records d ON d.tenant_id = u.tenant_id AND d.trace_id = u.trace_id
			WHERE d.asked_at >= $1
			GROUP BY u.model`, since)
		if err != nil {
			return err
		}
		defer rows.Close()
		var totalCost float64
		var totalVND int64
		for rows.Next() {
			var m string
			var inT, outT, cacheT int64
			if err := rows.Scan(&m, &inT, &outT, &cacheT); err != nil {
				return err
			}
			out.InputTokens += inT
			out.OutputTokens += outT
			out.CacheReadTokens += cacheT
			usd, vnd := estimateCostWithPricing(pricing, m, inT, outT, cacheT)
			totalCost += usd
			totalVND += vnd
		}
		out.EstimatedCostUSD = math.Round(totalCost*100000) / 100000
		out.EstimatedCostVND = totalVND

		_ = tx.QueryRow(ctx, `SELECT COUNT(*) FROM eais_documents`).Scan(&out.DocCount)
		_ = tx.QueryRow(ctx, `SELECT COUNT(*) FROM eais_document_vectors`).Scan(&out.VectorCount)
		return nil
	})
	return out, err
}

type spanMetric struct {
	Name       string `json:"name"`
	Stage      string `json:"stage"`
	Ms         int64  `json:"ms"`
	DurationMs int64  `json:"duration_ms"`
}

func extractSpanMs(raw []byte) map[string]int64 {
	res := make(map[string]int64, 6)
	if len(raw) == 0 {
		return res
	}
	var spans []spanMetric
	if err := json.Unmarshal(raw, &spans); err != nil {
		return res
	}
	for _, sp := range spans {
		key := strings.ToLower(strings.TrimSpace(sp.Name))
		if key == "" {
			key = strings.ToLower(strings.TrimSpace(sp.Stage))
		}
		ms := sp.Ms
		if ms == 0 {
			ms = sp.DurationMs
		}
		res[key] += ms
	}
	return res
}

func (s *Store) GetBotDetailAnalytics(ctx context.Context, tenantID contracts.TenantID, f BotAnalyticsFilter) (BotDetailAnalytics, error) {
	if f.Days <= 0 || f.Days > 365 {
		f.Days = 30
	}
	if f.Limit <= 0 || f.Limit > 200 {
		f.Limit = 50
	}
	since := time.Now().UTC().Add(-time.Duration(f.Days) * 24 * time.Hour)
	pricing := s.loadPricingMap(ctx)
	summary, err := s.getBotOverviewWithPricing(ctx, tenantID, "", f.Days, pricing)
	if err != nil {
		return BotDetailAnalytics{}, err
	}
	out := BotDetailAnalytics{
		TenantID:   string(tenantID),
		Days:       f.Days,
		Summary:    summary,
		ByOutcome:  map[string]int{},
		ByRoute:    map[string]int{},
		Principals: []string{},
		Requests:   []BotRequestRow{},
		LatencyBreakdown: StageLatencyBreakdown{
			TotalAvgMs: summary.AvgLatencyMs,
			TotalP95Ms: summary.P95LatencyMs,
		},
	}

	err = runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		oRows, err := tx.Query(ctx, `SELECT outcome, COUNT(*) FROM eais_decision_records WHERE asked_at >= $1 GROUP BY outcome`, since)
		if err != nil {
			return err
		}
		for oRows.Next() {
			var k string
			var c int
			if oRows.Scan(&k, &c) == nil {
				out.ByOutcome[k] = c
			}
		}
		oRows.Close()

		rRows, err := tx.Query(ctx, `SELECT route, COUNT(*) FROM eais_decision_records WHERE asked_at >= $1 GROUP BY route`, since)
		if err != nil {
			return err
		}
		for rRows.Next() {
			var k string
			var c int
			if rRows.Scan(&k, &c) == nil && k != "" {
				out.ByRoute[k] = c
			}
		}
		rRows.Close()

		pRows, err := tx.Query(ctx, `SELECT DISTINCT principal_id FROM eais_decision_records WHERE asked_at >= $1 ORDER BY principal_id LIMIT 100`, since)
		if err == nil {
			for pRows.Next() {
				var p string
				if pRows.Scan(&p) == nil && p != "" {
					out.Principals = append(out.Principals, p)
				}
			}
			pRows.Close()
		}

		fromAt := since
		if f.From != nil {
			fromAt = f.From.UTC()
		}
		toAt := time.Now().UTC().Add(time.Minute)
		if f.To != nil {
			toAt = f.To.UTC()
		}
		qRows, err := tx.Query(ctx, `
			SELECT
				d.trace_id, d.asked_at, d.principal_id, d.question, d.intent, d.route, d.outcome, d.verdict,
				d.total_ms, d.spans,
				COALESCE(MAX(u.model), ''),
				COALESCE(SUM(u.input_tokens), 0),
				COALESCE(SUM(u.output_tokens), 0),
				COALESCE(SUM(u.cache_read), 0)
			FROM eais_decision_records d
			LEFT JOIN eais_usage_records u ON u.tenant_id = d.tenant_id AND u.trace_id = d.trace_id
			WHERE d.asked_at >= $1 AND d.asked_at < $2
			  AND ($3 = '' OR d.outcome = $3)
			  AND ($4 = '' OR d.route = $4)
			  AND ($5 = '' OR d.principal_id = $5)
			  AND ($6 = '' OR d.question ILIKE '%' || $6 || '%' OR d.trace_id ILIKE '%' || $6 || '%')
			GROUP BY d.tenant_id, d.trace_id, d.asked_at, d.principal_id, d.question, d.intent, d.route, d.outcome, d.verdict, d.total_ms, d.spans
			ORDER BY d.asked_at DESC
			LIMIT $7`,
			fromAt,
			toAt,
			strings.ToUpper(strings.TrimSpace(f.Outcome)),
			strings.ToUpper(strings.TrimSpace(f.Route)),
			strings.TrimSpace(f.PrincipalID),
			strings.TrimSpace(f.Search),
			f.Limit,
		)
		if err != nil {
			return err
		}
		defer qRows.Close()

		var sumNorm, sumInt, sumRet, sumGen, sumVal int64
		var countSpans int64
		for qRows.Next() {
			var row BotRequestRow
			var askedAt time.Time
			var rawSpans []byte
			if err := qRows.Scan(
				&row.TraceID, &askedAt, &row.PrincipalID, &row.Question, &row.Intent, &row.Route,
				&row.Outcome, &row.Verdict, &row.TotalMs, &rawSpans,
				&row.Model, &row.InputTokens, &row.OutputTokens, &row.CacheReadTokens,
			); err != nil {
				return err
			}
			row.AskedAt = askedAt.UTC().Format(time.RFC3339)
			sp := extractSpanMs(rawSpans)
			row.RetrieveMs = sp["retrieve"]
			row.GenerateMs = sp["generate"]
			row.ValidateMs = sp["validate"]
			row.EstimatedCostUSD, row.EstimatedCostVND = estimateCostWithPricing(pricing, row.Model, row.InputTokens, row.OutputTokens, row.CacheReadTokens)

			sumNorm += sp["normalize"]
			sumInt += sp["intent"]
			sumRet += row.RetrieveMs
			sumGen += row.GenerateMs
			sumVal += row.ValidateMs
			countSpans++
			out.Requests = append(out.Requests, row)
		}
		if countSpans > 0 {
			out.LatencyBreakdown.NormalizeAvgMs = sumNorm / countSpans
			out.LatencyBreakdown.IntentAvgMs = sumInt / countSpans
			out.LatencyBreakdown.RetrieveAvgMs = sumRet / countSpans
			out.LatencyBreakdown.GenerateAvgMs = sumGen / countSpans
			out.LatencyBreakdown.ValidateAvgMs = sumVal / countSpans
		}
		return qRows.Err()
	})
	return out, err
}
