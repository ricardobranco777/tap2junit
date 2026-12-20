// SPDX-License-Identifier: BSD-2-Clause

package convert

import (
	"strings"
	"testing"
	"time"

	"github.com/ricardobranco777/tap2junit/junit"
	"github.com/ricardobranco777/tap2junit/tap"
)

func parse(t *testing.T, in string) []*tap.Document {
	t.Helper()
	docs, err := tap.Parse(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	return docs
}

// conv converts one TAP text, as an input called "s".
func conv(t *testing.T, in string, opts Options) *junit.Testsuites {
	t.Helper()
	return Convert([]Input{{Name: "s", Docs: parse(t, in)}}, opts)
}

// cases returns the testcases of the first suite.
func cases(t *testing.T, r *junit.Testsuites) []junit.Testcase {
	t.Helper()
	if len(r.Suites) == 0 {
		t.Fatal("no suites")
	}
	return r.Suites[0].Testcases
}

func names(cs []junit.Testcase) []string {
	var out []string
	for _, c := range cs {
		out = append(out, c.Name)
	}
	return out
}

func eq(a, b []string) bool {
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

// Rule 1: each input becomes one suite.

func TestRule1SuiteNames(t *testing.T) {
	docs := parse(t, "1..1\nok 1\n")
	r := Convert([]Input{{Name: "dir/a", Docs: docs}, {Name: "", Docs: docs}, {Name: "x", Docs: docs}}, Options{})
	if len(r.Suites) != 3 || r.Suites[0].Name != "dir/a" || r.Suites[1].Name != "tap" || r.Suites[2].Name != "x" {
		t.Errorf("suites: %+v", r.Suites)
	}
	r = Convert([]Input{{Name: "a", Docs: docs}}, Options{SuiteName: "custom"})
	if r.Suites[0].Name != "custom" {
		t.Errorf("SuiteName override: %q", r.Suites[0].Name)
	}
}

func TestRule1ConcatenatedStreamsShareOneSuite(t *testing.T) {
	in := "TAP version 13\n1..1\nok 1 - a\nTAP version 13\n1..2\nok 1 - b\nnot ok 2 - c\n"
	r := conv(t, in, Options{})
	if len(r.Suites) != 1 {
		t.Fatalf("got %d suites", len(r.Suites))
	}
	if got := names(cases(t, r)); !eq(got, []string{"1 - a", "1 - b", "2 - c"}) {
		t.Errorf("cases: %q", got)
	}
}

// Rule 2: names and classnames.

func TestRule2NamesAndClassnames(t *testing.T) {
	r := conv(t, "1..2\nok 1 - described\nok 2\n", Options{})
	cs := cases(t, r)
	if cs[0].Name != "1 - described" || cs[1].Name != "2" {
		t.Errorf("names: %q", names(cs))
	}
	if cs[0].Classname != "s" {
		t.Errorf("default classname: %q", cs[0].Classname)
	}
	r = conv(t, "1..1\nok 1 - a\n", Options{Classname: "my.class"})
	if got := cases(t, r)[0].Classname; got != "my.class" {
		t.Errorf("Classname option: %q", got)
	}
}

func TestRule2DuplicateDescriptionsGetUniqueNames(t *testing.T) {
	cs := cases(t, conv(t, "1..2\nok 1 - same\nok 2 - same\n", Options{}))
	if cs[0].Name == cs[1].Name {
		t.Errorf("names must differ: %q", names(cs))
	}
}

func TestRule2ClassnameFromPath(t *testing.T) {
	for _, tc := range []struct{ line, name, class string }{
		{"ok 12 parallel/test-http-foo", "test-http-foo", "parallel"},
		{"ok 1 - /usr/home/ws/.eslintrc.js", ".eslintrc.js", "usr.home.ws"},
		{"ok 1 test/parallel/sub/test-x", "test-x", "test.parallel.sub"},
		{"ok 1 a//b/../c", "c", "a"},
		{"ok 1 /top", "top", "s"},
		{"ok 1 plain description", "1 - plain description", "s"},
		{"ok 1 parses 1.5 correctly", "1 - parses 1.5 correctly", "s"},
		{"ok 1 trailing/", "trailing", "s"},
	} {
		cs := cases(t, conv(t, "1..1\n"+tc.line+"\n", Options{ClassnameFromPath: true}))
		if cs[0].Name != tc.name || cs[0].Classname != tc.class {
			t.Errorf("%q: name %q class %q, want %q %q", tc.line, cs[0].Name, cs[0].Classname, tc.name, tc.class)
		}
	}
	// Off by default.
	cs := cases(t, conv(t, "1..1\nok 1 parallel/test-x\n", Options{}))
	if cs[0].Name != "1 - parallel/test-x" || cs[0].Classname != "s" {
		t.Errorf("default: %q %q", cs[0].Name, cs[0].Classname)
	}
}

// Rule 3: results.

const failing = `TAP version 13
1..3
ok 1 - pass
not ok 2 - fail
  ---
  message: boom
  severity: error
  duration_ms: 12.5
  stack: |-
    at foo (a.js:1)
  ...
ok 3 - skipme # SKIP no db
`

func TestRule3Results(t *testing.T) {
	cs := cases(t, conv(t, failing, Options{}))
	if len(cs) != 3 {
		t.Fatalf("%d cases", len(cs))
	}
	if cs[0].Failure != nil || cs[0].Error != nil || cs[0].Skipped != nil {
		t.Errorf("passing test has a result: %+v", cs[0])
	}
	f := cs[1].Failure
	if f == nil || f.Message != "boom" || f.Type != "error" {
		t.Fatalf("failure: %+v", f)
	}
	if cs[1].Time != 0.0125 {
		t.Errorf("time: %v", cs[1].Time)
	}
	// The body is the complete YAML block, including the stack.
	if !strings.HasPrefix(f.Body, "---\n") || !strings.Contains(f.Body, "stack: |-\n  at foo (a.js:1)") || !strings.HasSuffix(f.Body, "\n...") {
		t.Errorf("body: %q", f.Body)
	}
	if cs[2].Skipped == nil || cs[2].Skipped.Message != "no db" {
		t.Errorf("skip: %+v", cs[2].Skipped)
	}
}

func TestRule3Crashed(t *testing.T) {
	in := "TAP version 13\n1..5\n" +
		"not ok 1 - a\n  ---\n  exitcode: -6\n  ...\n" +
		"not ok 2 - b\n  ---\n  severity: crashed\n  message: died\n  ...\n" +
		"not ok 3 - c\n  ---\n  exitcode: \"-1\"\n  ...\n" +
		"not ok 4 - d\n  ---\n  exitcode: 1\n  severity: fail\n  ...\n" +
		"not ok 5 - e\n"
	cs := cases(t, conv(t, in, Options{}))
	for i, wantErr := range []bool{true, true, true, false, false} {
		if (cs[i].Error != nil) != wantErr || (cs[i].Failure != nil) == wantErr {
			t.Errorf("case %d: error=%v failure=%v, want error=%v", i, cs[i].Error, cs[i].Failure, wantErr)
		}
	}
	if cs[0].Error.Type != "crashed" || cs[1].Error.Message != "died" {
		t.Errorf("%+v %+v", cs[0].Error, cs[1].Error)
	}
}

func TestRule3Todo(t *testing.T) {
	in := "1..4\nnot ok 1 - a # TODO fix it\nnot ok 2 - b # TODO\nok 3 - c # TODO later\n# note\nok 4 - d # TODO\n"
	cs := cases(t, conv(t, in, Options{}))
	if cs[0].Skipped == nil || cs[0].Skipped.Message != "TODO: fix it" || cs[0].Failure != nil {
		t.Errorf("failing TODO: %+v", cs[0])
	}
	if cs[1].Skipped == nil || cs[1].Skipped.Message != "TODO" {
		t.Errorf("failing TODO without reason: %+v", cs[1].Skipped)
	}
	if cs[2].Skipped != nil || cs[2].Failure != nil || cs[2].SystemOut != "TODO passed unexpectedly: later\nnote" {
		t.Errorf("unexpected pass: %+v", cs[2])
	}
	if cs[3].SystemOut != "TODO passed unexpectedly" {
		t.Errorf("unexpected pass without reason: %q", cs[3].SystemOut)
	}

	cs = cases(t, conv(t, in, Options{TodoAsFailure: true}))
	if cs[0].Failure == nil || cs[0].Skipped != nil || cs[1].Failure == nil {
		t.Errorf("TodoAsFailure: %+v %+v", cs[0], cs[1])
	}
	if cs[2].Failure != nil {
		t.Errorf("a passing TODO is never a failure")
	}
}

func TestRule3MessageAndTypeFallbacks(t *testing.T) {
	for _, tc := range []struct{ name, line, yaml, msg, typ string }{
		{"message wins", "not ok 1 - d", "message: m\n  error: e\n  severity: s\n  failureType: f", "m", "s"},
		{"error is next", "not ok 1 - d", "error: e\n  failureType: f", "e", "f"},
		{"description", "not ok 1 - d", "x: 1", "d", "fail"},
		{"failed", "not ok 1", "x: 1", "failed", "fail"},
		{"no yaml", "not ok 1 - d", "", "d", "fail"},
		{"empty strings are skipped", "not ok 1 - d", "message: ''\n  error: ' '\n  severity: ''", "d", "fail"},
		{"message is a map", "not ok 1 - d", "message: {a: 1}\n  error: e", "e", "fail"},
		{"severity is a list", "not ok 1 - d", "severity: [a, b]\n  failureType: f", "d", "f"},
		{"message is a number", "not ok 1 - d", "message: 42", "d", "fail"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := "TAP version 13\n1..1\n" + tc.line + "\n"
			if tc.yaml != "" {
				in += "  ---\n  " + tc.yaml + "\n  ...\n"
			}
			f := cases(t, conv(t, in, Options{}))[0].Failure
			if f == nil || f.Message != tc.msg || f.Type != tc.typ {
				t.Errorf("failure: %+v, want message %q type %q", f, tc.msg, tc.typ)
			}
		})
	}
}

func TestRule3Time(t *testing.T) {
	for _, tc := range []struct {
		yaml string
		want junit.CaseTime
	}{
		{"duration_ms: 1500", 1.5},
		{"duration_ms: 0.340575089", 0.000340575089},
		{"duration_ms: '12.5'", 0.0125},
		{"duration_ms: fast", 0},
		{"duration_ms: -5", 0},
		{"duration_ms: .nan", 0},
		{"duration_ms: .inf", 0},
		{"duration_ms: [1]", 0},
		{"other: 1", 0},
	} {
		in := "TAP version 13\n1..1\nok 1 - a\n  ---\n  " + tc.yaml + "\n  ...\n"
		if got := cases(t, conv(t, in, Options{}))[0].Time; got != tc.want {
			t.Errorf("%s: time %v, want %v", tc.yaml, got, tc.want)
		}
	}
}

func TestRule3WeirdYAMLNeverPanics(t *testing.T) {
	in := `TAP version 13
1..3
not ok 1 - a
  ---
  message: {a: [1, 2]}
  exitcode: [1]
  duration_ms: {x: 1}
  severity: 5
  ...
not ok 2 - b
  ---
  - just
  - a list
  ...
not ok 3 - c
  ---
  exitcode: 99999999999999999999
  message: ~
  ...
`
	cs := cases(t, conv(t, in, Options{}))
	for i, c := range cs {
		if c.Failure == nil {
			t.Errorf("case %d should be a failure: %+v", i, c)
		}
	}
}

// The text of <failure> is where JUnit viewers show the details of a failure.
func TestFailureBodyFromComments(t *testing.T) {
	// Plain TAP: the comments are the body, and are not repeated in system-err.
	cs := cases(t, conv(t, "1..1\nnot ok 1 - a\n# Traceback:\n#   File x, line 2\n", Options{}))
	if cs[0].Failure == nil || cs[0].Failure.Body != "Traceback:\n  File x, line 2" || cs[0].SystemErr != "" || cs[0].SystemOut != "" {
		t.Errorf("plain: %+v err %q out %q", cs[0].Failure, cs[0].SystemErr, cs[0].SystemOut)
	}

	// With a YAML block, the block is the body and the comments stay in system-err.
	cs = cases(t, conv(t, "1..1\nnot ok 1 - a\n  ---\n  message: boom\n  ...\n# note\n", Options{}))
	if cs[0].Failure == nil || !strings.Contains(cs[0].Failure.Body, "message: boom") || strings.Contains(cs[0].Failure.Body, "note") || cs[0].SystemErr != "note" {
		t.Errorf("yaml: %+v err %q", cs[0].Failure, cs[0].SystemErr)
	}

	// A crashed test is an error and follows the same rule.
	cs = cases(t, conv(t, "1..1\nnot ok 1 - a\n  ---\n  severity: crashed\n  ...\n# note\n", Options{}))
	if cs[0].Error == nil || !strings.Contains(cs[0].Error.Body, "severity: crashed") || cs[0].SystemErr != "note" {
		t.Errorf("crashed: %+v err %q", cs[0].Error, cs[0].SystemErr)
	}

	// No comments, no body.
	cs = cases(t, conv(t, "1..1\nnot ok 1 - a\n", Options{}))
	if cs[0].Failure == nil || cs[0].Failure.Body != "" {
		t.Errorf("empty: %+v", cs[0].Failure)
	}

	// Comments of passing tests are still in system-out.
	cs = cases(t, conv(t, "1..1\nok 1 - a\n# note\n", Options{}))
	if cs[0].SystemOut != "note" || cs[0].SystemErr != "" {
		t.Errorf("passing: out %q err %q", cs[0].SystemOut, cs[0].SystemErr)
	}
}

func TestRule3Comments(t *testing.T) {
	in := "1..3\nnot ok 1 - a\n# c1\n# c2\nok 2 - b\n# note\nok 3 - c # SKIP why\n# skipped note\n"
	cs := cases(t, conv(t, in, Options{}))
	if cs[0].Failure == nil || cs[0].Failure.Body != "c1\nc2" || cs[0].SystemOut != "" || cs[0].SystemErr != "" {
		t.Errorf("failed test: %+v out %q err %q", cs[0].Failure, cs[0].SystemOut, cs[0].SystemErr)
	}
	if cs[1].SystemOut != "note" || cs[1].SystemErr != "" {
		t.Errorf("passed test: out %q err %q", cs[1].SystemOut, cs[1].SystemErr)
	}
	if cs[2].SystemOut != "skipped note" {
		t.Errorf("skipped test: %q", cs[2].SystemOut)
	}
}

func TestRule3NonDirectiveTrailerIsAComment(t *testing.T) {
	cs := cases(t, conv(t, "1..1\nok 1 regtest.csr # offset=0x10 value=0x20\n", Options{}))
	if cs[0].Name != "1 - regtest.csr" || cs[0].SystemOut != "offset=0x10 value=0x20" {
		t.Errorf("%+v", cs[0])
	}
}

// Rule 4: subtests.

func TestRule4FlattenDropsClosingPoints(t *testing.T) {
	in := "TAP version 13\n# Subtest: parent\n    ok 1 - x\n    not ok 2 - y\n    1..2\nnot ok 1 - parent\n1..1\n"
	r := conv(t, in, Options{})
	cs := cases(t, r)
	if got := names(cs); !eq(got, []string{"1 - x", "2 - y"}) {
		t.Fatalf("cases: %q", got)
	}
	if cs[0].Classname != "s / parent" || cs[1].Failure == nil {
		t.Errorf("%+v", cs)
	}
	if r.Tests != 2 || r.Failures != 1 {
		t.Errorf("totals: %d tests %d failures", r.Tests, r.Failures)
	}
}

func TestRule4FlattenKeepsAFailureThatNoChildExplains(t *testing.T) {
	in := "TAP version 13\n# Subtest: p\n    ok 1 - x\n    1..2\nnot ok 1 - p\n1..1\n"
	cs := cases(t, conv(t, in, Options{}))
	if got := names(cs); !eq(got, []string{"1 - x", "1 - p"}) {
		t.Fatalf("cases: %q", got)
	}
	if cs[1].Failure == nil || cs[1].Classname != "s" {
		t.Errorf("closing point: %+v", cs[1])
	}
}

func TestRule4FlattenKeepsEmptySubtests(t *testing.T) {
	in := "TAP version 13\n# Subtest: e\n    1..0 # SKIP nothing here\nok 1 - e\n# Subtest: f\n    1..0\nok 2 - f # SKIP not today\n1..2\n"
	cs := cases(t, conv(t, in, Options{}))
	if len(cs) != 2 {
		t.Fatalf("cases: %q", names(cs))
	}
	if cs[0].Skipped == nil || cs[0].Skipped.Message != "nothing here" {
		t.Errorf("skipped subtest: %+v", cs[0])
	}
	if cs[1].Skipped == nil || cs[1].Skipped.Message != "not today" {
		t.Errorf("skip directive on the closing point: %+v", cs[1])
	}
}

func TestRule4FlattenNestedClassnamesAndSeparator(t *testing.T) {
	in := "TAP version 13\n# Subtest: a\n    # Subtest: b\n        ok 1 - leaf\n        1..1\n    ok 1 - b\n    1..1\nok 1 - a\n1..1\n"
	if got := cases(t, conv(t, in, Options{}))[0].Classname; got != "s / a / b" {
		t.Errorf("classname: %q", got)
	}
	if got := cases(t, conv(t, in, Options{Separator: "::"}))[0].Classname; got != "s::a::b" {
		t.Errorf("classname with separator: %q", got)
	}
	if got := cases(t, conv(t, in, Options{Classname: "base"}))[0].Classname; got != "base / a / b" {
		t.Errorf("classname with base: %q", got)
	}
}

func TestRule4Suites(t *testing.T) {
	in := "TAP version 13\nok 1 - top\n# Subtest: a\n    ok 1 - x\n    # Subtest: b\n        not ok 1 - deep\n        1..1\n    not ok 2 - b\n    1..2\nnot ok 2 - a\n1..2\n"
	r := conv(t, in, Options{Subtests: Suites})
	var got []string
	for _, s := range r.Suites {
		got = append(got, s.Name+":"+strings.Join(names(s.Testcases), ","))
	}
	want := []string{"s:1 - top", "s / a:1 - x", "s / a / b:1 - deep"}
	if !eq(got, want) {
		t.Fatalf("suites:\n got  %q\n want %q", got, want)
	}
	if r.Suites[1].Testcases[0].Classname != "s / a" {
		t.Errorf("classname in a subtest suite: %q", r.Suites[1].Testcases[0].Classname)
	}
	if r.Tests != 3 || r.Failures != 1 {
		t.Errorf("totals: %d tests %d failures", r.Tests, r.Failures)
	}
}

func TestRule4SuitesWithSeparator(t *testing.T) {
	in := "TAP version 13\n# Subtest: a\n    ok 1 - x\n    1..1\nok 1 - a\n1..1\n"
	r := conv(t, in, Options{Subtests: Suites, Separator: "."})
	if len(r.Suites) != 2 || r.Suites[1].Name != "s.a" {
		t.Errorf("suites: %+v", r.Suites)
	}
}

// Rule 5: bail out.

func TestRule5BailOut(t *testing.T) {
	r := conv(t, "TAP version 13\n1..3\nok 1 - a\nBail out! disk full\nok 2\n", Options{})
	cs := cases(t, r)
	if got := names(cs); !eq(got, []string{"1 - a", "Bail out!"}) {
		t.Fatalf("cases: %q", got)
	}
	e := cs[1].Error
	if e == nil || e.Message != "disk full" || e.Type != "bailout" {
		t.Errorf("error: %+v", e)
	}
	if r.Suites[0].SystemErr != "" {
		t.Errorf("no plan problems after a bail out: %q", r.Suites[0].SystemErr)
	}
	if r.Suites[0].SystemOut != "ok 2" {
		t.Errorf("later lines are kept as output: %q", r.Suites[0].SystemOut)
	}
	if e := cases(t, conv(t, "1..1\nBail out!\n", Options{}))[0].Error; e == nil || e.Message != "Bail out!" {
		t.Errorf("bail out without a reason: %+v", e)
	}
}

// Rule 6: plan problems.

func TestRule6PlanMismatch(t *testing.T) {
	cs := cases(t, conv(t, "1..3\nok 1\nok 2\n", Options{}))
	if len(cs) != 3 || cs[2].Name != "plan" {
		t.Fatalf("cases: %q", names(cs))
	}
	if e := cs[2].Error; e == nil || e.Message != "planned 3 tests, ran 2" || e.Type != "plan" {
		t.Errorf("error: %+v", e)
	}
}

func TestRule6NoPlan(t *testing.T) {
	r := conv(t, "ok 1\n", Options{})
	cs := cases(t, r)
	if len(cs) != 2 || cs[1].Name != "plan" || cs[1].Error.Message != "no plan" {
		t.Fatalf("cases: %+v", cs)
	}
	if r.Suites[0].SystemErr != "" {
		t.Errorf("plan problems must not be repeated in system-err: %q", r.Suites[0].SystemErr)
	}
	if r.Errors != 1 {
		t.Errorf("errors: %d", r.Errors)
	}
}

func TestRule6IsPerStream(t *testing.T) {
	in := "TAP version 13\n1..2\nok 1\nTAP version 13\n1..1\nok 1\n"
	cs := cases(t, conv(t, in, Options{}))
	if len(cs) != 3 || cs[1].Name != "plan" {
		t.Errorf("only the first stream is short: %q", names(cs))
	}
}

func TestRule6SubtestPlanProblems(t *testing.T) {
	in := "TAP version 13\n# Subtest: p\n    ok 1 - x\n    1..2\nok 1 - p\n1..1\n"
	flat := conv(t, in, Options{})
	if got := names(cases(t, flat)); !eq(got, []string{"1 - x"}) {
		t.Errorf("flatten: %q", got)
	}
	if got := flat.Suites[0].SystemErr; got != "line 4: planned 2 tests, ran 1" {
		t.Errorf("flatten system-err: %q", got)
	}
	suites := conv(t, in, Options{Subtests: Suites})
	if got := names(suites.Suites[1].Testcases); !eq(got, []string{"1 - x", "plan"}) {
		t.Errorf("suites mode, subtest suite: %q", got)
	}
}

// Rule 7: skip all.

func TestRule7SkipAll(t *testing.T) {
	r := conv(t, "1..0 # SKIP no database\n", Options{})
	cs := cases(t, r)
	if len(cs) != 1 || cs[0].Name != "s" || cs[0].Skipped == nil || cs[0].Skipped.Message != "no database" {
		t.Fatalf("cases: %+v", cs)
	}
	if r.Suites[0].Skipped != 1 || r.Errors != 0 {
		t.Errorf("suite: %+v", r.Suites[0])
	}
}

// Rules 8 and 9: problems and extra output.

func TestRule8ParserProblemsGoToSystemErr(t *testing.T) {
	r := conv(t, "TAP version 13\n1..3\nok 1\nok 3\nok 3\n", Options{})
	want := "line 4: test number 3 out of order, expected 2\nline 5: test number 3 out of order, expected 4"
	if got := r.Suites[0].SystemErr; got != want {
		t.Errorf("system-err:\n got  %q\n want %q", got, want)
	}
	if r.Failures != 0 || r.Errors != 0 {
		t.Errorf("problems aren't failures: %d %d", r.Failures, r.Errors)
	}
}

func TestRule9CommentsAndExtraGoToSystemOut(t *testing.T) {
	r := conv(t, "TAP version 13\n# hello\nnoise line\n1..1\nok 1\n", Options{})
	if got := r.Suites[0].SystemOut; got != "hello\nnoise line" {
		t.Errorf("system-out: %q", got)
	}
}

// Rule 10: totals.

func TestRule10Totals(t *testing.T) {
	in := "TAP version 13\n1..5\nok 1\n  ---\n  duration_ms: 1000\n  ...\nnot ok 2\n  ---\n  duration_ms: 500\n  ...\nnot ok 3\n  ---\n  exitcode: -1\n  duration_ms: 250\n  ...\nok 4 # SKIP\nok 5\n"
	r := conv(t, in, Options{})
	s := r.Suites[0]
	if s.Tests != 5 || s.Failures != 1 || s.Errors != 1 || s.Skipped != 1 || s.Time != 1.75 {
		t.Errorf("suite: tests=%d failures=%d errors=%d skipped=%d time=%v", s.Tests, s.Failures, s.Errors, s.Skipped, s.Time)
	}
	if r.Tests != 5 || r.Failures != 1 || r.Errors != 1 || r.Time != 1.75 {
		t.Errorf("root: tests=%d failures=%d errors=%d time=%v", r.Tests, r.Failures, r.Errors, r.Time)
	}
}

func TestTotalsAcrossInputs(t *testing.T) {
	a := parse(t, "1..2\nok 1\nnot ok 2\n")
	b := parse(t, "1..1\nok 1\n")
	r := Convert([]Input{{Name: "a", Docs: a}, {Name: "b", Docs: b}}, Options{})
	if len(r.Suites) != 2 || r.Tests != 3 || r.Failures != 1 {
		t.Errorf("%d suites, %d tests, %d failures", len(r.Suites), r.Tests, r.Failures)
	}
}

// Suite attributes.

func TestSuiteAttributes(t *testing.T) {
	ts := time.Date(2026, 1, 2, 3, 4, 5, 0, time.FixedZone("x", 3600))
	r := conv(t, "1..1\nok 1\n", Options{Timestamp: ts, Hostname: "box", Package: "pkg"})
	s := r.Suites[0]
	if s.Timestamp != "2026-01-02T02:04:05Z" || s.Hostname != "box" || s.Package != "pkg" {
		t.Errorf("attributes: %q %q %q", s.Timestamp, s.Hostname, s.Package)
	}
	s = conv(t, "1..1\nok 1\n", Options{}).Suites[0]
	if s.Timestamp != "" || s.Hostname != "" || s.Package != "" {
		t.Errorf("attributes should be empty by default: %+v", s)
	}
}

func TestEmptyInputs(t *testing.T) {
	if r := Convert(nil, Options{}); len(r.Suites) != 0 || r.Tests != 0 {
		t.Errorf("no inputs: %+v", r)
	}
	r := conv(t, "", Options{})
	if len(r.Suites) != 1 || r.Errors != 1 || cases(t, r)[0].Error.Message != "no plan" {
		t.Errorf("empty TAP: %+v", r)
	}
}

func TestEndToEndWriteIsValid(t *testing.T) {
	r := conv(t, failing, Options{})
	var b strings.Builder
	if err := junit.Write(&b, r, junit.WriteOptions{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), `<failure message="boom" type="error">---`) {
		t.Errorf("output:\n%s", b.String())
	}
}
