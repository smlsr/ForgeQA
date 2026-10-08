---
title: Merged OpenAPI, readiness aggregation, version and route coverage
ticket: A-024
audience: technical
related: [P-001, P-008, P-018, U-016, A-005, A-006, A-018, A-019]
updated: 2026-10-07
---
# Merged OpenAPI, readiness aggregation, version and route coverage

qa-api serves one OpenAPI document that is the merge of the four files in `api/openapi`, a reference page for it, an aggregated `/readyz` and `GET /v1/version`. A coverage test keeps the router, the OpenAPI document and the role table in `pkg/lib/auth/routes.go` in step, so no route ships without an entry in each. The console client, the CLI and partners read `/openapi.json`; installers and Kubernetes gate traffic on `/readyz`.

## How it works

```mermaid
flowchart LR
  y["api/openapi/*.yaml (four files)"] -->|"openapi-merge (go generate)"| g["cmd/qa-api/openapi/openapi_gen.json"]
  g -->|"go:embed"| s["GET /openapi.json (servers = request origin)"]
  s --> d["GET /docs (Redoc)"]
  y -->|"merge.Breaking vs origin/Main"| c["make openapi-check"]
  g -->|"stale?"| c
  r["chi router"] -->|"openapi.Check"| t["route coverage test"]
  s --> t
  a["auth.Routes"] --> t
```

### The merge

`api/openapi/merge` merges the four files in this order: `forge-qa.yaml`, `forge-qa-console.yaml`, `forge-qa-manual.yaml`, `forge-qa-ext.yaml`. A file that is not under `api/openapi` yet is read from the frozen copy in `FORGEQA/spec/openapi`, the same rule `packages/contracts` follows. The merge works on the raw YAML, because the extension file refers to components that live in `forge-qa.yaml`, and then loads and validates the result with kin-openapi.

| Case | Result |
|---|---|
| Same method and path in two files, definitions differ | the earlier file wins; the merge lists it as shadowed (`/readyz`, `/v1/skills/*` are in both `forge-qa.yaml` and the frozen ext file) |
| A component with the same name and a different body in two files | the merge fails, naming `components.<kind>.<name>` |
| Duplicate `operationId` | the merge fails, naming both operations |
| A reference to a component that does not exist, an invalid schema | the merge fails (kin-openapi) |
| An operation without an `operationId` | it gets `method + path words`, the name `packages/contracts` generates |
| A response without a description, a path variable without a parameter, an array without `items`, a numeric `description` | filled or turned into a string |
| Keys that are not allowed on an operation or response | dropped (the frozen ext file has two of them) |

kin-openapi validates the 3.0 schema dialect, so for validation only a 3.1 nullable type (`type: [string, "null"]`) is rewritten to `type: string` with `nullable: true` on a copy. The served document keeps 3.1.

`go generate ./cmd/qa-api/openapi` (`make openapi-gen`) writes `cmd/qa-api/openapi/openapi_gen.json`. It is embedded with `go:embed`. A test compares it with a fresh merge, so a changed YAML file without regeneration fails.

### `GET /openapi.json` and `GET /docs`

Both answer without a token. `/openapi.json` returns the embedded document with `servers` set to `scheme://host` of the request. The scheme is `https` when the request came over TLS or `X-Forwarded-Proto` says `https`; any other forwarded value is ignored, and a Host header that is not a plain `host[:port]` leaves the embedded server entry. `/docs` is a static page that loads Redoc and points it at `/openapi.json`.

### `GET /v1/version`

`{version, commit, buildTime, schemaVersion}`. It needs a token and any role (`RolesRead`, no project). `version` is the `VERSION` file stamped into the binary. `commit` and `buildTime` come from `-X .../cmd/qa-api/openapi.Commit` and `.BuildTime` when set, else from the VCS data Go records in the binary, else `unknown`. `schemaVersion` is the number of the newest file in `db/migrations`; a test fails when a new migration is added without bumping `SchemaVersion` in `cmd/qa-api/openapi/version.go`.

### `GET /readyz`

The registry in `cmd/qa-api/ready.go` runs every registered check in order within one 3 second budget and times each one.

```json
{"status":"degraded","checks":{"db":{"status":"ok","latencyMs":3},"models":{"status":"degraded","latencyMs":412}}}
```

| Check | Registered by | Fails when |
|---|---|---|
| `db` | `loadRouterOptions`, with `DATABASE_URL` | the pool cannot ping |
| `bus`, `objstore`, `vault` | the composition root of the ticket that owns the dependency | the dependency is unreachable (`Registry.Register`, hard) |
| `models` | the model router (P-013), `RegisterDegradable` | never makes `/readyz` fail: reports `degraded` |
| `unpack` | `loadRouterOptions`, `RegisterDegradable` | no token unpacker is configured, so every `/v1` request is a 401: reports `degraded` |

Each check has `status` `ok`, `degraded` or `fail`. The overall `status` is `fail` when any check failed (HTTP 503), `degraded` when none failed but a degradable one did (HTTP 200), else `ok`. A degradable check is `degraded` and a hard check is `fail` whatever the error; the error text is logged with the request id and never returned, because it can contain a connection string.

### Route coverage

`openapi.Check` (in `cmd/qa-api/openapi/coverage.go`) compares three lists after normalising path variables (`{projectId}` and `{id}` are the same):

| Offender line | Meaning |
|---|---|
| `GET /v1/x: registered but missing from the merged OpenAPI document` | a handler without an OpenAPI entry |
| `GET /v1/x: registered but missing from pkg/lib/auth/routes.go` | a `/v1` handler without a role rule |
| `GET /v1/x: in pkg/lib/auth/routes.go but missing from the merged OpenAPI document` | a rule for a path nobody documented |
| `GET /v1/x: in the OpenAPI document but not registered on the router` | documented, not implemented, and not listed below |

Most operations in the OpenAPI files are not implemented yet. `cmd/qa-api/openapi/unmounted.txt` lists them, one `METHOD /path` per line. The ticket that mounts a route adds its line to `pkg/lib/auth/routes.go`, registers the handler, and **deletes its line from `unmounted.txt`**; the test fails with `listed in unmounted.txt but implemented` while the line stays, and with `not in the OpenAPI document` when a line names an operation that is gone. An operation counts as implemented when the router registers it or when it has a role rule, because handler packages are mounted only when their dependencies are wired.

### `make openapi-check`

`make check` runs it. It runs `openapi-merge -check -base <ref>` (the ref is `OPENAPI_BASE_REF`, default `origin/Main`, else `origin/main`) and fails when:

- `openapi_gen.json` differs from a fresh merge;
- the change removes or narrows something an older client relies on, compared with the files at the base ref. Each finding names the operation and the field, for example `GET /v1/projects: response 200: field items[].archived removed`.

| Change | Breaking |
|---|---|
| Operation removed, response status removed, response body removed | yes |
| Response field removed, or no longer always present, or its type changed | yes |
| Request field removed, newly required, type changed, or an enum value no longer accepted | yes |
| New required request parameter | yes |
| New operation, new response field, new optional request field | no |

A base ref that does not exist in the checkout (a shallow clone) skips the comparison with a notice; the stale-file check still runs.

## Examples

`components.examples` in `forge-qa.yaml` has request and response examples for the most used endpoints: projects (list, create, get), runs (start, list, detail), the manual queue (list, reject), `/readyz` and `/v1/version`. Operations reference them under `content.<media>.examples`. A test requires at least ten operations that reference an example.

## Interfaces

| Method and path | Auth | Purpose |
|---|---|---|
| `GET /openapi.json` | none | the merged OpenAPI 3.1 document |
| `GET /docs` | none | Redoc page |
| `GET /readyz` | none | aggregated readiness, 503 when a check fails |
| `GET /v1/version` | any role | build and schema version |

## Data and configuration

No table, no migration and no new config key.

## Failure modes

| Failure | Result |
|---|---|
| YAML change without `make openapi-gen` | `openapi-check` and the unit test fail |
| A component conflict, a duplicate `operationId` or a dangling reference | `make openapi-gen` fails; nothing is written |
| The embedded document cannot be parsed | `/openapi.json` answers 500 `internal` |

## Observability

Readiness failures are logged by the `readiness` module with `check`, `req_id` and the error. The routes are covered by the shared request logger and the HTTP metrics of P-005.

## How to run it

```bash
make openapi-gen        # regenerate cmd/qa-api/openapi/openapi_gen.json
make openapi-check      # stale file and breaking-change gate
go test ./cmd/qa-api/... ./api/... -run 'OpenAPI|Ready|Version'
curl localhost:8080/openapi.json | jq '.paths | keys | length'
```

Tests are named `TestOpenAPI_AC<n>_*`, `TestReady_AC3_*` and `TestVersion_AC5_*`.
