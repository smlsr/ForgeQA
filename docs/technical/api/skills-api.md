---
title: Skills API
ticket: A-005
audience: technical
related: [K-001, P-008, P-018, A-018, K-013]
updated: 2026-10-07
---
# Skills API

The skills API is the HTTP face of the skill catalog. A skill is data (`FORGEQA/spec/SKILLS.md`): `qa_skills` is the platform catalog and `qa_project_skills` is what one project has enabled and pinned. The handlers in `cmd/qa-api/handlers/skills` list both, let a project admin enable, disable and pin skills, import new skill folders, run a skill's self-test, read manifests and delete skills that nothing uses. They hold no skill logic: loading, validating and running a skill belong to `pkg/lib/skills` (K-001).

## How it works

```mermaid
flowchart LR
  client[console / CLI] -->|HTTP| handlers[handlers/skills]
  handlers --> store[(Store: qa_skills, qa_project_skills, qa_skill_selftests)]
  handlers --> validator[Validator: skill.yaml to schemas/skill.json]
  handlers --> fetcher[Fetcher: git clone depth 1 in the sandbox]
  handlers --> runtime[ports.Skills.SelfTest]
  handlers --> approvals[ports.Approvals]
  handlers -->|com.forgeqa.skill.changed| bus[qa-bus]
  voice[A-018 voice routes] -->|RequireEnabled twoway-voice-e2e| handlers
```

`Store`, `Validator` and `Fetcher` are small interfaces in this package. `MemStore` and `SchemaValidator` implement them for tests and a database-less dev run; K-001's registry supplies the Postgres-backed store. `SandboxFetcher` clones through `ports.Sandbox`, never on the API host. The routes mount only when `routeDeps.Skills` is set (`skills.Mount` with a nil service mounts nothing).

## Routes

| Method and path | Role | What it does |
|---|---|---|
| `GET /v1/skills/catalog` | viewer | Every `qa_skills` row visible to the caller (platform rows and the project's own imports): `key, version, maturity, title, proves, origin, sourceDigest`. Paginated (`limit`, `cursor`). |
| `GET /v1/skills` | viewer | The project view: catalog rows the project pinned, at the pinned version, with `enabled` and `origin`. Paginated by key. |
| `PATCH /v1/skills/{skillKey}` | project_admin | `{enabled?, version?}`. 404 unknown skill, 409 `unknown_version` when the version is not in the catalog. Publishes `com.forgeqa.skill.changed`. Enabling a `costClass: high` skill while `skills.costCeiling` is below `high` (unset means `medium`) also opens a `costly_skill` approval; the pin is applied and the response carries `approvalId`. `{maturity: "deprecated"}` needs `platform_admin` and changes every project. |
| `POST /v1/skills/import` | project_admin | Multipart zip (field `file`) or JSON `{gitUrl, ref}`. Valid: 201 and a `qa_skills` row, origin `imported`, maturity `proposed`, owned by the project; not enabled. Invalid: 422 `invalid_manifest` with `errors[{pointer, message}]` and no row. Same key and version, or same source digest: 409 `duplicate`. Over 20 MiB, uploaded or unpacked: 413. |
| `POST /v1/skills/{skillKey}/selftest` | qa | 202 and a `qa_skill_selftests` row with status `running`. The runtime runs the skill's `selfTest` in the sandbox; the row becomes `ok`, `failed` or `error`. 422 when the manifest has no `selfTest`. |
| `GET /v1/skills/{skillKey}/selftest` | viewer | The newest self-test row of the project, for polling. |
| `GET /v1/skills/{skillKey}/selftest/events` | viewer | `text/event-stream` with `started` and `completed` events (data: the row). The stream ends after `completed`. When the newest run already finished it sends that `completed` at once. |
| `GET /v1/skills/{skillKey}/manifest` | viewer | `{key, version, skillYaml, skillMd}` at the pinned version, `?version=`, or the latest. |
| `DELETE /v1/skills/{skillKey}` | project_admin | 204 for an imported or learned skill nothing references. 409 `referenced` with `counts` (only non-zero: `runCases`, `testAssets`, `projectSkills`). 409 `bundled` for a bundled skill: deprecate it instead. A platform-owned learned skill needs `platform_admin`. |

Every route except the catalog needs a project (`X-Forge-Project`). The catalog shows the platform rows without one. Roles are enforced by the route table in `pkg/lib/auth/routes.go`.

## Import

```mermaid
flowchart TD
  req[POST /v1/skills/import] --> src{body}
  src -->|multipart zip| unzip[unpack: no path escape, 20 MiB cap]
  src -->|json gitUrl| clone[sandbox: git clone --depth 1]
  unzip --> unwrap[strip one top-level folder]
  clone --> unwrap
  unwrap --> validate[skill.yaml to schemas/skill.json, SKILL.md present]
  validate -->|invalid| e422[422 with JSON pointers]
  validate -->|valid| insert[insert qa_skills: imported, proposed]
  insert -->|duplicate| e409[409 duplicate]
  insert --> ev[publish skill.changed import]
  ev --> ok[201]
```

A missing `maturity` is filled with `proposed` before validation, and a stated one is replaced: an import always lands as `proposed`. When the zip has one top-level folder, its name must equal `key` (`/key` otherwise). A required property that is absent is reported at the property itself, for example `/execution/runner`. A git URL must be `https` or `ssh`; `ref` must be a plain branch or tag name; the sandbox gets only that host on its egress allowlist. Clone failures are 502 `fetch_failed` and never echo git's output, which can carry credentials.

## Self-test

```mermaid
sequenceDiagram
  participant C as Client
  participant A as handler
  participant R as ports.Skills (sandbox)
  participant S as Store
  C->>A: POST /selftest
  A->>S: insert row running
  A-->>C: 202 row
  A->>R: SelfTest(manifest) in the background
  R-->>A: SuiteResult
  A->>S: update row ok / failed / error
  A-->>C: SSE completed
```

The row is `ok` when the suite status equals `selfTest.expect` (default `pass`), `failed` when it is the other of pass and fail, and `error` when the suite is `error` or `skipped`, the runtime returned an error, or it panicked. An error row carries a generic message; the runtime's error text goes to the log only.

## Voice gating

`skills.RequireEnabled(enabler, skills.TwowayKey)` is route middleware that answers `403 {"code":"skill_disabled"}` unless the request's project has the skill pinned and enabled. `Service.Enabled(ctx, projectID, key)` is the same check as a function. A-018 mounts the middleware on the voice routes, so disabling `twoway-voice-e2e` hides voice everywhere. `PinBasePack` pins the base pack (`DefaultBasePack`, or `skills.basePack` from `qa.yaml`) when a project is created and refuses `twoway-voice-e2e`, so a new project lists it as absent.

## Data

| Table | Use |
|---|---|
| `qa_skills` | The catalog. Handlers read it and insert imports. `origin` is `bundled`, `imported` or `learned`; `project_id` is null for platform rows. |
| `qa_project_skills` | The pins: one row per project and key, `version`, `enabled`, `origin`, `source_digest`. |
| `qa_skill_selftests` | Self-test runs (`009_skills.sql`): `id, project_id, skill_key, version, status, output JSONB, created_at`. See [SCHEMA-ADDENDUM-2](../contracts/SCHEMA-ADDENDUM-2.md). |

The delete guard counts `qa_run_cases` and `qa_test_assets` rows with the key and every `qa_project_skills` row with the key, in all projects. A pinned skill must be unpinned before it can be deleted.

## Events

`com.forgeqa.skill.changed` (publisher `qa-api`) carries `projectId`, `skillKey`, `action` and `version`. `action` is `enable`, `disable`, `pin`, `import`, `deprecate` or `delete`. A PATCH publishes on every successful call, including a repeat, so a client that got a 502 can retry and the event is sent. If the bus refuses the event the call is a 502 `bus_unavailable`.

## Failure modes

| Symptom | Cause |
|---|---|
| `404` on every skills route | The process did not set `routeDeps.Skills`: the store is not wired yet. |
| `501 not_configured` on git import | No `Fetcher` in this process. |
| `502 fetch_failed` | The clone failed in the sandbox, or the sandbox did not start. |
| Self-test row stays `running` | The API process stopped between the 202 and the result. Start another run. |
| `409 referenced` | A run case, test asset or project pin still names the skill. |

## Observability

Log events: `skill_selftest_failed` and `skill_selftest_store_failed` (error level, with `skill_key`). Request logs carry `service`, `module`, `req_id`, `tenant_id`, `project_id`. Nothing logs a token, a zip body or a git URL.

## How to run it

```bash
go test ./cmd/qa-api/... -run Skills
go test -race -count=1 ./cmd/qa-api/handlers/skills/
```
