---
area: platform
ticket: P-016
trigger: red CI
severity: low
status: new
seen-before: []
date: 2026-10-06
---
# Adding OPA puts gorilla/mux in go.mod, which scripts/forbidden.sh rejects

**Pattern.** `github.com/open-policy-agent/opa/v1/rego` imports OPA's plugins package, which needs `gorilla/mux` for its own server. `go mod tidy` lists it as `// indirect` and `scripts/forbidden.sh` failed on the go.mod line even though no code of ours imports it.

**Rule.** `scripts/forbidden.sh` ignores `// indirect` lines in go.mod; Go source imports of a forbidden router still fail the gate. When a mandated dependency drags in a forbidden token transitively, fix the scanner for indirect lines rather than dropping the dependency, and record it in RESULT.json assumptions.

**Check.** `scripts/forbidden.sh` exits 0 after `go mod tidy`.
