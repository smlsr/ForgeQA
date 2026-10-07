---
area: platform
ticket: P-016
trigger: re-plan
severity: low
status: new
seen-before: []
date: 2026-10-06
---
# `**` inside `{a,b}` in an OPA glob does not cross directory separators

**Pattern.** `glob.match("{**/,}{*_test.go,*.test.ts}", ["/"], "a/b/c.test.ts")` is false while `glob.match("**/*.test.ts", ["/"], "a/b/c.test.ts")` is true, so a compact brace pattern silently failed to match nested paths.

**Rule.** Use `**` only at the top level of a pattern; express alternatives as separate patterns or as O(1) basename or segment lookups. Prove a glob rule with a nested-path rego test (two or more directories deep) before relying on it.

**Check.** `opa eval 'glob.match("<pattern>", ["/"], "a/b/c/file.ext")'` for the pattern before it goes into a policy.
