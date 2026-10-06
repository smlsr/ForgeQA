package integrity

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
)

type lang int

const (
	langNone lang = iota
	langGo
	langJS
	langPython
	langJava
)

func (l lang) String() string {
	switch l {
	case langGo:
		return "go"
	case langJS:
		return "js"
	case langPython:
		return "python"
	case langJava:
		return "java"
	}
	return "none"
}

func detectLang(p string) lang {
	switch strings.ToLower(path.Ext(p)) {
	case ".go":
		return langGo
	case ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs", ".mts", ".cts":
		return langJS
	case ".py":
		return langPython
	case ".java":
		return langJava
	}
	return langNone
}

var jsTestName = regexp.MustCompile(`\.(?:test|spec)\.[cm]?[jt]sx?$`)

// isTestFile reports whether p follows its language's test file convention.
func isTestFile(p string) bool {
	base := path.Base(p)
	switch detectLang(p) {
	case langGo:
		return strings.HasSuffix(base, "_test.go")
	case langJS:
		if jsTestName.MatchString(base) {
			return true
		}
		for _, seg := range strings.Split(p, "/") {
			if seg == "__tests__" {
				return true
			}
		}
	case langPython:
		return strings.HasPrefix(base, "test_") || strings.HasSuffix(base, "_test.py") || base == "tests.py"
	case langJava:
		name := strings.TrimSuffix(base, ".java")
		return strings.HasSuffix(name, "Test") || strings.HasSuffix(name, "Tests") ||
			strings.HasSuffix(name, "IT") || strings.HasPrefix(name, "Test") ||
			strings.Contains(p, "src/test/")
	}
	return false
}

// testCase is one test or test group found in a file.
type testCase struct {
	Name          string
	Group         bool
	Line          int
	BodyLines     int
	Assertions    int
	Skips         int
	Unconditional bool
	Only          bool
	Hash          string
}

// parseTests lists the tests of one file. Unknown languages have none.
func parseTests(l lang, src []byte) []testCase {
	text := string(src)
	s := newScan(l, text)
	var out []testCase
	switch l {
	case langGo:
		out = s.goTests()
	case langJS:
		out = s.jsTests()
	case langPython:
		out = s.pythonTests()
	case langJava:
		out = s.javaTests()
	}
	return uniqueNames(out)
}

func uniqueNames(cases []testCase) []testCase {
	seen := map[string]int{}
	for i := range cases {
		seen[cases[i].Name]++
		if n := seen[cases[i].Name]; n > 1 {
			cases[i].Name = fmt.Sprintf("%s#%d", cases[i].Name, n)
		}
	}
	return cases
}

// scan holds the three views of one file that share offsets: the source, the
// code with comments and strings blanked, and the code with only comments blanked.
type scan struct {
	l      lang
	orig   string
	code   string
	cmt    string
	starts []int
}

func newScan(l lang, src string) scan {
	s := scan{l: l, orig: src, code: maskSource(l, src, true), cmt: maskSource(l, src, false)}
	s.starts = append(s.starts, 0)
	for i := 0; i < len(src); i++ {
		if src[i] == '\n' {
			s.starts = append(s.starts, i+1)
		}
	}
	return s
}

func (s scan) lineOf(off int) int {
	return sort.Search(len(s.starts), func(i int) bool { return s.starts[i] > off })
}

func (s scan) depthAt(from, to int) int {
	d := 0
	for k := from; k < to && k < len(s.code); k++ {
		switch s.code[k] {
		case '{':
			d++
		case '}':
			d--
		}
	}
	return d
}

func (s scan) hash(from, to int) string {
	sum := sha256.Sum256([]byte(strings.Join(strings.Fields(s.cmt[from:to]), " ")))
	return hex.EncodeToString(sum[:8])
}

func countBodyLines(code string) int {
	n := 0
	for _, ln := range strings.Split(code, "\n") {
		if strings.TrimSpace(ln) != "" {
			n++
		}
	}
	return n
}

func countMatches(re *regexp.Regexp, text string, skip func(string) bool) int {
	n := 0
	for _, m := range re.FindAllString(text, -1) {
		if skip != nil && skip(m) {
			continue
		}
		n++
	}
	return n
}

// ---- Go ----

var goTestFunc = regexp.MustCompile(`(?m)^func\s+(Test(?:[A-Z0-9_]\w*)?)\s*\(\s*(\w+)\s+\*testing\.T\s*\)\s*\{`)

func (s scan) goTests() []testCase {
	var out []testCase
	for _, m := range goTestFunc.FindAllStringSubmatchIndex(s.code, -1) {
		open := m[1] - 1
		closeAt := matchClose(s.code, open)
		if closeAt < 0 {
			closeAt = len(s.code)
		}
		inner := s.code[open+1 : closeAt]
		p := regexp.QuoteMeta(s.code[m[4]:m[5]])
		assert := regexp.MustCompile(`\b(?:assert|require)\.[A-Z]\w*\(|\b(?:assert|require)[A-Z]\w*\(|\b` + p + `\.(?:Error|Errorf|Fatal|Fatalf|Fail|FailNow)\(`)
		skip := regexp.MustCompile(`\b` + p + `\.(?:Skip|Skipf|SkipNow)\(`)
		tc := testCase{
			Name:      s.code[m[2]:m[3]],
			Line:      s.lineOf(m[0]),
			BodyLines: countBodyLines(inner),
			Hash:      s.hash(open+1, closeAt),
			Assertions: countMatches(assert, inner, func(t string) bool {
				return t == "assert.New(" || t == "require.New("
			}),
		}
		for _, loc := range skip.FindAllStringIndex(inner, -1) {
			tc.Skips++
			if s.depthAt(open+1, open+1+loc[0]) == 0 {
				tc.Unconditional = true
			}
		}
		out = append(out, tc)
	}
	return out
}

// ---- TypeScript and JavaScript ----

var (
	jsHead         = regexp.MustCompile(`(?:^|[^\w$.])(describe|context|suite|it|test|specify|xit|xtest|xdescribe|xcontext|fit|fdescribe)((?:\s*\.\s*[A-Za-z]+)*)\s*\(`)
	jsCallbackOpen = regexp.MustCompile(`^\s*(?:async\s+)?(?:function\b[^({]*\([^)]*\)|\([^)]*\)|[\w$]+)\s*(?:=>\s*)?\{`)
	jsAssert       = regexp.MustCompile(`\bexpect\s*(?:\.\s*(?:soft|poll))?\s*\(|\bassert(?:\.\w+)?\s*\(|\b(?:expect|assert)[A-Z]\w*\s*\(|\.should\b`)
	jsBodySkip     = regexp.MustCompile(`\bthis\s*\.\s*skip\s*\(|\b(?:test|it)\s*\.\s*(?:skip|fixme)\s*\(\s*\)?`)
	jsKnownMods    = map[string]bool{
		"skip": true, "only": true, "todo": true, "each": true, "concurrent": true, "sequential": true,
		"failing": true, "fails": true, "runif": true, "skipif": true, "for": true, "describe": true,
		"serial": true, "parallel": true, "fixme": true,
	}
)

func (s scan) jsTests() []testCase {
	return s.jsRegion(0, len(s.code), "")
}

func (s scan) jsRegion(from, to int, prefix string) []testCase {
	var out []testCase
	pos := from
	for pos < to {
		m := jsHead.FindStringSubmatchIndex(s.code[pos:to])
		if m == nil {
			break
		}
		kw := s.code[pos+m[2] : pos+m[3]]
		mods := s.code[pos+m[4] : pos+m[5]]
		lparen := pos + m[1] - 1
		pos += m[1]
		modList := splitMods(mods)
		known := true
		for _, md := range modList {
			if !jsKnownMods[md] {
				known = false
			}
		}
		if !known {
			continue
		}
		if has(modList, "each") || has(modList, "for") {
			tableEnd := matchClose(s.code, lparen)
			if tableEnd < 0 {
				break
			}
			next := tableEnd + 1
			for next < to && strings.ContainsRune(" \t\r\n", rune(s.code[next])) {
				next++
			}
			if next >= to || s.code[next] != '(' {
				continue
			}
			lparen = next
		}
		rparen := matchClose(s.code, lparen)
		if rparen < 0 || rparen > to {
			break
		}
		nameStart, nameEnd, name := s.jsName(lparen+1, rparen)
		if nameStart < 0 {
			pos = rparen + 1
			continue
		}
		group := kw == "describe" || kw == "context" || kw == "suite" || kw == "xdescribe" || kw == "xcontext" ||
			kw == "fdescribe" || has(modList, "describe")
		tc := testCase{Name: joinName(prefix, name), Group: group, Line: s.lineOf(lparen)}
		if kw == "xit" || kw == "xtest" || kw == "xdescribe" || kw == "xcontext" {
			tc.Skips++
			tc.Unconditional = true
		}
		for _, md := range modList {
			switch md {
			case "skip", "todo", "fixme":
				tc.Skips++
				tc.Unconditional = true
			case "skipif", "runif":
				tc.Skips++
			case "only":
				tc.Only = true
			}
		}
		if kw == "fit" || kw == "fdescribe" {
			tc.Only = true
		}
		bodyFrom, bodyTo := s.jsBody(nameEnd, rparen)
		tc.Hash = s.hash(bodyFrom, bodyTo)
		if group {
			out = append(out, tc)
			out = append(out, s.jsRegion(bodyFrom, bodyTo, tc.Name)...)
		} else {
			inner := s.code[bodyFrom:bodyTo]
			tc.BodyLines = countBodyLines(inner)
			tc.Assertions = countMatches(jsAssert, inner, nil)
			for _, loc := range jsBodySkip.FindAllStringIndex(inner, -1) {
				tc.Skips++
				if s.depthAt(bodyFrom, bodyFrom+loc[0]) == 0 && strings.HasSuffix(strings.TrimSpace(inner[loc[0]:loc[1]]), ")") {
					tc.Unconditional = true
				}
			}
			out = append(out, tc)
		}
		pos = rparen + 1
	}
	return out
}

func splitMods(mods string) []string {
	var out []string
	for _, p := range strings.Split(mods, ".") {
		if p = strings.ToLower(strings.TrimSpace(p)); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func has(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func joinName(prefix, name string) string {
	if prefix == "" {
		return name
	}
	return prefix + " > " + name
}

// jsName reads the first argument of a call: a string literal, else the
// expression text. It returns the offsets of the argument and its text.
func (s scan) jsName(from, to int) (start, end int, name string) {
	i := from
	for i < to && strings.ContainsRune(" \t\r\n", rune(s.code[i])) {
		i++
	}
	if i >= to {
		return -1, -1, ""
	}
	if q := s.code[i]; q == '\'' || q == '"' || q == '`' {
		j := strings.IndexByte(s.code[i+1:to], q)
		if j < 0 {
			return -1, -1, ""
		}
		return i, i + 1 + j + 1, s.orig[i+1 : i+1+j]
	}
	depth := 0
	for j := i; j < to; j++ {
		switch s.code[j] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case ',':
			if depth == 0 {
				return i, j, strings.TrimSpace(s.orig[i:j])
			}
		}
	}
	return i, to, strings.TrimSpace(s.orig[i:to])
}

// jsBody returns the callback body between the end of the name and the closing
// parenthesis of the call.
func (s scan) jsBody(nameEnd, rparen int) (int, int) {
	from := nameEnd
	for from < rparen && s.code[from] != ',' {
		from++
	}
	if from >= rparen {
		return rparen, rparen
	}
	from++
	region := s.code[from:rparen]
	if loc := jsCallbackOpen.FindStringIndex(region); loc != nil {
		open := from + loc[1] - 1
		if c := matchClose(s.code, open); c > 0 && c <= rparen {
			return open + 1, c
		}
	}
	return from, rparen
}

// ---- Python ----

var (
	pyClass     = regexp.MustCompile(`^class\s+(\w+)`)
	pyDef       = regexp.MustCompile(`^(?:async\s+)?def\s+(test\w*)\s*\(`)
	pyDecSkip   = regexp.MustCompile(`pytest\.mark\.(skip|skipif)\b|unittest\.(skip|skipIf|skipUnless)\b`)
	pyBodySkip  = regexp.MustCompile(`\bpytest\.skip\(|\bself\.skipTest\(|\braise\s+(?:unittest\.)?SkipTest\b`)
	pyAssertion = regexp.MustCompile(`(?m)^[ \t]*assert\b|\bself\.assert\w*\(|\bpytest\.(?:raises|warns)\(|\bassert_\w+\(`)
)

type pyClassFrame struct {
	indent int
	name   string
}

func (s scan) pythonTests() []testCase {
	lines := strings.Split(s.code, "\n")
	cmtLines := strings.Split(s.cmt, "\n")
	var out []testCase
	var classes []pyClassFrame
	for i := 0; i < len(lines); i++ {
		trim := strings.TrimLeft(lines[i], " \t")
		if trim == "" {
			continue
		}
		indent := len(lines[i]) - len(trim)
		for len(classes) > 0 && classes[len(classes)-1].indent >= indent {
			classes = classes[:len(classes)-1]
		}
		if m := pyClass.FindStringSubmatch(trim); m != nil {
			classes = append(classes, pyClassFrame{indent: indent, name: m[1]})
			continue
		}
		m := pyDef.FindStringSubmatch(trim)
		if m == nil {
			continue
		}
		sigEnd := i
		bal := 0
		for ; sigEnd < len(lines); sigEnd++ {
			bal += strings.Count(lines[sigEnd], "(") - strings.Count(lines[sigEnd], ")")
			if bal <= 0 && strings.HasSuffix(strings.TrimRight(lines[sigEnd], " \t\r"), ":") {
				break
			}
		}
		bodyEnd := sigEnd + 1
		for bodyEnd < len(lines) {
			t := strings.TrimLeft(lines[bodyEnd], " \t")
			if t != "" && len(lines[bodyEnd])-len(t) <= indent {
				break
			}
			bodyEnd++
		}
		for bodyEnd > sigEnd+1 && strings.TrimSpace(lines[bodyEnd-1]) == "" {
			bodyEnd--
		}
		bs := min(sigEnd+1, len(lines))
		be := min(max(bs, bodyEnd), len(lines))
		body := strings.Join(lines[bs:be], "\n")
		name := m[1]
		for k := len(classes) - 1; k >= 0; k-- {
			name = classes[k].name + "." + name
		}
		tc := testCase{
			Name:       name,
			Line:       i + 1,
			BodyLines:  countBodyLines(body),
			Assertions: countMatches(pyAssertion, body, nil),
			Hash:       hashText(strings.Join(cmtLines[bs:be], "\n")),
		}
		for d := i - 1; d >= 0; d-- {
			dt := strings.TrimLeft(lines[d], " \t")
			if !strings.HasPrefix(dt, "@") || len(lines[d])-len(dt) != indent {
				break
			}
			for _, dm := range pyDecSkip.FindAllStringSubmatch(dt, -1) {
				tc.Skips++
				if dm[1] == "skip" || dm[2] == "skip" {
					tc.Unconditional = true
				}
			}
		}
		firstIndent := -1
		bodyLines := lines[bs:be]
		for _, bl := range bodyLines {
			if t := strings.TrimLeft(bl, " \t"); t != "" {
				firstIndent = len(bl) - len(t)
				break
			}
		}
		for _, bl := range bodyLines {
			t := strings.TrimLeft(bl, " \t")
			if t == "" {
				continue
			}
			if pyBodySkip.MatchString(t) {
				tc.Skips++
				if len(bl)-len(t) == firstIndent {
					tc.Unconditional = true
				}
			}
		}
		out = append(out, tc)
		i = sigEnd
	}
	return out
}

func hashText(text string) string {
	sum := sha256.Sum256([]byte(strings.Join(strings.Fields(text), " ")))
	return hex.EncodeToString(sum[:8])
}

// ---- Java ----

var (
	javaTestAnno  = regexp.MustCompile(`@(?:Test|ParameterizedTest|RepeatedTest|TestFactory|TestTemplate)\b`)
	javaClassDecl = regexp.MustCompile(`\bclass\s+(\w+)[^{;]*\{`)
	javaMethod    = regexp.MustCompile(`([A-Za-z_]\w*)\s*\(`)
	javaSkipAnno  = regexp.MustCompile(`@(?:Disabled|Ignore)\b`)
	javaCondSkip  = regexp.MustCompile(`@(?:Disabled|Enabled)(?:If|On|For|In|Unless)\w*`)
	javaBodySkip  = regexp.MustCompile(`\b(?:Assumptions|Assume)\.assume\w*\(`)
	javaAssertion = regexp.MustCompile(`\b(?:Assertions|Assert)\.\w+\(|\bassert[A-Z]\w*\(|\bassert\s+\w|\bverify\s*\(`)
)

type javaClassFrame struct {
	name     string
	open     int
	closeAt  int
	disabled bool
}

func (s scan) javaTests() []testCase {
	var classes []javaClassFrame
	for _, m := range javaClassDecl.FindAllStringSubmatchIndex(s.code, -1) {
		open := m[1] - 1
		closeAt := matchClose(s.code, open)
		if closeAt < 0 {
			closeAt = len(s.code)
		}
		hdrStart := strings.LastIndexAny(s.code[:m[0]], ";{}") + 1
		classes = append(classes, javaClassFrame{
			name: s.code[m[2]:m[3]], open: open, closeAt: closeAt,
			disabled: hasUnconditionalJavaSkip(s.code[hdrStart:m[0]]),
		})
	}
	var out []testCase
	for _, am := range javaTestAnno.FindAllStringIndex(s.code, -1) {
		hdrStart := strings.LastIndexAny(s.code[:am[0]], ";{}") + 1
		open := javaBodyStart(s.code, am[1])
		if open < 0 || s.code[open] != '{' {
			continue
		}
		header := stripAnnotationArgs(s.code[hdrStart:open])
		mm := javaMethod.FindStringSubmatch(header)
		if mm == nil {
			continue
		}
		closeAt := matchClose(s.code, open)
		if closeAt < 0 {
			closeAt = len(s.code)
		}
		inner := s.code[open+1 : closeAt]
		name := mm[1]
		var chain []string
		disabled := false
		for _, c := range classes {
			if c.open < open && open < c.closeAt {
				chain = append(chain, c.name)
				disabled = disabled || c.disabled
			}
		}
		if len(chain) > 0 {
			name = strings.Join(chain, ".") + "." + name
		}
		tc := testCase{
			Name:       name,
			Line:       s.lineOf(am[0]),
			BodyLines:  countBodyLines(inner),
			Assertions: countMatches(javaAssertion, inner, nil),
			Hash:       s.hash(open+1, closeAt),
		}
		if n := len(javaSkipAnno.FindAllString(s.code[hdrStart:open], -1)); n > 0 {
			tc.Skips += n
			tc.Unconditional = true
		}
		tc.Skips += len(javaCondSkip.FindAllString(s.code[hdrStart:open], -1))
		if disabled {
			tc.Skips++
			tc.Unconditional = true
		}
		tc.Skips += len(javaBodySkip.FindAllStringIndex(inner, -1))
		out = append(out, tc)
	}
	return out
}

func hasUnconditionalJavaSkip(header string) bool {
	return javaSkipAnno.MatchString(header)
}

// javaBodyStart finds the `{` that opens the method after the annotation at
// from, skipping braces inside parentheses (annotation array values).
func javaBodyStart(code string, from int) int {
	depth := 0
	for k := from; k < len(code); k++ {
		switch code[k] {
		case '(':
			depth++
		case ')':
			depth--
		case '{':
			if depth == 0 {
				return k
			}
		case ';':
			if depth == 0 {
				return -1
			}
		}
	}
	return -1
}

// stripAnnotationArgs removes the parenthesised arguments of every annotation
// so the first remaining `name(` is the method.
func stripAnnotationArgs(header string) string {
	var b strings.Builder
	for i := 0; i < len(header); i++ {
		b.WriteByte(header[i])
		if header[i] != '@' {
			continue
		}
		j := i + 1
		for j < len(header) && (isIdentByte(header[j]) || header[j] == '.') {
			b.WriteByte(header[j])
			j++
		}
		k := j
		for k < len(header) && (header[k] == ' ' || header[k] == '\t' || header[k] == '\n' || header[k] == '\r') {
			k++
		}
		if k < len(header) && header[k] == '(' {
			if c := matchClose(header, k); c >= 0 {
				j = c + 1
			}
		}
		i = j - 1
	}
	return b.String()
}
