//go:build !(integration && cgo)

package code

// TreeSitterBuilt reports whether this build parses with tree-sitter.
const TreeSitterBuilt = false

// DefaultParser returns the parser of this build: the Go AST for Go files and
// the lexical parser for the other four languages.
func DefaultParser() Parser { return newMulti(goParser{}, lexicalParser{}) }
