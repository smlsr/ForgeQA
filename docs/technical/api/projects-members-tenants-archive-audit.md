---
title: Projects, members, tenants, archive and audit API
ticket: A-001
audience: technical
related: [P-007, P-008, P-018, A-002, A-024, U-017]
updated: 2026-10-07
---
# Projects, members, tenants, archive and audit API

A project is the record every run hangs on, so this is the first resource that proves the tenancy rules end to end: the tenant comes from the token, a tenant in a body is ignored, a project of another tenant is a 404 that names nothing, and membership is read from `qa_project_members`. Every write also leaves one row in `qa_audit`. Later handlers copy the pattern on this page.

Code: `cmd/qa-api/handlers/projects` (thin Chi handlers), `pkg/lib/projects` (logic), `pkg/lib/audit` (`Record` and the log query), the rules in `pkg/lib/auth/routes.go`, and the mount line in `cmd/qa-api/routes.go`. Contract: `api/openapi/forge-qa.yaml`.

## How it works

A request passes the `/v1` chain of [the Chi middleware page](../platform/chi-middleware.md) first. By the time a handler runs, the token is valid, the caller's role is on the route's list and, for a route with `{projectId}`, the project exists in the caller's tenant and the caller may act in it. The handler decodes the body, calls one method of `projects.Service` with the claims and writes the answer. Every method runs inside `db.WithTenant(ctx, claims, ...)`, so Postgres row level security is the last line: a row of another tenant is not there to be read.

```mermaid
sequenceDiagram
  participant C as client
  participant M as auth chain
  participant H as handler
  participant S as projects.Service
  participant D as Postgres (RLS)
  C->>M: POST /v1/projects {key, name, tenantId: t2}
  M->>M: Bearer, Require(tenant_admin), Idempotency
  M->>H: claims.TenantID = t1
  H->>S: Create(claims, {key, name})
  S->>D: WithTenant(t1): insert project, skills, environment, revision, audit row
  D-->>S: committed together
  S-->>H: Project (tenantId t1)
  H-->>C: 201 Location /v1/projects/{id}
```

### Creating a project

`POST /v1/projects` with `{key, name, scmKind?, trackerKind?, settings?}` runs one transaction:

1. Check the input. The key must match `^[A-Z][A-Z0-9]{1,9}$`, the name is 1 to 200 characters, `scmKind` and `trackerKind` must be declared values of `common.ScmKind` and `common.TrackerKind`. Any miss is 422.
2. Insert the `qa_projects` row under the caller's tenant (and sub-tenant, when the token has one). The key is unique per tenant; the database's unique violation is a 409 `conflict`. A `settings` document is validated against `schemas/project-config.json` by the model hook; a miss is 422.
3. Clone the base skill pack into `qa_project_skills`. The pack is `settings.skills.basePack` when the body names one, otherwise `seed.DefaultBasePack`. Rows are enabled, version `1.0.0`, origin `bundled`, the shape `seed-dev` writes. The skills registry (K-001) is not on `main`; when it lands, `cloneBasePack` is the one function that changes.
4. Insert the environment `local-compose`.
5. Insert the first `qa_config_revisions` row, kind `qa`, with the effective settings (the body's settings with `skills.basePack` filled in).
6. Insert the `project.created` audit row.

A failure anywhere rolls all six back. The creator is not added as a member: a `tenant_admin` sees every project of the tenant, and members are added with the members route.

The body can carry `tenantId`, `tenant_id`, `projectId`, `project_id`, `subTenantId`, `subtenant_id`; `httpx.DecodeJSON` drops them before decoding and logs their names (not values) at debug level. Any other unknown field is a 400.

### Seeing projects

`GET /v1/projects` is paginated (`limit`, `cursor`; order by key). `tenant_admin` and `platform_admin` see every project of the tenant. Any other caller sees the projects in `claims.ProjectIDs` plus the projects where `qa_project_members` has a row for the subject: the same rule `auth.Project` applies to a single project, as a list (`Service.AccessibleProjectIDs`).

`GET /v1/projects/{id}` has three answers, all decided before the handler runs:

| Caller | Answer |
|---|---|
| project exists in another tenant, or does not exist | 404 `not_found`, message `project not found`, no name or key |
| same tenant, no grant and no membership | 403 `forbidden`, audited as `auth.denied` |
| member, listed in the token, or tenant_admin | 200 |

### Changing a project

`PUT /v1/projects/{id}` takes `{name?, settings?}`; at least one is required. Settings are validated, stored as the caller wrote them (unlike create, an update does not fill in `skills.basePack`), and written as a new `qa` config revision; the audit row `project.updated` lists the field names, never their content. There is no config engine in the repository yet, so the revision is inserted directly.

`POST /v1/projects/{id}/archive` sets `archived`. It is idempotent: a second call answers the same project and writes no second audit row. An archived project rejects new runs: the start-run handler (A-002) calls `projects.AssertActive(tx, projectID)`, which answers 404 for an invisible project and the 409 `archived` error for an archived one. Archived projects stay readable and keep their members.

### Members

| Route | Role | Answer |
|---|---|---|
| `GET /v1/projects/{id}/members` | viewer and above | page of `{projectId, subject, role}` ordered by subject |
| `POST /v1/projects/{id}/members` `{subject, role}` | project_admin | 201; 409 when the subject is a member; 422 for an empty subject or a role outside `project_admin, qa, approver, viewer` |
| `DELETE /v1/projects/{id}/members/{subject}` | project_admin | 204; 404 for a non-member; 409 `last_admin` when the member is the only `project_admin` |

`RemoveMember` locks the project row (`SELECT ... FOR UPDATE`) while it counts the admins, so two concurrent removals cannot both pass the check.

### Tenants

`POST /v1/tenants` and `GET /v1/tenants` are for `platform_admin`. `qa_tenants` is matched on `id = app.tenant_id` and the application role has no way around it, so:

- `GET /v1/tenants` lists what the caller's session can see, which is the caller's own tenant.
- `POST /v1/tenants` runs `WithTenant` for the new tenant id, which is what the `WITH CHECK` of the policy accepts. The `tenant.created` audit row is written in the same transaction, so it belongs to the new tenant's log; the actor is the platform admin that created it.

The id is optional (`^[a-z][a-z0-9-]{1,31}$`); a missing one is generated as `t-` plus a lower case ULID. An id in use is 409.

### Audit

`pkg/lib/audit.Record(ctx, action, payload)` is the one call a write handler makes. The tenant, sub-tenant and actor come from the claims on the context and the project from `auth.ProjectFrom`; the payload is passed through `redact.Map` first. With `audit.WithTx(ctx, tx)` the row is inserted through the transaction of the write, so the action and its audit row commit together (`pkg/lib/projects` does this). Without a transaction the event goes to the sink on the context, installed by `audit.WithSink` or the `audit.Middleware` router middleware (any `auth.Auditor`, such as `auth.NewDBAuditor`).

`GET /v1/audit` reads the log, newest first, as `{items, nextCursor}`:

| Caller | Rows |
|---|---|
| request with `X-Forge-Project` (checked by `auth.Project`) | that project |
| `tenant_admin`, `platform_admin` | the whole tenant, including rows with no project |
| anyone else | rows of the projects they belong to (token plus membership), never tenant level rows |

Filters: `actor`, `action`, `from` (inclusive) and `to` (exclusive), both RFC 3339. They are documented in the operation description rather than as OpenAPI parameters, because a generated Zod key named `from` trips the import scan in `packages/contracts/test/imports.test.ts`.

Actions written by this package: `project.created`, `project.updated`, `project.archived`, `project.member_added`, `project.member_removed`, `tenant.created`. The middleware writes `auth.denied`.

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| HTTP | `POST /v1/projects` | tenant_admin; `Idempotency-Key` honoured |
| HTTP | `GET /v1/projects` | viewer and above; paginated |
| HTTP | `GET /v1/projects/{id}` | viewer and above; `Project: true` rule |
| HTTP | `PUT /v1/projects/{id}` | project_admin |
| HTTP | `POST /v1/projects/{id}/archive` | tenant_admin; idempotent |
| HTTP | `GET`, `POST /v1/projects/{id}/members` | see Members |
| HTTP | `DELETE /v1/projects/{id}/members/{subject}` | project_admin |
| HTTP | `GET`, `POST /v1/tenants` | platform_admin |
| HTTP | `GET /v1/audit` | viewer and above, filtered as above |
| Go | `projects.Service`, `projects.AssertActive`, `projects.ErrArchived`, `projects.ErrLastAdmin` | `*httpx.Error` values; test with `errors.As` |
| Go | `audit.Record`, `audit.WithTx`, `audit.WithSink`, `audit.Middleware`, `audit.List` | |

The route patterns use `{projectId}` because `auth.Project` reads that name; the OpenAPI paths use `{id}` like the rest of the merged spec, and A-024 matches them by position.

### Idempotency-Key on `POST /v1/projects`

`auth.Idempotency` keys its store by project, and no project exists yet. The handler runs the same middleware with `tenant:<id>` standing in for the project, over an in-memory store. A second request with the same key and body within 24 hours gets the first 201 back with `Idempotent-Replayed: true`; the same key with another body is 409 `idempotency_conflict`. The replay lives in the memory of one qa-api process: a durable, tenant-scoped store needs a table, which this ticket does not add.

## Data

| Table | What this code writes |
|---|---|
| `qa_projects` | one row per project; `settings` holds the `qa.yaml` document, `scm_kind` and `tracker_kind` the connector kinds |
| `qa_project_skills` | one row per base pack skill key |
| `qa_environments` | `local-compose` |
| `qa_config_revisions` | kind `qa`: one on create, one per settings change |
| `qa_project_members` | `(project_id, subject)` unique; role as above |
| `qa_tenants` | one row per tenant |
| `qa_audit` | one row per write; `payload` is redacted JSON; kept 400 days |

Schema: [SCHEMA.md](../contracts/SCHEMA.md). No migration is added.

## Configuration

None. The base pack default is `seed.DefaultBasePack`; a project overrides it with `settings.skills.basePack`.

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| A step of the create transaction | the whole create rolls back, no audit row | 409 for a duplicate key, 422 for bad input, 500 `internal` otherwise (logged as `handler_error`) |
| Audit insert fails | the write rolls back with it | 500 `internal` |
| `settings` breaks the schema | nothing is stored | 422 naming the JSON pointers, never the values |
| Two removals of the last two admins at once | the second waits for the project row lock, then sees one admin | 409 `last_admin` |
| qa-api runs without `DATABASE_URL` | these routes are not mounted | 404 `not_found`; `/healthz` stays up |
| qa-api restarts | stored `Idempotency-Key` replays of `POST /v1/projects` are lost | a retry hits the key check: 409 `conflict` |

## Observability

The middleware adds `service`, `module`, `req_id`, `tenant_id` and `project_id` to every line. This package logs no tokens, secrets or bodies; the audit payload goes through `redact.Map`. `httpx.WriteErr` logs unexpected errors once as `handler_error`. The 401, 403 and 404 answers of the chain are logged as `auth.denied` and the 403 ones are audited.

## Run and test locally

```bash
make compose-up && make schema
export DATABASE_URL=postgres://forgeqa:forgeqa@localhost:5432/forgeqa?sslmode=disable
go test ./cmd/qa-api/... ./pkg/lib/projects/... ./pkg/lib/audit/...
```

The tests use `dbtest` (a rolled-back transaction as the unprivileged `forgeqa_app` role, seeded with `fixtures/data/seed-projects.json`) and the fixture tokens of `fixtures/data/tokens.json`; a platform_admin, a project_admin and a second tenant's admin token are added in the test file because the fixture table has none.

With `QA_ENV=dev`, `QA_UNPACK_TOKEN_MODE=stub` and `DATABASE_URL` set:

```bash
TOKEN=tok-t1-admin
curl -s -X POST localhost:8080/v1/projects \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"key":"DEMO","name":"Demo"}'
curl -s localhost:8080/v1/audit -H "Authorization: Bearer $TOKEN"
```
