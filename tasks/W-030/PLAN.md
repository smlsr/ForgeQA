---
ticket: W-030
prompt: Implement W-030
branch: warp/W-030-FQA-271
status: pr-open             # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T00:50
---
# W-030 — Observability verifiers: logs, metrics, statistics, traces as evidence

## Goal
`pkg/lib/observe` queries logs (Loki, Datadog, stdout, file), metrics (Prometheus, Datadog, OTLP capture), statistics (twoway STATS/QA/SCORE) and traces (OTLP capture) after a test action, evaluates an `ObservabilityAssertion` against the result, stores the matched excerpt as evidence, writes a `qa_observations` row and maps the outcome to a junit-style `TestResult` with a classification hint for S10.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestObserve_AC1_stdoutLogMatchesFieldsAndStoresExcerpt` | `go test -tags integration ./pkg/lib/observe/...` | pass |
| AC-2 | `TestObserve_AC2_prometheusCounterDelta` | same | pass |
| AC-3 | `TestObserve_AC3_lokiConnectionRefusedIsEnvironment` | same | pass |
| AC-4 | `TestObserve_AC4_otlpSpanMatchesAndForbiddenAttributeRejected` | same | pass |
| AC-5 | whole `integration` run: every adapter with a fake, every assertion kind, windows/polling, excerpt storage, hints (`TestObserve_AC5_*`) | same | pass |

## Files (all inside my lock units)
- `pkg/lib/observe/` — types, validation, evaluation, Verifier (marks, polling, excerpts, store), adapters (loki, datadog, prometheus, stdout capture, file, otlp-capture, twoway), TestResult mapping, `ports.Observe` bridge, tests.
- `skills/observability-logs-metrics/` — `skill.yaml`, `SKILL.md` (the K-010 skill authors the assertions; this folder is its manifest and instructions).
- `docs/technical/worker/observability-verifiers.md`.
- `tasks/W-030/`.

## Steps
- [x] 1. Plan.
- [x] 2. Types, validation, evaluation (pure) + unit tests.
- [x] 3. Verifier: marks, polling, excerpt evidence, store, TestResult mapping.
- [x] 4. Adapters: stdout/file/twoway/otlp-capture, then loki/prometheus/datadog over HTTP fakes.
- [x] 5. Integration test (real process stdout, Postgres row).
- [x] 6. Skill folder + technical doc.
- [x] 7. Verify: AC command, `make check`, gitleaks, self-review.
- [x] 8. RESULT.json, PR.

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
Commands run from the repo root in the worktree /tmp/wt-W-030.
- AC-1..AC-5 command as written: `go test -tags integration -race -count=1 ./pkg/lib/observe/...` ok (real `sh` process stdout through `Capture`, `DBStore` row read back from Postgres under `dbtest`).
- Without the tag (what `make check` runs): `go test -race -cover ./pkg/lib/observe/` 89.8% of statements.
- AC-1: excerpt holds exactly the retention line; the stale `removed=7` line (before the mark) and the foreign `req_id` line are excluded; the `qa_observations` row has the excerpt key.
- AC-2: counter 41 -> 42 gives delta 1, matched; 42 -> 42 gives observed 0, unmatched, hint `expectation_unmet`.
- AC-3: closed port gives `environment_unreachable` after one attempt, classification environment, TestResult `error`.
- AC-4: span `ingest.envelope` status ok matches; `authorization` field rejected (`ErrForbiddenAttribute`, hint `assertion_invalid`); the stored excerpt shows `[REDACTED]` and not the value.
- `golangci-lint run ./pkg/lib/observe/...` clean (also with the integration tag), `scripts/forbidden.sh` clean, `go run ./cmd/docs-check` ok.
- `make check` exit 0 with node 22.22.2 on PATH; `make ci-gitleaks`: no leaks found.
- Behaviour diff vs `origin/main`: none; the package, skill folder and page are new. `git diff --stat origin/main -- go.mod go.sum` is empty.
- Self-review: found and fixed unreadable failure details (redact masked 16-digit floats), see the lesson file.
