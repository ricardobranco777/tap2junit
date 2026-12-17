// SPDX-License-Identifier: BSD-2-Clause

package tap2junit

import (
	"io"

	"github.com/ricardobranco777/tap2junit/convert"
	"github.com/ricardobranco777/tap2junit/junit"
	"github.com/ricardobranco777/tap2junit/tap"
)

// Summary counts the testcases of a converted report.
type Summary struct {
	Tests, Failures, Errors, Skipped int
}

// OK reports whether nothing failed or errored.
func (s Summary) OK() bool { return s.Failures == 0 && s.Errors == 0 }

// SummaryOf counts the testcases of a report.
func SummaryOf(r *junit.Testsuites) Summary {
	s := Summary{Tests: r.Tests, Failures: r.Failures, Errors: r.Errors}
	for _, ts := range r.Suites {
		s.Skipped += ts.Skipped
	}
	return s
}

// ConvertStream reads one TAP input from r and writes the JUnit XML to w.
//
// Unless opts.SuiteName is set, the suite is called "stdin". Malformed TAP is never an
// error: problems are reported inside the XML. The error is non-nil only if reading or
// writing fails.
func ConvertStream(r io.Reader, w io.Writer, opts convert.Options, wopts junit.WriteOptions) (Summary, error) {
	docs, err := tap.Parse(r)
	if err != nil {
		return Summary{}, err
	}
	report := convert.Convert([]convert.Input{{Name: "stdin", Docs: docs}}, opts)
	if err := junit.Write(w, report, wopts); err != nil {
		return SummaryOf(report), err
	}
	return SummaryOf(report), nil
}
