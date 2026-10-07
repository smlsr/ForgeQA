---
title: GORM models, tenant session and row level security
ticket: P-007
audience: technical
related: [P-003, P-004, P-006, P-018, P-019]
updated: 2026-10-06
---
# GORM models, tenant session and row level security

`pkg/lib/db` is the only door to Postgres. It holds a GORM model for every `qa_*` table, two helpers (`WithTenant`, `WithSystem`) that scope every query to one tenant, the row level security (RLS) policies that make that scoping binding (`db/migrations/005_rls.sql`), and a test harness that proves isolation against the real database. Every handler and pipeline stage reads and writes through it, so a tenant can only ever see its own rows, even when a query forgets its own filter.

## How it works

```mermaid
sequenceDiagram
  participant H as handler or stage
  participant D as db.WithTenant
  participant P as Postgres (role forgeqa_app)
  H->>D: claims (verified token), fn
  D->>P: BEGIN
  D->>P: SELECT qa_set_tenant(tenant_id, subtenant_id)
  D->>H: fn(tx)
  H->>P: SELECT ... FROM qa_runs (no tenant filter)
  P-->>H: only rows whose project belongs to the tenant (RLS)
  H-->>D: nil or error
  D->>P: COMMIT or ROLLBACK (settings vanish with the transaction)
```

**Tenant comes from claims only.** `WithTenant(ctx, claims, fn)` takes the tenant and sub-tenant of the verified `common.Claims`; a tenant or project id in a request body is never an input. Empty `claims.TenantID` fails with `db.ErrNoTenant` before any SQL runs. `qa_set_tenant` writes the transaction-local settings `app.tenant_id` and `app.subtenant_id`; they disappear at commit or rollback, so a pooled connection never carries a tenant to the next caller.

**`WithSystem(ctx, projectID, fn)`** is for worker and poller code that acts for one project (a bus event, a queue row). It reads that project's row, sets tenant and sub-tenant from it, and then behaves exactly like `WithTenant`. Reading the row needs one extra policy on `qa_projects` (`qa_system_lookup`): `WithSystem` sets `app.project_id` for the lookup and clears it before `fn` runs. The project id is trusted input from the process, never from a caller. The ticket text writes `WithSystem(ctx, fn)`; the project id has to come from somewhere, so it is an explicit argument.

**RLS policies** (`005_rls.sql`) follow the `SCHEMA.md` pattern, written with `NULLIF(current_setting('app.tenant_id', true), '')` so an unset or empty setting yields no rows instead of an error:

| Table kind | Rule |
|---|---|
| Tables with `project_id` (34, for example `qa_runs`, `qa_manual_queue`) | the project exists, belongs to the tenant, and its sub-tenant is NULL or equals the session sub-tenant (when one is set) |
| Child tables without `project_id` (16, for example `qa_stage_results`, `qa_manual_ac_results`) | the same test, reached through the one parent row that carries `project_id` |
| Masters `qa_tenants`, `qa_projects`, `qa_audit`, `qa_api_keys` | matched on their own `id` or `tenant_id`; `qa_projects` also applies the sub-tenant rule |
| Catalog `qa_skills`, `qa_model_routes` | rows with `project_id` NULL are readable by every tenant and writable only by the table owner; project rows follow the project rule |
| `qa_bus_dedupe`, `qa_schema_migrations` | not covered: no tenant data |

Tables are `FORCE ROW LEVEL SECURITY`, so a non-superuser owner is filtered too. Superusers and `BYPASSRLS` roles are never filtered. The application therefore must connect as `forgeqa_app` (created by `005_rls.sql` as `NOLOGIN` when missing; the deployment gives it a login and a password), never as the migration owner. Rows of `qa_webhook_deliveries` that are not yet routed to a project (`project_id` NULL) are visible to the owner only.

**Models** live in `pkg/lib/db/models`, one file per area, one struct per table, with `TableName()` and an explicit `column:` tag on every field.

- No struct has a `TenantID` field except the master tables listed in `models.MasterTables` (`qa_tenants` has none; `qa_projects`, `qa_audit`, `qa_api_keys` do). A reflection test enforces it.
- Nullable columns are pointers; money is `int64` micros; JSONB columns are `datatypes.JSON`.
- Columns with a non-zero database default (`'agent'`, `'{}'`, `now()`, `1`) are omitted from the INSERT when the Go value is zero, so the default applies. Boolean columns whose default is `true` have no Go default: the model writes the value it holds, so set them explicitly.
- Documented JSONB columns validate in `BeforeSave` through `pkg/util/jsonschema` before any SQL runs; the error names the table, column, schema and JSON pointer, never a value.

| Column | Schema |
|---|---|
| `qa_stage_results.output` | `stage-<stage>.json` (`stage-S01.json` for stage `S01`) |
| `qa_projects.settings` | `project-config.json` |
| `qa_skills.manifest` | `skill.json` |
| `qa_strategies.body` | `strategy.json` |
| `qa_custom_verifiers.manifest` | `verifier-manifest.json` |
| `qa_voice_scenarios.timeline` | `voice-scenario.json` |
| `qa_scout_runs.report` | `scout-report.json` |
| `qa_verdicts.payload` | `verdict.json` |
| `qa_test_step_sets.body` | `test-step-set.json` |
| `qa_code_briefs.body` | `code-brief.json` |
| `qa_tickets_local.payload` | `ticket.json` |

A required column (NOT NULL, no default) that is empty fails with `models.ErrJSONRequired`. Hooks run for `Create`, `Save` and struct based updates; a map based `Updates` skips them, so write validated columns from a struct.

## Interfaces

```go
d, err := db.Open(ctx, os.Getenv("DATABASE_URL"))      // pgx, pool from QA_DB_MAX_CONNS
reg.Register("db", d.Ping)                             // readiness check in cmd/qa-api/wire.go

err = d.WithTenant(ctx, claims, func(tx *gorm.DB) error {
    var runs []models.Run
    err := tx.Scopes(q.ByProject(projectID), q.Paginate(cursor, limit)).Find(&runs).Error
    page, next := q.Trim(runs, limit, func(r models.Run) string { return r.ID })
    ...
})
```

| Symbol | Purpose |
|---|---|
| `db.Open(ctx, url, opts...)` | Connects, applies pool limits, pings. GORM runs without its per-write transaction (`SkipDefaultTransaction`) and with `PrepareStmt`. The error never contains the URL. |
| `(*DB).WithTenant`, `(*DB).WithSystem` | The only ways to run queries. fn error rolls back; nil commits. |
| `(*DB).Ping(ctx)` | Signature of the `/readyz` check function in `cmd/qa-api`. |
| `(*DB).Gorm()`, `db.FromGorm(g)` | The raw handle (no tenant, so no rows as `forgeqa_app`), and a wrapper for an existing transaction. |
| `q.ByProject(id)`, `q.Paginate(cursor, limit)`, `q.Trim(rows, limit, idOf)` | Scopes and the keyset page helper. Ids are ULIDs, so id order is creation order. `limit` defaults to 50 and caps at 200. |
| `dbtest.New(t)` | Test harness, see below. |

The schema is never created from Go: tables come from `db/migrations` through `scripts/install-schema.sh`, and `scripts/forbidden.sh` fails on any automatic migration call.

## Data

57 models for the 57 tables created by `001_init.sql` to `004_full_pipeline.sql`; `qa_schema_migrations` belongs to the install script and has no model. Table contracts: `docs/technical/contracts/SCHEMA.md`, `SCHEMA-ADDENDUM.md`, `SCHEMA-ADDENDUM-2.md`. The RLS addendum is `SCHEMA-ADDENDUM-2.md` section "Row level security (005)".

## Config keys

| Key | Meaning |
|---|---|
| `DATABASE_URL` | Connection string; use the `forgeqa_app` role in services |
| `QA_DB_MAX_CONNS` | Pool size, default 10; a non-positive or non-numeric value fails `Open` with `db.ErrInvalidMaxConns` |
| `LOG_LEVEL=debug` | Logs every SQL statement through the context logger (service, module, req_id, tenant_id, project_id) with `$n` placeholders; bound values are never logged |

## Failure modes

| Symptom | Cause | What to do |
|---|---|---|
| A query returns no rows and no error | No tenant set (query outside `WithTenant`), or the row belongs to another tenant or sub-tenant | Run it inside `WithTenant`; check the claims |
| `new row violates row-level security policy` | Writing a row whose project is not visible to the session tenant | Correct the project id; this is the isolation working |
| Every tenant sees every row | The service connects as a superuser or `BYPASSRLS` role | Connect as `forgeqa_app`; `dbtest` asserts the test role is unprivileged |
| `db.ErrNoTenant` | Claims without `tenantId` | The token middleware should have rejected it with 401 |
| `models.ErrJSONRequired` / `stage-S01.json: /pointer: ...` | JSONB document missing or violating its schema | Fix the producer; nothing was written |

## Observability

Debug-level SQL logs carry `component=gorm`, `elapsed`, `rows` and the statement. Failed statements log at error level. `Ping` feeds `/readyz`.

## How to run

```bash
make compose-up && make schema                 # postgres with db/migrations 001 to 005 applied
go test ./pkg/lib/db/...                       # unit tests, no database needed
DATABASE_URL=postgres://forgeqa:forgeqa@localhost:5432/forgeqa?sslmode=disable \
  go test -tags integration ./pkg/lib/db/...   # isolation, RLS, WithSystem, pagination, JSON validation
```

The integration suite installs the migrations twice into a throwaway schema of `DATABASE_URL` (the P-006 `TestMain`), points `dbtest` at it, and drops the schema when it ends. In your own tests call `dbtest.New(t)`: it opens a transaction, seeds `fixtures/data/seed-projects.json` (tenants `t1`, `t2`; projects `p-hos`, `p-loom`, `p-other`) as the table owner, switches to `forgeqa_app`, and rolls everything back when the test ends. `e.WithTenant` and `e.WithSystem` run as savepoints inside it. `e.Admin(func(tx *gorm.DB){...})` runs a block as the owner, for arranging rows no tenant could create.
