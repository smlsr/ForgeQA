package inventory

import (
	"regexp"
	"strings"
)

var (
	jsImportFrom = regexp.MustCompile(`(?s)\bimport\s+(?:[^'";]*?\s+from\s+)?['"]([^'"]+)['"]`)
	jsRequire    = regexp.MustCompile(`\brequire\(\s*['"]([^'"]+)['"]\s*\)`)
	jsExpect     = regexp.MustCompile(`\bexpect\(`)
)

var (
	jsTestNames     = map[string]bool{"test": true, "it": true, "specify": true, "bench": true}
	jsDescribeNames = map[string]bool{"describe": true, "suite": true, "context": true}
	jsModifiers     = map[string]bool{
		"only": true, "skip": true, "todo": true, "fixme": true, "concurrent": true, "serial": true,
		"parallel": true, "slow": true, "fails": true, "sequential": true, "failing": true, "describe": true,
	}
)

type jsScope struct {
	name  string
	depth int
}

func isIdentStart(c byte) bool {
	return c == '_' || c == '$' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func isIdentChar(c byte) bool { return isIdentStart(c) || (c >= '0' && c <= '9') }

func skipSpace(src string, i int) int {
	for i < len(src) && (src[i] == ' ' || src[i] == '\t' || src[i] == '\n' || src[i] == '\r') {
		i++
	}
	return i
}

func readIdent(src string, i int) (string, int) {
	j := i
	for j < len(src) && isIdentChar(src[j]) {
		j++
	}
	return src[i:j], j
}

// readTitle reads a string literal at i and returns its text and the index after it.
func readTitle(src string, i int) (string, int, bool) {
	if i >= len(src) || (src[i] != '\'' && src[i] != '"' && src[i] != '`') {
		return "", i, false
	}
	end := skipQuoted(src, i)
	if end-1 <= i || src[end-1] != src[i] {
		return "", i, false
	}
	return src[i+1 : end-1], end, true
}

// jsCall is a recognised describe or test call.
type jsCall struct {
	describe bool
	title    string
	open     int // index of the call's "("
	next     int // index after the title literal
}

// readCall recognises describe("t", ...), test.skip("t", ...), it.each(rows)("t", ...)
// and test.describe.serial("t", ...) at the identifier that starts at i.
func readCall(src string, i int) (jsCall, bool) {
	name, j := readIdent(src, i)
	var c jsCall
	switch {
	case jsTestNames[name]:
	case jsDescribeNames[name]:
		c.describe = true
	default:
		return c, false
	}
	for j < len(src) && src[j] == '.' {
		word, k := readIdent(src, j+1)
		switch {
		case word == "each":
			k = skipSpace(src, k)
			if k >= len(src) || src[k] != '(' {
				return c, false
			}
			k = matchClose(src, k) + 1
		case jsModifiers[word]:
			if word == "describe" {
				c.describe = true
			}
		default:
			return c, false
		}
		j = k
	}
	j = skipSpace(src, j)
	if j >= len(src) || src[j] != '(' {
		return c, false
	}
	c.open = j
	title, next, ok := readTitle(src, skipSpace(src, j+1))
	if !ok {
		return c, false
	}
	c.title, c.next = title, next
	return c, true
}

func parseJS(text string) Parsed {
	s := newSource(text)
	cs := cComments(s)
	p := Parsed{Language: "javascript", Header: headerComments(s, cs)}
	for _, m := range jsImportFrom.FindAllStringSubmatch(text, -1) {
		p.Imports = append(p.Imports, m[1])
	}
	for _, m := range jsRequire.FindAllStringSubmatch(text, -1) {
		p.Imports = append(p.Imports, m[1])
	}
	p.UsesGlobals = jsExpect.MatchString(text) && len(p.Imports) == 0

	var scopes []jsScope
	pending, hasPending := "", false
	depth := 0
	for i := 0; i < len(text); {
		if end, ok := skipComment(text, i); ok {
			i = end
			continue
		}
		c := text[i]
		switch {
		case c == '"' || c == '\'' || c == '`':
			i = skipQuoted(text, i)
		case c == '{':
			depth++
			if hasPending {
				scopes = append(scopes, jsScope{name: pending, depth: depth})
				pending, hasPending = "", false
			}
			i++
		case c == '}':
			depth--
			for len(scopes) > 0 && scopes[len(scopes)-1].depth > depth {
				scopes = scopes[:len(scopes)-1]
			}
			i++
		case isIdentStart(c) && (i == 0 || (!isIdentChar(text[i-1]) && text[i-1] != '.')):
			call, ok := readCall(text, i)
			if !ok {
				_, i = readIdent(text, i)
				continue
			}
			if call.describe {
				pending, hasPending = call.title, true
				i = call.next
				continue
			}
			end := matchClose(text, call.open)
			names := make([]string, 0, len(scopes)+1)
			for _, sc := range scopes {
				names = append(names, sc.name)
			}
			names = append(names, call.title)
			line := s.line(i)
			p.Tests = append(p.Tests, RawTest{
				Name:     strings.Join(names, " > "),
				Line:     line,
				Comments: commentsFor(cs, line, call.open, end),
				Body:     text[call.open:min(end+1, len(text))],
			})
			i = min(end+1, len(text))
		default:
			i++
		}
	}
	return p
}
