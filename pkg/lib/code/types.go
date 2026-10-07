package code

import "strings"

// Language is a source language the index understands.
type Language string

// Supported languages.
const (
	Go         Language = "go"
	TypeScript Language = "typescript"
	JavaScript Language = "javascript"
	Python     Language = "python"
	Java       Language = "java"
)

// Languages lists every supported language.
func Languages() []Language { return []Language{Go, TypeScript, JavaScript, Python, Java} }

var extensions = map[string]Language{
	".go": Go,
	".ts": TypeScript, ".tsx": TypeScript, ".mts": TypeScript, ".cts": TypeScript,
	".js": JavaScript, ".jsx": JavaScript, ".mjs": JavaScript, ".cjs": JavaScript,
	".py":   Python,
	".java": Java,
}

// LanguageOf returns the language of a file path, by extension.
func LanguageOf(path string) (Language, bool) {
	i := strings.LastIndexByte(path, '.')
	if i < 0 {
		return "", false
	}
	l, ok := extensions[strings.ToLower(path[i:])]
	return l, ok
}

// Symbol is a named definition: a function, method, class, interface, type or enum.
type Symbol struct {
	Name      string `json:"name"`
	Kind      string `json:"kind,omitempty"`
	Container string `json:"container,omitempty"`
	File      string `json:"file"`
	Line      int    `json:"line"`
	EndLine   int    `json:"endLine"`
}

// Qualified returns Container.Name for a member and Name otherwise.
func (s Symbol) Qualified() string {
	if s.Container == "" {
		return s.Name
	}
	return s.Container + "." + s.Name
}

// Call is one call or reference to a name at a line.
type Call struct {
	Name string `json:"name"`
	Line int    `json:"line"`
}

// FileIndex is what a parser reads from one file.
type FileIndex struct {
	Path    string   `json:"path"`
	Lang    Language `json:"lang"`
	Symbols []Symbol `json:"symbols,omitempty"`
	Calls   []Call   `json:"calls,omitempty"`
	Imports []string `json:"imports,omitempty"`
}

// Parser reads one source file.
type Parser interface {
	// Name identifies the implementation.
	Name() string
	// Version changes whenever the output for the same input could change. It
	// is part of the index cache key.
	Version() string
	// Parse indexes src. A language the parser does not know returns an error.
	Parse(lang Language, path string, src []byte) (FileIndex, error)
}

func dedupe(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := in[:0:0]
	for _, s := range in {
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}
