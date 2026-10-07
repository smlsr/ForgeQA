package skills

import (
	"path"
	"strconv"
	"strings"
	"text/template"
	"unicode"
)

// templateFuncs are the helpers every skill template can call.
func templateFuncs() template.FuncMap {
	return template.FuncMap{
		"acName":       acName,
		"snake":        snake,
		"pascal":       pascal,
		"goPackageFor": goPackageFor,
		"lower":        strings.ToLower,
		"upper":        strings.ToUpper,
		"join":         func(sep string, s []string) string { return strings.Join(s, sep) },
		"quote":        strconv.Quote,
	}
}

// words splits s on anything that is not a letter or digit and on a lower to
// upper case change, so "redisInject", "redis-inject" and "redis inject" agree.
func words(s string) []string {
	var out []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			out = append(out, string(cur))
			cur = nil
		}
	}
	var prev rune
	for _, r := range s {
		switch {
		case r > unicode.MaxASCII || !(unicode.IsLetter(r) || unicode.IsDigit(r)):
			flush()
		case unicode.IsUpper(r) && unicode.IsLower(prev):
			flush()
			cur = append(cur, r)
		default:
			cur = append(cur, r)
		}
		prev = r
	}
	flush()
	return out
}

// acName turns a criterion id into the form used in test names: AC-1 and ac 1 are AC1.
func acName(id string) string {
	var b strings.Builder
	for _, r := range id {
		if r <= unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			b.WriteRune(unicode.ToUpper(r))
		}
	}
	return b.String()
}

// snake lower-cases s into words joined by underscores.
func snake(s string) string {
	w := words(s)
	for i := range w {
		w[i] = strings.ToLower(w[i])
	}
	return strings.Join(w, "_")
}

// pascal joins the words of s, each starting with a capital letter. A word
// that is already all capitals (an acronym or AC1) is kept as it is.
func pascal(s string) string {
	var b strings.Builder
	for _, w := range words(s) {
		if w == strings.ToUpper(w) {
			b.WriteString(w)
			continue
		}
		b.WriteString(strings.ToUpper(w[:1]) + w[1:])
	}
	return b.String()
}

var goKeywords = map[string]bool{
	"break": true, "case": true, "chan": true, "const": true, "continue": true, "default": true, "defer": true,
	"else": true, "fallthrough": true, "for": true, "func": true, "go": true, "goto": true, "if": true,
	"import": true, "interface": true, "map": true, "package": true, "range": true, "return": true,
	"select": true, "struct": true, "switch": true, "type": true, "var": true,
}

// goPackageFor returns the Go package name for the file or folder at p: the
// last folder, lower-cased, letters and digits only. A name that is empty,
// starts with a digit or is a keyword gets a safe form; the root is "qa".
func goPackageFor(p string) string {
	p = path.Clean(strings.ReplaceAll(p, "\\", "/"))
	if path.Ext(p) != "" {
		p = path.Dir(p)
	}
	name := path.Base(p)
	if name == "." || name == "/" {
		return "qa"
	}
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	out := b.String()
	switch {
	case out == "":
		return "qa"
	case out[0] >= '0' && out[0] <= '9':
		return "p" + out
	case goKeywords[out]:
		return out + "pkg"
	}
	return out
}
