package sqlguard

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type SQLTemplateParam struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Required    bool   `json:"required"`
	Description string `json:"description,omitempty"`
}

type SQLReportTemplate struct {
	ID                 string             `json:"id"`
	Name               string             `json:"name"`
	HumanLogicTemplate string             `json:"human_logic_template"`
	SQLTemplate        string             `json:"sql_template"`
	AllowedTables      []string           `json:"allowed_tables"`
	Parameters         []SQLTemplateParam `json:"parameters"`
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
				return "", "", fmt.Errorf("%w: %s", ErrMissingTemplateArg, p.Name)
			}
			continue
		}
		if err := validateParamValue(p.Type, val); err != nil {
			return "", "", fmt.Errorf("%w (%s): %v", ErrUnsafeTemplateValue, p.Name, err)
		}
		placeholder := "{{" + p.Name + "}}"
		sqlOut = strings.ReplaceAll(sqlOut, placeholder, val)
		logicOut = strings.ReplaceAll(logicOut, placeholder, val)
	}
	allowedSet := make(map[string]struct{}, len(tpl.AllowedTables))
	for _, t := range tpl.AllowedTables {
		allowedSet[strings.ToLower(strings.TrimSpace(t))] = struct{}{}
	}
	prep, err := validateCandidateSQL(sqlOut, allowedSet, DefaultLimit)
	if err != nil {
		return "", "", err
	}
	return WrapReadOnlyLimit(prep.SQL, DefaultLimit, MaxLimit), logicOut, nil
}

func validateParamValue(kind, val string) error {
	if strings.ContainsAny(val, "';\\()\n\r") || strings.Contains(val, "--") || strings.Contains(val, "/*") || strings.Contains(val, "*/") || strings.Contains(val, "$$") {
		return errors.New("forbidden SQL meta-characters")
	}
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "int", "integer":
		if _, err := strconv.ParseInt(val, 10, 64); err != nil {
			return errors.New("must be integer")
		}
	case "date", "timestamp":
		if !isValidDateOrTimestamp(val) {
			return errors.New("must be YYYY-MM-DD, YYYY-MM-DD HH:MM:SS[+ZZ:ZZ], or RFC3339")
		}
	}
	return nil
}

func isValidDateOrTimestamp(val string) bool {
	if len(val) == 10 && isoDateRE.MatchString(val) {
		return true
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02 15:04:05Z07:00", "2006-01-02 15:04:05"} {
		if _, err := time.Parse(layout, val); err == nil {
			return true
		}
	}
	return false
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

func MatchTemplateForQuestion(templates []SQLReportTemplate, question string) (SQLReportTemplate, bool) {
	qList := tokenizeQuestion(question)
	if len(qList) == 0 || len(templates) == 0 {
		return SQLReportTemplate{}, false
	}
	qTokens := make(map[string]struct{}, len(qList))
	for _, w := range qList {
		qTokens[w] = struct{}{}
	}
	var best SQLReportTemplate
	bestScore := 0
	for _, tpl := range templates {
		score := 0
		for _, tok := range tokenizeQuestion(tpl.Name + " " + tpl.ID) {
			if _, ok := qTokens[tok]; ok {
				score++
			}
		}
		if score > bestScore {
			bestScore = score
			best = tpl
		}
	}
	if bestScore >= 2 {
		return best, true
	}
	return SQLReportTemplate{}, false
}
