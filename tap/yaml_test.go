// SPDX-License-Identifier: BSD-2-Clause

package tap

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestYAMLBlock(t *testing.T) {
	in := "TAP version 13\n1..1\nnot ok 1 - a\n  ---\n  message: boom\n  severity: fail\n  duration_ms: 12.5\n  data:\n    got: 1\n  ...\n"
	d := parseString(t, in)[0]
	if len(d.Problems) != 0 {
		t.Fatalf("problems: %v", d.Problems)
	}
	tp := d.Tests[0]
	wantRaw := "---\nmessage: boom\nseverity: fail\nduration_ms: 12.5\ndata:\n  got: 1\n..."
	if tp.YAMLRaw != wantRaw {
		t.Errorf("YAMLRaw:\n got  %q\n want %q", tp.YAMLRaw, wantRaw)
	}
	if tp.YAML["message"] != "boom" || tp.YAML["severity"] != "fail" || tp.YAML["duration_ms"] != 12.5 {
		t.Errorf("YAML: %v", tp.YAML)
	}
	if !reflect.DeepEqual(tp.YAML["data"], map[string]any{"got": 1}) {
		t.Errorf("nested YAML: %#v", tp.YAML["data"])
	}
}

func TestYAMLUnclosedAtEndOfInput(t *testing.T) {
	d := parseString(t, "TAP version 13\n1..1\nnot ok 1 - a\n  ---\n  message: boom\n")[0]
	if got := kinds(d); !equalStrings(got, []string{MsgYAMLUnclosed}) {
		t.Errorf("problems: %v", d.Problems)
	}
	tp := d.Tests[0]
	if tp.YAMLRaw != "---\nmessage: boom" || tp.YAML["message"] != "boom" {
		t.Errorf("raw %q yaml %v", tp.YAMLRaw, tp.YAML)
	}
}

func TestYAMLCutOffByLessIndentedLine(t *testing.T) {
	d := parseString(t, "TAP version 13\n1..2\nnot ok 1 - a\n  ---\n  message: boom\nok 2 - b\n")[0]
	if got := kinds(d); !equalStrings(got, []string{MsgYAMLUnclosed}) {
		t.Errorf("problems: %v", d.Problems)
	}
	if got := dump(d); got != "-1 a; +2 b" {
		t.Errorf("the line after the broken block must still be parsed: %q", got)
	}
	if d.Tests[0].YAML["message"] != "boom" {
		t.Errorf("YAML: %v", d.Tests[0].YAML)
	}
}

func TestYAMLBlockScalarWithDeeperDots(t *testing.T) {
	in := "TAP version 13\n1..1\nnot ok 1 - a\n  ---\n  stack: |-\n    line1\n    ...\n    line3\n  ...\n"
	d := parseString(t, in)[0]
	if len(d.Problems) != 0 {
		t.Fatalf("problems: %v", d.Problems)
	}
	if got := d.Tests[0].YAML["stack"]; got != "line1\n...\nline3" {
		t.Errorf("stack = %q", got)
	}
}

func TestTAPLookalikesInsideYAMLAreContent(t *testing.T) {
	in := `TAP version 13
1..4
ok 1 - a
not ok 2 - b # TODO : Fix flaky test
  ---
  duration_ms: 0.563
  severity: flaky
  stack: |-
    [test] Connecting
    TAP version 13
    ok 1
    1..4
    Bail out! now
    1
  ...
ok 3 - c
ok 4 - d
`
	docs := parseString(t, in)
	if len(docs) != 1 {
		t.Fatalf("got %d streams; TAP inside YAML must not start a new one", len(docs))
	}
	d := docs[0]
	if got := dump(d); got != "+1 a; -2 b #TODO(Fix flaky test); +3 c; +4 d" {
		t.Errorf("tests: %q", got)
	}
	if d.BailOut != nil || len(d.Extra) != 0 || len(d.Problems) != 0 {
		t.Errorf("bail %v extra %q problems %v", d.BailOut, d.Extra, d.Problems)
	}
	if !strings.Contains(d.Tests[1].YAMLRaw, "Bail out! now") {
		t.Errorf("YAMLRaw lost lines: %q", d.Tests[1].YAMLRaw)
	}
}

func TestInvalidYAMLKeepsRawText(t *testing.T) {
	d := parseString(t, "TAP version 13\n1..1\nnot ok 1 - a\n  ---\n  message: [unclosed\n  ...\n")[0]
	tp := d.Tests[0]
	if tp.YAML != nil {
		t.Errorf("YAML should be nil: %v", tp.YAML)
	}
	if tp.YAMLRaw != "---\nmessage: [unclosed\n..." {
		t.Errorf("YAMLRaw: %q", tp.YAMLRaw)
	}
	if len(d.Problems) != 0 {
		t.Errorf("invalid YAML is not a parser problem: %v", d.Problems)
	}
}

func TestYAMLThatIsNotAMapping(t *testing.T) {
	d := parseString(t, "TAP version 13\n1..1\nnot ok 1 - a\n  ---\n  - one\n  - two\n  ...\n")[0]
	if d.Tests[0].YAML != nil || d.Tests[0].YAMLRaw == "" {
		t.Errorf("yaml %v raw %q", d.Tests[0].YAML, d.Tests[0].YAMLRaw)
	}
}

func TestYAMLWithoutVersionLine(t *testing.T) {
	d := parseString(t, "1..2\nnot ok 1 - a\n  ---\n  message: x\n  ...\nnot ok 2 - b\n  ---\n  message: y\n  ...\n")[0]
	if got := kinds(d); !equalStrings(got, []string{MsgYAMLNoVersion}) {
		t.Errorf("one problem per stream, got %v", d.Problems)
	}
	if d.Tests[0].YAML["message"] != "x" || d.Tests[1].YAML["message"] != "y" {
		t.Errorf("the blocks are still decoded")
	}
}

func TestYAMLOnlyAttachesRightAfterATestPoint(t *testing.T) {
	d := parseString(t, "TAP version 13\n1..1\nok 1 - a\n# comment\n  ---\n  x: 1\n  ...\n")[0]
	if d.Tests[0].YAMLRaw != "" {
		t.Errorf("YAML after a comment must not attach: %q", d.Tests[0].YAMLRaw)
	}
	if len(d.Extra) != 3 {
		t.Errorf("the lines are extra output: %q", d.Extra)
	}
}

func TestYAMLWithTrailingWhitespaceOnMarkers(t *testing.T) {
	d := parseString(t, "TAP version 13\n1..1\nnot ok 1 - a   \n  ---   \n  message: x\n  ...   \n")[0]
	if len(d.Problems) != 0 || d.Tests[0].YAML["message"] != "x" {
		t.Errorf("problems %v yaml %v", d.Problems, d.Tests[0].YAML)
	}
}

func TestYAMLInsideSubtests(t *testing.T) {
	in := "TAP version 13\n# Subtest: p\n    ok 1 - x\n      ---\n      duration_ms: 1\n      ...\n    1..1\nok 1 - p\n  ---\n  duration_ms: 2\n  ...\n1..1\n"
	d := parseString(t, in)[0]
	if len(d.Problems) != 0 {
		t.Fatalf("problems: %v", d.Problems)
	}
	parent := d.Tests[0]
	if parent.YAML["duration_ms"] != 2 {
		t.Errorf("parent yaml: %v", parent.YAML)
	}
	if child := parent.Subtest.Tests[0]; child.YAML["duration_ms"] != 1 {
		t.Errorf("child yaml: %v", child.YAML)
	}
}

func TestHugeYAMLBlockIsKeptRawButNotDecoded(t *testing.T) {
	var b strings.Builder
	b.WriteString("TAP version 13\n1..2\nnot ok 1 - a\n  ---\n")
	for i := range maxYAMLLines + 1 {
		fmt.Fprintf(&b, "  k%d: v\n", i)
	}
	b.WriteString("  ...\nok 2 - b\n")
	d := parseString(t, b.String())[0]
	if d.Tests[0].YAML != nil || !strings.HasPrefix(d.Tests[0].YAMLRaw, "---\nk0: v\n") {
		t.Errorf("yaml=%v raw prefix=%q", d.Tests[0].YAML != nil, d.Tests[0].YAMLRaw[:12])
	}
	if got := dump(d); got != "-1 a; +2 b" || len(d.Problems) != 0 {
		t.Errorf("tests %q problems %v", got, d.Problems)
	}
}
