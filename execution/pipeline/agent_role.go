package pipeline

import (
	"context"
	"strings"

	"github.com/luannt2002/eais/core/contracts"
)

type agentRoleKey struct{}
type workspaceCatalogKey struct{}
type roomHistoryKey struct{}
type roomSummaryKey struct{}
type verificationModeKey struct{}
type noCJKLeakKey struct{}
type directCorpusKey struct{}
type fullTextOnlyKey struct{}

const (
	VerificationModeStrictAudit        = "strict_audit"
	VerificationModeCommercialGrounded = "commercial_grounded"
	DirectCorpusBytesPerToken          = 4
	DirectCorpusWarnBytes              = 600 * 1024
	DirectCorpusMaxBytes               = 800 * 1024
	LeanEvidenceMaxChars               = 3200
)

func EstimatePlainTextTokens(plainUTF8Bytes int) int {
	if plainUTF8Bytes <= 0 {
		return 0
	}
	return (plainUTF8Bytes + DirectCorpusBytesPerToken - 1) / DirectCorpusBytesPerToken
}

func WithDirectCorpus(ctx context.Context, ev []contracts.Evidence) context.Context {
	if len(ev) == 0 {
		return ctx
	}
	return context.WithValue(ctx, directCorpusKey{}, ev)
}

func WithFullTextOnly(ctx context.Context, enabled bool) context.Context {
	if !enabled {
		return ctx
	}
	return context.WithValue(ctx, fullTextOnlyKey{}, true)
}

func fullTextOnlyFrom(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	v, _ := ctx.Value(fullTextOnlyKey{}).(bool)
	return v
}

func directCorpusFrom(ctx context.Context) []contracts.Evidence {
	if ctx == nil {
		return nil
	}
	v, _ := ctx.Value(directCorpusKey{}).([]contracts.Evidence)
	return v
}

func capLeanEvidenceChars(ev []contracts.Evidence, maxChars int) []contracts.Evidence {
	if maxChars <= 0 || len(ev) <= 1 {
		return ev
	}
	out := make([]contracts.Evidence, 0, len(ev))
	total := 0
	for i, e := range ev {
		n := len(e.Text)
		if i > 0 && total+n > maxChars {
			continue
		}
		out = append(out, e)
		total += n
	}
	return out
}

func WithVerificationMode(ctx context.Context, mode string) context.Context {
	m := strings.ToLower(strings.TrimSpace(mode))
	if m == "" {
		return ctx
	}
	return context.WithValue(ctx, verificationModeKey{}, m)
}

func verificationModeFrom(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	v, _ := ctx.Value(verificationModeKey{}).(string)
	return v
}

func WithNoCJKLeak(ctx context.Context, enabled bool) context.Context {
	if !enabled {
		return ctx
	}
	return context.WithValue(ctx, noCJKLeakKey{}, true)
}

func noCJKLeakFrom(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	v, _ := ctx.Value(noCJKLeakKey{}).(bool)
	return v
}

func StripCJKRunes(s string) string {
	if s == "" {
		return s
	}
	hasCJK := false
	for _, r := range s {
		if r >= 0x4E00 && r <= 0x9FFF {
			hasCJK = true
			break
		}
	}
	if !hasCJK {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	prevSpace := false
	for _, r := range s {
		if r >= 0x4E00 && r <= 0x9FFF {
			if !prevSpace {
				b.WriteByte(' ')
				prevSpace = true
			}
			continue
		}
		prevSpace = r == ' '
		b.WriteRune(r)
	}
	return strings.TrimSpace(b.String())
}

func WithRoomSummary(ctx context.Context, summary string) context.Context {
	trimmed := strings.TrimSpace(summary)
	if trimmed == "" {
		return ctx
	}
	return context.WithValue(ctx, roomSummaryKey{}, trimmed)
}

func roomSummaryFrom(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	v, _ := ctx.Value(roomSummaryKey{}).(string)
	return v
}

func WithRoomHistory(ctx context.Context, turns []Turn) context.Context {
	if len(turns) == 0 {
		return ctx
	}
	return context.WithValue(ctx, roomHistoryKey{}, turns)
}

func roomHistoryFrom(ctx context.Context) []Turn {
	if ctx == nil {
		return nil
	}
	v, _ := ctx.Value(roomHistoryKey{}).([]Turn)
	return v
}

func WithAgentRole(ctx context.Context, role string) context.Context {
	trimmed := strings.TrimSpace(role)
	if trimmed == "" {
		return ctx
	}
	return context.WithValue(ctx, agentRoleKey{}, trimmed)
}

func agentRoleFrom(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	v, _ := ctx.Value(agentRoleKey{}).(string)
	return strings.TrimSpace(v)
}

func WithWorkspaceCatalog(ctx context.Context, catalog string) context.Context {
	trimmed := strings.TrimSpace(catalog)
	if trimmed == "" {
		return ctx
	}
	return context.WithValue(ctx, workspaceCatalogKey{}, trimmed)
}

func workspaceCatalogFrom(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	v, _ := ctx.Value(workspaceCatalogKey{}).(string)
	return strings.TrimSpace(v)
}

const shortFollowUpMaxWords = 8

func enrichRetrievalQueryWithHistory(raw string, turns []Turn, scrub func(string) string) string {
	return enrichRetrievalQueryWithContext(raw, turns, "", scrub)
}

func enrichRetrievalQueryWithContext(raw string, turns []Turn, summary string, scrub func(string) string) string {
	sum := strings.TrimSpace(summary)
	if len(turns) == 0 && sum == "" {
		return raw
	}
	if len(strings.Fields(strings.TrimSpace(raw))) > shortFollowUpMaxWords {
		return raw
	}
	var anchor string
	if len(turns) > 0 {
		last := turns[len(turns)-1]
		pq := strings.TrimSpace(scrub(last.Question))
		pa := strings.TrimSpace(scrub(last.Answer))
		if r := []rune(pa); len(r) > 160 {
			pa = string(r[:160])
		}
		anchor = strings.TrimSpace(pq + " " + pa)
	}
	if anchor == "" && sum != "" {
		anchor = strings.TrimSpace(scrub(sum))
		if r := []rune(anchor); len(r) > 220 {
			anchor = string(r[len(r)-220:])
		}
	}
	if anchor == "" {
		return raw
	}
	return raw + " | ngữ cảnh lượt trước: " + anchor
}
