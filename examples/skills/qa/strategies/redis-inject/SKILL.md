# Strategy: redis-inject

Use when a service consumes from Redis (streams `XADD/XREADGROUP`, pub/sub, or key-watch) and the acceptance criterion is about what the service does with those entries — persistence, retention, transformation, alerting, metrics.

## Author
1. Read MEMORY `build_run` and `services_topology` for the consumer's start command and the stream/channel names; confirm them against the code brief (`dataStructures`, `entryPoints`). If unknown → raise a clarification, do not guess.
2. Start Redis + the consumer with Testcontainers or the project's `docker-compose.test.yml`. One instance per test; unique stream/key prefix per test (`qa-{runId}-…`).
3. Inject synthetic entries from a dataset (`SyntheticDataset`, seeded) — include `req_id` = correlation id.
4. Poll (≤ 10 s, 250 ms interval) for the **consumer's** observable effect: DB row, HTTP endpoint, emitted event, metric increment, log line. Never assert only on Redis state.
5. Negative path: inject a malformed entry; expect the consumer to keep processing and emit the degraded/DLQ signal named in the AC.
6. Add `@ac AC-n` and `@area <slug>` comments; emit JUnit; attach the consumer log excerpt (grep by `req_id`) as evidence.

## Assert
- counts (processed == injected), ordering when the AC says so, retention (entries older than N days trimmed — set clock or use a short retention in test config), idempotency (re-inject same id → single effect).

## Anti-patterns
`time.Sleep` without a poll loop; shared Redis; asserting `XLEN` alone; hard-coded ports.

## Example (Go)
See `examples/redis_stream_retention_test.go` — 3 cases: happy, malformed entry, retention trim.
