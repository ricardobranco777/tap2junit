// SPDX-License-Identifier: BSD-2-Clause

package tap2junit

import (
	"bytes"
	"encoding/xml"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/ricardobranco777/tap2junit/convert"
	"github.com/ricardobranco777/tap2junit/junit"
	"github.com/ricardobranco777/tap2junit/tap"
)

var update = flag.Bool("update", false, "rewrite the golden .xml files in testdata/")

const schema = "testdata/schema/junit-10.xsd"

// goldenCase is one fixture converted with one set of options.
type goldenCase struct {
	name  string // for t.Run
	input string // path of the .tap file
	suite string // suite name: the fixture name
	out   string // path of the golden .xml file
	opts  convert.Options
	wopts junit.WriteOptions
}

// Fixtures that need non-default options for their main golden file.
var fixtureOptions = map[string]convert.Options{
	"node_ci":                {ClassnameFromPath: true},
	"regress_classname_path": {ClassnameFromPath: true},
	"upstream/test":          {ClassnameFromPath: true},
}

// Extra golden files for other options, named <fixture>.<variant>.xml.
var variants = []struct {
	fixture, variant string
	opts             convert.Options
	wopts            junit.WriteOptions
}{
	{"basic", "compact", convert.Options{}, junit.WriteOptions{Compact: true}},
	{"basic", "root-testsuite", convert.Options{}, junit.WriteOptions{Root: junit.RootTestsuite}},
	{"basic", "attrs", convert.Options{
		SuiteName: "custom", Classname: "my.class", Package: "pkg", Hostname: "box",
		Timestamp: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
	}, junit.WriteOptions{}},
	{"directives", "todo-failure", convert.Options{TodoAsFailure: true}, junit.WriteOptions{}},
	{"subtests14", "suites", convert.Options{Subtests: convert.Suites}, junit.WriteOptions{}},
	{"node_test", "suites", convert.Options{Subtests: convert.Suites, Separator: " > "}, junit.WriteOptions{}},
	{"upstream/test-nested", "suites", convert.Options{Subtests: convert.Suites}, junit.WriteOptions{}},
	{"regress_nested_numbering", "suites", convert.Options{Subtests: convert.Suites}, junit.WriteOptions{}},
	{"regress_tap_in_yaml", "todo-failure", convert.Options{TodoAsFailure: true}, junit.WriteOptions{}},
}

func goldenCases(t testing.TB) []goldenCase {
	t.Helper()
	var cases []goldenCase
	for _, dir := range []string{"testdata", "testdata/upstream"} {
		files, err := filepath.Glob(filepath.Join(dir, "*.tap"))
		if err != nil || len(files) == 0 {
			t.Fatalf("no fixtures in %s (%v)", dir, err)
		}
		for _, f := range files {
			base := strings.TrimSuffix(filepath.Base(f), ".tap")
			key := base
			if strings.HasSuffix(dir, "upstream") {
				key = "upstream/" + base
			}
			cases = append(cases, goldenCase{
				name: key, input: f, suite: base,
				out:  strings.TrimSuffix(f, ".tap") + ".xml",
				opts: fixtureOptions[key],
			})
		}
	}
	for _, v := range variants {
		input := filepath.Join("testdata", v.fixture+".tap")
		cases = append(cases, goldenCase{
			name: v.fixture + "." + v.variant, input: input, suite: filepath.Base(v.fixture),
			out:  strings.TrimSuffix(input, ".tap") + "." + v.variant + ".xml",
			opts: v.opts, wopts: v.wopts,
		})
	}
	return cases
}

// run converts the fixture the way the CLI does.
func (c goldenCase) run(t testing.TB) (string, *junit.Testsuites) {
	t.Helper()
	f, err := os.Open(c.input)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	docs, err := tap.Parse(f)
	if err != nil {
		t.Fatal(err)
	}
	report := convert.Convert([]convert.Input{{Name: c.suite, Docs: docs}}, c.opts)
	var buf bytes.Buffer
	if err := junit.Write(&buf, report, c.wopts); err != nil {
		t.Fatal(err)
	}
	return buf.String(), report
}

func firstDiff(got, want string) string {
	g, w := strings.Split(got, "\n"), strings.Split(want, "\n")
	for i := 0; i < len(g) || i < len(w); i++ {
		var gl, wl string
		if i < len(g) {
			gl = g[i]
		}
		if i < len(w) {
			wl = w[i]
		}
		if gl != wl {
			return fmt.Sprintf("line %d:\n got  %q\n want %q", i+1, gl, wl)
		}
	}
	return "no difference"
}

func TestGolden(t *testing.T) {
	for _, c := range goldenCases(t) {
		t.Run(c.name, func(t *testing.T) {
			got, _ := c.run(t)
			if *update {
				if err := os.WriteFile(c.out, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(c.out)
			if err != nil {
				t.Fatalf("%v (run `go test -update` to create it)", err)
			}
			if got != string(want) {
				t.Errorf("%s differs from the golden file; run `go test -update` and review the diff.\n%s", c.out, firstDiff(got, string(want)))
			}
		})
	}
}

// Every golden file must read back with xml.Unmarshal, and its counts must agree with
// its testcases.
func TestGoldenParsesBack(t *testing.T) {
	for _, c := range goldenCases(t) {
		t.Run(c.name, func(t *testing.T) {
			data, err := os.ReadFile(c.out)
			if err != nil {
				t.Skip("no golden file yet")
			}
			if !utf8.Valid(data) {
				t.Fatal("golden file isn't valid UTF-8")
			}
			var back junit.Testsuites
			if c.wopts.Root == junit.RootTestsuite {
				var ts junit.Testsuite
				if err := xml.Unmarshal(data, &ts); err != nil {
					t.Fatal(err)
				}
				back = junit.Testsuites{Suites: []junit.Testsuite{ts}}
			} else if err := xml.Unmarshal(data, &back); err != nil {
				t.Fatal(err)
			}
			if len(back.Suites) == 0 {
				t.Fatal("no suites")
			}
			recount := back
			recount.Suites = append([]junit.Testsuite(nil), back.Suites...)
			recount.Recount()
			for i, ts := range back.Suites {
				r := recount.Suites[i]
				if ts.Tests != r.Tests || ts.Failures != r.Failures || ts.Errors != r.Errors || ts.Skipped != r.Skipped {
					t.Errorf("suite %q: attributes %d/%d/%d/%d disagree with its testcases %d/%d/%d/%d", ts.Name,
						ts.Tests, ts.Failures, ts.Errors, ts.Skipped, r.Tests, r.Failures, r.Errors, r.Skipped)
				}
			}
			if c.wopts.Root != junit.RootTestsuite && (back.Tests != recount.Tests || back.Failures != recount.Failures || back.Errors != recount.Errors) {
				t.Errorf("root counts %d/%d/%d disagree with %d/%d/%d", back.Tests, back.Failures, back.Errors, recount.Tests, recount.Failures, recount.Errors)
			}
		})
	}
}

// xmllint returns the path of xmllint. A missing xmllint skips the test, unless
// TAP2JUNIT_REQUIRE_XMLLINT=1 (set in CI), which makes it fail so that the schema
// check can't silently stop running.
func xmllint(t *testing.T) string {
	t.Helper()
	path, err := exec.LookPath("xmllint")
	if err != nil {
		if os.Getenv("TAP2JUNIT_REQUIRE_XMLLINT") == "1" {
			t.Fatal("xmllint is required (TAP2JUNIT_REQUIRE_XMLLINT=1) but isn't installed")
		}
		t.Skip("xmllint is not installed")
	}
	return path
}

func TestGoldenValidatesAgainstSchema(t *testing.T) {
	lint := xmllint(t)
	for _, c := range goldenCases(t) {
		t.Run(c.name, func(t *testing.T) {
			if _, err := os.Stat(c.out); err != nil {
				t.Skip("no golden file yet")
			}
			if out, err := exec.Command(lint, "--noout", "--schema", schema, c.out).CombinedOutput(); err != nil {
				t.Errorf("%s doesn't validate: %v\n%s", c.out, err, out)
			}
		})
	}
}

// The root-testsuite and compact forms of `basic` are golden files too (see variants);
// this also checks freshly generated output, so a stale golden file can't hide a problem.
func TestFreshOutputValidatesAgainstSchema(t *testing.T) {
	lint := xmllint(t)
	dir := t.TempDir()
	for _, c := range goldenCases(t) {
		t.Run(c.name, func(t *testing.T) {
			got, _ := c.run(t)
			path := filepath.Join(dir, strings.ReplaceAll(c.name, "/", "_")+".xml")
			if err := os.WriteFile(path, []byte(got), 0o600); err != nil {
				t.Fatal(err)
			}
			if out, err := exec.Command(lint, "--noout", "--schema", schema, path).CombinedOutput(); err != nil {
				t.Errorf("doesn't validate: %v\n%s", err, out)
			}
		})
	}
}

func TestConvertStream(t *testing.T) {
	in, err := os.ReadFile("testdata/basic.tap")
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	sum, err := ConvertStream(bytes.NewReader(in), &buf, convert.Options{SuiteName: "basic"}, junit.WriteOptions{})
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("testdata/basic.xml")
	if err != nil {
		t.Fatal(err)
	}
	if buf.String() != string(want) {
		t.Errorf("ConvertStream output differs from testdata/basic.xml:\n%s", firstDiff(buf.String(), string(want)))
	}
	if sum != (Summary{Tests: 6, Failures: 2}) || sum.OK() {
		t.Errorf("summary: %+v", sum)
	}
	buf.Reset()
	sum, err = ConvertStream(strings.NewReader("1..1\nok 1\n"), &buf, convert.Options{}, junit.WriteOptions{})
	if err != nil || !sum.OK() || !strings.Contains(buf.String(), `<testsuite name="stdin"`) {
		t.Errorf("default suite name: %v %+v\n%s", err, sum, buf.String())
	}
}

func TestSummarySkipped(t *testing.T) {
	var buf bytes.Buffer
	sum, err := ConvertStream(strings.NewReader("1..3\nok 1 # SKIP a\nok 2 # SKIP b\nnot ok 3\n"), &buf, convert.Options{}, junit.WriteOptions{})
	if err != nil || sum != (Summary{Tests: 3, Failures: 1, Skipped: 2}) {
		t.Errorf("%v %+v", err, sum)
	}
}

type errWriter struct{}

func (errWriter) Write([]byte) (int, error) { return 0, os.ErrClosed }

func TestConvertStreamErrors(t *testing.T) {
	if _, err := ConvertStream(strings.NewReader("1..1\nok 1\n"), errWriter{}, convert.Options{}, junit.WriteOptions{}); err == nil {
		t.Error("expected the write error")
	}
	if _, err := ConvertStream(errReader{}, &bytes.Buffer{}, convert.Options{}, junit.WriteOptions{}); err == nil {
		t.Error("expected the read error")
	}
}

type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, os.ErrDeadlineExceeded }

// Every fixture must have a golden file and the other way round.
func TestNoOrphanGoldenFiles(t *testing.T) {
	want := map[string]bool{}
	for _, c := range goldenCases(t) {
		want[c.out] = true
	}
	var have []string
	for _, dir := range []string{"testdata", "testdata/upstream"} {
		files, _ := filepath.Glob(filepath.Join(dir, "*.xml"))
		have = append(have, files...)
	}
	sort.Strings(have)
	for _, f := range have {
		if !want[f] {
			t.Errorf("%s has no matching fixture or variant", f)
		}
	}
}

func xmlUnmarshal(data []byte, v any) error { return xml.Unmarshal(data, v) }

func filepathGlob(pattern string) ([]string, error) { return filepath.Glob(pattern) }
