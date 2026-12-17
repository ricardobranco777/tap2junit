// SPDX-License-Identifier: BSD-2-Clause

package tap2junit_test

import (
	"fmt"
	"os"
	"strings"

	"github.com/ricardobranco777/tap2junit"
	"github.com/ricardobranco777/tap2junit/convert"
	"github.com/ricardobranco777/tap2junit/junit"
)

// Convert a TAP stream to JUnit XML.
func ExampleConvertStream() {
	input := "TAP version 13\n1..3\nok 1 - adds\nnot ok 2 - subtracts\nok 3 - divides # SKIP not yet\n"

	sum, err := tap2junit.ConvertStream(
		strings.NewReader(input), os.Stdout,
		convert.Options{SuiteName: "math"},
		junit.WriteOptions{Compact: true},
	)
	if err != nil {
		fmt.Println("error:", err)
		return
	}
	fmt.Printf("%d tests, %d failed, %d skipped, ok=%v\n", sum.Tests, sum.Failures, sum.Skipped, sum.OK())
	// Output:
	// <?xml version="1.0" encoding="UTF-8"?>
	// <testsuites tests="3" failures="1" errors="0" time="0.000"><testsuite name="math" tests="3" failures="1" errors="0" skipped="1" time="0.000"><testcase name="1 - adds" classname="math" time="0.000000"></testcase><testcase name="2 - subtracts" classname="math" time="0.000000"><failure message="subtracts" type="fail"></failure></testcase><testcase name="3 - divides" classname="math" time="0.000000"><skipped message="not yet"></skipped></testcase></testsuite></testsuites>
	// 3 tests, 1 failed, 1 skipped, ok=false
}
