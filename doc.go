// SPDX-License-Identifier: BSD-2-Clause

// Package tap2junit converts TAP (Test Anything Protocol, versions 12, 13 and 14) to
// JUnit XML.
//
// It is built from three packages that can also be used on their own:
//
//   - package tap parses TAP into documents, without ever failing on malformed input;
//   - package convert maps parsed TAP to a JUnit report;
//   - package junit holds the JUnit model and writes it as XML.
//
// ConvertStream chains them for the common case of one input and one output. The
// command-line tool in cmd/tap2junit adds several inputs, file handling and exit codes.
//
// The XML follows the de facto JUnit format that Jenkins, GitLab, GitHub Actions
// reporters, Azure DevOps and CircleCI read, and is validated against Jenkins'
// junit-10.xsd. docs/COMPATIBILITY.md lists everything that is only partly supported,
// and the information that is lost in the conversion.
package tap2junit
