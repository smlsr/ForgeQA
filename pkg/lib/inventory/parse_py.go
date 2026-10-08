package inventory

import (
	"regexp"
	"strings"
)

var (
	pyDef       = regexp.MustCompile(`^(\s*)(?:async\s+)?def\s+(test\w*)\s*\(`)
	pyClass     = regexp.MustCompile(`^class\s+(\w+)`)
	pyImport    = regexp.MustCompile(`^\s*import\s+(.+)$`)
	pyFrom      = regexp.MustCompile(`^\s*from\s+([\w.]+)\s+import\b`)
	pyMark      = regexp.MustCompile(`^\s*@pytest\.mark\.(\w+)`)
	pyIgnoreTag = map[string]bool{"parametrize": true, "usefixtures": true, "filterwarnings": true}
)

// pyComment returns the text of the # comment of a line, ignoring # inside strings.
func pyComment(line string) (string, bool) {
	var q byte
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case q != 0:
			if c == '\\' {
				i++
			} else if c == q {
				q = 0
			}
		case c == '"' || c == '\'':
			q = c
		case c == '#':
			return strings.TrimSpace(line[i+1:]), true
		}
	}
	return "", false
}

func indentOf(line string) int {
	n := 0
	for _, c := range line {
		switch c {
		case ' ':
			n++
		case '\t':
			n += 4
		default:
			return n
		}
	}
	return n
}

func parsePython(text string) Parsed {
	lines := strings.Split(text, "\n")
	p := Parsed{Language: "python"}

	for i, l := range lines {
		l = strings.TrimRight(l, "\r")
		lines[i] = l
		if m := pyFrom.FindStringSubmatch(l); m != nil {
			p.Imports = append(p.Imports, m[1])
		} else if m := pyImport.FindStringSubmatch(l); m != nil {
			for _, part := range strings.Split(m[1], ",") {
				mod := strings.Fields(strings.TrimSpace(part))
				if len(mod) > 0 {
					p.Imports = append(p.Imports, mod[0])
				}
			}
		}
	}

	for _, l := range lines {
		t := strings.TrimSpace(l)
		if t == "" {
			continue
		}
		if !strings.HasPrefix(t, "#") {
			break
		}
		p.Header = append(p.Header, strings.TrimSpace(strings.TrimPrefix(t, "#")))
	}

	class := ""
	for i, l := range lines {
		if m := pyClass.FindStringSubmatch(l); m != nil {
			class = m[1]
			continue
		}
		if strings.TrimSpace(l) != "" && indentOf(l) == 0 && !strings.HasPrefix(l, "@") && !strings.HasPrefix(l, "#") {
			class = ""
		}
		m := pyDef.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		defIndent := indentOf(l)
		if defIndent > 0 && class == "" {
			continue
		}
		name := m[2]
		if defIndent > 0 {
			name = class + "::" + name
		}
		t := RawTest{Name: name, Line: i + 1}
		if c, ok := pyComment(l); ok {
			t.Comments = append(t.Comments, c)
		}
		var above []string
		for j := i - 1; j >= 0; j-- {
			prev := strings.TrimSpace(lines[j])
			switch {
			case strings.HasPrefix(prev, "#"):
				above = append(above, strings.TrimSpace(strings.TrimPrefix(prev, "#")))
				continue
			case strings.HasPrefix(prev, "@"):
				if mk := pyMark.FindStringSubmatch(prev); mk != nil && !pyIgnoreTag[mk[1]] {
					t.Tags = append(t.Tags, mk[1])
				}
				continue
			}
			break
		}
		t.Comments = append(t.Comments, above...)

		end := i + 1
		for end < len(lines) && (strings.TrimSpace(lines[end]) == "" || indentOf(lines[end]) > defIndent) {
			end++
		}
		t.Body = strings.Join(lines[i+1:end], "\n")
		for _, bl := range lines[i+1 : end] {
			if c, ok := pyComment(bl); ok {
				t.Comments = append(t.Comments, c)
			}
		}
		if doc, ok := pyDocstring(lines[i+1 : end]); ok {
			t.Comments = append(t.Comments, doc)
		}
		p.Tests = append(p.Tests, t)
	}
	return p
}

func pyDocstring(body []string) (string, bool) {
	for i, l := range body {
		t := strings.TrimSpace(l)
		if t == "" {
			continue
		}
		for _, q := range []string{`"""`, `'''`} {
			if !strings.HasPrefix(t, q) {
				continue
			}
			rest := t[3:]
			if j := strings.Index(rest, q); j >= 0 {
				return rest[:j], true
			}
			doc := []string{rest}
			for _, more := range body[i+1:] {
				if j := strings.Index(more, q); j >= 0 {
					doc = append(doc, more[:j])
					return strings.Join(doc, "\n"), true
				}
				doc = append(doc, more)
			}
			return strings.Join(doc, "\n"), true
		}
		return "", false
	}
	return "", false
}
