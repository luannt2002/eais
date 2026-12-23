package pipeline

import (
	"context"
	"strings"
)

type agentRoleKey struct{}
type workspaceCatalogKey struct{}
type roomHistoryKey struct{}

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

func formatRecentHistory(turns []Turn, scrub func(string) string) string {
	if len(turns) == 0 {
		return ""
	}
	var b strings.Builder
	for i, t := range turns {
		q := strings.TrimSpace(scrub(t.Question))
		a := strings.TrimSpace(scrub(t.Answer))
		if len(a) > 220 {
			a = a[:220] + "…"
		}
		if q == "" && a == "" {
			continue
		}
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString("Khách: ")
		b.WriteString(q)
		if a != "" {
			b.WriteString("\nBot: ")
			b.WriteString(a)
		}
	}
	return b.String()
}

var referentialFollowUpCues = []string{
	"đó", "này", "kia", "thế còn", "vậy còn", "còn lại", "so với", "liệu trình",
	"cái đó", "gói đó", "mẫu đó", "loại đó", "điều đó", "khoản đó",
}

func enrichRetrievalQueryWithHistory(raw string, turns []Turn, scrub func(string) string) string {
	if len(turns) == 0 {
		return raw
	}
	lower := strings.ToLower(strings.TrimSpace(raw))
	matched := false
	for _, cue := range referentialFollowUpCues {
		if strings.Contains(lower, cue) {
			matched = true
			break
		}
	}
	if !matched {
		return raw
	}
	last := turns[len(turns)-1]
	pq := strings.TrimSpace(scrub(last.Question))
	pa := strings.TrimSpace(scrub(last.Answer))
	if r := []rune(pa); len(r) > 160 {
		pa = string(r[:160])
	}
	anchor := strings.TrimSpace(pq + " " + pa)
	if anchor == "" {
		return raw
	}
	return raw + " | ngữ cảnh lượt trước: " + anchor
}
