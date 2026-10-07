package verifiers

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"reflect"
	"strconv"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

const (
	maxMessageBytes = 500
	maxValueBytes   = 200
)

type junitSuite struct {
	Cases  []junitCase  `xml:"testcase"`
	Suites []junitSuite `xml:"testsuite"`
}

type junitCase struct {
	Name      string        `xml:"name,attr"`
	ClassName string        `xml:"classname,attr"`
	Time      float64       `xml:"time,attr"`
	Failure   *junitProblem `xml:"failure"`
	Error     *junitProblem `xml:"error"`
	Skipped   *junitProblem `xml:"skipped"`
}

type junitProblem struct {
	Message string `xml:"message,attr"`
	Type    string `xml:"type,attr"`
	Text    string `xml:",chardata"`
}

type junitRoot struct {
	Suites []junitSuite `xml:"testsuite"`
	Cases  []junitCase  `xml:"testcase"`
}

// ParseJUnit converts a junit XML report, either a <testsuites> or a single
// <testsuite> root, to one TestResult per test case. The ids are prefixed with
// the verifier name so they stay unique across verifiers.
func ParseJUnit(verifier string, data []byte) ([]common.TestResult, error) {
	var root junitRoot
	dec := xml.NewDecoder(bytes.NewReader(data))
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return nil, errors.New("junit: no root element")
		}
		if err != nil {
			return nil, fmt.Errorf("junit: %w", err)
		}
		start, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch start.Name.Local {
		case "testsuites":
			if err := dec.DecodeElement(&root, &start); err != nil {
				return nil, fmt.Errorf("junit: %w", err)
			}
		case "testsuite":
			var s junitSuite
			if err := dec.DecodeElement(&s, &start); err != nil {
				return nil, fmt.Errorf("junit: %w", err)
			}
			root.Suites = append(root.Suites, s)
		default:
			return nil, fmt.Errorf("junit: root element <%s> is not testsuites or testsuite", start.Name.Local)
		}
		break
	}
	var cases []junitCase
	var walk func(s junitSuite)
	walk = func(s junitSuite) {
		cases = append(cases, s.Cases...)
		for _, c := range s.Suites {
			walk(c)
		}
	}
	for _, s := range root.Suites {
		walk(s)
	}
	cases = append(cases, root.Cases...)

	out := make([]common.TestResult, 0, len(cases))
	for _, c := range cases {
		name := c.Name
		if c.ClassName != "" {
			name = c.ClassName + "." + c.Name
		}
		ms := int64(math.Round(c.Time * 1000))
		status, msg := common.TestStatusPass, ""
		switch {
		case c.Error != nil:
			status, msg = common.TestStatusError, c.Error.describe()
		case c.Failure != nil:
			status, msg = common.TestStatusFail, c.Failure.describe()
		case c.Skipped != nil:
			status = common.TestStatusSkipped
		}
		out = append(out, newResult(verifier+"/"+name, name, status, ms, msg))
	}
	return out, nil
}

func (p *junitProblem) describe() string {
	msg := strings.TrimSpace(p.Message)
	if msg == "" {
		msg = strings.TrimSpace(p.Text)
	}
	if msg == "" {
		msg = p.Type
	}
	return msg
}

func newResult(id, name string, status common.TestStatus, ms int64, errMsg string) common.TestResult {
	at := common.Attempt{N: 1, Status: status, DurationMs: ms}
	if errMsg != "" {
		at.Error = clip(redact.String(errMsg), maxMessageBytes)
	}
	return common.TestResult{ID: id, Name: name, Status: status, DurationMs: ms, Attempts: []common.Attempt{at}}
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

// EvalAsserts decodes a json output and evaluates its assert entries, one
// TestResult each. A document that is not valid json fails every assert.
func EvalAsserts(verifier, output string, doc []byte, asserts []Assert) []common.TestResult {
	var v any
	parseErr := json.Unmarshal(doc, &v)
	out := make([]common.TestResult, 0, len(asserts))
	for _, a := range asserts {
		name := output + ": " + a.describe()
		id := verifier + "/" + output + "/" + a.Path + " " + a.Op
		if parseErr != nil {
			out = append(out, newResult(id, name, common.TestStatusError, 0, "output is not valid json"))
			continue
		}
		ok, msg := a.eval(v)
		status := common.TestStatusPass
		if !ok {
			status = common.TestStatusFail
		}
		out = append(out, newResult(id, name, status, 0, msg))
	}
	return out
}

func (a Assert) describe() string {
	if a.Op == OpExists {
		return a.Path + " exists"
	}
	return a.Path + " " + a.Op + " " + show(a.Expected)
}

func (a Assert) eval(doc any) (bool, string) {
	segs, err := parseJSONPath(a.Path)
	if err != nil {
		return false, err.Error()
	}
	got, found := lookup(doc, segs)
	if a.Op == OpExists {
		if found {
			return true, ""
		}
		return false, fmt.Sprintf("expected %s to exist, it is missing", a.Path)
	}
	if !found {
		return false, fmt.Sprintf("expected %s %s, %s is missing", a.Op, show(a.Expected), a.Path)
	}
	fail := func() (bool, string) {
		if a.Op == OpEq || a.Op == OpEqEq {
			return false, fmt.Sprintf("expected %s got %s", show(a.Expected), show(got))
		}
		return false, fmt.Sprintf("expected %s %s got %s", a.Op, show(a.Expected), show(got))
	}
	switch a.Op {
	case OpEq, OpEqEq:
		if equal(got, a.Expected) {
			return true, ""
		}
	case OpNe:
		if !equal(got, a.Expected) {
			return true, ""
		}
	case OpLt, OpLe, OpGt, OpGe:
		g, ok := got.(float64)
		want, _ := a.Expected.(float64)
		if !ok {
			return false, fmt.Sprintf("expected %s %s got %s, which is not a number", a.Op, show(a.Expected), show(got))
		}
		if (a.Op == OpLt && g < want) || (a.Op == OpLe && g <= want) || (a.Op == OpGt && g > want) || (a.Op == OpGe && g >= want) {
			return true, ""
		}
	case OpContains:
		if contains(got, a.Expected) {
			return true, ""
		}
		return false, fmt.Sprintf("expected %s to contain %s, got %s", a.Path, show(a.Expected), show(got))
	}
	return fail()
}

func equal(a, b any) bool {
	if fa, ok := a.(float64); ok {
		fb, ok := b.(float64)
		return ok && fa == fb
	}
	return reflect.DeepEqual(a, b)
}

func contains(got, want any) bool {
	switch g := got.(type) {
	case string:
		w, ok := want.(string)
		return ok && strings.Contains(g, w)
	case []any:
		for _, e := range g {
			if equal(e, want) {
				return true
			}
		}
	case map[string]any:
		w, ok := want.(string)
		if !ok {
			return false
		}
		_, has := g[w]
		return has
	}
	return false
}

func show(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return clip(string(b), maxValueBytes)
}

type segment struct {
	key   string
	index int
	isIdx bool
}

// parseJSONPath accepts $ followed by .key, ['key'], ["key"] and [n] steps.
func parseJSONPath(p string) ([]segment, error) {
	bad := func(why string) error { return fmt.Errorf("path %q: %s", p, why) }
	if !strings.HasPrefix(p, "$") {
		return nil, bad("must start with $")
	}
	var segs []segment
	for i := 1; i < len(p); {
		switch p[i] {
		case '.':
			j := i + 1
			for j < len(p) && p[j] != '.' && p[j] != '[' {
				j++
			}
			if j == i+1 {
				return nil, bad("empty key after .")
			}
			segs = append(segs, segment{key: p[i+1 : j]})
			i = j
		case '[':
			end := strings.IndexByte(p[i:], ']')
			if end < 0 {
				return nil, bad("missing ]")
			}
			inner := p[i+1 : i+end]
			i += end + 1
			if len(inner) >= 2 && (inner[0] == '\'' || inner[0] == '"') && inner[len(inner)-1] == inner[0] {
				segs = append(segs, segment{key: inner[1 : len(inner)-1]})
				continue
			}
			n, err := strconv.Atoi(inner)
			if err != nil || n < 0 {
				return nil, bad("index " + inner + " must be a non-negative integer or a quoted key")
			}
			segs = append(segs, segment{index: n, isIdx: true})
		default:
			return nil, bad(fmt.Sprintf("unexpected %q", p[i]))
		}
	}
	return segs, nil
}

func lookup(doc any, segs []segment) (any, bool) {
	cur := doc
	for _, s := range segs {
		if s.isIdx {
			arr, ok := cur.([]any)
			if !ok || s.index >= len(arr) {
				return nil, false
			}
			cur = arr[s.index]
			continue
		}
		obj, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		if cur, ok = obj[s.key]; !ok {
			return nil, false
		}
	}
	return cur, true
}
