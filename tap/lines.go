// SPDX-License-Identifier: BSD-2-Clause

package tap

import (
	"strconv"
	"strings"
)

// tabWidth is how many columns a tab counts for when measuring indentation.
const tabWidth = 4

// splitIndent measures the leading whitespace of line (spaces count 1, tabs count
// tabWidth) and returns that width and the rest of the line. Only leading whitespace is
// ever looked at, so trailing whitespace can't change the result.
func splitIndent(line string) (int, string) {
	n := 0
	i := 0
loop:
	for ; i < len(line); i++ {
		switch line[i] {
		case ' ':
			n++
		case '\t':
			n += tabWidth
		default:
			break loop
		}
	}
	return n, line[i:]
}

// stripIndent removes up to width columns of leading whitespace from line.
func stripIndent(line string, width int) string {
	n := 0
	i := 0
	for ; i < len(line) && n < width; i++ {
		switch line[i] {
		case ' ':
			n++
		case '\t':
			n += tabWidth
		default:
			return line[i:]
		}
	}
	return line[i:]
}

type lineKind int

const (
	kindUnknown lineKind = iota
	kindVersion
	kindPlan
	kindTest
	kindBail
	kindPragma
	kindHeader  // "# Subtest: name"
	kindComment // any other "# ..."
)

// testLine is a parsed "ok" / "not ok" line.
type testLine struct {
	ok      bool
	num     int
	hasNum  bool
	desc    string
	dir     Directive
	reason  string
	note    string // text after "#" that isn't a directive
	hasNote bool
}

// planLine is a parsed "1..N" line.
type planLine struct {
	start, end int
	skipAll    bool
	reason     string
}

// parsedLine is the result of classify. Only the field matching kind is meaningful.
type parsedLine struct {
	kind    lineKind
	test    testLine
	plan    planLine
	text    string // version (raw value), bail out reason, comment text, header name
	pragmas map[string]bool
}

func isSpace(c byte) bool { return c == ' ' || c == '\t' }

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// hasWord reports whether s starts with w followed by the end of s or whitespace.
func hasWord(s, w string) bool {
	return strings.HasPrefix(s, w) && (len(s) == len(w) || isSpace(s[len(w)]))
}

// classify identifies a line whose indentation was already removed and whose trailing
// whitespace was trimmed. It never fails: anything unrecognised is kindUnknown.
func classify(s string) parsedLine {
	switch {
	case s == "":
		return parsedLine{kind: kindUnknown}
	case hasWord(s, "TAP") && hasWord(strings.TrimLeft(s[3:], " \t"), "version"):
		rest := strings.TrimLeft(s[3:], " \t")
		return parsedLine{kind: kindVersion, text: strings.TrimSpace(rest[len("version"):])}
	case s[0] == '#':
		return classifyComment(s)
	case isDigit(s[0]):
		if pl, ok := parsePlan(s); ok {
			return parsedLine{kind: kindPlan, plan: pl}
		}
	case hasWord(s, "ok") || hasWord(s, "not"):
		if tl, ok := parseTest(s); ok {
			return parsedLine{kind: kindTest, test: tl}
		}
	}
	if len(s) >= len("bail out!") && strings.EqualFold(s[:len("bail out!")], "bail out!") {
		return parsedLine{kind: kindBail, text: strings.TrimSpace(s[len("bail out!"):])}
	}
	if hasWord(s, "pragma") {
		if pr, ok := parsePragma(s); ok {
			return parsedLine{kind: kindPragma, pragmas: pr}
		}
	}
	return parsedLine{kind: kindUnknown}
}

func classifyComment(s string) parsedLine {
	body := strings.TrimLeft(s[1:], " \t")
	if strings.HasPrefix(body, "Subtest") {
		rest := body[len("Subtest"):]
		if rest == "" || rest[0] == ':' {
			return parsedLine{kind: kindHeader, text: strings.TrimSpace(strings.TrimPrefix(rest, ":"))}
		}
	}
	// Keep the text after "#" and one optional space, so deeper indentation survives.
	text := s[1:]
	text = strings.TrimPrefix(text, " ")
	return parsedLine{kind: kindComment, text: text}
}

// parsePlan parses "<start>..<end>" with an optional "# reason".
func parsePlan(s string) (planLine, bool) {
	i := 0
	for i < len(s) && isDigit(s[i]) {
		i++
	}
	if !strings.HasPrefix(s[i:], "..") {
		return planLine{}, false
	}
	start, err := strconv.Atoi(s[:i])
	if err != nil {
		return planLine{}, false
	}
	rest := s[i+2:]
	j := 0
	for j < len(rest) && isDigit(rest[j]) {
		j++
	}
	if j == 0 {
		return planLine{}, false
	}
	end, err := strconv.Atoi(rest[:j])
	if err != nil {
		return planLine{}, false
	}
	tail := strings.TrimLeft(rest[j:], " \t")
	pl := planLine{start: start, end: end, skipAll: end == 0}
	switch {
	case tail == "":
	case tail[0] == '#':
		reason := strings.TrimSpace(tail[1:])
		if word := leadingLetters(reason); strings.EqualFold(word, "skip") {
			reason = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(reason[len(word):]), ":"))
		}
		pl.reason = reason
	default:
		return planLine{}, false
	}
	return pl, true
}

func leadingLetters(s string) string {
	i := 0
	for i < len(s) && (s[i] >= 'a' && s[i] <= 'z' || s[i] >= 'A' && s[i] <= 'Z') {
		i++
	}
	return s[:i]
}

// parseTest parses an "ok" or "not ok" line.
func parseTest(s string) (testLine, bool) {
	var tl testLine
	rest := s
	switch {
	case hasWord(rest, "ok"):
		tl.ok = true
		rest = rest[2:]
	case hasWord(rest, "not"):
		rest = strings.TrimLeft(rest[3:], " \t")
		if !hasWord(rest, "ok") {
			return testLine{}, false
		}
		rest = rest[2:]
	default:
		return testLine{}, false
	}
	rest = strings.TrimLeft(rest, " \t")

	// Optional test number.
	i := 0
	for i < len(rest) && isDigit(rest[i]) {
		i++
	}
	if i > 0 && (i == len(rest) || isSpace(rest[i]) || rest[i] == '#') {
		if n, err := strconv.Atoi(rest[:i]); err == nil {
			tl.num, tl.hasNum = n, true
			rest = strings.TrimLeft(rest[i:], " \t")
		}
	}
	// Optional "-" separator.
	if rest != "" && rest[0] == '-' && (len(rest) == 1 || isSpace(rest[1])) {
		rest = strings.TrimLeft(rest[1:], " \t")
	}

	// The description runs up to the first unescaped "#".
	var b strings.Builder
	cut := -1
	for j := 0; j < len(rest); j++ {
		c := rest[j]
		if c == '\\' && j+1 < len(rest) && (rest[j+1] == '\\' || rest[j+1] == '#') {
			b.WriteByte(rest[j+1])
			j++
			continue
		}
		if c == '#' {
			cut = j
			break
		}
		b.WriteByte(c)
	}
	tl.desc = strings.TrimSpace(b.String())
	if cut < 0 {
		return tl, true
	}
	trailer := strings.TrimSpace(rest[cut+1:])
	word := leadingLetters(trailer)
	lower := strings.ToLower(word)
	switch {
	case strings.HasPrefix(lower, "skip"):
		tl.dir = Skip
	case strings.HasPrefix(lower, "todo"):
		tl.dir = Todo
	}
	if tl.dir == None {
		if note := strings.TrimSpace(unescape(trailer)); note != "" {
			tl.note, tl.hasNote = note, true
		}
		return tl, true
	}
	reason := strings.TrimSpace(trailer[len(word):])
	reason = strings.TrimSpace(strings.TrimPrefix(reason, ":"))
	tl.reason = strings.TrimSpace(unescape(reason))
	return tl, true
}

// unescape turns "\#" into "#" and "\\" into "\". Other backslashes are kept.
func unescape(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) && (s[i+1] == '\\' || s[i+1] == '#') {
			i++
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// parsePragma parses "pragma +name,-name2".
func parsePragma(s string) (map[string]bool, bool) {
	fields := strings.FieldsFunc(s[len("pragma"):], func(r rune) bool { return r == ' ' || r == '\t' || r == ',' })
	out := map[string]bool{}
	for _, f := range fields {
		if len(f) < 2 || (f[0] != '+' && f[0] != '-') {
			return nil, false
		}
		out[f[1:]] = f[0] == '+'
	}
	return out, len(out) > 0
}
