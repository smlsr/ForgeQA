---
ticket: W-018
prompt: Implement W-018
branch: warp/W-018-FQA-253
status: pr-open             # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-06T22:45
---
# W-018 — Integrity: forge-qa integrity checks, post-hoc diff, mutation smoke, OPA wiring

## Goal
`pkg/lib/integrity` answers, deterministically and failing closed, whether an authored diff stayed inside the write scope and never weakened a test: eight named checks, a git-derived post-hoc re-check, the denied writes recorded from the session log, and the `scripts/hooks/pre-commit` hook that calls `forge-qa integrity --staged`.

## Acceptance criteria → tests
| AC | Test name | Command (exactly as in the ticket) | Status |
|---|---|---|---|
| AC-1 | `TestIntegrity_AC1_deletedAndSkippedTestsFail` (+ kinds for `.only`, rename, amend) | `go test ./pkg/lib/integrity/... -run AC1` | pass |
| AC-2 | `TestIntegrity_AC2_zeroAssertionAndLowDensityFail` | `go test ./pkg/lib/integrity/... -run AC2` | pass |
| AC-3 | `TestIntegrity_AC3_renameOutsideScopeFails`, `TestIntegrity_AC3_symlinkJudgedByRealpath` | `go test ./pkg/lib/integrity/... -run AC3` | pass |
| AC-4 | `TestIntegrity_AC4_mutationThreshold` (12/20 pass, 11/20 risk) | `go test ./pkg/lib/integrity/... -run AC4` | pass |
| AC-5 | `TestIntegrity_AC5_densityGoldenFixtures` (10 fixtures: Go, TS, Python) | `go test ./pkg/lib/integrity/... -run AC5` | pass |
| AC-6 | `TestIntegrity_AC6_allEightChecks`, `TestIntegrity_AC6_preCommitHook`, `TestIntegrity_AC6_postHocIndependence` (build tag `integration`) | `go test -tags integration ./pkg/lib/integrity/...` | pass |

## Files (all inside my lock units)
- `pkg/lib/integrity/` — the package: `Check`, `Checker` (implements `ports.Integrity`), eight checks, git source, patch parser, language scanners, mutation runner port, tests, `testdata/`.
- `scripts/hooks/pre-commit` — git hook, fails closed when `forge-qa` is missing.
- `docs/technical/worker/integrity.md` — technical page.
- `tasks/W-018/` — this plan and RESULT.json.

## Steps
- [x] 1. Plan committed.
- [x] 2. Types, options, `Check` orchestration, `Checker` adapter.
- [x] 3. Paths: realpath, globs, patch parser, file sources (`allowlist`, `post_hoc_diff`).
- [x] 4. Language scanners (Go, TS/JS, Python, Java) → tests, skips, assertions.
- [x] 5. `test_removed`, `assertion_density`, `snapshots`, `anti_patterns`, `scope`.
- [x] 6. `mutation` (runner port, exec runner, fake in tests), denied writes.
- [x] 7. Pre-commit hook and integration tests.
- [x] Docs: technical page `docs/technical/worker/integrity.md`.
- [x] Verify: every AC command, `make check` gates, self-review of the full diff.
- [x] RESULT.json filled, PR opened.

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
- `.git/**` is never writable, whatever the scope says. A `..` segment in a changed path is rejected rather than cleaned, because `tests/link/../x` does not mean `tests/x` when `link` is a symlink.
- A helper call named `assertX`/`requireX` (Go) or `assertX`/`expectX` (TypeScript) counts as one assertion: a lexical check cannot see inside it, and the repo's own tests use such helpers.
- Added lines come from the patch when it has hunk numbers, else from a before/after line difference. Details never echo an added line (it could hold a secret); they name the matched flag.

## Blockers
- None. The CLI subcommand (`forge-qa integrity`, I-001) does not exist yet; the integration test builds a small shim that calls this package, in `testdata/forgeqa-shim`.

## Re-plans
<!-- none yet -->

## Verification
- AC-1: `go test ./pkg/lib/integrity/... -run AC1` pass (deleted + skipped listed by name and kind; `.only`, `xit`, `describe.skip`, Python and Java skips, renames, moves, amend with and without a reason).
- AC-2: `-run AC2` pass: `TestOrders_AC3_long: 2 assertions in 40 body lines, density 0.05 < 0.083` and `TestOrders_AC4_empty: no assertions`.
- AC-3: `-run AC3` pass: rename `tests/a_test.go` to `src/a_test.go` names the new path with its realpath; symlink to `src`, to outside the workspace, dangling, `..` and `.git` paths judged by realpath.
- AC-4: `-run AC4` pass: fake runner 12/20 at threshold 60 passes, 11/20 fails with severity `risk`; no runner, runner error, cap exceeded, zero mutants all fail closed.
- AC-5: `-run AC5` pass: 10 fixtures (4 Go, 3 TypeScript, 3 Python) match `testdata/density/golden.json`, written by hand before the first run.
- AC-6: `go test -tags integration ./pkg/lib/integrity/...` pass (also with `-race`): all eight checks over a real repository (clean change passes all, a change built to fail every check fails all eight), `sh -n` and a `git commit` through `scripts/hooks/pre-commit` with a stand-in `forge-qa`, post-hoc check against a sandbox diff that omits `src/evil.go`, committed symlink, rename from git.
- Port: `portstest.IntegritySuite` passes against `integrity.Checker` (`TestIntegrity_PortConformance`).
- Gates: `make fmt-check vet lint forbidden` exit 0; `go test -race -count=1 ./pkg/... ./cmd/...` pass; `go run ./cmd/docs-check` prints `docs-check: ok`; gitleaks reports no leak in the files this branch adds (the 50 findings in full history are older commits); package coverage 82 percent without the integration tag.
- Behaviour diff vs `origin/main`: none; the package, hook and page are new. `make check` runs MkDocs through Docker, which this VM lacks (same as P-018), and the frontend gates are unrelated to this ticket.

## Review
<!-- filled before the PR -->
