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

func (s *server) tenantQuotaConfig(ctx context.Context, tid contracts.TenantID) quota.QuotaConfig {
	cs, ok := any(s.st).(packloader.ConfigSyncStore)
	if !ok {
		return quota.QuotaConfig{}
	}
	snap, found, err := cs.LatestConfigVersion(ctx, tid)
	if err != nil || !found || snap.Bundle.Extra == nil {
		return quota.QuotaConfig{}
	}
	raw, ok := snap.Bundle.Extra["quota"].(map[string]any)
	if !ok {
		return quota.QuotaConfig{}
	}
	return quota.QuotaConfig{
		MonthlyQuota: toInt64(raw["monthly_quota"]),
		OveragePrice: toInt64(raw["overage_price"]),
	}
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
	cfg := s.tenantQuotaConfig(ctx, pr.TenantID)
	if cfg.MonthlyQuota <= 0 {
		return true
	}
	period := time.Now().UTC().Format("2006-01")
	dec, err := qc.ConsumeQuota(ctx, pr.TenantID, period, 1, cfg)
	if err != nil {
		if s.log != nil {
			s.log.Warn("quota meter failed, allowing request fail-open", "tenant", pr.TenantID, "err", traces.Sanitize(err.Error()))
		}
		return true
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
	return true
}

func coalesceBurstMessage(ctx context.Context, c *middleware.MessageCoalescer, tid contracts.TenantID, roomID, text string) (middleware.CoalesceResult, error) {
	if c == nil || strings.TrimSpace(roomID) == "" {
		return middleware.CoalesceResult{Coalesced: false, Merged: text}, nil
	}
	return c.Submit(ctx, string(tid)+":"+strings.TrimSpace(roomID), text)
}
