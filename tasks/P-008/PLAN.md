---
ticket: P-008
prompt: Implement P-008
branch: warp/P-008-FQA-244
status: pr-open           # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T01:05
---
# P-008 — Chi middleware: UnpackToken auth, membership, roles, errors, pagination

## Goal
One middleware chain for every `/v1` route: Bearer -> UnpackToken, project membership (403/404), per-route role table, `{code,message}` errors, pagination, idempotency, rate limit, CORS, recoverer. Handlers stay five lines long.

## Acceptance criteria -> tests
| AC | Test | Command | Status |
|---|---|---|---|
| AC-1 | `TestAuth_AC1_BearerSetsClaimsOnTheContext` | `go test ./pkg/lib/auth -run AC1` | pass |
| AC-2 | `TestAuth_AC2_MissingMalformedAndExpiredAre401`, `TestRouter_AC2_V1Is401AndHealthzStays200` | `go test ./pkg/lib/auth ./cmd/qa-api -run AC2` | pass |
| AC-3 | `TestAuth_AC3_ProjectOfAnotherTokenIs403AndOtherTenantIs404` | `go test ./pkg/lib/auth -run AC3` | pass |
| AC-4 | `TestHTTPX_AC4_DecodeJSONIgnoresTenantAndProjectKeys` | `go test ./pkg/lib/httpx -run AC4` | pass |
| AC-5 | `TestAuth_AC5_IdempotencyReplaysAndConflicts` | `go test ./pkg/lib/auth -run AC5` | pass |
| AC-6 | `TestAuth_AC6_RoleNotInAllowListIs403AndAudited` | `go test ./pkg/lib/auth -run AC6` | pass |
| AC-7 | `TestRouter_AC7_EveryV1RouteHasARule` | `go test ./pkg/lib/auth/... ./cmd/qa-api/...` | pass |

## Files (all inside the lock units unless listed under Decisions)
- `pkg/lib/auth/` (+ `authtest/`), `pkg/lib/httpx/`, `cmd/qa-api/router.go` (+ test), `cmd/unpack-stub/`
- `db/migrations/006_idempotency.sql`, `docs/technical/platform/chi-middleware.md`, `tasks/P-008/`
- Shared, append-only: `docs/technical/contracts/SCHEMA-ADDENDUM-2.md`, `docs/technical/contracts/CONFIG-KEYS.md`, `api/openapi/forge-qa.yaml`, `cmd/qa-api/routes.go` (unchanged: the debug line is already there)

## Steps
- [x] 1. Read ticket, UNPACK_TOKEN.md, schema, existing router
- [x] 2. `pkg/lib/httpx`: errors, JSON, pagination, DecodeJSON, Recoverer, CORS
- [x] 3. `pkg/lib/auth`: unpackers, Bearer, Project, Require, routes table, audit, idempotency, rate limit
- [x] 4. `006_idempotency.sql` + model
- [x] 5. `cmd/qa-api/router.go`, `cmd/unpack-stub`
- [x] 6. Tests for AC-1..AC-7 and the helpers
- [x] 7. Contracts: SCHEMA-ADDENDUM-2, CONFIG-KEYS, OpenAPI
- [x] 8. Technical page
- [x] 9. `make check` pieces, integration tests on a scratch database
- [ ] 10. RESULT.json, PR

## Decisions
- **Post-routing chain.** Project and Require find their rule by the registered Chi route pattern, so the `/v1` chain sits in an inline `Group` (runs after routing). A path that matches no route is a plain 404 `not_found` (the existing `TestRouting_AC4` expects that code), every registered `/v1` route is 401 without a token.
- **Bearer token mapping.** Every unpack error is a 401; an error that is not one of the typed errors is logged at error level and answered `invalid token`.
- **Project lookup before membership.** The project is looked up first (any tenant); a missing project and a project of another tenant or sub-tenant are the same 404 with no name, so existence never leaks. Inside the tenant: tenant_admin/platform_admin pass, then the token's `projectIds`, then a `qa_project_members` row. Empty `projectIds` grants nothing to a non-admin.
- **Rule table is data.** `auth.Routes` is a `Rules` slice; `Project` and `Require` take the table as a parameter so tests use their own. A `/v1` route without a rule is refused 403 (fail closed).
- **Idempotency key scope.** `(project_id, key)`, fingerprint = SHA-256 of method, path and body (the ticket says body; including method and path stops a key reused on another route from replaying the wrong response). Only 2xx responses are stored. It is a no-op outside a project (the table is project scoped, with the 005 RLS pattern). Same-key requests inside one process are serialized with a keyed mutex; across replicas the primary key keeps the first stored response.
- **No new Go module.** CORS, token bucket and keyed mutex are standard library; `go.mod` is untouched.
- **`ModuleUnpacker`.** The company module is not in this repository. `auth.RegisterModule(fn)` is called from a build-tagged file of the deployment, so `pkg/lib/auth` itself never imports it. `QA_UNPACK_TOKEN_MODE=module` without a registered module fails startup. `JWKSUnpacker` is a reserved stub that always errors.
- **tokens.json fallback.** `fixtures/data/tokens.json` is not tracked on `main`; tests read it through `authtest`, which falls back to the frozen copy in `FORGEQA/spec/fixtures` (the same rule `dbtest` uses).
- **Edits outside the lock, forced by the new table:** `pkg/lib/db/models` (new model + `All()` line, because `TestModels_AC3_EveryMigratedTableHasExactlyOneModel` needs one), `pkg/lib/db/models/models_test.go` (57 -> 58 tables), `pkg/lib/db/schema_test.go` (006 in the applied versions), `cmd/qa-api/server.go` and `main.go` (the router moved to `router.go`; the log line uses the shared request logger; `main` builds the router from the environment).
- **Degraded start.** Without `DATABASE_URL` outside `QA_ENV=dev`, or without the default token file, qa-api still starts and fails closed (every project is 404, every `/v1` request 401) so the compose stack stays healthy until the compose file wires a token table and a database.

## Blockers
- `forgeqa_auth_denied_total` (ticket metrics) is not in the P-005 metric catalog (`pkg/util/otel/catalog.go`, `OTEL.md`), and `otel.Counter` panics outside prod for unknown names. Not added here; the denials are counted in logs (`auth.denied`) and in `forgeqa_http_requests_total` by status class. Needs a catalog row from P-005's owner.
- `deploy/compose/docker-compose.yml` still runs the placeholder `unpack-stub`; switching it to the new binary needs an image and is outside the locks.
- `/openapi.json` and `/intake/*` are owned by A-024 and A-023; the router exposes `routerOptions.Public` as the mount point outside Bearer.

## Verification
- `go test ./pkg/lib/auth/... ./pkg/lib/httpx/... ./cmd/qa-api/... ./cmd/unpack-stub/... -race -count=1`: ok (auth 75% of statements without Postgres, httpx 94%).
- `go test -tags integration ./pkg/lib/auth/... ./pkg/lib/db/... -count=1` on a scratch database with 001-006 applied (`scripts/install-schema.sh`, `--verify` ok, 54 tables): ok.
- Mutation checks: `Require` always allowing fails AC-6 tests; dropping the tenant comparison in `Project` fails AC-3 tests.
- `make check` (fmt-check, vet, lint, test, forbidden, docs-check with the mkdocs build and link check, frontend turbo tasks, schemagen, opa tests): exit 0 under Node 22.22.2.
- `gitleaks detect --log-opts origin/main..HEAD`: no leaks.
- `pnpm turbo run gen --filter=@forge-qa/contracts` after the OpenAPI components change: no diff in generated output.
