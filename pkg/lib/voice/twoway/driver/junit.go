package driver

import (
	"encoding/xml"
	"fmt"
	"regexp"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

type junitSuites struct {
	Suites []junitSuite `xml:"testsuite"`
}

type junitSuite struct {
	Cases []junitCase `xml:"testcase"`
}

type junitCase struct {
	Name    string        `xml:"name,attr"`
	Time    float64       `xml:"time,attr"`
	Failure *junitMessage `xml:"failure"`
	Error   *junitMessage `xml:"error"`
	Skipped *junitMessage `xml:"skipped"`
}

type junitMessage struct {
	Message string `xml:"message,attr"`
	Text    string `xml:",chardata"`
}

var haveExpectedRe = regexp.MustCompile(`(?s)Have:\s*(.*?)\s*Expected:\s*(.*)`)

// failureText is the text of a failing native test. twoway prints
// "Have: <actual> Expected: <operation> <expected>"; that is kept, collapsed to
// one line. Anything else is the failure message as it came, redacted.
func failureText(m *junitMessage) string {
	body := strings.TrimSpace(m.Text)
	if match := haveExpectedRe.FindStringSubmatch(body); match != nil {
		return redact.String("Have: " + oneLine(match[1]) + " Expected: " + oneLine(match[2]))
	}
	if body == "" {
		body = strings.TrimSpace(m.Message)
	}
	return redact.String(oneLine(body))
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// parseJUnit turns a gotestsum JUnit file into native results, one per test
// case. A failure is fail, an error is error, a skip is skipped, the rest pass.
func parseJUnit(data []byte) ([]common.TestResult, error) {
	var doc junitSuites
	if err := xml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("driver: parse junit: %w", err)
	}
	var out []common.TestResult
	for _, s := range doc.Suites {
		for _, c := range s.Cases {
			out = append(out, c.result())
		}
	}
	return out, nil
}

func (c junitCase) result() common.TestResult {
	status, msg := common.TestStatusPass, ""
	switch {
	case c.Failure != nil:
		status, msg = common.TestStatusFail, failureText(c.Failure)
	case c.Error != nil:
		status, msg = common.TestStatusError, failureText(c.Error)
	case c.Skipped != nil:
		status, msg = common.TestStatusSkipped, failureText(c.Skipped)
	}
	ms := int64(c.Time * 1000)
	return common.TestResult{
		ID: c.Name, Name: c.Name, Status: status, DurationMs: ms,
		Attempts: []common.Attempt{{N: 1, Status: status, DurationMs: ms, Error: msg}},
	}
}

var idRe = map[string]*regexp.Regexp{
	"TransactionID": regexp.MustCompile(`(?m)\bTransactionID:\s*([A-Za-z0-9._-]+)`),
	"ServerCID":     regexp.MustCompile(`(?m)\bServerCID:\s*([A-Za-z0-9._-]+)`),
	"ClientCID":     regexp.MustCompile(`(?m)\bClientCID:\s*([A-Za-z0-9._-]+)`),
}

// callIDs reads the three ids twoway prints when the call is answered.
func callIDs(output string) (tid, server, client string) {
	find := func(k string) string {
		if m := idRe[k].FindStringSubmatch(output); m != nil {
			return m[1]
		}
		return ""
	}
	return find("TransactionID"), find("ServerCID"), find("ClientCID")
}
