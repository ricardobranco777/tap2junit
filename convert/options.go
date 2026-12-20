// SPDX-License-Identifier: BSD-2-Clause

package convert

import (
	"time"

	"github.com/ricardobranco777/tap2junit/tap"
)

// SubtestMode selects how TAP subtests appear in the JUnit report.
type SubtestMode int

const (
	// Flatten puts the tests of every subtest in the suite of the stream they belong to,
	// and records the subtest path in the testcase classname. This is the default.
	Flatten SubtestMode = iota
	// Suites turns each subtest into its own <testsuite>.
	Suites
)

// Options controls the conversion.
type Options struct {
	// SuiteName overrides Input.Name.
	SuiteName string
	// Classname is the classname of every testcase. The default is the suite name.
	Classname string
	// ClassnameFromPath splits path-like descriptions ("parallel/test-foo") into a
	// classname ("parallel") and a name ("test-foo"). Only "/" is a separator.
	ClassnameFromPath bool
	// Package sets the "package" attribute of every testsuite; "" leaves it out.
	Package string
	// Subtests selects Flatten (the default) or Suites.
	Subtests SubtestMode
	// Separator joins subtest names. The default is " / ".
	Separator string
	// TodoAsFailure reports failing TODO tests as failures instead of skipped tests.
	TodoAsFailure bool
	// Timestamp is written on every testsuite; the zero value leaves it out.
	Timestamp time.Time
	// Hostname is written on every testsuite; "" leaves it out.
	Hostname string
}

// Input is one TAP input (usually a file) and the documents parsed from it.
type Input struct {
	// Name is the suite name: the base name of the input path without its extension, or "stdin".
	Name string
	// Docs comes from tap.Parse; there are several if streams were concatenated.
	Docs []*tap.Document
}
