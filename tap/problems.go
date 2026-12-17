// SPDX-License-Identifier: BSD-2-Clause

package tap

// Problem message templates. Problem.Kind holds one of these, and Problem.Msg is the
// formatted text. They are listed in ProblemMessages, and docs/COMPATIBILITY.md must
// describe every one of them.
const (
	MsgNoPlan           = "no plan"
	MsgMultiplePlans    = "more than one plan"
	MsgPlanStart        = "plan starts at %d, not 1"
	MsgPlanCount        = "planned %d tests, ran %d"
	MsgTestNumber       = "test number %d out of order, expected %d"
	MsgBadVersion       = "unrecognised TAP version %q"
	MsgVersionInSubtest = "TAP version line inside a subtest"
	MsgYAMLNoVersion    = "YAML block in a stream with no TAP version line"
	MsgYAMLUnclosed     = "YAML block not closed"
	MsgSubtestUnclosed  = "subtest has no closing test point"
)

// ProblemMessages lists every message template.
var ProblemMessages = []string{
	MsgNoPlan,
	MsgMultiplePlans,
	MsgPlanStart,
	MsgPlanCount,
	MsgTestNumber,
	MsgBadVersion,
	MsgVersionInSubtest,
	MsgYAMLNoVersion,
	MsgYAMLUnclosed,
	MsgSubtestUnclosed,
}
