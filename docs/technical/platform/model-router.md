---
title: Model router
ticket: P-013
audience: technical
related: [P-007, P-010, P-014, P-018, W-002]
updated: 2026-10-07
---
# Model router

`pkg/lib/models` implements the `ports.Models` and `ports.Budget` ports. A stage or skill asks for a logical model (`qa-planner`, `qa-judge`, `qa-author`, `qa-analyst`, `qa-voice-writer`, `qa-researcher`, `qa-explorer`, `qa-embed`) and gets text or validated JSON back. It never sees a vendor SDK, a vendor model id or an API key, so the same stage code runs through Forge's Bifrost gateway or straight against OpenAI, Anthropic, Vertex, Azure OpenAI or Ollama. Every call is priced, written to the work ledger and checked against a per-run USD budget.

## How it works

```mermaid
sequenceDiagram
  participant S as stage
  participant R as Router.Complete
  participant B as Budget
  participant P as provider adapter
  participant L as LedgerSink
  participant Q as qa-bus
  S->>R: ModelRequest (logical, messages, JSONSchema?)
  R->>R: resolve route: project row, platform row, env default
  loop one attempt, two when a schema is set
    R->>B: CheckAhead(run, estimated cost)
    B-->>R: ok, or ErrBudgetExceeded (no provider call is made)
    R->>P: Chat (retry on 429, 5xx, network; honours Retry-After)
    P-->>R: text, tokens in, tokens out
    R->>L: Append model_call row (tokens, cost, wall ms)
    R->>Q: com.forgeqa.ledger.appended
    R->>R: validate JSON against the schema
  end
  R-->>S: ModelResponse, or ErrInvalidJSON
```

**Route resolution.** The route for a logical model is the first hit of: the project's own `qa_model_routes` row, the platform default row (`project_id` NULL), then the environment default (`QA_MODEL_PROVIDER`, with the logical name as the model and no prices). No hit is `ErrNoRoute`. The project comes from the context: `models.WithWork(ctx, models.Work{ProjectID, TicketRef, PRRef, SkillKey})`, and falls back to the `project_id` of the request log fields. A call without a project returns `ports.ErrInvalid` before anything is sent, because a ledger row needs one. The run comes from `ModelRequest.RunID`, else the run on the log fields.

**Providers.** Each adapter speaks one wire format and returns a `*StatusError` (status and `Retry-After`, never the body) for a non-2xx answer.

| Provider | Wire | Model field | JSON mode | Embeddings |
|---|---|---|---|---|
| `bifrost` | OpenAI chat completions | the logical name (Bifrost maps it) | `response_format: json_schema` | yes |
| `openai` | OpenAI chat completions | route `model` | `response_format: json_schema` | yes |
| `azure` | OpenAI on `/openai/deployments/<model>/…?api-version=`, `api-key` header | route `model` is the deployment | `response_format: json_schema` | yes |
| `anthropic` | Messages API | route `model` | schema appended to the system prompt | no (`ErrUnsupported`) |
| `vertex` | Gemini `generateContent` | route `model` | `responseMimeType` plus schema in the system instruction | yes (`:predict`) |
| `ollama` | `/api/chat` | route `model` | `format: <schema>` | yes (`/api/embed`) |
| `mock` | in process | n/a | fixture text | deterministic 8-dimension vectors |

The endpoint and credential come from `QA_MODEL_ENDPOINT` and `QA_MODEL_API_KEY_REF` for whichever provider a route names; `Config.Endpoints[provider]` overrides them per provider. The key reference is resolved through `ports.SecretResolver` on every call and is never stored. OpenAI and Anthropic and Ollama have vendor default base URLs; Bifrost, Azure and Vertex need an endpoint or the route fails with `ErrNotConfigured`.

**The mock provider** answers from fixtures keyed by the SHA-256 of the system text and messages (`models.PromptHash`). `On(hash, replies…)` serves replies in order and repeats the last; `Default(replies…)` covers every other prompt. A seeded dev database points the platform default rows at `mock` (P-014).

**JSON mode.** With `JSONSchema` set, the answer is stripped of a Markdown fence and validated with `pkg/util/jsonschema`. When it fails, the router makes exactly one more attempt with the bad answer replayed as an assistant turn and the validation error (JSON pointers and rule text, never values) as a user turn. A second failure returns `ErrInvalidJSON` together with the partial response. A schema that does not compile is `ports.ErrInvalid` and no call is made.

**Pricing.** `cost = ceil((tokensIn × price_in + tokensOut × price_out) / 1000)` in USD micros, from the route's `price_in_micros_per_1k` and `price_out_micros_per_1k`. `ModelResponse` sums every attempt of the call.

**Ledger.** Each attempt that returned a body appends one `qa_work_ledger` row through `models.LedgerSink`: `kind = model_call`, `model` = the logical name, stage, run, ticket, PR, skill, tokens, cost and wall ms, then publishes `com.forgeqa.ledger.appended` (`projectId`, `runId`, `kind`, `costUsdMicros`). `GormLedger` is the default sink; the pipeline's `pkg/lib/ledger.Recorder` (W-002) satisfies the same one-method interface. A request that failed with no answer has no usage and no row. A ledger failure after a paid call is returned to the caller, so spend is never silently lost.

**Budget.** `Budget.Check(ctx, runID)` (the port) fails once the run's ledger total has reached the limit. The router calls `Budget.CheckAhead(ctx, runID, estimate)` before each model attempt, including the JSON retry, which fails when `spent + estimate > limit`. The estimate is the worst case: the prompt at four bytes per token at the input price, plus the output cap at the output price (request `MaxTokens` bounded by the route's, else 4096). A refusal returns `ErrBudgetExceeded`, makes no provider request and increments `forgeqa_budget_stops_total{project_id}`; the stage marks the run RISK with reason `budget`. The limit is the project's `budget.perRunUsd`, else `QA_RUN_BUDGET_USD_MICROS_DEFAULT` (25 000 000 = 25 USD). A call with no run id (an embedding for a one-off tool) is not budgeted.

**Retries.** 429, 5xx and connection errors are retried up to three attempts in total through `pkg/util/retry`, with exponential backoff and at least the provider's `Retry-After`. Three 429s in a row end in `ErrRateLimited`; other failures end in `ErrProvider`; a 4xx other than 429 is not retried.

**Temperature.** The request's value if it is above zero, else the route's, else `0` for `qa-judge` and `qa-planner`, else the provider's default.

**Prompts are never observed.** Prompt and completion text is never logged, never attached to a span (only `stage`, `project_id` and `error_code` are) and never published. Provider error bodies are discarded unread because vendors echo prompts. `QA_MODEL_DEBUG_DUMP=<dir>` writes each prompt and answer to that local directory (mode 0600), and only when `QA_ENV=dev`.

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| Port | `ports.Models` | `Router.Complete`, `Router.Embed` |
| Port | `ports.Budget` | `Budget.Check`; `CheckAhead` is the router's pre-call form |
| Go | `models.LedgerSink` | `Append(ctx, common.LedgerEntry)`; `GormLedger`, `MemoryLedger` |
| Go | `models.RouteStore` | `GormRouteStore`, `MemoryRouteStore` |
| Go | `Router.Probe`, `Router.ReadinessCheck` | one-token probe per logical model, no side effects |
| HTTP | `GET /v1/models/routes` | effective route per logical model with its `source` (`project`, `platform`, `env`); role viewer and up |
| HTTP | `PUT /v1/models/routes` | replaces the project's own routes; role project_admin; 422 on an unknown logical or provider, a missing model, a negative price or a duplicate |
| HTTP | `POST /v1/models/probe` | body `{"logicals": […]}` optional; returns `{"results": [{logical, provider, model, ok, latencyMs, error?}]}`; role project_admin |
| Bus | `com.forgeqa.ledger.appended` | one per ledgered call |

All three HTTP routes need the `X-Forge-Project` header and never return a key reference or a provider body. `error` in a probe result is a class: `no_route`, `not_configured`, `rate_limited`, `provider_error`, `unsupported`, `canceled`.

## Data

Reads and writes `qa_model_routes` (`project_id` NULL is the platform default; a project's rows are replaced as a set) and appends to `qa_work_ledger` (migration 004). Both go through `db.WithSystem`, so row level security scopes them to the project's tenant. No migration.

## Configuration

| Key | Default | Scope | Secret |
|---|---|---|---|
| `QA_MODEL_PROVIDER` | `bifrost` | worker | |
| `QA_MODEL_ENDPOINT` | `http://bifrost:8080` | worker | |
| `QA_MODEL_API_KEY_REF` | `store:model` | worker | yes |
| `QA_RUN_BUDGET_USD_MICROS_DEFAULT` | `25000000` | worker | |
| `QA_MODEL_DEBUG_DUMP` | off | worker | |

`models.ConfigFromEnv(os.Getenv)` reads them. Project config `budget.perRunUsd` overrides the budget through `models.ConfigLimit(ports.ConfigReader, default)`.

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| Run is at or near its budget | `ErrBudgetExceeded` before the call; no provider request | `forgeqa_budget_stops_total` rises; the stage marks the run RISK, reason `budget` |
| Provider answers 429 | waits the `Retry-After` (or the backoff), retries; after the third 429 returns `ErrRateLimited` | `rate_limited` in a probe; the stage retries or fails |
| Provider answers 5xx or is unreachable | retries twice with backoff, then `ErrProvider` | `provider_error`; the error text names the provider and the status only |
| Answer fails the JSON schema twice | `ErrInvalidJSON` with the partial response; both attempts are ledgered | the stage fails or asks again |
| Route names a provider with no endpoint or key | `ErrNotConfigured` | `not_configured` in a probe |
| No route for the logical model | `ErrNoRoute` | `no_route` in a probe |
| Ledger write fails after a paid call | the call returns the response and the error | the stage fails; nothing is lost silently |
| Bus publish fails | logged as a warning; the call succeeds | `ledger_event_not_published` |

## Observability

Counters through `pkg/util/otel`: `forgeqa_model_tokens_total{model,direction}`, `forgeqa_stage_cost_usd_micros{stage,model}`, `forgeqa_budget_stops_total{project_id}` (dashboard forge-qa / cost, alert on a budget stop). Each call is one `models.complete` span (module `stages`) with `project_id`, `stage` and `error_code`. A debug-level `model_call` log line carries the logical name, provider, token counts, cost and latency, plus the request fields (`req_id`, `tenant_id`, `project_id`) from the context logger.

`Router.ReadinessCheck()` probes `qa-planner` on the platform and environment routes. It is meant for a non-fatal `models` readiness entry: a failure should show as degraded, not take the process out of rotation.

## Run and test locally

```bash
go test ./pkg/lib/models/... ./cmd/qa-api/handlers/models/...
# GORM stores against Postgres (make compose-up && make schema):
go test -tags integration ./pkg/lib/models/ -run Gorm
```

Every adapter is tested against an `httptest` fake, so no vendor is called. To try the mock end to end, build a router with `models.NewRouter(models.Options{Routes: models.NewMemoryRouteStore(...), Providers: map[string]models.Provider{"mock": mock}})` and call it with a context from `models.WithWork`.
