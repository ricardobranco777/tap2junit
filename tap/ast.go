// SPDX-License-Identifier: BSD-2-Clause

package tap

// Directive is the SKIP or TODO marker that can follow a test point.
type Directive int

// The possible directives.
const (
	None Directive = iota
	Skip
	Todo
)

// String returns "", "SKIP" or "TODO".
func (d Directive) String() string {
	switch d {
	case Skip:
		return "SKIP"
	case Todo:
		return "TODO"
	}
	return ""
}

// TestPoint is one "ok" or "not ok" line, with everything attached to it.
type TestPoint struct {
	OK          bool
	Number      int            // the written number, or last+1 if it was missing
	Description string         // unescaped and trimmed
	Directive   Directive      // None, Skip or Todo
	Reason      string         // text after SKIP/TODO, unescaped and trimmed
	YAMLRaw     string         // the whole block with its indent removed (including the "---" and "..." lines), "" if there is none
	YAML        map[string]any // the decoded block; nil if missing or invalid
	Comments    []string       // diagnostics: "# ..." lines that came after this point, without the "# "
	Subtest     *Document      // non-nil if this point closes a subtest
	Line        int            // 1-based line number in the input
}

// Plan is a "1..N" line.
type Plan struct {
	Start, End int  // normally 1..N
	SkipAll    bool // the plan is 1..0: nothing to run
	Reason     string
	Line       int
}

// BailOut records a "Bail out!" line.
type BailOut struct {
	Reason string
	Line   int
}

// Problem is something wrong with the TAP that the parser worked around.
type Problem struct {
	Line int
	// Kind is the message template (one of the Msg* constants) that Msg was built from.
	Kind string
	Msg  string
}

// Document is one TAP stream, or one subtest inside a stream.
type Document struct {
	Name       string // subtest name; empty for top-level streams
	Version    int    // 12, 13 or 14 (14 for unrecognised versions)
	VersionRaw string // as written; "" if there was no version line
	Plan       *Plan
	Tests      []*TestPoint
	BailOut    *BailOut
	Comments   []string // comments that don't belong to a test point
	Extra      []string // unknown (non-TAP) lines, in order
	Pragmas    map[string]bool
	Problems   []Problem
}
