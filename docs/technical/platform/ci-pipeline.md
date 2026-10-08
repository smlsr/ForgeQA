---
title: CI pipeline
ticket: P-002
audience: technical
related: [P-001, P-019, U-020]
updated: 2026-10-06
---
# CI pipeline

CI = `make ci`. One command runs the same gates a reviewer runs locally, plus the checks that only make sense on a server: JUnit and coverage reports, `go mod verify`, a credential scan of the commits in the change and the front-end build. Bitbucket Pipelines is the system of record. A GitHub Actions workflow mirrors it for forks and mirrors, and `scripts/ci-local.sh` runs the same steps in a local container. All three call the same two commands, so there is nothing to keep in step except the steps themselves.

## How it works

```mermaid
flowchart TD
  bb[bitbucket-pipelines.yml] --> setup
  gh[.github/workflows/ci.yml] --> setup
  local[scripts/ci-local.sh] --> setup
  setup["bash ci/setup-image.sh<br/>Node 22, pnpm, Playwright browser, golangci-lint, gotestsum, gitleaks, PR base ref"] --> ci[make ci]
  ci --> check["check<br/>fmt-check vet lint test forbidden + mk/*.mk gates"]
  check --> verify[ci-mod-verify<br/>go mod verify]
  verify --> test["ci-test<br/>gotestsum: reports/junit.xml, coverage/coverage.out"]
  test --> leaks["ci-gitleaks<br/>commits of this change"]
  leaks --> fe["ci-frontend<br/>pnpm install --frozen-lockfile, turbo lint typecheck test build, Vitest JUnit"]
```

`mk/ci.mk` holds the steps. The root `Makefile` declares `ci: check`; `mk/ci.mk` gives `ci` its recipe, which runs the steps after `check` through a sub-make. GNU make runs the prerequisites of the rule that carries the recipe before those of other rules, so listing the steps as prerequisites would have started them ahead of `check`. The order is fixed in `CI_STEPS`, printed by `make ci-steps` and pinned by `ci/testdata/steps.golden`.

| Step | Target | What it does | Fails when |
|---|---|---|---|
| 1 | `check` | The gates of `make check`: gofmt, vet, golangci-lint, `go test`, `scripts/forbidden.sh`, docs, schemas and front-end gates from other `mk/*.mk` files. | any gate fails |
| 2 | `ci-mod-verify` | `go mod verify`. | a cached module differs from `go.sum` |
| 3 | `ci-test` | `go test -json` through `gotestsum --raw-command`. Writes `reports/junit.xml`, `reports/go-test.json` and `coverage/coverage.out`. | a test fails; the JUnit file is still written and names the test |
| 4 | `ci-gitleaks` | `gitleaks git` over the commits of this change, redacted, verbose. | a credential pattern is found; the output names the file and line |
| 5 | `ci-frontend` | `pnpm install --frozen-lockfile`, `turbo run lint typecheck test build`, `pnpm --filter @forge-qa/console gen` (the route tree is gitignored and a Turborepo cache hit skips the script that makes it), then `vitest run --reporter=junit` in every package that depends on Vitest, one file per package in `reports/vitest/`. Prints a notice and skips when the repository has no `package.json`. | any task fails |

`ci-test` and `ci-gitleaks` depend on `ci-tools`, which installs `gotestsum` and `gitleaks` into `GOPATH/bin` when they are missing (`go install`, versions in `GOTESTSUM_VERSION` and `GITLEAKS_VERSION`; a `versions.yaml` entry with the same name wins). `ci/setup-image.sh` also runs `make tools` for `golangci-lint`, installs Node 22 from nodejs.org when the image has an older one (no apt mirror needed), runs `pnpm install` and installs the Playwright Chromium build for every package that depends on `@playwright/test`.

**Which commits gitleaks scans.** `CI_GITLEAKS_RANGE` when set. Otherwise `origin/Main..HEAD` or `origin/main..HEAD`, whichever exists and differs from `HEAD`; on the default branch itself it scans `HEAD~1..HEAD`. In a pull-request pipeline `ci/setup-image.sh` fetches the destination branch (`BITBUCKET_PR_DESTINATION_BRANCH` or `GITHUB_BASE_REF`) so the range exists. Values are redacted in the output.

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| Command | `make ci` | The only CI entry point. Exit 0 means every step passed. |
| Command | `make ci-steps` | Prints `check` and the steps after it, one per line. |
| Command | `make ci-tools`, `ci-mod-verify`, `ci-test`, `ci-gitleaks`, `ci-frontend` | Each step on its own; listed by `make help`. |
| Script | `scripts/ci-local.sh [--list]` | Runs `ci/setup-image.sh` and `make ci` in `golang:1.23` with `postgres:16` and `redis:7` on a private Docker network. `--list` prints the steps and needs no Docker. |
| Script | `ci/setup-image.sh` | Idempotent image preparation. |
| File | `bitbucket-pipelines.yml` | `main` and `Main` branch pipeline and a pull-request pipeline, one step each. |
| File | `.github/workflows/ci.yml` | Same two commands on `ubuntu-latest` with the same service containers. |

## Data

Reports are written under the repository root and are gitignored.

| Path | Content |
|---|---|
| `reports/junit.xml` | Go test results as JUnit XML. |
| `reports/go-test.json` | The raw `go test -json` stream. |
| `reports/vitest/<package>.xml` | One Vitest JUnit file per front-end package. |
| `coverage/coverage.out` | Go coverage profile (`mode: count`). |

## Config keys

No application config keys. Make variables, all optional:

| Variable | Default | Use |
|---|---|---|
| `CI_GO_PKGS` | every package outside `FORGEQA/` | Narrow `ci-test`. |
| `CI_REPORTS_DIR`, `CI_COVERAGE_DIR` | `reports`, `coverage` | Redirect the reports. |
| `CI_COVER_MODE` | `count` | `go test -covermode`. Not `atomic`: its counters slow the byte-scanning loops in `pkg/util/redact` past that package's 50 µs budget test. |
| `CI_FRONTEND` | `1` | `0` skips `ci-frontend`. |
| `CI_GITLEAKS_RANGE` | see above | Git revision range to scan. |
| `CI_GITLEAKS_SOURCE` | `.` | Repository to scan. |
| `GOTESTSUM_VERSION`, `GITLEAKS_VERSION` | `v1.12.0`, `v8.21.2` | Tool versions. |

## Pipeline behaviour

- **Bitbucket.** Image `golang:1.23`, step size `2x`, `max-time: 10`. Services: `postgres:16` (trust authentication, no stored credentials), `redis:7`, and `docker` for the docs gate. Caches: Go modules keyed on `go.sum`, `/go/bin`, the pnpm store keyed on `pnpm-lock.yaml`, and `.turbo` for the Turborepo local cache. `after-script` copies `reports/` to `test-results/` so Bitbucket shows the JUnit files as the step's test report, also after a failure; `coverage/**` and `reports/**` are artifacts. A failed step fails the pull-request build status.
- **GitHub.** Checkout with full history, `setup-go`, `setup-node` 22 with the pnpm cache, a `.turbo` cache, the same two commands, and `reports/` plus `coverage/` uploaded as an artifact even when the build fails.
- **No credentials in the files.** Neither file contains a credential value. A step that needs one reads a Bitbucket repository variable or a GitHub secret by reference (`$NAME`, `${{ secrets.NAME }}`); `TestCI_AC4_NoPlaintextCredentials` fails on any other line that matches `token|password|secret`.

## Failure modes

| Symptom | Cause | Fix |
|---|---|---|
| `gotestsum missing` or `gitleaks missing` | `go install` could not reach the module proxy | Run `make ci-tools` with network access, or put the binaries on `PATH`. |
| `ci-gitleaks` scans all history | no `origin/Main` or `origin/main`, and no `HEAD~1` | Set `CI_GITLEAKS_RANGE`. |
| `docs-check` fails with a Docker permission error | `make check` includes the docs gate, which runs `docker` | Add the user to the `docker` group, or run `scripts/ci-local.sh`. |
| `ci-frontend` fails on `pnpm install` | lockfile out of date, or Node older than an `engines.node` entry | Run `pnpm install` and commit the lockfile; use the latest Node 22 (`ci/setup-image.sh` installs it). |
| Playwright tests fail with `ERR_CONNECTION_REFUSED` on port 4173 | another process holds or kills the gallery dev server on that port | Free the port and re-run. |

## Observability

The pipeline writes no application logs. Evidence is the JUnit and coverage files, the artifacts above and the step output. Gitleaks output is redacted.

## How to run

```bash
make ci                      # everything, on this machine
make ci-steps                # the ordered steps
scripts/ci-local.sh          # the same steps in a golang:1.23 container with postgres and redis
scripts/ci-local.sh --list   # the step list only
go test ./ci/...             # acceptance tests of this page (one per acceptance criterion)
```

Needs Go 1.23, Node 22 with Corepack and, for the docs gate, Docker. `make tools ci-tools` installs the Go tools.
