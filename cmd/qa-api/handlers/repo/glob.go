package repo

import (
	"bytes"
	"path"
	"regexp"
	"strings"
	"sync"
	"unicode/utf8"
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

// cleanPath normalises a repository-relative path. The root is "". A path that
// is absolute, climbs out with "..", or carries a backslash or NUL is refused.
func cleanPath(p string) (string, bool) {
	if strings.ContainsAny(p, "\x00\\") || strings.HasPrefix(p, "/") {
		return "", false
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == ".." {
			return "", false
		}
	}
	c := path.Clean(p)
	if c == "." {
		return "", true
	}
	return c, true
}

var languageByExt = map[string]string{
	".go": "go", ".py": "python", ".js": "javascript", ".mjs": "javascript", ".cjs": "javascript",
	".ts": "typescript", ".tsx": "typescript", ".jsx": "javascript", ".java": "java", ".kt": "kotlin",
	".rb": "ruby", ".rs": "rust", ".c": "c", ".h": "c", ".cc": "cpp", ".cpp": "cpp", ".cs": "csharp",
	".php": "php", ".sh": "shell", ".bash": "shell", ".sql": "sql", ".json": "json", ".yaml": "yaml",
	".yml": "yaml", ".toml": "toml", ".md": "markdown", ".html": "html", ".css": "css", ".xml": "xml",
	".proto": "protobuf", ".rego": "rego", ".mod": "go", ".sum": "go",
}

var languageByName = map[string]string{
	"Makefile": "make", "makefile": "make", "Dockerfile": "dockerfile",
}

var shebangs = map[string]string{
	"python": "python", "node": "javascript", "bash": "shell", "sh": "shell", "ruby": "ruby", "php": "php",
}

// guessLanguage names the language of a file by its name, extension or shebang.
// An unknown file is "".
func guessLanguage(name string, head []byte) string {
	base := path.Base(name)
	if l, ok := languageByName[base]; ok {
		return l
	}
	if l, ok := languageByExt[strings.ToLower(path.Ext(base))]; ok {
		return l
	}
	if strings.HasPrefix(string(head), "#!") {
		line, _, _ := strings.Cut(string(head), "\n")
		for key, l := range shebangs {
			if strings.Contains(line, key) {
				return l
			}
		}
	}
	return ""
}

const binarySniffBytes = 8000

// isBinary reports whether b looks like a non-text file: a NUL byte or invalid
// UTF-8 within the first bytes. A rune cut by the end of the sniffed window is
// not invalid.
func isBinary(b []byte) bool {
	head := b[:min(len(b), binarySniffBytes)]
	if bytes.IndexByte(head, 0) >= 0 {
		return true
	}
	if len(head) < len(b) {
		for i := 0; i < 3 && !utf8.Valid(head); i++ {
			head = head[:len(head)-1]
		}
	}
	return !utf8.Valid(head)
}

// truncateUTF8 cuts b to at most max bytes without ending inside a rune.
func truncateUTF8(b []byte, max int) []byte {
	if len(b) <= max {
		return b
	}
	b = b[:max]
	for i := 0; i < 3 && len(b) > 0 && !utf8.Valid(b); i++ {
		b = b[:len(b)-1]
	}
	return b
}
