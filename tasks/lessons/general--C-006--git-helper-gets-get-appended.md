---
area: general
ticket: C-006
trigger: re-plan
severity: low
status: new
seen-before: []
date: 2026-10-07
---
# A `!` credential helper is run with the operation appended

**Pattern.** A test double that emulates git's credential helper ran the helper text as `sh -c "$code" sh get` and saw no output. Git runs a helper that starts with `!` as `<helper> get`, so a shell function must be called as `f get` (or read `$1` from the appended word).

**Rule.** Write one-shot helpers as `!f() { test "$1" = get && ...; }; f` and, in a test double, run them as `sh -c "$code get"`. Prove the token path once against `git-http-backend` with basic auth, not only against a double.

**Check.** The http test (`TestGit_AC4_TokenOverHTTPNeverLandsInTheClone`) clones from a server that answers 401 without the token.
