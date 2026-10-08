package inventory

import (
	"errors"
	"fmt"
	"path"
	"sort"
	"strings"
)

// ErrUnsupported is returned for a file the parser has no language for.
var ErrUnsupported = errors.New("inventory: unsupported language")

// RawTest is one test as the parser found it, before classification.
type RawTest struct {
	// Name is the test name; nested describe blocks are joined with " > ".
	Name string
	Line int
	// Comments are the comments above the test, on its line and inside its body.
	Comments []string
	// Tags are the tags the language itself declares (pytest marks, JUnit @Tag).
	Tags []string
	// Body is the source of the test, for call-site extraction.
	Body string
	// Benchmark is set for Go benchmarks.
	Benchmark bool
}

// Parsed is the parse of one test file.
type Parsed struct {
	Language string
	Imports  []string
	// BuildTags are the Go build constraint words of the file.
	BuildTags []string
	// Header are the comments before the first line of code; they annotate every test of the file.
	Header []string
	// UsesGlobals is set for a script that calls expect() without importing a framework.
	UsesGlobals bool
	Tests       []RawTest
}

// Parser turns the source of a test file into a Parsed.
type Parser interface {
	Parse(file string, src []byte) (Parsed, error)
}

// NewParser returns the built-in parser for Go, JavaScript, TypeScript, Python,
// Java and promptfoo YAML.
func NewParser() Parser { return lexParser{} }

type lexParser struct{}

// Parse implements Parser.
func (lexParser) Parse(file string, src []byte) (p Parsed, err error) {
	defer func() {
		if r := recover(); r != nil {
			p, err = Parsed{}, fmt.Errorf("inventory: parse %s: %v", file, r)
		}
	}()
	text := string(src)
	ext := lowerExt(file)
	switch {
	case ext == ".go":
		return parseGo(text), nil
	case jsExt[ext]:
		return parseJS(text), nil
	case ext == ".py":
		return parsePython(text), nil
	case ext == ".java":
		return parseJava(text), nil
	case ext == ".yaml" || ext == ".yml":
		return parseYAML(text), nil
	}
	return Parsed{}, fmt.Errorf("%w: %s", ErrUnsupported, path.Base(file))
}

type comment struct {
	start, end    int
	line, endLine int
	text          string
	// alone is set when only whitespace precedes the comment on its line.
	alone bool
}

type source struct {
	text   string
	starts []int
}

func newSource(text string) *source {
	s := &source{text: text, starts: []int{0}}
	for i := 0; i < len(text); i++ {
		if text[i] == '\n' {
			s.starts = append(s.starts, i+1)
		}
	}
	return s
}

// line returns the 1-based line of a byte offset.
func (s *source) line(off int) int {
	return sort.Search(len(s.starts), func(i int) bool { return s.starts[i] > off })
}

func (s *source) lineText(n int) string {
	if n < 1 || n > len(s.starts) {
		return ""
	}
	end := len(s.text)
	if n < len(s.starts) {
		end = s.starts[n] - 1
	}
	return strings.TrimRight(s.text[s.starts[n-1]:end], "\r")
}

// skipQuoted returns the index after the string or character literal that
// starts at i. A single or double quote ends at the end of the line.
func skipQuoted(src string, i int) int {
	q := src[i]
	for j := i + 1; j < len(src); j++ {
		switch c := src[j]; {
		case c == '\\':
			j++
		case c == q:
			return j + 1
		case c == '\n' && q != '`':
			return j
		}
	}
	return len(src)
}

// skipComment returns the index after a // or /* comment starting at i.
func skipComment(src string, i int) (int, bool) {
	if i+1 >= len(src) || src[i] != '/' {
		return i, false
	}
	switch src[i+1] {
	case '/':
		j := strings.IndexByte(src[i:], '\n')
		if j < 0 {
			return len(src), true
		}
		return i + j, true
	case '*':
		j := strings.Index(src[i+2:], "*/")
		if j < 0 {
			return len(src), true
		}
		return i + 2 + j + 2, true
	}
	return i, false
}

// matchClose returns the index of the bracket that closes the one at open, or
// len(src) when the source ends first.
func matchClose(src string, open int) int {
	depth := 0
	for i := open; i < len(src); {
		if end, ok := skipComment(src, i); ok {
			i = end
			continue
		}
		switch src[i] {
		case '"', '\'', '`':
			i = skipQuoted(src, i)
			continue
		case '{', '(', '[':
			depth++
		case '}', ')', ']':
			depth--
			if depth == 0 {
				return i
			}
		}
		i++
	}
	return len(src)
}

// cComments lists every comment of a C-family source.
func cComments(s *source) []comment {
	var out []comment
	src := s.text
	for i := 0; i < len(src); {
		if end, ok := skipComment(src, i); ok {
			ln := s.line(i)
			alone := strings.TrimSpace(src[s.starts[ln-1]:i]) == ""
			out = append(out, comment{start: i, end: end, line: ln, endLine: s.line(max(end-1, i)), text: cleanComment(src[i:end]), alone: alone})
			i = end
			continue
		}
		switch src[i] {
		case '"', '\'', '`':
			i = skipQuoted(src, i)
		default:
			i++
		}
	}
	return out
}

func cleanComment(raw string) string {
	raw = strings.TrimPrefix(raw, "//")
	raw = strings.TrimPrefix(raw, "/*")
	raw = strings.TrimSuffix(raw, "*/")
	lines := strings.Split(raw, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(l), "*"))
	}
	return strings.Join(lines, "\n")
}

// commentsFor gathers the comments that annotate a test that starts at
// startLine: the contiguous block directly above, the comments on its first
// line, and the comments between lo and hi (its body).
func commentsFor(cs []comment, startLine, lo, hi int) []string {
	var out []string
	above := startLine
	for i := len(cs) - 1; i >= 0; i-- {
		c := cs[i]
		if c.alone && c.endLine == above-1 && c.line < startLine {
			out = append(out, c.text)
			above = c.line
		}
	}
	for _, c := range cs {
		if c.line == startLine || (c.start >= lo && c.start < hi) {
			out = append(out, c.text)
		}
	}
	return out
}

// headerComments returns the comments before the first line of code.
func headerComments(s *source, cs []comment) []string {
	var out []string
	pos := 0
	for _, c := range cs {
		if strings.TrimSpace(s.text[pos:c.start]) != "" {
			break
		}
		if !strings.HasPrefix(c.text, "go:") {
			out = append(out, c.text)
		}
		pos = c.end
	}
	return out
}
