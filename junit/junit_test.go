// SPDX-License-Identifier: BSD-2-Clause

package junit

import (
	"bytes"
	"encoding/xml"
	"strings"
	"testing"
	"unicode/utf8"
)

// sample builds a small tree by hand.
func sample() *Testsuites {
	s := &Testsuites{
		Name: "all",
		Suites: []Testsuite{{
			Name:     "suite",
			Hostname: "host",
			Testcases: []Testcase{
				{Name: "1 - a", Classname: "suite", Time: 0.0123456},
				{Name: "2 - b", Classname: "suite", Time: 0.5, Failure: &Result{Message: "boom", Type: "fail", Body: "---\nx: 1\n..."}},
				{Name: "3 - c", Classname: "suite", Skipped: &Result{Message: "later"}},
				{Name: "4", Classname: "suite", Error: &Result{Message: "m", Type: "crashed"}, SystemErr: "err"},
			},
			SystemOut: "out",
		}},
	}
	s.Recount()
	return s
}

const wantIndented = `<?xml version="1.0" encoding="UTF-8"?>
<testsuites name="all" tests="4" failures="1" errors="1" time="0.512">
  <testsuite name="suite" tests="4" failures="1" errors="1" skipped="1" time="0.512" hostname="host">
    <testcase name="1 - a" classname="suite" time="0.012346"></testcase>
    <testcase name="2 - b" classname="suite" time="0.500000">
      <failure message="boom" type="fail">---
x: 1
...</failure>
    </testcase>
    <testcase name="3 - c" classname="suite" time="0.000000">
      <skipped message="later"></skipped>
    </testcase>
    <testcase name="4" classname="suite" time="0.000000">
      <error message="m" type="crashed"></error>
      <system-err>err</system-err>
    </testcase>
    <system-out>out</system-out>
  </testsuite>
</testsuites>
`

const wantCompact = `<?xml version="1.0" encoding="UTF-8"?>
<testsuites name="all" tests="4" failures="1" errors="1" time="0.512"><testsuite name="suite" tests="4" failures="1" errors="1" skipped="1" time="0.512" hostname="host"><testcase name="1 - a" classname="suite" time="0.012346"></testcase><testcase name="2 - b" classname="suite" time="0.500000"><failure message="boom" type="fail">---
x: 1
...</failure></testcase><testcase name="3 - c" classname="suite" time="0.000000"><skipped message="later"></skipped></testcase><testcase name="4" classname="suite" time="0.000000"><error message="m" type="crashed"></error><system-err>err</system-err></testcase><system-out>out</system-out></testsuite></testsuites>
`

func write(t *testing.T, s *Testsuites, opts WriteOptions) string {
	t.Helper()
	var buf bytes.Buffer
	if err := Write(&buf, s, opts); err != nil {
		t.Fatalf("Write: %v", err)
	}
	return buf.String()
}

func TestWriteIndented(t *testing.T) {
	if got := write(t, sample(), WriteOptions{}); got != wantIndented {
		t.Errorf("got:\n%s\nwant:\n%s", got, wantIndented)
	}
}

func TestWriteCompact(t *testing.T) {
	if got := write(t, sample(), WriteOptions{Compact: true}); got != wantCompact {
		t.Errorf("got:\n%s\nwant:\n%s", got, wantCompact)
	}
}

func TestWriteRootTestsuite(t *testing.T) {
	got := write(t, sample(), WriteOptions{Root: RootTestsuite})
	if !strings.HasPrefix(got, "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<testsuite name=\"suite\" ") {
		t.Errorf("unexpected start:\n%s", got)
	}
	if strings.Contains(got, "<testsuites") || !strings.HasSuffix(got, "</testsuite>\n") {
		t.Errorf("should have a single testsuite root:\n%s", got)
	}
	var ts Testsuite
	if err := xml.Unmarshal([]byte(got), &ts); err != nil || len(ts.Testcases) != 4 {
		t.Errorf("round trip: %v, %d testcases", err, len(ts.Testcases))
	}
}

func TestRootTestsuiteNeedsExactlyOneSuite(t *testing.T) {
	two := &Testsuites{Suites: []Testsuite{{Name: "a"}, {Name: "b"}}}
	var buf bytes.Buffer
	if err := Write(&buf, two, WriteOptions{Root: RootTestsuite}); err == nil {
		t.Error("2 suites: expected an error")
	}
	if err := Write(&buf, &Testsuites{}, WriteOptions{Root: RootTestsuite}); err == nil {
		t.Error("0 suites: expected an error")
	}
	if buf.Len() != 0 {
		t.Errorf("nothing should be written on error, got %q", buf.String())
	}
}

func TestWriteDoesNotModifyInput(t *testing.T) {
	s := sample()
	s.Suites[0].Testcases[0].Name = "bad \x00 name \x1b[31m"
	before := s.Suites[0].Testcases[0].Name
	write(t, s, WriteOptions{})
	if s.Suites[0].Testcases[0].Name != before {
		t.Errorf("Write modified its input: %q", s.Suites[0].Testcases[0].Name)
	}
}

func TestSanitizeRoundTrip(t *testing.T) {
	nasty := "a\x00b \x1b[31mred\x1b[0m ]]> \xc1 <&> \"q\" 'q' end"
	s := &Testsuites{Name: nasty, Suites: []Testsuite{{
		Name: nasty, Hostname: nasty, SystemOut: nasty, SystemErr: nasty,
		Properties: []Property{{Name: nasty, Value: nasty}},
		Testcases: []Testcase{{
			Name: nasty, Classname: nasty, SystemOut: nasty, SystemErr: nasty,
			Failure: &Result{Message: nasty, Type: nasty, Body: nasty},
			Error:   &Result{Message: nasty, Type: nasty, Body: nasty},
			Skipped: &Result{Message: nasty, Type: nasty, Body: nasty},
		}},
	}}}
	s.Recount()
	for _, opts := range []WriteOptions{{}, {Compact: true}, {Root: RootTestsuite}} {
		out := write(t, s, opts)
		if !utf8.ValidString(out) {
			t.Fatalf("%+v: output is not valid UTF-8", opts)
		}
		for _, bad := range []string{"\x00", "\x1b", "\xc1"} {
			if strings.Contains(out, bad) {
				t.Errorf("%+v: output contains %q", opts, bad)
			}
		}
		var err error
		if opts.Root == RootTestsuite {
			var ts Testsuite
			err = xml.Unmarshal([]byte(out), &ts)
		} else {
			var back Testsuites
			if err = xml.Unmarshal([]byte(out), &back); err == nil {
				got := back.Suites[0].Testcases[0].Failure.Body
				if want := "a\uFFFDb red ]]> \uFFFD <&> \"q\" 'q' end"; got != want {
					t.Errorf("body after round trip:\n got  %q\n want %q", got, want)
				}
			}
		}
		if err != nil {
			t.Errorf("%+v: output doesn't parse: %v", opts, err)
		}
	}
}

func TestNewlinesAreWrittenRawInTextButEscapedInAttributes(t *testing.T) {
	s := &Testsuites{Suites: []Testsuite{{Name: "s", SystemOut: "l1\nl2", Testcases: []Testcase{{
		Name: "n\nn", Failure: &Result{Message: "m\nm", Body: "b1\nb2\r\n"},
	}}}}}
	out := write(t, s, WriteOptions{})
	for _, want := range []string{`name="n&#xA;n"`, `message="m&#xA;m"`, ">b1\nb2&#xD;\n</failure>", "<system-out>l1\nl2</system-out>"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

func TestSanitize(t *testing.T) {
	for _, tc := range []struct{ name, in, want string }{
		{"plain", "hello, wörld ✓ 😀", "hello, wörld ✓ 😀"},
		{"whitespace kept", "a\tb\nc\rd", "a\tb\nc\rd"},
		{"NUL", "a\x00b", "a\uFFFDb"},
		{"other control chars", "\x01\x08\x0b\x0c\x1f\x7f", "\uFFFD\uFFFD\uFFFD\uFFFD\uFFFD\x7f"},
		{"C1 controls are allowed by XML 1.0", "a\u0085b", "a\u0085b"},
		{"colours", "\x1b[31mred\x1b[0m", "red"},
		{"colour with several params", "\x1b[1;38;5;196mx\x1b[m", "x"},
		{"private CSI", "a\x1b[?25hb", "ab"},
		{"cursor movement", "a\x1b[2Kb\x1b[10;20Hc", "abc"},
		{"lone ESC", "a\x1bb", "a\uFFFDb"},
		{"ESC at the end", "a\x1b", "a\uFFFD"},
		{"ESC [ without final byte", "a\x1b[31", "a\uFFFD[31"},
		{"invalid byte", "a\xc1b", "a\uFFFDb"},
		{"two invalid bytes", "\xc1\xc1", "\uFFFD\uFFFD"},
		{"truncated UTF-8", "ok \xe2\x82", "ok \uFFFD\uFFFD"},
		{"surrogate encoded in UTF-8", "\xed\xa0\x80", "\uFFFD\uFFFD\uFFFD"},
		{"U+FFFE and U+FFFF", "a\uFFFEb\uFFFFc", "a\uFFFDb\uFFFDc"},
		{"literal U+FFFD is kept", "a\uFFFDb", "a\uFFFDb"},
		{"empty", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := sanitize(tc.in)
			if got != tc.want {
				t.Errorf("sanitize(%q) = %q, want %q", tc.in, got, tc.want)
			}
			if !utf8.ValidString(got) || !isClean(got) {
				t.Errorf("result %q isn't clean", got)
			}
		})
	}
}

func TestTimeFormats(t *testing.T) {
	for _, tc := range []struct {
		f    float64
		s, c string
	}{
		{0, "0.000", "0.000000"},
		{0.012, "0.012", "0.012000"},
		{0.0123456, "0.012", "0.012346"},
		{0.0005, "0.001", "0.000500"},
		{1.9999, "2.000", "1.999900"},
		{1234.5, "1234.500", "1234.500000"},
		{1e-7, "0.000", "0.000000"},
		{1e9, "1000000000.000", "1000000000.000000"},
	} {
		a, _ := SuiteTime(tc.f).MarshalXMLAttr(xml.Name{Local: "time"})
		b, _ := CaseTime(tc.f).MarshalXMLAttr(xml.Name{Local: "time"})
		if a.Value != tc.s || b.Value != tc.c {
			t.Errorf("%v: suite %q case %q, want %q %q", tc.f, a.Value, b.Value, tc.s, tc.c)
		}
	}
}

func TestSuiteTimeIsSummedUnrounded(t *testing.T) {
	// 0.0004 three times is 0.0012: rounding each one first would give 0.000.
	// And 0.1+0.2 is 0.30000000000000004, which must not leak into the output.
	s := &Testsuites{Suites: []Testsuite{{Name: "s", Testcases: []Testcase{
		{Name: "a", Time: 0.0004}, {Name: "b", Time: 0.0004}, {Name: "c", Time: 0.0004},
	}}, {Name: "t", Testcases: []Testcase{{Name: "d", Time: 0.1}, {Name: "e", Time: 0.2}}}}}
	s.Recount()
	out := write(t, s, WriteOptions{})
	for _, want := range []string{`name="s" tests="3" failures="0" errors="0" skipped="0" time="0.001"`, `name="t" tests="2" failures="0" errors="0" skipped="0" time="0.300"`, `time="0.301"`} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "00000") && strings.Contains(out, "0.30000000") {
		t.Errorf("float noise in output:\n%s", out)
	}
}

func TestRecount(t *testing.T) {
	s := &Testsuites{Tests: 99, Failures: 99, Errors: 99, Time: 99, Suites: []Testsuite{
		{Name: "a", Tests: 99, Skipped: 99, Testcases: []Testcase{
			{Name: "1", Time: 1},
			{Name: "2", Time: 2, Failure: &Result{}},
			{Name: "3", Skipped: &Result{}},
		}},
		{Name: "b", Testcases: []Testcase{
			{Name: "4", Time: 0.5, Error: &Result{}},
			{Name: "5", Error: &Result{}},
		}},
		{Name: "empty"},
	}}
	s.Recount()
	a, b, e := s.Suites[0], s.Suites[1], s.Suites[2]
	if a.Tests != 3 || a.Failures != 1 || a.Errors != 0 || a.Skipped != 1 || a.Time != 3 {
		t.Errorf("suite a: %+v", a)
	}
	if b.Tests != 2 || b.Failures != 0 || b.Errors != 2 || b.Skipped != 0 || b.Time != 0.5 {
		t.Errorf("suite b: %+v", b)
	}
	if e.Tests != 0 || e.Time != 0 {
		t.Errorf("empty suite: %+v", e)
	}
	if s.Tests != 5 || s.Failures != 1 || s.Errors != 2 || s.Time != 3.5 {
		t.Errorf("root: tests=%d failures=%d errors=%d time=%v", s.Tests, s.Failures, s.Errors, s.Time)
	}
}

func TestEmptyReport(t *testing.T) {
	out := write(t, &Testsuites{}, WriteOptions{})
	want := "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<testsuites tests=\"0\" failures=\"0\" errors=\"0\" time=\"0.000\"></testsuites>\n"
	if out != want {
		t.Errorf("got %q want %q", out, want)
	}
}

func TestPropertiesAndAttributes(t *testing.T) {
	s := &Testsuites{Suites: []Testsuite{{
		Name: "s", Package: "pkg", Timestamp: "2026-01-02T03:04:05Z",
		Properties: []Property{{Name: "k", Value: "v"}},
	}}}
	out := write(t, s, WriteOptions{})
	for _, want := range []string{`timestamp="2026-01-02T03:04:05Z"`, `package="pkg"`, `<properties>`, `<property name="k" value="v">`} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(write(t, &Testsuites{Suites: []Testsuite{{Name: "s"}}}, WriteOptions{}), "properties") {
		t.Error("empty properties must be left out")
	}
}

// failingWriter fails on its n-th call (0-based) and counts the calls it sees.
type failingWriter struct {
	failAt int
	calls  int
}

func (f *failingWriter) Write(p []byte) (int, error) {
	f.calls++
	if f.calls-1 == f.failAt {
		return 0, bytes.ErrTooLarge
	}
	return len(p), nil
}

func TestWriteReportsWriterErrors(t *testing.T) {
	counter := &failingWriter{failAt: -1}
	if err := Write(counter, sample(), WriteOptions{}); err != nil {
		t.Fatal(err)
	}
	if counter.calls == 0 {
		t.Fatal("no writes")
	}
	for n := 0; n < counter.calls; n++ {
		if err := Write(&failingWriter{failAt: n}, sample(), WriteOptions{}); err == nil {
			t.Errorf("failing write #%d of %d: expected an error", n, counter.calls)
		}
	}
}

func TestTextEscapingIsMinimal(t *testing.T) {
	s := &Testsuites{Suites: []Testsuite{{Name: "s", SystemOut: `q "x" 'y' & <z> ]]> tab	end`, Testcases: []Testcase{{
		Name: "n", Failure: &Result{Message: `m "x" 'y' <>`, Body: `message: 'it''s' & "ok" <b>`},
	}}}}}
	out := write(t, s, WriteOptions{})
	for _, want := range []string{
		`<system-out>q "x" 'y' &amp; &lt;z&gt; ]]&gt; tab	end</system-out>`, // quotes and tabs stay raw
		`message="m &#34;x&#34; &#39;y&#39; &lt;&gt;"`,                      // attributes are escaped by encoding/xml
		`>message: 'it''s' &amp; "ok" &lt;b&gt;</failure>`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	var back Testsuites
	if err := xml.Unmarshal([]byte(out), &back); err != nil {
		t.Fatal(err)
	}
	if got := back.Suites[0].Testcases[0].Failure.Body; got != `message: 'it''s' & "ok" <b>` {
		t.Errorf("body after a round trip: %q", got)
	}
}
