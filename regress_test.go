// SPDX-License-Identifier: BSD-2-Clause

package tap2junit

import (
	"bytes"
	"os"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/ricardobranco777/tap2junit/convert"
	"github.com/ricardobranco777/tap2junit/junit"
	"github.com/ricardobranco777/tap2junit/tap"
)

// These tests check the expected results listed in the "nodejs/tap2junit bugs that don't
// happen here" table in docs/COMPATIBILITY.md against the regress_* fixtures, so they
// don't depend on the golden files being right.

func convertFixture(t *testing.T, path string, opts convert.Options) *junit.Testsuites {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	docs, err := tap.Parse(f)
	if err != nil {
		t.Fatal(err)
	}
	return convert.Convert([]convert.Input{{Name: "x", Docs: docs}}, opts)
}

func allCases(r *junit.Testsuites) []junit.Testcase {
	var out []junit.Testcase
	for _, s := range r.Suites {
		out = append(out, s.Testcases...)
	}
	return out
}

// upstream issue #50: nested `node --test` output made the Python tool abort.
func TestRegressNestedNumbering(t *testing.T) {
	r := convertFixture(t, "testdata/regress_nested_numbering.tap", convert.Options{})
	if r.Tests != 4 || r.Failures != 0 || r.Errors != 0 {
		t.Errorf("tests=%d failures=%d errors=%d, want 4 0 0", r.Tests, r.Failures, r.Errors)
	}
	if r.Suites[0].SystemErr != "" {
		t.Errorf("no problems expected: %q", r.Suites[0].SystemErr)
	}
	byName := map[string]string{}
	for _, c := range allCases(r) {
		byName[c.Name] = c.Classname
	}
	if got := byName["2 - fileSize is too large"]; got != "x / Main Validation Tests / fileSize checks" {
		t.Errorf("3 levels deep: classname %q", got)
	}
}

// upstream issue #64: trailing spaces in names, and comments written as a Python list.
func TestRegressTrailingSpace(t *testing.T) {
	r := convertFixture(t, "testdata/regress_trailing_space.tap", convert.Options{})
	cs := allCases(r)
	if len(cs) != 3 {
		t.Fatalf("%d testcases", len(cs))
	}
	for _, c := range cs {
		if c.Name != strings.TrimSpace(c.Name) || c.Classname != strings.TrimSpace(c.Classname) {
			t.Errorf("name %q or classname %q has surrounding spaces", c.Name, c.Classname)
		}
		for _, s := range []string{c.SystemOut, c.SystemErr} {
			if strings.Contains(s, "['") || strings.Contains(s, "']") {
				t.Errorf("comments look like a list: %q", s)
			}
		}
	}
	// The comments of a failing test without a YAML block are the failure body.
	if cs[2].Failure == nil || cs[2].Failure.Body != "comment\noffset=0x00010090 initial_value=0x00000000 read_value=0xdeadbeef" {
		t.Errorf("failure of the failing test: %+v", cs[2].Failure)
	}
	if cs[2].SystemErr != "" {
		t.Errorf("system-err of the failing test: %q", cs[2].SystemErr)
	}
	if cs[1].Skipped == nil || !strings.HasPrefix(cs[1].Skipped.Message, "offset=") {
		t.Errorf("skip: %+v", cs[1].Skipped)
	}
}

// upstream issue #65: "- " and a leading "/" leaked into the classname.
func TestRegressClassnamePath(t *testing.T) {
	r := convertFixture(t, "testdata/regress_classname_path.tap", convert.Options{ClassnameFromPath: true})
	for _, c := range allCases(r) {
		if strings.ContainsAny(c.Classname[:1], "-/.") || strings.Contains(c.Classname, "/") || strings.Contains(c.Classname, " ") {
			t.Errorf("classname %q", c.Classname)
		}
	}
	cs := allCases(r)
	if cs[0].Name != ".eslintrc.js" || cs[0].Classname != "usr.home.iojs.build.workspace.node-test-linter" {
		t.Errorf("%q %q", cs[0].Name, cs[0].Classname)
	}
}

// upstream issue #3: don't assume anything about the YAML.
func TestRegressYAMLTypes(t *testing.T) {
	cs := allCases(convertFixture(t, "testdata/regress_yaml_types.tap", convert.Options{}))
	if len(cs) != 5 {
		t.Fatalf("%d testcases", len(cs))
	}
	if cs[0].Failure == nil || cs[0].Failure.Message != "message is a map" {
		t.Errorf("message as a map: %+v", cs[0].Failure)
	}
	if cs[1].Failure == nil || cs[1].Error != nil {
		t.Errorf("exitcode \"1\" is a failure, not a crash: %+v", cs[1])
	}
	if cs[2].Time != 0.0125 {
		t.Errorf("duration as a string: %v", cs[2].Time)
	}
	if cs[3].Time != 0 {
		t.Errorf("duration that isn't a number: %v", cs[3].Time)
	}
	if f := cs[4].Failure; f == nil || f.Message != "still reported" || f.Type != "fail" {
		t.Errorf("severity as a list: %+v", f)
	}
}

// upstream PR #66: trailing whitespace and a missing final newline made phantom failures.
func TestRegressTrailingWhitespace(t *testing.T) {
	r := convertFixture(t, "testdata/regress_trailing_ws.tap", convert.Options{})
	if r.Tests != 3 || r.Failures != 0 || r.Errors != 0 || r.Suites[0].SystemErr != "" {
		t.Errorf("tests=%d failures=%d errors=%d stderr=%q", r.Tests, r.Failures, r.Errors, r.Suites[0].SystemErr)
	}
	for _, c := range allCases(r) {
		if strings.Contains(c.Name, "None") {
			t.Errorf("phantom name %q", c.Name)
		}
	}
}

// upstream issue #48 and PR #54: TAP-looking lines inside a YAML stack are content, and
// the stack must reach the failure body.
func TestRegressTAPInYAML(t *testing.T) {
	r := convertFixture(t, "testdata/regress_tap_in_yaml.tap", convert.Options{})
	if r.Tests != 4 || r.Failures != 0 || r.Errors != 0 {
		t.Errorf("tests=%d failures=%d errors=%d, want exactly 4 tests", r.Tests, r.Failures, r.Errors)
	}
	for _, c := range allCases(r) {
		if c.Name == "plan" || strings.Contains(c.Name, "None") {
			t.Errorf("phantom testcase %q", c.Name)
		}
	}
	r = convertFixture(t, "testdata/regress_tap_in_yaml.tap", convert.Options{TodoAsFailure: true})
	f := allCases(r)[2].Failure
	if f == nil {
		t.Fatal("the TODO test should fail with -todo-failure")
	}
	for _, want := range []string{"stack: |-", "  TAP version 13\n", "ECONNRESET", "Debugger attached."} {
		if !strings.Contains(f.Body, want) {
			t.Errorf("failure body lacks %q:\n%s", want, f.Body)
		}
	}
}

func TestRegressCrashedKeepsStack(t *testing.T) {
	r := convertFixture(t, "testdata/node_ci.tap", convert.Options{ClassnameFromPath: true})
	for _, c := range allCases(r) {
		for _, res := range []*junit.Result{c.Failure, c.Error} {
			if res != nil && !strings.Contains(res.Body, "stack: |-") {
				t.Errorf("%s: body lacks the stack:\n%s", c.Name, res.Body)
			}
		}
	}
}

// upstream issue #28 and PR #45: non-ASCII output crashed the tool under a C locale.
func TestRegressUTF8(t *testing.T) {
	t.Setenv("LANG", "C")
	t.Setenv("LC_ALL", "C")
	var buf bytes.Buffer
	in, err := os.ReadFile("testdata/regress_utf8.tap")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ConvertStream(bytes.NewReader(in), &buf, convert.Options{}, junit.WriteOptions{}); err != nil {
		t.Fatal(err)
	}
	out := buf.Bytes()
	if !utf8.Valid(out) {
		t.Fatal("output is not valid UTF-8")
	}
	if !bytes.Contains(out, []byte("Ádám")) || bytes.IndexByte(out, 0xc1) >= 0 {
		t.Errorf("valid text must be kept and the stray byte replaced:\n%s", out)
	}
}

// upstream issue #62: times must be formatted the same everywhere.
func TestTimeAttributesHaveFixedDecimals(t *testing.T) {
	suiteTime := regexp.MustCompile(`<testsuites? [^>]*\btime="([0-9]+\.[0-9]+)"`)
	caseTime := regexp.MustCompile(`<testcase [^>]*\btime="([0-9]+\.[0-9]+)"`)
	for _, c := range goldenCases(t) {
		data, err := os.ReadFile(c.out)
		if err != nil {
			t.Skip("no golden file yet")
		}
		for _, m := range suiteTime.FindAllSubmatch(data, -1) {
			if d := bytes.IndexByte(m[1], '.'); len(m[1])-d-1 != 3 {
				t.Errorf("%s: suite time %q should have 3 decimals", c.out, m[1])
			}
		}
		for _, m := range caseTime.FindAllSubmatch(data, -1) {
			if d := bytes.IndexByte(m[1], '.'); len(m[1])-d-1 != 6 {
				t.Errorf("%s: testcase time %q should have 6 decimals", c.out, m[1])
			}
		}
	}
}

// FuzzConvert checks that converting any input never panics and always produces XML
// that is valid UTF-8 and reads back.
func FuzzConvert(f *testing.F) {
	for _, pattern := range []string{"testdata/*.tap", "testdata/upstream/*.tap"} {
		files, _ := filepathGlob(pattern)
		for _, name := range files {
			if b, err := os.ReadFile(name); err == nil {
				f.Add(byte(0), b)
				f.Add(byte(0xff), b)
			}
		}
	}
	f.Add(byte(3), []byte("TAP version 13\n# Subtest: a\n    not ok 1\n    1..1\nnot ok 1 - a\n1..1\n"))
	f.Fuzz(func(t *testing.T, flags byte, data []byte) {
		opts := convert.Options{
			ClassnameFromPath: flags&1 != 0,
			TodoAsFailure:     flags&2 != 0,
		}
		if flags&4 != 0 {
			opts.Subtests = convert.Suites
		}
		wopts := junit.WriteOptions{Compact: flags&8 != 0}
		if flags&16 != 0 && opts.Subtests == convert.Flatten {
			wopts.Root = junit.RootTestsuite
		}
		var buf bytes.Buffer
		sum, err := ConvertStream(bytes.NewReader(data), &buf, opts, wopts)
		if err != nil {
			t.Fatalf("ConvertStream: %v", err)
		}
		if !utf8.Valid(buf.Bytes()) {
			t.Fatal("output is not valid UTF-8")
		}
		var back junit.Testsuites
		if wopts.Root == junit.RootTestsuite {
			var ts junit.Testsuite
			if err := xmlUnmarshal(buf.Bytes(), &ts); err != nil {
				t.Fatalf("output doesn't parse: %v\n%s", err, buf.String())
			}
			return
		}
		if err := xmlUnmarshal(buf.Bytes(), &back); err != nil {
			t.Fatalf("output doesn't parse: %v\n%s", err, buf.String())
		}
		cases := 0
		for _, s := range back.Suites {
			cases += len(s.Testcases)
		}
		if back.Tests != cases || sum.Tests != cases {
			t.Fatalf("tests attribute %d, summary %d, testcases %d", back.Tests, sum.Tests, cases)
		}
	})
}
