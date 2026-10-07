---
title: Observability verifiers
ticket: W-030
audience: technical
related: [P-017, P-018, V-005]
updated: 2026-10-07
---
# Observability verifiers

Many acceptance criteria can only be seen in a log line, a metric, a statistic or a trace: a retention job logs `removed=1`, a counter goes up, a p95 stays under a threshold. `pkg/lib/observe` reads those sources after the test action, decides whether an expectation holds, stores the matching excerpt as evidence and writes a `qa_observations` row. S10 gets a junit-style `TestResult` and a hint that says whether the product, the test or the environment is at fault.

The observability skill (`skills/observability-logs-metrics`) writes the assertions from the plan steps. S09 runs the test action, then calls `Verify`.

## How it works

```mermaid
sequenceDiagram
  participant S09
  participant V as Verifier
  participant A as ObservationAdapter
  participant E as Evidence
  participant DB as qa_observations
  S09->>V: Mark("before")
  S09->>S09: test action (X-Forge-QA-Run / FORGE_QA_RUN = marker)
  S09->>V: Mark("after")
  S09->>V: Verify(ctx with run, assertions)
  loop each assertion (4 at a time)
    V->>V: Validate (no credential attributes)
    V->>V: resolve window marks
    loop poll up to 30 s, every 1 s
      V->>A: Fetch(kind, query, from, to)
      A-->>V: lines / samples / spans
      V->>V: keep window + marker, apply fields, judge expectation
    end
    V->>E: Save excerpt (redacted, capped)
    V->>DB: Save row (matched, excerpt key)
  end
  V-->>S09: Observation[]
  S09->>S09: TestResults(obs) for S10
```

`Verify(ctx, assertions)` returns one `Observation` per assertion, in order. The run comes from `observe.WithRun(ctx, run)`. An assertion that cannot be answered is an unmatched observation with a hint, never an error. `Verify` returns an error only for a cancelled context, a missing run, or an evidence or store failure (the observations are still returned and say `excerpt not stored`).

### Assertions

```json
{
  "kind": "log", "source": "stdout", "query": "logs.retention.trimmed",
  "window": {"fromMark": "before", "toMark": "after"},
  "expect": {"fields": {"removed": "1"}},
  "acId": "AC-1", "caseId": "retention-trim-logged"
}
```

| Field | Meaning |
|---|---|
| `kind` | `log`, `metric`, `stat` or `trace`. |
| `source` | `loki`, `datadog`, `prometheus`, `stdout`, `file`, `otlp-capture` or `twoway`. Not every pair is valid (see the table below). |
| `query` | LogQL, Datadog search, PromQL, a substring or `re:<regexp>` (stdout, file), a span or metric name (otlp-capture), `STATS\|QA\|SCORE:<dotted.path>` (twoway). |
| `window` | `fromMark` and `toMark` name instants recorded with `Verifier.Mark`, or are RFC 3339 times. An empty `fromMark` starts at `Options.Since`; an empty `toMark` ends now. |
| `expect` | Every condition that is set must hold: `present`, `absent`, `count{op,n}`, `value{op,v}`, `percentile{p,op,v}`, `fields{k: v \| {regex} \| {present}}`. Operators: `==`, `!=`, `>`, `>=`, `<`, `<=` (also `≥`, `≤`, `eq`, `gt` and so on). |
| `marker`, `uncorrelated` | Override the correlation marker, or turn correlation off for this assertion. |

`fields` filters which lines or spans count; on its own it requires at least one match. `value` and `percentile` apply to metrics and statistics; `fields` applies to logs and traces.

### Correlation

The test action carries a marker: the HTTP header `X-Forge-QA-Run` (`observe.RunHeader`) or the environment variable `FORGE_QA_RUN` (`observe.RunEnv`). The system under test copies it into its logs (`req_id`) and spans (an attribute). Log lines and spans that do not contain the marker are ignored. The default marker is the run id; `Options.Marker` or `Assertion.Marker` replace it. Metrics and statistics are not correlated; the window is what isolates them.

### What counts as a match

| Kind | Observed value | Notes |
|---|---|---|
| log, trace | number of lines or spans in the window that carry the marker and satisfy `fields` | A log line's fields come from JSON members (nested objects become `a.b`) or `key=value` tokens. A span's fields are `status` (`ok`, `error`, `unset`), `name` and its attributes. |
| metric, `count` | the counter delta: per series the sum of positive steps, a drop counts as a reset and adds the new value; series are summed | A counter that first appears inside the window with one sample has delta 0. |
| metric, `value` | the newest sample of every series, summed | |
| metric, `percentile` | the p-th percentile of all sample values, linear interpolation | |
| stat | the number at the path of the twoway artifact | Booleans read as 1 and 0, numeric strings as numbers. |

### Polling

An unmatched assertion is fetched again every `PollInterval` (1 s) until it matches or `PollTimeout` (30 s) is spent; a negative `PollTimeout` turns polling off. This absorbs log shipping lag. Two cases are never retried: `absent` (it is judged once, on the current signal) and a source that is unreachable (the environment is at fault, waiting does not help).

### Evidence

An excerpt is stored through `ports.Evidence` for every observation that saw signal: log lines as `logs/observe-<id>.log` (at most 200 lines, then `# truncated: N more lines`), spans as `traces/observe-<id>.json` (at most 200), metric and statistic samples as `observations/observe-<id>.json` (the newest 100). When the assertion matched, the excerpt holds the matching lines; when it did not, it holds the candidates, so the failure can be read. Lines pass through `redact.String`, and span attributes whose name may carry a credential are written as `[REDACTED]`. The key is on `Observation.ExcerptKey` and in `TestResult.Evidence`.

### Rejected assertions

`Validate` runs before any source is queried. It rejects an unknown kind or source, a source that cannot answer the kind, an empty query, an expectation that does not apply to the kind, a bad operator or regex, and any field whose name may carry a credential: `authorization`, `proxy-authorization`, `cookie`, `set-cookie`, `password`, `secret`, `token`, `api_key`, `private_key`, `credentials`, `session_id`, `bearer`, matched as whole words after lower-casing (`access_token` is forbidden, `tokens_used` is not). The result wraps `ErrInvalidAssertion`; a credential attribute wraps `ErrForbiddenAttribute`. The observation carries hint `assertion_invalid`.

## Sources

| Source | Kinds | Adapter | What it needs |
|---|---|---|---|
| `loki` | log | `NewLoki(HTTPConfig)` | `GET /loki/api/v1/query_range` with LogQL; stream labels become fields. Add `X-Scope-OrgID` in `Headers` for multi-tenant Loki. |
| `datadog` | log, metric | `NewDatadog(HTTPConfig)` | `POST /api/v2/logs/events/search` and `GET /api/v1/query`; `DD-API-KEY` and `DD-APPLICATION-KEY` in `Headers`. |
| `prometheus` | metric | `NewPrometheus(HTTPConfig, PrometheusOptions)` | `query_range` by default; `Instant: true` asks `query` at the start and at the end of the window. |
| `stdout` | log | `NewStdout(*Capture)` | S09 writes the sandbox process output into the `Capture` (an `io.Writer`). Lines are stamped with the Verifier's clock. |
| `file` | log | `NewFile(dir, globs...)` | Log files collected from the sandbox. Globs are relative to `dir`; a file whose real path leaves `dir` is skipped. Lines without a timestamp belong to every window; only the marker separates them. |
| `otlp-capture` | trace, metric | `NewOTLP(*OTLPCapture)` | `OTLPCapture.Handler()` is an OTLP/HTTP receiver (JSON encoding on `/v1/traces` and `/v1/metrics`; protobuf is refused with 415). Point the system under test at it with `OTEL_EXPORTER_OTLP_PROTOCOL=http/json`. Sum and gauge metrics are recorded. |
| `twoway` | stat | `NewTwoway(ArtifactOpener)` | Opens the `STATS`, `QA` or `SCORE` artifact of the voice run (V-005) from the evidence store. |

Adapters need only the standard library. Credentials come in through `HTTPConfig.Headers`, resolved from secret refs by the caller; they never appear in errors, logs or evidence.

## Hints and classification

| Hint | Meaning | `TestResult` | Class for S10 |
|---|---|---|---|
| (none) | matched | `pass` | |
| `observation_missing` | the source answered and holds nothing for the query | `fail` | product |
| `expectation_unmet` | signal exists, the expectation does not hold | `fail` | product |
| `unexpected_observation` | `absent` found signal | `fail` | product |
| `environment_unreachable` | no answer, 5xx, 429, a missing twoway artifact | `error` | environment |
| `source_unauthorized` | 401 or 403 | `error` | environment |
| `source_unconfigured` | no adapter registered for the source | `error` | environment |
| `query_rejected` | 4xx for the query, or a malformed query | `fail` | test_defect |
| `assertion_invalid` | validation failed, or a mark never recorded | `fail` | test_defect |

`TestResult(obs)` and `TestResults(obs)` produce the `common.TestResult` that S10 reads: one attempt whose error starts with the hint, and the excerpt key in `Evidence`. `ClassificationFor(obs)` returns the class in the last column.

## Interfaces

- `observe.New(Options) (*Verifier, error)`; `Verifier.Mark`, `Verifier.Verify`, `Verifier.Port() ports.Observe`.
- `observe.WithRun(ctx, common.Run)`.
- `ObservationAdapter` (`Source()`, `Fetch(ctx, Request)`), `Store` (`Save(ctx, common.Observation)`) with `MemoryStore` and `DBStore`.
- `ports.Observe` is served by `Verifier.Port()`: each `common.ObserveAssertion` becomes an assertion that expects at least one match. Use `Verify` directly for anything richer.

## Data

`DBStore` inserts one `qa_observations` row per assertion (`id`, `run_id`, `case_id`, `kind`, `source`, `query`, `matched`, `excerpt_key`) through `db.WithSystem` for the run's project, so row level security applies. The `source` column is free text; `otlp-capture` is stored as is although the `common.Observation` enum tag does not list it yet.

## Config keys

None. Endpoints and credentials come from MEMORY `observe` and the secret refs the caller resolves. Options: `PollTimeout`, `PollInterval`, `MaxLines`, `MaxSamples`, `Concurrency`, `Marker`, `Since`.

## Failure modes

- Source down or slow: `environment_unreachable`, one attempt, no retry.
- Marker missing in the product's logs: `observation_missing` although the line exists. Check that the service copies `X-Forge-QA-Run`.
- Window marks never recorded: `assertion_invalid`.
- Evidence store or database down: the observation is returned with `excerpt not stored`, and `Verify` returns the error.
- A counter that resets between marks adds the new value; a counter that first appears inside the window with a single sample has delta 0. Use `Instant: true` for the second case.

## Observability

Each assertion logs one debug line `observe.assertion` with `observation_id`, `kind`, `source`, `matched`, `attempts` and `hint`. Queries are redacted, excerpt bytes are never logged.

## How to run

```bash
go test -race ./pkg/lib/observe/...
go test -tags integration ./pkg/lib/observe/...   # adds a real process and the Postgres row (needs make compose-up and make schema)
```
