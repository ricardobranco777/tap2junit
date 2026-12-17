// SPDX-License-Identifier: BSD-2-Clause

package tap

import (
	"bufio"
	"fmt"
	"io"
	"maps"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Parse reads TAP from r. It returns one Document per concatenated stream (usually
// exactly one); an empty input returns one empty Document.
//
// Malformed TAP is never an error: the parser works around it and records Problems on
// the Document. The only errors returned are read errors from r.
//
// Lines of any length are accepted.
func Parse(r io.Reader) ([]*Document, error) {
	p := &parser{}
	p.newStream()
	br := bufio.NewReaderSize(r, 64<<10)
	first := true
	for {
		line, err := br.ReadString('\n')
		if len(line) > 0 {
			line = strings.TrimSuffix(line, "\n")
			line = strings.TrimSuffix(line, "\r")
			if first {
				line = strings.TrimPrefix(line, "\ufeff")
				first = false
			}
			p.lineNo++
			p.handle(line)
		}
		if err != nil {
			if err == io.EOF {
				break
			}
			return nil, err
		}
	}
	p.endStream()
	return p.docs, nil
}

// frame is one nesting level (one indentation width) of a stream.
type frame struct {
	indent    int
	doc       *Document
	firstLine int
	last      int        // last test number
	lastTP    *TestPoint // most recent test point at this level
	hasName   bool       // a "# Subtest:" header is waiting to name the next thing
	name      string
	subs      []pendingSub // closed child streams waiting for their closing test point
	planAtEnd bool         // the plan came after at least one test
}

type pendingSub struct {
	doc  *Document
	line int
}

type stream struct {
	frames  []*frame
	started bool // a TAP line has been seen, so frames[0].indent is known
	bailed  bool
	yamlHdr bool // already reported "YAML without version" for this stream
}

func (s *stream) root() *frame { return s.frames[0] }

func (s *stream) top() *frame { return s.frames[len(s.frames)-1] }

type yamlState struct {
	tp        *TestPoint
	indent    int
	startLine int
	lines     []string
}

// candidate is the test point that a YAML block may directly follow.
type candidate struct {
	tp     *TestPoint
	indent int
}

type parser struct {
	docs   []*Document
	lineNo int
	st     *stream
	yaml   *yamlState
	cand   *candidate
}

func (p *parser) newStream() {
	doc := &Document{Version: 12}
	p.st = &stream{frames: []*frame{{indent: -1, doc: doc, firstLine: p.lineNo + 1}}}
	p.yaml = nil
	p.cand = nil
}

func (p *parser) problem(doc *Document, line int, kind string, args ...any) {
	doc.Problems = append(doc.Problems, Problem{Line: line, Kind: kind, Msg: fmt.Sprintf(kind, args...)})
}

// handle processes one input line (without its line ending).
func (p *parser) handle(line string) {
	indent, text := splitIndent(line)
	trimmed := strings.TrimRight(text, " \t")

	if y := p.yaml; y != nil {
		switch {
		case trimmed == "..." && indent == y.indent:
			y.lines = append(y.lines, "...")
			p.closeYAML(true)
			return
		case trimmed != "" && indent < y.indent:
			// A less-indented line: the block was never closed. Parse the line as TAP.
			p.closeYAML(false)
		default:
			y.lines = append(y.lines, stripIndent(line, y.indent))
			return
		}
	}
	if trimmed == "" {
		return
	}

	st := p.st
	if c := p.cand; c != nil && trimmed == "---" && indent > c.indent && !st.bailed {
		p.yaml = &yamlState{tp: c.tp, indent: indent, startLine: p.lineNo, lines: []string{"---"}}
		p.cand = nil
		return
	}
	p.cand = nil

	pl := classify(trimmed)

	// A TAP version line at the stream's own indentation starts a new stream.
	if pl.kind == kindVersion && st.started && indent <= st.root().indent {
		p.endStream()
		st = p.st
	}
	if st.bailed {
		st.root().doc.Extra = append(st.root().doc.Extra, line)
		return
	}

	switch pl.kind {
	case kindVersion:
		p.onVersion(indent, pl.text)
	case kindPlan:
		p.onPlan(indent, pl.plan)
	case kindTest:
		p.onTest(indent, pl.test)
	case kindHeader:
		p.onHeader(indent, pl.text)
	case kindBail:
		p.onBail(indent, pl.text)
	case kindPragma:
		f := p.frameFor(indent)
		if f.doc.Pragmas == nil {
			f.doc.Pragmas = map[string]bool{}
		}
		maps.Copy(f.doc.Pragmas, pl.pragmas)
	case kindComment:
		f := p.frameFor(indent)
		if f.lastTP != nil && !f.planAtEnd {
			f.lastTP.Comments = append(f.lastTP.Comments, strings.TrimRight(pl.text, " \t"))
		} else {
			f.doc.Comments = append(f.doc.Comments, strings.TrimRight(pl.text, " \t"))
		}
	default:
		f := p.frameFor(indent)
		f.doc.Extra = append(f.doc.Extra, line)
	}
}

// start records the stream's own indentation the first time a TAP line is seen.
func (s *stream) start(indent int) {
	if !s.started {
		s.started = true
		s.root().indent = indent
	}
}

// frameFor returns the frame a line at this indentation belongs to, without creating
// or closing any frame. It's used for lines that don't structure the stream.
func (p *parser) frameFor(indent int) *frame {
	fs := p.st.frames
	for i := len(fs) - 1; i > 0; i-- {
		if fs[i].indent <= indent {
			return fs[i]
		}
	}
	return fs[0]
}

// structFrame returns the frame for a line that does structure the stream (a plan, a
// test point or a header): deeper frames are closed when the line is less indented, and
// a new child frame is opened when it is more indented.
func (p *parser) structFrame(indent int) *frame {
	st := p.st
	st.start(indent)
	for len(st.frames) > 1 && st.top().indent > indent {
		p.popFrame()
	}
	top := st.top()
	if indent > top.indent {
		top = p.pushFrame(indent)
	}
	return top
}

func (p *parser) pushFrame(indent int) *frame {
	st := p.st
	parent := st.top()
	child := &frame{
		indent:    indent,
		firstLine: p.lineNo,
		doc:       &Document{Version: st.root().doc.Version},
	}
	if parent.hasName { // a "# Subtest:" header at the parent's level names the child
		child.doc.Name = parent.name
		parent.hasName = false
	}
	st.frames = append(st.frames, child)
	return child
}

// popFrame closes the innermost frame; its document waits in the parent for the
// parent-level test point that closes the subtest.
func (p *parser) popFrame() {
	st := p.st
	f := st.top()
	p.flushSubs(f)
	p.finishDoc(f)
	st.frames = st.frames[:len(st.frames)-1]
	parent := st.top()
	parent.subs = append(parent.subs, pendingSub{doc: f.doc, line: f.firstLine})
}

// flushSubs handles closed subtests that never got a closing test point: they are
// attached to a made-up failing test point so their results aren't lost.
func (p *parser) flushSubs(f *frame) {
	if len(f.subs) == 0 {
		return
	}
	line := f.subs[0].line
	sub := mergeSubs(f.subs)
	f.subs = nil
	f.last++
	tp := &TestPoint{Number: f.last, Description: sub.Name, Subtest: sub, Line: line}
	f.doc.Tests = append(f.doc.Tests, tp)
	p.problem(f.doc, line, MsgSubtestUnclosed)
}

// mergeSubs joins several closed child streams into one. That only happens with odd
// input (for example a stray unindented line in the middle of a subtest).
func mergeSubs(subs []pendingSub) *Document {
	d := subs[0].doc
	for _, s := range subs[1:] {
		o := s.doc
		if d.Name == "" {
			d.Name = o.Name
		}
		if d.Plan == nil {
			d.Plan = o.Plan
		}
		d.Tests = append(d.Tests, o.Tests...)
		d.Comments = append(d.Comments, o.Comments...)
		d.Extra = append(d.Extra, o.Extra...)
		d.Problems = append(d.Problems, o.Problems...)
	}
	return d
}

// finishDoc runs the checks that need the whole document.
func (p *parser) finishDoc(f *frame) {
	d := f.doc
	if p.st.bailed {
		return
	}
	switch {
	case d.Plan == nil:
		p.problem(d, f.firstLine, MsgNoPlan)
	case d.Plan.End != len(d.Tests):
		p.problem(d, d.Plan.Line, MsgPlanCount, d.Plan.End, len(d.Tests))
	}
}

// endStream closes everything that's open, stores the stream's document and starts a
// new stream.
func (p *parser) endStream() {
	if p.yaml != nil {
		p.closeYAML(false)
	}
	st := p.st
	for len(st.frames) > 1 {
		p.popFrame()
	}
	root := st.root()
	p.flushSubs(root)
	p.finishDoc(root)
	p.docs = append(p.docs, root.doc)
	p.newStream()
}

func (p *parser) onVersion(indent int, raw string) {
	st := p.st
	if st.started && indent > st.root().indent {
		p.problem(p.frameFor(indent).doc, p.lineNo, MsgVersionInSubtest)
		return
	}
	st.start(indent)
	d := st.root().doc
	d.VersionRaw = raw
	switch raw {
	case "13":
		d.Version = 13
	case "14":
		d.Version = 14
	default:
		d.Version = 14
		p.problem(d, p.lineNo, MsgBadVersion, raw)
	}
}

func (p *parser) onPlan(indent int, pl planLine) {
	f := p.structFrame(indent)
	d := f.doc
	if d.Plan != nil {
		p.problem(d, p.lineNo, MsgMultiplePlans)
		return
	}
	d.Plan = &Plan{Start: pl.start, End: pl.end, SkipAll: pl.skipAll, Reason: pl.reason, Line: p.lineNo}
	if pl.start != 1 {
		p.problem(d, p.lineNo, MsgPlanStart, pl.start)
	}
	f.planAtEnd = len(d.Tests) > 0
}

func (p *parser) onTest(indent int, tl testLine) {
	f := p.structFrame(indent)
	tp := &TestPoint{
		OK:          tl.ok,
		Description: tl.desc,
		Directive:   tl.dir,
		Reason:      tl.reason,
		Line:        p.lineNo,
	}
	if tl.hasNum {
		tp.Number = tl.num
		if tl.num != f.last+1 {
			p.problem(f.doc, p.lineNo, MsgTestNumber, tl.num, f.last+1)
		}
	} else {
		tp.Number = f.last + 1
	}
	f.last = tp.Number
	if tl.hasNote {
		tp.Comments = append(tp.Comments, tl.note)
	}
	if f.hasName { // a header right before a leaf test names it
		if tp.Description == "" {
			tp.Description = f.name
		}
		f.hasName = false
	}
	if len(f.subs) > 0 {
		sub := mergeSubs(f.subs)
		f.subs = nil
		if sub.Name == "" {
			sub.Name = tp.Description
		}
		tp.Subtest = sub
	}
	f.doc.Tests = append(f.doc.Tests, tp)
	f.lastTP = tp
	p.cand = &candidate{tp: tp, indent: indent}
}

func (p *parser) onHeader(indent int, name string) {
	st := p.st
	st.start(indent)
	for len(st.frames) > 1 && st.top().indent > indent {
		p.popFrame()
	}
	top := st.top()
	if indent > top.indent {
		// Placement (a): the header is the first line of the child stream. If the parent
		// already has a header waiting (placement (b)), pushFrame uses that one for the
		// child's name and this header names the next leaf inside the child.
		parentHadName := top.hasName
		child := p.pushFrame(indent)
		if parentHadName {
			child.hasName, child.name = true, name
		} else {
			child.doc.Name = name
		}
		return
	}
	top.hasName, top.name = true, name
}

func (p *parser) onBail(indent int, reason string) {
	st := p.st
	st.start(indent)
	f := p.frameFor(indent)
	b := &BailOut{Reason: reason, Line: p.lineNo}
	f.doc.BailOut = b
	if root := st.root(); root.doc.BailOut == nil {
		root.doc.BailOut = b
	}
	st.bailed = true
}

// closeYAML finishes the open YAML block. closed says whether its "..." line was seen.
func (p *parser) closeYAML(closed bool) {
	y := p.yaml
	p.yaml = nil
	st := p.st
	lines := y.lines
	if !closed {
		for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
			lines = lines[:len(lines)-1]
		}
		p.problem(st.root().doc, y.startLine, MsgYAMLUnclosed)
	}
	if st.root().doc.VersionRaw == "" && !st.yamlHdr {
		st.yamlHdr = true
		p.problem(st.root().doc, y.startLine, MsgYAMLNoVersion)
	}
	y.tp.YAMLRaw = strings.Join(lines, "\n")
	if len(lines) <= maxYAMLLines {
		y.tp.YAML = decodeYAML(y.tp.YAMLRaw)
	}
}

// maxYAMLLines is the longest YAML block that gets decoded. Longer blocks keep their raw
// text but YAML stays nil: the yaml library checks for duplicate keys in quadratic time,
// so a block with hundreds of thousands of keys would take minutes.
const maxYAMLLines = 5000

// decodeYAML decodes a block into a map. It returns nil if the text isn't a YAML
// mapping or can't be decoded.
func decodeYAML(raw string) (m map[string]any) {
	defer func() {
		if recover() != nil {
			m = nil
		}
	}()
	var out map[string]any
	if err := yaml.Unmarshal([]byte(raw), &out); err != nil {
		return nil
	}
	return out
}
