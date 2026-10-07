---
title: Connector framework
ticket: C-001
audience: technical
related: [P-018, P-005, P-007]
updated: 2026-10-07
---
# Connector framework

`pkg/lib/connectors` makes Jira, Bitbucket, GitHub, GitLab and a local repository look the same to the pipeline. A stage asks for the project's tracker and source-control host and gets the `ports.Tracker` and `ports.Scm` contracts back (`TrackerAdapter` and `ScmAdapter` are aliases of them), whatever vendor sits behind. This page covers the framework: registry, per-kind config schemas, probe, the logging no-op tracker, the shared HTTP client and the recorded-HTTP harness. Each vendor connector lives in its own ticket and plugs in with one `Register` call.

## How it works

```mermaid
sequenceDiagram
  participant S as stage
  participant R as Registry
  participant DB as qa_connectors
  participant V as SecretResolver
  participant F as kind factory
  S->>R: ForProject(projectId)
  R->>DB: rows of the project
  loop each enabled row, by id
    R->>R: validate config against <kind>/schema.json
    alt invalid, unknown kind or secret missing
      R->>R: error log connector_skipped, add to Skipped
    else
      R->>V: Resolve(secret_ref) once
      R->>F: factory(Spec{config, Secret, HTTP})
      F-->>R: adapter
    end
  end
  alt no tracker adapter
    R->>R: LoggingNoopTracker(sink)
  end
  R-->>S: Resolved{Tracker, Scm, Others, Skipped}
```

1. **Read.** `Store.Connectors` returns the project's rows. `GormStore` runs under `db.WithSystem`, so row level security scopes the query to the project's tenant. `MemoryStore` serves tests.
2. **Validate.** The row's `config` is checked against `pkg/lib/connectors/<kind>/schema.json` (embedded in the binary, validated by `pkg/util/jsonschema`). The error names the JSON pointer and the broken rule, for example `(root): missing property 'baseUrl'`, and never echoes a value. A kind without a schema is valid.
3. **Resolve the secret.** `secret_ref` goes through `ports.SecretResolver` exactly once per `ForProject` or `Probe` call. The value is registered with the log redactor, wrapped in `Secret` (prints `***`; only `Reveal()` returns it) and handed to the factory. The registry stores nothing: the next call resolves again, so a rotated secret takes effect at once.
4. **Build.** The factory registered for the kind returns the adapter. A factory belongs to one role: `Tracker`, `Scm` or `Other` (config-only kinds `object_store`, `model_router`, `otel`, `slack`, `teams`, whose owners implement `Probe`).
5. **Choose.** The first enabled tracker and the first enabled SCM host by connector id win. A second of the same role is skipped. Disabled rows are ignored.
6. **Fall back.** With no tracker the result carries a `LoggingNoopTracker` that writes into the registry's `Sink`. There is no SCM fallback: `Resolved.Scm` is `nil` when the project has none.

A row that is skipped never stops the run. It is logged at error level (`connector_skipped`, with `connector_id` and `kind`) and listed in `Resolved.Skipped` with a reason free of secrets, so the console and the run bundle can show it.

## Interfaces

| Symbol | Purpose |
|---|---|
| `Registry.Register(Registration{Kind, Tracker\|Scm\|Other})` | One line per connector kind, called from `cmd/*/wire.go`. Panics on a duplicate kind or not exactly one factory. |
| `Registry.ForProject(ctx, projectID) (Resolved, error)` | The project's adapters, as above. |
| `Registry.Probe(ctx, projectID, id) (common.ConnectorProbe, error)` | Auth plus a minimal read of one connector, enabled or not. Stores `last_probe_ok` and `last_probe_at`. |
| `Registry.Sink()` | The sink the bundle collects "would write" entries from. |
| `ValidateConfig(kind, config)` | Schema check used by the registry and by the connector API. |
| `LoggingNoopTracker`, `Sink`, `MemorySink`, `WouldWrite` | Tracker for ticketless runs. |
| `MockTracker`, `MockScm`, `RegisterMocks` | In-memory connectors of kind `mock_tracker` and `mock_scm`, backed by `pkg/lib/ports/fakes`. |
| `HTTPClient`, `HTTPOptions` | The shared HTTP client. |
| `testutil.New`, `Cassette`, `Scrub` | The go-vcr harness. |

`Probe` takes the project id because row level security needs it. A failed schema check, a missing secret or an unregistered kind is a failed probe with the reason in `Detail`, not an error; the error return is for an unknown connector or a store failure. Each probe is bounded by 15 seconds and its `Detail` goes through the redactor.

### LoggingNoopTracker

Reads find nothing (`GetIssue` returns `ports.ErrNotFound`, `ListComments` and `Search` are empty, `Probe` is OK). Every write is logged as `connector_noop_would_write`, appended to the sink as `WouldWrite{Method, Key, Marker, BodySHA, Detail}` and answered with a deterministic id: the same `(key, marker)` gives the same comment id, the same `(parent, forgeTaskId)` gives the same subtask key. The sink holds the SHA-256 of a body, never the body; `Detail` holds the transition, labels, attachment name or field keys, never a field value.

### Shared HTTP client

`HTTPClient.Do` is the only way connectors call a vendor.

- **Timeout.** 30 s per attempt by default.
- **Retries.** 429 and every 5xx except 501 are retried up to 4 attempts with exponential backoff from `pkg/util/retry`; `Retry-After` (seconds or a date) raises the wait. The request body is buffered once and replayed. Every method retries because adapters are idempotent by marker or name. After the last attempt the final response is returned unchanged for the adapter to map. Transport errors retry too.
- **Rate limit.** A token bucket per host, 10 requests per second with a burst of 10 by default, driven by the injected `clock.Clock`. A negative `RatePerSecond` turns it off.
- **Trace.** One `connector.http` span per call (not per attempt) in module `connectors`, with `http.route` set to the host only. It obeys the 3-spans-per-request budget and the attribute allow-list of `pkg/util/otel`. Failures mark the span with `error_code` (`http_429`, `http_503`, `http_transport`).
- **Logs.** `connector_http` at debug (method, host, path, status, attempts, duration), `connector_http_retry` at warn. Never a header, a query string or a body. Transport errors drop the URL that `net/http` would add.

## Data

Reads and writes `qa_connectors` (`id`, `project_id`, `kind`, `name`, `secret_ref`, `config`, `enabled`, `last_probe_ok`, `last_probe_at`). No migration. Per-kind schemas are `pkg/lib/connectors/<kind>/schema.json` for the 13 values of `common.ConnectorKind`; a connector ticket tightens its own kind's file.

## Config keys

None. Timeouts, attempts and rates are `HTTPOptions` fields set where the client is built.

## Failure modes

| Symptom | Cause | What happens |
|---|---|---|
| Project has no tracker but you expected Jira | Row disabled, invalid config, secret missing or kind not registered | Row is in `Resolved.Skipped`, `connector_skipped` in the log, tracker is the no-op. |
| `Probe` says `ok=false` with `missing property 'baseUrl'` | Config fails its schema | Stored as a failed probe. Fix the config and probe again. |
| Calls fail after retries with HTTP 429 | Vendor limit lower than the client's | The last 429 response reaches the adapter. Lower `RatePerSecond` for that host. |
| `testutil: request is not in the cassette` | Replay of a request the cassette lacks | The test fails; the network is never touched. Re-record. |

## Observability

Logs: `connector_skipped`, `connector_probe_failed`, `connector_noop_would_write`, `connector_http`, `connector_http_retry`, `connector_http_failed`. Traces: `connector.http`. No new metric.

## Recorded HTTP for connector tests

`testutil.New(t, "issue", testutil.WithSecrets(token))` opens `testdata/issue.yaml` next to the test. Pass `c.Transport()` as `HTTPOptions.Transport`.

- **Replay is the default.** A request that is not in the cassette fails and never reaches the network.
- **Record** with `QA_VCR_RECORD=1 go test ./pkg/lib/connectors/<kind>/...` against a sandbox account. The cassette is written when the test ends.
- **Scrubbing** runs when an interaction is captured and again before it is saved: credential headers and cookies are removed, registered secrets and values of sensitive query keys become `[REDACTED]`, and the shared redactor masks bearer tokens, JWTs, card numbers and emails in URLs, headers and bodies. Matching compares method, scrubbed URL and scrubbed body, so replay works without the credential.
- Review a new cassette before you commit it: scrubbing is a net, not a licence to record production data.

## How to run

```bash
go test -race ./pkg/lib/connectors/...
DATABASE_URL=postgres://forgeqa:forgeqa@localhost:5432/forgeqa?sslmode=disable go test -tags integration ./pkg/lib/connectors/ -run Gorm   # needs make schema
```

Interfaces: [ports](../platform/ports.md).
