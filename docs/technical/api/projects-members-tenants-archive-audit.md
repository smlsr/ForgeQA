---
title: Projects, members, tenants, archive and audit API
ticket: A-001
audience: technical
related: [P-007, P-008, P-018, A-002]
updated: 2026-10-07
---
# Projects, members, tenants, archive and audit API

The project is the first real resource of qa-api. Every run, test and report hangs off one, so this API also fixes the tenancy pattern every later handler copies: the tenant comes from the token, a tenant in a body is ignored, a project of another tenant is a 404 that names nothing, and membership is read from `qa_project_members`. Every write leaves a `qa_audit` row.

Code: `cmd/qa-api/handlers/projects` (HTTP), `pkg/lib/projects` (logic, stores), `pkg/lib/audit` (audit log and the `Record` helper), route roles in `pkg/lib/auth/routes.go`, contract in `api/openapi/forge-qa.yaml`.

## How it works

A handler decodes, calls one `projects.Service` method and writes the result. Authentication, project membership and the role of the route are decided before it runs by the middleware chain of [Chi middleware](../platform/chi-middleware.md). The service runs every request in one `db.WithTenant` transaction through a `Store`, so the project row, the skill pack, the environment, the configuration revision, the membership and the audit row commit together or not at all.

```mermaid
sequenceDiagram
  participant C as client
  participant M as auth chain
  participant H as handler
  participant S as projects.Service
  participant D as Store (WithTenant tx)
  C->>M: POST /v1/projects {key, name} + Bearer
  M->>M: Bearer, Require(tenant_admin)
  M->>H: claims on context
  H->>S: Create(ctx, input)
  S->>S: validate key, name, settings (project-config schema)
  S->>D: ProjectByKey (duplicate or replay?)
  S->>D: InsertProject (tenant from claims)
  S->>D: InsertSkills (base pack)
  S->>D: InsertEnvironment local-compose
  S->>D: InsertConfigRevision kind qa
  S->>D: InsertMember creator as project_admin
  S->>D: InsertAudit project.created
  D-->>S: commit
  S-->>H: Project
  H-->>C: 201 Project, Location
```

### Tenancy

| Case | Answer |
|---|---|
| Tenant of a new project | `claims.TenantID`. `tenant_id`, `tenantId`, `project_id`, `projectId` in a body are dropped by `httpx.DecodeJSON` and logged by name only. |
| `GET /v1/projects/{id}` of another tenant, or an unknown id | 404 `not_found`, body is only `code` and `message`. The auth middleware answers before the handler runs. |
| Same tenant, caller is neither admin, nor listed in the token, nor a member | 403 `forbidden`. |
| `GET /v1/projects` | `tenant_admin` and `platform_admin`: every project of the tenant. Everyone else: the projects the token lists plus the ones with a `qa_project_members` row for the subject. |
| Key | Unique per tenant (`qa_projects(tenant_id, key)`); 409 `conflict` on a duplicate, 422 `unprocessable` unless it matches `^[A-Z][A-Z0-9]{1,9}$`. |

### What project create writes

1. `qa_projects`: id `p_<ulid>`, key, name, optional `scmKind` and `trackerKind`, `settings`.
2. `qa_project_skills`: one enabled row per skill of `settings.skills.basePack`, version `1.0.0`, origin `bundled`. A request without `skills.basePack` gets the default pack of `FORGEQA/spec/SKILLS.md` (`seed.DefaultBasePack`, never `twoway-voice-e2e`). The skills registry of K-001 replaces the pinned version when it lands.
3. `qa_environments`: `local-compose`.
4. `qa_config_revisions`: one row, kind `qa`, body = the effective settings (the request's settings with the base pack filled in).
5. `qa_project_members`: the caller as `project_admin`, so the "last project_admin" rule always has someone to protect.
6. `qa_audit`: `project.created` with the new project id and, when sent, the `Idempotency-Key`.

`POST /v1/projects` honours `Idempotency-Key`. The generic middleware is scoped by project and cannot cover a call that creates the project, so the service replays it itself: a request whose key already exists in the tenant, with the same `Idempotency-Key`, actor and name as the `project.created` audit row of that project, returns that project with `Idempotent-Replayed: true`. Any other duplicate key is 409.

### Archive, members, settings

- `POST /v1/projects/{id}/archive` sets `archived` and writes `project.archived` once; a second call returns the project and writes nothing. Run start (A-002) calls `projects.AssertActive` (or `Service.AssertActive`), which answers 409 with code `archived`.
- `POST /members` takes `{subject, role}` with role `project_admin|qa|approver|viewer`; a subject that is a member is 409. `DELETE /members/{subject}` refuses to remove the only `project_admin` with 409 code `last_admin`.
- `PUT /v1/projects/{id}` changes `name` and/or `settings`. New settings are validated against `schemas/project-config.json` (422 on a violation), stored on the project and written as a new `qa` configuration revision with the caller as actor.

### Tenants

`POST /v1/tenants {id?, name}` and `GET /v1/tenants` are `platform_admin` only. Row level security accepts an insert into `qa_tenants` only for the tenant of the session, so `DBStore.CreateTenant` opens its transaction under the new tenant id. The same rule means a tenant scoped transaction lists only the caller's own tenant; a platform wide list needs a platform scoped store,, which is not part of this ticket.

### Audit

`pkg/lib/audit.Record(ctx, action, payload, opts...)` is the helper for every write handler. It takes the tenant and the actor from the claims on `ctx` and the project from the one the auth middleware verified (`audit.ForProject(id)` overrides it for an action that targets another project, such as create). The payload is a deep copy passed through `redact.Map`, so values under keys such as `password`, `token` or `secret` are masked and Bearer tokens or card numbers inside strings are replaced. `Record` returns `ErrNoSink` when nothing is configured: an audit row that cannot be written is an error, never a silent success.

The projects service writes its own rows through the store's transaction (`audit.InsertTx`), which is why they commit with the change. `GET /v1/audit` reads them:

| Caller | Sees |
|---|---|
| `tenant_admin`, `platform_admin` | every entry of the tenant, including tenant level entries without a project |
| anyone else | only entries whose project is in the token's `projectIds` or in the caller's memberships |

Filters: `actor`, `action`, `from` (inclusive), `to` (exclusive), both RFC 3339, `projectId` or `X-Forge-Project` to narrow to one project (a project the caller cannot see yields an empty page), `limit` and `cursor` (keyset on the ULID id, oldest first).

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| HTTP | `POST /v1/projects` | tenant_admin, platform_admin. 201, 400, 401, 403, 409, 422 |
| HTTP | `GET /v1/projects` | any role; filtered as above; paginated |
| HTTP | `GET /v1/projects/{id}`, `PUT /v1/projects/{id}` | read: any role of the project; write: project_admin and above |
| HTTP | `POST /v1/projects/{id}/archive` | tenant_admin, platform_admin; idempotent |
| HTTP | `GET`, `POST /v1/projects/{id}/members`, `DELETE /v1/projects/{id}/members/{subject}` | read: any role; write: project_admin and above |
| HTTP | `GET`, `POST /v1/tenants` | platform_admin only |
| HTTP | `GET /v1/audit` | any role; scoped as above |
| Go | `projects.Service`, `projects.Store`, `projects.MemoryStore`, `projects.DBStore` | `MemoryStore` is also an `auth.Directory` |
| Go | `projects.AssertActive(Project)`, `Service.AssertActive(ctx, id)` | 409 `archived` |
| Go | `audit.Record`, `audit.NewEntry`, `audit.InsertTx`, `audit.ListTx`, `audit.DBLog`, `audit.MemoryLog` | |

The route patterns use `{projectId}` because the auth middleware reads that path parameter; the OpenAPI document keeps `{id}` so the merged contract has one entry per resource.

## Data

Tables: `qa_projects`, `qa_project_members`, `qa_project_skills`, `qa_environments`, `qa_config_revisions`, `qa_tenants`, `qa_audit` (see [schema](../contracts/SCHEMA.md)). No migration. Retention of audit rows is 400 days; the sweep is not part of this ticket.

## Configuration

| Key | Default | Scope | Secret |
|---|---|---|---|
| `skills.basePack[]` (in the project settings of the create request) | the base pack of `SKILLS.md` | project | no |

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| Audit insert fails | the whole transaction rolls back; the write does not happen | 500 `internal`, `handler_error` log line |
| Settings break the schema | nothing is written | 422 `unprocessable` listing the schema pointers, never values |
| Two creates race on one key | the unique constraint rejects the second; its transaction rolls back | 409 `conflict` |
| Database down | `WithTenant` fails before any SQL | 500 `internal` |
| `projects.Service` not wired in `routeDeps` | the routes are not mounted | 404 `not_found` for every route of this page |

## Observability

Request logs carry `service`, `module`, `req_id`, `tenant_id`, `project_id` (`pkg/util/log`). Denials are logged as `auth.denied` and audited by the middleware. Audit rows never hold tokens or secret values.

## Run and test locally

```bash
go test ./cmd/qa-api/... ./pkg/lib/projects/... ./pkg/lib/audit/...
make compose-up && make schema
go test -tags integration ./cmd/qa-api/handlers/projects/... ./pkg/lib/projects/... ./pkg/lib/audit/...
```

The default run uses the in-memory store and needs no database; the `integration` run uses `dbtest` and the compose Postgres, with the fixture tokens of `fixtures/data/tokens.json`.
