---
title: Tickets API
ticket: A-004
audience: technical
related: [P-003, P-008, P-014, P-018, W-004]
updated: 2026-10-07
---
# Tickets API

`/v1/tickets` is how a ticket gets into FORGE-QA without waiting for Jira, how the workbench edits it, and how a local ticket is linked to Jira later. Every source goes through one parser, `pkg/lib/tickets`, so the completeness gate judges a Jira ticket, a pasted ticket, an expanded JSON ticket and a local file the same way. The parser is pure (no database, no clock, no network), so the worker uses the same code.

## How it works

```mermaid
flowchart LR
  paste[Pasted markdown] --> parse
  json[Expanded JSON] --> parse
  file[.md or .json file] --> parse
  jira[Jira issue JSON: ADF or wiki] --> adf[ADF / wiki to markdown] --> parse
  parse[Parse: one template v3 parser] --> norm[Normalize: common.Ticket]
  norm --> schema{schemas/ticket.json}
  schema -- invalid --> e422[422 unprocessable]
  schema -- valid --> gate[Structural gate]
  gate --> store[(qa_tickets_local)]
  store --> render[Render: canonical markdown]
  render --> jira2[Jira description on link-jira create]
```

**Parse.** `tickets.Parse(source, raw)` returns the ticket, a list of warnings and an error. The bytes decide the reader: a JSON object is an expanded ticket (`ForgeQaJiraBatchExpanded` shape, or `{"tickets":[one]}`) or, when it has `fields`, a Jira issue; anything else is template v3 markdown. Empty input, no title or no acceptance criterion is `ports.ErrInvalid`.

- Markdown is split into sections by heading (fence aware, HTML comments and `(AI-expanded ...)` marker lines dropped, a section marked "Not applicable" stays absent). Header lines (`Issue Type:`, `Components:`, `Forge Mode:` ...) and the `| Field | Value |` table of the expanded template fill the header fields. Optional sections read `- Label: value` bullets; ` · ` separates fields on one bullet; indented bullets are list items.
- Acceptance criteria read `AC-n[ (tags)][ [kind]]: text`, with or without a bullet or checkbox. A kind word in parentheses (`(negative)`, `(edge)`, `(flag off)`, `(flag on)`, `(nfr)`) or in brackets (`[negative]`) sets the kind; the other tags (`proposed`, `declined`) stay in `tags`. `NFR-n:` lines fill `nfrs`.
- A ticket without `## Why` takes `## Context` as why and the title as what, with the warnings `why_from_context` and `what_from_summary`.
- A Jira issue takes summary, issue type, priority, labels and components from its fields and the custom fields the project config maps (`Options.CustomFields`: `forgeMode`, `forgeRepo`, `layer`, `environment`). The description is ADF (paragraph, heading, bullet, ordered and task lists, code block, quote, rule, small table, code and link marks) or wiki markup (`hN.`, `*`, `#`, `{code}`, `{{x}}`, `[t|u]`), converted to markdown and read like a pasted ticket.
- `Normalize` is the stored form: strings trimmed, empty lists and empty optional sections absent, issue type defaulted to Story, criterion numbers taken from ids, the source line (`Raw`) dropped. Two tickets that say the same thing normalize to equal values.

**Render.** `tickets.Render(ticket)` writes canonical v3 markdown. `Parse(Render(t))` equals `t` for every field the template has, which the round-trip tests prove on the 12 gate tickets, the pasted example and the JSON examples. Write-back uses it as the Jira description.

**Structural gate.** `tickets.Structural(ticket, GateOptions)` is the structural part of S01 and returns a `common.CompletenessReport` with a paste-ready fix for every finding. W-004 exposes the same rules as `gate.Structural`; until then this package holds them.

| Field | Rule | Kinds |
|---|---|---|
| `why` | 40 to 150 words, no placeholder | absent, malformed, placeholder |
| `what` | present, no placeholder (`TBD`, `to be defined`, `lorem ipsum`) | absent, placeholder |
| `acceptanceCriteria` | at least 2 untagged criteria; every one except `nfr` reads Given, when, then | absent, malformed |
| `environment` | when present, one of `staging`, `preview`, `local-compose` (or the names of the template config) | malformed |
| `releaseNotes` | when present: title, description of at most 280 characters, at most 3 impacts | absent, malformed |
| `featureFlag` | when present: name and defaults | absent |

Criteria tagged `proposed` or `declined` are kept in the ticket and never counted.

## Interfaces

| Route | Roles | Answers |
|---|---|---|
| `POST /v1/tickets` | qa and above | 201 ticket; 400 bad request; 409 Jira key in use; 422 unparsable or schema violation |
| `GET /v1/tickets` | viewer and above | 200 page; filters `gateStatus` (pass, fail, unknown), `source`; `limit`, `cursor` |
| `GET /v1/tickets/{ref}` | viewer and above | 200 payload, raw, gate summary, latest steps revision, runs; 404 |
| `PUT /v1/tickets/{ref}` | qa and above | 200; 404; 409 stale `If-Match`; 422 `gate_failed` (strict) or invalid |
| `GET /v1/tickets/{ref}/gate` | viewer and above | 200 latest S01 report and S02 assessment; 404 |
| `POST /v1/tickets/{ref}/link-jira` | qa and above | 200; 404; 409; 502 `tracker_unavailable` |

The operations are specified in `forge-qa-console.yaml` and `forge-qa-ext.yaml` of the spec pack and generated into `@forge-qa/contracts` (`tickets`). All routes are project scoped (`X-Forge-Project`). A `{ref}` is a Jira key, `LOCAL-<n>`, or the Jira key a local ticket was linked to.

**`POST /v1/tickets`** takes `{source, markdown | json | file{name, content}, jiraKey?, repos[]}` with `source` one of `pasted`, `api`, `file`, `jira` and exactly one input. The ref is `jiraKey` or `LOCAL-<n>`, counted per project. `repos[0]` fills `forgeRepo` when the ticket has none; further repos are ignored with the warning `repos_ignored`. Creating POSTs honour `Idempotency-Key` (middleware of P-008). The response carries `ETag`, `Location` and the parse `warnings`.

**`PUT /v1/tickets/{ref}`** takes any ticket fields plus `strict` (default false). A missing field is left alone, `null` removes an optional section, `key`, `source` and `tempId` cannot change, an unknown field is a 422. The result is validated against `schemas/ticket.json` (422 `unprocessable`) and then run through the structural gate:

- `strict: false` stores the edit and sets `gateStatus` to `fail` or `pass`.
- `strict: true` with a failing gate answers `422 {"code":"gate_failed","message":...,"missing":[{field, kind, expected, found, fix}]}` and stores nothing.

`If-Match` takes the `ETag` of a GET (the `updated_at`); a stale value is a 409 `conflict`. Without it the last write wins. The stored `raw` is replaced with the rendered markdown of the edit.

**AC numbering.** Numbers are never renumbered or reused. A criterion in a PUT that names a stored id updates it (a missing `kind`, `tags` or `text` is kept); one without an id gets the highest number the ticket ever held plus one, counting declined and proposed criteria and criteria removed in the same request. A stored `declined` or `proposed` criterion the PUT does not mention stays.

**`GET /v1/tickets/{ref}/gate`** answers `{ref, gateStatus, completeness, completenessSource, runId?, acAssessment}`. `completeness` is the S01 output of the latest run that has one (`completenessSource: "stage"`); a ticket nothing has run on gets the structural gate of its current payload (`"structural"`). `acAssessment` is the S02 output or `null`.

**`POST /v1/tickets/{ref}/link-jira`** takes `{jiraKey}` or `{create: true}` (exactly one) and `writeBack`. The project needs a tracker connector, otherwise 409 `tracker_not_connected`. `jiraKey` must name an existing issue (404 otherwise); `create` makes the issue from `Render(ticket)`. A ticket already linked to another key is a 409, to the same key a no-op. The link sets `jira_key` and `payload.key`, and writes a `ticket.link_jira` row to `qa_audit`. With `writeBack` the stored stage outputs are replayed on the issue through the tracker adapter: the gate comment (marker `forgeqa:gate`, S01 and S02), the label `qa:gate-pass` or `qa:gate-fail`, and the latest steps revision (marker `forgeqa:steps`). A stage without output writes nothing; the response lists what was `replayed`. A tracker failure during the replay is returned as `writeBackError` next to the (kept) link. `create` writes the line `FORGE-QA ticket ref: <ref>` at the end of the issue description and stores the key with up to three attempts. If the store still fails, the call is an error and the ticket stays unlinked, but the issue exists; the same request sent again finds that issue by its line (`Search`) and links it (`created: false`) instead of creating a second one.

## Data

`qa_tickets_local` (`temp_or_key`, `payload` validated by `schemas/ticket.json`, `source`, `jira_key`, `raw_text`, `gate_status`, `updated_at`; unique `(project_id, temp_or_key)`). No migration. `gate_status` is the structural result, written on create and on every PUT. Stage outputs come from `qa_stage_results` of the runs of the ticket (`qa_runs.ticket_ref` equal to the ref or the linked key); steps from `qa_test_step_sets`.

## Config keys

None. The template rules (accepted environments, ignored AC tags, custom field ids) come from the project config of kind `template` (P-015) through `Config.Template`; without it the template v3 defaults apply.

## Failure modes

| Symptom | Cause | What happens |
|---|---|---|
| 422 `unprocessable` on create | no title or no `AC-n` line, JSON that does not match the ticket shape, payload that breaks `schemas/ticket.json` | nothing stored |
| 422 `gate_failed` | strict PUT and the gate fails | nothing stored; `missing` lists every finding |
| 409 `conflict` | Jira key already used by another ticket, stale `If-Match`, ticket linked to another key | nothing changed |
| 409 `tracker_not_connected` | no tracker connector for the project | nothing changed |
| 502 `tracker_unavailable` | the tracker call to create or read the issue failed | ticket stays unlinked (also when the search for an earlier issue of the ticket failed) |
| `writeBackError` in a 200 | a replay call failed after the link | link kept; retry the same request, the upserts are idempotent |

## Observability

Info events `ticket_created`, `ticket_updated` and `ticket_linked` carry `ref` and `source` on the request logger (service, module, req_id, tenant_id, project_id); warnings `ticket_write_back_failed`, `ticket_tracker_failed` and `ticket_audit_failed`. Ticket text is never logged.

## How to run it

```bash
go test ./pkg/lib/tickets/... ./cmd/qa-api/... -run Tickets
DATABASE_URL=postgres://forgeqa:forgeqa@localhost:5432/forgeqa?sslmode=disable \
  go test -tags integration ./pkg/lib/tickets/... -run TicketsIntegration
```

With `QA_ENV=dev` and no database, qa-api serves the routes from an in-memory store.
