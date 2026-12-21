package mcp

import (
	"fmt"
	"math"
	"strings"

	"github.com/luannt2002/eais/core/contracts"
)

func validateToolArgs(schema map[string]any, args map[string]any) error {
	if len(schema) == 0 {
		return nil
	}
	if reqRaw, ok := schema["required"]; ok {
		for _, field := range toStringSlice(reqRaw) {
			v, exists := args[field]
			if !exists || v == nil {
				return contracts.Errorf(contracts.FaultInput, fmt.Sprintf("mcp: missing required argument %q", field))
			}
			if s, ok := v.(string); ok && strings.TrimSpace(s) == "" {
				return contracts.Errorf(contracts.FaultInput, fmt.Sprintf("mcp: required argument %q must not be empty", field))
			}
		}
	}
	props, ok := schema["properties"].(map[string]any)
	if !ok || len(args) == 0 {
		return nil
	}
	for key, val := range args {
		if val == nil {
			continue
		}
		propDef, known := props[key].(map[string]any)
		if !known {
			continue
		}
		expectedType, _ := propDef["type"].(string)
		if err := checkArgType(key, val, expectedType, propDef); err != nil {
			return err
		}
	}
	return nil
}

func toStringSlice(v any) []string {
	switch xs := v.(type) {
	case []string:
		return xs
	case []any:
		out := make([]string, 0, len(xs))
		for _, item := range xs {
			if s, ok := item.(string); ok && s != "" {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

func checkArgType(key string, val any, expected string, propDef map[string]any) error {
	switch expected {
	case "string":
		if _, ok := val.(string); !ok {
			return contracts.Errorf(contracts.FaultInput, fmt.Sprintf("mcp: argument %q must be string", key))
		}
	case "boolean":
		if _, ok := val.(bool); !ok {
			return contracts.Errorf(contracts.FaultInput, fmt.Sprintf("mcp: argument %q must be boolean", key))
		}
	case "integer", "number":
		num, ok := toFloat64(val)
		if !ok {
			return contracts.Errorf(contracts.FaultInput, fmt.Sprintf("mcp: argument %q must be %s", key, expected))
		}
		if expected == "integer" && math.Trunc(num) != num {
			return contracts.Errorf(contracts.FaultInput, fmt.Sprintf("mcp: argument %q must be integer", key))
		}
	case "array":
		switch val.(type) {
		case []any, []string, []map[string]any:
		default:
			return contracts.Errorf(contracts.FaultInput, fmt.Sprintf("mcp: argument %q must be array", key))
		}
	case "object":
		if _, ok := val.(map[string]any); !ok {
			return contracts.Errorf(contracts.FaultInput, fmt.Sprintf("mcp: argument %q must be object", key))
		}
	}
	return nil
}

func toFloat64(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	}
	return 0, false
}
