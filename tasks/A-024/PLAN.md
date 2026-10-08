---
ticket: A-024
prompt: Implement A-024
branch: warp/A-024-FQA-278
status: verifying           # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T18:10
---
# A-024 — Merged /openapi.json, readiness aggregation, docs page, route coverage test

## Goal
qa-api serves one validated OpenAPI 3.1 document merged from the four `api/openapi` files, a Redoc page, an aggregated `/readyz` (ok, degraded, fail with latency) and `GET /v1/version`; a coverage test names any route missing from OpenAPI or `auth.Routes`; `make openapi-check` fails on a stale embedded file or a removed or narrowed field.

## Acceptance criteria -> tests
| AC | Test | Command | Status |
|---|---|---|---|
| AC-1 | `TestOpenAPI_AC1_ServedDocumentIsValidAndHasEveryPathOfTheFourFiles`, `TestOpenAPI_AC1_Merge*`, `TestOpenAPI_AC1_RouterServesTheDocumentAndDocsWithoutAToken` | `go test ./cmd/qa-api/... ./api/... -run 'OpenAPI_AC1'` | pass |
| AC-2 | `TestOpenAPI_AC2_AnUnlistedRouteIsNamedByTheCoverageCheck`, `..._ARouteWithoutARoleRuleIsNamed...`, `TestOpenAPI_AC2_EveryRegisteredRouteIsDocumentedAndHasARoleRule` | `go test ./cmd/qa-api/... -run 'OpenAPI_AC2'` | pass |
| AC-3 | `TestReady_AC3_BusFailWithDBOkIs503AndNamesBothChecks`, `TestReady_AC3_OnlyModelsDegradedIs200WithStatusDegraded` | `go test ./cmd/qa-api/... -run 'Ready_AC3'` | pass |
| AC-4 | `TestOpenAPI_AC4_*` in `api/openapi/merge` and `api/openapi/merge/cmd/openapi-merge` | `go test ./api/openapi/... -run 'OpenAPI_AC4'` and `make openapi-check` | pass |
| AC-5 | `TestOpenAPI_AC5_GeneratedFileMatchesAFreshMerge`, `TestVersion_AC5_*`, plus every test above | `go test ./cmd/qa-api/... -run 'OpenAPI\|Ready\|Version'` | pass |

## Files
- `api/openapi/merge/` (merge, breaking-change diff, `cmd/openapi-merge`), `cmd/qa-api/openapi/` (serve, version, coverage, `openapi_gen.json`, `unmounted.txt`)
- `docs/technical/api/merged-openapi-json-readiness-aggregation.md`, `tasks/A-024/`
- Shared, append-only: `api/openapi/forge-qa.yaml`, `cmd/qa-api/routes.go` (one line), `pkg/lib/auth/routes.go` (one line), `cmd/qa-api/ready.go`
- Outside the lock units, forced by the ACs (see Decisions): `cmd/qa-api/router.go`, `cmd/qa-api/server.go` (+ `server_test.go`, `ready_models_test.go`), `cmd/qa-api/openapi_test.go` (new), `mk/openapi.mk` (new), `go.mod`, `go.sum`

## Steps
- [x] 1. Read ticket, spec.mjs (the merge `packages/contracts` already does), router, readiness registry
- [x] 2. `api/openapi/merge`: raw-YAML merge, normalisation, kin-openapi validation
- [x] 3. `Breaking` diff and `openapi-merge -check`
- [x] 4. `cmd/qa-api/openapi`: embed, `/openapi.json`, `/docs`, `/v1/version`, coverage check
- [x] 5. Readiness: per-check latency, `ok|degraded|fail`, `unpack` check
- [x] 6. OpenAPI entries (`/openapi.json`, `/docs`, `/v1/version`, five `/v1/repo/*` read routes, readiness schema, examples)
- [x] 7. Tests for AC-1..AC-5, existing readiness tests moved to the new body
- [x] 8. `mk/openapi.mk`, technical page
- [x] 9. Verify: `go test ./...`, `go vet`, `golangci-lint`, forbidden, docs-check, `make openapi-check`

## Decisions
- **Merge on raw YAML, validate with kin-openapi.** The ext file refers to components of `forge-qa.yaml`, so per-file loading cannot resolve them. The served bytes are the merged map, not kin's re-marshalling, so 3.1 constructs survive. kin-openapi v0.135.0 is the newest release that needs no `go` directive bump; it validates the 3.0 dialect, so a 3.1 nullable type is rewritten on a copy before validation.
- **Same normalisation as `packages/contracts/scripts/spec.mjs`**, so Zod contracts and the served document read the same text: earlier file wins for a repeated operation, components may not differ, missing `operationId`, path parameters, response descriptions and array `items` are filled, stray keys are dropped. The frozen ext file has an unquoted comma that turns `platform_admin) ...` into a key; dropping unknown keys is why it merges.
- **The ticket says "conflicts fail the build".** Operations repeated by the frozen ext file (`/readyz`, five `/v1/skills/*`) are shadowed, not errors, because failing would make the merge impossible until someone edits the frozen file. Component conflicts and duplicate operationIds do fail. Shadowed operations are returned in `Result.Shadowed`.
- **Generated file lives in `cmd/qa-api/openapi/`**, not `cmd/qa-api/`, because `go:embed` cannot reach a parent directory and the lock unit is `cmd/qa-api/openapi`.
- **`/v1/version` is authenticated** (any role, no project). The frozen ext file lists it as `security: []`; the ticket does not say, a public route under `/v1` would break `TestRouter_AC7_EveryV1RouteHasARule`, and `forge-qa.yaml` is earlier in the merge so its entry wins.
- **`unmounted.txt`.** Most of the 199 documented operations have no handler yet, so "every OpenAPI path must be registered" cannot hold today. An operation counts as implemented when the router registers it or it has a role rule (handler packages mount only when their dependencies are wired in the process). The remaining ones are listed; a stale line fails the test, which is the nudge for the ticket that mounts the route.
- **Readiness body changed** from `checks: {name: "ok"}` to `checks: {name: {status, latencyMs}}` and `failed` became `fail`, as AC-3 requires `checks.bus.status=fail`. The overall status is `ok`, `degraded` or `fail` (was `unavailable`). `TestReady_AC2_*` and `TestModels_AC6_*` were updated to the new body. The `Readiness` schema in `forge-qa.yaml` changed with it; no consumer reads it yet.
- **Edits outside the lock units, forced by the ACs**: `server.go` (the `/readyz` body), `router.go` (mounts `/openapi.json` and `/docs` before `o.Public`, registers the `unpack` check in `loadRouterOptions`), the two readiness tests, `go.mod` and `go.sum` (kin-openapi), `mk/openapi.mk` (the Makefile asks for `mk/<name>.mk`). `cmd/qa-api/openapi_test.go` is a new file because the coverage test needs `newAPIRouter`, which is in package main.
- **Five `/v1/repo/*` routes** (file, blame, prs, pr/{id}, search) had a role rule and a handler (A-019) but no OpenAPI entry; the new coverage check named them, so their entries were added to `forge-qa.yaml` from `docs/technical/api/repository-api.md`.
- **Breaking-change baseline** is a git ref (`OPENAPI_BASE_REF`, default `origin/Main`, else `origin/main`). A ref that is not in the checkout skips the comparison with a notice, so a shallow clone does not fail `make check`.
- **Examples** are `components.examples` entries referenced from the operations (14 examples, 10 operations).

## Blockers
- `make check` stops at the `frontend` gate on this runner: Node 22.14 does not satisfy `jsdom@30` (`^22.22.2`). Every Go gate, `docs-check`, `schemas-check` and `openapi-check` pass. See `tasks/lessons/console--U-018--jsdom-needs-newer-node.md`.
- `bus`, `objstore` and `vault` readiness checks are registered by the tickets that own those dependencies (`Registry.Register`); this ticket provides the aggregation and the tests with fake checks.

## Verification
- `go test ./... ` ok; `go test -race ./cmd/qa-api/... ./api/...` ok.
- `go test ./cmd/qa-api/... -run 'OpenAPI|Ready|Version'` ok.
- `golangci-lint run ./api/... ./cmd/qa-api/... ./pkg/lib/auth/...`: no findings. `make fmt-check vet forbidden openapi-check schemas-check`: ok. `go run ./cmd/docs-check` and the docs build and link check: ok. `gitleaks` on the new directories: no leaks.
- Behaviour demo: removing `archived` from the `Project` schema and regenerating makes `make openapi-check` print `GET /v1/projects/{id}: response 200: field archived removed` and two more lines naming the path and field, exit 1; an additive field passes.

## Review
Adds kin-openapi as a direct dependency. The coverage check is the part later tickets feel: a new `/v1` route needs an OpenAPI entry, a line in `auth.Routes` and, if it was listed, removal of its line from `unmounted.txt`. Follow-up for the owners of `bus`, `objstore` and `vault`: register their checks. No lessons: no corrections.
