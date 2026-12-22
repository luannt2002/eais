package catalog

import (
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"
)

const (
	DefaultMaxToolSearchResults = 3
	MaxToolSummaryDescRunes     = 120
)

type ToolSummary struct {
	Name        string   `json:"name"`
	Kind        ToolKind `json:"kind"`
	Description string   `json:"description"`
}

func BuildToolIndex(templates []Template) []ToolSummary {
	out := make([]ToolSummary, 0, len(templates))
	for _, t := range templates {
		desc := strings.Join(strings.Fields(t.Description), " ")
		if utf8.RuneCountInString(desc) > MaxToolSummaryDescRunes {
			r := []rune(desc)
			desc = strings.TrimSpace(string(r[:MaxToolSummaryDescRunes])) + "..."
		}
		out = append(out, ToolSummary{
			Name:        t.Name,
			Kind:        t.Kind,
			Description: desc,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func FormatToolIndexPrompt(index []ToolSummary) string {
	if len(index) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "AVAILABLE_TOOLS (%d; call search_tools/get_tool for full schema):\n", len(index))
	for _, item := range index {
		fmt.Fprintf(&b, "- %s [%s]: %s\n", item.Name, item.Kind, item.Description)
	}
	return strings.TrimSpace(b.String())
}

func SearchTools(templates []Template, query string, maxResults int) []Template {
	if maxResults <= 0 {
		maxResults = DefaultMaxToolSearchResults
	}
	tokens := tokenizeToolQuery(query)
	if len(tokens) == 0 || len(templates) == 0 {
		return nil
	}
	lowQ := strings.ToLower(strings.TrimSpace(query))
	type scored struct {
		tpl   Template
		score int
	}
	var hits []scored
	for _, tpl := range templates {
		name := strings.ToLower(tpl.Name)
		desc := strings.ToLower(tpl.Description)
		kind := strings.ToLower(string(tpl.Kind))
		s := 0
		if name == lowQ {
			s += 20
		}
		for _, tok := range tokens {
			if strings.Contains(name, tok) {
				s += 6
			}
			if strings.Contains(desc, tok) {
				s += 3
			}
			if strings.Contains(kind, tok) {
				s += 2
			}
		}
		if s > 0 {
			hits = append(hits, scored{tpl: tpl, score: s})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score > hits[j].score
		}
		return hits[i].tpl.Name < hits[j].tpl.Name
	})
	limit := min(len(hits), maxResults)
	out := make([]Template, 0, limit)
	for i := 0; i < limit; i++ {
		out = append(out, hits[i].tpl)
	}
	return out
}

func tokenizeToolQuery(q string) []string {
	repl := strings.NewReplacer("_", " ", "-", " ", "/", " ", ".", " ", ",", " ", ":", " ")
	fields := strings.Fields(strings.ToLower(repl.Replace(q)))
	seen := make(map[string]struct{}, len(fields))
	var out []string
	for _, f := range fields {
		if len(f) < 2 {
			continue
		}
		if _, ok := seen[f]; !ok {
			seen[f] = struct{}{}
			out = append(out, f)
		}
	}
	return out
}
