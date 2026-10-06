---
ticket: P-002
prompt: Implement P-002
branch: warp/P-002-FQA-228
status: pr-open
updated: 2026-10-06T19:45
---
# P-002 — CI pipeline: make ci on Bitbucket Pipelines with GitHub Actions mirror

## Goal
`make ci` runs the same gates as the reviewer, writes `reports/junit.xml` and `coverage/coverage.out`, and both `bitbucket-pipelines.yml` and `.github/workflows/ci.yml` run exactly that, with no plaintext credentials.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestCI_AC1_MakeCIWritesReports` | `go test ./ci/... -run AC1` (runs `make ci`, asserts `reports/junit.xml`, `coverage/coverage.out`) | pass |
| AC-2 | `TestCI_AC2_FailingTestReachesJUnit` | `go test ./ci/... -run AC2` (scratch module with a failing test, asserts JUnit names it and exit != 0) | pass |
| AC-3 | `TestCI_AC3_GitleaksNamesFileAndLine` | `go test ./ci/... -run AC3` | pass |
| AC-4 | `TestCI_AC4_NoPlaintextCredentials` | `go test ./ci/... -run AC4` (greps both pipeline files) | pass |
| AC-5 | `TestCI_AC5_LocalScriptStepsMatchGolden` | `go test ./ci/... -run AC5` (`scripts/ci-local.sh --list` vs `ci/testdata/steps.golden`) | pass |

## Files
Inside the lock units:
- `bitbucket-pipelines.yml`, `.github/workflows/ci.yml`, `scripts/ci-local.sh`
- `ci/` (step list, JUnit/coverage wrapper, AC tests, golden file)
- `tasks/P-002/`, `docs/technical/platform/ci-pipeline.md`

Outside the lock units and required by the ticket text (see Blockers):
- `mk/ci.mk` and `README.md`: added to the locks by the retry (Makefile stays untouched).

## Steps
- [x] 1. Read ticket, rules, Makefile, README, scripts/forbidden.sh on `origin/main`.
- [x] 2. Check every required path against the lock units (retry: `mk/ci.mk`, `README.md` now in the locks).
- [x] 3. `make ci` wiring in `mk/ci.mk` (steps ci-mod-verify, ci-test, ci-gitleaks, ci-frontend after `check`).
- [x] 4. `bitbucket-pipelines.yml`, `.github/workflows/ci.yml`, `scripts/ci-local.sh`, `ci/setup-image.sh`, `ci/` tests and golden file.
- [x] 5. Docs page `docs/technical/platform/ci-pipeline.md`, README sentence and badge.
- [x] 6. Verify every AC, full `make ci`, RESULT.json, PR.

## Decisions
- `ci` in the lock list is read as the `ci/` directory.
- AC-5's test lives in `ci/` because `scripts/` other than `scripts/ci-local.sh` is not in the locks.
- The root `Makefile` is not edited. `mk/ci.mk` gives `ci` its recipe. GNU make orders the prerequisites of the recipe rule ahead of those of other rules, so listing the steps as prerequisites would have run them before `check`; the recipe runs them through a sub-make instead (`make -n ci` is asserted in AC-5).
- `make help` already lists `ci` from the Makefile. `mk/ci.mk` does not add a second `##` for `ci` (it would print twice); it documents `ci-steps`, `ci-tools`, `ci-mod-verify`, `ci-test`, `ci-gitleaks` and `ci-frontend`.
- Tool versions (`gotestsum` v1.12.0, `gitleaks` v8.21.2) default in `mk/ci.mk`; `versions.yaml` is outside the locks, an entry there wins.
- `go test -covermode=count`, not `atomic`: atomic counters push `TestRedact_NFR1_String4KiBp95` (P-004) from about 6 us to 195 us p95 and fail `make ci`. Variable `CI_COVER_MODE`.
- AC-1 and AC-3 tests narrow the run with make variables (`CHECK_TARGETS`, `CI_GO_PKGS`, `CI_FRONTEND`, `CI_GITLEAKS_RANGE`) so `go test ./ci/...` inside `make test` does not recurse into itself. The unnarrowed `make ci` is in Verification.
- Bitbucket picks up JUnit from `test-results/`; an `after-script` copies `reports/` there so failed steps still publish.
- AC-2 text speaks of the Bitbucket pipeline; it cannot run here. The test proves the parts under our control: the step exits non-zero and `reports/junit.xml` names the failing test; Bitbucket marks the PR build failed when a step fails.
- The ci-status badge points at Bitbucket Pipelines for `Main` (shields.io `bitbucket/pipelines`).

## Blockers
- None. The first run stopped with `lock-escape`; the locks now include `mk/ci.mk` and `README.md`.
- Not exercised here: a real Bitbucket Pipelines run and a GitHub Actions run (no access). `bitbucket-pipelines.yml` and `ci.yml` parse as YAML; `scripts/ci-local.sh` was run in Docker (see Verification).

## Re-plans

## Verification
- `go test ./ci/... -v`: AC1-AC5 pass (all five).
- `DOCKER="sudo -n docker" make ci` on the branch: exit 0 in 73 s on the tree merged with origin/main c7fcf2f (U-015 included), Node 22.22.2; check (fmt, vet, lint, test, forbidden, docs-check with Docker, schemas-check, frontend), `go mod verify`, gotestsum, gitleaks, `ci-frontend` all ran; log in the PR artifacts. `docker` needs `sudo` on this runner, hence `DOCKER=`.
- The runner user cannot reach the Docker socket, so plain `make check` fails in `docs-check` and `TestDocs_AC1_buildsBothSitesStrictWithRenderedMermaid` (P-019 gates that need Docker); with `DOCKER="sudo -n docker"` they pass. The front-end gate needs the latest Node 22 (U-015 deps); the runner default 22.14 fails `pnpm install`, which `ci/setup-image.sh` avoids by installing the current 22.x.
- Fix (CI run 37522304006): AC-1's nested `make ci` ran `./pkg/util/ids/...`, whose AC-5 test runs `go test ./pkg/util/...` and so the redact timing test under CPU load. `ci/ci_test.go` now narrows to `./pkg/util/retry/...` (`narrowPkgs`); `pkg/util/*` untouched. `go test ./... -count=1` passes.

## Review
Self-review of the diff: only lock paths changed (`mk/ci.mk`, `README.md`, `ci/`, `bitbucket-pipelines.yml`, `.github/workflows/ci.yml`, `scripts/ci-local.sh`, `tasks/P-002/`, `docs/technical/platform/ci-pipeline.md`). No credentials in the pipeline files. The one cross-ticket effect is the `-covermode=count` choice, recorded above.
