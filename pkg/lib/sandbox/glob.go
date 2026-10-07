package sandbox

import (
	"regexp"
	"strings"
	"sync"
)

var globCache sync.Map

// globMatch matches name against pattern. ** matches any run of characters
// including /, * matches any run except /, ? matches one character except /.
// A leading "**/" also matches no directory at all.
func globMatch(pattern, name string) bool {
	re, ok := globCache.Load(pattern)
	if !ok {
		var sb strings.Builder
		sb.WriteString("^")
		for i := 0; i < len(pattern); i++ {
			switch c := pattern[i]; {
			case c == '*' && i+1 < len(pattern) && pattern[i+1] == '*':
				i++
				if i+1 < len(pattern) && pattern[i+1] == '/' {
					i++
					sb.WriteString("(?:.*/)?")
				} else {
					sb.WriteString(".*")
				}
			case c == '*':
				sb.WriteString("[^/]*")
			case c == '?':
				sb.WriteString("[^/]")
			default:
				sb.WriteString(regexp.QuoteMeta(string(c)))
			}
		}
		sb.WriteString("$")
		re = regexp.MustCompile(sb.String())
		globCache.Store(pattern, re)
	}
	return re.(*regexp.Regexp).MatchString(name)
}

func matchAny(patterns []string, name string) bool {
	for _, p := range patterns {
		if globMatch(p, name) {
			return true
		}
	}
	return false
}

// hostMatches reports whether host is on an allow-list of exact names and
// `*.suffix` patterns, the same rule cmd/qa-egress applies.
func hostMatches(allow []string, host string) bool {
	h := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
	if h == "" {
		return false
	}
	for _, a := range allow {
		a = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(a)), ".")
		switch {
		case a == "":
		case strings.HasPrefix(a, "*."):
			if strings.HasSuffix(h, a[1:]) {
				return true
			}
		case a == h:
			return true
		}
	}
	return false
}
