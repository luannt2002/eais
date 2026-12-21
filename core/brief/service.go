package brief

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/normalizer"
	"github.com/luannt2002/eais/core/proactive"
	"github.com/luannt2002/eais/pkg/guardrails/rolemask"
)

const (
	SlotTimeRange = "time_range"
	SlotAmountVND = "amount_vnd"

	timeRangeTTL = 24 * time.Hour
	amountTTL    = 30 * 24 * time.Hour
	minAmountVND = 1000
)

var slotLabels = map[string]string{SlotTimeRange: "thời gian", SlotAmountVND: "số tiền"}

type Observation struct {
	Lines       []string
	ResolvedRef string
	Question    *proactive.Question
}

type Service struct {
	Store Persistence
	PII   PIIChecker
}

func NewService(store Persistence, pii PIIChecker) *Service {
	return &Service{Store: store, PII: func(text string) bool {
		return builtinPII(text) || (pii != nil && pii(text))
	}}
}

func builtinPII(text string) bool {
	return strings.Contains(text, "@") || rolemask.Mask(text, false) != text
}

func KeyOf(pr contracts.Principal) Key {
	return Key{Tenant: string(pr.TenantID), Workspace: string(pr.WorkspaceID), User: pr.ID}
}

type clockKey struct{}

func WithClock(ctx context.Context, c normalizer.Clock) context.Context {
	return context.WithValue(ctx, clockKey{}, c)
}

func clockFrom(ctx context.Context, fallback time.Time) time.Time {
	if c, ok := ctx.Value(clockKey{}).(normalizer.Clock); ok && c != nil {
		return c.Now()
	}
	return fallback
}

func extractSlots(text string, clk normalizer.Clock) map[string]string {
	out := map[string]string{}
	if sp, err := normalizer.ResolveRelative(text, clk); err == nil {
		v := sp.From.Format("2006-01-02")
		if sp.Kind != "day" {
			v += ".." + sp.To.AddDate(0, 0, -1).Format("2006-01-02")
		}
		out[SlotTimeRange] = v
	}
	if m, ok := normalizer.FindMoney(text, minAmountVND); ok {
		out[SlotAmountVND] = strconv.FormatInt(m.VND, 10)
	}
	return out
}

func (s *Service) Observe(ctx context.Context, pr contracts.Principal, text string, now time.Time) (Observation, error) {
	if s == nil || s.Store == nil {
		return Observation{}, nil
	}
	now = clockFrom(ctx, now)
	slots := extractSlots(text, normalizer.FixedClock{T: now})
	var conflict *Conflict
	var lines []string
	var resolvedRef string
	err := s.Store.Update(ctx, KeyOf(pr), func(b *Brief) error {
		if ref, ok := b.ResolveOrdinal(text); ok {
			resolvedRef = ref
		}
		keys := make([]string, 0, len(slots))
		for k := range slots {
			keys = append(keys, k)
		}
		sortStrings(keys)
		for _, k := range keys {
			ttl := timeRangeTTL
			if k == SlotAmountVND {
				ttl = amountTTL
			} else {
				b.Delete(k)
			}
			if o := b.Apply(k, slots[k], SrcUserExplicit, ttl, now, s.PII); o.Kind == OutConflict && conflict == nil {
				conflict = o.Conflict
			}
		}
		b.Expire(now)
		for _, sl := range b.Snapshot() {
			lines = append(lines, sl.Key+": "+sl.Value)
		}
		return nil
	})
	if err != nil {
		return Observation{}, err
	}
	obs := Observation{Lines: lines, ResolvedRef: resolvedRef}
	if conflict != nil {
		obs.Question = ConflictQuestion(*conflict)
	}
	return obs, nil
}

func (s *Service) RecordResultRefs(ctx context.Context, pr contracts.Principal, ids []string) error {
	if s == nil || s.Store == nil || len(ids) == 0 {
		return nil
	}
	clean := make([]string, 0, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id != "" && !s.PII(id) {
			clean = append(clean, id)
		}
		if len(clean) >= MaxSlots {
			break
		}
	}
	if len(clean) == 0 {
		return nil
	}
	return s.Store.Update(ctx, KeyOf(pr), func(b *Brief) error {
		b.SetResultRefs(clean)
		return nil
	})
}

func ConflictQuestion(c Conflict) *proactive.Question {
	label := slotLabels[c.Key]
	if label == "" {
		label = c.Key
	}
	d := proactive.Decide(proactive.Input{
		Tier:      proactive.TierRead,
		Certainty: proactive.CertHigh,
		Ambiguities: []proactive.Ambiguity{{
			Type: proactive.AmbConflict, Key: c.Key,
			Detail:  "Trước đó bạn chốt " + label + " là " + c.OldValue + ", bây giờ là " + c.NewValue + ". Dùng giá trị nào?",
			Options: []string{c.OldValue, c.NewValue},
		}},
	})
	return d.Question
}

func sortStrings(a []string) {
	for i := 1; i < len(a); i++ {
		for j := i; j > 0 && strings.Compare(a[j-1], a[j]) > 0; j-- {
			a[j-1], a[j] = a[j], a[j-1]
		}
	}
}
