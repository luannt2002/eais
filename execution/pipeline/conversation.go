package pipeline

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/entityresolution"
	"github.com/luannt2002/eais/data/normalization"
	"github.com/luannt2002/eais/execution/pipeline/evidence"
	"github.com/luannt2002/eais/execution/pipeline/rewrite"
	"github.com/luannt2002/eais/intelligence/intent"
	"github.com/luannt2002/eais/observability/traces"
)

type (
	Turn                = rewrite.Turn
	RewriteRequest      = rewrite.RewriteRequest
	RewriteResult       = rewrite.RewriteResult
	QueryRewriter       = rewrite.QueryRewriter
	ConversationHistory = rewrite.ConversationHistory
	MemoryHistory       = rewrite.MemoryHistory
)

func NewMemoryHistory(maxTurns int) *MemoryHistory {
	return rewrite.NewMemoryHistory(maxTurns)
}

const (
	rewriteHistoryTurns = 3
	maxRewrites         = 3
	maxRewriteRunes     = 300
)

type rewritten struct {
	in      contracts.NormalizedInput
	res     contracts.Resolution
	cls     intent.Result
	parts   []string
	dropped []string
	used    bool
}

func (a *Ask) rewrite(ctx context.Context, now time.Time, pr contracts.Principal, conv string, in contracts.NormalizedInput, res contracts.Resolution, cls intent.Result, hist []Turn, histLoaded bool) (rewritten, error) {
	out := rewritten{in: in, res: res, cls: cls}
	if a.Deps.Rewriter == nil {
		return out, nil
	}
	unknown := cls.Intent.Name == "" && len(cls.NeedMeaning) == 0 && len(cls.Ambiguous) == 0 && !a.asksQuantity(in, now) && a.quantityMarker(in.Text) == "" && !a.RT.Intents.UnsupportedCue(in.Text)
	if !unknown && !a.knowledgeIntent(pr, cls.Intent.Name) {
		return out, nil
	}
	if !histLoaded {
		var err error
		if hist, err = a.recentHistory(ctx, pr, conv); err != nil {
			return out, err
		}
	}
	if !unknown && len(hist) == 0 {
		return out, nil
	}
	line := fmt.Sprintf("viết lại câu hỏi bằng model (%d lượt trước): %s", len(hist), contracts.Quote(in.Raw))
	keep := func(why string) (rewritten, error) {
		out.cls.Why.Reasons = append(slices.Clone(cls.Why.Reasons), line+" → không dùng: "+why+" — giữ câu gốc")
		return out, nil
	}
	var vocab []string
	for _, n := range a.RT.Intents.Names() {
		if a.knowledgeIntent(pr, n) {
			d, _ := a.RT.Intents.Def(n)
			vocab = append(vocab, d.Keywords...)
		}
	}
	if len(vocab) == 0 && len(hist) == 0 {
		return out, nil
	}
	if asked := askedText(ctx); traces.Sanitize(in.Raw) != in.Raw || traces.Sanitize(asked) != asked || slices.ContainsFunc(hist, func(t Turn) bool { return traces.Sanitize(t.Question+"\n"+t.Answer) != t.Question+"\n"+t.Answer }) {
		return keep("câu hỏi / lịch sử mang chuỗi giống bí mật — không gửi ra dịch vụ ngoài")
	}
	r, err := a.Deps.Rewriter.Rewrite(ctx, RewriteRequest{Question: a.scrubText(in.Raw), History: hist, Brief: briefLinesFrom(ctx), Vocabulary: vocab})
	switch {
	case err != nil && !transientThirdParty(err):
		return out, err
	case err != nil:
		return keep("viết lại câu hỏi lỗi (" + contracts.FaultOf(err) + ")")
	}
	for _, q := range r.Questions {
		line += " → " + contracts.Quote(q)
	}
	qs, why := checkRewrite(in.Raw, hist, r.Questions)
	if why != "" {
		return keep(why)
	}

	var good, dropped []string
	for _, q := range qs {
		nin := a.RT.Normalizer.Normalize(q, normalization.Options{Now: now})
		nres, err := entityresolution.Resolve(ctx, a.Deps.Directory, nin)
		if err != nil {
			return out, err
		}
		ncls := a.RT.Intents.Classify(nin, nres, now)
		if !a.knowledgeIntent(pr, ncls.Intent.Name) {
			line += " → bỏ " + contracts.Quote(q) + ": luật S4 không nhận ra ý định tri thức người hỏi dùng được"
			dropped = append(dropped, q)
			continue
		}

		if kp, ok := a.Deps.IntentFallback.(KnowledgeProbe); ok {
			def, _ := a.RT.Intents.Def(ncls.Intent.Name)
			kctx := contracts.WithKnowledgeQuery(ctx, contracts.KnowledgeQuery{AsOf: now, InScope: a.RT.Policy.InScope, Topic: evidence.KnowledgeTopic(nin), EpochSignature: a.knowledgeEpoch()})
			ev, err := kp.Knowledge.Retrieve(kctx, a.RT.Policy.Holding(pr, def.Capability), q, knowledgeK)
			if n := (*contracts.KnowledgeNotice)(nil); err != nil && !errors.As(err, &n) {
				if transientThirdParty(err) {
					return keep("dò độ phủ của câu viết lại lỗi (" + contracts.FaultOf(err) + ")")
				}
				return out, err
			}
			if err == nil {
				if why := kp.uncoveredText(ev, rewrite.MinusWords(normalization.ContentWords(q), vocab)); len(ev) == 0 || why != "" {
					line += " → bỏ " + contracts.Quote(q) + ": " + cmp.Or(why, "không đoạn nào qua ngưỡng")
					dropped = append(dropped, q)
					continue
				}
			}
		}
		if len(good) == 0 {
			line += " → dùng: luật S4 nhận ra ý định tri thức " + ncls.Intent.Name + " trên " + contracts.Quote(q)
			ncls.Why.Reasons = slices.Concat(cls.Why.Reasons, []string{line}, ncls.Why.Reasons)
			ncls.Why.Rejected = slices.Concat(cls.Why.Rejected, ncls.Why.Rejected)
			out = rewritten{in: nin, res: nres, cls: ncls, used: true}
		}
		good = append(good, q)
	}
	if len(good) > 0 {
		if r := out.cls.Why.Reasons; len(r) > len(cls.Why.Reasons) {
			r[len(cls.Why.Reasons)] = line
		}
		if len(good) > 1 {
			out.parts = good
		}
		if len(qs) > 1 {
			out.dropped = dropped
		}
		return out, nil
	}
	return keep("luật S4 không nhận ra ý định tri thức nào người hỏi được dùng trên câu viết lại")
}

func (a *Ask) recentHistory(ctx context.Context, pr contracts.Principal, conv string) ([]Turn, error) {
	if a.Deps.History == nil {
		return nil, nil
	}
	n := rewriteHistoryTurns
	if a.BriefHistoryTurns > 0 && a.BriefHistoryTurns < n && len(briefLinesFrom(ctx)) > 0 {
		n = a.BriefHistoryTurns
	}
	return a.Deps.History.Recent(ctx, pr.TenantID, pr.ID, conv, n)
}

func (a *Ask) knowledgeIntent(pr contracts.Principal, name string) bool {
	def, ok := a.RT.Intents.Def(name)
	return ok && contracts.RouteKind(def.Route) == contracts.RouteRAG && (def.Capability == "" || a.RT.Policy.Allows(pr, def.Capability))
}

var digitRun = regexp.MustCompile(`[0-9]+`)

func checkRewrite(raw string, hist []Turn, qs []string) ([]string, string) {
	switch {
	case len(qs) == 0:
		return nil, "model không đề xuất câu nào"
	case len(qs) > maxRewrites:
		return nil, fmt.Sprintf("%d câu, quá trần %d", len(qs), maxRewrites)
	}
	known := map[string]bool{}
	texts := []string{raw}
	for _, t := range hist {
		texts = append(texts, t.Question, t.Answer)
	}
	for _, s := range texts {
		for _, d := range digitRun.FindAllString(s, -1) {
			known[d] = true
		}
	}
	out := make([]string, len(qs))
	for i, q := range qs {
		q = strings.TrimSpace(q)
		if q == "" {
			return nil, fmt.Sprintf("câu %d rỗng", i+1)
		}
		if n := utf8.RuneCountInString(q); n > maxRewriteRunes {
			return nil, fmt.Sprintf("câu %d dài %d ký tự, quá trần %d", i+1, n, maxRewriteRunes)
		}
		if strings.ContainsFunc(q, func(r rune) bool { return unicode.IsDigit(r) && (r < '0' || r > '9') }) {
			return nil, fmt.Sprintf("câu %d mang chữ số ngoài 0–9 (chữ số toàn chiều rộng… lách được rào chữ số)", i+1)
		}
		for _, d := range digitRun.FindAllString(q, -1) {
			if !known[d] {
				return nil, fmt.Sprintf("câu %d mang chữ số %s không có trong câu hỏi hay các lượt trước", i+1, d)
			}
		}
		out[i] = q
	}
	return out, ""
}
