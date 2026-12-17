// SPDX-License-Identifier: BSD-2-Clause

package convert_test

import (
	"fmt"
	"strings"

	"github.com/ricardobranco777/tap2junit/convert"
	"github.com/ricardobranco777/tap2junit/tap"
)

func ExampleConvert() {
	docs, _ := tap.Parse(strings.NewReader("1..2\nok 1 parallel/test-a\nnot ok 2 parallel/test-b\n"))
	report := convert.Convert(
		[]convert.Input{{Name: "ci", Docs: docs}},
		convert.Options{ClassnameFromPath: true},
	)
	for _, tc := range report.Suites[0].Testcases {
		fmt.Printf("%s %s failed=%v\n", tc.Classname, tc.Name, tc.Failure != nil)
	}
	fmt.Println(report.Tests, "tests,", report.Failures, "failure")
	// Output:
	// parallel test-a failed=false
	// parallel test-b failed=true
	// 2 tests, 1 failure
}
