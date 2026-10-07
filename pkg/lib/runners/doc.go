// Package runners knows how each skill runner named in SKILLS.md is started,
// isolated for a retry and read back: the argv of a suite, the files it leaves
// behind, the junit, coverage and report parsers, and the mapping from changed
// lines to coverage. It is pure: it never starts a sandbox or reads a file, so
// stage S09 (pkg/lib/stages/s09execute) owns every side effect.
package runners
