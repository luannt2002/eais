package sheetops

import (
	"strings"
)

type HarnessRole struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Goal     string   `json:"goal,omitempty"`
	Triggers []string `json:"triggers,omitempty"`
	SkillIDs []string `json:"skill_ids,omitempty"`
	TopRisk  string   `json:"top_risk,omitempty"`
}

type HarnessSkill struct {
	ID           string   `json:"id"`
	Slug         string   `json:"slug"`
	Name         string   `json:"name"`
	RoleID       string   `json:"role_id"`
	Triggers     []string `json:"triggers,omitempty"`
	RuleProfile  string   `json:"rule_profile,omitempty"`
	FlowTarget   string   `json:"flow_target,omitempty"`
	HardRules    []string `json:"hard_rules,omitempty"`
	Gates        []string `json:"gates,omitempty"`
	OutputFormat string   `json:"output_format,omitempty"`
}

type HarnessIntentRoute struct {
	Phrase         string         `json:"phrase"`
	RoleID         string         `json:"role_id"`
	SkillID        string         `json:"skill_id"`
	FlowTarget     string         `json:"flow_target,omitempty"`
	RuleProfile    string         `json:"rule_profile,omitempty"`
	ActionSummary  string         `json:"action_summary,omitempty"`
	ExpectedOutput string         `json:"expected_output,omitempty"`
	Params         map[string]any `json:"params,omitempty"`
}

type HarnessDeadline struct {
	Schedule  string `json:"schedule"`
	DueDate   string `json:"due_date,omitempty"`
	Title     string `json:"title"`
	Ref       string `json:"ref,omitempty"`
	HandlerID string `json:"handler_id,omitempty"`
}

type WorkflowHandler struct {
	ID               string   `json:"id"`
	Title            string   `json:"title"`
	Subtitle         string   `json:"subtitle,omitempty"`
	Icon             string   `json:"icon,omitempty"`
	Mode             string   `json:"mode"`
	SolveMode        string   `json:"solve_mode,omitempty"`
	SourceMode       string   `json:"source_mode,omitempty"`
	SignatureSheets  []string `json:"signature_sheets,omitempty"`
	SignatureHeaders []string `json:"signature_headers,omitempty"`
	FileExts         []string `json:"file_exts,omitempty"`
	DefaultRuleID    string   `json:"default_rule_id,omitempty"`
	DefaultLocked    []string `json:"default_locked_rows,omitempty"`
	ExportTemplates  []string `json:"export_templates,omitempty"`
}

type HandlerDetection struct {
	Matched       bool             `json:"matched"`
	Confidence    int              `json:"confidence"`
	Handler       *WorkflowHandler `json:"handler,omitempty"`
	MatchedReason string           `json:"matched_reason,omitempty"`
}

type HarnessLegalRef struct {
	Category   string   `json:"category"`
	ActiveDocs []string `json:"active_docs"`
	Superseded []string `json:"superseded,omitempty"`
	AlertNote  string   `json:"alert_note,omitempty"`
}

type TenantHarness struct {
	Version      string               `json:"version,omitempty"`
	Roles        []HarnessRole        `json:"roles,omitempty"`
	Skills       []HarnessSkill       `json:"skills,omitempty"`
	Handlers     []WorkflowHandler    `json:"handlers,omitempty"`
	IntentRoutes []HarnessIntentRoute `json:"intent_routes,omitempty"`
	Deadlines    []HarnessDeadline    `json:"deadlines,omitempty"`
	LegalRefs    []HarnessLegalRef    `json:"legal_refs,omitempty"`
}

type LegalCurrencyWarning struct {
	Category   string `json:"category"`
	MatchedRef string `json:"matched_ref"`
	AlertNote  string `json:"alert_note"`
}

type RouteDecision struct {
	Matched          bool                   `json:"matched"`
	MatchSource      string                 `json:"match_source,omitempty"`
	Score            int                    `json:"score"`
	Role             *HarnessRole           `json:"role,omitempty"`
	Skill            *HarnessSkill          `json:"skill,omitempty"`
	Intent           *HarnessIntentRoute    `json:"intent,omitempty"`
	FlowTarget       string                 `json:"flow_target,omitempty"`
	RuleProfile      string                 `json:"rule_profile,omitempty"`
	ActionSummary    string                 `json:"action_summary,omitempty"`
	ExpectedOutput   string                 `json:"expected_output,omitempty"`
	Params           map[string]any         `json:"params,omitempty"`
	SupersededAlerts []LegalCurrencyWarning `json:"superseded_alerts,omitempty"`
}

func RouteTenantIntent(h TenantHarness, query string, filename string) RouteDecision {
	qNorm := normalizeRouteText(query)
	fNorm := normalizeRouteText(filename)
	combined := strings.TrimSpace(qNorm + " " + fNorm)

	decision := RouteDecision{
		SupersededAlerts: detectSupersededLegalRefs(h.LegalRefs, combined),
	}
	if combined == "" {
		return decision
	}

	roleMap := make(map[string]HarnessRole, len(h.Roles))
	for _, r := range h.Roles {
		roleMap[r.ID] = r
	}
	skillMap := make(map[string]HarnessSkill, len(h.Skills))
	for _, sk := range h.Skills {
		skillMap[sk.ID] = sk
	}

	bestIntentIdx := -1
	bestIntentScore := 0
	for i, it := range h.IntentRoutes {
		sc := scorePhraseMatch(combined, normalizeRouteText(it.Phrase))
		if sc > bestIntentScore {
			bestIntentScore = sc
			bestIntentIdx = i
		}
	}

	if bestIntentIdx >= 0 && bestIntentScore >= 40 {
		it := h.IntentRoutes[bestIntentIdx]
		decision.Matched = true
		decision.MatchSource = "intent_route"
		decision.Score = bestIntentScore
		decision.Intent = &it
		decision.FlowTarget = it.FlowTarget
		decision.RuleProfile = it.RuleProfile
		decision.ActionSummary = it.ActionSummary
		decision.ExpectedOutput = it.ExpectedOutput
		decision.Params = it.Params
		if r, ok := roleMap[it.RoleID]; ok {
			decision.Role = &r
		}
		if sk, ok := skillMap[it.SkillID]; ok {
			decision.Skill = &sk
			if decision.FlowTarget == "" {
				decision.FlowTarget = sk.FlowTarget
			}
			if decision.RuleProfile == "" {
				decision.RuleProfile = sk.RuleProfile
			}
		}
		return decision
	}

	bestSkillIdx := -1
	bestSkillScore := 0
	for i, sk := range h.Skills {
		sc := scoreTriggerList(combined, sk.Triggers)
		if sc2 := scorePhraseMatch(combined, normalizeRouteText(sk.Name)); sc2 > sc {
			sc = sc2
		}
		if sc > bestSkillScore {
			bestSkillScore = sc
			bestSkillIdx = i
		}
	}

	if bestSkillIdx >= 0 && bestSkillScore >= 25 {
		sk := h.Skills[bestSkillIdx]
		decision.Matched = true
		decision.MatchSource = "skill_trigger"
		decision.Score = bestSkillScore
		decision.Skill = &sk
		decision.FlowTarget = sk.FlowTarget
		decision.RuleProfile = sk.RuleProfile
		decision.ExpectedOutput = sk.OutputFormat
		if r, ok := roleMap[sk.RoleID]; ok {
			decision.Role = &r
		}
		return decision
	}

	return decision
}

func detectSupersededLegalRefs(refs []HarnessLegalRef, text string) []LegalCurrencyWarning {
	if text == "" || len(refs) == 0 {
		return nil
	}
	var out []LegalCurrencyWarning
	for _, ref := range refs {
		for _, old := range ref.Superseded {
			normOld := normalizeRouteText(old)
			if len(normOld) >= 4 && strings.Contains(text, normOld) {
				out = append(out, LegalCurrencyWarning{
					Category:   ref.Category,
					MatchedRef: old,
					AlertNote:  ref.AlertNote,
				})
			}
		}
	}
	return out
}

func scorePhraseMatch(haystack, needle string) int {
	if haystack == "" || needle == "" {
		return 0
	}
	if haystack == needle {
		return 100
	}
	if strings.Contains(haystack, needle) || strings.Contains(needle, haystack) {
		return 85
	}
	hTokens := tokenSet(haystack)
	nTokens := tokenSet(needle)
	if len(nTokens) == 0 || len(hTokens) == 0 {
		return 0
	}
	overlap := 0
	for tok := range nTokens {
		if hTokens[tok] {
			overlap++
		}
	}
	if overlap == 0 {
		return 0
	}
	ratio := (overlap * 100) / len(nTokens)
	if overlap >= 2 && ratio >= 50 {
		return ratio
	}
	return 0
}

func scoreTriggerList(haystack string, triggers []string) int {
	best := 0
	for _, tr := range triggers {
		norm := normalizeRouteText(tr)
		if len(norm) < 2 {
			continue
		}
		if strings.Contains(haystack, norm) {
			score := 60 + min(len(norm), 30)
			if score > best {
				best = score
			}
		}
	}
	return best
}

func normalizeRouteText(s string) string {
	replacer := strings.NewReplacer("_", " ", "-", " ", ".", " ", ",", " ", "/", " ", ":", " ", "(", " ", ")", " ")
	fields := strings.Fields(strings.ToLower(replacer.Replace(strings.TrimSpace(s))))
	return strings.Join(fields, " ")
}

func tokenSet(norm string) map[string]bool {
	parts := strings.Fields(norm)
	out := make(map[string]bool, len(parts))
	for _, p := range parts {
		if len(p) >= 2 {
			out[p] = true
		}
	}
	return out
}

func BuildAssistSystemPrompt(cfg TenantWorkbenchConfig, h TenantHarness, decision RouteDecision, masterVars map[string]string) string {
	var b strings.Builder
	if sp := strings.TrimSpace(cfg.SystemPrompt); sp != "" {
		b.WriteString(sp)
		b.WriteString("\n\n")
	} else {
		b.WriteString("You are a High-Trust spreadsheet and document assistant. Never invent numbers or legal citations; rely only on verified context.\n\n")
	}
	if decision.Role != nil {
		b.WriteString("ACTIVE ROLE: " + decision.Role.ID + " — " + decision.Role.Name + "\n")
		if decision.Role.Goal != "" {
			b.WriteString("GOAL: " + decision.Role.Goal + "\n")
		}
		if decision.Role.TopRisk != "" {
			b.WriteString("TOP RISK TO BLOCK: " + decision.Role.TopRisk + "\n")
		}
	}
	if decision.Skill != nil {
		b.WriteString("ACTIVE SKILL: " + decision.Skill.ID + " (" + decision.Skill.Slug + ") — " + decision.Skill.Name + "\n")
		if len(decision.Skill.Gates) > 0 {
			b.WriteString("MANDATORY GATES: " + strings.Join(decision.Skill.Gates, " | ") + "\n")
		}
		if decision.Skill.OutputFormat != "" {
			b.WriteString("EXPECTED OUTPUT: " + decision.Skill.OutputFormat + "\n")
		}
	}
	if decision.ActionSummary != "" {
		b.WriteString("ROUTED ACTION: " + decision.ActionSummary + "\n")
	}
	if len(decision.SupersededAlerts) > 0 {
		b.WriteString("SUPERSEDED REFERENCE WARNINGS:\n")
		for _, a := range decision.SupersededAlerts {
			b.WriteString("- " + a.MatchedRef + ": " + a.AlertNote + "\n")
		}
	}
	if len(h.LegalRefs) > 0 {
		b.WriteString("VERIFIED ACTIVE REFERENCES:\n")
		for _, lr := range h.LegalRefs {
			b.WriteString("- " + lr.Category + ": " + strings.Join(lr.ActiveDocs, ", ") + "\n")
		}
	}
	if len(masterVars) > 0 {
		b.WriteString("VERIFIED TENANT VARIABLES:\n")
		for k, v := range masterVars {
			if strings.TrimSpace(v) != "" {
				b.WriteString("- " + k + ": " + v + "\n")
			}
		}
	}
	return strings.TrimSpace(b.String())
}
