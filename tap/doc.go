// SPDX-License-Identifier: BSD-2-Clause

// Package tap parses TAP, the Test Anything Protocol (versions 12, 13 and 14).
//
// Parse never fails because of the TAP itself: whatever can't be understood is kept as
// extra output, and whatever looks wrong (a missing plan, test numbers out of order, a
// YAML block that is never closed) is recorded as a Problem on the Document. The only
// errors are read errors.
//
// Supported: the version line, plans (at the start or at the end, and "1..0 # SKIP"),
// "ok" and "not ok" lines with SKIP and TODO directives and "\#" escapes, "Bail out!",
// YAML diagnostic blocks, subtests (indented streams, with the "# Subtest:" header in
// any of the three placements found in the wild), pragmas, comments, and several TAP
// streams concatenated in one input.
//
// Everything inside a YAML block is content: TAP-looking lines in a stack trace are not
// parsed as tests.
//
// A subtest is an indented stream followed by a test point at the parent's indentation
// that closes it. The Document of the subtest is reachable from that test point as
// TestPoint.Subtest.
package tap
