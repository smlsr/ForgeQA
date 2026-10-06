---
ticket: P-002
prompt: Implement P-002
branch: warp/P-002-FQA-228
status: partial            # blocked on lock-escape; see Blockers
updated: 2026-10-06T18:25
---
# P-002 — CI pipeline: make ci on Bitbucket Pipelines with GitHub Actions mirror

## Goal
`make ci` runs the same gates as the reviewer, writes `reports/junit.xml` and `coverage/coverage.out`, and both `bitbucket-pipelines.yml` and `.github/workflows/ci.yml` run exactly that, with no plaintext credentials.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestCI_AC1_MakeCIWritesReports` | `go test ./ci/... -run AC1` (runs `make ci`, asserts `reports/junit.xml`, `coverage/coverage.out`) | todo (blocked) |
| AC-2 | `TestCI_AC2_FailingTestReachesJUnit` | `go test ./ci/... -run AC2` (scratch module with a failing test, asserts JUnit names it and exit != 0) | todo (blocked) |
| AC-3 | `TestCI_AC3_GitleaksNamesFileAndLine` | `go test ./ci/... -run AC3` | todo (blocked) |
| AC-4 | `TestCI_AC4_NoPlaintextCredentials` | `go test ./ci/... -run AC4` (greps both pipeline files) | todo |
| AC-5 | `TestCI_AC5_LocalScriptStepsMatchGolden` | `go test ./ci/... -run AC5` (`scripts/ci-local.sh --list` vs `ci/testdata/steps.golden`) | todo |

## Files
Inside the lock units:
- `bitbucket-pipelines.yml`, `.github/workflows/ci.yml`, `scripts/ci-local.sh`
- `ci/` (step list, JUnit/coverage wrapper, AC tests, golden file)
- `tasks/P-002/`, `docs/technical/platform/ci-pipeline.md`

Outside the lock units and required by the ticket text (see Blockers):
- `Makefile` or a new `mk/ci.mk`: the existing `ci: check` recipe must change to run `go test -json | gotestsum --junitfile reports/junit.xml -coverprofile coverage/coverage.out`, `go mod verify`, gitleaks and the front-end turbo steps; the help text must list the new behaviour.
- `README.md`: "CI = make ci" sentence and the `ci-status` badge line.

## Steps
- [x] 1. Read ticket, rules, Makefile, README, scripts/forbidden.sh on `origin/main` (07f5cf9).
- [x] 2. Check every required path against the lock units.
- [ ] 3. `make ci` wiring (blocked: Makefile / mk/ci.mk not in locks).
- [ ] 4. `bitbucket-pipelines.yml`, `.github/workflows/ci.yml`, `scripts/ci-local.sh`, `ci/` tests.
- [ ] 5. Docs page `docs/technical/platform/ci-pipeline.md`.
- [ ] 6. Verify every AC, `make check`, RESULT.json, PR.

## Decisions
- `ci` in the lock list is read as the `ci/` directory.
- AC-5's test lives in `ci/` because `scripts/` other than `scripts/ci-local.sh` is not in the locks.

## Blockers
- lock-escape: `make ci` is defined in `Makefile` (P-001 lock) as `ci: check`. AC-1 needs it to write `reports/junit.xml` and `coverage/coverage.out`, and the ticket text requires a Makefile `help` entry and a README sentence plus badge. Neither `Makefile`, `mk/ci.mk` nor `README.md` is in P-002's lock units. No change inside the locks can alter what `make ci` does. Shuttle stopped before implementing; lock not widened.
- Needed to proceed: add `Makefile` (or `mk/ci.mk`) and `README.md` to P-002's locks, then re-dispatch.

## Re-plans

## Verification
Nothing implemented yet.

## Review
Plan only.
