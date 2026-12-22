package rag

import (
	"fmt"
	"strings"
	"unicode/utf8"

	ragchunk "github.com/luannt2002/eais/intelligence/rag/chunk"
)

const (
	BriefDocMaxWords     = 500
	MaxDocOutlineEntries = 40
)

type OutlineEntry struct {
	Level int    `json:"level"`
	Title string `json:"title"`
	Line  int    `json:"line"`
}

type DocCard struct {
	DocumentID string         `json:"document_id"`
	Title      string         `json:"title"`
	Summary    string         `json:"summary,omitempty"`
	WordCount  int            `json:"word_count"`
	Brief      bool           `json:"brief"`
	Outline    []OutlineEntry `json:"outline,omitempty"`
}

func BreadcrumbTitle(docTitle, sectionPath string) string {
	title := strings.TrimSpace(docTitle)
	path := strings.TrimSpace(sectionPath)
	if title == "" {
		return path
	}
	if path == "" || strings.EqualFold(title, path) {
		return title
	}
	lowTitle := strings.ToLower(title)
	lowPath := strings.ToLower(path)
	if strings.HasPrefix(lowPath, lowTitle+" ›") || strings.HasPrefix(lowPath, lowTitle+" >") {
		return path
	}
	return title + " › " + path
}

func BuildDocCard(doc Document) DocCard {
	title := strings.TrimSpace(doc.Title)
	summary := strings.TrimSpace(doc.Summary)
	if summary == "" && strings.TrimSpace(doc.Body) != "" {
		summary = structuralFallbackSummary(doc)
	}
	words := len(strings.Fields(doc.Body))
	lines := strings.Split(doc.Body, "\n")
	var outline []OutlineEntry
	for i, raw := range lines {
		if len(outline) >= MaxDocOutlineEntries {
			break
		}
		l := strings.TrimSpace(raw)
		m := ragchunk.HeadingRe.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		heading := strings.TrimSpace(m[2])
		if heading == "" || ragchunk.SyntheticPartitionHeadingRe.MatchString(heading) {
			continue
		}
		outline = append(outline, OutlineEntry{
			Level: len(m[1]),
			Title: truncateRunes(heading, 120),
			Line:  i + 1,
		})
	}
	return DocCard{
		DocumentID: doc.ID,
		Title:      title,
		Summary:    summary,
		WordCount:  words,
		Brief:      words > 0 && words < BriefDocMaxWords,
		Outline:    outline,
	}
}

func FormatDocCardPrompt(card DocCard) string {
	var b strings.Builder
	fmt.Fprintf(&b, "[%s] %s (%d words", card.DocumentID, card.Title, card.WordCount)
	if card.Brief {
		b.WriteString(", brief")
	}
	b.WriteByte(')')
	if card.Summary != "" {
		b.WriteString(" — ")
		b.WriteString(truncateRunes(card.Summary, maxSummaryRunes))
	}
	if len(card.Outline) > 0 {
		b.WriteString("\nOutline:")
		limit := min(len(card.Outline), 12)
		for _, e := range card.Outline[:limit] {
			indent := strings.Repeat("  ", max(0, e.Level-1))
			fmt.Fprintf(&b, "\n%s- L%d: %s", indent, e.Line, e.Title)
		}
		if len(card.Outline) > limit {
			fmt.Fprintf(&b, "\n  ... (+%d headings)", len(card.Outline)-limit)
		}
	}
	return strings.TrimSpace(b.String())
}

func FormatBreadcrumbEmbed(title, summary, sectionPath, body string) string {
	crumb := BreadcrumbTitle(title, sectionPath)
	if crumb == "" {
		crumb = strings.TrimSpace(title)
	}
	if s := strings.TrimSpace(summary); s != "" {
		if utf8.RuneCountInString(s) > maxSummaryRunes {
			s = truncateRunes(s, maxSummaryRunes)
		}
		return crumb + " (" + s + "): " + body
	}
	return crumb + ": " + body
}
