package roomsummary

import (
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	DefaultMaxRunes    = 1000
	statementRunes     = 160
	topicMaxRunes      = 60
	shortReplyMaxWords = 6
	minRunes           = 3
	roleUser           = "user"
	roleAssistant      = "assistant"
	linePrefix         = "- "
	epochPrefix        = "[Chặng "
)

type Message struct {
	Role      string
	Text      string
	Timestamp string
}

var (
	numericPriceRe = regexp.MustCompile(`(?i)\b\d[\d.,/\s]*(?:đ|đồng|vnd|vnđ|k|tr|triệu|nghìn|ngàn|%|buổi|lần|tháng|ngày|năm|giờ|phút)?\b`)
	multiSpaceRe   = regexp.MustCompile(`\s+`)
)

func isShortFollowUp(text string) bool {
	n := len(strings.Fields(strings.TrimSpace(text)))
	return n > 0 && n <= shortReplyMaxWords
}

func extractSafeAssistantTopic(assistantText string) string {
	s := strings.TrimSpace(assistantText)
	if s == "" {
		return ""
	}
	if idx := strings.IndexAny(s, "\n.!?;"); idx > 0 {
		s = s[:idx]
	}
	s = numericPriceRe.ReplaceAllString(s, " ")
	s = strings.NewReplacer("*", "", "_", "", "`", "", ":", " ").Replace(s)
	s = strings.TrimSpace(multiSpaceRe.ReplaceAllString(s, " "))
	s = strings.Trim(s, " ,-:;()[]")
	if utf8.RuneCountInString(s) < 4 {
		return ""
	}
	if r := []rune(s); len(r) > topicMaxRunes {
		s = strings.TrimSpace(string(r[:topicMaxRunes])) + "…"
	}
	return s
}

func formatEpochHeader(evicted []Message) string {
	var first, last time.Time
	for _, m := range evicted {
		t, err := time.Parse(time.RFC3339, strings.TrimSpace(m.Timestamp))
		if err != nil {
			continue
		}
		if first.IsZero() || t.Before(first) {
			first = t
		}
		if last.IsZero() || t.After(last) {
			last = t
		}
	}
	if first.IsZero() {
		return ""
	}
	f := first.Format("02/01 15:04")
	l := last.Format("15:04")
	if first.Format("02/01") != last.Format("02/01") {
		l = last.Format("02/01 15:04")
	}
	if f == last.Format("02/01 15:04") {
		return epochPrefix + f + "]"
	}
	return epochPrefix + f + "–" + l + "]"
}

func normalize(s string) string {
	trimmed := strings.TrimSpace(s)
	if strings.HasPrefix(trimmed, epochPrefix) {
		return trimmed
	}
	v := strings.Join(strings.Fields(strings.TrimPrefix(trimmed, linePrefix)), " ")
	if utf8.RuneCountInString(v) < minRunes {
		return ""
	}
	if r := []rune(v); len(r) > statementRunes {
		v = string(r[:statementRunes]) + "…"
	}
	return v
}

func lineCost(l string) int {
	if strings.HasPrefix(l, epochPrefix) {
		return utf8.RuneCountInString(l) + 1
	}
	return utf8.RuneCountInString(l) + len(linePrefix) + 1
}

func Fold(prev string, evicted []Message, maxRunes int) string {
	if maxRunes <= 0 {
		maxRunes = DefaultMaxRunes
	}
	seen := map[string]struct{}{}
	var lines []string
	addLine := func(raw string) bool {
		v := normalize(raw)
		if v == "" {
			return false
		}
		if strings.HasPrefix(v, epochPrefix) {
			if len(lines) > 0 && lines[len(lines)-1] == v {
				return false
			}
			lines = append(lines, v)
			return true
		}
		key := strings.ToLower(v)
		if _, dup := seen[key]; dup {
			return false
		}
		seen[key] = struct{}{}
		lines = append(lines, v)
		return true
	}

	for _, l := range strings.Split(prev, "\n") {
		addLine(l)
	}

	var batch []string
	for i, m := range evicted {
		if m.Role != roleUser {
			continue
		}
		text := strings.TrimSpace(m.Text)
		if text == "" {
			continue
		}
		if isShortFollowUp(text) && i > 0 && evicted[i-1].Role == roleAssistant {
			if topic := extractSafeAssistantTopic(evicted[i-1].Text); topic != "" {
				text = text + " (chủ đề: " + topic + ")"
			}
		}
		v := normalize(text)
		if v == "" {
			continue
		}
		if _, dup := seen[strings.ToLower(v)]; dup {
			continue
		}
		batch = append(batch, v)
	}
	if len(batch) > 0 {
		if hdr := formatEpochHeader(evicted); hdr != "" {
			addLine(hdr)
		}
		for _, item := range batch {
			addLine(item)
		}
	}

	lines = evictOldest(lines, maxRunes)
	cleaned := dropOrphanEpochHeaders(lines)
	if len(cleaned) == 0 {
		return ""
	}
	var b strings.Builder
	for i, l := range cleaned {
		if i > 0 {
			b.WriteByte('\n')
		}
		if !strings.HasPrefix(l, epochPrefix) {
			b.WriteString(linePrefix)
		}
		b.WriteString(l)
	}
	return b.String()
}

func evictOldest(lines []string, maxRunes int) []string {
	total := 0
	for _, l := range lines {
		total += lineCost(l)
	}
	for len(lines) > 1 && total > maxRunes {
		total -= lineCost(lines[0])
		lines = lines[1:]
	}
	return lines
}

func dropOrphanEpochHeaders(lines []string) []string {
	cleaned := make([]string, 0, len(lines))
	for i, l := range lines {
		if strings.HasPrefix(l, epochPrefix) {
			if i+1 >= len(lines) || strings.HasPrefix(lines[i+1], epochPrefix) {
				continue
			}
		}
		cleaned = append(cleaned, l)
	}
	return cleaned
}

func Cut(msgs []Message, keep int) int {
	cut := len(msgs) - keep
	if cut <= 0 {
		return 0
	}
	for cut < len(msgs) && msgs[cut].Role != roleUser {
		cut++
	}
	return cut
}
