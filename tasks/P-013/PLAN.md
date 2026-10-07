---
ticket: P-013
prompt: Implement P-013
branch: warp/P-013-FQA-363
status: building            # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T01:55
---
# P-013 — Model router: logical models, providers, JSON-mode, pricing, ledger, budgets

## Goal
`pkg/lib/models` gives every stage one `Router` (`ports.Models`) that resolves a logical model name to a provider route, calls the provider, enforces JSON mode, prices and ledgers each call and stops a run that would pass its USD budget; `GET/PUT /v1/models/routes` and `POST /v1/models/probe` expose it.

## Acceptance criteria → tests
| AC | Test name | Command (exactly as in the ticket) | Status |
|---|---|---|---|
| AC-1 | `TestModels_AC1_CompleteValidatesJSONAndLedgersTheCall` | `go test ./pkg/lib/models/... -run AC1` | todo |
| AC-2 | `TestModels_AC2_InvalidJSONRetriesOnceThenFails` | `go test ./pkg/lib/models/... -run AC2` | todo |
| AC-3 | `TestModels_AC3_BudgetStopsBeforeTheProviderIsCalled` | `go test ./pkg/lib/models/... -run AC3` | todo |
| AC-4 | `TestModels_AC4_RateLimitHonoursRetryAfter`, `TestModels_AC4_ThreeRateLimitsFail` | `go test ./pkg/lib/models/... -run AC4` | todo |
| AC-5 | `TestModels_AC5_PromptNeverReachesLogsSpansOrBus` | `go test ./pkg/lib/models/... -run AC5` | todo |
| AC-6 | resolution order, every adapter against httptest, JSON mode, pricing, ledger, budget, retry, handlers | `go test ./pkg/lib/models/... ./cmd/qa-api/handlers/models/...` | todo |

## Files (all inside my lock units or the append-only list)
- `pkg/lib/models/` — router, providers (bifrost/openai/azure share the OpenAI wire; anthropic; vertex; ollama; mock), routes + resolution, JSON mode, pricing, ledger sink, budget, metrics, debug dump, probe
- `cmd/qa-api/handlers/models/` — `GET/PUT /v1/models/routes`, `POST /v1/models/probe`, readiness check `models`
- `cmd/qa-api/routes.go`, `pkg/lib/auth/routes.go` — append-only: one mount line, three route-table lines
- `api/openapi/forge-qa-ext.yaml` — the three paths already exist; add request/response shapes (append-only: my entries)
- `docs/technical/contracts/CONFIG-KEYS.md` — add `QA_MODEL_DEBUG_DUMP` (my entry)
- `docs/technical/platform/model-router.md`
- `tasks/P-013/`

## Steps
- [ ] 1. Plan committed
- [ ] 2. Types, errors, logical names, routes + resolution (project → platform → env) — proves: AC-6 resolution
- [ ] 3. Provider interface, mock provider, OpenAI-wire adapter (bifrost, openai, azure), anthropic, vertex, ollama — proves: AC-6 adapters
- [ ] 4. Router: pricing, JSON mode + retry, retry/backoff on 429/5xx, ledger + bus event, metrics, debug dump — proves: AC-1, AC-2, AC-4, AC-5
- [ ] 5. Budget (`ports.Budget`) with ahead-of-call estimate, GORM ledger sink + reader + route store — proves: AC-3
- [ ] 6. HTTP handlers, route table, readiness probe — proves: handler tests
- [ ] Docs: technical page `docs/technical/platform/model-router.md`
- [ ] Verify: every AC command, `make check` Go gates, self-review of the full diff
- [ ] RESULT.json filled, PR opened

## Decisions
- `ModelRequest` has no project id and `pkg/common` is outside the locks. The project (and ticket, PR, skill refs) travel on the context: `models.WithWork(ctx, Work{...})`; when absent the project falls back to the `project_id` already on the request log fields (`pkg/util/log.ReqFields`). Without any project the ledger row cannot be written (`LedgerSink` requires one), so `Complete` returns `ports.ErrInvalid` before calling the provider. Source: ticket "ledger {project, run, …}" + `ports.LedgerSink`.
- Ledger `kind` is `model_call` (ticket and port conformance suite); `model` holds the logical name (migration 004 comment), the vendor model id is in the response only.
- The ticket's AC-3 prices a call at 0.02 USD before it is made, so `Budget` has `Check(ctx, runID)` (ports.Budget: spent already ≥ limit) and `CheckAhead(ctx, runID, estimate)` (spent + estimate > limit). The router uses `CheckAhead` with a worst-case estimate: input tokens ≈ bytes/4 at the input price plus the output cap at the output price. Output cap = request MaxTokens, else route max_tokens, else 4096.
- Budget limit: project `budget.perRunUsd` (via `ports.ConfigReader`) when set and > 0, else `QA_RUN_BUDGET_USD_MICROS_DEFAULT`, else 25 000 000.
- Each provider attempt that returns a body is ledgered, including the JSON-mode retry and an attempt whose JSON was invalid (AC-2). A request that fails at the transport/status level has no usage and no row. `resp` sums tokens and cost over the attempts; on `ErrInvalidJSON` the partial response is returned with the error.
- Retry on 429/5xx/network error uses `pkg/util/retry` (3 attempts) with `Retry-After` through `retry.AfterError`; 3 consecutive 429s end in `ErrRateLimited`. The budget is checked before each model attempt (first call and the JSON retry), not before a transport retry, which spends nothing.
- Route rows carry no endpoint or key. Endpoint and key reference come from `QA_MODEL_ENDPOINT` / `QA_MODEL_API_KEY_REF` for whichever provider the route names; `Config.Endpoints[provider]` overrides them per provider (tests, mixed deployments). The key is resolved per call through `ports.SecretResolver` and never stored.
- Bifrost sends the logical name as the OpenAI `model`; every other provider sends the route's `model`.
- Anthropic and Vertex have no JSON-schema mode in the request shape used here, so the schema is appended to the system prompt; OpenAI/Azure/Bifrost use `response_format: json_schema`; Ollama uses `format: <schema>`. The result is always validated by `pkg/util/jsonschema`. The schema is compiled from an in-memory fs per distinct schema text and cached.
- Temperature: request value, else route value, else 0 for qa-judge and qa-planner (per implementerNotes), else the provider default (omitted).
- Probe is side-effect free: it calls the provider with one output token and writes no ledger row, publishes no event, and does not consult the budget.
- Readiness: the `models` check is a function `models.ReadinessCheck(router)`; the readiness registry has only ok/failed, so "degraded" is expressed by the handler package returning a non-fatal `Degraded` result type that the wiring turns into a warning (see Blockers).

## Blockers
- Live wiring (the `models` readiness registration, constructing `Router` from `DATABASE_URL` and the secret resolver, calling `models.Mount` from the router) needs the process-level composition (`cmd/qa-api/server.go`, secrets resolver implementation) that belongs to other tickets. Built and tested instead: `models.Mount(r, Config{...})` registered in `registerRoutes` behind a nil guard, so it mounts only when the process supplies a `Router`.
- GORM-backed `RouteStore`, `LedgerSink` and spend reader are covered by an `integration`-tagged test; no Postgres on this runner, so it is compiled (`go vet -tags integration`) but not run here.

## Re-plans
<!-- none yet -->

## Verification
<!-- filled before the PR -->

## Review
<!-- filled before the PR -->
