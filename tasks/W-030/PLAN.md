---
ticket: W-030
prompt: Implement W-030
branch: warp/W-030-FQA-271
status: planning            # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T00:35
---
# W-030 — Observability verifiers: logs, metrics, statistics, traces as evidence

## Goal
`pkg/lib/observe` queries logs (Loki, Datadog, stdout, file), metrics (Prometheus, Datadog, OTLP capture), statistics (twoway STATS/QA/SCORE) and traces (OTLP capture) after a test action, evaluates an `ObservabilityAssertion` against the result, stores the matched excerpt as evidence, writes a `qa_observations` row and maps the outcome to a junit-style `TestResult` with a classification hint for S10.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestObserve_AC1_stdoutLogMatchesFieldsAndStoresExcerpt` | `go test -tags integration ./pkg/lib/observe/...` | todo |
| AC-2 | `TestObserve_AC2_prometheusCounterDelta` | same | todo |
| AC-3 | `TestObserve_AC3_lokiConnectionRefusedIsEnvironment` | same | todo |
| AC-4 | `TestObserve_AC4_otlpSpanMatchesAndForbiddenAttributeRejected` | same | todo |
| AC-5 | whole `integration` run: every adapter with a fake, every assertion kind, windows/polling, excerpt storage, hints (`TestObserve_AC5_*`) | same | todo |

## Files (all inside my lock units)
- `pkg/lib/observe/` — types, validation, evaluation, Verifier (marks, polling, excerpts, store), adapters (loki, datadog, prometheus, stdout capture, file, otlp-capture, twoway), TestResult mapping, `ports.Observe` bridge, tests.
- `skills/observability-logs-metrics/` — `skill.yaml`, `SKILL.md` (the K-010 skill authors the assertions; this folder is its manifest and instructions).
- `docs/technical/worker/observability-verifiers.md`.
- `tasks/W-030/`.

## Steps
- [ ] 1. Plan.
- [ ] 2. Types, validation, evaluation (pure) + unit tests.
- [ ] 3. Verifier: marks, polling, excerpt evidence, store, TestResult mapping.
- [ ] 4. Adapters: stdout/file/twoway/otlp-capture, then loki/prometheus/datadog over HTTP fakes.
- [ ] 5. Integration test (real process stdout, Postgres row).
- [ ] 6. Skill folder + technical doc.
- [ ] 7. Verify: AC command, `make check`, gitleaks, self-review.
- [ ] 8. RESULT.json, PR.

## Decisions
- Standard library only for HTTP/OTLP: `go.mod`/`go.sum` are outside the lock units. The OTLP receiver accepts OTLP/HTTP JSON (not protobuf).
- Marks are named instants recorded by `Verifier.Mark`; a mark name may also be an RFC 3339 time. An empty `toMark` means "now" on every poll.
- Correlation: log lines and spans must carry the marker (default: the run id; `X-Forge-QA-Run` header / `FORGE_QA_RUN` env are what the test action injects). Assertions may override the marker or set `uncorrelated`.
- `fields` filter log lines / spans; with no other expectation they imply "at least one match".
- Metric `count` means the counter delta over the window (sum of positive increments per series, a reset counts the new value); `value` is the sum of the latest sample of each series; `percentile` is linear interpolation over all samples.
- Polling (default 30 s, 1 s interval) repeats an unmatched assertion; `absent` is evaluated once; an unreachable source is never retried (it is the environment's fault).
- Hints: `observation_missing`, `expectation_unmet`, `unexpected_observation`, `environment_unreachable`, `source_unauthorized`, `query_rejected`, `source_unconfigured`, `assertion_invalid`.
- `common.Observation.Source` enum lacks `otlp-capture` (pkg/common is outside my locks); the value is stored as is, the DB column is free text. Recorded in assumptions.
- Writing `qa_observations` goes through a `Store` interface; `DBStore` uses `db.WithSystem` and `models.Observation`.

## Blockers
- None.

## Verification
(filled at the end)
