---
ticket: U-017
prompt: IMPLEMENT U-017
branch: warp/U-017-FQA-283
status: pr-open
updated: 2026-10-06T20:35
---
# U-017 — Console api layer: TanStack Query queries, mutations, keys per resource

## Goal
Every console-facing resource in `api/openapi` has one file `apps/web/console/src/api/<resource>.ts` that exports a project-scoped key factory, `queryOptions` builders, hooks, and mutation hooks with explicit invalidation lists, all parsed with `@forge-qa/contracts`.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `it("AC-1 stage.completed S04 updates runsKeys.stages in place without a refetch")` in `src/api/runs.test.tsx` | `pnpm --filter @forge-qa/console test -- api` | pass |
| AC-2 | `it("AC-2 submit-review invalidates inbox, review and dashboard summary")` in `src/api/manual.test.tsx` | same | pass |
| AC-3 | `it("AC-3 a response that breaks its schema ends in a ContractError and reports telemetry once")` in `src/api/dashboard.test.tsx` | same | pass |
| AC-4 | `it("AC-4 every key starts with the project id")` in every `src/api/<resource>.test.tsx` | same | pass |
| AC-5 | one test file per api file: query, mutation, invalidation (and SSE for runs) against `@forge-qa/testing` handlers | same | pass |

## Files
- `apps/web/console/src/api/<resource>.ts` x 32 (the ticket lock list). `dashboard.ts` also holds the shared plumbing (see Decisions).
- `apps/web/console/src/api/<resource>.test.tsx` and `apps/web/console/src/api/test/harness.tsx` — the tests the ticket requires.
- `apps/web/console/package.json`, `pnpm-lock.yaml` — dependencies (`catalog:` / workspace only).
- `tasks/U-017/`, `docs/technical/console/console-api-layer.md`.

## Steps
- [x] 1. Read ticket, platform / contracts / testing packages, handlers.
- [x] 2. Plumbing in `dashboard.ts`: Scope, useScope, fetchContract, getQuery, pagedQuery, useApiMutation, ContractFailure + telemetry.
- [x] 3. Test harness (jsdom, MSW, QueryClient, AuthProvider, HttpClientProvider).
- [x] 4. runs.ts (+ SSE), manual.ts with their AC tests.
- [x] 5. The other 29 resource files with one test file each.
- [x] 6. Docs page.
- [x] 7. Verify: `pnpm --filter @forge-qa/console test lint typecheck`, `make check` where possible, self-review.
- [x] RESULT.json filled, PR opened.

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
- `pnpm --filter @forge-qa/console test -- api`: 32 files, 192 tests passed.
- `pnpm turbo run lint typecheck test`: 33 tasks successful (Node 22.22.2).
- `node scripts/check-boundaries.mjs`: no violations. `go run ./cmd/docs-check`: ok. `pnpm install --frozen-lockfile`: ok.
- The Go half of `make check` is untouched by this ticket (no Go file changed).
- AC-1 caught a real race while writing it: an event that arrives before the first stage fetch finished was applied to nothing; the handler now refetches once in that case (lesson written).

## Review
Changed: 32 api files, 32 test files, a test harness, the console dependencies, the technical page. Risks: the plumbing sits in `dashboard.ts` (see Decisions); list filters are loosely typed (`Query`) because most list parameters are not in the contracts. Follow-ups: multipart upload on the platform client (U-003), raw-body GET for downloads. Lesson: `tasks/lessons/console--U-017--generated-list-schemas-drop-nextcursor.md`.
