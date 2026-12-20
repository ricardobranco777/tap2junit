// SPDX-License-Identifier: BSD-2-Clause

package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"testing"
)

type result struct {
	code     int
	out, err string
}

func do(t *testing.T, stdin string, args ...string) result {
	t.Helper()
	var out, errb bytes.Buffer
	code := run(args, strings.NewReader(stdin), &out, &errb)
	return result{code, out.String(), errb.String()}
}

const (
	passing = "TAP version 13\n1..2\nok 1 - a\nok 2 - b\n"
	failing = "TAP version 13\n1..2\nok 1 - a\nnot ok 2 - b\n"
)

// write creates files in a fresh temp dir and returns their paths.
func write(t *testing.T, files map[string]string) map[string]string {
	t.Helper()
	dir := t.TempDir()
	paths := map[string]string{}
	for name, content := range files {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		paths[name] = p
	}
	return paths
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestStdin(t *testing.T) {
	for _, args := range [][]string{nil, {"-"}, {"-i", "-"}} {
		r := do(t, passing, args...)
		if r.code != 0 || !strings.Contains(r.out, `<testsuite name="stdin" tests="2"`) || r.err != "" {
			t.Errorf("%v: %+v", args, r)
		}
	}
}

func TestSeveralFiles(t *testing.T) {
	p := write(t, map[string]string{"a.tap": passing, "b.tap": failing, "c.tap": passing})
	suites := func(out string) []string {
		var names []string
		for line := range strings.SplitSeq(out, "\n") {
			if _, after, ok := strings.Cut(line, "<testsuite name=\""); ok {
				rest := after
				name, _, _ := strings.Cut(rest, "\"")
				names = append(names, name)
			}
		}
		return names
	}
	r := do(t, "", p["a.tap"], p["b.tap"])
	if got := suites(r.out); len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Errorf("positional: %q", got)
	}
	r = do(t, "", "-i", p["b.tap"], "-i", p["a.tap"])
	if got := suites(r.out); len(got) != 2 || got[0] != "b" || got[1] != "a" {
		t.Errorf("repeated -i keeps the order: %q", got)
	}
	// Inputs from -i come first, then the positional ones, wherever the flags are.
	r = do(t, "", p["c.tap"], "-i", p["a.tap"], p["b.tap"])
	if got := suites(r.out); len(got) != 3 || got[0] != "a" || got[1] != "c" || got[2] != "b" {
		t.Errorf("mixed: %q", got)
	}
	if !strings.Contains(r.out, `<testsuites tests="6" failures="1"`) {
		t.Errorf("root totals:\n%s", r.out)
	}
}

func TestSuiteNameIsBaseName(t *testing.T) {
	p := write(t, map[string]string{"x.sh.tap": passing, "results": passing})
	sub := filepath.Join(t.TempDir(), "dir", "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(sub, "test.tap")
	if err := os.WriteFile(nested, []byte(passing), 0o644); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{
		nested:        "test",
		p["x.sh.tap"]: "x.sh",
		p["results"]:  "results",
	} {
		r := do(t, "", path)
		if r.code != 0 || !strings.Contains(r.out, `<testsuite name="`+want+`" tests="2"`) {
			t.Errorf("%s: want suite %q:\n%+v", path, want, r)
		}
	}
	r := do(t, "", "-name", "custom", nested)
	if r.code != 0 || !strings.Contains(r.out, `<testsuite name="custom" tests="2"`) {
		t.Errorf("-name must win: %+v", r)
	}
}

func TestNodejsTap2junitForm(t *testing.T) {
	p := write(t, map[string]string{"in.tap": failing})
	dir := filepath.Dir(p["in.tap"])
	short := filepath.Join(dir, "short.xml")
	long := filepath.Join(dir, "long.xml")
	r := do(t, "", "-i", p["in.tap"], "-o", short, "-c", "-n", "NAME", "-p", "PKG")
	if r.code != 0 || r.out != "" || r.err != "" {
		t.Fatalf("short form: %+v", r)
	}
	r = do(t, "", "--input", p["in.tap"], "--output", long, "--compact", "--name", "NAME", "--package", "PKG")
	if r.code != 0 || r.out != "" || r.err != "" {
		t.Fatalf("long form: %+v", r)
	}
	got := read(t, short)
	if got != read(t, long) {
		t.Error("short and long forms differ")
	}
	for _, want := range []string{`<testsuite name="NAME"`, `package="PKG"`, `classname="NAME"`} {
		if !strings.Contains(got, want) {
			t.Errorf("output lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "\n  <") || strings.Count(got, "\n") != 2 {
		t.Errorf("-c should not indent:\n%s", got)
	}
}

func TestFlagsMayFollowFiles(t *testing.T) {
	p := write(t, map[string]string{"in.tap": passing})
	out := filepath.Join(filepath.Dir(p["in.tap"]), "out.xml")
	if r := do(t, "", p["in.tap"], "-o", out, "-c"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if got := read(t, out); strings.Contains(got, "\n  <") {
		t.Errorf("-c after the file was ignored:\n%s", got)
	}
}

func TestDoubleDashEndsFlags(t *testing.T) {
	p := write(t, map[string]string{"-odd.tap": passing})
	t.Chdir(filepath.Dir(p["-odd.tap"]))
	r := do(t, "", "--", "-odd.tap")
	if r.code != 0 || !strings.Contains(r.out, `name="-odd"`) {
		t.Errorf("%+v", r)
	}
	if r := do(t, "", "-odd.tap"); r.code != exitUsage {
		t.Errorf("without --, it's an unknown flag: %+v", r)
	}
}

func TestOutputFileIsWrittenAtomically(t *testing.T) {
	// Windows has no Unix permission bits, so the mode checks below only apply elsewhere.
	unixModes := runtime.GOOS != "windows"
	p := write(t, map[string]string{"in.tap": passing})
	dir := filepath.Dir(p["in.tap"])
	out := filepath.Join(dir, "out.xml")
	for range 2 { // the second run replaces the file
		if r := do(t, "", p["in.tap"], "-o", out); r.code != 0 {
			t.Fatalf("%+v", r)
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if len(names) != 2 || names[0] != "in.tap" || names[1] != "out.xml" {
		t.Errorf("directory content after writing: %q (no temporary file may be left)", names)
	}
	if st, _ := os.Stat(out); unixModes && st.Mode().Perm() != 0o644 {
		t.Errorf("new file mode: %v", st.Mode())
	}
	if err := os.Chmod(out, 0o600); err != nil {
		t.Fatal(err)
	}
	do(t, "", p["in.tap"], "-o", out)
	if st, _ := os.Stat(out); unixModes && st.Mode().Perm() != 0o600 {
		t.Errorf("the mode of an existing file is kept: %v", st.Mode())
	}
}

func TestOutputToStdoutExplicitly(t *testing.T) {
	r := do(t, passing, "-o", "-")
	if r.code != 0 || !strings.HasPrefix(r.out, "<?xml") {
		t.Errorf("%+v", r)
	}
}

func TestUsageErrors(t *testing.T) {
	p := write(t, map[string]string{"a.tap": passing, "b.tap": passing})
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"-name with 2 files", []string{"-n", "x", p["a.tap"], p["b.tap"]}, "-name"},
		{"-root testsuite with 2 files", []string{"-root", "testsuite", p["a.tap"], p["b.tap"]}, "-root"},
		{"-root testsuite with -subtests suites", []string{"-root", "testsuite", "-subtests", "suites", p["a.tap"]}, "-root"},
		{"bad -subtests", []string{"-subtests", "nested"}, "-subtests"},
		{"bad -root", []string{"-root", "foo"}, "-root"},
		{"unknown flag", []string{"-bogus"}, "bogus"},
		{"missing value", []string{"-o"}, "argument"},
	} {
		r := do(t, passing, tc.args...)
		if r.code != exitUsage || r.out != "" || !strings.Contains(r.err, tc.want) || !strings.Contains(r.err, "-h") {
			t.Errorf("%s: %+v", tc.name, r)
		}
	}
}

func TestHelp(t *testing.T) {
	for _, flag := range []string{"-h", "-help", "--help"} {
		r := do(t, "", flag)
		if r.code != 0 || !strings.HasPrefix(r.out, "Usage: tap2junit") || r.err != "" {
			t.Errorf("%s: %+v", flag, r)
		}
	}
}

func TestFail(t *testing.T) {
	if r := do(t, failing, "-fail"); r.code != exitFailed || !strings.Contains(r.out, "<failure") {
		t.Errorf("-fail with a failing test: the XML is still written, exit 3: %+v", r)
	}
	if r := do(t, failing); r.code != 0 {
		t.Errorf("without -fail: %+v", r)
	}
	if r := do(t, passing, "-fail"); r.code != 0 {
		t.Errorf("-fail with passing tests: %+v", r)
	}
	// Errors count too (a plan problem is an error).
	if r := do(t, "1..3\nok 1\n", "-fail"); r.code != exitFailed {
		t.Errorf("-fail with a plan error: %+v", r)
	}
	// A failing TODO test is skipped, unless -todo-failure.
	todo := "1..1\nnot ok 1 - x # TODO later\n"
	if r := do(t, todo, "-fail"); r.code != 0 {
		t.Errorf("TODO: %+v", r)
	}
	if r := do(t, todo, "-fail", "-todo-failure"); r.code != exitFailed {
		t.Errorf("-todo-failure: %+v", r)
	}
}

func TestMissingFile(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "nope.tap")
	out := filepath.Join(dir, "out.xml")
	r := do(t, "", missing, "-o", out)
	if r.code != exitIO || !strings.Contains(r.err, "nope.tap") || r.out != "" {
		t.Errorf("%+v", r)
	}
	if _, err := os.Stat(out); err == nil {
		t.Error("no output file may be created when an input can't be read")
	}
	if r := do(t, "", "-o", filepath.Join(dir, "no-such-dir", "out.xml")); r.code != exitIO {
		t.Errorf("unwritable output: %+v", r)
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

func TestStdoutWriteError(t *testing.T) {
	var errb bytes.Buffer
	code := run(nil, strings.NewReader(passing), failingWriter{}, &errb)
	if code != exitIO || !strings.Contains(errb.String(), "disk full") {
		t.Errorf("code %d, stderr %q", code, errb.String())
	}
}

func TestPassthrough(t *testing.T) {
	in := "TAP version 13\r\n1..2\r\nok 1 - a \xc1 bytes\r\nnot ok 2 - b\n# no final newline"
	r := do(t, in, "-passthrough")
	if r.code != 0 || r.err != in {
		t.Errorf("stderr must be the input, byte for byte:\n got  %q\n want %q", r.err, in)
	}
	if !strings.HasPrefix(r.out, "<?xml") {
		t.Errorf("stdout: %q", r.out)
	}
	if r := do(t, in); r.err != "" {
		t.Errorf("without -passthrough stderr is empty: %q", r.err)
	}
	p := write(t, map[string]string{"a.tap": passing, "b.tap": failing})
	r = do(t, "", "-passthrough", p["a.tap"], p["b.tap"])
	if r.err != passing+failing {
		t.Errorf("several inputs: %q", r.err)
	}
}

func TestVersion(t *testing.T) {
	r := do(t, "this must not be read", "-version")
	if r.code != 0 || r.out != "tap2junit "+versionString()+"\n" || r.err != "" {
		t.Errorf("%+v", r)
	}
	for _, tc := range []struct {
		set, module, want string
	}{
		{"dev", "", "dev"},
		{"dev", "(devel)", "dev"},
		{"dev", "v1.2.3", "v1.2.3"},
		{"1.0.0", "v9.9.9", "1.0.0"},
	} {
		bi := &debug.BuildInfo{Main: debug.Module{Version: tc.module}}
		if got := versionFrom(tc.set, bi); got != tc.want {
			t.Errorf("versionFrom(%q, %q) = %q, want %q", tc.set, tc.module, got, tc.want)
		}
	}
	if got := versionFrom("dev", nil); got != "dev" {
		t.Errorf("no build info: %q", got)
	}
}

func TestTimestampAndHostname(t *testing.T) {
	r := do(t, passing, "-timestamp")
	if !strings.Contains(r.out, ` timestamp="`) {
		t.Errorf("no timestamp:\n%s", r.out)
	}
	if h, err := os.Hostname(); err == nil && h != "" && !strings.Contains(r.out, ` hostname="`) {
		t.Errorf("no hostname:\n%s", r.out)
	}
	if r := do(t, passing); strings.Contains(r.out, "timestamp") || strings.Contains(r.out, "hostname") {
		t.Errorf("not by default:\n%s", r.out)
	}
}

func TestClassnameAndSubtestFlags(t *testing.T) {
	in := "TAP version 13\n# Subtest: a\n    ok 1 - x\n    1..1\nok 1 - a\n1..1\n"
	r := do(t, in, "-classname", "my.class")
	if !strings.Contains(r.out, `classname="my.class / a"`) {
		t.Errorf("%s", r.out)
	}
	r = do(t, in, "-subtests", "suites")
	if strings.Count(r.out, "<testsuite ") != 2 || !strings.Contains(r.out, `<testsuite name="stdin / a"`) {
		t.Errorf("%s", r.out)
	}
	r = do(t, "1..1\nok 1 pkg/test-x\n", "-classname-from-path")
	if !strings.Contains(r.out, `name="test-x" classname="pkg"`) {
		t.Errorf("%s", r.out)
	}
}

// The CLI, run in the fixture's directory, must produce exactly the golden files.
func TestCLIMatchesGoldenFiles(t *testing.T) {
	special := map[string][]string{
		"node_ci":                {"-classname-from-path"},
		"regress_classname_path": {"-classname-from-path"},
		"test":                   {"-classname-from-path"}, // testdata/upstream/test.tap
	}
	variants := []struct {
		fixture, variant string
		args             []string
	}{
		{"basic", "compact", []string{"-c"}},
		{"basic", "root-testsuite", []string{"-root", "testsuite"}},
		{"directives", "todo-failure", []string{"-todo-failure"}},
		{"subtests14", "suites", []string{"-subtests", "suites"}},
	}
	for _, dir := range []string{"../../testdata", "../../testdata/upstream"} {
		files, err := filepath.Glob(filepath.Join(dir, "*.tap"))
		if err != nil || len(files) == 0 {
			t.Fatalf("no fixtures in %s", dir)
		}
		for _, f := range files {
			name := strings.TrimSuffix(filepath.Base(f), ".tap")
			t.Run(filepath.Base(dir)+"/"+name, func(t *testing.T) {
				t.Chdir(dir)
				var args []string
				if filepath.Base(dir) == "upstream" {
					if name == "test" {
						args = special["test"]
					}
				} else {
					args = special[name]
				}
				r := do(t, "", append(args, name+".tap")...)
				if r.code != 0 || r.err != "" {
					t.Fatalf("%+v", r)
				}
				if want := read(t, name+".xml"); r.out != want {
					t.Errorf("output differs from %s.xml", name)
				}
			})
		}
	}
	for _, v := range variants {
		t.Run(v.fixture+"."+v.variant, func(t *testing.T) {
			t.Chdir("../../testdata")
			r := do(t, "", append(v.args, v.fixture+".tap")...)
			if want := read(t, v.fixture+"."+v.variant+".xml"); r.code != 0 || r.out != want {
				t.Errorf("output differs from %s.%s.xml (exit %d)", v.fixture, v.variant, r.code)
			}
		})
	}
}
