---
ticket: U-017
prompt: IMPLEMENT U-017
branch: warp/U-017-FQA-283
status: building
updated: 2026-10-06T20:20
---
# U-017 — Console api layer: TanStack Query queries, mutations, keys per resource

## Goal
Every console-facing resource in `api/openapi` has one file `apps/web/console/src/api/<resource>.ts` that exports a project-scoped key factory, `queryOptions` builders, hooks, and mutation hooks with explicit invalidation lists, all parsed with `@forge-qa/contracts`.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `it("AC-1 stage.completed S04 updates runsKeys.stages in place without a refetch")` in `src/api/runs.test.tsx` | `pnpm --filter @forge-qa/console test -- api` | todo |
| AC-2 | `it("AC-2 submit-review invalidates inbox, review and dashboard summary")` in `src/api/manual.test.tsx` | same | todo |
| AC-3 | `it("AC-3 a response that breaks its schema ends in a ContractError and reports telemetry once")` in `src/api/dashboard.test.tsx` | same | todo |
| AC-4 | `it("AC-4 every key starts with the project id")` in every `src/api/<resource>.test.tsx` | same | todo |
| AC-5 | one test file per api file: query, mutation, invalidation (and SSE for runs) against `@forge-qa/testing` handlers | same | todo |

## Files
- `apps/web/console/src/api/<resource>.ts` x 32 (the ticket lock list). `dashboard.ts` also holds the shared plumbing (see Decisions).
- `apps/web/console/src/api/<resource>.test.tsx` and `apps/web/console/src/api/test/harness.tsx` — the tests the ticket requires.
- `apps/web/console/package.json`, `pnpm-lock.yaml` — dependencies (`catalog:` / workspace only).
- `tasks/U-017/`, `docs/technical/console/console-api-layer.md`.

## Steps
- [x] 1. Read ticket, platform / contracts / testing packages, handlers.
- [ ] 2. Plumbing in `dashboard.ts`: Scope, useScope, fetchContract, getQuery, pagedQuery, useApiMutation, ContractFailure + telemetry.
- [ ] 3. Test harness (jsdom, MSW, QueryClient, AuthProvider, HttpClientProvider).
- [ ] 4. runs.ts (+ SSE), manual.ts with their AC tests.
- [ ] 5. The other 29 resource files with one test file each.
- [ ] 6. Docs page.
- [ ] 7. Verify: `pnpm --filter @forge-qa/console test lint typecheck`, `make check` where possible, self-review.
- [ ] RESULT.json filled, PR opened.

## Decisions
- **Project in keys.** The ticket writes `runsKeys.stages('run-1')`. A pure factory cannot know the project, and a module singleton for it is forbidden, so the project id is the first argument of every factory (`runsKeys.stages(project, 'run-1')`) and hooks read it from `useSession()`. Keys are `[projectId, resource, ...]`.
- **Shared plumbing lives in `dashboard.ts`.** The lock list names 32 files and no shared one, yet every file needs the same Scope, contract parse, telemetry and mutation helper. Duplicating them 32 times would be worse than one owner file. `dashboard.ts` imports no other api file; every other file imports it. If the lock list may grow, move the plumbing to `src/api/core.ts` (mechanical change).
- **Tests are colocated** (`src/api/<resource>.test.tsx`, harness in `src/api/test/`) so the existing tsconfig and eslint globs cover them; the boundary rule lets `**/test/**` and `*.test.*` import `@forge-qa/testing`.
- **ContractError.** Responses go through the HTTP client with a pass-through parser and are then parsed with `@forge-qa/contracts/parse`; a mismatch throws the `ContractError` (plus `method` and `path`) and calls `telemetry.error` once. Contract failures are never retried.
- **Idempotency-Key.** The OpenAPI files do not name it per operation; CURSOR_PREAMBLE says every POST that creates a run, queue item or proposal accepts it. Every create POST sends `idempotencyKey: true`.
- **Endpoints the contracts do not have** (repo file, blame, PRs, search; reports trends; binary downloads such as bundle files, exports, artifacts, dataset download) get no hook. Binary routes get a `...Path()` helper. Recorded in RESULT.json openQuestions.
- **Run SSE** updates caches in place with `setQueryData` and never invalidates for `stage.completed`.

## Blockers
None.

## Re-plans

## Verification

## Review
