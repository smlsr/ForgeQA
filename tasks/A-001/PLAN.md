---
ticket: A-001
prompt: Implement A-001
branch: warp/A-001-FQA-346
status: pr-open            # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T02:25
---
# A-001 — Projects, members, tenants, archive and audit API with tenancy enforcement

## Goal
qa-api serves `/v1/projects`, members, archive, `/v1/tenants` and `/v1/audit` with the tenant taken from the token, cross-tenant reads answered 404, membership from `qa_project_members`, and one audit row for every write written through `pkg/lib/audit`.

## Acceptance criteria → tests
| AC | Test names | Command | Status |
|---|---|---|---|
| AC-1 | `TestProjects_AC1_CreateReturns201AndClonesBasePackConfigAndAudit` (handler), `TestProjects_AC1_CreateSeedsSkillsEnvironmentRevision` (service) | `go test ./cmd/qa-api/... ./pkg/lib/projects/... -run AC1` | pass |
| AC-2 | `TestProjects_AC2_BodyTenantIsIgnored` | `go test ./cmd/qa-api/... -run AC2` | pass |
| AC-3 | `TestProjects_AC3_OtherTenantGets404WithoutNameOrKey`, `TestProjects_AC3_ListShowsOnlyOwnProjects` | `go test ./cmd/qa-api/... -run AC3` | pass |
| AC-4 | `TestProjects_AC4_AssertActiveRejectsArchived`, `TestProjects_AC4_ArchiveIsIdempotent`, `TestProjects_AC4_LastProjectAdminCannotBeRemoved` | `go test ./cmd/qa-api/... ./pkg/lib/projects/... -run AC4` | pass |
| AC-5 | `TestProjects_AC5_NonAdminCannotCreateProjectOrTenant`, `TestProjects_AC5_ViewerAuditShowsOnlyOwnProjects` | `go test ./cmd/qa-api/... -run AC5` | pass |
| AC-6 | all of the above plus 401/403/404/409/422 cases, membership filtering, base-pack clone, audit recording | `go test ./cmd/qa-api/... ./pkg/lib/projects/... ./pkg/lib/audit/...` | pass |

## Files (all inside my lock units or the append-only list)
- `pkg/lib/audit/` — `Record(ctx, action, payload)`, transactional insert, `List` query, middleware to carry the sink
- `pkg/lib/projects/` — `Service` (create/list/get/update/archive, members, tenants, accessible project ids), `AssertActive`, typed errors
- `cmd/qa-api/handlers/projects/` — thin Chi handlers and `Mount`
- `pkg/lib/auth/routes.go` — one rule line per route (append-only shared file)
- `cmd/qa-api/routes.go` — one `projects.Mount` line (append-only shared file); `cmd/qa-api/router.go` carries the `*db.DB` into `routeDeps` (see Decisions)
- `api/openapi/forge-qa.yaml` — full schemas for every path of this ticket (live contract); `packages/contracts` regenerated
- `docs/technical/api/projects-members-tenants-archive-audit.md`

## Steps
- [x] 1. Read ticket, middleware, db, models, fixtures, lessons
- [x] 2. `pkg/lib/audit` + tests — proves AC-1 (audit row), AC-5 (viewer filter), AC-6
- [x] 3. `pkg/lib/projects` + tests against dbtest — proves AC-1, AC-4, AC-6
- [x] 4. Handlers, route rules, `Mount` wiring + tests with fixture tokens — proves AC-1..AC-6
- [x] 5. OpenAPI schemas and regenerated contracts
- [x] 6. Technical page
- [x] Verify: every AC command, `make check`, self-review of the full diff
- [x] RESULT.json filled, PR opened

## Decisions
- **Route patterns use `{projectId}`.** `auth.Project` reads the path parameter by that name. OpenAPI keeps `{id}` for these paths (the merged spec already uses it and the stubs in `forge-qa-ext.yaml` use it); A-024 normalises parameter names. Source: P-008 page.
- **Role per route** (ticket silent; `auth/routes.go` comment says tenant_admin manages projects and members, project_admin changes project configuration): `POST /v1/projects` and `POST .../archive` tenant_admin; `PUT /v1/projects/{id}`, `POST`/`DELETE .../members` project_admin; reads viewer; `/v1/tenants` platform_admin. AC-5 requires `tok-t1-qa` to get 403 on `POST /v1/projects` and `POST /v1/tenants`.
- **"Member" means a `projectIds` entry in the token or a `qa_project_members` row for the subject**, the same rule `auth.Project` applies. Used for `GET /v1/projects` and for the viewer's audit filter.
- **`GET /v1/tenants` lists what row level security shows, which is the caller's own tenant.** `qa_tenants` is matched on `id = app.tenant_id` and the application role has no bypass, so no cross-tenant directory can be built inside this ticket. `POST /v1/tenants` runs under `WithTenant` for the new tenant id (the `WITH CHECK` then passes) and writes its `tenant.created` audit row into the new tenant's log with the creating platform_admin as actor.
- **The creator is not added as a member.** Spec silent; tenant_admin sees every project of the tenant anyway. A project starts with no members and a project_admin is added through `POST .../members`.
- **Base pack clone uses `qa.yaml skills.basePack` names** from the project's settings, falling back to `seed.DefaultBasePack`, because K-001 (`skills.Registry`) is not on main. Rows are `version 1.0.0, enabled, origin bundled`, the shape `seed-dev` writes.
- **Idempotency-Key on `POST /v1/projects`** cannot use `qa_idempotency_keys` (it has a foreign key to `qa_projects` and no project exists yet, and the migration is out of scope: `dataMigration: none`). The handler runs the existing `auth.Idempotency` middleware over an in-memory store scoped by `tenant:<id>`; a replay is served from memory within one process. A durable tenant-scoped store needs a table; recorded in openQuestions.
- **Audit writes join the write's transaction.** `audit.Record` uses the transaction carried by the context (`audit.WithTx`) when there is one, so the row commits or rolls back with the write; otherwise it hands the event to the sink on the context (`audit.WithSink`, `audit.Middleware`).
- **`cmd/qa-api/router.go` edit.** Mounting needs the database pool, which only `loadRouterOptions` holds. I add `DB *db.DB` to `routerOptions` and `routeDeps` (four lines) instead of opening a second pool. This is the only line outside the lock units and the append-only list.
- **`packages/contracts` regenerated** because the definition of done asks for it when OpenAPI changes and the drift test fails otherwise.

## Blockers
- `make check` stops at `docs-check`, whose MkDocs build needs Docker (not on this runner); `go run ./cmd/docs-check` passes and every other gate (fmt, vet, lint, test, forbidden) passed.
- `@forge-qa/ui` tests need the Playwright Chromium build, missing here; unrelated to this change.
- Left open (RESULT.json openQuestions): durable idempotency store, cross-tenant tenant list, typed `from`/`to` audit parameters, typed 201 body of `POST /v1/tenants`.

## Re-plans
<!-- none -->

## Verification
- `go test -count=1 -cover ./cmd/qa-api/... ./pkg/lib/projects/... ./pkg/lib/audit/...` ok; coverage projects 92.6%, audit 91.9%; same with `-race`. Log: `/opt/cursor/artifacts/a-001-verification.log`.
- Each AC command (`-run AC1` .. `AC5`) passes; full `go test ./...`, `go vet ./...`, `golangci-lint run ./...`, `gofmt -l`, `scripts/forbidden.sh` clean; `gitleaks dir` clean on touched directories.
- Mutation checks: removing the last-admin guard fails `TestProjects_AC4_LastProjectAdminCannotBeRemoved` (service and HTTP); giving every caller the tenant-wide audit view fails `TestProjects_AC5_ViewerAuditShowsOnlyOwnProjects`.
- Live run: qa-api built and run against Postgres as the unprivileged `forgeqa_app` role, real RLS: `/opt/cursor/artifacts/a-001-live-api.log` (201, body tenant ignored, 422, 409, 403, 404 without name, 401, archive, last_admin, viewer audit).
- Behaviour on `Main` for comparison: `GET/POST /v1/projects` were not mounted at all (404 `not_found`).
- Contracts: `pnpm --filter @forge-qa/contracts gen` changes only audit, projects, tenants and the manifest; `pnpm turbo run lint typecheck test` passes except `@forge-qa/ui` (no Chromium).

## Review
What changed: the A-001 API (handlers, service, audit, route rules, mount), OpenAPI schemas, regenerated contracts, technical page. Why: first real resource that proves the tenancy rules. Risks: `router.go` and `packages/contracts/src/generated` are outside the lock units (see Decisions); `POST /v1/tenants` writes its audit row into the new tenant's log. Follow-ups: A-002 calls `projects.AssertActive`; A-024 matches `{projectId}` with `{id}`; K-001 replaces `cloneBasePack`. Lessons: three files in `tasks/lessons/`.
