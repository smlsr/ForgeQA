package runners

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// MaxMessage caps the failure message kept for one test.
const MaxMessage = 2000

// TestCase is one test read from a junit file.
type TestCase struct {
	// Class is the junit classname: a package, a class or a file.
	Class string
	// Name is the test name.
	Name       string
	Status     common.TestStatus
	DurationMs int64
	// Message is the failure or error text, empty for a pass.
	Message string
	// Properties are the junit <property> pairs of the test case.
	Properties map[string]string
}

// ID is the stable test id: class and name.
func (c TestCase) ID() string {
	if c.Class == "" {
		return c.Name
	}
	return c.Class + "." + c.Name
}

type xmlCase struct {
	Class   string      `xml:"classname,attr"`
	Name    string      `xml:"name,attr"`
	Time    string      `xml:"time,attr"`
	Failure *xmlProblem `xml:"failure"`
	Error   *xmlProblem `xml:"error"`
	Skipped *xmlProblem `xml:"skipped"`
	Props   []struct {
		Name  string `xml:"name,attr"`
		Value string `xml:"value,attr"`
	} `xml:"properties>property"`
}

type xmlProblem struct {
	Message string `xml:"message,attr"`
	Body    string `xml:",chardata"`
}

func (p *xmlProblem) text() string {
	if p == nil {
		return ""
	}
	if m := strings.TrimSpace(p.Message); m != "" {
		return truncate(m)
	}
	return truncate(strings.TrimSpace(p.Body))
}

func truncate(s string) string {
	if len(s) <= MaxMessage {
		return s
	}
	return s[:MaxMessage]
}

// ParseJUnit reads every <testcase> of a junit document, nested <testsuite>
// elements included. A document without a testcase returns an empty slice and
// no error; a document that is not XML returns an error.
func ParseJUnit(data []byte) ([]TestCase, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = false
	var out []TestCase
	seenRoot := false
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("runners: junit: %w", err)
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		seenRoot = true
		if se.Name.Local != "testcase" {
			continue
		}
		var xc xmlCase
		if err := dec.DecodeElement(&xc, &se); err != nil {
			return nil, fmt.Errorf("runners: junit: %w", err)
		}
		out = append(out, xc.toCase())
	}
	if !seenRoot {
		return nil, errors.New("runners: junit: empty document")
	}
	return out, nil
}

func (x xmlCase) toCase() TestCase {
	c := TestCase{Class: x.Class, Name: x.Name, Status: common.TestStatusPass}
	if f, err := strconv.ParseFloat(strings.TrimSpace(x.Time), 64); err == nil && f > 0 {
		c.DurationMs = int64(f * 1000)
	}
	switch {
	case x.Failure != nil:
		c.Status, c.Message = common.TestStatusFail, x.Failure.text()
	case x.Error != nil:
		c.Status, c.Message = common.TestStatusError, x.Error.text()
	case x.Skipped != nil:
		c.Status, c.Message = common.TestStatusSkipped, x.Skipped.text()
	}
	if len(x.Props) > 0 {
		c.Properties = make(map[string]string, len(x.Props))
		for _, p := range x.Props {
			c.Properties[p.Name] = p.Value
		}
	}
	return c
}

// MarshalJUnit renders test cases as a junit document with one testsuite per class.
func MarshalJUnit(cases []TestCase) ([]byte, error) {
	type problem struct {
		Message string `xml:"message,attr,omitempty"`
		Body    string `xml:",chardata"`
	}
	type tcase struct {
		XMLName xml.Name `xml:"testcase"`
		Class   string   `xml:"classname,attr"`
		Name    string   `xml:"name,attr"`
		Time    string   `xml:"time,attr"`
		Failure *problem `xml:"failure,omitempty"`
		Error   *problem `xml:"error,omitempty"`
		Skipped *problem `xml:"skipped,omitempty"`
	}
	type tsuite struct {
		XMLName  xml.Name `xml:"testsuite"`
		Name     string   `xml:"name,attr"`
		Tests    int      `xml:"tests,attr"`
		Failures int      `xml:"failures,attr"`
		Errors   int      `xml:"errors,attr"`
		Skipped  int      `xml:"skipped,attr"`
		Cases    []tcase  `xml:"testcase"`
	}
	type tsuites struct {
		XMLName xml.Name `xml:"testsuites"`
		Suites  []*tsuite
	}
	var doc tsuites
	index := map[string]*tsuite{}
	for _, c := range cases {
		s, ok := index[c.Class]
		if !ok {
			s = &tsuite{Name: c.Class}
			index[c.Class] = s
			doc.Suites = append(doc.Suites, s)
		}
		tc := tcase{Class: c.Class, Name: c.Name, Time: strconv.FormatFloat(float64(c.DurationMs)/1000, 'f', 3, 64)}
		s.Tests++
		switch c.Status {
		case common.TestStatusFail:
			tc.Failure = &problem{Message: firstLine(c.Message), Body: c.Message}
			s.Failures++
		case common.TestStatusError:
			tc.Error = &problem{Message: firstLine(c.Message), Body: c.Message}
			s.Errors++
		case common.TestStatusSkipped:
			tc.Skipped = &problem{Message: firstLine(c.Message)}
			s.Skipped++
		}
		s.Cases = append(s.Cases, tc)
	}
	body, err := xml.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("runners: marshal junit: %w", err)
	}
	return append([]byte(xml.Header), body...), nil
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return s
}
