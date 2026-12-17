// SPDX-License-Identifier: BSD-2-Clause

package tap

import (
	"errors"
	"strings"
	"testing"
	"testing/iotest"
)

// TestParseTable checks the shape of the parsed tests (see dump) and the problems.
func TestParseTable(t *testing.T) {
	tests := []struct {
		name  string
		in    string
		want  string
		kinds []string
	}{
		{"basic v13", "TAP version 13\n1..2\nok 1 - a\nnot ok 2 - b\n", "+1 a; -2 b", nil},
		{"tap12 without version", "1..1\nok 1 a\n", "+1 a", nil},
		{"skip prefix of the word", "1..2\nok 1 - a # skipped because slow\nnot ok 2 - b # Todo: fix\n",
			"+1 a #SKIP(because slow); -2 b #TODO(fix)", nil},
		{"directive any case", "1..2\nok 1 # SKIP\nok 2 # todo later\n", "+1 #SKIP(); +2 #TODO(later)", nil},
		{"escapes in description and reason", `1..1` + "\n" + `ok 1 - a \# b \\ c # skip why \# not` + "\n",
			`+1 a # b \ c #SKIP(why # not)`, nil},
		{"no numbers", "ok - first\nok second\nnot ok\n", "+1 first; +2 second; -3", []string{MsgNoPlan}},
		{"plan at the end", "ok 1\nok 2\n1..2\n", "+1; +2", nil},
		{"plan starts at 5", "5..6\nok 1\nok 2\n", "+1; +2", []string{MsgPlanStart, MsgPlanCount}},
		{"plan count mismatch", "1..3\nok 1\nok 2\n", "+1; +2", []string{MsgPlanCount}},
		{"two plans", "1..1\nok 1\n1..1\n", "+1", []string{MsgMultiplePlans}},
		{"numbers out of order", "1..3\nok 1\nok 3\nok 3\n", "+1; +3; +3", []string{MsgTestNumber, MsgTestNumber}},
		{"skip all", "1..0 # SKIP no database\n", "", nil},
		{"unknown version 12", "TAP version 12\n1..1\nok 1\n", "+1", []string{MsgBadVersion}},
		{"unknown version 15", "TAP version 15\n1..1\nok 1\n", "+1", []string{MsgBadVersion}},
		{"unknown version abc", "TAP version abc\n1..1\nok 1\n", "+1", []string{MsgBadVersion}},
		{"version inside subtest", "TAP version 13\n1..1\n    TAP version 13\nok 1 - a\n", "+1 a", []string{MsgVersionInSubtest}},
		{"CRLF", "TAP version 13\r\n1..1\r\nok 1 - a\r\n", "+1 a", nil},
		{"no final newline", "1..3\nok 1 Hello\nok 2 \nok 3 Hello", "+1 Hello; +2; +3 Hello", nil},
		{"trailing spaces before directive", "1..1\nok 1 - desc   # SKIP  why  \n", "+1 desc #SKIP(why)", nil},
		{"BOM", "\ufeff1..1\nok 1 - a\n", "+1 a", nil},
		{"all indented", "    TAP version 13\n    1..1\n    ok 1 - a\n", "+1 a", nil},
		{"empty", "", "", []string{MsgNoPlan}},
		{"only noise", "hello\nworld\n", "", []string{MsgNoPlan}},

		// Subtests, three header placements.
		{"subtests: header at child level",
			"TAP version 14\nok 1 - first\n    # Subtest: foo\n    ok 1 - x\n        # Subtest: deep\n        ok 1 - y\n        1..1\n    ok 2 - deep\n    1..2\nok 2 - foo\n1..2\n",
			"+1 first; +2 foo [foo: +1 x; +2 deep [deep: +1 y]]", nil},
		{"subtests: header at parent level",
			"TAP version 13\n# Subtest: foo\n    ok 1 - x\n    # Subtest: deep\n        ok 1 - y\n        1..1\n    ok 2 - deep\n    1..2\nok 1 - foo\n1..1\n",
			"+1 foo [foo: +1 x; +2 deep [deep: +1 y]]", nil},
		{"subtests: no header",
			"TAP version 13\n    ok 1 - x\n        ok 1 - y\n        1..1\n    ok 2 - deep\n    1..2\nok 1 - foo\n1..1\n",
			"+1 foo [foo: +1 x; +2 deep [deep: +1 y]]", nil},
		{"subtests: header names the subtest, not the closing point",
			"TAP version 13\n# Subtest: Long name\n    ok 1 - x\n    1..1\nok 1 - short\n1..1\n",
			"+1 short [Long name: +1 x]", nil},
		{"subtests: tab indentation", "TAP version 13\n\tok 1 - x\n\t1..1\nok 1 - sub\n1..1\n", "+1 sub [sub: +1 x]", nil},
		{"leaf headers don't make subtests", "TAP version 13\n# Subtest: a\nok 1 - a\n# Subtest: b\nok 2\n1..2\n", "+1 a; +2 b", nil},
		{"numbering is per level",
			"TAP version 13\nok 1 - a\nok 2 - b\n    ok 1 - x\n    ok 2 - y\n    1..2\nok 3 - sub\n1..3\n",
			"+1 a; +2 b; +3 sub [sub: +1 x; +2 y]", nil},
		{"subtest with its own plan problem",
			"TAP version 13\n    ok 1 - x\n    1..2\nok 1 - sub\n1..1\n", "+1 sub [sub: +1 x]", nil},
		{"subtest never closed", "TAP version 13\n    ok 1 - x\n", "-1 [: +1 x]", []string{MsgSubtestUnclosed, MsgNoPlan}},

		// Bail out and noise.
		{"bail out lower case", "1..3\nok 1\nbail out! disk full\nok 2\n", "+1", nil},
		{"bail out upper case", "1..3\nok 1\nBAIL OUT!\nok 2\n", "+1", nil},
		{"bail out inside yaml is content", "TAP version 13\n1..1\nnot ok 1 - a\n  ---\n  stack: |\n    Bail out!\n  ...\n", "-1 a", nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			docs := parseString(t, tc.in)
			if len(docs) != 1 {
				t.Fatalf("got %d documents, want 1", len(docs))
			}
			d := docs[0]
			if got := dump(d); got != tc.want {
				t.Errorf("tests:\n got  %q\n want %q", got, tc.want)
			}
			if got := kinds(d); !equalStrings(got, tc.kinds) {
				t.Errorf("problem kinds: got %q, want %q (%v)", got, tc.kinds, d.Problems)
			}
		})
	}
}

func TestSubtestPlanProblemIsOnTheSubtest(t *testing.T) {
	d := parseString(t, "TAP version 13\n    ok 1 - x\n    1..2\nok 1 - sub\n1..1\n")[0]
	if len(d.Problems) != 0 {
		t.Errorf("root problems: %v", d.Problems)
	}
	sub := d.Tests[0].Subtest
	if got := kinds(sub); !equalStrings(got, []string{MsgPlanCount}) {
		t.Errorf("subtest problems: %v", sub.Problems)
	}
}

func TestVersionFields(t *testing.T) {
	for _, tc := range []struct {
		in         string
		version    int
		versionRaw string
	}{
		{"1..0\n", 12, ""},
		{"TAP version 13\n1..0\n", 13, "13"},
		{"TAP version 14\n1..0\n", 14, "14"},
		{"TAP version 12\n1..0\n", 14, "12"},
		{"TAP version xyz\n1..0\n", 14, "xyz"},
	} {
		d := parseString(t, tc.in)[0]
		if d.Version != tc.version || d.VersionRaw != tc.versionRaw {
			t.Errorf("%q: version %d raw %q, want %d %q", tc.in, d.Version, d.VersionRaw, tc.version, tc.versionRaw)
		}
	}
}

func TestPlanFields(t *testing.T) {
	d := parseString(t, "1..0 # SKIP no database\n")[0]
	if d.Plan == nil || !d.Plan.SkipAll || d.Plan.Reason != "no database" || d.Plan.End != 0 || d.Plan.Start != 1 {
		t.Errorf("plan: %+v", d.Plan)
	}
	d = parseString(t, "1..4 # why not\nok 1\n")[0]
	if d.Plan == nil || d.Plan.SkipAll || d.Plan.Reason != "why not" || d.Plan.End != 4 {
		t.Errorf("plan: %+v", d.Plan)
	}
	d = parseString(t, "ok 1\n1..1\n")[0]
	if d.Plan == nil || d.Plan.Line != 2 {
		t.Errorf("plan at the end: %+v", d.Plan)
	}
}

func TestBailOut(t *testing.T) {
	d := parseString(t, "TAP version 13\n1..5\nok 1\nBail out! Fatal condition\nok 2\nnoise\n")[0]
	if d.BailOut == nil || d.BailOut.Reason != "Fatal condition" || d.BailOut.Line != 4 {
		t.Fatalf("bail out: %+v", d.BailOut)
	}
	if got := dump(d); got != "+1" {
		t.Errorf("tests: %q", got)
	}
	if want := []string{"ok 2", "noise"}; !equalStrings(d.Extra, want) {
		t.Errorf("extra: %q, want %q", d.Extra, want)
	}
	if len(d.Problems) != 0 {
		t.Errorf("a bailed-out stream gets no plan problems: %v", d.Problems)
	}
}

func TestBailOutInsideSubtestStopsEverything(t *testing.T) {
	d := parseString(t, "TAP version 13\n    ok 1 - x\n    Bail out! boom\n    ok 2 - y\nok 1 - sub\n")[0]
	if d.BailOut == nil || d.BailOut.Reason != "boom" {
		t.Fatalf("root should know about the bail out: %+v", d.BailOut)
	}
}

func TestVersionAfterBailOutStartsNewStream(t *testing.T) {
	docs := parseString(t, "TAP version 13\n1..2\nok 1\nBail out!\nTAP version 13\n1..1\nok 1 - next\n")
	if len(docs) != 2 {
		t.Fatalf("got %d documents, want 2", len(docs))
	}
	if docs[0].BailOut == nil || docs[1].BailOut != nil {
		t.Errorf("bail out belongs to the first stream only")
	}
	if got := dump(docs[1]); got != "+1 next" {
		t.Errorf("second stream: %q", got)
	}
}

func TestConcatenatedStreams(t *testing.T) {
	in := "TAP version 13\n1..1\nok 1 - a\nTAP version 13\n1..2\nok 1 - b\nnot ok 2 - c\nTAP version 13\n1..1\nok 1 - d\n"
	docs := parseString(t, in)
	want := []string{"+1 a", "+1 b; -2 c", "+1 d"}
	if len(docs) != len(want) {
		t.Fatalf("got %d documents, want %d", len(docs), len(want))
	}
	for i, d := range docs {
		if got := dump(d); got != want[i] {
			t.Errorf("stream %d: %q, want %q", i, got, want[i])
		}
		if len(d.Problems) != 0 {
			t.Errorf("stream %d problems: %v", i, d.Problems)
		}
	}
	two := parseString(t, "TAP version 13\n1..1\nok 1\nTAP version 13\n1..1\nok 1\n")
	if len(two) != 2 {
		t.Errorf("two streams: got %d", len(two))
	}
}

func TestNoiseBeforeVersionIsNotAStream(t *testing.T) {
	docs := parseString(t, "starting tests...\nTAP version 13\n1..1\nok 1 - a\n")
	if len(docs) != 1 {
		t.Fatalf("got %d documents, want 1", len(docs))
	}
	if want := []string{"starting tests..."}; !equalStrings(docs[0].Extra, want) {
		t.Errorf("extra: %q", docs[0].Extra)
	}
}

func TestExtraLinesAreKeptInOrder(t *testing.T) {
	d := parseString(t, "TAP version 13\nhello world\n1..1\nok 1 - a\nmore noise\n    indented noise\n")[0]
	want := []string{"hello world", "more noise", "    indented noise"}
	if !equalStrings(d.Extra, want) {
		t.Errorf("extra: %q, want %q", d.Extra, want)
	}
	if len(d.Problems) != 0 {
		t.Errorf("problems: %v", d.Problems)
	}
}

func TestComments(t *testing.T) {
	d := parseString(t, "1..2\n# before\nok 1 - a\n# after a\n#   indented\nok 2 - b\n# after b\n")[0]
	if want := []string{"before"}; !equalStrings(d.Comments, want) {
		t.Errorf("doc comments: %q", d.Comments)
	}
	if want := []string{"after a", "  indented"}; !equalStrings(d.Tests[0].Comments, want) {
		t.Errorf("comments of test 1: %q", d.Tests[0].Comments)
	}
	if want := []string{"after b"}; !equalStrings(d.Tests[1].Comments, want) {
		t.Errorf("comments of test 2: %q", d.Tests[1].Comments)
	}
}

func TestCommentsAfterTrailingPlanBelongToTheDocument(t *testing.T) {
	d := parseString(t, "ok 1 - a\n# note\n1..1\n# tests 1\n# pass 1\n")[0]
	if want := []string{"note"}; !equalStrings(d.Tests[0].Comments, want) {
		t.Errorf("test comments: %q", d.Tests[0].Comments)
	}
	if want := []string{"tests 1", "pass 1"}; !equalStrings(d.Comments, want) {
		t.Errorf("doc comments: %q", d.Comments)
	}
}

func TestNonDirectiveTrailerBecomesAComment(t *testing.T) {
	d := parseString(t, "1..2\nok 1 foo # some note\nok 2 regtest.csr # offset=0x10 value=0x20\n")[0]
	if got := dump(d); got != "+1 foo; +2 regtest.csr" {
		t.Errorf("tests: %q", got)
	}
	if want := []string{"some note"}; !equalStrings(d.Tests[0].Comments, want) {
		t.Errorf("comments: %q", d.Tests[0].Comments)
	}
	if want := []string{"offset=0x10 value=0x20"}; !equalStrings(d.Tests[1].Comments, want) {
		t.Errorf("comments: %q", d.Tests[1].Comments)
	}
}

func TestPragmas(t *testing.T) {
	d := parseString(t, "TAP version 14\npragma +strict\npragma -foo,+bar\n1..0\n")[0]
	want := map[string]bool{"strict": true, "foo": false, "bar": true}
	if len(d.Pragmas) != len(want) {
		t.Fatalf("pragmas: %v", d.Pragmas)
	}
	for k, v := range want {
		if got, ok := d.Pragmas[k]; !ok || got != v {
			t.Errorf("pragma %s: %v", k, d.Pragmas)
		}
	}
	d = parseString(t, "pragma\npragma strict\n1..0\n")[0]
	if len(d.Pragmas) != 0 || len(d.Extra) != 2 {
		t.Errorf("malformed pragmas are extra lines: %v %q", d.Pragmas, d.Extra)
	}
}

func TestLineNumbers(t *testing.T) {
	d := parseString(t, "TAP version 13\n\n1..2\nok 1\n# c\nnot ok 2\n")[0]
	if d.Tests[0].Line != 4 || d.Tests[1].Line != 6 || d.Plan.Line != 3 {
		t.Errorf("lines: %d %d %d", d.Tests[0].Line, d.Tests[1].Line, d.Plan.Line)
	}
}

func TestSubtestNames(t *testing.T) {
	d := parseString(t, "TAP version 13\n# Subtest\n    ok 1 - x\n    1..1\nok 1 - closing\n1..1\n")[0]
	if got := d.Tests[0].Subtest.Name; got != "closing" {
		t.Errorf("a nameless header falls back to the closing description, got %q", got)
	}
}

func TestLongLines(t *testing.T) {
	long := strings.Repeat("x", 20<<20)
	d := parseString(t, "1..1\nok 1 - "+long+"\n")[0]
	if len(d.Tests) != 1 || len(d.Tests[0].Description) != len(long) {
		t.Fatalf("long line was not parsed")
	}
}

func TestReadError(t *testing.T) {
	boom := errors.New("boom")
	_, err := Parse(iotest.ErrReader(boom))
	if !errors.Is(err, boom) {
		t.Errorf("err = %v, want %v", err, boom)
	}
	_, err = Parse(iotest.TimeoutReader(strings.NewReader("1..1\nok 1\n")))
	if err == nil {
		t.Error("expected the timeout error")
	}
}

func TestOneByteReader(t *testing.T) {
	in := "TAP version 13\n1..2\nok 1 - a\nnot ok 2 - b\n  ---\n  message: m\n  ...\n"
	docs, err := Parse(iotest.OneByteReader(strings.NewReader(in)))
	if err != nil || len(docs) != 1 || dump(docs[0]) != "+1 a; -2 b" {
		t.Fatalf("docs=%v err=%v", docs, err)
	}
}
