// SPDX-License-Identifier: BSD-2-Clause

package tap

import (
	"strings"
	"testing"
	"time"
)

// TestPathologicalInputsAreFast guards against quadratic behaviour.
func TestPathologicalInputsAreFast(t *testing.T) {
	var deep strings.Builder
	for i := range 3000 {
		deep.WriteString(strings.Repeat(" ", i+1))
		deep.WriteString("ok 1\n")
	}
	var yaml strings.Builder
	yaml.WriteString("not ok 1\n  ---\n")
	for range 200000 {
		yaml.WriteString("  k: v\n")
	}
	var many strings.Builder
	for range 200000 {
		many.WriteString("ok\n")
	}
	var zigzag strings.Builder
	for range 50000 {
		zigzag.WriteString("    ok 1\nok 2\n")
	}
	for name, in := range map[string]string{"deep": deep.String(), "yaml": yaml.String(), "many": many.String(), "zigzag": zigzag.String()} {
		start := time.Now()
		parseString(t, in)
		if d := time.Since(start); d > 5*time.Second {
			t.Errorf("%s took %v", name, d)
		} else {
			t.Logf("%s: %v", name, d)
		}
	}
}
