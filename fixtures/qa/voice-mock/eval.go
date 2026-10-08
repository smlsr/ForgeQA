package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

type template struct {
	Name  string     `json:"name"`
	Tests []testCase `json:"tests"`
}

type testCase struct {
	Name      string `json:"name"`
	Source    string `json:"source"`
	Location  string `json:"location"`
	ValueType string `json:"valueType"`
	Operation string `json:"operation"`
	Expected  string `json:"expected"`
}

var negative = map[string]bool{"!=": true, "NotContains": true, "NotContainsI": true}

// evaluate resolves the location in the source artifact and applies the operation. It returns
// the value it compared, for the failure message.
func (tc testCase) evaluate(a artifacts, id ids) (string, bool) {
	root := a.source(tc.Source)
	if root == nil {
		return "unknown source " + tc.Source, false
	}
	loc := strings.NewReplacer("{APP.TransactionID}", id.TransactionID, "{APP.ServerCID}", id.ServerCID, "{APP.ClientCID}", id.ClientCID).Replace(tc.Location)
	values := resolve(root, tokens(loc))
	switch tc.Operation {
	case "ISNULL":
		return show(values), len(values) == 0
	case "NOTNULL":
		return show(values), len(values) > 0
	}
	if len(values) == 0 {
		return "<missing>", negative[tc.Operation]
	}
	for _, v := range values {
		ok := compare(tc, v)
		if negative[tc.Operation] && !ok {
			return fmt.Sprint(v), false
		}
		if !negative[tc.Operation] && ok {
			return fmt.Sprint(v), true
		}
	}
	return show(values), negative[tc.Operation]
}

func show(values []any) string {
	if len(values) == 0 {
		return "<missing>"
	}
	return fmt.Sprint(values[0])
}

// tokens splits a location on dots outside brackets; a bracket stays on its segment.
func tokens(loc string) []string {
	var out []string
	depth, start := 0, 0
	for i, r := range loc {
		switch r {
		case '[':
			depth++
		case ']':
			depth--
		case '.':
			if depth == 0 {
				out = append(out, loc[start:i])
				start = i + 1
			}
		}
	}
	return append(out, loc[start:])
}

func resolve(cur any, segs []string) []any {
	if len(segs) == 0 {
		if cur == nil {
			return nil
		}
		return []any{cur}
	}
	name, idx, hasIdx := strings.Cut(segs[0], "[")
	idx = strings.TrimSuffix(idx, "]")
	m, ok := cur.(map[string]any)
	if !ok {
		return nil
	}
	next, ok := m[name]
	if !ok {
		return nil
	}
	if !hasIdx {
		return resolve(next, segs[1:])
	}
	switch c := next.(type) {
	case []any:
		if idx == "" {
			var out []any
			for _, e := range c {
				out = append(out, resolve(e, segs[1:])...)
			}
			return out
		}
		if n, err := strconv.Atoi(idx); err == nil && n >= 0 && n < len(c) {
			return resolve(c[n], segs[1:])
		}
	case map[string]any:
		if e, ok := c[idx]; ok {
			return resolve(e, segs[1:])
		}
	}
	return nil
}

func compare(tc testCase, v any) bool {
	switch tc.ValueType {
	case "int", "int32", "int64":
		got, ok := v.(float64)
		if !ok {
			if i, isInt := v.(int); isInt {
				got, ok = float64(i), true
			}
		}
		return ok && number(tc.Operation, got, tc.Expected)
	case "bool":
		b, ok := v.(bool)
		return ok && tc.Operation == "=" && strconv.FormatBool(b) == tc.Expected
	}
	return text(tc.Operation, fmt.Sprint(v), tc.Expected)
}

func number(op string, got float64, expected string) bool {
	if op == "Range" {
		lo, hi, ok := strings.Cut(expected, ",")
		l, e1 := strconv.ParseFloat(strings.TrimSpace(lo), 64)
		h, e2 := strconv.ParseFloat(strings.TrimSpace(hi), 64)
		return ok && e1 == nil && e2 == nil && got >= l && got <= h
	}
	want, err := strconv.ParseFloat(expected, 64)
	if err != nil {
		return false
	}
	switch op {
	case "=":
		return got == want
	case "<":
		return got < want
	case ">":
		return got > want
	case "<=":
		return got <= want
	case ">=":
		return got >= want
	}
	return false
}

func text(op, got, expected string) bool {
	switch op {
	case "=":
		return got == expected
	case "!=":
		return got != expected
	case "Contains":
		return strings.Contains(got, expected)
	case "NotContains":
		return !strings.Contains(got, expected)
	case "ContainsI":
		return strings.Contains(strings.ToLower(got), strings.ToLower(expected))
	case "NotContainsI":
		return !strings.Contains(strings.ToLower(got), strings.ToLower(expected))
	case "ContainsAnyI":
		for _, alt := range strings.Split(expected, "|") {
			if strings.Contains(strings.ToLower(got), strings.ToLower(alt)) {
				return true
			}
		}
	case "RegexMatch":
		re, err := regexp.Compile(expected)
		return err == nil && re.MatchString(got)
	}
	return false
}
