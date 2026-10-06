---
title: Monorepo skeleton
ticket: P-001
audience: technical
related: [P-002, P-004, P-005, P-006, P-010, P-019]
updated: 2026-10-06
---
# Monorepo skeleton

The root of the repository: the Go module, the Makefile that every later ticket plugs gates into, the `qa-api` process with its health and readiness endpoints, the local compose stack, and the forbidden-import gate. It carries no domain routes, no auth and no schema.

## How it works

`make check` is the one gate. It runs the targets listed in `CHECK_TARGETS`; a later ticket adds its own gate by dropping `mk/<name>.mk` with `CHECK_TARGETS += <target>` and a `## description`, without editing the Makefile.

```mermaid
flowchart LR
  check[make check] --> fmt[fmt-check: gofmt]
  check --> vet[vet: go vet]
  check --> lint[lint: golangci-lint]
  check --> test[test: go test]
  check --> forb[forbidden: scripts/forbidden.sh]
  check --> mk["mk/*.mk gates"]
```

`qa-api` serves `/healthz` and `/readyz` outside any auth group. Later tickets register dependency checks in `cmd/qa-api/wire.go`:

```mermaid
sequenceDiagram
  participant K as probe (compose, k8s)
  participant R as qa-api /readyz
  participant G as Registry
  participant D as registered check (db, bus, objstore, vault)
  K->>R: GET /readyz
  R->>G: Run(ctx)
  G->>D: check(ctx) in registration order
  D-->>G: nil or error
  G-->>R: results
  R-->>K: 200 {status:ok} or 503 {status:unavailable, checks:{name:failed}}
```

Go sources under `FORGEQA/` (the read-only spec pack) are excluded from `go vet`, `go test`, gofmt and golangci-lint.

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| HTTP | `GET /healthz` | 200 `{"status":"ok"}`. Never depends on anything else. |
| HTTP | `GET /readyz` | 200 `{"status":"ok","checks":{}}` while no check is registered. 503 `{"status":"unavailable","checks":{"db":"failed"}}` when any check fails. Passing checks show `ok`. The error text is logged, never returned. |
| HTTP | any other path | 404 `{"code":"not_found","message":"..."}`; `/v1` has no routes yet. |
| Go | `Registry.Register(name, func(ctx) error)` | `cmd/qa-api/ready.go`. Names are unique. Checks share a 3 second budget per request. |
| CLI | `qa-api --version` | Prints the `VERSION` file content stamped by `make build`. |
| CLI | `qa-api --healthcheck` | Probes `/healthz` on `QA_HTTP_ADDR`; exit 0 on 200. Used by the container healthcheck because the image has no shell or curl. |
| Make | `make help` | Lists every target with a one-line description. |
| Script | `scripts/forbidden.sh [root]` | Prints `file:line: forbidden token <token> (<reason>)` and exits 1 on a hit. |
| Script | `scripts/versions-env.sh [--get NAME]` | Turns `versions.yaml` into the compose `.env`, or prints one version. |

The OpenAPI entries live in `api/openapi/forge-qa.yaml` (`/healthz`, `/readyz`, schema `Readiness`).

### Forbidden tokens

The gate scans `*.go` and `go.mod` and skips `FORGEQA/`, `vendor/`, `node_modules/` and `testdata/`.

| Token | Where | Why |
|---|---|---|
| `gin-gonic`, `labstack/echo`, `gofiber`, `gorilla/mux` | anywhere | Chi is the only router |
| `dd-trace-go` | anywhere | OpenTelemetry only |
| `AutoMigrate` | anywhere | schema comes from `db/migrations` |
| `fmt.Print*` | `cmd/`, `pkg/` | use the zerolog helper |
| `nats.Connect` | anywhere | the bus is Dapr `qa-bus` |
| `redis.NewClient` | anywhere except `pkg/lib/bus` | one owner of the redis client |

## Data

None. No database access and no migration in this ticket.

## Configuration

| Key | Default | Scope | Secret |
|---|---|---|---|
| `QA_HTTP_ADDR` | `:8080` | qa-api | no |
| `LOG_LEVEL` | `info` | qa-api | no |

`versions.yaml` is the single source of image tags and tool versions. `deploy/compose/.env` is generated from it by `make compose-up` and is gitignored.

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| A registered readiness check errors | `/readyz` returns 503; `/healthz` stays 200 | `checks` names the failing check as `failed`; the error is in the `readiness check failed` log line |
| Port already in use | process exits 1 | `server stopped` error log |
| `SIGTERM` | server stops accepting, drains in-flight requests for up to 10 seconds | `starting` then exit 0 |
| Dapr placement and the otel-collector image have no shell | compose cannot run a healthcheck in them | `docker compose ps` shows them as running, not healthy |
| golangci-lint missing | `make lint` stops with a hint | run `make tools` |

## Observability

Every log line is JSON with `service`, `module` and `req_id`; request lines add `method`, `path`, `status` and `duration`. Query strings, headers and bodies are never logged. `forgeqa_http_requests_total` and the OTel span are not wired yet; they arrive with the observability tickets.

## Run and test locally

```bash
make check                      # every gate
go test ./cmd/qa-api/...        # unit tests: healthz, readyz, forbidden gate, Makefile, compose
make build && ./bin/qa-api --version
make compose-up                 # needs Docker
curl -i localhost:8080/healthz
curl -i localhost:8080/readyz
make compose-down
```

The compose network is `forge-qa`. The `unpack-stub` service is a placeholder on port 8099 and `deploy/compose/otel-collector.placeholder.yaml` is a drop-everything collector config, both until their owning tickets land.
