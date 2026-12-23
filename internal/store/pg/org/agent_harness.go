package org

import (
	"strings"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/policy"
	storecontracts "github.com/luannt2002/eais/internal/store/contracts"
)

const (
	DefaultHarnessMaxRows        = 100
	MaxHarnessMaxRows            = 5000
	DefaultHarnessTimeoutMs      = 10000
	MaxHarnessTimeoutMs          = 60000
	DefaultHarnessMaxPromptChars = 12000
	MaxHarnessMaxPromptChars     = 24000
	MaxHarnessListItems          = 20
)

type AgentHarnessConfig = storecontracts.AgentHarnessConfig

var validHarnessEngines = map[string]struct{}{
	"":         {},
	"postgres": {},
	"mysql":    {},
	"mongodb":  {},
}

var validSchemaModes = map[string]struct{}{
	"":                 {},
	"physical":         {},
	"generic_metadata": {},
}

func normalizeHarnessConfig(cfg AgentHarnessConfig) (AgentHarnessConfig, error) {
	tier := strings.ToLower(strings.TrimSpace(cfg.ModelTier))
	switch tier {
	case "", "auto":
		tier = "auto"
	case "fast", "strong":
	default:
		return AgentHarnessConfig{}, contracts.Errorf(contracts.FaultInput, "model_tier không hợp lệ (auto, fast, strong)")
	}
	engine := strings.ToLower(strings.TrimSpace(cfg.Engine))
	if _, ok := validHarnessEngines[engine]; !ok {
		return AgentHarnessConfig{}, contracts.Errorf(contracts.FaultInput, "engine không hợp lệ (postgres, mysql, mongodb)")
	}
	schemaMode := strings.ToLower(strings.TrimSpace(cfg.SchemaMode))
	if _, ok := validSchemaModes[schemaMode]; !ok {
		return AgentHarnessConfig{}, contracts.Errorf(contracts.FaultInput, "schema_mode không hợp lệ (physical, generic_metadata)")
	}
	if schemaMode == "" {
		schemaMode = "physical"
	}
	maxRows := clampInt(cfg.MaxRows, DefaultHarnessMaxRows, MaxHarnessMaxRows)
	timeoutMs := clampInt(cfg.TimeoutMs, DefaultHarnessTimeoutMs, MaxHarnessTimeoutMs)
	maxPromptChars := clampInt(cfg.MaxPromptChars, DefaultHarnessMaxPromptChars, MaxHarnessMaxPromptChars)

	reqApproval := cfg.RequireApprovalFor
	if reqApproval == nil {
		reqApproval = []string{"create", "update", "delete"}
	} else if len(reqApproval) > 0 {
		validated, err := policy.ValidateCRUDRights(reqApproval)
		if err != nil {
			return AgentHarnessConfig{}, contracts.Errorf(contracts.FaultInput, err.Error())
		}
		reqApproval = validated
	}

	facts := trimStringList(cfg.WorkspaceFacts, MaxHarnessListItems)
	guidance := trimStringList(cfg.ToolGuidance, MaxHarnessListItems)
	skills, err := normalizeSkillSlugs(cfg.EnabledSkills, MaxHarnessListItems)
	if err != nil {
		return AgentHarnessConfig{}, err
	}

	piiMode := strings.ToLower(strings.TrimSpace(cfg.PIIMaskMode))
	switch piiMode {
	case "", "off", "partial", "strict", "full":
	default:
		return AgentHarnessConfig{}, contracts.Errorf(contracts.FaultInput, "pii_mask_mode không hợp lệ (off, partial, strict)")
	}
	verificationMode := strings.ToLower(strings.TrimSpace(cfg.VerificationMode))
	switch verificationMode {
	case "", "strict_audit", "commercial_grounded":
	default:
		return AgentHarnessConfig{}, contracts.Errorf(contracts.FaultInput, "verification_mode không hợp lệ (strict_audit, commercial_grounded)")
	}
	catalogOverride := strings.TrimSpace(cfg.CatalogOverride)
	if r := []rune(catalogOverride); len(r) > 4000 {
		catalogOverride = string(r[:4000])
	}

	return AgentHarnessConfig{
		ModelTier:          tier,
		MaxRows:            maxRows,
		TimeoutMs:          timeoutMs,
		RequireApprovalFor: reqApproval,
		Engine:             engine,
		SchemaMode:         schemaMode,
		WorkspaceFacts:     facts,
		ToolGuidance:       guidance,
		EnabledSkills:      skills,
		MaxPromptChars:     maxPromptChars,
		PIIMaskMode:        piiMode,
		OutOfScopeMessage:  strings.TrimSpace(cfg.OutOfScopeMessage),
		NoKnowledgeMessage: strings.TrimSpace(cfg.NoKnowledgeMessage),
		CatalogOverride:    catalogOverride,
		VerificationMode:   verificationMode,
		NoCJKLeak:          cfg.NoCJKLeak,
	}, nil
}

func clampInt(val, defVal, maxVal int) int {
	if val <= 0 {
		return defVal
	}
	if val > maxVal {
		return maxVal
	}
	return val
}

func trimStringList(in []string, maxItems int) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, 0, len(in))
	for _, raw := range in {
		s := strings.TrimSpace(raw)
		if s == "" {
			continue
		}
		out = append(out, s)
		if len(out) >= maxItems {
			break
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func normalizeSkillSlugs(in []string, maxItems int) ([]string, error) {
	if len(in) == 0 {
		return nil, nil
	}
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, raw := range in {
		s := strings.ToLower(strings.TrimSpace(raw))
		if s == "" {
			continue
		}
		if !isValidSkillSlug(s) {
			return nil, contracts.Errorf(contracts.FaultInput, "tên skill không hợp lệ: "+raw)
		}
		if _, dup := seen[s]; dup {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
		if len(out) >= maxItems {
			break
		}
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

func isValidSkillSlug(s string) bool {
	if s == "" || len(s) > 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		ok := (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' || c == '_'
		if !ok {
			return false
		}
	}
	return true
}
