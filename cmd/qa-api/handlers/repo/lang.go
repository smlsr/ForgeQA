package repo

import (
	"path"
	"strings"
	"unicode/utf8"
)

var languageByExt = map[string]string{
	".go": "go", ".mod": "go", ".sum": "go",
	".ts": "typescript", ".tsx": "typescript", ".js": "javascript", ".jsx": "javascript", ".mjs": "javascript",
	".py": "python", ".java": "java", ".kt": "kotlin", ".rs": "rust", ".rb": "ruby", ".php": "php", ".cs": "csharp",
	".c": "c", ".h": "c", ".cpp": "cpp", ".hpp": "cpp",
	".sh": "shell", ".bash": "shell", ".sql": "sql", ".proto": "protobuf",
	".json": "json", ".yaml": "yaml", ".yml": "yaml", ".toml": "toml", ".xml": "xml",
	".md": "markdown", ".html": "html", ".css": "css", ".rego": "rego", ".feature": "gherkin",
}

var languageByName = map[string]string{
	"makefile": "make", "dockerfile": "dockerfile", "go.mod": "go", "go.sum": "go",
}

// guessLanguage names the language of a file from its name, or "" when it is
// not recognised.
func guessLanguage(name string) string {
	base := strings.ToLower(path.Base(name))
	if l, ok := languageByName[base]; ok {
		return l
	}
	return languageByExt[path.Ext(base)]
}

// looksBinary reports whether content is not text: a NUL byte or invalid UTF-8
// in its first 8 KiB.
func looksBinary(content []byte) bool {
	head := content
	if len(head) > 8192 {
		head = truncateUTF8(head, 8192)
	}
	for _, b := range head {
		if b == 0 {
			return true
		}
	}
	return !utf8.Valid(head)
}

// truncateUTF8 cuts content to at most n bytes without ending inside a rune.
func truncateUTF8(content []byte, n int) []byte {
	if len(content) <= n {
		return content
	}
	cut := content[:n]
	start := len(cut) - 1
	for start > 0 && len(cut)-start < utf8.UTFMax && !utf8.RuneStart(cut[start]) {
		start--
	}
	if start >= 0 && !utf8.FullRune(cut[start:]) {
		cut = cut[:start]
	}
	return cut
}
