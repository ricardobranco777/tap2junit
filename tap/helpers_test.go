// SPDX-License-Identifier: BSD-2-Clause

package tap

import (
	"fmt"
	"strings"
	"testing"
)

// parseString parses s and fails the test on error.
func parseString(t *testing.T, s string) []*Document {
	t.Helper()
	docs, err := Parse(strings.NewReader(s))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(docs) == 0 {
		t.Fatal("Parse returned no documents")
	}
	return docs
}

// dump renders a document's tests as a compact one-line string:
//
//	+1 desc        ok
//	-2 desc        not ok
//	+3 desc #SKIP(reason)
//	+4 desc [sub: ...]   a closed subtest
func dump(d *Document) string {
	var parts []string
	for _, tp := range d.Tests {
		s := fmt.Sprintf("%s%d", map[bool]string{true: "+", false: "-"}[tp.OK], tp.Number)
		if tp.Description != "" {
			s += " " + tp.Description
		}
		if tp.Directive != None {
			s += fmt.Sprintf(" #%s(%s)", tp.Directive, tp.Reason)
		}
		if tp.Subtest != nil {
			s += fmt.Sprintf(" [%s: %s]", tp.Subtest.Name, dump(tp.Subtest))
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, "; ")
}

// kinds returns the problem kinds of a document.
func kinds(d *Document) []string {
	var out []string
	for _, p := range d.Problems {
		out = append(out, p.Kind)
	}
	return out
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
