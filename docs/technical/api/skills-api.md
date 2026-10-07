---
title: Skills API
ticket: A-005
audience: technical
related: [P-008, P-018, K-013, A-018]
updated: 2026-10-07
---
# Skills API

Skills are the product's unit of capability and they are data. `cmd/qa-api/handlers/skills` is the HTTP face of that data: it lists the platform catalog, lets a project enable, disable and pin skills, imports new skill folders, runs a skill's self-test, serves its manifest and refuses to delete a skill that something still uses. It does no test authoring or execution itself; those belong to the runtime behind `ports.Skills`.

Code: `cmd/qa-api/handlers/skills` (handlers, stores, import, self-test), `db/migrations/009_skills.sql`, `pkg/lib/auth/routes.go` (role rules), `cmd/qa-api/routes.go` (mount).

## How it works

```mermaid
flowchart TD
  req[/v1/skills/... request/] --> chain[Bearer, Project, Require: pkg/lib/auth]
  chain --> h[skills.Service handler]
  h --> store[(Store: qa_skills, qa_project_skills, qa_skill_selftests)]
  h --> bus{{qa-bus: com.forgeqa.skill.changed}}
  h --> port[ports.Skills.SelfTest]
  h --> obj[(ObjectStore: imported files)]
  h --> sbx[ports.Sandbox: git clone --depth 1]
```

**Catalog and pins.** `qa_skills` is the platform catalog (one row per key; bundled rows are loaded at boot by the skills registry, imported rows come from `POST /v1/skills/import`). `qa_project_skills` is the per-project pin: version, enabled, origin. `GET /v1/skills` is the catalog intersect the project's pins, so a catalog skill the project never pinned is not listed. A new project gets its base pack from `Service.ClonePack(ctx, projectID, basePack)`, which pins each key at the catalog version, enabled. `twoway-voice-e2e` is skipped by `ClonePack` whatever the list says, so voice is off until someone enables it.

**PATCH** `/v1/skills/{skillKey}` takes `{enabled?, version?, maturity?}` and is idempotent.

| Field | Rule |
|---|---|
| `enabled` | Creates the pin when the project has none. Enabling a `costClass: high` skill while `skills.costCeiling` is below `high` (unset counts as `medium`) records a `costly_skill` approval through `ports.Approvals` and returns its id as `approvalId`; the skill is enabled in the same call and the worker enforces the ceiling at run time. |
| `version` | Must equal the catalog row's version, else `409 unknown_version`. `qa_skills.skill_key` is unique, so the catalog holds one version per key. |
| `maturity` | `platform_admin` only (a project admin gets 403). This is how a bundled skill is deprecated. |

Every PATCH that carries a change publishes `com.forgeqa.skill.changed` with `projectId`, `skillKey`, `action` (`enable`, `disable`, `pin`, `deprecate`, `maturity`), `version` and `enabled`. Import and delete publish `import` and `delete`. If the publish fails the answer is `502 bus_unavailable`: the change is saved, and repeating the request publishes it.

**Gating.** `skills.Enabled(ctx, store, projectID, key)` (also `Service.Enabled`) is true only when the catalog has the key and the project pins it enabled; an unknown key is `false`, not an error. `Service.RequireSkill(key)` is route middleware that answers `403 {"code":"skill_disabled"}` otherwise. Voice routes (A-018) wrap themselves in `RequireSkill("twoway-voice-e2e")`; the console reads the same state from `GET /v1/skills`.

**Import.**

```mermaid
sequenceDiagram
  participant C as client
  participant A as qa-api
  participant S as sandbox
  participant O as object store
  participant D as Store
  C->>A: POST /v1/skills/import (zip or {gitUrl, ref})
  opt gitUrl
    A->>S: start session, git clone --depth 1, collect files
    S-->>A: skill folder
  end
  A->>A: unpack (20 MiB, no symlinks, no ../), validate skill.yaml against schemas/skill.json
  alt invalid
    A-->>C: 422 {errors:[{pointer:"/execution/runner"}]}
  else key exists
    A-->>C: 409 duplicate
  else valid
    A->>O: skills/<key>/<digest>/<file>
    A->>D: insert origin imported, maturity proposed
    A-->>C: 201 + com.forgeqa.skill.changed (import)
  end
```

The folder is rooted at its shallowest `skill.yaml`; when the archive has a top directory, `key` must equal its name. A missing required property is reported at the place the author adds it (`/execution/runner`, not `/execution`). The import does not enable the skill anywhere; that is an explicit PATCH. A git import never runs git on the API host: the clone happens in a sandbox session with egress limited to the repository host, and only `https` and `ssh` URLs without credentials are accepted.

**Self-test.** `POST /v1/skills/{skillKey}/selftest` inserts a `running` row in `qa_skill_selftests`, answers `202` with it, and runs `ports.Skills.SelfTest` in the background with the catalog manifest. The row becomes `ok` (suite passed), `failed` (suite did not pass) or `error` (the runtime failed; the stored output says only `the self-test could not run`, the cause is logged). `GET .../selftest` returns the newest row of the project. `GET .../selftest/events` is a `text/event-stream`: `selftest.started` while the run goes, then `selftest.completed` with the row, then the stream ends. A stream opened after the run finished gets the completed event at once.

**Delete guard.** `DELETE /v1/skills/{skillKey}`:

| Case | Answer |
|---|---|
| unknown key | `404 not_found` |
| `origin = bundled` | `409 {"code":"bundled"}`; deprecate with PATCH `maturity` instead |
| referenced | `409 {"code":"referenced","counts":{"runCases":1,"testAssets":0,"projectSkills":0}}`; only non-zero counts are written |
| otherwise | `204`; the skill's disabled pins, self-test rows and stored files go with it |

References are `qa_run_cases` and `qa_test_assets` rows with the key, and **enabled** pins in `qa_project_skills`. A disabled pin does not block deletion.

**Manifest.** `GET /v1/skills/{skillKey}/manifest` returns `{skillKey, version, skillYaml, skillMd}`. Imported skills read both files from the object store, bundled skills from the image's `skills/` folder (`Config.Bundled`); when neither has `skill.yaml` it is rendered from the catalog row and `skillMd` is empty.

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| HTTP | `GET /v1/skills/catalog` | All catalog rows, paginated by key. Roles: viewer and above. No project needed. |
| HTTP | `GET /v1/skills` | Catalog intersect pins of `X-Forge-Project`, paginated by key. |
| HTTP | `PATCH /v1/skills/{skillKey}` | `project_admin` and above; 200, 400, 404, 409. |
| HTTP | `POST /v1/skills/import` | `project_admin` and above; multipart part `file` (zip) or JSON `{gitUrl, ref}`; 201, 400, 409, 413, 422, 501, 502. |
| HTTP | `POST/GET /v1/skills/{skillKey}/selftest` | POST needs `qa` and above and answers 202; GET reads the latest row. |
| HTTP | `GET /v1/skills/{skillKey}/selftest/events` | SSE. |
| HTTP | `GET /v1/skills/{skillKey}/manifest` | Text of `skill.yaml` and `SKILL.md`. |
| HTTP | `DELETE /v1/skills/{skillKey}` | `project_admin` and above; 204, 404, 409. |
| Go | `skills.Enabled`, `Service.RequireSkill`, `Service.ClonePack` | Used by A-018, project creation and the console. |
| Port | `ports.Skills` (SelfTest), `ports.Approvals`, `ports.ConfigReader`, `ports.ObjectStore`, `ports.Sandbox` | Fakes in `pkg/lib/ports/fakes`. |
| Bus | `com.forgeqa.skill.changed` | Published by qa-api, consumed by qa-worker. |

Error codes beyond the common set: `skill_disabled`, `unknown_version`, `duplicate`, `bundled`, `referenced`, `git_fetch_failed`, `git_import_unavailable`, `bus_unavailable`. The full contract is in `api/openapi/forge-qa-ext.yaml` and `forge-qa.yaml`.

## Data

| Table | Use |
|---|---|
| `qa_skills` | Catalog row: key, version, maturity, manifest JSONB (validated by `schemas/skill.json` on write), source digest, origin. |
| `qa_project_skills` | Pin per project and key. |
| `qa_skill_selftests` | New in `009_skills.sql`: `id, project_id, skill_key, version, status, output JSONB, created_at`. Row level security follows 005. See `docs/technical/contracts/SCHEMA-ADDENDUM-2.md`. |

Imported files live in the object store under `skills/<key>/<source_digest>/<path>`.

## Configuration

| Key | Default | Scope | Secret |
|---|---|---|---|
| `skills.costCeiling` | `medium` when unset | project | no |
| `skills.basePack[]` | the base pack of `FORGEQA/spec/SKILLS.md` (`skills.DefaultBasePack`) | project, read by project creation | no |

Code-level settings in `skills.Config`: `Keepalive` (SSE comment interval, 15 s) and `SelftestTimeout` (20 min). The import limit is `skills.MaxImportBytes` (20 MiB, compressed and unpacked) with at most 2000 files.

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| The self-test runtime errors or panics | Row becomes `error`, stream completes, cause is logged | `skill_selftest_error` / `skill_selftest_panic` log line with `skill_key` |
| The bus is down on PATCH | The pin is saved, answer is 502 | `skill_changed_publish_failed`; retrying the PATCH re-publishes |
| The sandbox cannot clone | 502 `git_fetch_failed`, no row | `skill_git_import_failed` |
| Config or approvals are not wired | No approval is recorded when enabling a costly skill | Nothing; wire both ports |
| qa-api restarts during a self-test | The row stays `running` | Start another self-test; the newest row wins |

## Observability

Every log line carries `service`, `module`, `req_id`, `tenant_id` and `project_id` from the request context. Events written: `base_pack_skill_missing`, `skill_changed_publish_failed`, `skill_selftest_error`, `skill_selftest_panic`, `skill_selftest_store_failed`, `skill_git_import_failed`, `skill_files_cleanup_failed`, `skills_cost_ceiling_unreadable`. Nothing logs manifest bodies, tokens or artifact bytes.

## Run and test locally

```bash
go test ./cmd/qa-api/... -run Skills

# Postgres store and the 009 migration
make compose-up && make schema
go test -tags integration ./cmd/qa-api/handlers/skills/ ./pkg/lib/db/...
```

The service is built from a `Store` (`MemoryStore` for tests and `QA_ENV=dev`, `GormStore` for Postgres), the ports above and a `bus.Publisher`, and mounted by setting `routeDeps.Skills` in `cmd/qa-api/routes.go`.
