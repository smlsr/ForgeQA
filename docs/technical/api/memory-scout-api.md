---
title: Memory and Scout API
ticket: A-015
audience: technical
related: [W-024, W-025, P-008, P-018, A-021]
updated: 2026-10-07
---
# Memory and Scout API

The memory and scout routes of `qa-api` let people read, add, edit, confirm and retire the facts the agent knows about a project, read the rendered `MEMORY.md`, import one, and run the scout that proposes new facts from the repository. The Memory and Scout console screens bind here. The handlers are thin: the rules for entries live in `pkg/lib/memory` (W-024) and the repository scan in `pkg/lib/scout` (W-025).

## How it works

```mermaid
sequenceDiagram
  participant P as Person (console)
  participant A as qa-api handlers
  participant M as memory engine
  participant S as scout store (qa_scout_runs)
  participant B as qa-bus
  participant W as qa-worker (scout)
  P->>A: POST /v1/scout
  A->>S: save run, status pending
  A->>B: com.forgeqa.scout.requested
  A-->>P: 202 {scoutRunId}
  B->>W: scout.requested
  W->>S: store report, status finished
  W->>B: com.forgeqa.scout.finished
  P->>A: GET /v1/scout/{id}
  A-->>P: report + proposals with diffVsCurrent
  P->>A: POST /v1/scout/{id}/apply {proposalIds}
  A->>M: propose memory entries (status proposed)
  A-->>P: 200 {applied, skipped}
  P->>A: POST /v1/memory/entries/{id}/confirm {decision}
  A->>M: Confirm or Reject
  M->>B: com.forgeqa.memory.confirmed
  A-->>P: 200 entry
```

`Mount(r, Config)` in `cmd/qa-api/handlers/memory` registers the routes. `Config.Entries` mounts the memory half and `Config.ScoutStore` the scout half; a nil value leaves that half unmounted, so a process without the engine answers 404 for its paths. `cmd/qa-api/routes.go` holds one `Mount` line and takes the engines from `routeDeps.Memory`.

### Routes

All routes are inside a project (`X-Forge-Project`) and need a Bearer token. The role column is the rule in `pkg/lib/auth/routes.go`; the handler repeats the check for the decider routes.

| Route | Does | Success | Roles |
|---|---|---|---|
| `GET /v1/memory/entries?section=&status=&limit=&cursor=` | Lists entries, oldest id first; `{items, nextCursor}` | 200 | viewer and up |
| `POST /v1/memory/entries {section, body}` | Adds an entry: source `human`, status `active`, confidence 1.0 | 201 | qa and up; qa only in the editable sections |
| `PUT /v1/memory/entries/{id} {section?, body?}` | Edits an entry; `version` rises by one | 200 | qa and up; same section rule, for the old and the new section |
| `DELETE /v1/memory/entries/{id}` | Retires the entry (soft, repeatable) | 204 | qa and up; same section rule |
| `POST /v1/memory/entries/{id}/confirm {decision}` | `confirm`: proposed or stale becomes `active`, confidence 1.0. `reject`: proposed becomes `retired`. Both publish `com.forgeqa.memory.confirmed` | 200 | approver and up |
| `GET /v1/memory/render` | The active entries as `text/markdown`, sections in the fixed order of `FORGEQA/spec/MEMORY.md`, each bullet ending in its provenance | 200 | viewer and up |
| `POST /v1/memory/import` (`text/markdown` body) | One proposal per bullet under a recognised section; `{proposals, unchanged, warnings}`. A heading that is not a memory section is named in `warnings` | 202 | approver and up |
| `POST /v1/memory/sync {direction}` | `pull` imports the repository's `.forge/qa/MEMORY.md` as proposals; `push` opens or updates the pull request that changes it. 409 `sync_off` when `memory.sync` does not allow it, 409 `no_repo` without a connector | 202 | approver and up |
| `POST /v1/scout {repos?, full?}` | Creates a pending run and publishes `com.forgeqa.scout.requested`; the body may be empty | 202 `{scoutRunId}` | qa and up |
| `GET /v1/scout` | The project's runs, newest first, with `status` and `proposalCount` | 200 | viewer and up |
| `GET /v1/scout/{id}` | `{id, status, createdAt, report, proposals[]}`; `report` is `null` and `proposals` empty while pending | 200 | viewer and up |
| `POST /v1/scout/{id}/apply {proposalIds}` | Applies the chosen proposals; `{applied, skipped}` | 200 | approver and up |

A project the caller may not see, or an entry or run of another project, is a plain 404 `not_found`; no foreign field is returned.

### Who may write what

A caller with the `approver`, `project_admin`, `tenant_admin` or `platform_admin` role may write every section and decide proposals. A caller whose only write role is `qa` may add, edit and retire entries in the sections of `QAEditableSections`, which defaults to `build_run`, `test_commands` and `known_flakes` (the ticket's `memory.qaEditableSections`). Any other section is 403 `{"code":"section_restricted"}`. A viewer gets 403 `forbidden` from the route table. An edit that moves an entry into another section needs write access to both sections.

### Scout proposals

`proposals[]` comes from the report the worker stored: `{id, kind, section?, body, confidence?, diffVsCurrent, applied}`.

- `id` is the first 12 hex characters of the SHA-256 of `kind`, `section` and `body`. It stays the same while the report does.
- `diffVsCurrent` is `{state, current?}` with the state `new`, `unchanged` or `conflict`, taken from the report's own `diff` entry for that proposal (W-025 computes it against the project when it scans). A proposal without a diff entry is `new`.
- `applied` is true once the proposal was applied.

Apply checks every id first: an id that is not in the report is 422 `unknown_proposal` and nothing is applied. Then, for each id that was not applied before:

| Kind | Result |
|---|---|
| `memory` | `ProposeFromScout`: an entry with status `proposed`, source `scout` and the run id; a fact the project already has is not stored twice |
| `environment`, `area`, `test_command`, `connector`, `skill` | `Applier.Apply` creates the row; the table that supports a status takes it as `proposed`, any other table takes it directly and the applier audits it |

An id applied earlier is returned in `skipped`. Repeating a call therefore answers 200 with `applied: []`, and the entries and rows are not created twice. A run that is still `pending` is 409 `scout_pending`.

### Scout runs in `qa_scout_runs`

The table has columns `id`, `project_id`, `scm`, `report` and `created_at` and no status, and this ticket adds no migration. A `ScoutStore` keeps `status` (`pending`, `finished`, `failed`), the requested `repos` and `full`, `requestedBy` and the applied proposal ids inside the row's `report` JSON; `schemas/scout-report.json` allows extra properties. The worker replaces the pending report with the full `scout.Report` and sets `finished`. A run whose request could not be published is saved as `failed`.

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| HTTP | the routes above | Error body `{"code","message"}`; lists use `limit` (at most 500) and `cursor` |
| Go | `memory.Mount(r, Config)` | Handlers of the package `cmd/qa-api/handlers/memory` |
| Go | `Entries`, `NewEntries(engine, store, clock)` | The memory port of the handlers; the adapter wraps `*memory.Engine` and its `memory.Store`. `Update` rewrites the entry in the store and invalidates the engine's cache, because the engine has no edit operation |
| Go | `ScoutStore`, `MemScoutStore` | Scout runs; the in-memory store serves tests and local runs |
| Go | `Applier`, `MemApplier` | Creates the rows of non-memory proposals |
| Bus | `com.forgeqa.scout.requested` | New, published by `qa-api`, consumed by `qa-worker`. Data: `scoutRunId`, `projectId`, `actor`, `repos?`, `full?` |
| Bus | `com.forgeqa.memory.confirmed` | Published by the memory engine on confirm and reject (`projectId`, `entryId`, `status`, `actor`) |
| Bus | `com.forgeqa.scout.finished` | Published by the worker when the report is stored |

## Data

`qa_memory_entries` (through `memory.Store`) and `qa_scout_runs` (through `ScoutStore`). No migration. The environment and area rows of an applied proposal are written by the `Applier` into `qa_environments` and `qa_areas`.

## Config keys

No new key. `memory.sync` and `memory.injectTokens` are read by the memory engine, `scout.nightly` by the scout engine. The qa-editable sections are `Config.QAEditableSections` until `pkg/common.MemoryConfig` carries `memory.qaEditableSections`.

## Failure modes

| What fails | What the API does | What the caller sees |
|---|---|---|
| Bus publish of `scout.requested` | The run is saved as `failed` | 502 `bus_unavailable` |
| No bus configured | Nothing is created | 503 `bus_unavailable` |
| Unknown section, decision or direction | Nothing changes | 422 `invalid_section`, `invalid_decision`, `unprocessable` |
| Confirm of a retired entry; reject of an entry that is not proposed | Nothing changes | 409 `retired`, `not_proposed` |
| Apply fails halfway | The ids applied so far are recorded; the call can be repeated | The engine's error; a repeat skips what was done |
| Stored report is not valid JSON | The run cannot be read | 500 `internal` (logged) |

## Observability

Requests are logged by the router with `req_id`, `tenant_id` and `project_id`; the handlers log only failures to save run state, with the run id and no body. Entry bodies, markdown and reports are never logged. The memory engine counts and logs its own changes.

## Run and test locally

```bash
go test ./cmd/qa-api/... -run 'Memory|Scout'
```

The tests build the real auth middleware and route table over the in-memory memory engine, `MemScoutStore` and `MemApplier`, with a `FakeBus`. The import test reads `examples/.forge/qa/MEMORY.md`.

Wiring a process: build a `memory.Engine` over a database-backed `memory.Store`, a `ScoutStore` and an `Applier` over `qa_scout_runs`, `qa_environments` and `qa_areas`, and set `routeDeps.Memory.Entries`, `ScoutStore` and `Applier`.
