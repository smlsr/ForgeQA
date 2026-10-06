---
ticket: P-001
prompt: Implement P-001
branch: cursor/p-001-fqa-227-skeleton-05f8
status: pr-open            # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-06T18:10
---
# P-001 — Monorepo skeleton: Makefile, qa-api healthz/readyz, compose, lint gates

## Goal
A tree that compiles, a Makefile with fixed target names and a `check` gate, a qa-api exposing `/healthz` and `/readyz`, a compose stack that boots the sidecars, and the forbidden-import grep gate.

## Acceptance criteria → tests
| AC | Test name | Command (exactly as in the ticket) | Status |
|---|---|---|---|
| AC-1 | `TestCompose_AC1_stackDeclaresHealthyServices` (static) + `TestHealth_AC1_healthzExactBody` | `make compose-up` then `curl localhost:8080/healthz` (needs docker; see Blockers) | partial |
| AC-2 | `TestReady_AC2_okWithNoChecks`, `TestReady_AC2_failingCheckIs503` | `go test ./cmd/qa-api/... -run AC2` | pass |
| AC-3 | `TestForbidden_AC3_ginImport`, `TestForbidden_AC3_autoMigrate` | `make forbidden` (script) / `go test ./cmd/qa-api/... -run AC3` | pass |
| AC-4 | `TestRouting_AC4_v1WithoutAuthIs404HealthzStays200` | `go test ./cmd/qa-api/... -run AC4` | pass |
| AC-5 | n/a (gate) | `make check` | pass |
| AC-6 | `TestMake_AC6_helpListsEveryTarget`, `TestVersion_AC6_flagPrintsVersion` | `make help`, `make build && ./bin/qa-api --version` | pass |

## Files (all inside lock units, the append-only list, or named by the ticket's What)
- `cmd/qa-api/` — main, router, readiness registry, tests
- `Makefile`, `scripts/forbidden.sh`, `scripts/versions-env.sh` — gates and env generation
- `deploy/compose/` — compose file and collector placeholder config
- `images/qa-api/` — Dockerfile and its dockerignore
- `go.mod`, `go.sum`, `.golangci.yml`, `.editorconfig`, `VERSION`, `versions.yaml`, `README.md`, `.gitignore`
- `api/openapi/forge-qa.yaml` — `/readyz` path (append-only shared file)
- `docs/technical/platform/monorepo-skeleton.md`, `tasks/P-001/`

## Steps
- [x] 1. Plan
- [x] 2. go.mod, qa-api (router, healthz, readyz registry), unit tests — proves: `go test ./cmd/qa-api/...`
- [x] 3. scripts/forbidden.sh + tests — proves: AC-3
- [x] 4. Makefile (help, check, CHECK_TARGETS, mk/*.mk include), lint config — proves: AC-5/AC-6
- [x] 5. versions.yaml, versions-env.sh, Dockerfile, compose — proves: `docker compose config` equivalent static test
- [x] 6. OpenAPI /readyz, README, docs page
- [x] Verify: every AC command, `make check`, self-review of the full diff
- [x] RESULT.json filled, PR opened

## Decisions
- Go version line is `go 1.23.0` (not `1.23`): a bare `1.23` is not a valid toolchain name for the Go 1.22 binary on the runner and breaks auto-download.
- `/readyz` with no registered checks returns `{"status":"ok","checks":{}}` (AC-2). The What paragraph mentions `checks:{db:'skipped'}`; the AC is the testable statement and the DB ticket registers `db` itself. Recorded in `RESULT.json.openQuestions`.
- Failing readiness checks put the check name with the value `failed` in `checks`; the error text is logged, not returned (it may contain connection strings).
- `readiness.Registry` lives in `cmd/qa-api/ready.go` as `Registry` in package main, so later tickets register from `cmd/qa-api/wire.go`.
- The collector placeholder config is `deploy/compose/otel-collector.placeholder.yaml`: `deploy/otel/` is owned by P-005, so this ticket does not create files there. P-005 repoints the mount.
- `go.mod`, `go.sum`, `.golangci.yml`, `.editorconfig`, `scripts/versions-env.sh` are named by the ticket's What/notes and no other ticket owns them; treated as part of the skeleton.
- No `pkg/util/log` yet (P-004): qa-api uses zerolog directly in `main.go` with `LOG_LEVEL`; P-004 can swap the constructor.
- `forgeqa_http_requests_total` is not exported yet: the OTel SDK wiring belongs to the observability tickets; no AC covers it.
- Placement and otel-collector images are distroless (no shell), so they have no container healthcheck; compose `--wait` treats them as ready when running. qa-api uses its own `--healthcheck` flag.
- Image tags are pinned in `versions.yaml`; the `digest` column is empty until the release pipeline (I-007) resolves digests.

## Blockers
None. (Earlier: no docker daemon; resolved, AC-1 ran live in fix attempt 1.)

## Re-plans

## Verification
- `make check` (fmt-check, vet, golangci-lint v1.62.2, go test, forbidden): exit 0. `make ci`: exit 0.
- `go test -v ./cmd/qa-api/...`: 23 tests pass, none skipped (AC-1 healthz body, AC-2 ok/503, AC-3 gin and the auto-migrate call fail with file and token, AC-4 `/v1/anything` 404 JSON while `/healthz` 200, AC-6 help lists every target and `make build` stamps VERSION).
- `make build && ./bin/qa-api --version` prints `0.1.0`. Running `QA_HTTP_ADDR=127.0.0.1:18080 ./bin/qa-api` then curl: `/healthz` 200 `{"status":"ok"}`, `/readyz` 200 `{"status":"ok","checks":{}}`, `/v1/anything` 404 `{"code":"not_found",...}`; `./bin/qa-api --healthcheck` exit 0.
- `scripts/forbidden.sh` on a scratch tree with a gin import, the auto-migrate call and `fmt.Println`: exit 1, three `file:line: forbidden token ...` lines.
- AC-1 live (fix attempt 1): `make compose-down && make compose-up` exit 0 with all services healthy; `curl -i localhost:8080/healthz` 200 `{"status":"ok"}`. The pinned `minio/minio` release no longer pulls, so `versions.yaml` now pins `bitnamilegacy/minio:2024.10.2` (same upstream build) and the MinIO healthcheck is curl on `/minio/health/ready` instead of `mc ready local`.

## Review
Adds the Go module, qa-api (Chi, zerolog, readiness registry, `--version`, `--healthcheck`), Makefile with a `CHECK_TARGETS` plus `mk/*.mk` extension point, forbidden gate, `versions.yaml` with the env generator, Dockerfile, compose stack, OpenAPI `/readyz`, README and the technical page. Risks: compose and the Dockerfile are not booted on this runner, and the otel-collector and Dapr placement containers cannot expose a healthcheck. Follow-ups: P-005 repoints the collector mount; P-004 swaps in `pkg/util/log`; the observability tickets add `forgeqa_http_requests_total`; A-024 should reconcile `/readyz` appearing in both `forge-qa.yaml` and `forge-qa-ext.yaml`. No lessons: no corrections.
