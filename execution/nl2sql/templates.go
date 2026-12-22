package nl2sql

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/luannt2002/eais/pkg/sqlguard"
)

type SQLReportTemplate struct {
	ID                 string                      `json:"id"`
	Name               string                      `json:"name"`
	Aliases            []string                    `json:"aliases,omitempty"`
	Keywords           []string                    `json:"keywords,omitempty"`
	HumanLogicTemplate string                      `json:"human_logic_template"`
	SQLTemplate        string                      `json:"sql_template"`
	AllowedTables      []string                    `json:"allowed_tables"`
	Parameters         []sqlguard.SQLTemplateParam `json:"parameters"`
}

func RenderTemplateSQL(tpl SQLReportTemplate, values map[string]string, now time.Time) (string, string, error) {
	resolved := make(map[string]string, len(values)+2)
	for k, v := range values {
		resolved[k] = v
	}
	if timeText := strings.TrimSpace(values["time_text"]); timeText != "" {
		if dr, ok := ResolveDateRange(timeText, now); ok {
			if resolved["from_date"] == "" {
				resolved["from_date"] = dr.From
			}
			if resolved["to_date"] == "" {
				resolved["to_date"] = dr.To
			}
		}
	}

	sqlOut := tpl.SQLTemplate
	logicOut := tpl.HumanLogicTemplate
	for _, p := range tpl.Parameters {
		val := strings.TrimSpace(resolved[p.Name])
		if val == "" {
			if p.Required {
				return "", "", fmt.Errorf("%w: %s", sqlguard.ErrMissingTemplateArg, p.Name)
			}
			continue
		}
		if err := sqlguard.ValidateParamValue(p.Type, val); err != nil {
			return "", "", fmt.Errorf("%w (%s): %v", sqlguard.ErrUnsafeTemplateValue, p.Name, err)
		}
		placeholder := "{{" + p.Name + "}}"
		sqlOut = strings.ReplaceAll(sqlOut, placeholder, val)
		logicOut = strings.ReplaceAll(logicOut, placeholder, val)
	}
	allowedSet := make(map[string]struct{}, len(tpl.AllowedTables))
	for _, t := range tpl.AllowedTables {
		allowedSet[strings.ToLower(strings.TrimSpace(t))] = struct{}{}
	}
	prep, err := sqlguard.ValidateCandidateSQL(sqlOut, allowedSet, sqlguard.DefaultLimit)
	if err != nil {
		return "", "", err
	}
	return sqlguard.WrapReadOnlyLimit(prep.SQL, sqlguard.DefaultLimit, sqlguard.MaxLimit), logicOut, nil
}

type SQLTemplateRegistry struct {
	mu    sync.RWMutex
	items map[string]map[string]SQLReportTemplate
}

func NewSQLTemplateRegistry() *SQLTemplateRegistry {
	return &SQLTemplateRegistry{items: make(map[string]map[string]SQLReportTemplate)}
}

func (r *SQLTemplateRegistry) Save(tenant string, tpl SQLReportTemplate) error {
	if strings.TrimSpace(tpl.ID) == "" || strings.TrimSpace(tpl.SQLTemplate) == "" {
		return errors.New("sqlguard: template id and sql_template are required")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.items[tenant] == nil {
		r.items[tenant] = make(map[string]SQLReportTemplate)
	}
	r.items[tenant][tpl.ID] = tpl
	return nil
}

func (r *SQLTemplateRegistry) List(tenant string) []SQLReportTemplate {
	r.mu.RLock()
	defer r.mu.RUnlock()
	m := r.items[tenant]
	out := make([]SQLReportTemplate, 0, len(m))
	for _, v := range m {
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (r *SQLTemplateRegistry) Get(tenant, id string) (SQLReportTemplate, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	m := r.items[tenant]
	if m == nil {
		return SQLReportTemplate{}, false
	}
	v, ok := m[id]
	return v, ok
}

var templateStopwords = map[string]struct{}{
	"cua": {}, "cho": {}, "toi": {}, "xem": {}, "voi": {}, "cac": {},
	"nhung": {}, "trong": {}, "duoc": {}, "la": {}, "co": {}, "bao": {},
	"nhieu": {}, "va": {}, "hay": {}, "hoac": {}, "tu": {}, "den": {},
	"the": {}, "of": {}, "for": {}, "and": {}, "in": {}, "to": {},
}

func MatchTemplateForQuestion(templates []SQLReportTemplate, question string) (SQLReportTemplate, bool) {
	qList := orderedTokens(question)
	if len(qList) == 0 || len(templates) == 0 {
		return SQLReportTemplate{}, false
	}
	qTokens := make(map[string]struct{}, len(qList))
	for _, w := range qList {
		if _, stop := templateStopwords[w]; !stop {
			qTokens[w] = struct{}{}
		}
	}
	if len(qTokens) == 0 {
		return SQLReportTemplate{}, false
	}
	qJoined := strings.Join(qList, " ")
	qBigrams := tokenBigrams(qList)

	var best SQLReportTemplate
	bestScore, secondScore := 0, 0
	var bestSeen, secondSeen map[string]struct{}
	bestExact := false
	for _, tpl := range templates {
		score, seen, exact := scoreTemplateMatch(tpl, qJoined, qTokens, qBigrams)
		if score > bestScore {
			secondScore = bestScore
			secondSeen = bestSeen
			bestScore = score
			bestSeen = seen
			bestExact = exact
			best = tpl
		} else if score > secondScore {
			secondScore = score
			secondSeen = seen
		}
	}
	if bestScore < 2 {
		return SQLReportTemplate{}, false
	}
	if secondScore > 0 && bestScore-secondScore < 2 {
		return SQLReportTemplate{}, false
	}
	if secondScore > 0 && !bestExact && sameStringSet(bestSeen, secondSeen) {
		return SQLReportTemplate{}, false
	}
	return best, true
}

func sameStringSet(a, b map[string]struct{}) bool {
	if len(a) != len(b) {
		return false
	}
	for k := range a {
		if _, ok := b[k]; !ok {
			return false
		}
	}
	return true
}

func scoreTemplateMatch(tpl SQLReportTemplate, qJoined string, qTokens, qBigrams map[string]struct{}) (int, map[string]struct{}, bool) {
	score := 0
	exactPhrase := false
	seen := make(map[string]struct{}, 16)
	seenBigrams := make(map[string]struct{}, 16)
	phrases := make([]string, 0, 1+len(tpl.Aliases))
	if strings.TrimSpace(tpl.Name) != "" {
		phrases = append(phrases, tpl.Name)
	}
	phrases = append(phrases, tpl.Aliases...)
	for _, ph := range phrases {
		toks := orderedTokens(ph)
		if len(toks) >= 2 && strings.Contains(qJoined, strings.Join(toks, " ")) {
			score += 4
			exactPhrase = true
		}
		for bg := range tokenBigrams(toks) {
			if _, ok := qBigrams[bg]; ok {
				if _, dup := seenBigrams[bg]; !dup {
					seenBigrams[bg] = struct{}{}
					score += 2
				}
			}
		}
		for _, tok := range toks {
			if _, stop := templateStopwords[tok]; stop {
				continue
			}
			if _, ok := qTokens[tok]; ok {
				if _, dup := seen[tok]; !dup {
					seen[tok] = struct{}{}
					score++
				}
			}
		}
	}
	for _, kw := range tpl.Keywords {
		for _, tok := range orderedTokens(kw) {
			if _, stop := templateStopwords[tok]; stop {
				continue
			}
			if _, ok := qTokens[tok]; ok {
				if _, dup := seen[tok]; !dup {
					seen[tok] = struct{}{}
					score += 2
				}
			}
		}
	}
	for _, tok := range orderedTokens(tpl.ID) {
		if _, stop := templateStopwords[tok]; stop {
			continue
		}
		if _, ok := qTokens[tok]; ok {
			if _, dup := seen[tok]; !dup {
				seen[tok] = struct{}{}
				score++
			}
		}
	}
	return score, seen, exactPhrase
}

func orderedTokens(q string) []string {
	parts := strings.Fields(foldVietnameseASCII(q))
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		clean := strings.Trim(p, `.,?!:;()"'`)
		if len(clean) >= 2 {
			out = append(out, clean)
		}
	}
	return out
}

func tokenBigrams(toks []string) map[string]struct{} {
	if len(toks) < 2 {
		return nil
	}
	out := make(map[string]struct{}, len(toks)-1)
	for i := 0; i+1 < len(toks); i++ {
		out[toks[i]+" "+toks[i+1]] = struct{}{}
	}
	return out
}
