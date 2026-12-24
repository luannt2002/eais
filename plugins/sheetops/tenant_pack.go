package sheetops

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

var ErrInvalidTenantPath = errors.New("sheetops: invalid tenant or asset path")

func safeJoin(baseDir string, parts ...string) (string, error) {
	base := strings.TrimSpace(baseDir)
	if base == "" {
		return "", ErrInvalidTenantPath
	}
	absBase, err := filepath.Abs(filepath.Clean(base))
	if err != nil {
		return "", ErrInvalidTenantPath
	}
	elems := make([]string, 0, len(parts)+1)
	elems = append(elems, absBase)
	for _, p := range parts {
		clean := strings.TrimSpace(p)
		if clean == "" || strings.Contains(clean, "..") || strings.ContainsAny(clean, `/\`) {
			return "", ErrInvalidTenantPath
		}
		elems = append(elems, clean)
	}
	target := filepath.Join(elems...)
	rel, err := filepath.Rel(absBase, target)
	if err != nil || strings.HasPrefix(rel, "..") {
		return "", ErrInvalidTenantPath
	}
	return target, nil
}

func LoadRuleProfile(tenantsDir, tenantID, profile string) (AuditRuleSet, error) {
	if strings.TrimSpace(profile) == "" {
		return defaultAuditRuleSet(), nil
	}
	name := strings.TrimSuffix(strings.TrimSpace(profile), ".json") + ".json"
	p, err := safeJoin(tenantsDir, tenantID, "rules", name)
	if err != nil {
		return AuditRuleSet{}, err
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return AuditRuleSet{}, err
	}
	var rules AuditRuleSet
	if err := json.Unmarshal(raw, &rules); err != nil {
		return AuditRuleSet{}, err
	}
	return mergeDefaultRules(rules), nil
}

func LoadTemplateBytes(tenantsDir, tenantID, templateName string) ([]byte, error) {
	p, err := safeJoin(tenantsDir, tenantID, "templates", templateName)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(p)
}

func LoadTenantConfig(tenantsDir, tenantID string) TenantWorkbenchConfig {
	p, err := safeJoin(tenantsDir, tenantID, "config.json")
	if err != nil {
		return TenantWorkbenchConfig{}
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return TenantWorkbenchConfig{}
	}
	var cfg TenantWorkbenchConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return TenantWorkbenchConfig{}
	}
	return cfg
}

func ListTenantAssets(tenantsDir, tenantID string) ([]string, []string) {
	if strings.TrimSpace(tenantsDir) == "" || strings.TrimSpace(tenantID) == "" {
		return nil, nil
	}
	listDir := func(sub, ext string) []string {
		dir, err := safeJoin(tenantsDir, tenantID, sub)
		if err != nil {
			return nil
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return nil
		}
		var out []string
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			name := e.Name()
			if ext == "" || strings.HasSuffix(strings.ToLower(name), ext) {
				out = append(out, name)
			}
		}
		return out
	}
	return listDir("rules", ".json"), listDir("templates", "")
}

func defaultAuditRuleSet() AuditRuleSet {
	return AuditRuleSet{
		TotalRowKeywords: []string{"tổng cộng", "tổng số", "cộng chung", "total", "grand total"},
	}
}

func mergeDefaultRules(in AuditRuleSet) AuditRuleSet {
	if len(in.TotalRowKeywords) == 0 {
		in.TotalRowKeywords = defaultAuditRuleSet().TotalRowKeywords
	}
	return in
}
