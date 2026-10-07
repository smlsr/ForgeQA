---
ticket: A-004
prompt: Implement A-004
branch: warp/A-004-FQA-274
status: pr-open
updated: 2026-10-07T02:30
---
# A-004 — Tickets API: one parser (Jira/paste/JSON/file), workbench GET/PUT, gate, link

## Goal
Every ticket source goes through `pkg/lib/tickets` (pure parser, renderer, structural gate), and qa-api serves
`POST/GET /v1/tickets`, `GET/PUT /v1/tickets/{ref}`, `GET /v1/tickets/{ref}/gate`, `POST /v1/tickets/{ref}/link-jira`.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestTickets_AC1_pastedTicketCreatesLocal1` (pkg + handler) | `go test ./pkg/lib/tickets/... ./cmd/qa-api/... -run Tickets` | pass |
| AC-2 | `TestTickets_AC2_jsonExampleRoundTrip` | same | pass |
| AC-3 | `TestTickets_AC3_putStrictVsLenient` | same | pass |
| AC-4 | `TestTickets_AC4_declinedProposedAndNumbering` | same | pass |
| AC-5 | `TestTickets_AC5_adfMatchesMarkdownFixture` | same | pass |
| AC-6 | whole `-run Tickets` set (12 gate tickets, JSON, ADF pair, round trip, PUT, numbering, link-jira with fake tracker) | same | pass |

## Files (all inside lock units or append-only list)
- `pkg/lib/tickets/` — parser (markdown, JSON, Jira ADF/wiki, file), `Render`, structural gate, AC numbering, PUT merge
- `cmd/qa-api/handlers/tickets/` — HTTP handlers, `Store` port, in-memory store, GORM store, link-jira
- `cmd/qa-api/routes.go` (one line + deps fields), `pkg/lib/auth/routes.go` (six rows)
- `api/openapi/forge-qa-ext.yaml`, `api/openapi/forge-qa-console.yaml` (ticket schemas, additive)
- `fixtures/data/tickets/hos-42.md`, `hos-42.adf.json` (fixture pair required by AC-5)
- `docs/technical/api/tickets-api.md`, `tasks/A-004/*`

## Steps
- [x] 1. Parser + Render + gate in `pkg/lib/tickets` — proves: AC-1, AC-2, AC-4, AC-5 unit tests
- [x] 2. PUT merge and AC numbering — proves: AC-3, AC-4
- [x] 3. Handlers + stores + link-jira — proves: AC-1, AC-3, AC-6
- [x] 4. Routes, auth rows, OpenAPI, docs
- [x] Verify: AC command, `make check` pieces available on the VM, self-review
- [x] RESULT.json filled, PR opened

## Decisions
- No goldmark: no new dependency in `go.mod` (outside lock). Template v3 headings are line based; a small fence-aware
  scanner gives the same section split with no AST needed.
- Ref stays `LOCAL-<n>` after link-jira; `jira_key` is set and both refs resolve (runs keep their `ticket_ref`).
- `what` of a pasted ticket that has `## Context` but no `## What` is the summary, with warning `what_from_summary`
  (AC-1 requires `what` populated for examples/pasted-ticket.md). A ticket with neither stays empty and fails the gate.
- PUT body is a partial update of the stored ticket; absent keys keep their value, `null` clears an optional section.
  Tagged ACs (`proposed`/`declined`) missing from a PUT list are kept; AC numbers never reuse any number ever stored.
- Payloads that violate `schemas/ticket.json` (for example a 300-char release-note description) are 422 `invalid_ticket`,
  distinct from the 422 `gate_failed` of strict PUT.
- DB wiring of `routeDeps.Tickets` lives in `cmd/qa-api/router.go`, outside the lock units (see Blockers).
- Response bodies of the ticket paths are documented as `components.schemas` but not bound as response schemas: binding
  them made 6 tests of `@forge-qa/console` (U-017 hooks over the U-019 mock handlers) fail, and both are other tickets' lock
  units. Request bodies are typed. Follow-up: bind them when the mock handlers return `TicketView`.
- `gate_status` is the structural result on every write; the pipeline's S01/S02 outputs are read separately.

## Blockers
- `cmd/qa-api/router.go` (not a lock unit nor append-only) has to set `routeDeps.Tickets` / `routeDeps.Tracker` from the
  DB pool and the tracker port. Until then the routes answer 503 `store_unavailable`. One-line follow-up recorded in RESULT.json.

## Re-plans

## Verification
- `go test -count=1 ./pkg/lib/tickets/... ./cmd/qa-api/... -run Tickets -v`: 30 tests pass (log: artifacts a004-ac-tests.log); also `-race`.
- `go test -tags integration ./cmd/qa-api/handlers/tickets/` against Postgres 16 with `scripts/install-schema.sh` applied: DBStore round trip, LOCAL-n per project, tenant and project isolation, stale update, runs/steps/stage outputs, audit row.
- Whole repo: `go test` of every package outside FORGEQA, `make fmt-check vet forbidden schemas-check rego-test lint`, `go run ./cmd/docs-check`, golangci-lint with the integration tag.
- Contracts: `pnpm turbo run gen --filter=@forge-qa/contracts` regenerated `tickets.ts` and `manifest.json`; contracts 41/41 and console 232/232 pass. `@forge-qa/ui#test` needs a Playwright browser the VM does not have.
- Not run: `make docs` (Docker), gitleaks (not installed).

## Review
- What: new pure package, new handler package with two stores, six auth rows, OpenAPI + regenerated contracts, docs page, two fixtures.
- Risks: routes answer 503 until router.go wires the store (blocker); parser is deliberately forgiving (unknown labels in optional sections are ignored, reported only for AI markers and JSON unknown fields).
- Follow-ups: wire `routeDeps.Tickets`/`Tracker` in router.go; bind response schemas once mock handlers conform; W-004 reuses `tickets.Structural`.
- Lessons: none (no corrections).
