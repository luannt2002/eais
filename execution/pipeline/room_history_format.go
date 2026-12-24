package pipeline

import (
	"strings"

	"github.com/luannt2002/eais/pkg/roomsummary"
)

const (
	verbatimHistoryTurns = 6
	botAnswerTurns       = 2
	botAnswerMaxRunes    = 220
	userQuestionMaxRunes = 1200
	historyTotalMaxRunes = 8000
	summaryHeader        = "Khách đã nói trước đó (chỉ là lời khách, không phải dữ kiện tài liệu):"
)

func foldOlderTurns(summary string, older []Turn, scrub func(string) string) string {
	msgs := make([]roomsummary.Message, 0, len(older)*2)
	for _, t := range older {
		msgs = append(msgs, roomsummary.Message{Role: "user", Text: scrub(t.Question)})
		if a := strings.TrimSpace(scrub(t.Answer)); a != "" {
			msgs = append(msgs, roomsummary.Message{Role: "assistant", Text: a})
		}
	}
	return roomsummary.Fold(summary, msgs, 0)
}

func formatRecentHistory(turns []Turn, summary string, scrub func(string) string) string {
	recent := turns
	var older []Turn
	if len(turns) > verbatimHistoryTurns {
		older = turns[:len(turns)-verbatimHistoryTurns]
		recent = turns[len(turns)-verbatimHistoryTurns:]
	}
	merged := foldOlderTurns(strings.TrimSpace(summary), older, scrub)
	if merged == "" && len(recent) == 0 {
		return ""
	}
	var b strings.Builder
	if merged != "" {
		b.WriteString(summaryHeader)
		b.WriteByte('\n')
		b.WriteString(merged)
		b.WriteByte('\n')
	}
	for i, t := range recent {
		q := strings.TrimSpace(scrub(t.Question))
		if q == "" {
			continue
		}
		if r := []rune(q); len(r) > userQuestionMaxRunes {
			q = string(r[:userQuestionMaxRunes]) + "…"
		}
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString("Khách: ")
		b.WriteString(q)
		if len(recent)-i > botAnswerTurns {
			continue
		}
		a := strings.TrimSpace(scrub(t.Answer))
		if r := []rune(a); len(r) > botAnswerMaxRunes {
			a = string(r[:botAnswerMaxRunes]) + "…"
		}
		if a != "" {
			b.WriteString("\nBot: ")
			b.WriteString(a)
		}
	}
	res := strings.TrimSpace(b.String())
	if r := []rune(res); len(r) > historyTotalMaxRunes {
		res = "…" + string(r[len(r)-historyTotalMaxRunes:])
	}
	return res
}
