---
ticket: A-004
prompt: IMPLEMENT A-004
branch: warp/A-004-FQA-274
status: building          # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T14:00
---
# A-004 — Tickets API: one parser (Jira/paste/JSON/file), workbench GET/PUT, gate, link

## Goal
`pkg/lib/tickets` holds the one template-v3 parser (`Parse`, `Render`, the structural gate, ADF and wiki conversion, PUT merge with stable AC numbering) and a store for `qa_tickets_local`. `cmd/qa-api/handlers/tickets` mounts `POST/GET /v1/tickets`, `GET/PUT /v1/tickets/{ref}`, `GET /v1/tickets/{ref}/gate` and `POST /v1/tickets/{ref}/link-jira`.

## Acceptance criteria -> tests
| AC | Test | Command | Status |
|---|---|---|---|
| AC-1 | `TestTickets_AC1_PastedMarkdownGives201Local1` (handler), `TestTickets_AC1_PastedTicketParses` (lib) | `go test ./pkg/lib/tickets/... ./cmd/qa-api/... -run Tickets` | todo |
| AC-2 | `TestTickets_AC2_JSONExampleRoundTrips`, `TestTickets_AC2_PostJSONStoresTheNormalizedPayload` | same | todo |
| AC-3 | `TestTickets_AC3_PutStrictShortWhyIs422AndUnchanged`, `TestTickets_AC3_PutLenientIs200WithGateFail` | same | todo |
| AC-4 | `TestTickets_AC4_DeclinedAndProposedAreKeptAndNumbersNotReused` | same | todo |
| AC-5 | `TestTickets_AC5_ADFAndMarkdownFixturePairParseAlike` | same | todo |
| AC-6 | gate fixtures, JSON example, ADF pair, render round trip, PUT strict/lenient, numbering, link-jira with a mock tracker | same | todo |

## Files (all inside the lock units unless listed under Decisions)
- `pkg/lib/tickets/` (parser, render, ADF/wiki, structural gate, merge, store)
- `cmd/qa-api/handlers/tickets/`
- `docs/technical/api/tickets-api.md`, `tasks/A-004/`
- Shared, append-only: `cmd/qa-api/routes.go`, `pkg/lib/auth/routes.go`, `api/openapi/forge-qa.yaml`

## Steps
- [ ] 1. Read ticket, template v3, expanded template, existing handlers/auth/db
- [ ] 2. Parser: markdown sections, metadata, AC lines, optional sections, JSON, Jira JSON, ADF, wiki
- [ ] 3. Render (canonical v3) and round trip
- [ ] 4. Structural gate (`Structural`) for the 12 gate fixtures
- [ ] 5. PUT merge with AC numbering; store (memory + GORM)
- [ ] 6. Handlers and route table
- [ ] 7. OpenAPI, docs page
- [ ] 8. Tests per AC, `go vet`, `go test`, docs-check
- [ ] 9. RESULT.json, PR

## Decisions
- Section splitting is a small line scanner (fence aware), not goldmark: `go.mod` is outside the locks and the parser only needs headings, bullets and fenced code.
- A markdown ticket without `## Why`/`## What` (the `examples/pasted-ticket.md` shape) takes `## Context` as why and the title as what, and returns warnings.
- `Raw` of an acceptance criterion is not kept: a normalized payload is the same for markdown, JSON and ADF input.
- The title id (`# HOS-42 — ...`) fills `tempId` unless a `Key:` / `Temp ID:` line is present; the ref of a stored ticket is always `jiraKey` or `LOCAL-<n>`.
- Fixtures for AC-5 (`hos-42.adf.json`, `hos-42.md`) and the pasted ticket and JSON example copies live in `pkg/lib/tickets/testdata/` because `fixtures/data/` and `examples/` are outside the lock units.
