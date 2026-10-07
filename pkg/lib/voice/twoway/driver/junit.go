package driver

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

const maxMessageBytes = 500

// NativeDetail is what twoway said about one native test: the value it found
// and the one the template expected, taken from the Have:/Expected: lines of
// the failure text.
type NativeDetail struct {
	Name     string `json:"name"`
	Source   string `json:"source,omitempty"`
	Have     string `json:"have,omitempty"`
	Expected string `json:"expected,omitempty"`
}

type junitCase struct {
	Name    string        `xml:"name,attr"`
	Time    float64       `xml:"time,attr"`
	Failure *junitProblem `xml:"failure"`
	Error   *junitProblem `xml:"error"`
	Skipped *junitProblem `xml:"skipped"`
}

type junitProblem struct {
	Message string `xml:"message,attr"`
	Text    string `xml:",chardata"`
}

type junitSuite struct {
	Cases  []junitCase  `xml:"testcase"`
	Suites []junitSuite `xml:"testsuite"`
}

type junitRoot struct {
	Suites []junitSuite `xml:"testsuite"`
	Cases  []junitCase  `xml:"testcase"`
}

var (
	haveRe     = regexp.MustCompile(`Have:\s*(.*?)\s*(?:\r?\n\s*)?Expected:`)
	expectedRe = regexp.MustCompile(`Expected:[ \t]*([^\r\n]*)`)
)

// ParseJUnit converts a gotestsum JUnit report into one native result per test
// case, with the Have:/Expected: pair of each failing case.
func ParseJUnit(data []byte) ([]common.TestResult, []NativeDetail, error) {
	var root junitRoot
	dec := xml.NewDecoder(bytes.NewReader(data))
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return nil, nil, errors.New("junit: no root element")
		}
		if err != nil {
			return nil, nil, fmt.Errorf("junit: %w", err)
		}
		start, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch start.Name.Local {
		case "testsuites":
			err = dec.DecodeElement(&root, &start)
		case "testsuite":
			var s junitSuite
			err = dec.DecodeElement(&s, &start)
			root.Suites = append(root.Suites, s)
		default:
			err = fmt.Errorf("root element <%s> is not testsuites or testsuite", start.Name.Local)
		}
		if err != nil {
			return nil, nil, fmt.Errorf("junit: %w", err)
		}
		break
	}
	cases := append([]junitCase(nil), root.Cases...)
	var walk func(junitSuite)
	walk = func(s junitSuite) {
		cases = append(cases, s.Cases...)
		for _, c := range s.Suites {
			walk(c)
		}
	}
	for _, s := range root.Suites {
		walk(s)
	}

	results := make([]common.TestResult, 0, len(cases))
	var details []NativeDetail
	for _, c := range cases {
		status, text := common.TestStatusPass, ""
		switch {
		case c.Error != nil:
			status, text = common.TestStatusError, c.Error.text()
		case c.Failure != nil:
			status, text = common.TestStatusFail, c.Failure.text()
		case c.Skipped != nil:
			status = common.TestStatusSkipped
		}
		results = append(results, nativeResult(c.Name, status, int64(math.Round(c.Time*1000)), text))
		if have, expected, ok := haveExpected(text); ok {
			details = append(details, NativeDetail{Name: c.Name, Have: have, Expected: expected})
		}
	}
	return results, details, nil
}

func (p *junitProblem) text() string {
	if t := strings.TrimSpace(p.Text); t != "" {
		return t
	}
	return strings.TrimSpace(p.Message)
}

func haveExpected(text string) (have, expected string, ok bool) {
	h := haveRe.FindStringSubmatch(text)
	e := expectedRe.FindStringSubmatch(text)
	if h == nil || e == nil {
		return "", "", false
	}
	return clip(redact.String(strings.TrimSpace(h[1])), maxMessageBytes), clip(redact.String(strings.TrimSpace(e[1])), maxMessageBytes), true
}

func nativeResult(name string, status common.TestStatus, ms int64, text string) common.TestResult {
	at := common.Attempt{N: 1, Status: status, DurationMs: ms}
	if text != "" {
		at.Error = clip(redact.String(text), maxMessageBytes)
	}
	return common.TestResult{ID: "twoway/" + name, Name: name, Status: status, DurationMs: ms, Attempts: []common.Attempt{at}}
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
