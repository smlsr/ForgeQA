package observe

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// forbiddenAttr matches attribute and field names that routinely carry a
// credential. Names are lower-cased and '-' and '.' become '_' before matching.
var forbiddenAttr = regexp.MustCompile(`(^|_)(authorization|proxy_authorization|cookie|set_cookie|password|passwd|secret|token|api_key|apikey|private_key|credentials?|session_id|bearer)($|_)`)

// IsForbiddenAttribute reports whether an assertion may not name the attribute.
func IsForbiddenAttribute(name string) bool {
	n := strings.NewReplacer("-", "_", ".", "_").Replace(strings.ToLower(strings.TrimSpace(name)))
	return forbiddenAttr.MatchString(n)
}

// Validate checks an assertion before any source is queried. Every error wraps
// ErrInvalidAssertion; a credential-bearing attribute wraps ErrForbiddenAttribute.
func Validate(a Assertion) error {
	kinds, ok := sourceKinds[a.Source]
	if !ok {
		return invalidf("unknown source %q", a.Source)
	}
	switch a.Kind {
	case KindLog, KindMetric, KindStat, KindTrace:
	default:
		return invalidf("unknown kind %q", a.Kind)
	}
	if !slices.Contains(kinds, a.Kind) {
		return invalidf("source %s cannot answer %s assertions", a.Source, a.Kind)
	}
	if strings.TrimSpace(a.Query) == "" {
		return invalidf("query is required")
	}
	if err := validateExpect(a); err != nil {
		return err
	}
	return nil
}

func validateExpect(a Assertion) error {
	e := a.Expect
	if !e.Present && !e.Absent && e.Count == nil && e.Value == nil && e.Percentile == nil && len(e.Fields) == 0 {
		return invalidf("expect needs present, absent, count, value, percentile or fields")
	}
	if e.Present && e.Absent {
		return invalidf("expect cannot require both present and absent")
	}
	if e.Count != nil {
		if _, ok := normalizeOp(e.Count.Op); !ok {
			return invalidf("count op %q is not one of ==, !=, >, >=, <, <=", e.Count.Op)
		}
		if e.Count.N < 0 {
			return invalidf("count n must not be negative")
		}
	}
	numeric := a.Kind == KindMetric || a.Kind == KindStat
	if e.Value != nil {
		if !numeric {
			return invalidf("value applies to metric and stat assertions, not %s", a.Kind)
		}
		if _, ok := normalizeOp(e.Value.Op); !ok {
			return invalidf("value op %q is not one of ==, !=, >, >=, <, <=", e.Value.Op)
		}
	}
	if e.Percentile != nil {
		if a.Kind != KindMetric {
			return invalidf("percentile applies to metric assertions, not %s", a.Kind)
		}
		if e.Percentile.P <= 0 || e.Percentile.P > 100 {
			return invalidf("percentile p must be in (0, 100]")
		}
		if _, ok := normalizeOp(e.Percentile.Op); !ok {
			return invalidf("percentile op %q is not one of ==, !=, >, >=, <, <=", e.Percentile.Op)
		}
	}
	if len(e.Fields) > 0 {
		if numeric {
			return invalidf("fields apply to log and trace assertions, not %s", a.Kind)
		}
		keys := make([]string, 0, len(e.Fields))
		for k := range e.Fields {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if strings.TrimSpace(k) == "" {
				return invalidf("field names must not be empty")
			}
			if IsForbiddenAttribute(k) {
				return fmt.Errorf("%w: %q may carry a credential and is never read into evidence", ErrForbiddenAttribute, k)
			}
			if re := e.Fields[k].Regex; re != "" {
				if _, err := regexp.Compile(re); err != nil {
					return invalidf("field %q regex does not compile: %v", k, err)
				}
			}
		}
	}
	return nil
}

func invalidf(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidAssertion, fmt.Sprintf(format, args...))
}

// normalizeOp maps the accepted spellings of a comparison onto ==, !=, >, >=, < and <=.
func normalizeOp(op string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(op)) {
	case "==", "=", "eq":
		return "==", true
	case "!=", "ne":
		return "!=", true
	case ">", "gt":
		return ">", true
	case ">=", "\u2265", "gte", "ge":
		return ">=", true
	case "<", "lt":
		return "<", true
	case "<=", "\u2264", "lte", "le":
		return "<=", true
	}
	return "", false
}

func compare(got float64, op string, want float64) bool {
	switch op {
	case "==":
		return got == want
	case "!=":
		return got != want
	case ">":
		return got > want
	case ">=":
		return got >= want
	case "<":
		return got < want
	case "<=":
		return got <= want
	}
	return false
}
