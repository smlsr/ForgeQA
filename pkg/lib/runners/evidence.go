package runners

import (
	"path"
	"regexp"
	"strings"
	"sync"
)

var globCache sync.Map

// GlobMatch matches name against pattern: ** matches any run of characters
// including /, * any run except /, ? one character except /. A leading "**/"
// also matches no directory at all.
func GlobMatch(pattern, name string) bool {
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
		if GlobMatch(p, name) {
			return true
		}
	}
	return false
}

// kindStems are the file name stems (the base name without its last
// extension) that stand for an evidence kind, besides the kind itself.
var kindStems = map[string][]string{
	"junit":    {"test"},
	"coverage": {"cover", "lcov", "cobertura", "jacoco", "clover"},
	"traces":   {"trace"},
	"trace":    {"traces"},
	"logs":     {"log", "stdout"},
	"datasets": {"dataset"},
	"video":    {"recording"},
	"har":      {"network"},
}

// kindExts are the extensions that identify a kind on their own.
var kindExts = map[string][]string{
	"video":    {".webm", ".mp4", ".mkv"},
	"har":      {".har"},
	"chapters": {".vtt"},
	"logs":     {".log"},
}

func stemIs(stem, token string) bool {
	if stem == token {
		return true
	}
	for _, sep := range []string{"-", "_", "."} {
		if strings.HasPrefix(stem, token+sep) {
			return true
		}
	}
	return false
}

// Match reports whether the workspace file at p is evidence of kind for the
// runner: its base name or a parent directory is the kind (observations.json,
// video/run.webm, k6-summary.json), its extension is the kind's (.webm, .vtt,
// .har), or it matches a glob the runner lists for the kind.
func Match(runner string, kind, p string) bool {
	kind = strings.ToLower(strings.TrimSpace(kind))
	if kind == "" || p == "" {
		return false
	}
	if spec, ok := lookup(runner); ok && matchAny(spec.Evidence[kind], p) {
		return true
	}
	base := strings.ToLower(path.Base(p))
	ext := path.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	for _, e := range kindExts[kind] {
		if ext == e {
			return true
		}
	}
	for _, tok := range append([]string{kind}, kindStems[kind]...) {
		if stemIs(stem, tok) {
			if kind == "junit" && ext != ".xml" {
				continue
			}
			return true
		}
	}
	for _, dir := range strings.Split(strings.ToLower(path.Dir(p)), "/") {
		if dir == kind {
			return true
		}
	}
	return false
}
