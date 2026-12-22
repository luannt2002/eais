package brief

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/normalization"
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
	Question    *Question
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
	return strings.Contains(text, "@") || rolemask.Mask(text, false) != text || hasVNCCCD(text)
}

func hasVNCCCD(text string) bool {
	n := len(text)
	for i := 0; i < n; i++ {
		if text[i] != '0' {
			continue
		}
		if i > 0 && text[i-1] >= '0' && text[i-1] <= '9' {
			continue
		}
		j := i + 1
		for j < n && text[j] >= '0' && text[j] <= '9' {
			j++
		}
		if j-i == 12 {
			return true
		}
		i = j - 1
	}
	return false
}

var keepOldMarkers = []string{
	"giữ mức cũ", "giu muc cu",
	"giữ cũ", "giu cu",
	"giữ nguyên", "giu nguyen",
	"thôi giữ", "thoi giu",
}

func isKeepOldDirective(text string) bool {
	lower := strings.ToLower(strings.TrimSpace(text))
	return containsAnyMarker(lower, keepOldMarkers)
}

func KeyOf(pr contracts.Principal) Key {
	return Key{Tenant: string(pr.TenantID), Workspace: string(pr.WorkspaceID), User: pr.ID}
}

type clockKey struct{}

func WithClock(ctx context.Context, c normalization.Clock) context.Context {
	return context.WithValue(ctx, clockKey{}, c)
}

func clockFrom(ctx context.Context, fallback time.Time) time.Time {
	if c, ok := ctx.Value(clockKey{}).(normalization.Clock); ok && c != nil {
		return c.Now()
	}
	return fallback
}

func extractSlots(text string, clk normalization.Clock) map[string]string {
	out := map[string]string{}
	if sp, err := normalization.ResolveRelative(text, clk); err == nil {
		v := sp.From.Format("2006-01-02")
		if sp.Kind != "day" {
			v += ".." + sp.To.AddDate(0, 0, -1).Format("2006-01-02")
		}
		out[SlotTimeRange] = v
	}
	if m, ok := normalization.FindMoney(text, minAmountVND); ok {
		out[SlotAmountVND] = strconv.FormatInt(m.VND, 10)
	}
	return out
}

func (s *Service) Observe(ctx context.Context, pr contracts.Principal, text string, now time.Time) (Observation, error) {
	if s == nil || s.Store == nil {
		return Observation{}, nil
	}
	now = clockFrom(ctx, now)
	slots := extractSlots(text, normalization.FixedClock{T: now})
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
		slices.Sort(keys)
		if len(slots) == 0 && len(b.Conflicts) > 0 && isKeepOldDirective(text) {
			ckeys := make([]string, 0, len(b.Conflicts))
			for k := range b.Conflicts {
				ckeys = append(ckeys, k)
			}
			for _, k := range ckeys {
				b.ResolveConflict(k, false, now)
			}
		}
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

func ConflictQuestion(c Conflict) *Question {
	label := slotLabels[c.Key]
	if label == "" {
		label = c.Key
	}
	d := Decide(Input{
		Tier:      TierRead,
		Certainty: CertHigh,
		Ambiguities: []Ambiguity{{
			Type: AmbConflict, Key: c.Key,
			Detail:  "Trước đó bạn chốt " + label + " là " + c.OldValue + ", bây giờ là " + c.NewValue + ". Dùng giá trị nào?",
			Options: []string{c.OldValue, c.NewValue},
		}},
	})
	return d.Question
}
