// SPDX-License-Identifier: BSD-2-Clause

package convert

import (
	"math"
	"strconv"
	"strings"
)

// The YAML in a TAP diagnostic block can hold anything, so every lookup goes through a
// helper that reports ok=false when the key is missing or has an unexpected type.

func yamlString(m map[string]any, key string) (string, bool) {
	s, ok := m[key].(string)
	if !ok || strings.TrimSpace(s) == "" {
		return "", false
	}
	return s, true
}

func yamlFloat(m map[string]any, key string) (float64, bool) {
	var f float64
	switch v := m[key].(type) {
	case int:
		f = float64(v)
	case int64:
		f = float64(v)
	case uint64:
		f = float64(v)
	case float64:
		f = v
	case string:
		var err error
		if f, err = strconv.ParseFloat(strings.TrimSpace(v), 64); err != nil {
			return 0, false
		}
	default:
		return 0, false
	}
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, false
	}
	return f, true
}

func yamlInt(m map[string]any, key string) (int, bool) {
	switch v := m[key].(type) {
	case int:
		return v, true
	case int64:
		return int(v), true
	case float64:
		if v == math.Trunc(v) && math.Abs(v) < 1<<31 {
			return int(v), true
		}
	case string:
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			return n, true
		}
	}
	return 0, false
}

// firstString returns the first non-empty string value among keys, else fallback.
func firstString(m map[string]any, fallback string, keys ...string) string {
	for _, k := range keys {
		if s, ok := yamlString(m, k); ok {
			return s
		}
	}
	return fallback
}

// durationSeconds reads duration_ms. Missing, invalid and negative values count as 0.
func durationSeconds(m map[string]any) float64 {
	ms, ok := yamlFloat(m, "duration_ms")
	if !ok || ms < 0 {
		return 0
	}
	return ms / 1000
}

// crashed reports whether a failing test died instead of failing an assertion.
func crashed(m map[string]any) bool {
	if code, ok := yamlInt(m, "exitcode"); ok && code < 0 {
		return true
	}
	sev, _ := m["severity"].(string)
	return sev == "crashed"
}
