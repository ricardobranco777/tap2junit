// SPDX-License-Identifier: BSD-2-Clause

package junit

import (
	"encoding/xml"
	"strings"
)

// The wire types are what actually gets marshalled. They mirror the public types, but:
//
//   - every string has been through sanitize, and the caller's tree is left untouched;
//   - text content is escaped by escapeText instead of by encoding/xml, which would write
//     every newline as "&#xA;" and every quote as "&#39;", making failure messages
//     unreadable in the raw XML. (Attribute values are still escaped by encoding/xml, as
//     they must be.)

type wireSuites struct {
	XMLName  xml.Name    `xml:"testsuites"`
	Name     string      `xml:"name,attr,omitempty"`
	Tests    int         `xml:"tests,attr"`
	Failures int         `xml:"failures,attr"`
	Errors   int         `xml:"errors,attr"`
	Time     SuiteTime   `xml:"time,attr"`
	Suites   []wireSuite `xml:"testsuite"`
}

type wireSuite struct {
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
	Properties *wireProps `xml:"properties,omitempty"`
	Testcases  []wireCase `xml:"testcase"`
	SystemOut  text       `xml:"system-out,omitempty"`
	SystemErr  text       `xml:"system-err,omitempty"`
}

// wireProps exists because encoding/xml writes the parent of a "a>b" path even when there
// is nothing to put in it; a nil pointer is really omitted.
type wireProps struct {
	Property []Property `xml:"property"`
}

type wireCase struct {
	Name      string      `xml:"name,attr"`
	Classname string      `xml:"classname,attr"`
	Time      CaseTime    `xml:"time,attr"`
	Skipped   *wireResult `xml:"skipped,omitempty"`
	Failure   *wireResult `xml:"failure,omitempty"`
	Error     *wireResult `xml:"error,omitempty"`
	SystemOut text        `xml:"system-out,omitempty"`
	SystemErr text        `xml:"system-err,omitempty"`
}

type wireResult struct {
	Message string
	Type    string
	Body    string
}

// MarshalXML writes <name message=".." type="..">body</name>.
func (r *wireResult) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	if r.Message != "" {
		start.Attr = append(start.Attr, xml.Attr{Name: xml.Name{Local: "message"}, Value: r.Message})
	}
	if r.Type != "" {
		start.Attr = append(start.Attr, xml.Attr{Name: xml.Name{Local: "type"}, Value: r.Type})
	}
	return e.EncodeElement(rawText{escapeText(r.Body)}, start)
}

// text is an element whose only content is text.
type text string

// MarshalXML writes <name>text</name>.
func (t text) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return e.EncodeElement(rawText{escapeText(string(t))}, start)
}

// rawText is element content that is written as it is (it must already be escaped).
type rawText struct {
	Inner string `xml:",innerxml"`
}

// escapeText escapes the characters that must be escaped in XML text content: & < > and
// carriage returns (which a parser would otherwise turn into newlines). Quotes, tabs and
// newlines stay as they are, which keeps YAML bodies readable.
func escapeText(s string) string {
	if !strings.ContainsAny(s, "&<>\r") {
		return s
	}
	return textEscaper.Replace(s)
}

var textEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\r", "&#xD;")

// toWire converts s, sanitizing every string.
func (s *Testsuites) toWire() *wireSuites {
	w := &wireSuites{
		Name:     sanitize(s.Name),
		Tests:    s.Tests,
		Failures: s.Failures,
		Errors:   s.Errors,
		Time:     s.Time,
		Suites:   make([]wireSuite, len(s.Suites)),
	}
	for i := range s.Suites {
		ts := &s.Suites[i]
		ws := wireSuite{
			Name:      sanitize(ts.Name),
			Tests:     ts.Tests,
			Failures:  ts.Failures,
			Errors:    ts.Errors,
			Skipped:   ts.Skipped,
			Time:      ts.Time,
			Timestamp: sanitize(ts.Timestamp),
			Hostname:  sanitize(ts.Hostname),
			Package:   sanitize(ts.Package),
			SystemOut: text(sanitize(ts.SystemOut)),
			SystemErr: text(sanitize(ts.SystemErr)),
			Testcases: make([]wireCase, len(ts.Testcases)),
		}
		if len(ts.Properties) > 0 {
			ws.Properties = &wireProps{}
			for _, p := range ts.Properties {
				ws.Properties.Property = append(ws.Properties.Property, Property{Name: sanitize(p.Name), Value: sanitize(p.Value)})
			}
		}
		for j := range ts.Testcases {
			tc := &ts.Testcases[j]
			ws.Testcases[j] = wireCase{
				Name:      sanitize(tc.Name),
				Classname: sanitize(tc.Classname),
				Time:      tc.Time,
				Skipped:   wireOf(tc.Skipped),
				Failure:   wireOf(tc.Failure),
				Error:     wireOf(tc.Error),
				SystemOut: text(sanitize(tc.SystemOut)),
				SystemErr: text(sanitize(tc.SystemErr)),
			}
		}
		w.Suites[i] = ws
	}
	return w
}

func wireOf(r *Result) *wireResult {
	if r == nil {
		return nil
	}
	return &wireResult{Message: sanitize(r.Message), Type: sanitize(r.Type), Body: sanitize(r.Body)}
}
