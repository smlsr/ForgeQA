---
title: Memory and Scout API
ticket: A-015
audience: technical
related: [W-024, W-025, P-008, P-018, C-008]
updated: 2026-10-07
---
# Memory and Scout API

The `/v1/memory/*` and `/v1/scout*` routes of `qa-api`. They let people read and edit a project's MEMORY, confirm or reject what the agent proposed, read the rendered `MEMORY.md`, import one, sync it with the repository, and run the scout that proposes memory entries and settings from the repository. The code is `cmd/qa-api/handlers/memory`. It holds no memory or scan logic: entry life cycle, rendering and import are `pkg/lib/memory` ([memory engine](../worker/memory-engine.md)); the scan runs on the worker in `pkg/lib/scout` ([scout engine](../worker/scout-engine.md)). The handlers decide who may do what and shape the responses.

## How it works

Every route sits behind the `/v1` middleware of [Chi middleware](../platform/chi-middleware.md): Bearer token, project from `X-Forge-Project`, role table `auth.Routes`. A handler reads the actor from the token (`claims.Subject`) and the project from the verified context, never from the body.

```mermaid
sequenceDiagram
  participant U as console
  participant A as qa-api
  participant S as scout run store
  participant B as qa-bus
  participant W as qa-worker
  U->>A: POST /v1/scout {repos?, full?}
  A->>S: create run, report {status: pending}
  A->>B: com.forgeqa.scout.requested
  A-->>U: 202 {scoutRunId}
  B->>W: scout.requested
  W->>S: store report under the same id
  W->>B: com.forgeqa.scout.finished
  U->>A: GET /v1/scout/{id}
  A-->>U: report + proposals with diffVsCurrent
  U->>A: POST /v1/scout/{id}/apply {proposalIds}
  A->>A: memory proposals become proposed entries; other kinds go to the Applier
  A-->>U: 200 {applied, skipped}
```

### Memory entries

```mermaid
stateDiagram-v2
  [*] --> proposed: import, scout apply, learning
  [*] --> active: POST /entries (human, 1.0)
  proposed --> active: confirm
  stale --> active: confirm
  proposed --> retired: reject
  active --> retired: DELETE
  proposed --> retired: DELETE
  stale --> retired: DELETE
```

- `POST /v1/memory/entries {section, body}` adds a person's fact: `active`, confidence 1.0, source `human` with the caller as actor. A live entry with the same fact is returned instead of a second one (`Engine.Add`).
- `PUT /v1/memory/entries/{id} {body?, section?}` edits a non-retired entry and bumps `version`. Status and confidence do not change. A retired entry is 409.
- `DELETE /v1/memory/entries/{id}` retires it (soft, idempotent, 204).
- `POST /v1/memory/entries/{id}/confirm {decision}`: `confirm` makes a proposed or stale entry active with confidence 1.0; `reject` retires a proposed one. The engine publishes `com.forgeqa.memory.confirmed`, so the worker's cache drops the project. Confirming an active entry answers 200 and publishes nothing. Confirming a retired entry, or rejecting one that is not proposed, is 409.
- `GET /v1/memory/render` is the active entries as `text/markdown`, sections in the fixed order of `FORGEQA/spec/MEMORY.md`. Proposed, stale and retired entries are not in it.
- `POST /v1/memory/import` takes a `MEMORY.md` as the body (`text/markdown`, at most 1 MiB). Every bullet under a recognised heading becomes a proposal with source `import`; a bullet that already exists is counted in `unchanged`; unknown headings and stray text come back in `warnings[]`. The answer is 202.
- `POST /v1/memory/sync {direction}`: `pull` imports the repository `MEMORY.md` as proposals, `push` opens or updates the pull request that carries the rendered file. A project whose `memory.sync` does not allow it, or without a connected repository, gets 409.

An entry id from another project is the same 404 as an unknown id.

### Who may write which section

| Caller | May do |
|---|---|
| viewer | read: list, render, scout history and runs |
| qa | read, add/edit/retire entries and import, start a scout. An entry may only be written, moved into, or retired in a section of `memory.qaEditableSections`; any other section is 403 `{code: "section_restricted"}` |
| approver | everything qa does in any section, plus confirm/reject and `scout apply` |
| project_admin and above | everything, plus `memory/sync` |

The role table lines are in `pkg/lib/auth/routes.go`. The handler adds only the section rule, because the table cannot see the body. The editable sections default to `build_run`, `test_commands` and `known_flakes` (`DefaultQAEditableSections`). The handler takes them from `Config.QAEditableSections`; `memory.qaEditableSections` is not yet a field of `common.MemoryConfig`, so a process that wants a per-project list supplies the function and everyone else gets the default.

### Scout

- `POST /v1/scout {repos?, full?}` (body optional) creates a run and answers 202 `{scoutRunId}`. `qa_scout_runs` has no status column, so the new row's `report` is `{"scm", "status":"pending", "requestedBy", "full", "repos"?, "createdAt"}` (extra keys are allowed by `schemas/scout-report.json`). Then it publishes `com.forgeqa.scout.requested` (`scoutRunId`, `projectId`, `actor`, `repos?`, `full?`). If the bus refuses, the run is marked `failed` and the answer is 502 `bus_unavailable`.
- The worker consumes the event and stores its report under the same `scoutRunId`, replacing the pending document. A run is `pending` or `failed` while its report says so and `done` otherwise.
- `GET /v1/scout` is the history, newest first, paginated (`?limit`, `?cursor` = id of the last run).
- `GET /v1/scout/{id}` returns `{id, status, scm, createdAt, report, proposals[]}`. A proposal is `{id, kind, section?, body, confidence?, diffVsCurrent: {state, current?}, applied}`. `kind` is `memory | area | environment | test_command | connector | skill`. `diffVsCurrent.state` is `new | unchanged | conflict` from the scout's own `diff` entry for that proposal; a proposal without one is `new`. The proposal `id` is `sp-` plus a digest of kind, section and body, so it is stable for a stored report.
- `POST /v1/scout/{id}/apply {proposalIds[]}` applies what a person picked:
  - `memory` proposals become memory entries with status `proposed` (source `scout`, actor the caller). They are not injected until confirmed.
  - Every other kind goes to the `Applier`, which creates the area, environment, test command, connector or skill. Those tables have no `status`, so they are created directly and each creation writes an audit row (`scout.apply`). The `Applier` must be idempotent.
  - Ids applied before are left alone and not listed: repeating a request answers 200 with `applied: []`. The applied ids are kept in the report (`applied`), and the other report keys are kept as they were.
  - `skipped[]` carries `{id, reason}`: `invalid_section` for a memory proposal with an unknown section, `not_supported` when the process has no `Applier`. An unknown id fails the whole request with 422 before anything is created; a run without a report yet is 409.
  - If creating one object fails, the objects created so far stay recorded as applied and the request fails with the error; repeating it applies the rest.

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| HTTP | `GET/POST /v1/memory/entries`, `PUT/DELETE /v1/memory/entries/{id}`, `POST /v1/memory/entries/{id}/confirm`, `GET /v1/memory/render`, `POST /v1/memory/import`, `POST /v1/memory/sync` | `api/openapi/forge-qa-ext.yaml` |
| HTTP | `POST/GET /v1/scout`, `GET /v1/scout/{id}`, `POST /v1/scout/{id}/apply` | `api/openapi/forge-qa-console.yaml` (POST), `forge-qa-ext.yaml` |
| Bus, published | `com.forgeqa.scout.requested` (qa-api to qa-worker), `com.forgeqa.memory.confirmed` (through the engine) | [BUS_EVENTS](../contracts/BUS_EVENTS.md) |
| Go | `memory.Mount(r, memory.Config)` | called from `cmd/qa-api/routes.go` when `routeDeps.Memory` is set |
| Go | `Engine`, `libmemory.Store`, `ScoutStore`, `Applier` | what the handlers need; `*libmemory.Engine` is the `Engine` |

Errors are `{code, message}`: 400 `bad_request`, 403 `forbidden` or `section_restricted`, 404 `not_found`, 409 `conflict`, 413 `payload_too_large`, 422 `unprocessable`, 502 `bus_unavailable`. A cause that is not the caller's fault is logged and answered as a generic 500.

## Data

`qa_memory_entries` (through `libmemory.Store`) and `qa_scout_runs` (`id, project_id, scm, report JSONB, created_at`). No migration. The scout report document is `schemas/scout-report.json` plus the keys this API adds: `status` (`pending` or `failed`), `requestedBy`, `full`, `error` and `applied[]`.

## Configuration

| Key | Default | Scope | Secret |
|---|---|---|---|
| `memory.sync` | `store_only` | project; read by the engine for `sync` | no |
| `memory.qaEditableSections` | `build_run`, `test_commands`, `known_flakes` | project; supplied through `Config.QAEditableSections` | no |

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| Bus down on `POST /v1/scout` | run marked `failed`, 502 | `scout_publish_failed` error log with `scout_run_id` |
| Worker never stores a report | run stays `pending`; a retry is a new `POST /v1/scout` | status `pending` in the history |
| Repository write after a memory change fails | the change stands; the engine logs it and retries at the next confirmation | `memory repo sync failed` in the log |
| Two applies of one run at once | serialised in the process; the engine and the `Applier` dedupe across replicas | one set of objects |

## Observability

Logs carry `service`, `module`, `req_id`, `tenant_id`, `project_id`. Events: `memory_imported` (counts only), `scout_applied` (counts and `scout_run_id`), `scout_publish_failed`, `scout_mark_failed_failed`, `audit_record_failed`. Entry bodies, proposal bodies and tokens are never logged. Denied calls are `auth.denied` from the middleware.

## Run and test locally

```bash
go test ./cmd/qa-api/... -run 'Memory|Scout'
go test ./pkg/lib/auth/... ./pkg/lib/bus/...
```

The tests mount the real auth chain (stub tokens `tok-t1-viewer`, `tok-t1-qa`, `tok-t1-approver`, `tok-t1-admin`) in front of the routes, over the in-memory memory engine, `FakeBus` and `MemScoutStore`. `routeDeps.Memory` stays nil in `qa-api` until a process has a GORM-backed memory store and scout run store; until then the routes answer 404.
