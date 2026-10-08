---
title: Chi middleware, UnpackToken auth, roles, errors and pagination
ticket: P-008
audience: technical
related: [P-001, P-003, P-004, P-005, P-007, A-023, A-024]
updated: 2026-10-07
---
# Chi middleware, UnpackToken auth, roles, errors and pagination

Every `/v1` route of qa-api runs through one middleware chain. It decodes the bearer token, proves the caller belongs to the project, applies the role list of the route, and shapes every refusal as `{"code","message"}`. A handler never sees a token, never reads a tenant from a body and never writes its own 401. This page is for an engineer on call or a developer adding a route.

Code: `pkg/lib/auth` (chain), `pkg/lib/httpx` (errors, JSON, pages, outer middleware), `cmd/qa-api/router.go` (wiring), `cmd/unpack-stub` (local token server), `db/migrations/006_idempotency.sql`.

## How it works

```mermaid
flowchart TD
  req[Request] --> log[Request logger: req_id]
  log --> rec[Recoverer: panic becomes 500 internal]
  rec --> cors[CORS: preflight answered here]
  cors --> otel[OTel span]
  otel --> pub{Path}
  pub -->|/healthz /readyz /openapi.json /intake/*| open[Handler without a token]
  pub -->|/v1/...| bearer[Bearer: UnpackToken, claims on context]
  bearer --> rate[RateLimit per subject]
  rate --> proj[Project: path or X-Forge-Project, membership]
  proj --> req2[Require: role list of the route]
  req2 --> idem[Idempotency: replay or run]
  idem --> h[Handler]
  bearer -->|401| deny[auth.denied log, audit for 403]
  proj -->|403 or 404| deny
  req2 -->|403| deny
```

The `/v1` part runs after Chi has matched the route, because `Project` and `Require` find their rule by the registered pattern (`/v1/projects/{projectId}/runs`, not the concrete path). A path that matches no route is a plain 404 `not_found` before authentication.

### Bearer

`Authorization: Bearer <token>` is split and passed to `Unpacker.UnpackToken`. Nothing else in the code base parses a token. The unpacker returns claims or one of three typed errors; every failure is `401 {"code":"unauthorized"}` with `WWW-Authenticate: Bearer`.

| Case | Message |
|---|---|
| no `Authorization` header | `missing bearer token` |
| `Bearer` alone, another scheme, extra words | `malformed authorization header` |
| `ErrExpired` | `token expired` |
| `ErrNoTenant` (or claims with an empty tenant) | `token has no tenant` |
| `ErrMalformed` and any other unpacker error | `invalid token` (an unexpected error is also logged at error level, without the token) |

Unpackers, selected by `QA_UNPACK_TOKEN_MODE`:

| Mode | Type | Notes |
|---|---|---|
| `stub` (default) | `StubUnpacker` | Reads `QA_UNPACK_STUB_FILE` (`fixtures/data/tokens.json`) in process. `"expired": true` gives `ErrExpired`, an unknown token `ErrMalformed`. |
| `module` | `ModuleUnpacker` | Wraps the company module. The module is not in this repository: a deployment links a build-tagged file that calls `auth.RegisterModule(fn)`. Without it startup fails with `ErrModuleUnavailable`. A module error that is not typed becomes `ErrMalformed`, so a module bug never grants access. |
| `jwks-url` | `JWKSUnpacker` | Reserved. Startup fails with `ErrJWKSNotImplemented`. |

### Project

The project comes from the `{projectId}` path parameter or the `X-Forge-Project` header; if both are present they must agree (400 otherwise). The project is looked up first, in any tenant. Then:

| Situation | Answer |
|---|---|
| project missing, of another tenant, or of another sub-tenant | `404 not_found`, message `project not found`, no name or id in the body. The missing and the foreign case are byte-identical, so existence does not leak. |
| caller is `tenant_admin` or `platform_admin` | allowed |
| the token lists the project in `projectIds` | allowed |
| a `qa_project_members` row exists for the token subject | allowed |
| otherwise | `403 forbidden`, audited |

An empty `projectIds` grants nothing to a role below `tenant_admin`. A route whose rule has `Project: true` and a request without a project is a 400.

### Require and the route table

`pkg/lib/auth/routes.go` holds the only list of roles. A rule is `{Method, Pattern, Roles, Project}`; the second line below is an example of a project route, not a registered one:

```go
var Routes = Rules{
	{Method: "POST", Pattern: "/v1/_debug/publish", Roles: RolesPlatformAdmin},
	{Method: "POST", Pattern: "/v1/projects/{projectId}/runs", Roles: RolesRun, Project: true},
}
```

Role sets nest upwards: `RolesRead` (viewer and above), `RolesRun` (qa), `RolesApprove` (approver), `RolesProjectAdmin`, `RolesTenantAdmin`, `RolesPlatformAdmin`. A ticket that adds a route adds one line here and one in `cmd/qa-api/routes.go`. A route without a line is refused with 403, and `TestRouter_AC7_EveryV1RouteHasARule` walks the router and fails for it.

A refused role is `403 forbidden`, logged as `auth.denied` and written to `qa_audit` (`action = auth.denied`, payload `action`, `method`, `route`, `reason`, `roles`, `required`).

### Errors, JSON and pages (`httpx`)

Handlers return errors:

```go
r.Get("/v1/runs/{id}", httpx.Handle(func(w http.ResponseWriter, r *http.Request) error {
	run, err := runs.Get(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		return httpx.NotFound("run not found")
	}
	return httpx.WriteJSON(w, http.StatusOK, run)
}))
```

| Helper | Purpose |
|---|---|
| `httpx.E(code, msg)`, `BadRequest`, `Unauthorized`, `Forbidden`, `NotFound`, `Conflict`, `Unprocessable`, `Internal` | Typed errors; the status follows the code. |
| `httpx.Handle(fn)` | Writes a returned `*Error` as is; any other error is logged and becomes `500 internal` with a generic message. |
| `WriteJSON`, `WriteError`, `WriteErr` | Response writers; the body of an error is exactly `code` and `message`. |
| `ParsePage(r)` | `?limit` (default 50, above 500 lowered to 500, below 1 is 400) and `?cursor` (opaque, at most 1024 bytes). |
| `PageResponse(items, next)` | `{"items":[...],"nextCursor":"..."}`; the last page has `"nextCursor":null` and an empty list is `[]`. |
| `DecodeJSON(r, &v, maxBytes, opts...)` | Reads a body, drops the top-level keys `tenant_id`, `tenantId`, `project_id`, `projectId`, `subtenant_id`, `subTenantId` (ignored, not rejected), logs their names at debug as `ignored_body_tenant_fields`, never the values. `httpx.Strict()` rejects other unknown fields. Too large is 413, anything else wrong is 400. |

### Idempotency

A `POST` with `Idempotency-Key` inside a project is fingerprinted by method, path and body. The first request runs and a 2xx response is stored with its status, `Content-Type`, `Location` and body. For 24 hours the same key and fingerprint returns the stored response with `Idempotent-Replayed: true` and the handler does not run; the same key with a different fingerprint is `409 idempotency_conflict`. Responses that are not 2xx are not stored, so a failed attempt can be retried. The path is part of the fingerprint so a key reused on another route cannot replay the wrong response. Requests with the same key inside one process wait for each other; across replicas the primary key `(project_id, key)` keeps the first stored response. Outside a project (a tenant level route) the middleware does nothing, because the table is project scoped.

### RateLimit, CORS, Recoverer

- `RateLimit(QA_RATE_LIMIT_RPS)`: token bucket per subject (burst `ceil(rps)`), in process. Over the limit: `429 rate_limited` with `Retry-After`. `0` turns it off.
- `CORS(QA_CORS_ORIGINS)`: exact origin match, never `*`. A preflight from a listed origin is answered 204 before authentication.
- `Recoverer`: a panic is logged at error level with the stack and answered `500 {"code":"internal","message":"internal error (req_id <id>)"}`. The body never has the panic value or a stack.

## Interfaces

| Symbol | Where |
|---|---|
| `auth.Unpacker`, `auth.NewUnpackerFromEnv`, `auth.StubUnpacker`, `auth.ModuleUnpacker`, `auth.JWKSUnpacker` | `unpacker.go` |
| `auth.Bearer`, `auth.Project`, `auth.Require`, `auth.Idempotency`, `auth.RateLimit` | `middleware.go`, `idempotency.go`, `ratelimit.go` |
| `auth.ClaimsFrom(ctx)`, `auth.ProjectFrom(ctx)` | `context.go` |
| `auth.Directory` (`NewDBDirectory`, `NewMemoryDirectory`), `auth.Auditor` (`NewDBAuditor`, `MemoryAuditor`), `auth.IdempotencyStore` (`NewDBIdempotencyStore`, `MemoryIdempotencyStore`) | `directory.go`, `audit.go`, `idempotency.go` |
| `auth.Routes`, `auth.Rules` | `routes.go` |
| `authtest.Unpacker(t)`, `authtest.Directory(t)` | test helpers over the fixture tokens and projects |

`cmd/qa-api/router.go` builds the router (`newAPIRouter`) and reads the environment (`loadRouterOptions`). `routerOptions.Public` is the hook where A-024 mounts `/openapi.json` and A-023 mounts `/intake/*`, outside Bearer.

`cmd/unpack-stub` serves the same token table over HTTP for the console dev login: `GET /whoami` with a bearer token returns the claims, `GET /healthz` returns `{"status":"ok"}`. qa-api never calls it.

## Data

`qa_idempotency_keys (project_id, key, body_sha, status, response JSONB, created_at)`, primary key `(project_id, key)`, index on `created_at`; row level security as in `005_rls.sql`. See `docs/technical/contracts/SCHEMA-ADDENDUM-2.md`. The table has no sweeper yet; a scheduled job runs `DELETE FROM qa_idempotency_keys WHERE created_at < now() - interval '24 hours'`. Expired rows are already ignored and replaced on the next `Put`.

## Config keys

| Key | Default | Meaning |
|---|---|---|
| `QA_UNPACK_TOKEN_MODE` | `stub` | `stub`, `module` or `jwks-url` |
| `QA_UNPACK_STUB_FILE` | `fixtures/data/tokens.json` | token table of stub mode |
| `QA_UNPACK_STUB_ADDR` | `:8099` | listen address of `cmd/unpack-stub` |
| `QA_RATE_LIMIT_RPS` | `50` | requests per second per subject; `0` is off |
| `QA_CORS_ORIGINS` | `http://localhost:3100` | comma separated exact origins |
| `DATABASE_URL` | none | Postgres for the directory, audit log and idempotency store |
| `QA_ENV` | `prod` | `dev` runs without `DATABASE_URL` on the seeded projects and in-memory stores |

## Failure modes

| Symptom | Cause | What to do |
|---|---|---|
| every `/v1` call is 401 `invalid token` | no token table: `QA_UNPACK_STUB_FILE` missing (log `auth_unpacker_missing`) or the token is unknown | set the file; in production use the `module` mode |
| every project route is 404 | no `DATABASE_URL` outside dev (log `auth_database_missing`) | set `DATABASE_URL` |
| a valid project is 404 for a token | the project belongs to another tenant or sub-tenant, or does not exist | compare `tenantId` of the token with the project |
| 403 `forbidden` on a new route | no line in `auth.Routes`, or the role is not in it (`auth.denied` reason `route_without_rule` or `role_not_allowed`) | add the line |
| 500 `internal (req_id ...)` | a panic or an unexpected error | find the `req_id` in the log: `panic_recovered` with the stack, or `handler_error` |
| 429 `rate_limited` | the subject sent more than `QA_RATE_LIMIT_RPS` | wait `Retry-After`, or raise the limit |
| 409 `idempotency_conflict` | the key was reused with another method, path or body inside 24 hours | use a new key |
| startup fails with `ErrModuleUnavailable` | `QA_UNPACK_TOKEN_MODE=module` and the company module is not linked | build with the file that calls `auth.RegisterModule` |

## Observability

Logs (every line has `service`, `module`, `req_id`; tokens and claims other than subject, tenant and roles are never logged):

| Event | Level | Fields |
|---|---|---|
| `auth.denied` | warn | `reason`, `route`, `subject`, `tenant_id` |
| `ignored_body_tenant_fields` | debug | `keys` |
| `panic_recovered` | error | `panic`, `stack` |
| `handler_error` | error | `error` |
| `unpack_token_failed`, `project_check_failed`, `audit_record_failed`, `idempotency_put_failed` | error | `error` |

Metrics: `forgeqa_http_requests_total` and `forgeqa_http_request_ms` come from the OTel middleware, by route template and status class. The ticket also names `forgeqa_auth_denied_total`; it is not in the metric catalog of `pkg/util/otel`, so denials are counted through the `auth.denied` log and the 4xx status classes until the catalog has the row.

## How to run

```bash
go test ./pkg/lib/auth/... ./pkg/lib/httpx/... ./cmd/qa-api/... ./cmd/unpack-stub/...
# Postgres backed stores (scratch database, migrations applied):
DATABASE_URL=postgres://forgeqa:forgeqa@localhost:5432/forgeqa?sslmode=disable \
  go test -tags integration ./pkg/lib/auth/...
# local dev: stub tokens and the console login
go run ./cmd/unpack-stub &
curl -H 'Authorization: Bearer tok-t1-qa' localhost:8099/whoami
QA_ENV=dev go run ./cmd/qa-api
```

Fixture tokens: `tok-t1-admin`, `tok-t1-qa`, `tok-t1-approver`, `tok-t1-viewer`, `tok-t1-loom`, `tok-t2-qa`, `tok-expired` (see `FORGEQA/spec/UNPACK_TOKEN.md`).
