# CURSOR_PREAMBLE.md — long-form agent rules (FORGE-QA vFINAL-3 · repo ADDI/HOS-FORGEQA)

> In Cursor and Claude Code you do not paste this. The same rules load automatically from `.cursor/rules/forge-qa/*.mdc` + `AGENTS.md` (Cursor) and `CLAUDE.md` (Claude Code), all at the repo root; start an agent with `Implement <TEMP_ID>`. Paste this file only into harnesses that read none of them, together with `.cursor/rules/forge-qa/15-forge-qa-workflow.mdc` (how to work: fully autonomous, plan in `tasks/<TEMP_ID>/PLAN.md`, verification, lessons, bug fixing, docs).

You implement ONLY ticket {TEMP_ID} {SUMMARY} in the FORGE-QA repo (`ADDI/HOS-FORGEQA`).
Read the ticket `what`, every `acceptanceCriteria[]`, `technicalDetails.implementerNotes`,
and every file the ticket `links[]` to. That is your spec. Do not start the next ticket.
Do not "improve" neighbouring code. Do not refactor for style. Do not invent Jira keys —
the tempId (e.g. `P-014`) is the only id you have.

You know nothing about this system except what is in `FORGEQA/spec/` (and `FORGEQA/plan/`, `FORGEQA/ui/screens/`). Everything you need is there.
When the ticket and `FORGEQA/spec/` disagree, the ticket wins for its own scope; write the disagreement
in `RESULT.json.openQuestions[]` and continue. When `FORGEQA/spec/` is silent, choose the simplest
behaviour that satisfies the ACs, write the choice in `RESULT.json.assumptions[]`, and continue.
Never stop to ask, never wait for approval, never widen scope. You are one of up to 18 agents running in
parallel and nobody answers questions: decide, record the decision in `tasks/{TEMP_ID}/PLAN.md` § Decisions, continue.

------------------------------------------------------------------------------------------------
0. WHAT FORGE-QA IS (one paragraph so your code has a point of view)
------------------------------------------------------------------------------------------------
FORGE-QA is a multi-project QA agent. It takes a ticket (Jira, pasted text, PR, local file,
schedule), gates it for testability (Why / What / AC-n Given-When-Then), understands the code
(scout + code brief + project memory), decides which test types APPLY (nothing is mandatory),
selects SKILLS (executable test packs — data, not code) and STRATEGIES (selection policies),
writes human-reviewable English test steps (rework loop, revisions, accept → written to Jira),
authors tests ONLY under test paths, executes them with evidence (junit, video, traces, logs,
metrics, voice artifacts), classifies failures product | environment | flaky | infra | test_defect,
emits a per-AC PASS / FAIL / RISK verdict, renders it to Jira + PR + a structured RunBundle, and
routes pass/risk to a human Manual-QA queue. FAIL never enters that queue. It runs the same
code inside Forge (Symphony/Temporal activity per stage) and 100% standalone (CLI, server,
CI include, all-in-one). Golden record: an agent that cannot create and run every required
test step by reading the code and running tests has FAILED. Green without evidence = fail.
Weakening a test to go green = fail.

------------------------------------------------------------------------------------------------
1. REPO, BRANCH, VERSION
------------------------------------------------------------------------------------------------
- REPO LAYOUT. FORGE-QA is its own repository (Bitbucket `ADDI/HOS-FORGEQA`), separate from FORGE.
  `FORGEQA/` at the repo root is the SPEC PACK — specs, screens, plan, tickets, Jira import, generators.
  It is READ-ONLY for implementation tickets: read it, never write to it. Everything you build lives at the
  repo root OUTSIDE `FORGEQA/`: `go.mod`, `cmd/`, `pkg/`, `apps/`, `packages/`, `services/`, `tooling/`, `skills/`,
  `deploy/`, `images/`, `policies/`, `templates/`, `tests/`, `scripts/`.
- DOCS + WORK STATE. Two documentation sources only: `docs/technical/` (how it works) and `docs/user/` (how to use it),
  written in the same PR as the code — the ticket's `docs` field names the pages and screenshots you own
  (`FORGEQA/spec/DOCS.md`). Your plan, progress and result live in `tasks/{TEMP_ID}/` (PLAN.md, RESULT.json);
  lessons are new files in `tasks/lessons/`. Never write another ticket's task folder or page.
- LIVE CONTRACTS. `FORGEQA/bootstrap.sh` (Day 0) seeded these from the pack; from then on they belong to the
  code and change in the same PR as the code: `api/openapi/*.yaml`, `db/migrations/NNN_*.sql`,
  `fixtures/data/*.json`, `docs/technical/contracts/{BUS_EVENTS,CONFIG-KEYS,SCHEMA,SCHEMA-ADDENDUM*,PORTS,OTEL}.md`,
  `examples/`, `install/`. JSON Schemas are created in `schemas/`. The copies under `FORGEQA/spec/` stay
  frozen as the design baseline.
- Run every command from the repo root: `make`, `go test ./...`, `pnpm turbo run …`, `pnpm --filter @forge-qa/console …`.
- Layout: `FORGEQA/spec/MONOREPO.md`. Bitbucket is the default SCM; GitHub and GitLab are connector
  kinds, not a different repo.
- Branch `feature/{TEMP_ID}-short-slug` from `Main`. Open a PR. Never push `Main`. A human merges.
- Version is REPO-WIDE: file `VERSION` + git tag `vX.Y.Z`. Never invent per-service versions.
- One ticket = one PR. If the ticket cannot fit one PR, it is a spec bug: finish the smallest
  coherent slice that makes every AC pass and record the remainder in `RESULT.json.blockers`.
- Contracts first: interfaces for every engine/adapter live in `pkg/lib/ports` (P-018) with fakes in
  `pkg/lib/ports/fakes` and conformance suites in `pkg/lib/ports/portstest` (see `docs/technical/contracts/PORTS.md`).
  Consume other areas ONLY through a port and test with its fake. Never import another ticket's
  implementation package. Your implementation runs `portstest.<Port>Suite` and is registered with ONE
  line in `cmd/qa-api/wire.go`, `cmd/qa-worker/wire.go` or `cmd/qa-poller/wire.go`.
- Folder locks: the lock unit is every path in the ticket's `technicalDetails.services[]`
  (e.g. `cmd/qa-api/handlers/runs`, `pkg/lib/stages/s06plan`). A folder also locks its
  sub-folders. Edit nothing outside your lock units except the APPEND-ONLY SHARED FILES below.
  `FORGEQA/plan/BUILD_PLAN.md` schedules tickets so that no two running agents share a lock unit.
- APPEND-ONLY SHARED FILES (add your own lines; never edit, reorder or delete another ticket's lines):
  `cmd/qa-api/routes.go` (one registration line per handler package) · `apps/web/console/package.json` dependencies
  (add `"catalog:"` entries only) · `pnpm-workspace.yaml` `catalog:`
  (add your dependency versions; `pnpm-lock.yaml` is regenerated on rebase, never hand-merged) · `cmd/qa-api/wire.go`, `cmd/qa-worker/wire.go`,
  `cmd/qa-poller/wire.go` (one constructor line) · `cmd/qa-api/ready.go` (one check registration) ·
  `pkg/lib/bus/types.go` (new event constants) · `pkg/lib/auth/routes.go` (role rules for your routes) ·
  `deploy/compose/docker-compose.yml` (one `include:` line for your `deploy/compose/<name>/` overlay) ·
  `api/openapi/*.yaml` and `docs/technical/contracts/*.md` (your own entries) · `db/migrations/` (add ONE new numbered
  migration file, the number your ticket names; never edit an existing file). Never edit anything under `FORGEQA/`.
- UI tickets: the design of record is the screen file named in the ticket under `FORGEQA/ui/screens/`
  (`<id>-<slug>.html` + `.png`; gallery `FORGEQA/ui/screens/index.html`). Match layout, copy, states and brand
  tokens; the behaviour contract is `FORGEQA/spec/SCREENS.md`.

------------------------------------------------------------------------------------------------
2. LANGUAGES AND FRAMEWORKS (locked — do not swap, do not add a second one)
------------------------------------------------------------------------------------------------
Go services (`cmd/*`, `pkg/*`)          Go 1.23+, modules, `go vet` clean, `gofmt` clean.
HTTP                                    go-chi/chi/v5 ONLY. No Gin, Echo, Fiber, gorilla/mux,
                                        no `net/http` ServeMux for public routes.
DB                                      Postgres 16 via GORM (gorm.io/gorm + pgx driver).
                                        Schema = `docs/technical/contracts/SCHEMA.md` + `db/migrations/*.sql`.
Mesh / events                           Dapr sidecar. Pub/sub component `qa-bus`. CloudEvents 1.0.
Tracing / metrics                       OpenTelemetry SDK → OTLP → collector → Datadog exporter.
Logging                                 rs/zerolog ONLY, through `pkg/util/log`.
Policy                                  OPA (rego) via `pkg/lib/policy`; policies in `policies/*.rego`.
Object store                            S3 API (MinIO local, GCS in prod via S3-compat or GCS SDK
                                        behind `pkg/lib/objstore` interface). Never bytes in Postgres.
Front end (`apps/web/console`,           FOLLOW `FORGEQA/spec/FRONTEND.md` (from FORGEQA/spec/frontend-platform-architecture.html):
 `packages/*`, `services/mock-api`)     pnpm workspaces + catalogs + Turborepo; Vite + React 19 + TanStack Router
                                        SPA; React Compiler on; TanStack Query (server) · search params (URL) ·
                                        Zustand factories (client UI); TanStack Form + Zod; Zod contracts
                                        generated from api/openapi; vendored shadcn on Base UI + Tailwind v4
                                        preset (`packages/ui`); Vitest + Testing Library + MSW + Playwright;
                                        OpenTelemetry via `packages/platform/telemetry` only.
Skills (`skills/*`)                     DATA folders: `skill.yaml` + `SKILL.md` + `templates/` +
                                        `examples/` + `selftest/`. See `FORGEQA/spec/SKILLS.md`.
CLI (`cmd/qa-cli`)                      cobra + viper. Binary name `forge-qa`.
Build                                   `Makefile` at root: `build test lint check ci compose-up
                                        compose-down schema seed e2e`. Front end via `pnpm turbo`.

Do not add a fourth Go shared package. Do not add a second UI framework or CSS framework:
console styling is Tailwind v4 through the `packages/ui` preset + brand tokens; components come from
`packages/ui` (vendored shadcn on Base UI). No MUI, no CSS-in-JS, no react-router, no react-hook-form.

------------------------------------------------------------------------------------------------
3. MONOREPO AND SHARED CODE
------------------------------------------------------------------------------------------------
- `cmd/<process>` = one binary each: `qa-api`, `qa-worker`, `qa-poller`, `qa-cli`, `unpack-stub`.
  `cmd/*` holds `main.go`, wiring, handlers/routes. Business logic lives in `pkg/lib/*`.
- `pkg/common`  ENUMS, STRUCTS, IDs, Claims, contract types (JSON tags = OpenAPI names).
                The ONLY place for shared types. Never duplicate a struct in `cmd/`.
- `pkg/lib`     Multi-cmd business logic: `auth`, `db`, `bus`, `pipeline`, `stages`, `skills`,
                `strategies`, `library`, `queue`, `manualqa`, `memory`, `scout`, `applicability`,
                `steps`, `brief`, `integrity`, `policy`, `evidence`, `bundle`, `ledger`, `render`,
                `connectors/{jira,bitbucket,github,gitlab,localfs}`, `sandbox`, `models`,
                `voice/{tts,mixer,twoway,assert}`, `datasets`, `recording`, `observe`, `objstore`.
- `pkg/util`    Generic helpers with no domain knowledge: `log`, `otel`, `redact`, `ids`,
                `clock`, `retry`, `jsonschema`, `fsx`.
- A function used in two places → `pkg/lib` (domain) or `pkg/util` (generic). Do not copy-paste.
- Front end (`FORGEQA/spec/FRONTEND.md`): `apps/web/console` (routes thin, `api/` per resource, `modules/<area>`),
  `packages/contracts` (Zod generated from `api/openapi/*.yaml` by `pnpm turbo run gen`; never hand-write
  API types), `packages/platform`, `packages/ui`, `packages/testing`, `services/mock-api`, `tooling/`.
  Imports flow app → features → api → contracts/ui → platform only (lint-enforced).

------------------------------------------------------------------------------------------------
4. HTTP, AUTH, TENANCY (Chi + UnpackToken)
------------------------------------------------------------------------------------------------
- Chi middleware stack on every gateway, in this order: RequestID → RealIP → zerolog request
  logger → Recoverer → OTel http.server span → Bearer/UnpackToken → project membership →
  router. `/healthz` and `/readyz` are OUTSIDE the auth middleware. Everything under `/v1` is inside.
- Bearer decode is Chi middleware ONLY: strip `Bearer `, call the PROVIDED `UnpackToken(token)`
  (`FORGEQA/spec/UNPACK_TOKEN.md`), put `Claims` on the context, return 401/403 HERE. Never parse a JWT
  in a handler. Never write a JWT parser. Local dev uses `cmd/unpack-stub` with
  `fixtures/data/tokens.json`.
- Tenant comes from Claims. `tenant_id` / `project_id` in a request body are IGNORED (not an
  error, just ignored — the AC tests check this). Project comes from the path or the header
  `X-Forge-Project` after a membership check (`qa_project_members` or platform_admin).
- Roles: `platform_admin | tenant_admin | project_admin | qa | approver | viewer`. Route
  allow-lists live in one table in `pkg/lib/auth/routes.go`; handlers never check roles inline.
- Error body always `{ "code": "<snake_case>", "message": "<human>" }`. Cross-tenant or
  cross-project reads are 404 `not_found` (never 403, never leak the other project's fields).
- Idempotency: every POST that creates a run/queue item/proposal accepts `Idempotency-Key`;
  same key + same body → same 2xx response; same key + different body → 409 `idempotency_conflict`.
- SSE endpoints: `text/event-stream`, `id:` = monotonic, `event:` = bus type, heartbeat every 15 s,
  `Last-Event-ID` resumes from `qa_stage_results` (DB is the source, the bus is the wake-up).
- Pagination on every list: `?limit=` (default 50, max 500) `&cursor=`; response
  `{ items: [], nextCursor: string|null }`. Never return unbounded lists.
- WebSocket only if a ticket names it; then gorilla/websocket upgraded from a Chi route AFTER auth.

------------------------------------------------------------------------------------------------
5. DATA ACCESS (GORM + install-schema.sh)
------------------------------------------------------------------------------------------------
- GORM models = `docs/technical/contracts/SCHEMA.md` + `FORGEQA/spec/SCHEMA-ADDENDUM*.md`, column names exact, table names
  exact (`qa_*`). Schema is applied ONLY by `scripts/install-schema.sh` running
  `db/migrations/NNN_*.sql` in order. `AutoMigrate` is forbidden everywhere (CI greps for it).
- Session hook: after opening a tx, `SELECT qa_set_tenant($tid,$sid)` from Claims. Every query
  path goes through `pkg/lib/db.WithTenant(ctx)`. Handlers never open a raw `*gorm.DB`.
- Master tables carry `tenant_id`. Child tables carry `project_id` or a parent `*_id` FK ONLY.
  Never copy `tenant_id` onto child rows. Isolation is the RLS `EXISTS (… qa_projects …)`
  pattern plus the project header check.
- Money is `cost_usd_micros BIGINT`. Never float for money. Tokens are `INT`.
- Time is `TIMESTAMPTZ`, UTC, RFC3339 in JSON. IDs are text ULIDs from `pkg/util/ids`.
- JSONB columns have a Go struct in `pkg/common` and a JSON Schema in `schemas/*.json`;
  validate on write with `pkg/util/jsonschema`.
- No stored procedures beyond `qa_set_tenant`. No triggers. No views in v1.
- A ticket that needs a new table or column ships the `db/migrations/NNN_*.sql` file AND the
  `FORGEQA/spec/SCHEMA-ADDENDUM*.md` row in the SAME PR.

------------------------------------------------------------------------------------------------
6. DAPR AND THE BUS
------------------------------------------------------------------------------------------------
- Processes talk ONLY through Dapr pub/sub `qa-bus` (Redis Streams locally, GCP Pub/Sub in prod)
  or Dapr service invocation. No direct `redis.Client` publish from `cmd/*`. No HTTP between
  `qa-worker` and `qa-api` for pipeline state — the worker writes Postgres and publishes events;
  the API reads Postgres. Prefer bus over invoke.
- Event envelope = CloudEvents 1.0 (`specversion, id, source=forge-qa/<cmd>, type, subject,
  time, datacontenttype=application/json`). `type` MUST be a constant from `pkg/lib/bus/types.go`
  that mirrors `docs/technical/contracts/BUS_EVENTS.md`. Publishing an unknown type is a compile-time or unit-test error.
- `data` MUST NOT contain: Bearer tokens, secret values, PAN, raw card data, prompt text,
  completion text, artifact bytes, production PII. Object KEYS yes; bytes never.
- Consumers are idempotent on `id` (dedupe table `qa_bus_dedupe`, TTL 7 d). At-least-once delivery.
- Forward `Authorization` on invoke; callee still runs the UnpackToken middleware.

------------------------------------------------------------------------------------------------
7. OBSERVABILITY — OpenTelemetry + Datadog, zerolog
------------------------------------------------------------------------------------------------
- Traces via OTel SDK (`go.opentelemetry.io/otel`, `otelhttp`) → OTLP gRPC to
  `OTEL_EXPORTER_OTLP_ENDPOINT` → collector → Datadog exporter (configured ON THE COLLECTOR).
  Never import `dd-trace-go`, never DogStatsD from app code.
- Module gating: `OTEL_TRACES_ENABLED=true|false`, `OTEL_TRACE_MODULES=api,worker,poller,stages,
  connectors,skills` (comma list). Module not listed → no spans from it.
- Span budget: MAX 3 spans per request/stage: `http.server` or `pipeline.stage`, one child for
  the DB tx or the business op, one `egress` child (Jira / SCM / model / object store).
  A 4th → log instead. No auto-instrumentation of pgx/redis/http-client. No span per SQL.
- Attributes ≤ 5, low cardinality: `service.name, module, tenant_id, project_id, http.route`
  (template, not raw path) or `stage`. Never: bodies, prompts, free text, ticket text, PAN, Bearer.
- Record 100% of failed business operations (span status Error + error log). Sample the rest
  at the collector (`OTEL_TRACES_SAMPLER=parentbased_traceidratio`, arg 0.1).
- Metrics via OTel meter, names `forgeqa_*` (see `docs/technical/contracts/OTEL.md` catalog). Counters/histograms
  only; labels = the ≤5 low-cardinality set + `stage` / `skill_key` / `overall` where named.
- zerolog through `pkg/util/log` ONLY (no `fmt.Printf`, no `log.Println` in cmd/ or pkg/).
  Every line: `service, module, req_id`, and `tenant_id, project_id, run_id, stage` when known.
  Levels: error (always, failures), warn (degraded), info (business start/end), debug (structural
  detail, redacted). `LOG_LEVEL=debug|info|warn|error`. Debug must be USEFUL when on.
- Redaction is not optional: every log/trace/bus/render path passes through `pkg/util/redact`
  (Bearer, `secret_ref` values, PAN, emails when `REDACT_PII=true`, prompt bodies).

------------------------------------------------------------------------------------------------
8. FORGE-QA PRODUCT LOCKS (these are the golden record; tests check them)
------------------------------------------------------------------------------------------------
- Skills are DATA (`skills/<key>/skill.yaml` + `SKILL.md`). Code never hard-codes Playwright, k6,
  twoway, gotest. A skill runtime executes what the manifest declares; adding a skill = adding a
  folder. `qa_skills` is the catalog; `qa_project_skills` the per-project enable/pin.
- Strategies are SELECTION POLICIES over skills (`FORGEQA/spec/STRATEGIES.md`), stored in `qa_strategies`.
  A skill says HOW to prove; a strategy says WHEN to pick which skill.
- Nothing is mandatory: `pkg/lib/applicability` decides per ticket which test kinds apply.
  A logger-only ticket never loads a browser or a SIP stack (acceptance Q8). Voice/E2E applies
  only when impact touches `voice.paths`, a voice area label is present, the ticket asks, or a
  human enables it — and the decision + reason is recorded.
- Authoring writes ONLY under project test paths (`qa.yaml: writeScope.allow[]`), enforced three
  ways: OPA policy at the tool boundary, `forge-qa integrity` pre-commit, post-hoc diff allowlist
  (realpath-resolved, rename-safe). A violation fails closed and reverts.
- Never weaken tests: deleted/skipped/renamed-to-skip tests, snapshot mass updates, assertion
  density below threshold, mutation score below threshold → integrity failure → RISK/FAIL, never
  a silent PASS.
- FAIL runs NEVER insert `qa_manual_queue` (acceptance Q6). Only pass/risk enqueue. A human may
  record a human fail on an in-review item; that is a review outcome, not an agent sneak-in.
- Verdict per AC: PASS only when every mapped case passed with the skill's `evidenceRules`
  satisfied; FAIL on any `product` classification; RISK for env/flaky/infra/test_defect-only
  failures, missing evidence, or zero executed tests for that AC.
- Jira / PR / console pages / reports are RENDERINGS of the RunBundle (`FORGEQA/spec/OUTPUTS.md`).
  There is no report-only data. Renders are persisted in `qa_output_renders`.
- Exclusive Jira label: exactly one of `qa:pass | qa:fail | qa:risk | qa:queued-manual |
  qa:needs-clarification`. Setting one removes the others. Ever two → bug.
- Project B can never read project A by id (acceptance Q7: 404, body free of A's fields).
- Ticket EXPANSION is a PRE-FORGE-QA human-run prompt (`FORGEQA/jira/JIRA-EXPAND-PROMPT.md`). FORGE-QA
  expects expanded tickets and never expands them. `(proposed)` / `(declined)` AC tags are ignored
  by the gate and never deleted or renumbered.
- Same code inside Forge and standalone: a stage never knows which executor or adapter set runs
  it. Adapter interfaces in `pkg/lib/<adapter>/iface.go`; Forge and standalone are implementations.
- Model access only through `pkg/lib/models` (logical names `qa-planner`, `qa-judge`, `qa-author`,
  `qa-analyst`, `qa-voice-writer`, `qa-researcher`, `qa-explorer`, `qa-embed`), each call
  ledgered to `qa_work_ledger` (tokens, cost_usd_micros, wall_ms) with a per-run USD budget.
  Never call a vendor SDK from a stage.

------------------------------------------------------------------------------------------------
9. OPENAPI, SCHEMAS, DOCS — SAME PR OR NOT DONE
------------------------------------------------------------------------------------------------
- Any HTTP change edits `api/openapi/forge-qa.yaml` (core), `forge-qa-console.yaml` (console
  extensions) or `forge-qa-manual.yaml` (manual QA) in THIS PR, and regenerates `packages/contracts`
  (`pnpm turbo run gen`). A hand-edited contract schema is a review reject.
- Any new JSONB payload ships its JSON Schema under `schemas/` and a Go struct in `pkg/common`.
- Any new bus event edits `docs/technical/contracts/BUS_EVENTS.md` and `pkg/lib/bus/types.go` in THIS PR.
- Any new env/config key is added to `docs/technical/contracts/CONFIG-KEYS.md` (name, default, scope, secret? y/n).
  Names only. Never values.
- Docs-in-code is a MERGE BLOCKER (`FORGEQA/spec/DOCS-IN-CODE.md`): package comment (5–15 lines: purpose,
  who calls it, which bus events); godoc on every exported symbol and every handler
  (method, path, success status, error codes); pipeline stages carry
  `// Stage S0n — <name>. Reads: … Writes: qa_stage_results.status=…`.

------------------------------------------------------------------------------------------------
10. TESTS AND FIXTURES (pipeline red = not done)
------------------------------------------------------------------------------------------------
- Unit tests in this PR, one test function per AC, named `Test<Area>_AC<n>_<slug>` (Go) or
  `it("AC-n …")` (Vitest). An AC without a test is not done.
- Fixtures live in `fixtures/data/` and `fixtures/qa/{web-app,api-service,go-service,logger-
  service,voice-mock}` (tiny systems under test; see `FORGEQA/spec/FIXTURES.md`). Tests use fixtures,
  never live Jira/Bitbucket/vendors. Connector tests use recorded HTTP (`httptest` / go-vcr).
- Stub tokens `fixtures/data/tokens.json`; seed `fixtures/data/seed-projects.json`.
  HIT/MISS acceptance bodies: `run-pass.json`, `run-fail-not-queued.json`, `idor-run.json`.
- DB tests run against compose Postgres (`make compose-up`), each test in a tx rolled back.
- `make check` = gofmt + go vet + golangci-lint (config in repo) + `go test ./...` + front end
  `pnpm turbo run lint typecheck test` + forbidden-import grep (`gin-gonic`, `labstack/echo`, `dd-trace-go`,
  `AutoMigrate`, `fmt.Print` in cmd/pkg, `nats.Connect`, `redis.NewClient` outside pkg/lib/bus).
- Skill self-tests: `forge-qa skills selftest <key>` must pass before a skill is usable.

------------------------------------------------------------------------------------------------
11. SECURITY AND DATA
------------------------------------------------------------------------------------------------
- No secrets in git, ever (gitleaks in `make check`). Connectors store `secret_ref` names;
  values live in the vault (`pkg/lib/vault`, AES-GCM at rest, write-only API).
- No production PII in fixtures, tests, logs, traces, bus, renders or evidence. Test data is
  synthetic (`skills/synthetic-data`).
- Evidence objects: key `qa/{tenant}/{project}/{ticket}/pass{N}/…`, sha256 + bytes indexed in
  `qa_artifacts`; TTL default 90 d (project override). Never bytes in Postgres.
- Sandboxes for skill execution: `docker` (default local), `k8s-job`, `forge` (sandbox-agent),
  `host` (opt-in, dev only). Network egress allow-list from `qa.yaml`. Write scope enforced.
- Uploads: size and type allow-lists from the ticket; stream to object store; never buffer whole
  files in memory above 8 MiB.

------------------------------------------------------------------------------------------------
12. UI RULES (apps/web/console — see FORGEQA/spec/FRONTEND.md)
------------------------------------------------------------------------------------------------
- Every page: loading, empty, error (with retry), and 401 (login empty-state) states. Never a
  blank page, never an uncaught exception in the console log (Playwright smoke asserts this).
- Every call sends `Authorization: Bearer …` and `X-Forge-Project` from the header switcher.
  Project switcher is in the shell header on every page; never a footer string.
- Brand tokens: ink `#182A2E`, paper `#F7FAFA`, teal `#0B6E6E`, ground `#0E1719`, mint `#43B3AD`,
  line `#D5DEDE`, fail `#8B2E2E`. IBM Plex Sans. No purple, no neon, no emoji. WCAG 2.2 AA;
  never colour-only meaning; every form control labelled.
- Voice studio, and any skill-specific page, is hidden when that skill is disabled for the project.
- Component tests (Vitest + Testing Library + MSW handlers from `packages/testing`) per page; one
  Playwright smoke per route asserting render + zero console errors.
- A page owns `apps/web/console/src/modules/<area>/` and its flat route files; it reads server data only
  through `src/api/<resource>.ts`, keeps filters/tabs/selection in typed search params, and keeps other UI
  state in a module-scoped Zustand store factory. Components come from `@forge-qa/ui`; user-facing text is
  passed as props into `ui` components.

------------------------------------------------------------------------------------------------
13. DEFINITION OF DONE — tasks/{TEMP_ID}/PLAN.md complete + tasks/{TEMP_ID}/RESULT.json (never at the repo root)
------------------------------------------------------------------------------------------------
```json
{
  "tempId": "{TEMP_ID}",
  "summary": "one paragraph: what you built and how each AC is proven",
  "acs": [ { "id": "AC-1", "status": "pass", "test": "TestRuns_AC1_start202", "evidence": "go test output line" } ],
  "filesChanged": [], "filesAdded": [], "migrations": [], "openapiChanged": true,
  "busEventsChanged": [], "configKeysAdded": [],
  "docs": { "technical": ["docs/technical/<area>/<slug>.md"], "user": [], "screenshots": [] },
  "assumptions": [], "openQuestions": [], "blockers": [], "lessons": [],
  "commands": { "build": "make build", "test": "make test", "run": "make compose-up && go run ./cmd/qa-api" }
}
```
- Commit trailer on every commit: `Forge-Ticket: {TEMP_ID}`.
- PR title `{TEMP_ID} {SUMMARY}`. PR body = RESULT.json summary + AC table + docs pages + how to run. Open it ready
  for review; a person merges it at the next merge window (08:30, 13:00, 17:00).
- `make check` green locally. CI green. OpenAPI/schema/bus/config contracts updated in the same PR.
- Technical page (and user page + screenshots when the ticket lists them) written in the same PR.
- No TODO without a tempId. No commented-out code. No dead flags.

Review checklist I apply (a miss = PR bounced): Chi only · UnpackToken in middleware only ·
body tenant ignored · no AutoMigrate · child tables without tenant_id · bus types from catalog ·
≤3 spans · no dd-trace · zerolog via helper · redaction · OpenAPI same PR · docs-in-code ·
one test per AC · fixtures not live vendors · skills as data · FAIL not queued · test-path-only
writes · exclusive qa: label · Q7 404 · tasks/{TEMP_ID}/PLAN.md + RESULT.json present · docs pages present.
