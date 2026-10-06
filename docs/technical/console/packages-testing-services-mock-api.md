---
title: packages/testing and services/mock-api
ticket: U-019
audience: technical
related: [U-016, U-018, U-020, U-017, U-001]
updated: 2026-10-06
---
# packages/testing and services/mock-api

`@forge-qa/testing` holds the fixtures and MSW request handlers every console test uses. `@forge-qa/mock-api` serves the same handlers over HTTP on `:8787` for `pnpm --filter @forge-qa/console dev` and Playwright. Page tickets start before the real endpoints they call are merged, so they need realistic answers now. Both packages check what they send against `@forge-qa/contracts`: a fixture or a mock response that drifts from the contract fails a test and names the fixture and the field.

Neither package ships to users. `testing` may import `contracts` and `platform`; `mock-api` may import `contracts`, `platform` and `testing` (the boundary rules of `tooling/eslint/src/boundary-rules.json`).

## How it works

```mermaid
flowchart LR
  seed["fixtures/data/*.json<br/>(else FORGEQA/spec/fixtures)"] --> state["MockState<br/>seeded store, resettable"]
  builders["fixtures/*.ts<br/>builders per resource"] --> state
  state --> handlers["handlers/*.ts<br/>one group per resource"]
  handlers --> kit["kit.ts defineRoute<br/>auth, scope, scenario, contract check"]
  kit --> vitest["setupMsw()<br/>msw/node in Vitest"]
  kit --> hono["mock-api<br/>Hono + getResponse"]
  contracts["@forge-qa/contracts<br/>Zod schemas"] -. "validates every response" .-> kit
  contracts -. "validates every fixture" .-> registry["registry.ts<br/>validateFixtures"]
  state --> registry
```

### One request

```mermaid
sequenceDiagram
  participant C as console client
  participant K as defineRoute
  participant H as route handler
  participant S as MockState
  C->>K: GET /v1/runs/run-1 (Bearer, X-Forge-Project)
  K->>K: token known and not expired? (401)
  K->>K: header project reachable? role allowed? (404, 403)
  K->>K: ?scenario= 403, 500, empty, slow
  K->>H: Ctx (token, scope, input())
  H->>S: find run in scope or 404 "run not found"
  H-->>K: status and body
  K->>K: parse body with the contract schema
  K-->>C: JSON (or 500 mock_contract_violation)
```

### Seeds and state

`seed.ts` reads `tokens.json`, `seed-projects.json`, `run-pass.json`, `run-fail-not-queued.json` and `idor-run.json`. A file in `fixtures/data/` wins; one that is not seeded there yet comes from the frozen copy in `FORGEQA/spec/fixtures/` (read-only), the same rule `@forge-qa/contracts` uses for its tests. `loadSeed({ dir })` takes a directory that overrides single files; the AC-3 test uses it to edit `run-pass.json`.

The frozen `run-pass.json` has no stage rows, so `runPassRow()` adds one `ok` StageResult for each of the 13 pipeline stages. `run-fail-not-queued.json` loses its `queueMustBeAbsent` test flag when it becomes an API run, and gets stage rows that stop at a failed `S10`.

`createState()` builds a `Store` of plain rows from the seed: runs in every status, tickets, step sets, manual reviews and evidence, approvals, clarifications, skills, strategies, memory, inventory, library, datasets, voice scenarios, repo tree, ledger, audit, config and tenants. Every row has `id` and `projectId`. Projects `p-hos` and `p-loom` belong to tenant `t1`, `p-other` to `t2`, so isolation can be tested in both directions. `state.reset()` rebuilds the store, forgets idempotency keys and restarts generated ids (`run-new-1`). Handlers read `state.store` on every call, never a cached reference.

### Auth and project scope

Each route declares an access mode.

| Mode | Rule |
|---|---|
| `public` | No check (`/healthz`, `/readyz`, `/v1/version`). |
| `tenant` | A valid token. Lists the projects the token reaches. |
| `project` | A valid token and an `X-Forge-Project` header it reaches. List and create routes. |
| `by-id` | A valid token. The header is optional; when sent it must be reachable. Read-by-id routes. |
| `admin` | `tenant`, and the token holds `platform_admin`, `tenant_admin` or `project_admin`. |

- No bearer, an unknown token or `tok-expired`: 401 `{code: "unauthorized"}`. The token is never echoed.
- A token reaches its own `projectIds`; a token with none (`tok-t1-admin`) reaches every project of its tenant.
- A list for a project the token does not reach is 404 `project not found`. A by-id read of a row in another project, another tenant, or that does not exist is the same 404 with the resource message (`run not found`), whatever header was sent. This is the IDOR shape of `fixtures/data/idor-run.json`: 404 `{code: "not_found", message: "run not found"}`, never 403, never a field of the other project.
- A write by a token that only holds `viewer` is 403. A missing header on a `project` route is 400.

### Scenario switches

Any route accepts `?scenario=`. Auth and scope run first, so a scenario never hides a 401 or a 404.

| Value | Answer |
|---|---|
| `403` | 403 `{code: "forbidden"}` |
| `500` | 500 `{code: "internal"}` |
| `empty` | `{items: [], nextCursor: null}` on list routes; ignored on single reads |
| `slow` | waits `slowMs` (1500 ms by default; `MOCK_API_SLOW_MS` or `createState({ slowMs })`), then answers normally |
| anything else | 400 `bad_request` |

### Pagination

Every list is `{items, nextCursor}` with `?limit=` (1 to 500, default 50) and `?cursor=`. A cursor is an opaque URL-safe token (`CursorSchema` accepts it). A bad limit or a forged cursor is 400.

### Run events (SSE)

`GET /v1/runs/{id}/events` replays the bus events of a run, derived from its stage rows: `com.forgeqa.run.started`, one `com.forgeqa.stage.completed` per stage, then `com.forgeqa.run.finished` or `com.forgeqa.run.kicked_back`. Ids are `1, 2, 3, ...`. `Last-Event-ID` resumes after that id. A finished run closes the stream. A running run stays open and sends a `: heartbeat` comment every 15 s until the request aborts. `sseResponse(events, options)` in `sse.ts` is the helper behind it; it is exported for tests of other streams.

### Contract checks

- **Responses.** `defineRoute` parses every success body with the contract schema of its operation (`RunDetailSchema` for `GET /v1/runs/{id}`, `getRunsResponse`, `ManualItemSchema`, and so on). A mismatch returns 500 `mock_contract_violation` with the operation and every offending path, and appends it to `state.violations`. `setupMsw()` throws in `afterEach` when that list is not empty, so the test that caused it fails.
- **Request bodies.** `ctx.input(schema)` parses the JSON body with the contract body schema; a mismatch is 400 naming the path (`ticketRef: ...`). An empty body is `{}`.
- **Fixtures.** `fixtureEntries(state)` pairs every seed file and every seeded row with its schema; `validateFixtures()` returns `{fixture, path, message}` for each miss and `assertFixturesValid()` throws one error that lists them (`run-pass.json: overall: Invalid option ...`).
- **Untyped resources.** Many operations are `any` in OpenAPI today, so the contract only proves the envelope. Their rows must still carry `id` and the `projectId` of a seeded project. When the spec gains a schema, regeneration tightens the check with no change here.

### mock-api

`createApp()` builds a Hono app. Every request goes to `getResponse(handlers, request)` from `msw`, the function MSW itself uses, so Vitest and the HTTP server run the same handler array. (`@mswjs/http-middleware` is an Express middleware; this needs no second HTTP framework.) A request no handler mirrors is 501 `not_implemented`. In Vitest, `setupMsw()` fails the test instead (`onUnhandledFrame: "error"`).

CORS allows `http://localhost:3100` and `http://127.0.0.1:3100`, the methods and headers the console client sends (`Authorization`, `Content-Type`, `X-Forge-Project`, `Idempotency-Key`, `Last-Event-ID`, `traceparent`) and nothing else. `POST /__reset` needs no token and answers 204 after restoring the seed.

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| Subpath | `@forge-qa/testing/seed` | `loadSeed`, `seedPath`, `Seed` |
| Subpath | `@forge-qa/testing/state` | `createState`, `MockState`, `reset()`, `violations` |
| Subpath | `@forge-qa/testing/handlers/<resource>` | `runsHandlers(state)`, `manualHandlers(state)`, ... one per resource; `handlers/all` has `createHandlers(state)` |
| Subpath | `@forge-qa/testing/msw` | `setupMsw(options)` for Vitest; returns `{server, state}` |
| Subpath | `@forge-qa/testing/fixtures/<resource>` | builders (`buildRun`, `buildStageResults`, `buildManualItem`, ...) and seeds |
| Subpath | `@forge-qa/testing/registry` | `fixtureEntries`, `validateFixtures`, `assertFixturesValid`, `formatFixtureIssues` |
| Subpath | `@forge-qa/testing/sse` | `sseResponse`, `formatSseEvent`, `eventsAfter` |
| Subpath | `@forge-qa/testing/kit`, `/pagination`, `/failure` | `defineRoute`, `paginate`, `ApiFailure` |
| HTTP | `:8787` | the handlers; `POST /__reset` |
| Script | `pnpm --filter @forge-qa/mock-api dev` | `tsx watch src/server.ts` |

Routes mirrored today: health and version, projects, runs (list, start, read, events, stages, verdict, plan, resume, cancel), tickets, steps, the manual queue with evidence, the work queue, approvals, clarifications, skills, strategies and proposals, memory, inventory, library, datasets, voice scenarios and routes, repo tree and propose, ledger, monthly and changelog reports, audit, config and revisions, tenants. `test/routes.test.ts` fails when a handler has no sample request and when a sample has no handler.

## Data

Fixtures are plain JSON-shaped rows built in `src/fixtures/<resource>.ts`; each file exports `build<Thing>(overrides)` and `seed<Things>()`. Timestamps come from one fixed epoch (`at(minutes)`) so tests are stable. The shapes of untyped resources follow `fixtures/data/schemas/valid/*.json`. There is no production data and no real email address anywhere.

The seeded runs:

| Run | Project | Overall | Notes |
|---|---|---|---|
| `run-1` | `p-hos` | pass | `run-pass.json`, Q1 |
| `run-fail-1` | `p-hos` | fail | `run-fail-not-queued.json`, Q6: never in the manual queue, and starting a manual review for it is 409 |
| `run-risk-1`, `run-risk-2` | `p-hos` | risk | in the manual queue |
| `run-running-1` | `p-hos` | running | open event stream |
| `run-kicked-1` | `p-hos` | kicked_back | open clarification |
| `run-loom-1` | `p-loom` | pass | |
| `run-other-1` | `p-other` | pass | tenant `t2` |

## Configuration

| Key | Default | Scope | Secret |
|---|---|---|---|
| `MOCK_API_PORT` | `8787` | mock-api process | no |
| `MOCK_API_SLOW_MS` | `1500` | delay of `?scenario=slow` | no |
| `MOCK_API_CORS_ORIGINS` | `http://localhost:3100,http://127.0.0.1:3100` | comma-separated origins | no |

These are local development switches, not product config keys.

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| A fixture breaks its contract | `validateFixtures` lists it; the fixtures test fails | `run-pass.json: overall: Invalid option ...` |
| A handler builds a body that breaks its contract | 500 `mock_contract_violation`; `setupMsw()` fails the test | the operation id and every offending path |
| The spec changes | `@forge-qa/contracts` regenerates; fixtures and handlers fail where they drift | the fixture or operation and path |
| A page calls an endpoint no handler mirrors | Vitest: unhandled-request error. mock-api: 501 | `mock-api has no handler for GET /v1/...` |
| A seed file is missing or malformed | `loadSeed` throws | the file name and the directories searched, or the bad path |
| Port 8787 is taken | the server exits | `EADDRINUSE`; set `MOCK_API_PORT` |

## Observability

mock-api writes one line at start and nothing per request. It never logs a bearer token, a header, a body or an email address; an unknown token is answered without being repeated. Contract violations are kept in `state.violations` and returned in the 500 body, not logged.

## Run and test locally

```bash
pnpm install
pnpm --filter @forge-qa/testing --filter @forge-qa/mock-api test   # fixtures, handlers, scenarios, SSE, reset, HTTP
pnpm --filter @forge-qa/mock-api dev                               # http://127.0.0.1:8787
curl -H 'Authorization: Bearer tok-t1-qa' -H 'X-Forge-Project: p-hos' localhost:8787/v1/runs/run-1
curl -X POST localhost:8787/__reset
```

In a Vitest file:

```ts
import { setupMsw } from "@forge-qa/testing/msw";

const { state } = setupMsw();
// fetch("http://mock.test/v1/runs/run-1", ...) now answers from the seeded store
```

Add `@forge-qa/testing` as a `devDependency`. To add a route, add a `Route` to the resource's handler file with the contract `schema`, then a sample to `test/routes.test.ts`.
