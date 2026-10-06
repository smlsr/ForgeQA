from common import *

TICKETS = []
A = TICKETS.append
CON = ["apps/web/console"]
BROWSERS = ["last 2 Chrome", "last 2 Edge", "last 2 Firefox", "last 2 Safari"]
A11Y = "WCAG 2.2 AA: every control labelled, focus visible, keyboard reachable, no colour-only meaning, live regions for async status, contrast ≥ 4.5:1 on brand tokens."
UI_ENV = {"name": "local-compose", "testData": "Console runs against qa-api with spec/fixtures/tokens.json (tok-t1-*) and seeded fixtures (P-014); component tests use JSON fixtures generated from the OpenAPI examples. No production data."}


def UI(screens, routes, states, baseline):
    return {"screens": screens, "routes": routes, "designLink": "ui/screens-and-outputs.html", "states": states, "accessibility": A11Y, "browsers": BROWSERS, "visualBaseline": baseline}


def UA(n, kind, text):
    return ac(n, kind, text)


FE_LINKS = [FRONTEND, FE_ARCH, SCREENS]
FE_VENDORS = ["pnpm", "Turborepo", "Vite", "React 19", "TanStack Router", "TanStack Query", "TanStack Form", "Zod", "Zustand", "Base UI", "shadcn", "Tailwind v4", "Vitest", "MSW", "Playwright"]

A(T("U-020", "Front-end workspace: pnpm catalogs, Turborepo, tooling presets, boundary lint", "ui", ["console"],
  why="Every front-end ticket after this one installs packages, builds, lints and tests through the same workspace. If the workspace, version catalog, task pipeline and import-boundary rules are not fixed first, six agents working on console packages in parallel will each pick their own versions and configs, phantom dependencies will creep in, and the dependency rules in the architecture will be unenforced from day one.",
  what="Create the front-end workspace at the repo root (outside FORGEQA/) exactly as spec/FRONTEND.md §2: `package.json` (private, `packageManager` pinned pnpm, scripts `build lint typecheck test e2e gen` → `turbo run …`), `pnpm-workspace.yaml` with packages `apps/web/*`, `packages/*`, `services/*`, `tooling/*` and a `catalog:` declaring every third-party version once (React 19, react-dom, @tanstack/react-router + router-plugin, @tanstack/react-query, @tanstack/react-form, @tanstack/react-table, zod, zustand, @base-ui-components/react, tailwindcss v4, recharts, monaco-editor, vite, @vitejs/plugin-react, babel-plugin-react-compiler, typescript, vitest, @testing-library/react, msw, @playwright/test, eslint, eslint-plugin-boundaries, @opentelemetry/api + sdk-trace-web + exporter-trace-otlp-http), `.npmrc` equivalent settings inside `pnpm-workspace.yaml` (strict peer deps, no hoisting of undeclared deps), `turbo.json` (tasks build/lint/typecheck/test/e2e/gen with correct `dependsOn` and outputs, local cache; remote cache opt-in via env). `tooling/`: `tsconfig` (base strict, `react-library`, `vite-app` presets), `eslint` (flat config; eslint-plugin-boundaries encoding the rules in FRONTEND.md §4 for element types app, api, features, ui, contracts, platform, testing; no default-export barrels; React hooks rules), `tailwind` preset package (consumes tokens from `@forge-qa/ui/tokens`), `vite` preset (React plugin with React Compiler on, TanStack Router plugin option, env handling, OTLP proxy for dev). Add `scripts/check-boundaries.mjs` that verifies package.json dependency graphs obey the same rules (the second check). Scaffold the console package so later tickets can work in parallel: `apps/web/console/package.json` (@forge-qa/console, dependencies as `\"catalog:\"`), `vite.config.ts` on the vite preset, `index.html`, `tsconfig.json`, and a placeholder `src/main.tsx` that U-001 replaces. Wire `make check` to run `pnpm turbo run lint typecheck test` when `package.json` exists.",
  acs=[
    ac(1, "happy", "Given a clean checkout, when `pnpm install --frozen-lockfile && pnpm turbo run build lint typecheck test` runs at the repo root, then it succeeds on the empty workspace (tooling packages build, zero lint errors) and a second run is fully cached (turbo reports all tasks as cache hits)."),
    ac(2, "negative", "Given a fixture package of type `ui` that imports from `@forge-qa/contracts`, when `pnpm turbo run lint` runs, then eslint-plugin-boundaries fails naming the file and the rule `ui → platform only`; given the same edge declared in package.json, then `node scripts/check-boundaries.mjs` fails."),
    ac(3, "edge", "Given a package that declares `\"zod\": \"^3.22.0\"` directly instead of `\"catalog:\"`, when the catalog check runs in lint, then it fails with 'declare third-party versions in pnpm-workspace.yaml catalog'."),
    ac(4, "happy", "Given `pnpm turbo run test` (pnpm test) and `make check`, when run, then the boundary fixtures, catalog check and preset smoke tests pass and make check includes the front-end tasks."),
  ],
  services=["package.json", "pnpm-workspace.yaml", "turbo.json", "tooling", "scripts/check-boundaries.mjs", "apps/web/console/package.json", "apps/web/console/vite.config.ts", "apps/web/console/index.html", "apps/web/console/tsconfig.json"],
  apiContract="none", vendors=FE_VENDORS,
  notes_impl="Keep the React Compiler babel plugin in the vite preset so every app and a future WXT extension share it. Remote Turborepo cache is optional (TURBO_TOKEN/TURBO_TEAM env); CI must pass without it. Do not create packages/api or packages/features (FRONTEND.md §2).",
  environment=UI_ENV, noScreen=True, blockedBy=["P-001"], labels=["wave:1"], priority="Highest", links=FE_LINKS,
))

A(T("U-016", "packages/contracts: Zod schemas generated from spec/openapi, drift check", "ui", ["console"],
  why="The console must parse every API response at the HTTP boundary so a server change fails loudly in one place instead of as a blank screen deep in a page. FORGE-QA already has an OpenAPI specification, so the architecture's rule applies: generate the Zod contracts from it, keep them in one package, and fail CI when the spec and the schemas drift.",
  what="Create `packages/contracts` (`@forge-qa/contracts`): a `gen` task that reads spec/openapi/forge-qa.yaml, forge-qa-console.yaml, forge-qa-manual.yaml and forge-qa-ext.yaml (merged in the same order A-024 merges them) and generates Zod schemas + inferred TypeScript types per resource with a pinned generator (orval in zod mode; record the choice in RESULT.json), output checked in under `src/generated/<resource>.ts`; hand-written `src/refine/` for the few refinements the spec cannot express (e.g. cursor format, micros as bigint-safe numbers), applied on top of generated schemas without editing them; subpath exports per resource (`@forge-qa/contracts/runs`, `/tickets`, `/manual`, `/voice` …) plus `@forge-qa/contracts/errors` (the error body) and `/pagination`; `parse(schema, data)` returning `Result<T, ContractError>` from `@forge-qa/platform/result`; a drift test that regenerates into a temp dir and diffs against `src/generated` (CI fails on drift); a coverage test asserting every console-facing OpenAPI path has a request/response schema export. Depends only on `@forge-qa/platform` (result, utils).",
  acs=[
    ac(1, "happy", "Given the run-pass fixture JSON from spec/fixtures, when parsed with `RunDetailSchema` from `@forge-qa/contracts/runs`, then it returns ok with typed fields (overall 'pass', stages length 13)."),
    ac(2, "negative", "Given a response missing `overall`, when parsed, then `parse` returns an error listing the path `overall` and never throws."),
    ac(3, "edge", "Given a new field added to forge-qa-console.yaml without running `pnpm turbo run gen`, when the drift test runs, then it fails naming the changed file; after regeneration it passes."),
    ac(4, "happy", "Given `pnpm --filter @forge-qa/contracts test` (pnpm test), when run, then parse, drift and path-coverage tests pass and lint confirms the package imports only @forge-qa/platform."),
  ],
  services=["packages/contracts"], apiContract="consumes spec/openapi/*.yaml (no runtime API)", vendors=["orval", "zod"],
  environment=UI_ENV, noScreen=True, blockedBy=["U-020", "U-018"], labels=["wave:2"], priority="Highest", links=FE_LINKS + [OPENAPI_CORE, OPENAPI_CONSOLE],
))

A(T("U-018", "packages/platform: HTTP client, auth core + adapters, SSE, telemetry, result", "ui", ["console"],
  why="Every screen talks to the API, streams run events and reports errors. Putting transport, auth, SSE and telemetry behind one small platform package keeps pages simple, keeps vendor SDKs out of app code, and makes the same code usable later from a Chrome extension worker, which the architecture requires.",
  what="Create `packages/platform` (`@forge-qa/platform`, depends on nothing internal) with subpath exports: `result` (`Result<T,E>`, `ok`, `err`, helpers); `utils` (formatters for USD micros, durations, dates; `assertNever`); `http` (createHttpClient({fetch, baseUrl, getToken, getProject, telemetry}) — injected fetch and token provider; adds `Authorization: Bearer`, `X-Forge-Project`, `Idempotency-Key` helper for POST, `traceparent` from telemetry; cursor pagination helper; parses the JSON body with a caller-supplied schema and returns `Result<T, ApiError>` mapping 401/403/404/409/422/429/5xx to typed errors; retries only idempotent GETs on 502/503/504 with backoff); `auth` (core: token lifecycle, 401 → `onUnauthorized`, API-key login exchange, sign-out clearing caches via a hook; adapters: `webSessionAdapter` (memory + sessionStorage) and an `extensionStorageAdapter` interface stub for later); `sse` (EventSource wrapper with Last-Event-ID resume, heartbeat timeout 45 s → stale, reconnect backoff, typed event parsing via schema); `telemetry` (OpenTelemetry web wrapper: `init({serviceName:'forge-qa-console', otlpUrl})`, `span`, `event`, `error`, page-view helper; the ONLY place @opentelemetry/* is imported); `flags` (read flags from `/v1/config` payload or env; typed getters). No React imports in platform except the `react` subpath: `HttpClientProvider` + `useHttp()` (so API hooks get the client from context, not from an app file), `useSSE`, and `AuthProvider` + `useSession()`.",
  acs=[
    ac(1, "happy", "Given a mocked fetch and token provider, when `client.get('/v1/runs/r1', RunSchema)` is called with project p-hos, then the request carries Bearer, X-Forge-Project=p-hos and a traceparent header, and the parsed body is returned as ok."),
    ac(2, "negative", "Given the server returns 401, when any request runs, then `onUnauthorized` fires once, the result is err(Unauthorized) and no exception escapes; a 404 maps to err(NotFound) with the request path."),
    ac(3, "edge", "Given an SSE stream that drops after event id 41, when it reconnects, then it sends Last-Event-ID: 41 and emits status 'reconnecting' then 'open'; with no heartbeat for 45 s it emits 'stale'."),
    ac(4, "negative", "Given a source file outside packages/platform/telemetry that imports @opentelemetry/api, when lint runs, then it fails with 'import telemetry through @forge-qa/platform/telemetry'."),
    ac(5, "happy", "Given `pnpm --filter @forge-qa/platform test` (pnpm test), when run, then http, auth, sse, telemetry, flags and result tests pass with zero internal imports."),
  ],
  services=["packages/platform"], apiContract="client for every /v1/* path; no server change", vendors=["@opentelemetry/api", "@opentelemetry/sdk-trace-web"],
  environment=UI_ENV, noScreen=True, blockedBy=["U-020"], labels=["wave:2"], priority="Highest", links=FE_LINKS + [UNPACK, OTEL],
))

A(T("U-015", "packages/ui: tokens, vendored shadcn on Base UI, Tailwind v4 preset, patterns", "ui", ["console"],
  why="All 32 screens share one visual language: brand tokens, accessible primitives and a small set of patterns (tables, evidence viewers, editors, status chips). Owning them once in packages/ui lets fifteen page tickets build in parallel without copying components, keeps accessibility and theming consistent, and lets the Forge Console mount and any later extension render the same components.",
  what="Create `packages/ui` (`@forge-qa/ui`, depends only on `@forge-qa/platform` for tokens/utils): `tokens` (CSS variables + TS export for brand ink #182A2E, paper #F7FAFA, teal #0B6E6E, ground #0E1719, mint #43B3AD, line #D5DEDE, fail #8B2E2E, risk #9A6212, light + dark, IBM Plex Sans/Mono), consumed by the Tailwind v4 preset in tooling; `primitives`: shadcn components vendored on Base UI (button, input, select, checkbox, radio, switch, dialog, drawer, popover, tooltip, menu, tabs, toast, badge, card, table, skeleton, separator, scroll-area) with a `PortalContainerProvider` so dialogs/menus/tooltips mount into a supplied container (shadow-root safe); `patterns`: AppShell, SideNav, ProjectSwitcher (props only), PageHeader, DataTable (TanStack Table + CSV export callback prop), StatusChip (pass/fail/risk/kicked_back/awaiting/untested), StageTimeline, AcMatrix, EvidenceViewer (junit tree, video with WebVTT chapters, log excerpt, transcript two-column), JsonView, Markdown (sanitized), CodeEditor/DiffEditor (Monaco, lazy), Chart (Recharts), CostBar, Countdown, EmptyState/ErrorState/Forbidden/Loading; `forms`: TanStack Form field bindings with Zod validators (text, select, multi, yaml, secret-write-only). All user-facing text is passed as props (i18n-ready). A gallery (`pnpm --filter @forge-qa/ui gallery`, Vite dev page) renders every component with fixtures; Playwright screenshot baselines of the gallery under `packages/ui/tests/visual`; axe checks per component. Vendored components carry a header comment with the upstream shadcn version; updates are reviewed PRs.",
  acs=[
    ac(1, "happy", "Given every exported primitive and pattern, when the axe test renders its fixture in light and dark themes, then zero serious or critical violations are reported."),
    ac(2, "edge", "Given a Dialog rendered inside a shadow root with PortalContainerProvider pointing at that root, when opened, then its content mounts inside the shadow root and focus is trapped there, not in document.body."),
    ac(3, "negative", "Given a change to StatusChip colours, when the Playwright visual test runs against the gallery, then it fails with a diff until the baseline is updated with the documented command."),
    ac(4, "edge", "Given the EvidenceViewer with a junit fixture with nested suites and one failure and a WebVTT chapters fixture, when rendered, then the tree shows statuses with the failure expandable and selecting a chapter seeks the video."),
    ac(5, "happy", "Given `pnpm --filter @forge-qa/ui test lint typecheck` (pnpm test), when run, then component, a11y, portal and visual tests pass and lint confirms ui imports nothing but @forge-qa/platform."),
  ],
  services=["packages/ui"], apiContract="none (props only; no transport, contracts or auth)",
  ui=UI(["Component gallery"], ["gallery (packages/ui dev page)"], ["all component states via fixtures", "light", "dark"], "packages/ui/tests/visual baselines; brand from ui/screens/*.png"),
  vendors=["shadcn", "Base UI", "Tailwind v4", "TanStack Table", "Recharts", "Monaco", "axe-core"],
  environment=UI_ENV, blockedBy=["U-020"], labels=["wave:2"], priority="Highest", links=FE_LINKS,
))

A(T("U-019", "packages/testing + services/mock-api: MSW handlers, fixtures, local API", "ui", ["console"],
  why="Page tickets start before the real API endpoints they call are merged. They need realistic, contract-valid responses in unit tests and a local API for development and Playwright, and both must fail when they drift from the contracts, or the console will pass its tests against data the server never sends.",
  what="Create `packages/testing` (`@forge-qa/testing`): fixture builders per resource (runs, stages, verdicts, tickets, steps, queue items, manual reviews, evidence, approvals, clarifications, skills, strategies, memory, inventory, library, datasets, voice scenarios, repo tree, reports, audit, config, tenants) seeded from spec/fixtures (run-pass.json, run-fail-not-queued.json, tokens.json, seed-projects.json) and validated at build time with `@forge-qa/contracts`; MSW handlers per resource (`handlers/runs.ts` …) including auth/project headers checks (401 without Bearer, 404 cross-project for tok-t1-loom), cursor pagination, SSE stream helper for run events, error-scenario switches (`?scenario=403|500|empty|slow`); `setupMsw()` for Vitest. Create `services/mock-api` (`@forge-qa/mock-api`): a small Node server (Hono) on :8787 that serves the same handlers over HTTP (via @mswjs/http-middleware or equivalent), CORS for :3100, seeded state resettable with `POST /__reset`, used by `pnpm --filter @forge-qa/console dev` and Playwright e2e. Every fixture and every mock response passes its contract schema; a test fails listing any that do not.",
  acs=[
    ac(1, "happy", "Given the MSW runs handler, when the console HTTP client requests GET /v1/runs/run-1 with tok-t1-qa and project p-hos, then the run-pass fixture is returned and parses with RunDetailSchema."),
    ac(2, "negative", "Given a request with tok-t1-loom for a p-hos run, when served by mock-api, then it responds 404 with the contract error body (IDOR shape from idor-run.json)."),
    ac(3, "edge", "Given a fixture edited to set `overall: 'maybe'`, when `pnpm --filter @forge-qa/testing test` runs, then the contract validation test fails naming the fixture and path."),
    ac(4, "happy", "Given `pnpm --filter @forge-qa/testing --filter @forge-qa/mock-api test` (pnpm test), when run, then fixture validation, handler, scenario-switch, SSE helper and mock-api reset tests pass."),
  ],
  services=["packages/testing", "services/mock-api"], apiContract="mirrors /v1/* from spec/openapi for tests and local dev", vendors=["msw", "hono"],
  environment=UI_ENV, noScreen=True, blockedBy=["U-016", "P-014"], labels=["wave:3"], priority="Highest", links=FE_LINKS + [FIXTURES],
))

A(T("U-001", "Console app shell: TanStack Router SPA, providers, auth, switcher, nav", "ui", ["console"],
  why="Every screen shares one application shell: the router, providers, sign-in, the project switcher, navigation, error boundaries and the rule that server data, URL state and UI state each have one owner. Without it, each page ticket would reinvent them and the product would be single-tenant in practice, with blank pages on errors.",
  what="Build the console app in the package U-020 scaffolded (`apps/web/console`, `@forge-qa/console`) per spec/FRONTEND.md §3 on the tooling vite preset; replace the placeholder `src/main.tsx` (React 19, React Compiler on, TanStack Router file-based with `routeTree.gen.ts` generated and gitignored). `src/app/`: providers (QueryClient with per-user cache cleared on sign-out and on project switch, auth, telemetry init, theme, PortalContainerProvider), router with root error boundary and root `notFoundComponent` rendering 'Coming soon · <route>' so the nav can list every screen before its page ticket lands. `src/lib/`: the app's HTTP client instance from `@forge-qa/platform/http` (base URL from env; mock-api :8787 in dev) handed to `HttpClientProvider`, and the session (web auth adapter + `AuthProvider`). Routes owned here: `__root.tsx`, `qa.tsx` (authenticated layout: AppShell header with logo, **project switcher** from GET /v1/projects persisted per user, approvals badge, user menu; SideNav grouped Work / Proof / System per SCREENS.md with skill-gated items — Voice hidden unless twoway enabled from GET /v1/skills), `qa_.login.tsx` (bearer paste + API-key login; dev fixture token picker). `src/api/projects.ts` and `src/api/skills.ts` (queries + key factories); everything else in `src/api/` belongs to U-017. States: 401 → login, 403 → Forbidden, cross-project 404 → 'not found in this project', loading skeletons. Playwright harness (`e2e/`) booting mock-api and visiting every route in the nav with zero console errors.",
  acs=[
    ac(1, "happy", "Given projects HOS and LOOM for tok-t1-admin, when the switcher changes to LOOM, then subsequent requests carry X-Forge-Project=p-loom, every query is invalidated, and the selection survives a reload."),
    ac(2, "negative", "Given the API returns 401, when any page loads, then the login route renders with no uncaught exception; given 403 the Forbidden state; given a cross-project 404 the not-found-in-project state."),
    ac(3, "edge", "Given twoway-voice-e2e disabled for the project, when the nav renders, then the Voice item is absent; after enabling (MSW GET /v1/skills), it appears without reload via query invalidation."),
    ac(4, "edge", "Given a nav link to /qa/voice before U-010 merges, when clicked, then the root notFoundComponent shows 'Coming soon · /qa/voice' inside the shell, not a blank page."),
    ac(5, "happy", "Given `pnpm --filter @forge-qa/console test lint typecheck` (pnpm test) and the Playwright smoke against mock-api, when run, then shell, switcher, auth states, nav gating and not-found tests pass with zero console errors."),
  ],
  services=["apps/web/console/src/main.tsx", "apps/web/console/src/app", "apps/web/console/src/lib",
            "apps/web/console/src/routes/__root.tsx", "apps/web/console/src/routes/qa.tsx", "apps/web/console/src/routes/qa_.login.tsx",
            "apps/web/console/src/api/projects.ts", "apps/web/console/src/api/skills.ts", "apps/web/console/e2e"],
  apiContract="consumes GET /v1/projects, /v1/dashboard (badge), /v1/skills",
  ui=UI(["Shell", "Login", "Project switcher", "State components"], ["/qa (layout)", "/qa/login", "not-found"], ["no project", "401 login", "403 forbidden", "404 not in project", "loading", "coming soon"], "ui/screens/00-shell-and-states.png"),
  environment=UI_ENV, blockedBy=["U-015", "U-016", "U-018"], labels=["wave:3"], priority="Highest", links=FE_LINKS,
  analytics=[{"name": "console.project.switched", "when": "switcher change", "attributes": ["project_id"], "consumer": "product analytics (internal)"}],
))

A(T("U-017", "Console api layer: TanStack Query queries, mutations, keys per resource", "ui", ["console"],
  why="Pages must never build URLs, keys or invalidation rules themselves: when two pages cache the same resource under different keys, the console shows stale data after every action. One api file per resource, mirroring the contracts, gives every page the same queries, keys and invalidation, and lets thirteen page tickets run in parallel without touching shared files.",
  what="Create `apps/web/console/src/api/<resource>.ts` for every console-facing resource in spec/openapi except projects and skills (U-001): dashboard, queue (work), manual (inbox, review, marks, evidence, submit), tickets, steps (revisions, comments, rework, accept), clarifications, approvals, runs (detail, stages, verdict, diff, ledger, bundle, applicability, selections, plan, events SSE), outputs, artifacts, inventory, library, datasets, strategies (+ versions, proposals), memory, scout, areas, regression, schedules, voice (scenarios, compile, run, routes, artifact sources), repo (tree, file, blame, PRs, search, propose), reports (ledger, trends, monthly, changelog, export), audit, setup, connectors, secrets, environments, models, config (+ revisions, rollback, sync), notifications, api-keys, tenants. Each file exports a key factory (`runsKeys.detail(id)` …), `queryOptions` builders, mutation hooks with explicit invalidation lists, and an SSE hook where the resource streams (`useRunEvents(id)` built on `@forge-qa/platform/sse`). Every response is parsed with `@forge-qa/contracts`; every mutation sends Idempotency-Key where the spec requires it. Hooks obtain the HTTP client with `useHttp()` from `@forge-qa/platform/react`, so this ticket runs in parallel with the shell (U-001) and never imports app files. A test per file runs its queries against MSW handlers from `@forge-qa/testing` with a test `HttpClientProvider`.",
  acs=[
    ac(1, "happy", "Given `useRunEvents('run-1')` with the MSW SSE helper emitting stage.completed S04, when subscribed, then the cached `runsKeys.stages('run-1')` data is updated in place without a refetch."),
    ac(2, "happy", "Given the submit-review mutation succeeds, when it settles, then `manualKeys.inbox()`, `manualKeys.review(id)` and `dashboardKeys.summary()` are invalidated (asserted with a spy on the QueryClient)."),
    ac(3, "negative", "Given a response that fails its contract schema, when a query runs, then the query ends in error with a ContractError naming the path and telemetry.error is called once; no page receives unparsed data."),
    ac(4, "edge", "Given a project switch, when the key factories are inspected, then every key includes the project id so caches for p-hos and p-loom never mix."),
    ac(5, "happy", "Given `pnpm --filter @forge-qa/console test -- api` (pnpm test), when run, then every api file's query, mutation, invalidation and SSE tests pass against @forge-qa/testing handlers."),
  ],
  services=["apps/web/console/src/api/dashboard.ts", "apps/web/console/src/api/queue.ts", "apps/web/console/src/api/manual.ts", "apps/web/console/src/api/tickets.ts", "apps/web/console/src/api/steps.ts", "apps/web/console/src/api/clarifications.ts", "apps/web/console/src/api/approvals.ts", "apps/web/console/src/api/runs.ts", "apps/web/console/src/api/outputs.ts", "apps/web/console/src/api/artifacts.ts", "apps/web/console/src/api/inventory.ts", "apps/web/console/src/api/library.ts", "apps/web/console/src/api/datasets.ts", "apps/web/console/src/api/strategies.ts", "apps/web/console/src/api/memory.ts", "apps/web/console/src/api/scout.ts", "apps/web/console/src/api/areas.ts", "apps/web/console/src/api/regression.ts", "apps/web/console/src/api/schedules.ts", "apps/web/console/src/api/voice.ts", "apps/web/console/src/api/repo.ts", "apps/web/console/src/api/reports.ts", "apps/web/console/src/api/audit.ts", "apps/web/console/src/api/setup.ts", "apps/web/console/src/api/connectors.ts", "apps/web/console/src/api/secrets.ts", "apps/web/console/src/api/environments.ts", "apps/web/console/src/api/models.ts", "apps/web/console/src/api/config.ts", "apps/web/console/src/api/notifications.ts", "apps/web/console/src/api/api-keys.ts", "apps/web/console/src/api/tenants.ts"], apiContract="consumes every console-facing /v1/* path in spec/openapi",
  notes_impl="Do not edit src/api/projects.ts or src/api/skills.ts (U-001 owns them). Keys are arrays starting with the project id, then the resource name.",
  environment=UI_ENV, noScreen=True, blockedBy=["U-001", "U-019"], labels=["wave:3"], priority="Highest", links=FE_LINKS + [OPENAPI_CONSOLE, OPENAPI_MANUAL, OPENAPI_EXT],
))

A(T("U-002", "Dashboard and Work queue screens with live stage chips", "ui", ["console"],
  why="The first two screens people open must answer 'what is happening and what needs me': in-flight runs, queue depths, last verdicts, cost against budget, integrity failures, open questions and approvals, and the agent's work queue with live stage progress — clearly separated from the human manual inbox.",
  what="Dashboard `/qa` bound to GET /v1/dashboard (auto-refresh 30 s + SSE nudges): tiles inFlight, workQueue by state, manualQueue pending/inReview/slaAtRisk (link to inbox), costToday/costMonth vs budget bar, integrityFailures7d, openClarifications, openApprovals, kickedBack7d, passRate30d, lastVerdicts list (ticket, pass, overall chip, time, link to run). Work queue `/qa/queue` bound to GET /v1/queue/work with filters state/phase, table columns ticket, pass, mode, phase, current stage chip (S00…S11 with live update via run SSE for visible rows), state, awaiting reason with deep link (clarification/approval), updated, actions (open run, cancel with confirm, resume when awaiting). Empty state copy 'No agent work — start a run from Tickets'. Both pages: loading/empty/error states; CSV export on the queue table; e2e Playwright smoke; component tests with dashboard and queue fixtures.",
  acs=[
    UA(1, "happy", "Given the dashboard fixture, when /qa renders, then every tile shows the fixture value formatted (cost as USD from micros), the budget bar reflects costMonth/budget, and lastVerdicts rows link to /qa/runs/{id}."),
    UA(2, "happy", "Given a running run in the work queue fixture, when the SSE mock emits stage.completed S04, then the row's stage chip updates to S04 without reload."),
    UA(3, "negative", "Given a fail run in the work queue and an empty manual inbox, when /qa/queue renders, then the fail run is listed as kicked-back here and the Manual QA badge shows 0 (the two inboxes never mix)."),
    UA(4, "edge", "Given a run awaiting_clarification, when its row renders, then the awaiting reason links to /qa/clarifications?id=…, and the Cancel action opens a confirm dialog naming the ticket before POST /cancel."),
    UA(5, "happy", "Given `pnpm test -- Dashboard Queue`, when run, then component tests for tiles, formatting, filters, live chip update, empty/error states pass; Playwright smoke covers both routes."),
  ],
  services=["apps/web/console/src/modules/dashboard-queue"], apiContract="consumes GET /v1/dashboard, GET /v1/queue/work, POST /v1/runs/{id}/cancel|resume, SSE",
  ui=UI(["Dashboard", "Work queue"], ["/qa", "/qa/queue"], ["loading", "empty", "error", "live updating", "awaiting deep links"], "frames 01, 02"),
  environment=UI_ENV, blockedBy=["U-001", "A-003"], labels=["wave:2"],
  links=[SCREENS],
))

A(T("U-003", "Manual QA inbox and Manual review page: marks, evidence upload, submit rules", "ui", ["console"],
  why="Humans finish the loop here: only pass/risk runs appear, each opens a review where every AC is marked, evidence is attached and watched inline, and the overall verdict is submitted under the rule that pass cannot hide failed or untested ACs. Manual-only sessions start from the same inbox.",
  what="Inbox `/qa/queue/manual` bound to GET /v1/queue/manual: table ticket, pass, agent overall chip, origin, state, SLA countdown (red when overdue), assignee, actions Review / Claim / Start manual-only (dialog: ticket ref + comment → POST /v1/queue/manual/start). Review `/qa/queue/manual/:id` bound to GET /v1/queue/manual/{id}: header (ticket, pass, agent overall, links to run detail and evidence bundle), AC list with the AC text and the agent's per-AC status/evidence beside a human status control (untested/pass/fail/risk/blocked/na) and comment → PUT /acs (debounced, optimistic), evidence panel: drag-drop/upload (multipart to POST /evidence with kind + optional AC + caption; progress; client-side size/type checks mirroring the API limits), thumbnails for screenshots, inline video player, log viewer, delete (own or approver), per-AC filter; submit bar: Pass / Fail / Accept risk / Request test fix with comment field; Pass disabled while any required AC is untested/fail (tooltip lists them), Accept risk requires comment, Request test fix requires comment, empty evidence blocks Pass/Accept risk when the project requires evidence (message); after submit → toast + row leaves pending; 409/422 from the API rendered inline. Roles: viewer sees read-only.",
  acs=[
    UA(1, "happy", "Given a review with 2 ACs, when the user marks both pass and uploads one PNG (mocked 201), then the Pass button enables, submit POSTs overall=pass, and the inbox row leaves pending."),
    UA(2, "negative", "Given one AC untested, when the user hovers Pass, then it is disabled with a tooltip naming AC-2 and no POST /submit is made on click; Fail remains enabled."),
    UA(3, "negative", "Given only a fail run exists in the work queue fixture, when /qa/queue/manual renders, then the list is empty with the copy 'Only pass and risk runs reach manual QA'."),
    UA(4, "edge", "Given a 60 MiB file dropped, when validated client-side, then it is rejected with the limit message before any request; a 20 MiB mp4 uploads with progress and appears as a playable video."),
    UA(5, "edge", "Given tok-t1-viewer, when the review renders, then status controls, upload and submit are disabled with a 'view only' notice."),
    UA(6, "happy", "Given `pnpm test -- ManualInbox ManualReview`, when run, then inbox table/SLA/actions, review marks, upload validation, submit rules and role gating tests pass; Playwright smoke covers both routes."),
  ],
  services=["apps/web/console/src/modules/manual-qa"], apiContract="consumes forge-qa-manual.yaml + GET /v1/queue/manual, POST start/claim/accept/reject",
  ui=UI(["Manual QA inbox", "Manual review"], ["/qa/queue/manual", "/qa/queue/manual/:id"], ["empty", "pending", "in review", "overdue SLA", "pass blocked", "uploading", "submitted", "view only"], "frame 02b/02c (added screens) + console-mock queue"),
  environment=UI_ENV, blockedBy=["U-001", "A-010", "A-009"], labels=["wave:2"], priority="Highest",
  links=[SCREENS, MANUAL],
  analytics=[{"name": "manual.review.submitted", "when": "submit success", "attributes": ["overall", "ac_count", "evidence_count"], "consumer": "product analytics (internal)"}],
))

A(T("U-004", "Ticket workbench: paste/load, gate, code brief, steps editor, AI rework, Jira", "ui", ["console"],
  why="This is the daily screen for authors and QA: bring a ticket in (paste, JSON, file or Jira), see the gate result with one-click fixes, read the code brief, review the English test steps grouped by AC, comment, ask the AI to rework in plain English, compare revisions, accept, answer clarifications, push to Jira and run phases — all live.",
  what="`/qa/tickets/new`: tabs Paste markdown / Paste JSON (expanded schema) / Upload file / Load from Jira (key); template form fallback (Why, What, ACs with kind, optional sections collapsed) → POST /v1/tickets; `/qa/tickets/:ref`: header (ref, source, Jira link, gate status chip, latest steps revision/status, phase controls Run A / Run B / Run C (C disabled with reason when steps not accepted or no ref; ref/branch/PR input)); panels: **Gate** (CompletenessReport missing list with copy-to-clipboard fixes; AcAssessment table AC · problem · rewrite with 'apply rewrite' into the editor and 'post to Jira'), **Ticket editor** (form bound to PUT /v1/tickets/{ref} with strict toggle; AC numbering preserved; declined/proposed tags shown), **Code brief** (entry points, data structures, workflows with mermaid render, how-to, unknowns), **Steps** (revision selector; per-AC groups; step rows with preconditions/action/expected/data/kind/provedBy chips; inline edit → PUT new revision; per-step and whole-set comments; **Ask AI to rework** dialog with free-text instruction and scope pickers (ACs/steps) → POST /rework then live progress via SSE; side-by-side diff between any two revisions; Accept (approver) / Reject with reason), **Clarifications** (open questions with inline answer → POST answers), **Jira** (link/create/write-back history, 'would write' log for ticketless), **Runs** (list for the ticket with pass numbers), bundle download; everything updates via useSSE on the active run.",
  acs=[
    UA(1, "happy", "Given examples/pasted-ticket.md pasted, when Create is clicked, then POST /v1/tickets is called with source pasted, the workbench opens at /qa/tickets/LOCAL-1 and the editor shows Why/What/ACs parsed."),
    UA(2, "happy", "Given a gate fixture with two missing items and one AC rewrite, when the Gate panel renders, then both items list heading + fix with copy buttons, and 'apply rewrite' replaces AC-2's text in the editor (number unchanged) and marks the form dirty."),
    UA(3, "happy", "Given revision 1 in review, when the user opens Ask AI to rework, types 'split AC-2 into positive and negative steps', selects AC-2 and confirms, then POST /v1/steps/{id}/rework is called with instruction and scope, the panel shows 'reworking…' via SSE, and when revision 2 arrives the diff view highlights only AC-2 steps."),
    UA(4, "edge", "Given the latest revision is in_review and pipeline.requireAcceptedSteps=true, when the Run C button renders, then it is disabled with tooltip 'accept test steps first'; after Accept (approver) it enables and asks for a branch/PR."),
    UA(5, "negative", "Given tok-t1-qa (not approver), when the Steps panel renders, then Accept/Reject are hidden and edit/comment/rework remain; a 409 immutable from PUT is shown inline with the hint to replan."),
    UA(6, "edge", "Given an open clarification with two questions, when the user answers question 1 inline, then POST answers is called with n=1 and the question shows the answer and actor; the run status chip changes when the resume event arrives."),
    UA(7, "happy", "Given `pnpm test -- Workbench`, when run, then create flows, gate panel, editor numbering, steps editor (edit/comment/rework/diff/accept), clarifications, Jira panel, phase controls and role gating tests pass; Playwright smoke covers both routes."),
  ],
  services=["apps/web/console/src/modules/workbench"], apiContract="consumes /v1/tickets*, /v1/steps*, /v1/clarifications*, /v1/phases/run, /v1/runs/{id}/brief, SSE",
  ui=UI(["Ticket new", "Ticket workbench", "Gate panel", "Code brief panel", "Steps editor", "Rework dialog", "Revision diff", "Clarifications panel", "Jira panel"], ["/qa/tickets/new", "/qa/tickets/:ref"], ["no ticket", "gate fail", "gate pass", "steps in review", "reworking (live)", "accepted", "rejected", "clarification open", "ticketless would-write", "read-only role"], "frame 03"),
  environment=UI_ENV, blockedBy=["U-001", "A-004", "A-012", "A-013", "A-002"], labels=["wave:2"], priority="Highest",
  links=[SCREENS, PIPELINE],
  analytics=[{"name": "steps.rework.requested", "when": "rework dialog confirmed", "attributes": ["scope_kind", "instruction_length"], "consumer": "product analytics (internal)"}, {"name": "steps.accepted", "when": "accept success", "attributes": ["revision"], "consumer": "product analytics (internal)"}],
))

A(T("U-005", "Run detail and output previews: stages, AC matrix, evidence, integrity, diff", "ui", ["console"],
  why="A run must be explainable to anyone: which stage did what, how each AC was proven or not, which tests ran with which evidence, what integrity found, how this pass differs from the last, what it cost, and exactly what Jira and the PR received. The output previews prove that renders come from the bundle.",
  what="`/qa/runs/:id` bound to GET /v1/runs/{id}, /stages, /verdict, /diff, /ledger, /bundle, /applicability, /selections, SSE: header (ticket, pass, mode, overall chip, duration, cost, budget bar, actions cancel/resume/retest/replan/export zip); **Stages** timeline S00…S11 (+S03b) with status, duration, cost, expandable output JsonView (redacted), skipped reasons; **AC matrix** rows AC → status chip, steps revision, skills chips (link to Skills), cases with test names, evidence links (open inline: junit tree, video player with chapters from recordings, trace link, log excerpt, transcript replay for voice), analyst note; **Tests** table (all TestResults with classification, attempts, duration, evidence); **Integrity** list with check/pass/details and denied writes; **Gates** table value/threshold/pass; **Applicability** list with reasons and override control (PUT); **Selections** table with alternatives; **Pass diff** vs previous (newly failing/passing, coverage Δ, cost Δ); **Ledger** by stage/model/skill; **Bundle** file list with download; Output previews: `/qa/runs/:id/outputs/jira` (rendered Jira comment markdown from /v1/outputs/{id}/jira_comment), `/outputs/pr` (check status + comment), `/outputs/bundle` (file list + verdict.json viewer). Voice runs show the replay iframe (A-018).",
  acs=[
    UA(1, "happy", "Given the run-pass fixture, when /qa/runs/run-1 renders, then the header shows overall PASS, the stage timeline lists 13 stages with statuses, and the AC matrix shows AC-1 and AC-3 with skill gotest-unit and evidence links."),
    UA(2, "happy", "Given a run with a ui suite and recordings, when the user clicks a video evidence link, then an inline player opens with WebVTT chapters and clicking a chapter seeks the video (mocked media element)."),
    UA(3, "edge", "Given a run with integrity failures and a failed coverage gate, when the Integrity and Gates panels render, then the failing check and gate are highlighted with details and the overall chip is FAIL with the reason list."),
    UA(4, "edge", "Given pass 2 with a diff fixture, when the Pass diff panel renders, then newly failing tests are listed in red with links, coverage Δ shows sign and percentage, and a 'compare with pass 1' link opens the previous run."),
    UA(5, "happy", "Given /qa/runs/run-1/outputs/jira, when rendered, then the markdown body from /v1/outputs/{id}/jira_comment is displayed with the marker hidden and exactly one qa: label chip; the PR preview shows the check state."),
    UA(6, "negative", "Given a cross-project run id, when the page loads, then the not-found-in-project state renders and no other requests are made."),
    UA(7, "happy", "Given `pnpm test -- RunDetail Outputs`, when run, then timeline, matrix, evidence viewers, integrity/gates, applicability override, diff, ledger, bundle and output previews tests pass; Playwright smoke covers the routes."),
  ],
  services=["apps/web/console/src/modules/run-detail"], apiContract="consumes /v1/runs/{id}*, /v1/outputs/{id}/{kind}, /v1/artifacts/{id}, SSE",
  ui=UI(["Run detail", "Output · Jira comment", "Output · PR check", "Output · bundle"], ["/qa/runs/:id", "/qa/runs/:id/outputs/jira", "/qa/runs/:id/outputs/pr", "/qa/runs/:id/outputs/bundle"], ["running (live)", "awaiting", "pass", "fail", "risk", "kicked back", "not rendered yet", "cross-project 404"], "frames 04, 12, 13, 14"),
  environment=UI_ENV, blockedBy=["U-001", "A-020", "A-014"], labels=["wave:2"], priority="Highest",
  links=[SCREENS, OUTPUTS],
))

A(T("U-006", "Plan review: cases, RTM, applicability overrides, selections, approve/rework", "ui", ["console"],
  why="Before tests are written a reviewer must be able to see the plan as a matrix — AC to steps to skill to asset decision — understand why a test kind applies or not, see the alternatives for each skill choice, and approve or send it back with a reason. Approving air is not allowed.",
  what="`/qa/runs/:id/plan` bound to GET /v1/runs/{id}/plan, /applicability, /selections, POST plan: header with approval state and actions Approve / Request rework (reason required; scope hint); **RTM** grid AC × cases with skill chips, decision (reuse/amend/new/skip) and priority; **Cases** table (kind, target, steps preview, expected, data, environment, skill, strategy, asset link); **Applicability** panel: each kind with applicable/reason/source and an override toggle + reason (PUT; disabled with 'stage passed' after S06); **Selections** table with score, reasons and alternatives (why not); **Gates & estimates** (exit criteria, authoring/execution minutes, cost estimate vs budget); **Not applicable** list with reasons (e.g. 'voice: no voice surfaces'); links to the steps editor. Approver role gates the actions; others see read-only.",
  acs=[
    UA(1, "happy", "Given a plan fixture with 5 cases over 3 ACs, when the page renders, then the RTM shows every AC with ≥ 1 case and each case chip links to its skill; the not-applicable list shows 'voice: not applicable — no voice surfaces'."),
    UA(2, "happy", "Given tok-t1-approver, when Approve is clicked, then POST plan {decision:approve} is called and the header shows approved with actor; Request rework without a reason keeps the button disabled."),
    UA(3, "edge", "Given the run is before S06 and voice applicable=false, when the user toggles voice on with a reason, then PUT applicability is called and the row shows source human; after S06 the toggle is disabled with the stage-passed tooltip."),
    UA(4, "edge", "Given selections with alternatives, when a row is expanded, then alternatives list skill, score and whyNot text."),
    UA(5, "happy", "Given `pnpm test -- PlanReview`, when run, then RTM rendering, actions/role gating, applicability override, selections and estimates tests pass; Playwright smoke covers the route."),
  ],
  services=["apps/web/console/src/modules/plan-review"], apiContract="consumes GET/POST /v1/runs/{id}/plan, GET/PUT /v1/runs/{id}/applicability, GET /v1/runs/{id}/selections",
  ui=UI(["Plan review"], ["/qa/runs/:id/plan"], ["no plan yet", "pending approval", "approved", "rework requested", "read-only"], "frame 05"),
  environment=UI_ENV, blockedBy=["U-005", "A-011"], labels=["wave:2"],
  links=[SCREENS],
))

A(T("U-007", "Inventory, Library and Datasets screens", "ui", ["console"],
  why="Reuse is only real when humans can see what exists: the raw test inventory with flake heat and AC mapping, the curated library of approved assets with provenance and statistics, and the synthetic datasets tests depend on. These screens turn the reuse engine's decisions into something a QA lead can curate.",
  what="Inventory `/qa/inventory` (GET /v1/inventory; filters path/kind/minFlake; columns file, framework, kind, areas, AC map (editable chips → PUT/DELETE acmap), flake score heat cell, last seen; Rebuild button → POST rebuild with progress). Library `/qa/library` (GET /v1/library + /search; filters status/kind/skill/area; semantic search box (AC text) showing scores; columns name, kind, skill, approval chip, stats uses/passes/fails/flakes, last used; row drawer: provenance (run, ticket, steps rev, ACs with links), versions with diff link, actions Approve / Retire / Reinstate with reason (approver)). Datasets `/qa/datasets` (GET /v1/datasets; columns name, version, rows, fingerprint, created; Generate dialog (name, schema editor with Monaco + validation, seed, rows) → POST; Regenerate; Download 302). All with loading/empty/error states and CSV export.",
  acs=[
    UA(1, "happy", "Given the inventory fixture, when /qa/inventory renders, then rows show flake heat cells coloured by score and adding an AC chip calls PUT acmap with acId and ticketRef."),
    UA(2, "happy", "Given /qa/library and a search for 'retention trims entries', when submitted, then POST /v1/library/search is called and results render with scores; opening a row shows provenance links to the run and ticket."),
    UA(3, "negative", "Given tok-t1-qa, when a library row drawer opens, then Approve/Retire are hidden; given tok-t1-approver, then Approve posts approval approved with the reason."),
    UA(4, "edge", "Given the Generate dialog with an invalid schema (unknown generator), when submitted, then the API 422 message is shown next to the schema editor at the pointer; a valid submission adds the row."),
    UA(5, "happy", "Given `pnpm test -- Inventory Library Datasets`, when run, then all three screens' tables, filters, drawers, actions and dialogs pass; Playwright smoke covers the routes."),
  ],
  services=["apps/web/console/src/modules/inventory-library-datasets"], apiContract="consumes /v1/inventory*, /v1/library*, /v1/datasets*",
  ui=UI(["Test inventory", "Approved test library", "Datasets"], ["/qa/inventory", "/qa/library", "/qa/datasets"], ["empty", "loaded", "rebuilding", "search results", "drawer", "generate dialog"], "frames 06, 17 + Datasets (added)"),
  environment=UI_ENV, blockedBy=["U-001", "A-017", "A-006", "A-022"], labels=["wave:2"],
  links=[SCREENS, STRATEGIES],
))

A(T("U-008", "Strategies (editor, versions, proposals review) and Skills screens", "ui", ["console"],
  why="The learning QA system needs a human face: see and tune strategies as forms or YAML with history, review proposals with their evidence and drafted skill folders, enable, pin, import and self-test skills, read SKILL.md, and be stopped from deleting anything still in use.",
  what="Strategies `/qa/strategies` (GET /v1/strategies): list with status/uses; editor (form for appliesWhen/weights/pins/require/forbid/costCeiling with skill pickers + Monaco YAML tab kept in sync; zod validation mirroring strategy.json) → POST/PUT; versions tab (GET /versions with side-by-side diff, rollback via config revision); retire; **Proposals** tab (GET /v1/strategies/proposals; filters kind/status; detail: evidence list with run/case links and excerpts, draft view — strategy body diff or skill folder tree with SKILL.md/skill.yaml preview from the zip key — and actions Approve / Reject / Request changes with comment (project_admin)); 'Propose in English' box → POST proposals {text}; selections explorer (runId input → GET selections). Skills `/qa/skills` (GET /v1/skills/catalog + /v1/skills): two views catalog vs project; per skill enable toggle, version pin select, maturity chip, proves chips, cost class, origin; detail drawer: manifest JsonView, SKILL.md Markdown, examples, selftest button → POST selftest with SSE progress and result; Import dialog (zip upload or git URL) with validation errors; Delete with guard message (409 counts) and Deprecate for bundled (platform_admin).",
  acs=[
    UA(1, "happy", "Given the strategies fixture, when a strategy is opened, then the form and YAML tabs show the same body and editing a weight in the form updates the YAML; saving calls PUT with the validated body."),
    UA(2, "happy", "Given a proposal kind repeated_verifier with a draft zip, when opened, then the folder tree renders with skill.yaml and SKILL.md previews and the evidence list links to three runs; Approve (project_admin) posts the decision."),
    UA(3, "negative", "Given tok-t1-approver, when a proposal is opened, then Approve/Reject are hidden with a note that project admins decide; Propose in English is available to qa."),
    UA(4, "edge", "Given twoway-voice-e2e disabled, when the toggle is switched on and the API returns an approval-required response, then a banner explains the costly skill approval and links to Approvals."),
    UA(5, "edge", "Given Delete on a referenced imported skill, when the API returns 409 with counts, then the dialog shows the counts and suggests Deprecate."),
    UA(6, "happy", "Given `pnpm test -- Strategies Skills`, when run, then editor sync, versions diff, proposals review, selections explorer, skills toggles/pins/import/selftest/delete-guard tests pass; Playwright smoke covers the routes."),
  ],
  services=["apps/web/console/src/modules/strategies-skills"], apiContract="consumes /v1/strategies*, /v1/skills*",
  ui=UI(["Test strategies", "Strategy editor", "Proposals", "Skills"], ["/qa/strategies", "/qa/strategies/:key", "/qa/strategies/proposals", "/qa/skills"], ["empty", "editing", "invalid", "versions", "proposal review", "selftest running", "delete guarded"], "frames 16, 18 (Skills added)"),
  environment=UI_ENV, blockedBy=["U-001", "A-016", "A-005"], labels=["wave:2"],
  links=[SCREENS, STRATEGIES, SKILLS],
))

A(T("U-009", "Memory, Scout review, Areas & regression and Schedules screens", "ui", ["console"],
  why="How the agent understands a project must be visible and editable: memory entries by section with confidence and provenance, scout proposals as a diff to apply, the area taxonomy whose rules drive tagging and regression, regression plans with schedules and history. These are the knobs a QA lead turns weekly.",
  what="Memory `/qa/memory` (GET /v1/memory/entries): section tabs in the fixed order, entries with status chip (active/proposed/stale/retired), confidence bar, use count, provenance popover (source kind, run link, actor), actions confirm/reject (proposed), edit/add (Markdown), retire; 'Render MEMORY.md' view with copy; Import dialog (paste/upload markdown → proposals); Sync (push/pull) when configured. Scout `/qa/scout` (POST /v1/scout, GET /v1/scout/{id}): run button with live progress (SSE on scout.finished), report summary (languages, frameworks, services, capabilities), proposals list grouped by kind with diff state (new/unchanged/conflict) and checkboxes → Apply selected (POST apply); history of scout runs. Areas `/qa/areas` (GET/POST/PUT/DELETE /v1/areas): tree editor (slug, title, parent, rules: path globs, symbol prefixes, OpenAPI tags, keywords; flags voice/include_in_full/nightly) with validation; Regression plans (GET/POST/PUT/DELETE /v1/regression/plans): editor (kind, areas multi-select, asset pins from library search, schedule cron with human preview, environment), Run now → POST run with link to the run, history table; Schedules `/qa/schedules` (GET/POST/PUT/DELETE): kinds, cron preview, enabled toggle, last/next run.",
  acs=[
    UA(1, "happy", "Given proposed memory entries in build_run, when the user clicks confirm on one, then POST confirm is called, the chip becomes active and the Render view includes it under '## build_run'."),
    UA(2, "happy", "Given a completed scout run fixture, when /qa/scout renders it, then proposals are grouped by kind with new/unchanged/conflict badges and Apply selected posts the checked ids."),
    UA(3, "edge", "Given a conflict proposal (memory has 'make run', scout proposes 'go run ./cmd/api'), when rendered, then both values are shown side by side and applying it creates a proposed entry (not an overwrite) per the API behaviour."),
    UA(4, "edge", "Given the area editor with slug 'Billing Stuff', when saved, then client validation blocks with the slug rule; with 'billing' and a path glob it POSTs and appears in the tree under its parent."),
    UA(5, "happy", "Given a regression plan with cron '0 2 * * *', when the editor renders, then the human preview reads 'daily at 02:00 UTC' and Run now posts and links to the created run."),
    UA(6, "happy", "Given `pnpm test -- Memory Scout Areas Schedules`, when run, then all screens' lists, actions, dialogs, validation and previews pass; Playwright smoke covers the routes."),
  ],
  services=["apps/web/console/src/modules/memory-scout-areas"], apiContract="consumes /v1/memory*, /v1/scout*, /v1/areas*, /v1/regression/*, /v1/schedules*",
  ui=UI(["Memory", "Scout review", "Areas & regression", "Schedules"], ["/qa/memory", "/qa/scout", "/qa/areas", "/qa/schedules"], ["empty", "proposed", "conflict", "editing", "scout running", "history"], "added screens Memory/Scout/Areas"),
  environment=UI_ENV, blockedBy=["U-001", "A-015", "A-017"], labels=["wave:2"],
  links=[SCREENS, MEMORY],
))

A(T("U-010", "Voice Scenario Studio: timeline, compile lint, run, replay, routes, artifacts", "ui", ["console"],
  why="Voice scenarios are authored and reviewed visually: turns on a timeline with languages, voices, DTMF and overlaps; compile shows lint errors before a call costs money; runs produce a replay with the transcript in two columns; the route catalog and artifact registry are edited here. The whole studio disappears when the twoway skill is off.",
  what="`/qa/voice` (hidden unless twoway enabled; renders a 'skill disabled' page with an enable link otherwise): scenario list (status draft/compiled/run/promoted, route, last run chip); editor: metadata (name, ACs, languages caller/agent, route picker from GET /v1/voice/routes with feature/language filters and cost class badge), turn timeline (drag to reorder, per-turn party/lang/text/SSML/voice/gap/startMs/DTMF/overlap; waveform preview after compile), expectations table (source/location autocomplete from artifact sources' wellKnownPaths; op/valueType/expected; AC link) and agent assertions (WER/chrF/judge/timing thresholds); actions Validate, Compile (POST compile → lint results panel with rule, level, fix hint; blocks Run on errors), Run (POST run → live progress via SSE, cost warning for high cost class), Replay (iframe of GET replay + JSON viewer), Promote (approver; shows PR link), Route request (dialog when needs_route). Routes tab: catalog table + editor (dest, features, languages, vendors, requiredSecrets names, enabledIn, cost class, greeting lead-in). Artifact sources tab: registry table + add dialog (source, suffix, required, well-known paths).",
  acs=[
    UA(1, "negative", "Given twoway disabled, when /qa/voice loads, then the disabled page renders with no editor and no voice API calls besides the skills check; the nav item is hidden."),
    UA(2, "happy", "Given the translation-refund fixture scenario, when opened, then the timeline shows alternating caller/agent turns with languages and one DTMF marker, expectations list with sources, and the route badge shows 12345-deepl medium cost."),
    UA(3, "negative", "Given an expectation with numeric != , when Compile is clicked, then the lint panel shows rule no_numeric_not_equal with the hint and the Run button stays disabled."),
    UA(4, "happy", "Given a compiled scenario and a mocked run reaching finished, when Replay opens, then the iframe loads the replay HTML and the JSON viewer shows native and agent results per AC."),
    UA(5, "edge", "Given a scenario needing a feature no route provides, when saved, then status needs_route and the Route request dialog pre-fills features/languages and posts to /v1/voice/route-requests."),
    UA(6, "happy", "Given `pnpm test -- VoiceStudio`, when run, then gating, list, editor timeline, expectations autocomplete, compile lint, run progress, replay, routes and artifact-source dialogs pass; Playwright smoke covers the route with the skill enabled and disabled."),
  ],
  services=["apps/web/console/src/modules/voice-studio"], apiContract="consumes /v1/voice/*, GET /v1/skills",
  ui=UI(["Voice Scenario Studio", "Routes", "Artifact sources"], ["/qa/voice", "/qa/voice/:id", "/qa/voice/routes", "/qa/voice/artifact-sources"], ["skill disabled", "empty", "editing", "lint errors", "compiled", "running (live)", "replay", "needs route", "promoted"], "frame 07"),
  environment=UI_ENV, blockedBy=["U-001", "A-018", "V-007"], labels=["wave:3"],
  links=[SCREENS, VOICE],
))

A(T("U-011", "Repository browser: tree, file viewer, blame, PRs, search, propose patch", "ui", ["console"],
  why="Testers and reviewers should see the code the agent tested without leaving the console — navigate the tree, read files with syntax highlighting, see blame, open PRs with their forge-qa status and comments, search code — and propose a small test-path change as a PR when a fix is obvious.",
  what="`/qa/repo` bound to /v1/repo/*: repo/ref selectors (multi-repo projects), tree pane (lazy load; GET tree), file viewer (Monaco read-only with language; truncated/binary/masked notices; blame toggle rendering GET blame in the gutter), PRs tab (GET prs: title, branch, head sha, forge-qa status chip, link to the run; GET pr/{id} shows files and forge-qa comments), Search tab (GET search with query; results grouped by file with line context; cap notice), Propose patch: from the file viewer 'Edit as proposal' (only when the path is inside the write scope — else disabled with the policy reason), Monaco edit, commit message, optional ticket ref → POST propose; result shows PR link; 422 outside-scope shown inline.",
  acs=[
    UA(1, "happy", "Given the local_fs fixture project, when /qa/repo loads, then the root tree renders, clicking go.mod shows its content with Go highlighting, and Blame toggles gutter annotations from GET blame."),
    UA(2, "negative", "Given .env.example (masked by policy), when opened, then the viewer shows the redaction notice and no content, and Blame is disabled."),
    UA(3, "happy", "Given tests/api/orders_test.go, when 'Edit as proposal' is used and submitted with a message, then POST propose is called with the path and content and the PR link renders; for src/main.go the button is disabled with 'outside write scope'."),
    UA(4, "edge", "Given a search for 'XTRIM' returning 200 truncated results, when rendered, then results are grouped by file with context lines and a 'more results exist — refine your query' notice."),
    UA(5, "happy", "Given `pnpm test -- Repo`, when run, then tree, viewer states, blame, PRs, search and propose flows pass; Playwright smoke covers the route."),
  ],
  services=["apps/web/console/src/modules/repo"], apiContract="consumes /v1/repo/*",
  ui=UI(["Repository browser", "PRs", "Search", "Propose patch"], ["/qa/repo", "/qa/repo/prs", "/qa/repo/search"], ["loading tree", "file", "binary", "truncated", "masked", "blame", "PR detail", "proposal submitted", "outside scope"], "frame 08"),
  environment=UI_ENV, blockedBy=["U-001", "A-019"], labels=["wave:3"],
  links=[SCREENS],
))

A(T("U-012", "Reports (ledger, trends, monthly, changelog, export) and Audit screens", "ui", ["console"],
  why="Cost and quality must be visible to people who never open a run: ledger per PR, ticket, stage, model and skill; trends over time; the printable monthly report; the weekly changelog ready to paste; CSV of any table; and an audit trail of who did what. These are the screens leaders and compliance ask for.",
  what="Reports `/qa/reports` (GET /v1/reports/ledger with groupBy selector and date range; totals row; recharts bar/line for cost by stage and by day, pass/fail/risk trend from runs list; drill-down links to runs/PRs; CSV export via /v1/reports/export), Monthly `/qa/reports/monthly` (month picker; GET HTML embedded in a print-styled frame; Download PDF button (Accept application/pdf); cached notice), Changelog `/qa/reports/changelog` (week picker, audience filter; GET markdown + HTML; 'Copy markdown' and 'Download'; 'Missing release notes' list with ticket links), Audit `/qa/audit` (GET /v1/audit with filters actor/action/date; table with payload JsonView (redacted); CSV export). All with empty/loading/error states.",
  acs=[
    UA(1, "happy", "Given the ledger fixture grouped by pr, when /qa/reports renders, then the table shows groups with USD formatting and a totals row, the bar chart shows cost by stage, and switching groupBy re-queries with the parameter."),
    UA(2, "happy", "Given month 2026-09, when /qa/reports/monthly renders, then the HTML report is embedded and Download PDF requests with Accept application/pdf and saves the blob."),
    UA(3, "edge", "Given week 2026-W39 with one ticket missing release notes, when the changelog renders, then the entries list and a 'Missing release notes (1)' section with the ticket link appear; Copy markdown puts the markdown on the clipboard (mocked)."),
    UA(4, "negative", "Given tok-t1-viewer, when /qa/audit loads, then only entries for the viewer's projects render (API-filtered) and the CSV export button is present."),
    UA(5, "happy", "Given `pnpm test -- Reports Audit`, when run, then ledger table/charts, monthly frame/PDF, changelog copy, audit filters and exports pass; Playwright smoke covers the routes."),
  ],
  services=["apps/web/console/src/modules/reports-audit"], apiContract="consumes /v1/reports/*, /v1/audit",
  ui=UI(["Reports", "Monthly report", "Changelog", "Audit"], ["/qa/reports", "/qa/reports/monthly", "/qa/reports/changelog", "/qa/audit"], ["empty range", "loaded", "printing", "copied", "filtered"], "frames 09, 15 + Audit (added)"),
  environment=UI_ENV, blockedBy=["U-001", "A-020", "A-024"], labels=["wave:3"],
  links=[SCREENS, OUTPUTS],
))

A(T("U-013", "Setup wizard and Configuration: integrations, vault, environments, models, YAML", "ui", ["console"],
  why="Easy setup and web-managed configuration are core requirements: a new project should reach a green verify without editing a file, and every knob — connectors, secrets, environments, model routes and budgets, YAML configs with history and rollback, repo sync, notifications, API keys — must be editable with validation and an audit trail.",
  what="Setup `/qa/setup` (GET /v1/setup/state): stepper tracker → SCM → repos (scan: POST /v1/setup/scan with proposals checklist to apply) → models (routes + probe) → evidence (object store probe) → template (v3 preview + acIgnoreTags) → voice (off by default; enable skill) → verify (POST /v1/setup/verify with per-check results and fixes); each step saves via the respective APIs and shows done/todo. Configuration `/qa/config`: tabs **Integrations** (connectors CRUD with per-kind forms from schema, secret ref pickers, Probe with result/latency, mode webhook/poll, webhook URL + secret ref display), **Secrets** (names only; add dialog write-only with confirmation; delete with 409 handling), **Environments** (CRUD, capabilities chips, healthcheck, seed command, allow_load toggle, Probe), **Models** (routes per logical name: provider/model/prices/max tokens; budgets per run/day; Probe all), **YAML** (kind tabs qa/thresholds/areas/template/voice/applicability: Monaco editor with schema validation, diff vs current, Save → PUT; Revisions list with diff viewer and Rollback), **Sync** (push/pull with configSync mode), **Notifications** (CRUD + Test), **API keys** (list, create shows the key once with copy, revoke). Role gating: project_admin edits; others read.",
  acs=[
    UA(1, "happy", "Given a new project, when /qa/setup renders, then the stepper shows tracker todo, scm todo…; completing the SCM step (create connector + probe ok) marks it done and the repos step scan lists proposals with checkboxes whose Apply calls the API."),
    UA(2, "happy", "Given the YAML tab thresholds, when coverageChangedPct is changed to 85 and saved, then PUT /v1/config/thresholds is called, the revisions list shows the new revision with a diff 80→85, and Rollback on the previous revision posts rollback and refreshes."),
    UA(3, "negative", "Given an invalid YAML (planApproval: maybe), when Save is clicked, then the editor marks the line with the schema error and no PUT is sent; a 422 from the server is shown at the pointer."),
    UA(4, "edge", "Given the Secrets tab, when a secret is added, then the value field is cleared after 201, the list shows only the name and created date, and Delete of a referenced secret shows the 409 message naming the connector."),
    UA(5, "edge", "Given API keys, when Create is confirmed, then the plaintext key is shown exactly once with a copy button and never again after closing (the list shows name/roles/expiry only)."),
    UA(6, "happy", "Given `pnpm test -- Setup Config`, when run, then stepper, connector forms/probe, secrets, environments, models, YAML editor/validation/revisions/rollback, sync, notifications and API key flows pass; Playwright smoke covers the routes."),
  ],
  services=["apps/web/console/src/modules/setup-config"], apiContract="consumes /v1/setup/*, /v1/connectors*, /v1/secrets*, /v1/environments*, /v1/models/*, /v1/config*, /v1/notifications*, /v1/api-keys*",
  ui=UI(["Setup wizard", "Configuration · Integrations", "Secrets", "Environments", "Models", "YAML & revisions", "Sync", "Notifications", "API keys"], ["/qa/setup", "/qa/config", "/qa/config/:tab"], ["stepper todo/done", "probe ok/fail", "editing", "invalid", "revisions", "rollback", "key shown once", "read-only"], "frames 10, 11"),
  environment=UI_ENV, blockedBy=["U-001", "A-021", "P-015", "P-009"], labels=["wave:3"], priority="Highest",
  links=[SCREENS, CONFIG],
))

A(T("U-014", "Approvals inbox, Clarifications, Steps browser and Tenants admin screens", "ui", ["console"],
  why="Several human decisions arrive from many places — plan approvals, steps acceptance, accepted risks, costly skills, proposals, memory confirmations, route requests — and unanswered questions block runs. One inbox and one clarifications page keep them from being missed; a steps browser and a tenants admin page complete the console.",
  what="Approvals `/qa/approvals` (GET /v1/approvals; filters kind/state; each row: kind chip, subject, requested by/at, summary markdown, deep link, actions Approve / Reject with reason → POST; role-gated per kind; badge count in the shell). Clarifications `/qa/clarifications` (GET /v1/clarifications; open first; each with ticket link, questions with why/blocks, inline answer box → POST answers, assumed badge, expiry countdown). Steps browser `/qa/steps` (GET /v1/steps; filter by ticket/status; revision list linking to the workbench). Tenants admin `/qa/admin/tenants` (platform_admin only: GET/POST /v1/tenants; projects per tenant with archive; quotas display). All with states and CSV export where tabular.",
  acs=[
    UA(1, "happy", "Given pending approvals of kinds plan and costly_skill, when /qa/approvals renders, then both rows show kind chips, summaries and deep links; Approve on plan (approver) posts approve and the badge count decrements."),
    UA(2, "negative", "Given tok-t1-approver, when a strategy_proposal approval renders, then actions are disabled with 'project admin decides'; given tok-t1-qa, all actions are hidden."),
    UA(3, "happy", "Given an open clarification with two questions, when the user answers both inline, then two POST answers calls are made in order and the item moves to answered with actors."),
    UA(4, "edge", "Given a clarification expiring in 2 hours, when rendered, then the countdown is highlighted; an expired one shows 'expired — run kicked back' and no answer box."),
    UA(5, "negative", "Given a non-platform_admin user, when /qa/admin/tenants is visited, then the Forbidden state renders and no tenants request is made."),
    UA(6, "happy", "Given `pnpm test -- Approvals Clarifications Steps Tenants`, when run, then lists, actions, role gating, countdowns and admin gating pass; Playwright smoke covers the routes."),
  ],
  services=["apps/web/console/src/modules/approvals-clarifications-admin"], apiContract="consumes /v1/approvals*, /v1/clarifications*, /v1/steps, /v1/tenants",
  ui=UI(["Approvals inbox", "Clarifications", "Steps browser", "Tenants admin"], ["/qa/approvals", "/qa/clarifications", "/qa/steps", "/qa/admin/tenants"], ["empty", "pending", "decided", "expired", "forbidden"], "added screens 22, 26, 23, 27"),
  environment=UI_ENV, blockedBy=["U-001", "A-011", "A-013", "A-012"], labels=["wave:3"],
  links=[SCREENS],
))



# ---------------- page tickets: FRONTEND.md ownership (modules/<area> + flat route files) ----------------
PAGE_AREA = {"U-002": "dashboard-queue", "U-003": "manual-qa", "U-004": "workbench", "U-005": "run-detail", "U-006": "plan-review",
             "U-007": "inventory-library-datasets", "U-008": "strategies-skills", "U-009": "memory-scout-areas", "U-010": "voice-studio",
             "U-011": "repo", "U-012": "reports-audit", "U-013": "setup-config", "U-014": "approvals-clarifications-admin"}
_ALL_ROUTES = {r for t in TICKETS if t["tempId"] in PAGE_AREA for r in t["userInterface"]["routes"]}


def route_file(r):
    segs = [("$" + x[1:]) if x.startswith(":") else x for x in r.strip("/").split("/")]
    name = ".".join(segs)
    if any(o != r and o.startswith(r + "/") for o in _ALL_ROUTES): name += ".index"
    return name + ".tsx"


FE_PAGE_RULES = (" FRONTEND (spec/FRONTEND.md): this ticket owns `apps/web/console/src/modules/{area}/` (components/, model/ with a Zustand store factory for UI-only state) "
                 "and the flat route files {files} under `apps/web/console/src/routes/`; route files stay thin (validateSearch with Zod for filters, tabs, pagination and selection, then render the module screen). "
                 "Server data comes only from `src/api/<resource>.ts` (U-017) — no fetch, no hand-built keys; forms use TanStack Form + Zod schemas from @forge-qa/contracts; components come from @forge-qa/ui with all text passed as props; "
                 "tests use MSW handlers from @forge-qa/testing; Playwright runs against services/mock-api.")
for t in TICKETS:
    i = t["tempId"]
    if i not in PAGE_AREA: continue
    files = [route_file(r) for r in t["userInterface"]["routes"]]
    t["technicalDetails"]["services"] = [f"apps/web/console/src/modules/{PAGE_AREA[i]}"] + [f"apps/web/console/src/routes/{f}" for f in files]
    t["what"] += FE_PAGE_RULES.format(area=PAGE_AREA[i], files=", ".join(f"`{f}`" for f in files))
    for a in t["acceptanceCriteria"]:
        a["text"] = a["text"].replace("`pnpm test -- ", "`pnpm --filter @forge-qa/console test -- ")
    t["links"] = [FRONTEND] + [l for l in t["links"] if l["url"] != FRONTEND["url"]]
