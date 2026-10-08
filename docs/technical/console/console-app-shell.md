---
title: Console app shell
ticket: U-001
audience: technical
related: [U-015, U-016, U-017, U-018, U-019, U-020, P-019]
updated: 2026-10-06
---
# Console app shell

`apps/web/console` (`@forge-qa/console`) is the single-page app every console screen lives in. This ticket builds what all screens share: the router, the providers, sign-in, the project switcher, the navigation and the page states. A page ticket adds a route file and a module; it does not touch the shell.

The app is Vite + React 19 with the React Compiler on, TanStack Router (file based) and TanStack Query. It imports `@forge-qa/platform` for the HTTP client and session, `@forge-qa/ui` for components and `@forge-qa/contracts` to parse every response.

## How it works

```mermaid
flowchart TD
  main["main.tsx"] --> cfg["readConfig(import.meta.env)"]
  main --> sess["createConsoleSession"]
  sess --> auth["auth (token, project)"]
  sess --> http["HTTP client"]
  sess --> qc["QueryClient"]
  main --> app["createApp: restore session, build router"]
  app --> prov["AppProviders: theme, portal container, http, auth, query, environment"]
  prov --> router["RouterProvider"]
  router --> root["__root: / redirects to /qa"]
  root --> qa["qa: signed in? else redirect to /qa/login"]
  root --> login["qa_.login: sign in"]
  qa --> shell["ConsoleLayout: projects, project, skills, counters"]
  shell --> page["page routes (other tickets) or Coming soon"]
```

### Session and caches

`createConsoleSession` wires three things so they cannot disagree: the auth core (`@forge-qa/platform/auth`, token kept in a closure, state in memory and `sessionStorage`), the HTTP client (reads the token and the selected project from the auth core on every call) and the `QueryClient`.

```mermaid
sequenceDiagram
  participant U as user
  participant L as login route
  participant A as auth core
  participant API as qa-api
  participant Q as QueryClient
  U->>L: bearer token or API key
  L->>API: GET /v1/projects (credential check)
  API-->>L: 200
  L->>A: setToken
  A-->>U: signed in, shell renders
  U->>A: selectProject(LOOM)
  A->>Q: remove other projects' entries, invalidate the rest
  API-->>A: any 401
  A->>Q: clear on sign-out
  A-->>U: login route
```

- **Project switch.** `selectProject` stores the id in the session (so a reload keeps it) and runs `resetForProjectSwitch`: entries whose key does not start with `tenant` or the new project id are removed, everything left is invalidated. Every later request carries `X-Forge-Project`.
- **Sign-out and 401.** The HTTP client calls `auth.handleUnauthorized()` on any 401. The auth core signs out, which clears the whole cache and the stored session. `ConsoleLayout` sees `signed-out` and moves to `/qa/login?redirect=<where you were>`.
- **First project.** After sign-in the shell selects the first project from `GET /v1/projects` when none is stored or the stored one is no longer listed. Nothing project-scoped renders before a project is selected.
- **API keys.** The OpenAPI files define no key-exchange endpoint, so the key is the bearer credential: it is accepted when `GET /v1/projects` answers 200 with it. A bearer token takes the same check.

### Routes owned by the shell

| File | Path | What it does |
|---|---|---|
| `routes/__root.tsx` | `/` | Redirects `/` to `/qa`. Root `notFoundComponent` shows `Coming soon · <path>`. |
| `routes/qa.tsx` | `/qa` | Layout. `beforeLoad` redirects to the login route when signed out. Renders `ConsoleLayout`. |
| `routes/qa_.login.tsx` | `/qa/login` | Sign in. Not nested in `qa`, so it renders without the shell. `?redirect=` accepts same-origin paths only. |

Any path without a route file shows `Coming soon · <path>`: inside the shell below `/qa`, alone elsewhere. That lets the nav list every screen before its page ticket merges. `/qa` itself shows it until the dashboard route exists.

`routeTree.gen.ts` is generated into `src/app/` (ignored by git). `e2e/tasks.mjs` generates it before `lint`, `typecheck`, `test` and `e2e`, and Vite generates it in dev and build.

### Shell, navigation and counters

`src/app/nav.ts` holds the nav of `FORGEQA/spec/SCREENS.md` in three groups (Work, Proof, System). An item with `requiresSkill` is listed only while the project has that skill enabled; today that is Voice with `twoway-voice-e2e`. The skills query is a normal query, so a mutation that enables the skill and invalidates `skillKeys.all(projectId)` shows Voice without a reload. (The Skills screen does this; it is built by its own ticket.)

The header holds the project switcher, an Approvals pill (shown when the count is above zero) and the account menu. The side nav pills for Approvals and Manual QA read `approvalsPending` and `manualPending` from `GET /v1/dashboard`. The body of that endpoint is untyped in OpenAPI until the dashboard ticket defines it, so the shell reads only those two optional numbers; a missing or failing response shows no pill.

### Page states

| State | Where it comes from | What shows |
|---|---|---|
| Loading | session restore, project list, project selection | skeleton rows with a status label |
| 401 | any response | session ends, login route |
| 403 | `ErrorView` | Forbidden: "Your role cannot do this." |
| Cross-project 404 | `ErrorView` | "Not found in this project" |
| Other error | `ErrorView` | the API's `message` and `code`, with Retry |
| No project | empty project list | "No project yet" |
| Unbuilt route | router not-found | `Coming soon · <path>` |

`ErrorView` (`src/app/error-view.tsx`) is what a page renders for a failed query. API hooks throw the `ApiError` of a failed result, and `defaultErrorComponent` turns anything thrown during render into the same view, so no screen needs its own error page.

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| HTTP | `GET /v1/projects` | project list and credential check; tenant scope, no project header needed |
| HTTP | `GET /v1/skills` | project scope; `twoway-voice-e2e` gates Voice |
| HTTP | `GET /v1/dashboard` | optional `approvalsPending`, `manualPending` for the pills |
| Module | `src/api/projects.ts`, `src/api/skills.ts` | `useProjects`, `useSkills`, key factories `projectKeys`, `skillKeys` |
| Module | `src/app/error-view.tsx` | `ErrorView` for pages |
| Module | `src/app/nav.ts` | `CONSOLE_NAV`, `buildNavGroups`, `currentNavId` |

Query keys start with the project id (`[projectId, "skills", "list"]`), or with `tenant` for data that outlives a project switch.

## Data

Browser storage holds one value: `sessionStorage["forge-qa.session"]` = `{ token, projectId, expiresAt }`, written by the platform web adapter. It ends with the tab. Nothing else is stored, and the token never enters React state: components read `useSession()`, which has no token.

## Configuration

| Key | Default | Scope | Secret |
|---|---|---|---|
| `VITE_API_BASE_URL` | dev: `http://localhost:8787`; build: same origin | build | no |
| `VITE_OTLP_URL` | unset (spans created, not exported) | build | no |
| `VITE_FIXTURE_TOKENS` | `1` shows the fixture picker in a non-dev build | build | no |

The dev server listens on `QA_CONSOLE_ADDR` (default `:3100`) and proxies `/otlp` to `http://localhost:4318`.

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| Token expired or revoked | any 401 signs out and clears caches | login route, `redirect` back to the page |
| Role cannot read the project list | shell shows Forbidden | "Forbidden" in place of the shell |
| API unreachable | one retry, then the error state | the client error message with Retry |
| `GET /v1/dashboard` fails | no pills, no retry | nav without counters |
| `sessionStorage` blocked | session kept in memory | sign-in lost on reload |
| Stored project no longer listed | first listed project is selected | switcher shows another project |

## Observability

- Spans: `http.client` per request with a `traceparent` header (`httpTelemetry()`), `page_view` per resolved route with the route template (never the concrete URL), and the event `console.project.switched` with `project_id`.
- Errors caught by the router are reported with `telemetry.error`, which redacts the message.
- Never logged or put in a span: bearer tokens, API keys, secret values, email.
- Export is off until `VITE_OTLP_URL` is set.

## Run and test locally

```bash
pnpm install
pnpm --filter @forge-qa/mock-api dev          # API on :8787
pnpm --filter @forge-qa/console dev           # console on :3100
pnpm --filter @forge-qa/console test lint typecheck
pnpm --filter @forge-qa/console e2e           # Playwright; starts mock-api and Vite itself
pnpm --filter @forge-qa/console docs:shots -- --only 00
```

Open `http://localhost:3100/qa`, choose a fixture token on the login page (`tok-t1-admin` sees HOS and LOOM) and switch projects.

Tests: Vitest with MSW handlers from `@forge-qa/testing` mount the whole app on a memory history (`src/app/test/harness.tsx`). `GET /v1/dashboard` has no mock handler yet, so tests and Playwright answer it themselves. Playwright (`e2e/smoke.spec.ts`) fails any test that logs a console error or throws.

`docs:shots` writes `docs/user/img/<id>-<slug>.png` at 1440 by 900 with a fixed clock; `--check` exits 1 when a committed shot differs from a fresh capture. A route still showing "Coming soon" is skipped with a notice. Add a screen's URL to `e2e/shot-routes.ts`.
