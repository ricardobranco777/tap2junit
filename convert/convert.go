// SPDX-License-Identifier: BSD-2-Clause

package convert

import (
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ricardobranco777/tap2junit/junit"
	"github.com/ricardobranco777/tap2junit/tap"
)

// Convert turns parsed TAP into a JUnit report, one <testsuite> per input (plus one per
// subtest with the Suites mode). The mapping rules are described in the README and in
// docs/COMPATIBILITY.md.
//
// All counts and times are computed last, by junit.Testsuites.Recount.
func Convert(inputs []Input, opts Options) *junit.Testsuites {
	if opts.Separator == "" {
		opts.Separator = " / "
	}
	out := &junit.Testsuites{}
	for _, in := range inputs {
		c := &converter{opts: opts}
		out.Suites = append(out.Suites, c.input(in)...)
	}
	out.Recount()
	return out
}

// suiteBuilder is a testsuite under construction.
type suiteBuilder struct {
	ts   junit.Testsuite
	out  []string // lines for <system-out>
	errs []string // lines for <system-err>
}

type converter struct {
	opts     Options
	rootName string
	suites   []*suiteBuilder
}

// counts is what a subtree contributed: testcases and failures/errors.
type counts struct{ cases, bad int }

func (n *counts) add(o counts) {
	n.cases += o.cases
	n.bad += o.bad
}

func (c *converter) newSuite(name string) *suiteBuilder {
	sb := &suiteBuilder{}
	sb.ts.Name = name
	if !c.opts.Timestamp.IsZero() {
		sb.ts.Timestamp = c.opts.Timestamp.UTC().Format(time.RFC3339)
	}
	sb.ts.Hostname = c.opts.Hostname
	sb.ts.Package = c.opts.Package
	c.suites = append(c.suites, sb)
	return sb
}

// input converts one input (rule 1).
func (c *converter) input(in Input) []junit.Testsuite {
	name := c.opts.SuiteName
	if name == "" {
		name = in.Name
	}
	if name == "" {
		name = "tap"
	}
	c.rootName = name
	root := c.newSuite(name)
	for _, d := range in.Docs {
		c.doc(d, root, nil, true)
	}
	out := make([]junit.Testsuite, len(c.suites))
	for i, sb := range c.suites {
		ts := sb.ts
		ts.SystemOut = strings.Join(sb.out, "\n")
		ts.SystemErr = strings.Join(sb.errs, "\n")
		out[i] = ts
	}
	return out
}

// subtestName is the name of the subtest closed by tp.
func subtestName(sub *tap.Document, tp *tap.TestPoint) string {
	switch {
	case sub.Name != "":
		return sub.Name
	case tp.Description != "":
		return tp.Description
	}
	return "subtest " + strconv.Itoa(tp.Number)
}

// doc adds the content of one document to sb. top is true for whole streams, false for
// subtests. path is the chain of enclosing subtest names.
func (c *converter) doc(d *tap.Document, sb *suiteBuilder, path []string, top bool) counts {
	var n counts
	for _, tp := range d.Tests {
		if tp.Subtest == nil {
			n.add(c.testcase(sb, path, tp, nil))
			continue
		}
		sub := tp.Subtest
		childPath := append(slices.Clone(path), subtestName(sub, tp))
		target := sb
		if c.opts.Subtests == Suites {
			target = c.newSuite(strings.Join(append([]string{c.rootName}, childPath...), c.opts.Separator))
		}
		sn := c.doc(sub, target, childPath, false)

		// Rule 4: the test point that closes a subtest isn't a test of its own, unless it
		// would hide something: the subtest produced nothing, or it failed although none
		// of its tests did.
		if sn.cases == 0 || (!tp.OK && sn.bad == 0) {
			var skip *string
			if sub.Plan != nil && sub.Plan.SkipAll && len(sub.Tests) == 0 && tp.OK && tp.Directive == tap.None {
				skip = &sub.Plan.Reason
			}
			n.add(c.testcase(sb, path, tp, skip))
		}
		n.add(sn)
	}

	planAsTestcase := top || c.opts.Subtests == Suites
	if top {
		c.skipAll(d, sb)
		c.bailOut(d, sb)
	}
	for _, p := range d.Problems {
		if planAsTestcase && (p.Kind == tap.MsgNoPlan || p.Kind == tap.MsgPlanCount) {
			// Rule 6.
			sb.ts.Testcases = append(sb.ts.Testcases, junit.Testcase{
				Name: "plan", Classname: c.classname(sb, nil),
				Error: &junit.Result{Message: p.Msg, Type: "plan"},
			})
			n.cases++
			n.bad++
			continue
		}
		// Rule 8.
		sb.errs = append(sb.errs, fmt.Sprintf("line %d: %s", p.Line, p.Msg))
	}
	// Rule 9.
	sb.out = append(sb.out, d.Comments...)
	sb.out = append(sb.out, d.Extra...)
	return n
}

// skipAll implements rule 7: "1..0 # SKIP reason".
func (c *converter) skipAll(d *tap.Document, sb *suiteBuilder) {
	if d.Plan == nil || !d.Plan.SkipAll || len(d.Tests) > 0 {
		return
	}
	sb.ts.Testcases = append(sb.ts.Testcases, junit.Testcase{
		Name: sb.ts.Name, Classname: c.classname(sb, nil),
		Skipped: &junit.Result{Message: d.Plan.Reason},
	})
}

// bailOut implements rule 5.
func (c *converter) bailOut(d *tap.Document, sb *suiteBuilder) {
	if d.BailOut == nil {
		return
	}
	msg := d.BailOut.Reason
	if msg == "" {
		msg = "Bail out!"
	}
	sb.ts.Testcases = append(sb.ts.Testcases, junit.Testcase{
		Name: "Bail out!", Classname: c.classname(sb, nil),
		Error: &junit.Result{Message: msg, Type: "bailout"},
	})
}

// classname is the testcase classname: the configured one, or the suite name, followed
// (when flattening) by the subtest path.
func (c *converter) classname(sb *suiteBuilder, path []string) string {
	base := c.opts.Classname
	if base == "" {
		base = sb.ts.Name
	}
	if c.opts.Subtests == Flatten && len(path) > 0 {
		return strings.Join(append([]string{base}, path...), c.opts.Separator)
	}
	return base
}

// nameAndClass implements rule 2.
func (c *converter) nameAndClass(sb *suiteBuilder, subs []string, tp *tap.TestPoint) (name, class string) {
	if c.opts.ClassnameFromPath && strings.Contains(tp.Description, "/") {
		p := strings.TrimLeft(path.Clean(tp.Description), "/")
		dir, file := path2split(p)
		if file != "" && dir != "" {
			return file, strings.ReplaceAll(dir, "/", ".")
		}
		if file != "" {
			return file, c.classname(sb, subs)
		}
	}
	name = strconv.Itoa(tp.Number)
	if tp.Description != "" {
		name += " - " + tp.Description
	}
	return name, c.classname(sb, subs)
}

// path2split splits "a/b/c" into "a/b" and "c".
func path2split(p string) (dir, file string) {
	dir, file = path.Split(p)
	return strings.TrimRight(dir, "/"), file
}

// testcase adds tp to sb as a <testcase> (rule 3). skip, if not nil, marks the test as
// skipped with that reason (used for subtests planned as "1..0 # SKIP reason").
func (c *converter) testcase(sb *suiteBuilder, classPath []string, tp *tap.TestPoint, skip *string) counts {
	name, class := c.nameAndClass(sb, classPath, tp)
	tc := junit.Testcase{
		Name:      name,
		Classname: class,
		Time:      junit.CaseTime(durationSeconds(tp.YAML)),
	}
	comments := strings.Join(tp.Comments, "\n")
	var n counts
	n.cases = 1

	todoFails := tp.Directive == tap.Todo && !tp.OK && c.opts.TodoAsFailure
	switch {
	case skip != nil:
		tc.Skipped = &junit.Result{Message: *skip}
	case tp.Directive == tap.Skip:
		tc.Skipped = &junit.Result{Message: tp.Reason}
	case tp.Directive == tap.Todo && !tp.OK && !todoFails:
		msg := "TODO"
		if tp.Reason != "" {
			msg += ": " + tp.Reason
		}
		tc.Skipped = &junit.Result{Message: msg}
	case tp.OK:
		if tp.Directive == tap.Todo {
			msg := "TODO passed unexpectedly"
			if tp.Reason != "" {
				msg += ": " + tp.Reason
			}
			tc.SystemOut = msg
		}
	default:
		msg := firstString(tp.YAML, "", "message", "error")
		if msg == "" {
			msg = tp.Description
		}
		if msg == "" {
			msg = "failed"
		}
		// The body is the YAML block. Plain TAP has none, so the comments that follow
		// the "not ok" line (a traceback, for example) are the details of the failure
		// and become the body, which is where JUnit viewers show them. With a YAML
		// block, the comments stay in <system-err>.
		body := tp.YAMLRaw
		if body == "" {
			body, comments = comments, ""
		}
		if crashed(tp.YAML) {
			tc.Error = &junit.Result{Message: msg, Type: "crashed", Body: body}
		} else {
			tc.Failure = &junit.Result{Message: msg, Type: firstString(tp.YAML, "fail", "severity", "failureType"), Body: body}
		}
		n.bad = 1
		tc.SystemErr = comments
		comments = ""
	}
	if comments != "" {
		if tc.SystemOut != "" {
			tc.SystemOut += "\n"
		}
		tc.SystemOut += comments
	}
	sb.ts.Testcases = append(sb.ts.Testcases, tc)
	return n
}
