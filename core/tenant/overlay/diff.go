package overlay

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
)

type FieldDiff struct {
	Field  string `json:"field"`
	Before any    `json:"before"`
	After  any    `json:"after"`
}

func DiffBundles(a, b ConfigBundle) []FieldDiff {
	var out []FieldDiff
	if a.Instructions != b.Instructions {
		out = append(out, FieldDiff{Field: "instructions", Before: a.Instructions, After: b.Instructions})
	}
	if !floatPtrEqual(a.Temperature, b.Temperature) {
		out = append(out, FieldDiff{Field: "temperature", Before: a.Temperature, After: b.Temperature})
	}
	if a.MaxTokens != b.MaxTokens {
		out = append(out, FieldDiff{Field: "max_tokens", Before: a.MaxTokens, After: b.MaxTokens})
	}
	if !boolPtrEqual(a.AnswerModel, b.AnswerModel) {
		out = append(out, FieldDiff{Field: "answer_model", Before: a.AnswerModel, After: b.AnswerModel})
	}
	if a.DLPProfile != b.DLPProfile {
		out = append(out, FieldDiff{Field: "dlp_profile", Before: a.DLPProfile, After: b.DLPProfile})
	}
	if !floatPtrEqual(a.KnowledgeFallbackMinCover, b.KnowledgeFallbackMinCover) {
		out = append(out, FieldDiff{Field: "knowledge_fallback_min_cover", Before: a.KnowledgeFallbackMinCover, After: b.KnowledgeFallbackMinCover})
	}
	ac, _ := json.Marshal(a.Capabilities)
	bc, _ := json.Marshal(b.Capabilities)
	if string(ac) != string(bc) {
		out = append(out, FieldDiff{Field: "capabilities", Before: a.Capabilities, After: b.Capabilities})
	}
	out = append(out, diffPackFiles(a.PackFiles, b.PackFiles)...)
	out = append(out, diffExtraMaps(a.Extra, b.Extra)...)
	return out
}

func diffPackFiles(a, b map[string]string) []FieldDiff {
	keys := sortedUnionKeys(a, b)
	var out []FieldDiff
	for _, k := range keys {
		av, aok := a[k]
		bv, bok := b[k]
		if aok == bok && av == bv {
			continue
		}
		var beforeVal, afterVal any
		if aok {
			beforeVal = packFileDigestSummary(av)
		}
		if bok {
			afterVal = packFileDigestSummary(bv)
		}
		out = append(out, FieldDiff{Field: "pack_files." + k, Before: beforeVal, After: afterVal})
	}
	return out
}

func diffExtraMaps(a, b map[string]any) []FieldDiff {
	keys := sortedUnionKeys(a, b)
	var out []FieldDiff
	for _, k := range keys {
		av, _ := json.Marshal(a[k])
		bv, _ := json.Marshal(b[k])
		if string(av) != string(bv) {
			out = append(out, FieldDiff{Field: "extra." + k, Before: a[k], After: b[k]})
		}
	}
	return out
}

func sortedUnionKeys[V any](a, b map[string]V) []string {
	keys := make([]string, 0, len(a)+len(b))
	seen := make(map[string]struct{}, len(a)+len(b))
	for k := range a {
		seen[k] = struct{}{}
		keys = append(keys, k)
	}
	for k := range b {
		if _, ok := seen[k]; !ok {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	return keys
}

func packFileDigestSummary(content string) string {
	sum := sha256.Sum256([]byte(content))
	return fmt.Sprintf("sha256:%s (%d bytes)", hex.EncodeToString(sum[:])[:12], len(content))
}

func floatPtrEqual(a, b *float64) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}

func boolPtrEqual(a, b *bool) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}
