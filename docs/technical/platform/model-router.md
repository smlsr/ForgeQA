---
title: Model router
ticket: P-013
audience: technical
related: [P-007, P-010, P-018, P-014, W-002]
updated: 2026-10-07
---
# Model router

`pkg/lib/models` implements `ports.Models`. Stages call a logical model (`qa-planner`, `qa-judge`, `qa-author`, `qa-analyst`, `qa-voice-writer`, `qa-researcher`, `qa-explorer`, `qa-embed`) and never a vendor SDK, so Forge can route through Bifrost while a standalone install talks to OpenAI, Anthropic, Vertex, Azure or Ollama. Every provider call is checked against the run budget before it is made and ledgered after it answers. Prompt and completion bodies are never logged, traced or put on the bus.

## How it works

```mermaid
flowchart TD
  stage[stage or skill] -->|"Complete(ctx with Scope, req)"| router[models.Router]
  router --> resolve{resolve logical}
  resolve -->|1 project row| routes[(qa_model_routes)]
  resolve -->|2 platform default row| routes
  resolve -->|3 QA_MODEL_PROVIDER| env[env default]
  router --> budget[Budget.CheckEstimate]
  budget -->|spent + estimate over limit| stop[ErrBudgetExceeded + forgeqa_budget_stops_total]
  budget --> retry[retry: 429 and 5xx, Retry-After]
  retry --> prov{{provider adapter}}
  prov --> json{JSON schema?}
  json -->|invalid, first time| prov
  json -->|invalid, second time| bad[ErrInvalidJSON]
  prov --> ledger[LedgerSink.Append: model_call]
  ledger --> db[(qa_work_ledger)]
  ledger --> bus[com.forgeqa.ledger.appended]
```

**Scope.** `common.ModelRequest` has no project, so the caller puts one on the context with `models.WithScope(ctx, Scope{ProjectID, RunID, TicketRef, PRRef, SkillKey})`. Empty fields fall back to the log fields set by `log.WithReq`. A call with no project returns `ErrInvalid`: a ledger row needs one.

**Resolution.** For a project and a logical name the router takes the project's own `qa_model_routes` row, else the platform default row (`project_id` NULL, seeded by seed-dev pointing at `mock`), else an env default built from `QA_MODEL_PROVIDER` with the logical name as model and no prices. With none of these the call fails with `ErrNoRoute`. A name that is not a logical model is `ErrInvalid`.

**Providers.** One interface, seven adapters. Each reports `NativeJSON()`; when it is false (anthropic, vertex, mock) the router appends the schema to the system prompt instead.

| Provider | Wire format | Auth | JSON mode |
|---|---|---|---|
| `bifrost` | OpenAI chat completions at `QA_MODEL_ENDPOINT`; the route model (the logical name for env defaults) is passed through | `Authorization: Bearer` | `response_format` json_schema |
| `openai` | `/v1/chat/completions`, `/v1/embeddings` | Bearer | json_schema |
| `azure` | `/openai/deployments/{model}/…?api-version=` (route model = deployment) | `api-key` | json_schema |
| `anthropic` | `/v1/messages` | `x-api-key`, `anthropic-version` | schema in the system prompt; no embeddings |
| `vertex` | `{endpoint}/models/{model}:generateContent` and `:predict` | Bearer access token | `responseMimeType` + schema in the system prompt |
| `ollama` | `/api/chat`, `/api/embed` | optional Bearer | `format` = schema |
| `mock` | in memory; fixtures keyed by `PromptHash` | none | schema in the system prompt |

The API key is a secret reference (`QA_MODEL_API_KEY_REF`, for example `store:model`) resolved through `ports.SecretResolver` on every call and registered with the log redactor. A reference with no resolver, or an unknown one, fails before any request is sent.

**JSON mode.** `req.JSONSchema` is either inline JSON Schema text (starts with `{`) or the name of an embedded `schemas/<name>.json`. The reply is unfenced, compacted and validated with `pkg/util/jsonschema`. On failure the router retries once: it appends the assistant reply and a user message holding the validation error (pointers and rule text, never values) and calls again. A second failure returns `ErrInvalidJSON`. Both attempts are ledgered and the response totals both. A schema that does not compile is `ErrInvalid` before any call.

**Pricing.** `CostUsdMicros = ceil(tokensIn × price_in / 1000) + ceil(tokensOut × price_out / 1000)` from the route's `price_in_micros_per_1k` and `price_out_micros_per_1k`; a route with no prices costs 0. Token counts come from the provider's usage fields.

**Budget.** Before every provider call (including the JSON retry) the router calls `Budget.CheckEstimate(ctx, runID, estimate)`. The estimate prices the prompt at four characters per token plus the whole `max_tokens` allowance. The call is refused with `ErrBudgetExceeded`, no request is made and `forgeqa_budget_stops_total{project_id}` increments when `spent + estimate > limit`. The limit is the project's `budget.perRunUsd` (through `Budget.Limit`) or `QA_RUN_BUDGET_USD_MICROS_DEFAULT` (default 25 000 000 micros). `Budget.Check(ctx, runID)` is the `ports.Budget` form: it fails once `spent >= limit`. Spend is the sum of `qa_work_ledger.cost_usd_micros` for the run. Calls without a run id are not budget-gated. The calling stage marks the run RISK with reason `budget`.

**Retries.** A 429 or 5xx (or a network error) is retried up to three tries in total with `pkg/util/retry`: exponential backoff from 250 ms, never shorter than the provider's `Retry-After`. Three 429s return `ErrRateLimited`, three 5xx `ErrProviderUnavailable`. Other 4xx answers are `ErrProviderRejected` and are not retried. The response body of a failed request is dropped, because a provider may echo the prompt.

**Ledger.** `models.LedgerSink` (`Append(ctx, common.LedgerEntry)`) is defined here; W-002's `ledger.Recorder` implements the same method. `DBLedger` inserts into `qa_work_ledger` as the entry's project (`WithSystem`, so row level security applies) and `EventedSink` wraps any sink and publishes `com.forgeqa.ledger.appended` (`projectId`, `runId`, `kind`, `costUsdMicros`, plus `model` and `stage`). A failed publish is logged and does not fail the append. The row is `kind=model_call`, `model` = the logical name, tokens, cost, wall milliseconds, `stage`, `ticket_ref`, `pr_ref`, `skill_key`. A rate-limited or failed call spends nothing and writes no row.

## Interfaces

Go, `package models`:

| Symbol | Purpose |
|---|---|
| `New(Options) (*Router, error)` | `Options{Config, Routes, Providers, Secrets, Ledger, Budget, Clock, Logger}`; `Ledger` is required |
| `(*Router).Complete / Embed` | `ports.Models` |
| `(*Router).Probe / ProbeAll(ctx, projectID[, logical])` | one-token completion per logical model with latency; no retry, budget, ledger or event |
| `(*Router).ReadyCheck()` | probes `qa-planner` on the platform route; returns an error when it fails |
| `RouteStore` (`MemoryRoutes`, `DBRoutes`) | `Find`, `List`, `Upsert` on `qa_model_routes` |
| `Resolver{Store, Defaults}` | `Resolve`, `Effective` |
| `Budget{Spend, DefaultMicros, Limit}` | `Check`, `CheckEstimate` |
| `LedgerSink`, `SpendReader`, `MemoryLedger`, `DBLedger`, `EventedSink` | ledger |
| `Provider`, `Mock`, `NewOpenAI`, `NewBifrost`, `NewAzure`, `NewAnthropic`, `NewVertex`, `NewOllama` | adapters |
| `PromptHash(req)` | sha256 of logical, system and messages; the same function as `fakes.PromptHash` |
| `ErrInvalidJSON`, `ErrBudgetExceeded`, `ErrNoRoute`, `ErrInvalid` | the `ports` sentinels |
| `ErrRateLimited`, `ErrProviderUnavailable`, `ErrProviderRejected`, `ErrUnsupported` | router errors |

HTTP (`cmd/qa-api/handlers/models`, project from `X-Forge-Project`):

| Route | Roles | Behaviour |
|---|---|---|
| `GET /v1/models/routes` | viewer and above | `{items:[{logical, provider, model, maxTokens?, temperature?, priceInMicrosPer1k, priceOutMicrosPer1k, source}]}`, the effective route of every logical model; `source` is `project`, `platform` or `env` |
| `PUT /v1/models/routes` | project_admin and above | body `{routes:[…]}` upserts the project's own rows (one per logical name), answers like GET; an unknown logical model or provider, an empty model, a negative price or a duplicate is 422 and nothing is written |
| `POST /v1/models/probe` | project_admin and above | optional body `{logical}`; `{items:[{logical, provider, model, ok, latencyMs, error?}]}`; `error` is a short code, never a provider message |

The route handlers are mounted by `registerRoutes` only when `routeDeps.ModelRoutes.Store` (and `ModelProber`) are set. The composition root builds them once it has the pool: `models.New(...)`, then `reg.RegisterDegradable("models", router.ReadyCheck())`. `Registry.RegisterDegradable` reports a failing check as `degraded` and keeps `/readyz` at 200.

## Data

Reads and writes `qa_model_routes` and `qa_work_ledger` (migration 004); no migration of its own. A project row wins over the platform row; `UNIQUE (project_id, logical)` makes `PUT` an update. Platform rows are writable by the table owner only (005_rls).

## Config keys

| Key | Default | Effect |
|---|---|---|
| `QA_MODEL_PROVIDER` | `bifrost` | provider of a logical model that no route row serves |
| `QA_MODEL_ENDPOINT` | `http://bifrost:8080` | base URL of that provider |
| `QA_MODEL_API_KEY_REF` | `store:model` | secret reference of the API key |
| `QA_RUN_BUDGET_USD_MICROS_DEFAULT` | `25000000` | per-run budget when the project sets no `budget.perRunUsd` |
| `QA_MODEL_DEBUG_DUMP` | (empty) | directory; each attempt's request and reply are written there as mode 0600 files. Honoured only when `QA_ENV=dev`. Local disk only. |

Default token windows: `qa-planner` 200k, `qa-judge` 64k, `qa-author` 200k (1m optional), `qa-analyst` 200k, `qa-voice-writer` 200k, `qa-researcher` 200k, `qa-explorer` 200k, `qa-embed` (embedding). Temperature defaults to 0 for `qa-planner` and `qa-judge`, 0.2 otherwise; a route value or a request value overrides it. `max_tokens` is the request's, else the route's, else 4096.

## Failure modes

| Situation | Result |
|---|---|
| no project on the context, no messages, unknown logical name | `ErrInvalid`, nothing sent |
| no route and no `QA_MODEL_PROVIDER`, or a route naming an adapter that is not configured | `ErrNoRoute` |
| run would pass its budget | `ErrBudgetExceeded`, no provider request, `forgeqa_budget_stops_total` +1 |
| 429 three times | `ErrRateLimited`; 5xx or network error three times: `ErrProviderUnavailable` |
| reply invalid against the schema twice | `ErrInvalidJSON`; both attempts are ledgered |
| ledger append fails after the provider answered | the call fails with the ledger error (the money is spent but untracked, so the caller must not treat it as success) |
| bus publish fails | logged `ledger_event_publish_failed`; the call succeeds |
| `qa-planner` probe fails | `readyz` shows `models: degraded`, status stays 200 |

## Observability

- Metrics: `forgeqa_model_tokens_total{model, direction}`, `forgeqa_stage_cost_usd_micros{stage, model}` (`model` is the logical name), `forgeqa_budget_stops_total{project_id}`; dashboard forge-qa / cost, alert on budget stop.
- One `model_call` info line per provider call with logical, provider, model id, stage, tokens, cost, wall ms and the standard fields (`service`, `module`, `req_id`, `tenant_id`, `project_id`, `run_id`). No bodies.
- One span `models.complete` or `models.embed` (module `worker`) with `project_id` and `stage`; failures use `RecordFailure` with a short `error_code`.
- `TestModels_AC5_PromptTextNeverReachesLogsSpansOrBusEvents` greps logs, spans and bus events for a sentinel.

## How to run it

```sh
go test ./pkg/lib/models/... ./cmd/qa-api/handlers/models/...
# with the compose Postgres and db/migrations applied (make compose-up schema):
go test -tags integration ./pkg/lib/models/...
```

Point a dev stack at the mock by seeding platform rows with provider `mock`; the mock answers `ok` (or `{}` in JSON mode) for any prompt without a fixture.
