# Skill: observability-logs-metrics

Use when an acceptance criterion can only be seen in a log line, a metric, a statistic or a trace: "the retention job logs `removed=1`", "the counter goes up", "p95 stays under 200 ms", "an `ingest.envelope` span is recorded". The skill does not run a UI or a SIP call. It runs the action, then reads the signal.

`pkg/lib/observe` does the reading. This skill writes the assertions it reads.

## Author
1. Read MEMORY `observe`: where logs, metrics and traces live (Loki, Datadog, Prometheus URLs, log directory, OTLP endpoint) and example queries. Missing endpoint for a source the AC needs: raise a clarification, do not guess a URL. Use only the sources listed there, plus `stdout` and `otlp-capture`, which need no endpoint.
2. Write the test action in the project's own test framework under `tests/observability/`. It must tag every request with the run marker: send header `X-Forge-QA-Run: <runId>` (or put `FORGE_QA_RUN` in the process environment) and make the service copy it into its logs as `req_id` and into spans as an attribute. A service that cannot carry the marker needs `uncorrelated: true` and a window as tight as the action.
3. Record marks around the action: `before` and `after`. Every assertion uses `window{fromMark: "before", toMark: "after"}` so earlier traffic never counts.
4. Write `tests/observability/<case>.assertions.json`, an array of assertions (see `examples/`). One assertion per acceptance criterion; set `acId` and `caseId`.
5. Pick the narrowest expectation that proves the AC:
   - a log line with values: `expect.fields {removed: "1"}`;
   - a counter: `expect.count {op: ">=", n: 1}` on a `metric` (this is the delta over the window);
   - a latency budget: `expect.percentile {p: 95, op: "<", v: 200}`;
   - a gauge: `expect.value {op: "<=", v: 10}`;
   - nothing should happen: `expect.absent: true`.
6. Never name a credential attribute (`authorization`, `cookie`, `password`, `token`, `secret`, `api_key`, `credentials`, `session_id`). The assertion is rejected before any source is queried.

## Assert
- Prefer the exact field over a substring. `removed: "1"` beats matching `removed=1` in the text.
- Polling covers log shipping lag (default 30 s). Do not add sleeps.
- `absent` is evaluated once. Make sure the action has finished before the `after` mark.

## Read the result
- `observation_missing`: the source answered and holds nothing. Check the marker first, then the query.
- `expectation_unmet`: signal exists and the value is wrong. This is the product signal.
- `environment_unreachable`, `source_unauthorized`, `source_unconfigured`: the environment is at fault, not the product.
- `query_rejected`, `assertion_invalid`: the test is wrong.

## Anti-patterns
Querying without a window; asserting on logs from a shared environment without the marker; `time.Sleep` before the query; a regex that matches the marker itself; asserting only that the log source is reachable.
