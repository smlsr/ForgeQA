// Package code indexes a repository under test for impact analysis. It parses
// Go, TypeScript, JavaScript, Python and Java files into symbols, calls and
// imports, builds a call and import graph that can be walked to a given depth,
// caches the index per commit in the object store and wraps ripgrep for text
// search. Parsing uses tree-sitter when the package is built with the
// integration tag and cgo, and a Go AST parser plus a lexical parser otherwise;
// both satisfy [Parser], so callers never know which one ran.
//
// [Engine] exposes an index as the ports.CodeIndex port. [Remote] is the seam
// for optional external symbol services (Serena, CodeGraph over MCP).
package code
