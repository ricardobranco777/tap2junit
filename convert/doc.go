// SPDX-License-Identifier: BSD-2-Clause

// Package convert turns parsed TAP (package tap) into a JUnit report (package junit).
//
// Each input becomes one <testsuite>. A test point becomes a <testcase>; "not ok" is a
// failure, or an error when the test crashed (negative exit code or severity "crashed");
// SKIP and failing TODO tests are skipped. Subtests are flattened into their stream's
// suite, with the subtest path in the classname, or turned into suites of their own.
// Bail out, a missing or wrong plan, and a "1..0 # SKIP" plan get testcases of their own.
//
// The values in a TAP YAML block are read defensively: a key that is missing or has an
// unexpected type is ignored, never an error.
//
// docs/COMPATIBILITY.md in the repository describes the mapping in full, including what
// information is lost.
package convert
