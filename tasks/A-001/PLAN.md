---
ticket: A-001
prompt: Implement A-001
branch: warp/A-001-FQA-346
status: pr-open           # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T14:20
---
# A-001 — Projects, members, tenants, archive and audit API with tenancy enforcement

## Goal
`POST/GET/PUT /v1/projects`, archive, members, tenants and audit exist behind the auth chain with the tenancy rules proven on the first real resource: tenant from the token, body tenant ignored, cross-tenant read is a 404 that names nothing, membership from a table, an audit row for every write.

## Acceptance criteria -> tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestProjects_AC1_CreateReturns201AndClonesPackConfigAndAudit`, `TestProjects_AC1_SettingsBasePackOverridesTheDefault`, `TestProjects_AC1_DBCreateWritesProjectPackRevisionAndAudit` (+ DB through the chain) | `go test ./cmd/qa-api/handlers/projects ./pkg/lib/projects -run AC1` (add `-tags integration` for the DB ones) | pass |
| AC-2 | `TestProjects_AC2_BodyTenantIsIgnored`, `TestProjects_AC2_DBTenantComesFromTheClaims`, `TestProjects_AC2_DBBodyTenantIsIgnored` | `go test ./cmd/qa-api/handlers/projects ./pkg/lib/projects -run AC2` | pass |
| AC-3 | `TestProjects_AC3_OtherTenantProjectIs404AndListIsFiltered`, `..._SameTenantNonMemberIs403`, `..._MembershipFromTheTableGrantsListAndRead`, `..._DBOtherTenantIs404AndListIsFiltered` | `go test ./cmd/qa-api/handlers/projects ./pkg/lib/projects -run AC3` | pass |
| AC-4 | `TestProjects_AC4_AssertActiveRefusesAnArchivedProject`, `..._ArchiveRefusesNewRunsAndIsIdempotent`, `..._LastProjectAdminCannotBeRemoved`, `..._DBArchiveAndLastAdmin` | `go test ./cmd/qa-api/handlers/projects ./pkg/lib/projects -run AC4` | pass |
| AC-5 | `TestProjects_AC5_NonAdminCannotCreateProjectsOrTenants`, `..._AuditIsScopedToTheCallersProjects`, `..._DBViewerAuditIsScopedToTheirProjects` | `go test ./cmd/qa-api/handlers/projects ./pkg/lib/projects -run AC5` | pass |
| AC-6 | `TestProjects_AC6_StatusMatrix` (401/403/404/409/422), `..._UpdateWritesSettingsRevisionAndAudit`, `..._IdempotencyKeyReplaysTheCreate`, `..._DBStatusMatrix`, `TestAudit_AC*` | `go test ./cmd/qa-api/... ./pkg/lib/projects/... ./pkg/lib/audit/...` and the same with `-tags integration` | pass |

## Files (inside the locks unless listed under Decisions)
- `cmd/qa-api/handlers/projects/` — HTTP handlers and tests
- `pkg/lib/projects/` — service, Store, MemoryStore (also an `auth.Directory`), DBStore
- `pkg/lib/audit/` — `Record`, `NewEntry`, `InsertTx`, `ListTx`, `DBLog`, `MemoryLog`
- `docs/technical/api/projects-members-tenants-archive-audit.md`, `tasks/A-001/`
- Append-only shared: `cmd/qa-api/routes.go`, `pkg/lib/auth/routes.go`, `api/openapi/forge-qa.yaml`

## Steps
- [x] 1. Read ticket, auth chain, db package, models, fixtures
- [x] 2. `pkg/lib/audit`
- [x] 3. `pkg/lib/projects` (service, memory store, Postgres store)
- [x] 4. Handlers, route rules, `routeDeps.Projects` seam
- [x] 5. Unit tests (memory store) and integration tests (`dbtest`)
- [x] 6. OpenAPI, regenerate `packages/contracts`, keep console tests green
- [x] 7. Technical page
- [x] 8. Verify: AC commands, `make fmt-check vet lint test forbidden`, docs-check, turbo
- [x] 9. RESULT.json, PR

## Decisions
- **Tenancy stays in the database.** `Service` runs each request in one `db.WithTenant` transaction through a `Store`; `MemoryStore` copies the same boundary for unit tests and a dev run without a database. DB tests are behind the `integration` tag like every other DB suite of the repo (CI has no tag).
- **Rules.** Create and archive: `tenant_admin`; update, member writes: `project_admin`; reads: any role; tenants: `platform_admin`; audit: any role, scoped in the service. `{projectId}` is the path parameter because `auth.Project` reads it; OpenAPI keeps `{id}` so the merged contract has one entry per resource.
- **Creator becomes `project_admin` member** of a project they create, so "last project_admin" always has someone to protect.
- **Idempotency of POST /v1/projects.** `auth.Idempotency` is scoped by project and does nothing outside one, so the service replays a create itself, using the `Idempotency-Key` stored in the `project.created` audit payload (same key, actor and name returns the project with `Idempotent-Replayed: true`).
- **Base pack.** `seed.DefaultBasePack` (SKILLS.md) when the settings name no `skills.basePack`, version `1.0.0`, origin `bundled`, until K-001's registry lands.
- **Tenants under RLS.** `qa_tenants` accepts an insert only for the session's tenant, so create opens its transaction under the new tenant id. A tenant scoped list shows the caller's own tenant only.
- **Out-of-lock edits forced by the contract (precedent: P-008):** regenerated `packages/contracts/src/generated/{audit,manifest,projects,tenants}`; `packages/contracts/test/imports.test.ts` (scan treated the `from` query parameter as an import); `packages/testing/src/fixtures/{audit,projects,store}.ts` and `apps/web/console/src/api/tenants.test.tsx` (mock rows now match the documented tenant and audit shapes).

## Blockers
- **Wiring in `cmd/qa-api/router.go` is outside the locks.** The routes mount only when `routeDeps.Projects` is set. The router ticket owner (or a follow-up with the lock widened) must add `Projects *projects.Service` to `routerOptions`, pass it into `routeDeps`, and build it in `loadRouterOptions`: `projects.NewService(projects.NewDBStore(pool))` with a database, or a `projects.MemoryStore` (loaded with `LoadSeed(seedFile)`, also used as the `auth.Directory`) in dev; plus `audit.SetDefault(audit.NewDBLog(pool))` for handlers that call `audit.Record`.
- `GET /v1/tenants` lists the caller's own tenant only: a platform wide list needs a platform scoped read (a policy or a system role) which the schema does not have and the ticket says `dataMigration: none`.
- `K-001` `skills.Registry` is not on main: the base pack comes from names, as the ticket allows.
- `pkg/lib/auth` integration tests need `006_idempotency.sql` applied to the local database; unrelated to this ticket.

## Verification
- `go test ./cmd/qa-api/... ./pkg/lib/projects/... ./pkg/lib/audit/... -race -count=1`: ok.
- `go test -tags integration ./cmd/qa-api/... ./pkg/lib/projects/... ./pkg/lib/audit/... -count=1` on the compose Postgres with 001-005 applied: ok.
- `make fmt-check vet forbidden`, `make test` (every package): ok. `golangci-lint run` over the touched packages (with and without `integration`): clean.
- `go run ./cmd/docs-check`: ok.
- `pnpm --filter @forge-qa/contracts run gen`, then `pnpm turbo run lint typecheck test`: 33 of 33 tasks successful (Node 22.22.2).

## Review
Handlers are thin and every refusal is an `*httpx.Error`. Risks: the unmounted-until-wired seam (Blockers), and the audit idempotency lookup reads one audit row per replayed create. Lessons written: `console--A-001--contracts-import-scan-matches-a-from-parameter`, `console--A-001--tightening-a-contract-breaks-shared-mock-fixtures`.
