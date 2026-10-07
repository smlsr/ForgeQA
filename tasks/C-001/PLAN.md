---
ticket: C-001
prompt: IMPLEMENT C-001
branch: warp/C-001-FQA-242
status: pr-open             # planning | building | verifying | pr-open | partial
updated: 2026-10-07T00:50
---
# C-001 — Connector framework: tracker/SCM interfaces, registry, probe, recorded HTTP

## Goal
`pkg/lib/connectors` gives every connector one shape: `TrackerAdapter`/`ScmAdapter` (the frozen `ports.Tracker`/`ports.Scm`), a `Registry` that resolves a project's enabled `qa_connectors` rows with secrets read at call time, per-kind config schemas, `Probe` with stored result, a logging no-op tracker for ticketless runs, mocks, a shared HTTP client (timeouts, 429/5xx retry, per-host rate limit, OTel egress span, redacted logs) and a go-vcr harness (`connectors/testutil`).

## Acceptance criteria → tests
| AC | Test | Command | Status |
|---|---|---|---|
| AC-1 | `TestConnectors_AC1_ForProjectReturnsBothAdaptersAndResolvesSecretsOncePerCall` | `go test ./pkg/lib/connectors/ -run AC1` | pass |
| AC-2 | `TestConnectors_AC2_NoTrackerGivesLoggingNoopThatRecordsUpsertComment` | `go test ./pkg/lib/connectors/ -run AC2` | pass |
| AC-3 | `TestConnectors_AC3_InvalidConfigIsSkippedAndProbeReportsTheMessage` | `go test ./pkg/lib/connectors/ -run AC3` | pass |
| AC-4 | `TestConnectors_AC4_RetriesAfter429WithFakeClockAndKeepsSpanAndLogClean` | `go test ./pkg/lib/connectors/ -run AC4` | pass |
| AC-5 | whole package incl. conformance (Mock, Noop), registry, schemas, probe storage, HTTP, vcr | `go test ./pkg/lib/connectors/...` | pass |

## Files (inside lock units)
- `pkg/lib/connectors/` — adapters, registry, store (memory + GORM), noop, mock, schema, httpclient, per-kind `<kind>/schema.json`
- `pkg/lib/connectors/testutil/` — go-vcr harness with scrubbing
- `docs/technical/connectors/connector-framework.md`
- `tasks/C-001/`
- `go.mod`, `go.sum` — `gopkg.in/dnaeon/go-vcr.v4` only (ticket vendor)

## Steps
- [x] 1. Plan committed
- [x] 2. Types, schemas, registry, store, noop, mocks
- [x] 3. HTTP client
- [x] 4. testutil cassette harness
- [x] 5. Tests per AC + conformance
- [x] 6. Docs page
- [x] 7. Verify (go test -race, lint, make check gates), RESULT.json, PR

## Decisions
- `TrackerAdapter` and `ScmAdapter` are aliases of `ports.Tracker` / `ports.Scm` so the pipeline keeps consuming only the port. `ports.Scm` has no `GetRepo` or `PushCommit` (push goes through the git port); the ticket text lists them but the frozen port is the contract.
- `Registry.ForProject` returns a `Resolved` struct (Tracker, Scm, Others, Skipped) instead of a bare tuple, so callers can see why a row was skipped.
- `Probe` takes `(ctx, projectID, connectorID)`: row level security needs the project.
- Connector kinds with no implementation registered yet (all vendor kinds until C-002+) are skipped with a reason; the tracker then falls back to the logging no-op.
- 429 and 5xx (except 501) are retried for every method: adapters are idempotent by marker or name per the port contract.
- The egress span is one `connectors` span per call (not per attempt) with `http.route` = host only.

## Blockers
- Node on this runner is 22.14.0 (< 22.22.2): frontend gates cannot run here; this ticket touches no frontend file.

## Re-plans

## Verification
- `go test -race -count=1 -cover ./pkg/lib/connectors/...`: pass, 93.8 % (`connectors`), 85.6 % (`testutil`); 37 tests.
- AC-4 on the real helpers: fake clock slept exactly `[1s]`, one `connector.http` span, attributes inside `otel.AllowedAttributes()`, log free of the Authorization header, bearer value and query token.
- GORM store tested against a schema-applied Postgres (`forgeqa_c001`, `scripts/install-schema.sh`), RLS role `forgeqa_app`.
- `make fmt-check vet lint forbidden docs-check schemas-check` and `go test ./...`: pass. gitleaks: no leaks. `make check` frontend gates not run: Node v22.14.0 on this runner.

## Review
Changes: the framework package, 13 kind schemas, GORM and memory stores, no-op tracker, mocks, HTTP client, go-vcr harness, technical page, `go-vcr` dependency.
Risks: vendor connector tickets must register factories (`Registry.Register`) in `cmd/*/wire.go`; until then their rows are skipped with a reason. Request bodies are buffered in memory for replay on retry, so very large attachments should be streamed by a connector with its own transport.
Follow-ups: C-002+ register Jira/SCM factories; A-021 exposes CRUD and probe over the API with `Registry.Probe`.
