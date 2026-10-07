---
ticket: P-013
prompt: Implement P-013
branch: warp/P-013-FQA-363
status: pr-open          # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T14:20
---
# P-013 — Model router: logical models, providers, JSON-mode, pricing, ledger, budgets

## Goal
`pkg/lib/models` implements `ports.Models`: `Complete` and `Embed` by logical name; resolution (project row, platform row, env default); seven provider adapters (`bifrost`, `openai`, `anthropic`, `vertex`, `azure`, `ollama`, `mock`); JSON mode with one validated retry; pricing from route rows; one `qa_work_ledger` row and one `com.forgeqa.ledger.appended` event per provider call; a per-run budget gate; 429/5xx retries honouring `Retry-After`; no prompt or completion text in logs, spans or events. `GET/PUT /v1/models/routes` and `POST /v1/models/probe` in qa-api.

## Acceptance criteria → tests
| AC | Test | Command | Status |
|---|---|---|---|
| AC-1 | `TestModels_AC1_RouteToMockValidatesJSONAndLedgersThePricedCall`; with Postgres: `TestModels_AC1_Postgres_RouteToMockWritesALedgerRowWithPricedCost` | `go test ./pkg/lib/models -run AC1`; `go test -tags integration ./pkg/lib/models -run AC1_Postgres` | pass |
| AC-2 | `TestModels_AC2_InvalidJSONTwiceRetriesOnceWithTheErrorThenFailsAndLedgersBoth`, `TestModels_AC2_ARetryThatAnswersValidJSONSucceeds` | `go test ./pkg/lib/models -run AC2` | pass |
| AC-3 | `TestModels_AC3_BudgetStopsTheCallBeforeAnyProviderRequest` (metric included), `TestModels_AC3_AFullRunIsStoppedByPlainCheckAndByTheProjectLimit`; with Postgres: `TestModels_AC3_Postgres_BudgetReadsTheRunTotalFromTheLedger` | `go test ./pkg/lib/models -run AC3` | pass |
| AC-4 | `TestModels_AC4_RateLimitWaitsForRetryAfterThenRetries`, `TestModels_AC4_ThreeConsecutiveRateLimitsFailWithErrRateLimited`, `TestModels_AC4_RouterRetriesA429FromARealAdapterHonouringRetryAfter` | `go test ./pkg/lib/models -run AC4` | pass |
| AC-5 | `TestModels_AC5_PromptTextNeverReachesLogsSpansOrBusEvents` | `go test ./pkg/lib/models -run AC5` | pass |
| AC-6 | `TestModels_AC6_*` (resolution order, each adapter against an httptest fake, JSON mode, pricing, ledger, budget, retries, probe, readiness, config), `TestModelsAPI_AC6_*` (routes API), `TestModels_AC6_ADegradableCheck…` (readyz) | `go test ./pkg/lib/models/... ./cmd/qa-api/...` | pass |

## Files (all inside the lock units or append-only shared files)
- `pkg/lib/models/` (router, route, provider, openai, anthropic, vertex, ollama, mock, jsonmode, ledger, budget, probe, config, errors, scope, tests)
- `cmd/qa-api/handlers/models/` (routes API and tests)
- `docs/technical/platform/model-router.md`, `tasks/P-013/`, `tasks/lessons/platform--P-013--…`
- Append-only shared: `cmd/qa-api/routes.go` (one mount line, two deps), `cmd/qa-api/ready.go` (`RegisterDegradable`), `pkg/lib/auth/routes.go` (three route lines), `docs/technical/contracts/CONFIG-KEYS.md` (`QA_MODEL_DEBUG_DUMP`)

## Steps
- [x] 1. Read ticket, ports, schema (qa_model_routes, qa_work_ledger), bus catalog, otel catalog, retry and clock helpers
- [x] 2. Routes: types, Resolver, MemoryRoutes, DBRoutes
- [x] 3. Ledger sinks, Budget, EventedSink
- [x] 4. Provider interface, HTTP helper, six adapters and the mock
- [x] 5. JSON mode, Router.Complete / Embed, retries, pricing, metrics, span, debug dump
- [x] 6. Probe and readiness check
- [x] 7. Routes API, auth route table lines, degradable readiness registry
- [x] 8. Tests per AC, adapter tests against httptest fakes, Postgres integration tests
- [x] 9. Technical page, CONFIG-KEYS row
- [x] 10. `make fmt-check vet lint test forbidden`, `go test -tags integration ./pkg/lib/models`, docs-check

## Decisions
- `Budget.Check(ctx, runID)` (the `ports.Budget` form) cannot satisfy AC-3: 24.99 spent with a $0.02 call needs the call's price. Added `CheckEstimate(ctx, runID, estimate)`; the router calls it before every provider call with `prompt chars/4` input tokens plus the full `max_tokens` allowance at route prices. `Check` stays the `ports.Budget` method and fails once `spent >= limit`. The refusal rule is `spent + estimate > limit`.
- `common.ModelRequest` has no project, ticket or PR field and `pkg/common` is outside the locks. The caller passes them with `models.WithScope(ctx, Scope{…})`; missing fields fall back to `log.WithReq`. The request's `RunID` and `Stage` win over the scope. No project means `ErrInvalid` (a ledger row needs one).
- Validation uses `pkg/util/jsonschema`, which only knows embedded schemas by name. `JSONSchema` is therefore either a name (`ticket`) or inline schema text; an inline schema is compiled through a one-file `fs.FS` into the same `Validator` and cached by sha256. Named schemas are never sent natively (they may `$ref` sibling files); they go into the system prompt.
- Native structured output only for `openai`, `azure`, `bifrost`, `ollama`. `anthropic` and `vertex` get the schema in the system prompt (Vertex also gets `responseMimeType`, because its `responseSchema` is an OpenAPI subset). `mock` behaves like a non-native provider so tests see the instruction text.
- Response totals sum every attempt (tokens, cost, latency) because the run was charged for both. The ledger has one row per provider call. A call that fails (429, 5xx, rejected) spends nothing and writes no row.
- Bus data keys matching `token` are refused by `pkg/lib/bus`, so `com.forgeqa.ledger.appended` carries ids, kind, model, stage and `costUsdMicros` only (lesson written).
- A ledger append failure fails the call: the spend would otherwise be invisible to the budget.
- The default sink is `EventedSink{Inner: DBLedger}`; W-002's `ledger.Recorder` can be passed as `Inner` or `Options.Ledger` itself since the method is identical. The event is published by the sink, not by the router, so the Recorder is not double-publishing.
- Temperature: request value if non-zero, else the route's, else 0 for `qa-planner` and `qa-judge`, else 0.2. `max_tokens`: request, else route, else 4096.
- Error bodies from providers are dropped. `statusError` keeps the status only; a provider can echo the prompt.
- `QA_MODEL_DEBUG_DUMP` is honoured only when `QA_ENV=dev` (config `Env`), files are mode 0600.
- The `models` readiness check is registered as degradable: `Registry.RegisterDegradable` (append to `cmd/qa-api/ready.go`) makes a failing check show `degraded` and keeps `/readyz` at 200.
- The three HTTP routes are mounted by `registerRoutes` from two new `routeDeps` fields and answer 404 until the composition root fills them (see Blockers). Auth lines: GET viewer+, PUT and probe project_admin+, all project-scoped.
- The ticket text says the API contract lives in `forge-qa-ext.yaml`. That file is not seeded under `api/openapi/` (the generator reads the frozen copy under `FORGEQA/spec/openapi/`, which already lists `/v1/models/routes` and `/v1/models/probe` with empty `200` responses). Seeding a 300-line copy here would conflict with every other API ticket that does the same, so the request and response shapes are documented in the technical page and `api/openapi` and `packages/contracts` are untouched (see Open questions).
- `go.mod` is unchanged: `santhosh-tekuri/jsonschema` is reached only through `pkg/util/jsonschema`.

## Blockers
- None for the ACs. Composition, outside the lock units: `cmd/qa-api/router.go` (`loadRouterOptions`) must build `models.New(...)` with `DBRoutes`, `DBLedger`, `Budget` and a `ports.SecretResolver`, set `routeDeps.ModelRoutes` / `ModelProber`, and call `reg.RegisterDegradable("models", router.ReadyCheck())`. `cmd/qa-worker/wire.go` registers `ports.KindModels`, `KindBudget` and `KindLedgerSink` the same way. Until then the routes are unmounted and the router is used by stages through the port.
- seed-dev platform rows (P-014) must point the eight logical models at `mock` for a dev stack.

## Open questions
- Move the request and response schemas of `/v1/models/routes` and `/v1/models/probe` into the live `api/openapi/forge-qa-ext.yaml` and regenerate `packages/contracts` once that file is seeded by the first API ticket that needs it.

## Verification
- `go test -race -count=1 ./pkg/lib/models/... ./cmd/qa-api/...` -> ok (coverage of `pkg/lib/models` 81 % without Postgres).
- `go test -tags integration -race -count=1 ./pkg/lib/models/` against the compose Postgres (`postgres://forgeqa:forgeqa@localhost:5432/forgeqa`, migrations through 005) -> ok: `TestModels_AC1_Postgres_…`, `TestModels_AC3_Postgres_…`, `TestModels_AC6_Postgres_ResolutionOrderAndUpsert`.
- `make fmt-check vet lint forbidden` green; `golangci-lint run --build-tags integration ./pkg/lib/models/... ./cmd/qa-api/...` clean; `go test ./...` green; `go run ./cmd/docs-check` ok; `go mod verify` ok; `git diff origin/main -- go.mod go.sum` empty.
- AC-5 is not vacuous: the test fails if the router logged nothing, and the failing-call path runs through `RecordFailure`.

## Review
Diff stays in the lock units plus the append-only files named above. Risks: the budget estimate is deliberately pessimistic (the whole `max_tokens` is priced), so a run near the cap may be stopped a call early; a ledger failure after a successful provider call returns an error, so callers must surface it. Follow-ups: composition wiring, OpenAPI move, vertex and azure endpoints need a `Providers` override because they have no public default URL.
