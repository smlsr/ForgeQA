package code

import (
	"fmt"
	"regexp"
	"strings"
)

// lexicalParser reads TypeScript, JavaScript, Python and Java line by line.
// It finds definitions, call sites and imports without building a syntax tree,
// which is enough for the impact walk and needs no cgo. Tree-sitter replaces it
// in the integration build.
type lexicalParser struct{}

func (lexicalParser) Name() string    { return "lexical" }
func (lexicalParser) Version() string { return "lexical-1" }

var (
	reJSFunc   = regexp.MustCompile(`^(?:export\s+)?(?:default\s+)?(?:async\s+)?function\s*\*?\s*([A-Za-z_$][\w$]*)`)
	reJSClass  = regexp.MustCompile(`^(?:export\s+)?(?:default\s+)?(?:abstract\s+)?class\s+([A-Za-z_$][\w$]*)`)
	reTSType   = regexp.MustCompile(`^(?:export\s+)?(?:declare\s+)?(interface|enum|type)\s+([A-Za-z_$][\w$]*)`)
	reJSArrow  = regexp.MustCompile(`^(?:export\s+)?(?:const|let|var)\s+([A-Za-z_$][\w$]*)\s*(?::[^=]+)?=\s*(?:async\s*)?(?:function\b|\([^)]*\)?\s*(?::[^=]+)?=>|[A-Za-z_$][\w$]*\s*=>|\(\s*$)`)
	reJSMethod = regexp.MustCompile(`^(?:(?:public|private|protected|static|async|readonly|override|get|set)\s+)*([A-Za-z_$][\w$]*)\s*(?:<[^>]*>)?\s*\([^)]*\)?[^;]*\{\s*$`)

	rePyDef   = regexp.MustCompile(`^(\s*)(?:async\s+)?def\s+(\w+)`)
	rePyClass = regexp.MustCompile(`^(\s*)class\s+(\w+)`)

	reJavaType   = regexp.MustCompile(`^(?:@\w+(?:\([^)]*\))?\s+)*(?:(?:public|private|protected|abstract|static|final|sealed|non-sealed|strictfp)\s+)*(class|interface|enum|record)\s+(\w+)`)
	reJavaMethod = regexp.MustCompile(`^(?:@\w+(?:\([^)]*\))?\s+)*(?:(?:public|private|protected|static|final|abstract|synchronized|native|default)\s+)*(?:<[^>]+>\s*)?([\w.]+(?:<[^>(]*>)?(?:\[\])*)\s+(\w+)\s*\([^;]*\{\s*$`)
	reJavaCtor   = regexp.MustCompile(`^(?:(?:public|private|protected)\s+)?(\w+)\s*\([^;]*\{\s*$`)

	reCall = regexp.MustCompile(`([A-Za-z_$][\w$]*)\s*\(`)
	reJSX  = regexp.MustCompile(`(?:^|[^\w$])<([A-Z][\w$]*)`)

	reJSImport   = regexp.MustCompile(`(?s)(?:^|[\s;])(?:import|export)\s+(?:[\w*${}\s,]*?\s+from\s+)?["']([^"'\n]+)["']`)
	reJSRequire  = regexp.MustCompile(`(?:require|import)\s*\(\s*["']([^"'\n]+)["']\s*\)`)
	rePyImport   = regexp.MustCompile(`^\s*import\s+([\w.,\s]+?)\s*(?:#.*)?$`)
	rePyFrom     = regexp.MustCompile(`^\s*from\s+(\.*[\w.]*)\s+import\b`)
	reJavaImport = regexp.MustCompile(`^\s*import\s+(?:static\s+)?([\w.*]+)\s*;`)
)

var notCalls = map[string]bool{
	"if": true, "for": true, "while": true, "switch": true, "catch": true, "function": true, "return": true,
	"typeof": true, "sizeof": true, "def": true, "class": true, "elif": true, "with": true, "synchronized": true,
	"await": true, "yield": true, "assert": true, "throw": true, "new": true, "else": true, "super": true, "this": true,
	"not": true, "and": true, "or": true, "in": true, "is": true, "lambda": true, "print": true,
}

var notMethods = map[string]bool{
	"if": true, "for": true, "while": true, "switch": true, "catch": true, "function": true, "return": true,
	"else": true, "do": true, "try": true, "finally": true, "with": true, "synchronized": true, "new": true, "throw": true,
}

func (lexicalParser) Parse(lang Language, path string, src []byte) (FileIndex, error) {
	switch lang {
	case TypeScript, JavaScript, Python, Java:
	default:
		return FileIndex{}, fmt.Errorf("code: lexical parser cannot read %s", lang)
	}
	raw := strings.Split(strings.ReplaceAll(string(src), "\r\n", "\n"), "\n")
	code := stripLines(lang, raw)
	out := FileIndex{Path: path, Lang: lang}
	if lang == Python {
		out.Symbols = pySymbols(path, code)
	} else {
		out.Symbols = braceSymbols(lang, path, code)
	}
	declared := map[int]string{}
	for _, s := range out.Symbols {
		declared[s.Line] = s.Name
	}
	for i, line := range code {
		skip := declared[i+1]
		for _, m := range reCall.FindAllStringSubmatch(line, -1) {
			name := m[1]
			if notCalls[name] {
				continue
			}
			if name == skip {
				skip = ""
				continue
			}
			out.Calls = append(out.Calls, Call{Name: name, Line: i + 1})
		}
		if lang == TypeScript || lang == JavaScript {
			for _, m := range reJSX.FindAllStringSubmatch(line, -1) {
				out.Calls = append(out.Calls, Call{Name: m[1], Line: i + 1})
			}
		}
	}
	out.Imports = dedupe(lexImports(lang, string(src), raw))
	return out, nil
}

// stripLines blanks comments and the inside of string literals so brace
// counting and call matching never see them. Line numbers are kept.
func stripLines(lang Language, raw []string) []string {
	out := make([]string, len(raw))
	inBlock := false
	triple := ""
	for i, line := range raw {
		var b strings.Builder
		for j := 0; j < len(line); j++ {
			c := line[j]
			rest := line[j:]
			switch {
			case inBlock:
				if strings.HasPrefix(rest, "*/") {
					inBlock = false
					j++
				}
				b.WriteByte(' ')
			case triple != "":
				if strings.HasPrefix(rest, triple) {
					triple = ""
					j += 2
				}
				b.WriteByte(' ')
			case lang == Python && (strings.HasPrefix(rest, `"""`) || strings.HasPrefix(rest, `'''`)):
				triple = rest[:3]
				j += 2
				b.WriteByte(' ')
			case lang == Python && c == '#':
				j = len(line)
			case lang != Python && strings.HasPrefix(rest, "//"):
				j = len(line)
			case lang != Python && strings.HasPrefix(rest, "/*"):
				inBlock = true
				j++
				b.WriteByte(' ')
			case c == '"' || c == '\'' || (c == '`' && lang != Python && lang != Java):
				b.WriteByte(c)
				k := j + 1
				for k < len(line) && line[k] != c {
					if line[k] == '\\' {
						k++
					}
					b.WriteByte(' ')
					k++
				}
				if k < len(line) {
					b.WriteByte(c)
				}
				j = k
			default:
				b.WriteByte(c)
			}
		}
		out[i] = b.String()
	}
	return out
}

type braceInfo struct {
	before, after []int
}

func braceDepths(code []string) braceInfo {
	bi := braceInfo{before: make([]int, len(code)), after: make([]int, len(code))}
	d := 0
	for i, l := range code {
		bi.before[i] = d
		d += strings.Count(l, "{") - strings.Count(l, "}")
		bi.after[i] = d
	}
	return bi
}

// blockEnd returns the 1-based last line of the construct that starts at line i.
func blockEnd(code []string, bi braceInfo, i int) int {
	opened := false
	for j := i; j < len(code) && j <= i+3; j++ {
		if strings.Contains(code[j], "{") {
			opened = true
			break
		}
	}
	if !opened {
		for j := i; j < len(code) && j < i+10; j++ {
			t := strings.TrimSpace(code[j])
			if strings.HasSuffix(t, ";") || strings.HasSuffix(t, ")") && j > i {
				return j + 1
			}
		}
		return i + 1
	}
	start := bi.before[i]
	for j := i; j < len(code); j++ {
		if j > i || strings.Contains(code[j], "{") {
			if bi.after[j] <= start && (j > i || strings.Contains(code[j], "}")) {
				return j + 1
			}
		}
	}
	return len(code)
}

func braceSymbols(lang Language, path string, code []string) []Symbol {
	bi := braceDepths(code)
	type typeBody struct {
		name  string
		depth int
		end   int
	}
	var types []typeBody
	var out []Symbol
	enclosing := func(i int) *typeBody {
		for k := len(types) - 1; k >= 0; k-- {
			t := types[k]
			if i+1 > t.end {
				continue
			}
			if bi.before[i] == t.depth+1 {
				return &types[k]
			}
		}
		return nil
	}
	for i, line := range code {
		t := strings.TrimSpace(line)
		if t == "" {
			continue
		}
		add := func(name, kind, container string) {
			out = append(out, Symbol{Name: name, Kind: kind, Container: container, File: path, Line: i + 1, EndLine: blockEnd(code, bi, i)})
		}
		if lang == Java {
			if m := reJavaType.FindStringSubmatch(t); m != nil {
				add(m[2], m[1], "")
				types = append(types, typeBody{m[2], bi.before[i], blockEnd(code, bi, i)})
				continue
			}
			if c := enclosing(i); c != nil {
				if m := reJavaMethod.FindStringSubmatch(t); m != nil && !notMethods[m[1]] && !notMethods[m[2]] && m[1] != "return" && m[1] != "else" {
					add(m[2], "method", c.name)
				} else if m := reJavaCtor.FindStringSubmatch(t); m != nil && m[1] == c.name {
					add(m[1], "constructor", c.name)
				}
			}
			continue
		}
		if m := reJSClass.FindStringSubmatch(t); m != nil {
			add(m[1], "class", "")
			types = append(types, typeBody{m[1], bi.before[i], blockEnd(code, bi, i)})
			continue
		}
		if m := reJSFunc.FindStringSubmatch(t); m != nil {
			add(m[1], "function", "")
			continue
		}
		if lang == TypeScript {
			if m := reTSType.FindStringSubmatch(t); m != nil {
				add(m[2], m[1], "")
				continue
			}
		}
		if m := reJSArrow.FindStringSubmatch(t); m != nil {
			add(m[1], "function", "")
			continue
		}
		if c := enclosing(i); c != nil {
			if m := reJSMethod.FindStringSubmatch(t); m != nil && !notMethods[m[1]] {
				add(m[1], "method", c.name)
			}
		}
	}
	return out
}

func indentOf(s string) int {
	n := 0
	for _, c := range s {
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

func pySymbols(path string, code []string) []Symbol {
	type open struct {
		name   string
		indent int
		end    int
	}
	var classes []open
	var out []Symbol
	endOf := func(i, indent int) int {
		last := i
		for j := i + 1; j < len(code); j++ {
			if strings.TrimSpace(code[j]) == "" {
				continue
			}
			if indentOf(code[j]) <= indent {
				break
			}
			last = j
		}
		return last + 1
	}
	for i, line := range code {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if m := rePyClass.FindStringSubmatch(line); m != nil {
			ind := indentOf(m[1])
			end := endOf(i, ind)
			out = append(out, Symbol{Name: m[2], Kind: "class", File: path, Line: i + 1, EndLine: end})
			classes = append(classes, open{m[2], ind, end})
			continue
		}
		if m := rePyDef.FindStringSubmatch(line); m != nil {
			ind := indentOf(m[1])
			s := Symbol{Name: m[2], Kind: "function", File: path, Line: i + 1, EndLine: endOf(i, ind)}
			for k := len(classes) - 1; k >= 0; k-- {
				c := classes[k]
				if i+1 <= c.end && ind > c.indent {
					s.Kind, s.Container = "method", c.name
					break
				}
			}
			out = append(out, s)
		}
	}
	return out
}

func lexImports(lang Language, whole string, raw []string) []string {
	var out []string
	switch lang {
	case TypeScript, JavaScript:
		for _, m := range reJSImport.FindAllStringSubmatch(whole, -1) {
			out = append(out, m[1])
		}
		for _, m := range reJSRequire.FindAllStringSubmatch(whole, -1) {
			out = append(out, m[1])
		}
	case Python:
		for _, l := range raw {
			if m := rePyFrom.FindStringSubmatch(l); m != nil {
				out = append(out, m[1])
			} else if m := rePyImport.FindStringSubmatch(l); m != nil {
				for _, part := range strings.Split(m[1], ",") {
					if f := strings.Fields(part); len(f) > 0 {
						out = append(out, f[0])
					}
				}
			}
		}
	case Java:
		for _, l := range raw {
			if m := reJavaImport.FindStringSubmatch(l); m != nil {
				out = append(out, m[1])
			}
		}
	}
	return out
}
