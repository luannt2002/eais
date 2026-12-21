package config

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

func ParseString(getenv func(string) string, key, def string) string {
	v := strings.TrimSpace(getenv(key))
	if v == "" {
		return def
	}
	return v
}

func ParseBool(getenv func(string) string, key string, def bool) (bool, error) {
	raw := strings.TrimSpace(getenv(key))
	if raw == "" {
		return def, nil
	}
	switch strings.ToLower(raw) {
	case "true", "1", "yes", "on":
		return true, nil
	case "false", "0", "no", "off":
		return false, nil
	default:
		return false, fmt.Errorf("%s: invalid boolean value %q", key, raw)
	}
}

func ParseInt(getenv func(string) string, key string, def, minVal, maxVal int) (int, error) {
	raw := strings.TrimSpace(getenv(key))
	if raw == "" {
		return def, nil
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("%s: invalid integer %q: %w", key, raw, err)
	}
	if v < minVal || v > maxVal {
		return 0, fmt.Errorf("%s: value %d out of range [%d, %d]", key, v, minVal, maxVal)
	}
	return v, nil
}

func ParseFloat(getenv func(string) string, key string, def, minVal, maxVal float64) (float64, error) {
	raw := strings.TrimSpace(getenv(key))
	if raw == "" {
		return def, nil
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("%s: invalid float %q", key, raw)
	}
	if v < minVal || v > maxVal {
		return 0, fmt.Errorf("%s: value %g out of range [%g, %g]", key, v, minVal, maxVal)
	}
	return v, nil
}

func ParseDuration(getenv func(string) string, key string, def, minVal, maxVal time.Duration) (time.Duration, error) {
	raw := strings.TrimSpace(getenv(key))
	if raw == "" {
		return def, nil
	}
	v, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("%s: invalid duration %q: %w", key, raw, err)
	}
	if v < minVal || v > maxVal {
		return 0, fmt.Errorf("%s: duration %s out of range [%s, %s]", key, v, minVal, maxVal)
	}
	return v, nil
}

func ParseDurationSeconds(getenv func(string) string, key string, defSec, minSec, maxSec int) (time.Duration, error) {
	v, err := ParseInt(getenv, key, defSec, minSec, maxSec)
	if err != nil {
		return 0, err
	}
	return time.Duration(v) * time.Second, nil
}

func ParseDurationMS(getenv func(string) string, key string, defMS, minMS, maxMS int) (time.Duration, error) {
	v, err := ParseInt(getenv, key, defMS, minMS, maxMS)
	if err != nil {
		return 0, err
	}
	return time.Duration(v) * time.Millisecond, nil
}

func ParseEnum(getenv func(string) string, key, def string, allowed ...string) (string, error) {
	raw := strings.TrimSpace(getenv(key))
	if raw == "" {
		return def, nil
	}
	lower := strings.ToLower(raw)
	for _, a := range allowed {
		if lower == strings.ToLower(a) {
			return a, nil
		}
	}
	return "", fmt.Errorf("%s: invalid value %q (allowed: %s)", key, raw, strings.Join(allowed, ", "))
}
