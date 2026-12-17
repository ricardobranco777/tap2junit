// SPDX-License-Identifier: BSD-2-Clause

// Package junit is a model of the JUnit XML report format, and a writer for it.
//
// The types follow the de facto format read by Jenkins, GitLab, GitHub Actions
// reporters, Azure DevOps and CircleCI. The output of Write validates against Jenkins'
// junit-10.xsd; that schema limits the "time" attribute of <testsuite> and <testsuites>
// to 3 decimals (SuiteTime), while <testcase> times have 6 (CaseTime).
//
// Fill in the testcases and call Testsuites.Recount to compute every count and time from
// them. Write makes all text safe for XML 1.0 (control characters, invalid UTF-8 and ANSI
// escape sequences) and never modifies the tree it is given.
//
// Use Write for output. The struct tags are meant for reading a report back with
// encoding/xml; Write goes through an internal representation so that text stays
// readable (newlines and quotes in failure messages are not turned into character
// references).
package junit
