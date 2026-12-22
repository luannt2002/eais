package runtime

import (
	"context"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/entityresolution"
	"github.com/luannt2002/eais/data/sourceoftruth"
	"github.com/luannt2002/eais/execution/pipeline"
	"github.com/luannt2002/eais/intelligence/models"
	"github.com/luannt2002/eais/intelligence/rag"
	pgstore "github.com/luannt2002/eais/internal/store/pg"
	"github.com/luannt2002/eais/observability/traces"
	"github.com/luannt2002/eais/reliability/validation"
)

func (a *App) loadInto(ctx context.Context, info pgstore.LoadInfo, entities []entityresolution.Entity, facts []sourceoftruth.Fact, docs []rag.Document) error {
	if l := ledgerOf(a.Store); l != nil {
		return l.LoadWithVersion(ctx, info, entities, facts, docs)
	}
	return a.Store.Load(ctx, entities, facts, docs)
}

type MeteredModel struct {
	Inner models.Gateway
	Name  string
}

type usageKey struct{}

type UsageAcc struct {
	mu     sync.Mutex
	calls  int
	tokens contracts.Usage
}

func WithUsage(ctx context.Context) (context.Context, *UsageAcc) {
	acc := &UsageAcc{}
	return context.WithValue(ctx, usageKey{}, acc), acc
}

func (m *MeteredModel) Generate(ctx context.Context, req models.Request) (contracts.Draft, error) {
	d, err := m.Inner.Generate(ctx, req)
	if _, own := m.Inner.(AnswerFallback); !own {
		countUsage(ctx, d.Usage)
	}
	return d, err
}

type MeteredVision struct {
	Inner pipeline.VisionExtractor
	Name  string
}

func (m *MeteredVision) Extract(ctx context.Context, question string, attachments []contracts.Attachment) ([]contracts.MediaObservation, error) {
	obs, err := m.Inner.Extract(ctx, question, attachments)
	for _, o := range obs {
		countUsage(ctx, o.Usage)
	}
	return obs, err
}

type MeteredAudio struct {
	Inner pipeline.AudioTranscriber
	Name  string
}

func (m *MeteredAudio) Transcribe(ctx context.Context, att contracts.Attachment) (contracts.MediaObservation, error) {
	obs, err := m.Inner.Transcribe(ctx, att)
	countUsage(ctx, obs.Usage)
	return obs, err
}

func countUsage(ctx context.Context, u contracts.Usage) {
	if acc, ok := ctx.Value(usageKey{}).(*UsageAcc); ok {
		acc.mu.Lock()
		acc.calls++
		acc.tokens.InputTokens += u.InputTokens
		acc.tokens.OutputTokens += u.OutputTokens
		acc.tokens.CacheRead += u.CacheRead
		acc.tokens.CacheWrite += u.CacheWrite
		acc.mu.Unlock()
	}
}

const (
	AnswerBudget  = 600 * time.Second
	AnswerReserve = 3 * time.Second
)

func BuildResilientAnswerer(backends ...models.ProviderBackend) models.Gateway {
	if len(backends) == 1 {
		return backends[0].Gateway
	}
	failover := &models.FailoverGateway{
		Backends: backends,
		Breaker:  models.NewProviderCircuitBreaker(60 * time.Second),
		Router:   models.NewAdaptiveLatencyRouter(nil, 0.25),
	}
	if ms, err := strconv.Atoi(os.Getenv("EAIS_HEDGE_DELAY_MS")); err == nil && ms > 0 && len(backends) >= 2 {
		return &models.HedgedGateway{
			Primary:    failover,
			Backup:     backends[1].Gateway,
			HedgeDelay: time.Duration(ms) * time.Millisecond,
		}
	}
	return failover
}

type AnswerFallback struct {
	Model  models.Gateway
	Budget time.Duration
	Log    *slog.Logger
}

func (f AnswerFallback) Generate(ctx context.Context, req models.Request) (contracts.Draft, error) {
	if req.Hybrid {
		return (&models.Extractive{}).Generate(ctx, req)
	}
	budget := f.Budget
	if dl, ok := ctx.Deadline(); ok {
		budget = min(budget, time.Until(dl)-AnswerReserve)
	}
	var reason string
	switch {
	case req.Secret || traces.Sanitize(req.Question) != req.Question:
		reason = "câu có chuỗi giống bí mật, không gửi ra ngoài"
		if f.Log != nil {
			f.Log.Warn("model sinh câu: câu hỏi mang chuỗi giống bí mật, không gửi ra ngoài; lượt này trích nguyên văn")
		}
	case evidenceHasSecret(req.Evidence):
		reason = "bằng chứng có chuỗi giống bí mật, không gửi ra ngoài"
		if f.Log != nil {
			f.Log.Warn("model sinh câu: bằng chứng mang chuỗi giống bí mật, không gửi ra ngoài; lượt này trích nguyên văn")
		}
	case budget <= 0:
		reason = "hạn lượt không đủ, không gọi model"
		if f.Log != nil {
			f.Log.Warn("model sinh câu: hạn lượt còn không đủ, không gọi model; lượt này trích nguyên văn")
		}
	default:
		mctx, cancel := context.WithTimeout(ctx, budget)
		d, err := f.Model.Generate(mctx, req)
		cancel()
		countUsage(ctx, d.Usage)
		if err != nil {
			fault, msg := traces.SanitizeError(err)
			if fault == contracts.FaultCode {
				if f.Log != nil {
					f.Log.Error("model sinh câu bị từ chối: lỗi CẤU HÌNH — kiểm EAIS_ANSWER_* (khoá / model / điểm cuối)", "fault", fault, "lỗi", msg)
				}
				return contracts.Draft{}, &contracts.Fault{Label: contracts.ThirdParty("answer", "config"), Err: err}
			}
			if contracts.IsThirdParty(err) && !contracts.Retryable(err) {
				if f.Log != nil {
					f.Log.Error("model sinh câu bị từ chối: TÀI KHOẢN nhà cung cấp (hết số dư / chưa thanh toán / không có quyền)", "fault", fault, "lỗi", msg)
				}
				return contracts.Draft{}, err
			}
		}
		if req.RawPrompt && err == nil && strings.TrimSpace(d.Text) != "" {
			return d, nil
		}
		if reason = f.unusable(d, err, req.Evidence); reason == "" {
			return d, nil
		}
	}

	x, err := (&models.Extractive{}).Generate(ctx, req)
	x.Model += " (dự phòng — " + reason + ")"
	return x, err
}

func evidenceHasSecret(ev []contracts.Evidence) bool {
	for _, item := range ev {
		if traces.Sanitize(item.Text) != item.Text {
			return true
		}
	}
	return false
}

func (f AnswerFallback) unusable(d contracts.Draft, err error, ev []contracts.Evidence) string {
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		if f.Log != nil {
			f.Log.Warn("model sinh câu lỗi tạm thời: lượt này trích nguyên văn", "fault", fault, "lỗi", msg)
		}
		return "model lỗi " + fault
	}
	if v := validation.Bound(d, ev); !d.Refused && len(v) > 0 {
		if f.Log != nil {
			f.Log.Warn("model sinh câu trả bản nháp sai khuôn: lượt này trích nguyên văn", "vi_pham", v[0].Code, "so_claim", len(d.Claims))
		}
		return "bản nháp sai khuôn " + v[0].Code
	}
	return ""
}

const RewriteTurns = 10

type MeteredRewriter struct{ Inner pipeline.QueryRewriter }

func (m MeteredRewriter) Rewrite(ctx context.Context, req pipeline.RewriteRequest) (pipeline.RewriteResult, error) {
	r, err := m.Inner.Rewrite(ctx, req)
	countUsage(ctx, r.Usage)
	return r, err
}

func (a *UsageAcc) Record(traceID, model string) pgstore.UsageRecord {
	a.mu.Lock()
	defer a.mu.Unlock()
	return pgstore.UsageRecord{TraceID: traceID, Model: model, Calls: a.calls, Tokens: a.tokens}
}
