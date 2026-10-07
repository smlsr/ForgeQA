// Package inventory indexes the tests of a repository under test (S05).
//
// A Builder detects the test frameworks of every package from config files and
// imports, parses each test file into entries (file, name, framework, kind,
// tags, areas, acceptance criterion references, referenced symbols), joins the
// entries with the junit history of earlier runs (median duration, last
// results, flake score), persists qa_inventory_files and qa_inventory_ac_map,
// and caches the per-commit index in the object store. A build after the first
// re-parses only the files that changed since the last indexed commit.
//
// The parsers are lexical scanners behind the Parser interface. They read test
// declarations, annotations and imports for Go, JavaScript, TypeScript, Python
// and Java without a native dependency; a tree-sitter implementation can be
// swapped in through Config.Parser.
package inventory
