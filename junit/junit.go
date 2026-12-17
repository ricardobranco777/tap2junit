// SPDX-License-Identifier: BSD-2-Clause

package junit

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strconv"
)

// Testsuites is the root element of a JUnit report.
//
// It has no "skipped" attribute: the Jenkins schema doesn't allow one here.
type Testsuites struct {
	XMLName  xml.Name    `xml:"testsuites"`
	Name     string      `xml:"name,attr,omitempty"`
	Tests    int         `xml:"tests,attr"`
	Failures int         `xml:"failures,attr"`
	Errors   int         `xml:"errors,attr"`
	Time     SuiteTime   `xml:"time,attr"`
	Suites   []Testsuite `xml:"testsuite"`
}

// Testsuite is one <testsuite> element.
type Testsuite struct {
	XMLName    xml.Name   `xml:"testsuite"`
	Name       string     `xml:"name,attr"`
	Tests      int        `xml:"tests,attr"`
	Failures   int        `xml:"failures,attr"`
	Errors     int        `xml:"errors,attr"`
	Skipped    int        `xml:"skipped,attr"`
	Time       SuiteTime  `xml:"time,attr"`
	Timestamp  string     `xml:"timestamp,attr,omitempty"`
	Hostname   string     `xml:"hostname,attr,omitempty"`
	Package    string     `xml:"package,attr,omitempty"`
	Properties []Property `xml:"properties>property,omitempty"`
	Testcases  []Testcase `xml:"testcase"`
	SystemOut  string     `xml:"system-out,omitempty"`
	SystemErr  string     `xml:"system-err,omitempty"`
}

// Property is a <property> inside <properties>.
type Property struct {
	Name  string `xml:"name,attr"`
	Value string `xml:"value,attr"`
}

// Testcase is one <testcase> element. At most one of Skipped, Failure and Error is
// normally set.
type Testcase struct {
	Name      string   `xml:"name,attr"`
	Classname string   `xml:"classname,attr"`
	Time      CaseTime `xml:"time,attr"`
	Skipped   *Result  `xml:"skipped,omitempty"`
	Failure   *Result  `xml:"failure,omitempty"`
	Error     *Result  `xml:"error,omitempty"`
	SystemOut string   `xml:"system-out,omitempty"`
	SystemErr string   `xml:"system-err,omitempty"`
}

// Result is the content of <skipped>, <failure> and <error>.
type Result struct {
	Message string `xml:"message,attr,omitempty"`
	Type    string `xml:"type,attr,omitempty"`
	Body    string `xml:",chardata"`
}

// SuiteTime is a duration in seconds on <testsuites> and <testsuite>. The Jenkins schema
// allows at most 3 decimals there, so it's always written as "%.3f".
type SuiteTime float64

// CaseTime is a duration in seconds on <testcase>. It's written as "%.6f" because
// `node --test` reports sub-millisecond durations.
type CaseTime float64

// MarshalXMLAttr implements xml.MarshalerAttr.
func (t SuiteTime) MarshalXMLAttr(name xml.Name) (xml.Attr, error) {
	return xml.Attr{Name: name, Value: strconv.FormatFloat(float64(t), 'f', 3, 64)}, nil
}

// UnmarshalXMLAttr implements xml.UnmarshalerAttr.
func (t *SuiteTime) UnmarshalXMLAttr(attr xml.Attr) error {
	f, err := strconv.ParseFloat(attr.Value, 64)
	*t = SuiteTime(f)
	return err
}

// MarshalXMLAttr implements xml.MarshalerAttr.
func (t CaseTime) MarshalXMLAttr(name xml.Name) (xml.Attr, error) {
	return xml.Attr{Name: name, Value: strconv.FormatFloat(float64(t), 'f', 6, 64)}, nil
}

// UnmarshalXMLAttr implements xml.UnmarshalerAttr.
func (t *CaseTime) UnmarshalXMLAttr(attr xml.Attr) error {
	f, err := strconv.ParseFloat(attr.Value, 64)
	*t = CaseTime(f)
	return err
}

// Recount recomputes every count and every time from the testcases, so they can't
// disagree with the content. Times are summed unrounded, in document order, and only
// rounded when written.
func (s *Testsuites) Recount() {
	s.Tests, s.Failures, s.Errors = 0, 0, 0
	var total float64
	for i := range s.Suites {
		ts := &s.Suites[i]
		ts.Tests, ts.Failures, ts.Errors, ts.Skipped = len(ts.Testcases), 0, 0, 0
		var sum float64
		for j := range ts.Testcases {
			tc := &ts.Testcases[j]
			sum += float64(tc.Time)
			if tc.Failure != nil {
				ts.Failures++
			}
			if tc.Error != nil {
				ts.Errors++
			}
			if tc.Skipped != nil {
				ts.Skipped++
			}
		}
		ts.Time = SuiteTime(sum)
		total += sum
		s.Tests += ts.Tests
		s.Failures += ts.Failures
		s.Errors += ts.Errors
	}
	s.Time = SuiteTime(total)
}

// Root selects the root element that Write produces.
type Root int

// The possible root elements.
const (
	RootTestsuites Root = iota // <testsuites> (default)
	RootTestsuite              // a single <testsuite>, for tools that expect one
)

// WriteOptions controls Write.
type WriteOptions struct {
	Compact bool // no indentation or newlines between elements
	Root    Root
}

// Write writes the XML declaration, then the document (indented by 2 spaces unless
// opts.Compact), then a newline. All text is made safe for XML 1.0 first; s itself is not
// modified.
//
// With RootTestsuite, s must hold exactly one suite, which is written as the root.
func Write(w io.Writer, s *Testsuites, opts WriteOptions) error {
	var v any
	clean := s.toWire()
	switch opts.Root {
	case RootTestsuites:
		v = clean
	case RootTestsuite:
		if len(clean.Suites) != 1 {
			return fmt.Errorf("junit: root testsuite needs exactly 1 suite, have %d", len(clean.Suites))
		}
		v = &clean.Suites[0]
	default:
		return errors.New("junit: unknown root element")
	}
	if _, err := io.WriteString(w, xml.Header); err != nil {
		return err
	}
	enc := xml.NewEncoder(w)
	if !opts.Compact {
		enc.Indent("", "  ")
	}
	if err := enc.Encode(v); err != nil {
		return err
	}
	if err := enc.Close(); err != nil {
		return err
	}
	_, err := io.WriteString(w, "\n")
	return err
}
