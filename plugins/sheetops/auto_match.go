package sheetops

import (
	"bytes"
	"sort"
	"strings"

	"github.com/xuri/excelize/v2"
)

func SelectBestRuleProfile(xlsxBytes []byte, candidates map[string]AuditRuleSet) (string, AuditRuleSet, bool) {
	if len(candidates) == 0 {
		return "", AuditRuleSet{}, false
	}
	f, err := excelize.OpenReader(bytes.NewReader(xlsxBytes))
	if err != nil {
		return "", AuditRuleSet{}, false
	}
	defer f.Close()

	sheets := f.GetSheetList()
	sheetSet := make(map[string]bool, len(sheets))
	for _, s := range sheets {
		sheetSet[strings.ToLower(strings.TrimSpace(s))] = true
	}

	headerTokens := make(map[string]bool)
	scanLimit := min(len(sheets), 15)
	for i := 0; i < scanLimit; i++ {
		rows, rerr := f.GetRows(sheets[i])
		if rerr != nil {
			continue
		}
		rowLimit := min(len(rows), 8)
		for r := 0; r < rowLimit; r++ {
			for _, cell := range rows[r] {
				if norm := normalizeHeader(cell); len(norm) >= 3 {
					headerTokens[norm] = true
				}
			}
		}
	}

	names := make([]string, 0, len(candidates))
	for k := range candidates {
		names = append(names, k)
	}
	sort.Strings(names)

	bestName := ""
	bestScore := 0
	var bestRule AuditRuleSet

	for _, name := range names {
		rule := candidates[name]
		score := scoreRuleAgainstWorkbook(rule, sheetSet, headerTokens)
		if score > bestScore {
			bestScore = score
			bestName = name
			bestRule = rule
		}
	}
	if bestScore <= 0 {
		return "", AuditRuleSet{}, false
	}
	return bestName, mergeDefaultRules(bestRule), true
}

func scoreRuleAgainstWorkbook(rule AuditRuleSet, sheetSet map[string]bool, headerTokens map[string]bool) int {
	score := 0
	matchSheet := func(s string) bool {
		k := strings.ToLower(strings.TrimSpace(s))
		return k != "" && sheetSet[k]
	}
	matchHeader := func(h string) bool {
		q := normalizeHeader(h)
		if len(q) < 3 {
			return false
		}
		for tok := range headerTokens {
			if tok == q || strings.Contains(tok, q) {
				return true
			}
		}
		return false
	}

	for _, s := range rule.SummarySheets {
		if matchSheet(s) {
			score += 8
		}
	}
	for _, s := range rule.NoNegativeSheets {
		if matchSheet(s) {
			score += 6
		}
	}
	if matchSheet(rule.CrossFileSumSheet) {
		score += 6
	}
	for _, fk := range rule.ForeignKeyRules {
		if matchSheet(fk.FromSheet) {
			score += 5
		}
		if matchSheet(fk.ToSheet) {
			score += 5
		}
		if matchHeader(fk.FromHeader) {
			score += 3
		}
	}
	for _, th := range rule.ThresholdRules {
		if matchSheet(th.Sheet) {
			score += 5
		}
		if matchHeader(th.ColHeader) {
			score += 3
		}
	}
	for _, h := range rule.TextCodeHeaders {
		if matchHeader(h) {
			score += 2
		}
	}
	for _, h := range rule.RequiredHeaders {
		if matchHeader(h) {
			score += 2
		}
	}
	return score
}
