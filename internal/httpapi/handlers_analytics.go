package httpapi

import (
	"context"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/luannt2002/eais/core/auth"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/platform/pgstore"
)

type pgAnalyticsStore interface {
	GetBotOverview(ctx context.Context, tenantID contracts.TenantID, workspaceID string, days int) (pgstore.BotOverviewRow, error)
	GetBotDetailAnalytics(ctx context.Context, tenantID contracts.TenantID, f pgstore.BotAnalyticsFilter) (pgstore.BotDetailAnalytics, error)
}

type pgTimelineAnalyticsStore interface {
	GetBotHourlyTimeline(ctx context.Context, tenantID contracts.TenantID, dateStr, tzName string) (pgstore.BotHourlyTimeline, error)
	GetKnowledgeGaps(ctx context.Context, tenantID contracts.TenantID, days, limit int) ([]pgstore.KnowledgeGapRow, error)
	GetQuotaStatus(ctx context.Context, tenantID contracts.TenantID, period string) (pgstore.QuotaStatus, error)
}

type workspaceOverviewRow struct {
	WorkspaceID      string  `json:"workspace_id"`
	BotCount         int     `json:"bot_count"`
	TotalRequests    int     `json:"total_requests"`
	ResolvedCount    int     `json:"resolved_count"`
	BlockedCount     int     `json:"blocked_count"`
	TotalTokens      int64   `json:"total_tokens"`
	EstimatedCostUSD float64 `json:"estimated_cost_usd"`
}

type analyticsOverviewResp struct {
	Days             int                      `json:"days"`
	TotalWorkspaces  int                      `json:"total_workspaces"`
	TotalBots        int                      `json:"total_bots"`
	TotalRequests    int                      `json:"total_requests"`
	TotalTokens      int64                    `json:"total_tokens"`
	EstimatedCostUSD float64                  `json:"estimated_cost_usd"`
	EstimatedCostVND int64                    `json:"estimated_cost_vnd"`
	Workspaces       []workspaceOverviewRow   `json:"workspaces"`
	Bots             []pgstore.BotOverviewRow `json:"bots"`
}

func (s *server) analyticsOverview(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	pg, ok := any(s.st).(pgAnalyticsStore)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ thống kê PostgreSQL", Fault: contracts.FaultCode})
		return
	}
	days := parseQueryInt(r.URL.Query().Get("days"), 30, 1, 365)

	type botTarget struct {
		tenantID    contracts.TenantID
		workspaceID string
	}
	targets := make([]botTarget, 0, 8)
	seen := make(map[contracts.TenantID]bool)

	if !pr.IsDelegated() {
		if ml, ok := any(s.st).(interface {
			ListMemberships(ctx context.Context, subject string) ([]auth.MemberRecord, error)
		}); ok && pr.ID != "" {
			if rows, err := ml.ListMemberships(r.Context(), pr.ID); err == nil {
				for _, m := range rows {
					if !m.Active {
						continue
					}
					tid := m.TenantID
					if _, loaded := s.appFor(contracts.Principal{TenantID: tid}); !loaded {
						continue
					}
					if !seen[tid] {
						seen[tid] = true
						ws := string(m.WorkspaceID)
						if ws == "" {
							ws = "default"
						}
						targets = append(targets, botTarget{tenantID: tid, workspaceID: ws})
					}
				}
			}
		}
	}
	if len(targets) == 0 && pr.TenantID != "" {
		targets = append(targets, botTarget{tenantID: pr.TenantID, workspaceID: "default"})
	}

	type botFetchResult struct {
		row pgstore.BotOverviewRow
		ok  bool
	}
	fetched := make([]botFetchResult, len(targets))
	g, gctx := errgroup.WithContext(r.Context())
	g.SetLimit(6)
	for i, t := range targets {
		g.Go(func() error {
			row, err := pg.GetBotOverview(gctx, t.tenantID, t.workspaceID, days)
			if err != nil {
				if s.log != nil {
					s.log.Warn("analytics overview bot fetch failed", "tenant", t.tenantID, "err", err.Error())
				}
				return nil
			}
			fetched[i] = botFetchResult{row: row, ok: true}
			return nil
		})
	}
	_ = g.Wait()

	bots := make([]pgstore.BotOverviewRow, 0, len(targets))
	wsMap := make(map[string]*workspaceOverviewRow)
	var totalReqs int
	var totalTokens int64
	var totalCost float64
	var totalCostVND int64

	for _, item := range fetched {
		if !item.ok {
			continue
		}
		row := item.row
		bots = append(bots, row)
		totalReqs += row.TotalRequests
		botTokens := row.InputTokens + row.OutputTokens
		totalTokens += botTokens
		totalCost += row.EstimatedCostUSD
		totalCostVND += row.EstimatedCostVND

		ws, exists := wsMap[row.WorkspaceID]
		if !exists {
			ws = &workspaceOverviewRow{WorkspaceID: row.WorkspaceID}
			wsMap[row.WorkspaceID] = ws
		}
		ws.BotCount++
		ws.TotalRequests += row.TotalRequests
		ws.ResolvedCount += row.ResolvedCount
		ws.BlockedCount += row.BlockedCount
		ws.TotalTokens += botTokens
		ws.EstimatedCostUSD = math.Round((ws.EstimatedCostUSD+row.EstimatedCostUSD)*100000) / 100000
	}

	workspaces := make([]workspaceOverviewRow, 0, len(wsMap))
	for _, ws := range wsMap {
		workspaces = append(workspaces, *ws)
	}
	roundedUSD := math.Round(totalCost*100000) / 100000
	writeJSON(w, http.StatusOK, analyticsOverviewResp{
		Days:             days,
		TotalWorkspaces:  len(workspaces),
		TotalBots:        len(bots),
		TotalRequests:    totalReqs,
		TotalTokens:      totalTokens,
		EstimatedCostUSD: roundedUSD,
		EstimatedCostVND: totalCostVND,
		Workspaces:       workspaces,
		Bots:             bots,
	})
}

func (s *server) analyticsBotDetail(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	pg, ok := any(s.st).(pgAnalyticsStore)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ thống kê PostgreSQL", Fault: contracts.FaultCode})
		return
	}
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	q := r.URL.Query()
	principalFilter := strings.TrimSpace(q.Get("principal"))
	if !s.fullAccess(pr) {
		principalFilter = pr.ID
	}
	filter := pgstore.BotAnalyticsFilter{
		Days:        parseQueryInt(q.Get("days"), 30, 1, 365),
		From:        parseQueryTime(q.Get("from")),
		To:          parseQueryTime(q.Get("to")),
		Outcome:     strings.TrimSpace(q.Get("outcome")),
		Route:       strings.TrimSpace(q.Get("route")),
		PrincipalID: principalFilter,
		Search:      strings.TrimSpace(q.Get("q")),
		Limit:       parseQueryInt(q.Get("limit"), 50, 1, 200),
	}
	detail, err := pg.GetBotDetailAnalytics(r.Context(), pr.TenantID, filter)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errBody{Error: "không đọc được thống kê chi tiết của bot", Fault: contracts.FaultData})
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *server) analyticsBotTimeline(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	pg, ok := any(s.st).(pgTimelineAnalyticsStore)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ timeline theo giờ", Fault: contracts.FaultCode})
		return
	}
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	q := r.URL.Query()
	tl, err := pg.GetBotHourlyTimeline(r.Context(), pr.TenantID, q.Get("date"), q.Get("tz"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: err.Error(), Fault: contracts.FaultInput})
		return
	}
	writeJSON(w, http.StatusOK, tl)
}

func (s *server) analyticsBotGaps(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	pg, ok := any(s.st).(pgTimelineAnalyticsStore)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ thống kê khoảng trống tri thức", Fault: contracts.FaultCode})
		return
	}
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	q := r.URL.Query()
	days := parseQueryInt(q.Get("days"), 30, 1, 365)
	limit := parseQueryInt(q.Get("limit"), 20, 1, 100)
	gaps, err := pg.GetKnowledgeGaps(r.Context(), pr.TenantID, days, limit)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errBody{Error: "không đọc được danh sách khoảng trống tri thức", Fault: contracts.FaultData})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"tenant_id": pr.TenantID,
		"days":      days,
		"gaps":      gaps,
	})
}

func (s *server) analyticsQuota(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	pg, ok := any(s.st).(pgTimelineAnalyticsStore)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ hạn mức sử dụng", Fault: contracts.FaultCode})
		return
	}
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	status, err := pg.GetQuotaStatus(r.Context(), pr.TenantID, r.URL.Query().Get("period"))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errBody{Error: "không đọc được hạn mức tổ chức", Fault: contracts.FaultData})
		return
	}
	cfg := s.tenantQuotaConfig(r.Context(), pr.TenantID)
	writeJSON(w, http.StatusOK, map[string]any{
		"tenant_id":      status.TenantID,
		"period":         status.Period,
		"used":           status.Used,
		"blocked":        status.Blocked,
		"monthly_quota":  cfg.MonthlyQuota,
		"overage_price":  cfg.OveragePrice,
		"wallet_balance": status.WalletBalance,
		"updated_at":     status.UpdatedAt,
	})
}

func parseQueryTime(raw string) *time.Time {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return nil
	}
	u := t.UTC()
	return &u
}

func parseQueryInt(raw string, def, minVal, maxVal int) int {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n < minVal {
		return def
	}
	if n > maxVal {
		return maxVal
	}
	return n
}
