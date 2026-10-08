---
ticket: A-004
prompt: IMPLEMENT A-004
branch: warp/A-004-FQA-274
status: pr-open           # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T14:30
---
# A-004 — Tickets API: one parser (Jira/paste/JSON/file), workbench GET/PUT, gate, link

## Goal
`pkg/lib/tickets` holds the one template-v3 parser (`Parse`, `Render`, the structural gate, ADF and wiki conversion, PUT merge with stable AC numbering) and a store for `qa_tickets_local`. `cmd/qa-api/handlers/tickets` mounts `POST/GET /v1/tickets`, `GET/PUT /v1/tickets/{ref}`, `GET /v1/tickets/{ref}/gate` and `POST /v1/tickets/{ref}/link-jira`.

## Acceptance criteria -> tests
| AC | Test | Command | Status |
|---|---|---|---|
| AC-1 | `TestTickets_AC1_PostPastedTicketIs201WithLocal1` (handler), `TestTickets_AC1_PastedTicketParses` (lib) | `go test ./pkg/lib/tickets/... ./cmd/qa-api/... -run Tickets` | pass |
| AC-2 | `TestTickets_AC2_JSONExampleRoundTrips`, `TestTickets_AC2_PostJSONStoresTheNormalizedPayload` | same | pass |
| AC-3 | `TestTickets_AC3_PutStrictShortWhyIs422AndUnchanged`, `TestTickets_AC3_PutLenientIs200WithGateFail` | same | pass |
| AC-4 | `TestTickets_AC4_DeclinedAndProposedAreKeptAndNumbersNotReused` | same | pass |
| AC-5 | `TestTickets_AC5_ADFAndMarkdownFixturePairParseAlike`, `TestTickets_AC5_PostJiraADFMatchesTheMarkdownFixture` | same | pass |
| AC-6 | gate fixtures, JSON example, ADF pair, render round trip, PUT strict/lenient, numbering, link-jira with a mock tracker | same | pass |

## Files (all inside the lock units unless listed under Decisions)
- `pkg/lib/tickets/` (parser, render, ADF/wiki, structural gate, merge, store)
- `cmd/qa-api/handlers/tickets/`
- `docs/technical/api/tickets-api.md`, `tasks/A-004/`
- Shared, append-only: `cmd/qa-api/routes.go` (+ `routes_tickets_test.go`), `pkg/lib/auth/routes.go`

## Steps
- [x] 1. Read ticket, template v3, expanded template, existing handlers/auth/db
- [x] 2. Parser: markdown sections, metadata, AC lines, optional sections, JSON, Jira JSON, ADF, wiki
- [x] 3. Render (canonical v3) and round trip
- [x] 4. Structural gate (`Structural`) for the 12 gate fixtures
- [x] 5. PUT merge with AC numbering; store (memory + GORM)
- [x] 6. Handlers and route table
- [x] 7. OpenAPI, docs page
- [x] 8. Tests per AC, `go vet`, `go test`, docs-check
- [x] 9. RESULT.json, PR

## Decisions
- Section splitting is a small line scanner (fence aware), not goldmark: `go.mod` is outside the locks and the parser only needs headings, bullets and fenced code.
- A markdown ticket without `## Why`/`## What` (the `examples/pasted-ticket.md` shape) takes `## Context` as why and the title as what, and returns warnings.
- `Raw` of an acceptance criterion is not kept: a normalized payload is the same for markdown, JSON and ADF input.
- The title id (`# HOS-42 — ...`) fills `tempId` unless a `Key:` / `Temp ID:` line is present; the ref of a stored ticket is always `jiraKey` or `LOCAL-<n>`.
- Fixtures for AC-5 (`hos-42.adf.json`, `hos-42.md`) and the pasted ticket and JSON example copies live in `pkg/lib/tickets/testdata/` because `fixtures/data/` and `examples/` are outside the lock units.
- `routeDeps` gained `Tickets`, `Tracker` and `Auditor` (routes.go is append-only). With `QA_ENV=dev` and no store the routes run on `tickets.MemoryStore`; elsewhere they are mounted only when the process passes a store.
- Roles: POST, PUT and link-jira need `qa` and above (they change a ticket or the tracker link), the three GETs `viewer` and above. All are project scoped (`X-Forge-Project`).
- `strict: false` still validates against `schemas/ticket.json`: a payload that breaks the schema (for example a 300 character release-note description) is a 422, not a stored failing ticket. Only gate findings become `gate_status=fail`.
- `gate_status` is computed on create too (the pack says "gate not yet run"); the structural gate is cheap and the list filter needs it.
- `link-jira` with a tracker failure after the link returns 200 with `writeBackError`; the link is kept and the upserts are idempotent, so the same request retries the replay.

## Blockers
- **Production DB wiring (`cmd/qa-api/router.go`, outside the lock).** `routeDeps.Tickets` must be set from `loadRouterOptions` where the pool exists: add `Tickets tickets.Store` to `routerOptions`, set `opts.Tickets = tickets.NewGormStore(pool)` next to `opts.Auditor = auth.NewDBAuditor(pool)`, pass it as `routeDeps{..., Tickets: o.Tickets, Auditor: o.Auditor}` in `newAPIRouter`. Until then qa-api with a database and `QA_ENV` other than dev does not mount `/v1/tickets` (404). The tracker lookup (`routeDeps.Tracker`) has the same wiring need and answers 409 `tracker_not_connected` meanwhile.
- **`api/openapi/forge-qa.yaml` not edited.** The operations are in the frozen `forge-qa-console.yaml` and `forge-qa-ext.yaml`. Adding them to the live file shadows the console definitions in the contracts merge (earlier file wins) and breaks `packages/contracts` drift test AC-3 (U-016); tried and reverted. A-024 (OpenAPI merge) owns moving them to the live file.
- **Fixtures named in AC-5 (`fixtures/data/tickets/hos-42.adf.json`, `hos-42.md`) and `examples/pasted-ticket.md` are not in the live tree** (`fixtures/data/` and `examples/` are outside the locks). The pair and the pasted ticket live in `pkg/lib/tickets/testdata/`; P-014 can copy them.
- **Template config (P-015) is not on main.** `Options` and `GateOptions` carry the template rules (accepted environments, ignored AC tags, custom field ids); `Config.Template` is the hook and defaults to template v3.
- `gate.Structural` (W-004) is not on main; the structural rules live in `pkg/lib/tickets/structural.go` as the ticket allows.
- Bugbot fix 1: `link-jira` with `create` first looks for an issue that carries the ticket's `FORGE-QA ticket ref:` description line and adopts it, retries the store write three times, so a failed write after the create never leads to a second issue on retry.

## Verification
- `go test ./pkg/lib/tickets/... ./cmd/qa-api/... -run Tickets -count=1`: ok (lib 82%, handlers 90% of statements).
- `go test ./... -count=1`, `go vet ./...`, `gofmt -l cmd pkg`, `scripts/forbidden.sh`, `go run ./cmd/docs-check`: clean.
- `go test -tags integration ./pkg/lib/tickets -run TicketsIntegration` on a scratch Postgres 16 with migrations 001-006 applied: ok (create/LOCAL-n per project, key conflict, If-Match, link, keyset list, runs/stage/steps lookups by linked key).
- Not run: `golangci-lint` (not installed), the mkdocs and lychee docker steps (no docker), `pnpm turbo` (no frontend change).
- Gate fixtures: the six `pass-*` tickets pass with score 1; each `fail-*` ticket has exactly one finding on the field its file name says.
- Fix 1: `TestTickets_AC6_LinkJiraCreateRetryAfterFailedStoreUpdateMakesNoSecondIssue` and `TestTickets_AC6_LinkJiraCreateRetriesTheStoreUpdate` fail on the previous link.go and pass now; `go test ./pkg/lib/tickets/... ./cmd/qa-api/... -count=1`, `go vet`, `gofmt -l`: clean.
