package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/execution/quota"
	"github.com/luannt2002/eais/internal/httpapi/middleware"
	"github.com/luannt2002/eais/internal/packloader"
	"github.com/luannt2002/eais/observability/traces"
)

type quotaConsumer interface {
	ConsumeQuota(ctx context.Context, tenantID contracts.TenantID, period string, amount int64, cfg quota.QuotaConfig) (quota.ConsumeDecision, error)
}

func (s *server) tenantQuotaConfig(ctx context.Context, tid contracts.TenantID) (quota.QuotaConfig, error) {
	cs, ok := any(s.st).(packloader.ConfigSyncStore)
	if !ok {
		return quota.QuotaConfig{}, nil
	}
	snap, found, err := cs.LatestConfigVersion(ctx, tid)
	if err != nil {
		return quota.QuotaConfig{}, err
	}
	if !found || snap.Bundle.Extra == nil {
		return quota.QuotaConfig{}, nil
	}
	raw, ok := snap.Bundle.Extra["quota"].(map[string]any)
	if !ok {
		return quota.QuotaConfig{}, nil
	}
	return quota.QuotaConfig{
		MonthlyQuota:    toInt64(raw["monthly_quota"]),
		OveragePrice:    toInt64(raw["overage_price"]),
		DailyTokenLimit: toInt64(raw["daily_token_limit"]),
	}, nil
}

func toInt64(v any) int64 {
	switch n := v.(type) {
	case float64:
		return int64(n)
	case int64:
		return n
	case int:
		return int64(n)
	default:
		return 0
	}
}

func (s *server) checkTenantQuota(ctx context.Context, w http.ResponseWriter, pr contracts.Principal, useDraft bool) bool {
	if useDraft {
		return true
	}
	qc, ok := any(s.st).(quotaConsumer)
	if !ok {
		return true
	}
	cfg, err := s.tenantQuotaConfig(ctx, pr.TenantID)
	if err != nil {
		return s.handleQuotaStoreError(w, pr.TenantID, "config_lookup", err)
	}
	now := time.Now().UTC()
	if cfg.MonthlyQuota > 0 {
		period := now.Format("2006-01")
		dec, err := qc.ConsumeQuota(ctx, pr.TenantID, period, 1, cfg)
		if err != nil {
			return s.handleQuotaStoreError(w, pr.TenantID, "monthly_requests", err)
		}
		w.Header().Set("X-EAIS-Quota-Used", strconv.FormatInt(dec.Used, 10))
		w.Header().Set("X-EAIS-Quota-Limit", strconv.FormatInt(dec.Quota, 10))
		if !dec.Allowed {
			writeJSON(w, http.StatusTooManyRequests, errBody{
				Error: fmt.Sprintf("tổ chức đã dùng hết hạn mức tháng %s (%d/%d lượt)", period, dec.Used, dec.Quota),
				Fault: contracts.FaultPolicy,
			})
			return false
		}
	}
	if cfg.DailyTokenLimit > 0 {
		dayPeriod := now.Format("2006-01-02") + ":tokens"
		dec, err := qc.ConsumeQuota(ctx, pr.TenantID, dayPeriod, 0, quota.QuotaConfig{MonthlyQuota: cfg.DailyTokenLimit})
		if err != nil {
			return s.handleQuotaStoreError(w, pr.TenantID, "daily_tokens", err)
		}
		w.Header().Set("X-EAIS-Token-Quota-Used", strconv.FormatInt(dec.Used, 10))
		w.Header().Set("X-EAIS-Token-Quota-Limit", strconv.FormatInt(dec.Quota, 10))
		if !dec.Allowed || dec.Used >= cfg.DailyTokenLimit {
			writeJSON(w, http.StatusTooManyRequests, errBody{
				Error: fmt.Sprintf("tổ chức đã dùng hết hạn mức token ngày %s (%d/%d tokens)", now.Format("2006-01-02"), dec.Used, cfg.DailyTokenLimit),
				Fault: contracts.FaultPolicy,
			})
			return false
		}
	}
	return true
}

func (s *server) handleQuotaStoreError(w http.ResponseWriter, tid contracts.TenantID, kind string, err error) bool {
	if s.features.QuotaFailClosed {
		if s.log != nil {
			s.log.Error("quota meter failed, rejecting request fail-closed", "tenant", tid, "kind", kind, "err", traces.Sanitize(err.Error()))
		}
		writeJSON(w, http.StatusServiceUnavailable, errBody{
			Error: "không kiểm tra được hạn mức tổ chức (fail-closed), vui lòng thử lại sau",
			Fault: contracts.FaultPolicy,
		})
		return false
	}
	s.cnt.QuotaFailOpen.Add(1)
	if s.log != nil {
		nowSec := time.Now().Unix()
		last := s.cnt.lastQuotaWarnUnix.Load()
		if nowSec-last >= 10 && s.cnt.lastQuotaWarnUnix.CompareAndSwap(last, nowSec) {
			s.log.Warn("quota meter failed, allowing request fail-open", "tenant", tid, "kind", kind, "fail_open_total", s.cnt.QuotaFailOpen.Load(), "err", traces.Sanitize(err.Error()))
		}
	}
	return true
}

func (s *server) recordTenantTokenUsage(ctx context.Context, pr contracts.Principal, totalTokens int64) {
	if totalTokens <= 0 {
		return
	}
	qc, ok := any(s.st).(quotaConsumer)
	if !ok {
		return
	}
	cfg, err := s.tenantQuotaConfig(ctx, pr.TenantID)
	if err != nil {
		if s.log != nil {
			s.log.Warn("daily token quota config lookup failed", "tenant", pr.TenantID, "tokens", totalTokens, "err", traces.Sanitize(err.Error()))
		}
		return
	}
	if cfg.DailyTokenLimit <= 0 {
		return
	}
	dayPeriod := time.Now().UTC().Format("2006-01-02") + ":tokens"
	if _, err := qc.ConsumeQuota(ctx, pr.TenantID, dayPeriod, totalTokens, quota.QuotaConfig{MonthlyQuota: cfg.DailyTokenLimit}); err != nil && s.log != nil {
		s.log.Warn("daily token quota metering failed", "tenant", pr.TenantID, "tokens", totalTokens, "err", traces.Sanitize(err.Error()))
	}
}

func coalesceBurstMessage(ctx context.Context, c *middleware.MessageCoalescer, tid contracts.TenantID, roomID, text string) (middleware.CoalesceResult, error) {
	if c == nil || strings.TrimSpace(roomID) == "" {
		return middleware.CoalesceResult{Coalesced: false, Merged: text}, nil
	}
	return c.Submit(ctx, string(tid)+":"+strings.TrimSpace(roomID), text)
}
