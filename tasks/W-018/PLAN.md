---
ticket: W-018
prompt: Implement W-018
branch: warp/W-018-FQA-253
status: building            # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-06T22:30
---
# W-018 — Integrity: forge-qa integrity checks, post-hoc diff, mutation smoke, OPA wiring

## Goal
`pkg/lib/integrity` answers, deterministically and failing closed, whether an authored diff stayed inside the write scope and never weakened a test: eight named checks, a git-derived post-hoc re-check, the denied writes recorded from the session log, and the `scripts/hooks/pre-commit` hook that calls `forge-qa integrity --staged`.

## Acceptance criteria → tests
| AC | Test name | Command (exactly as in the ticket) | Status |
|---|---|---|---|
| AC-1 | `TestIntegrity_AC1_deletedAndSkippedTestsFail` (+ kinds for `.only`, rename, amend) | `go test ./pkg/lib/integrity/... -run AC1` | todo |
| AC-2 | `TestIntegrity_AC2_zeroAssertionAndLowDensityFail` | `go test ./pkg/lib/integrity/... -run AC2` | todo |
| AC-3 | `TestIntegrity_AC3_renameOutsideScopeFails`, `TestIntegrity_AC3_symlinkJudgedByRealpath` | `go test ./pkg/lib/integrity/... -run AC3` | todo |
| AC-4 | `TestIntegrity_AC4_mutationThreshold` (12/20 pass, 11/20 risk) | `go test ./pkg/lib/integrity/... -run AC4` | todo |
| AC-5 | `TestIntegrity_AC5_densityGoldenFixtures` (10 fixtures: Go, TS, Python) | `go test ./pkg/lib/integrity/... -run AC5` | todo |
| AC-6 | `TestIntegrity_AC6_allEightChecks`, `TestIntegrity_AC6_preCommitHook`, `TestIntegrity_AC6_postHocIndependence` (build tag `integration`) | `go test -tags integration ./pkg/lib/integrity/...` | todo |

## Files (all inside my lock units)
- `pkg/lib/integrity/` — the package: `Check`, `Checker` (implements `ports.Integrity`), eight checks, git source, patch parser, language scanners, mutation runner port, tests, `testdata/`.
- `scripts/hooks/pre-commit` — git hook, fails closed when `forge-qa` is missing.
- `docs/technical/worker/integrity.md` — technical page.
- `tasks/W-018/` — this plan and RESULT.json.

## Steps
- [x] 1. Plan committed.
- [ ] 2. Types, options, `Check` orchestration, `Checker` adapter.
- [ ] 3. Paths: realpath, globs, patch parser, file sources (`allowlist`, `post_hoc_diff`).
- [ ] 4. Language scanners (Go, TS/JS, Python, Java) → tests, skips, assertions.
- [ ] 5. `test_removed`, `assertion_density`, `snapshots`, `anti_patterns`, `scope`.
- [ ] 6. `mutation` (runner port, exec runner, fake in tests), denied writes.
- [ ] 7. Pre-commit hook and integration tests.
- [ ] Docs: technical page `docs/technical/worker/integrity.md`.
- [ ] Verify: every AC command, `make check` gates, self-review of the full diff.
- [ ] RESULT.json filled, PR opened.

## Decisions
- **No tree-sitter.** The ticket names tree-sitter and `queries/*.scm`. Adding a tree-sitter module means editing `go.mod`/`go.sum`, a cgo toolchain in the worker image, and one grammar module per language; `go.mod` is outside this ticket's lock units. The scanners here blank comments and string literals, then read test units with brace/indent matching. They sit behind one internal `parseTests(lang, src)` seam, so a tree-sitter backend can replace them without touching the checks. Recorded in `openQuestions`. The assertion vocabulary lives in Go (`langs.go`), not in `.scm` files.
- `Check` returns `(Report, error)`: `error` only for a cancelled context or an invalid option. Anything that cannot be read or computed is a failed check (fail closed), never a pass.
- The port `ports.Integrity` returns `common.IntegrityReport` (details are one string). `Checker` adapts: `Check.Details` joined with `; `, a `risk: ` prefix for risk-severity failures.
- "Before" content comes from `git show <BaseRef>:./path` (default `HEAD`), "after" from the workspace (or the index with `Staged`). `Options.Files` replaces both in tests.
- `post_hoc_diff` needs `BaseRef` (or `Staged`); without one it fails closed, because a diff from `HEAD` after the commit is empty and would pass silently.
- Test-removal kinds: `deleted`, `renamed` (same body under another name), `skipped` (more skip markers than before; for a new test only an unconditional skip), `focused` (`.only`, `fit`). An `Amendment{Test, Reason}` with a non-empty reason excuses the finding and is listed as `amended:`.
- Density is per test, over non-blank, non-comment body lines; the new-or-changed tests of changed test files are checked. A test fails with zero assertions or with `assertions/lines < 1/assertionDensityLines`.
- Anti-patterns look only at lines the diff added: bare `sleep(` is always a warning; `waitForTimeout` and Go `time.Sleep` warn above 2 s; any of them fails above 5 s.
- Mutation: the `MutationRunner` port plus an `ExecRunner` that runs a configured command and reads `{"killed":N,"total":M}`; the real tools (gremlins, Stryker, mutmut) live in `images/skill-*`, which wrap them to print that line. Java has no listed tool, so the check reports not applicable for Java.
- Defaults when a threshold is zero: density 12 lines, mutation score 60, cap 10 minutes, sample 20.
- `.git/**` is never writable, whatever the scope says.

## Blockers
- None. The CLI subcommand (`forge-qa integrity`, I-001) does not exist yet; the integration test builds a small shim that calls this package, in `testdata/forgeqa-shim`.

## Re-plans
<!-- none yet -->

## Verification
<!-- filled before the PR -->

## Review
<!-- filled before the PR -->
