package repo

import (
	"path"
	"regexp"
	"strings"
	"sync"
)

var globCache sync.Map

// matchAny reports whether name matches any glob. A glob without a slash
// matches the base name at any depth; otherwise it matches the whole path.
// "*" and "?" stay inside one path segment, "**" crosses segments.
func matchAny(globs []string, name string) bool {
	for _, g := range globs {
		if matchGlob(g, name) {
			return true
		}
	}
	return false
}

func matchGlob(glob, name string) bool {
	if glob == "" {
		return false
	}
	if !strings.Contains(glob, "/") {
		name = path.Base(name)
	}
	re, ok := globCache.Load(glob)
	if !ok {
		re, _ = globCache.LoadOrStore(glob, regexp.MustCompile(globRegexp(glob)))
	}
	return re.(*regexp.Regexp).MatchString(name)
}

func globRegexp(glob string) string {
	var b strings.Builder
	b.WriteString("^")
	for i := 0; i < len(glob); i++ {
		switch c := glob[i]; c {
		case '*':
			if i+1 < len(glob) && glob[i+1] == '*' {
				i++
				if i+1 < len(glob) && glob[i+1] == '/' {
					i++
					b.WriteString("(?:.*/)?")
				} else {
					b.WriteString(".*")
				}
			} else {
				b.WriteString("[^/]*")
			}
		case '?':
			b.WriteString("[^/]")
		default:
			b.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	b.WriteString("$")
	return b.String()
}
