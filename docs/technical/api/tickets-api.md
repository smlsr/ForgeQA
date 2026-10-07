---
title: Tickets API
ticket: A-004
audience: technical
related: [P-008, P-014, P-018, W-004]
updated: 2026-10-07
---
# Tickets API

Every ticket source (a Jira issue, pasted markdown, the expanded JSON of the Jira batch schema, a local file) goes through one parser, `pkg/lib/tickets`, and ends as the same `common.Ticket`. The structural gate therefore behaves the same whatever the source, and a project without Jira works. The routes in `cmd/qa-api/handlers/tickets` let the console workbench create, list, read, edit and gate tickets, and link a local ticket to Jira later.

## How it works

```mermaid
flowchart LR
  MD[pasted markdown / .md file] --> P
  JS[expanded JSON / .json file] --> P
  JI[Jira issue JSON] --> AD[ADF or wiki to markdown]
  AD --> P
  P["tickets.Parse(source, raw)"] --> T[common.Ticket]
  T --> G["tickets.Structural"]
  T --> V[schemas/ticket.json]
  G --> S[(qa_tickets_local<br/>payload, raw_text, gate_status)]
  V --> S
  S --> R["tickets.Render (canonical v3)"]
  R --> J[Jira create / write-back]
```

### The parser (`pkg/lib/tickets`)

`Parse(source, raw)` is pure: no database, no network, so the worker reuses it. It returns the ticket, a list of `Warning`s (stable `code`, never ticket text) and an error that wraps `ErrInvalid`.

- Markdown is cut into sections by heading (any level). The template v3 headings are read; so are the looser layouts of `examples/pasted-ticket.md` (`## Context` is Why, `## Non-Functional Requirements`, `## Environment`, `## Test Data`, `## Out of Scope`). Header lines before the first section (`Issue Type:`, `Priority:`, `Labels:`, `Layer:`, `Systems: sys/component`, `Components:`, `Forge Repo:`, `Forge Mode:`, `Parent:`, `Blocked By:`) fill the ticket fields; a `# KEY — summary` title gives the temp id and summary. Headings inside fenced code are text. HTML comments are dropped.
- Acceptance criteria are `AC-n[ (tags)][ [kind]]: text` lines, with or without `- [ ]`. A kind hint in parentheses (`(negative)`, `(edge)`, `(nfr)`, `(flag off)`, `(flag on)`) or in brackets (`[negative]`) sets `kind` and is removed from `tags`. What stays in `tags` is `proposed` and `declined`. Duplicate numbers keep the first and warn `duplicate_ac`.
- Optional sections are read as `Label: value` lines, several per line when separated by ` · `: Technical Details, Feature Flag & Rollout (`Default per environment: local-compose=on · …`), Release Notes (`Impact 1..n`), User Interface, Logging, Metrics, Analytics, Environment & Test Data, Dependencies/Risks/Links. A section that is absent, marked `Not applicable`, or only placeholders (`<…>`) is `null` in the payload.
- `(AI-expanded — sources: …)` markers are removed and reported as warning `ai_expanded`. Author text is never changed.
- JSON is the ticket object of `FORGEQA/jira/forge-qa-jira-tickets.schema.json` (or a batch holding exactly one ticket). Unknown top-level keys warn `unknown_field` and are dropped; enum values are validated.
- A Jira issue (JSON with `fields`) has its description converted: ADF (paragraph, heading, bullet/ordered/task lists, code block, table, panel, quote, code and link marks) or wiki markup (`h2.`, `*` bullets, `{code}`) becomes markdown, then goes through the same markdown parser. Issue fields win over the description: summary, type, priority, labels (`temp:<id>` becomes the temp id), components, and the custom fields named in `Options.Jira` (Forge Mode, Forge Repo, Environment).
- `Render(ticket)` writes canonical v3 markdown. `Parse` reads it back to an equal ticket (apart from `source` and each AC's `raw` line); the round trip is tested on both tickets of the JSON example.

### AC numbering

Numbers are never renumbered and never reused. `tickets.Apply(ticket, patch)` merges an edit: an AC with an id updates that criterion (fields it omits keep their value), an AC without an id is new and gets one more than the highest number stored, and `proposed` / `declined` ACs missing from the patch stay. Accept a proposal by sending its `tags` without `proposed`. The gate counts only ACs without a `proposed`/`declined` tag (`GatingACs`).

### The structural gate

`tickets.Structural(ticket, template)` returns a `common.CompletenessReport`. W-004 exposes the same rules as `gate.Structural`. `tickets.StructuralGate` implements `ports.Gate`.

| Field | Fails when | `kind` |
|---|---|---|
| `summary` | empty | absent |
| `why` | empty / placeholder text (TBD, TODO, lorem…) / not 40–150 words | absent / placeholder / malformed (`expected: 40–150 words`, `found: 3 words`) |
| `what` | empty / placeholder text | absent / placeholder |
| `acceptanceCriteria` | fewer than 2 gating ACs; or a gating AC (not `nfr`) that does not read Given … when … then … | absent or malformed |
| `environment` | named but not `staging`, `preview` or `local-compose` (a trailing quirk such as `staging (flags on)` is fine) | malformed |
| `releaseNotes.*`, `featureFlag.*` | section present without title, description (≤ 280 chars), ≤ 3 impacts, flag name or defaults | absent / malformed |

Each failure carries a paste-ready `fix`. `score` is passed checks over checks run. The template rules (`Template`) default to template v3 and come from the project's `template` config (P-015) when that lands.

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| HTTP | `POST /v1/tickets` | `{source: pasted\|api\|file\|jira, markdown \| json \| file{name,content}, jiraKey?, repos[]?}` → 201 `TicketView`. Ref is the Jira key or `LOCAL-<n>` per project. Honors `Idempotency-Key`. Roles: qa and above |
| HTTP | `GET /v1/tickets` | `limit`, `cursor`, `gateStatus`, `source` → `{items, nextCursor}`. Roles: viewer and above |
| HTTP | `GET /v1/tickets/{ref}` | payload, `raw`, `gate` (structural + latest S01/S02), latest `steps` revision, `runs`; `ETag` is `updatedAt`. `{ref}` is the ref or the linked Jira key |
| HTTP | `PUT /v1/tickets/{ref}` | partial update (see `tickets.Apply`) plus `strict?: bool`; `If-Match` with the ETag guards stale writes |
| HTTP | `GET /v1/tickets/{ref}/gate` | `structural`, `completeness`, `assessment` (null before S01/S02 ran) |
| HTTP | `POST /v1/tickets/{ref}/link-jira` | `{jiraKey}` xor `{create: true}`, `writeBack?` |
| Go | `tickets.Parse`, `ParseWith`, `Render`, `Structural`, `Apply`, `GatingACs`, `NextACNumber`, `Normalize`, `ADFToMarkdown` | `pkg/lib/tickets`, pure |
| Port | `tickets.Parser` (`ports.TicketParser`), `tickets.StructuralGate` (`ports.Gate`) | register in `cmd/*/wire.go` |
| Go | `handlers/tickets.Store` | `DBStore` (GORM, `WithTenant`) and `MemoryStore` |

### PUT, strict and lenient

```mermaid
sequenceDiagram
  participant C as console
  participant H as PUT handler
  participant S as Store
  C->>H: PUT {why: "3 words", strict}
  H->>S: Get(ref) in the caller's project
  H->>H: Apply(stored, patch), Structural(result)
  alt strict and gate fails
    H-->>C: 422 {code: gate_failed, missing: [...]}  (nothing saved)
  else lenient or gate passes
    H->>H: validate schemas/ticket.json
    H->>S: Update(payload, raw = Render, gate_status) if If-Match fresh
    H-->>C: 200 {gateStatus, gate}
  end
```

A stale `If-Match` is 409 `conflict`; no `If-Match` is last write wins. A payload that breaks `schemas/ticket.json` (for example zero ACs or a release-note description over 280 characters) is 422 `invalid_ticket`, a different code from `gate_failed`.

### link-jira

```mermaid
sequenceDiagram
  participant C as console
  participant H as link-jira handler
  participant T as Tracker port
  participant S as Store
  C->>H: POST {jiraKey | create, writeBack}
  H->>T: GetIssue(key)  or  CreateIssue(summary, Render(ticket))
  H->>S: Update(jira_key, payload.key)
  opt writeBack
    H->>S: Activity(): latest S01/S02, steps
    H->>T: UpsertComment(forge:qa:gate:ref), SetLabels(qa:needs-clarification if S01 failed), UpsertComment(forge:qa:steps:ref)
  end
  H->>S: Audit(ticket.link_jira)
  H-->>C: 200 {linked: {jiraKey, created, writeBack}}
```

The local ref does not change (runs keep their `ticket_ref`); the Jira key resolves to the same ticket. Linking the same key again only replays the write-back; comments are idempotent by marker. Errors: 404 `not_found` (ticket) or `jira_issue_not_found`; 409 `already_linked` (another key), `key_in_use` (another ticket owns the key), `tracker_not_connected`; 502 `tracker_error`.

## Data

`qa_tickets_local` (`temp_or_key`, `source`, `jira_key`, `raw_text`, `payload`, `gate_status`, `updated_at`; unique `(project_id, temp_or_key)`); no migration. `payload` is validated by `schemas/ticket.json` in `models.TicketLocal.BeforeSave`. `gate_status` is `pass` or `fail` from the structural gate on every write; the pipeline's S01 output (`qa_stage_results`) is read separately by `GET .../gate` and the ticket detail. Runs, step sets and stage results are read through `Store.Activity`. Link writes a `qa_audit` row (`ticket.link_jira`, payload without tokens or ticket text).

`repos[]` of the create request: the first entry fills `forgeRepo` when the ticket has none; more entries warn `repos_ignored` (the ticket schema holds one repo).

## Configuration

No config keys. `handlers/tickets.Config` takes the `Store`, a `TrackerFunc`, and `libtickets.Options` (template rules, Jira custom-field ids).

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| `routeDeps.Tickets` not wired by the process | every `/v1/tickets` route answers 503 `store_unavailable` | one-line wiring in `cmd/qa-api/router.go` (open item in `tasks/A-004/PLAN.md`) |
| Input cannot be parsed | 422 `unparsable`, nothing stored | the error names the problem, never the text |
| No project in the request | 400 from the project middleware | |
| Ticket of another project or tenant | 404 `not_found`, no foreign field | |
| Tracker down during link | 502 `tracker_error`; for writeBack the link is already saved, retry with `writeBack` | |
| Two creators race for `LOCAL-<n>` | the unique index rejects one; the store retries with the next number | |

## Observability

Request logging, spans and idempotency come from the `/v1` middleware chain. Parser warnings are returned in the response (`warnings`), not logged. Nothing logs ticket text, tokens or Jira bodies.

## Run and test locally

```bash
go test ./pkg/lib/tickets/... ./cmd/qa-api/... -run Tickets
# DB store against a local Postgres with db/migrations applied (make schema):
DATABASE_URL=postgres://forgeqa:forgeqa@localhost:5432/forgeqa?sslmode=disable \
  go test -tags integration ./cmd/qa-api/handlers/tickets/ -run Tickets
```

Fixtures: `examples/pasted-ticket.md`, `fixtures/data/tickets/gate/*.md` (12 gate tickets), `fixtures/data/tickets/hos-42.md` ↔ `hos-42.adf.json`, `FORGEQA/jira/forge-qa-jira-tickets.example.json`.
