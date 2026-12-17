// SPDX-License-Identifier: BSD-2-Clause

package junit_test

import (
	"os"

	"github.com/ricardobranco777/tap2junit/junit"
)

func ExampleWrite() {
	report := &junit.Testsuites{Suites: []junit.Testsuite{{
		Name: "suite",
		Testcases: []junit.Testcase{
			{Name: "passes", Classname: "suite", Time: 0.25},
			{Name: "fails", Classname: "suite", Failure: &junit.Result{Message: "boom", Type: "fail"}},
		},
	}}}
	report.Recount() // computes every count and time from the testcases

	if err := junit.Write(os.Stdout, report, junit.WriteOptions{Compact: true}); err != nil {
		panic(err)
	}
	// Output:
	// <?xml version="1.0" encoding="UTF-8"?>
	// <testsuites tests="2" failures="1" errors="0" time="0.250"><testsuite name="suite" tests="2" failures="1" errors="0" skipped="0" time="0.250"><testcase name="passes" classname="suite" time="0.250000"></testcase><testcase name="fails" classname="suite" time="0.000000"><failure message="boom" type="fail"></failure></testcase></testsuite></testsuites>
}
