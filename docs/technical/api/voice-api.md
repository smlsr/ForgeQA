---
title: Voice API
ticket: A-018
audience: technical
related: [P-008, P-018, V-001, V-002, V-003, V-004, V-007, A-011]
updated: 2026-10-07
---
# Voice API

`cmd/qa-api/handlers/voice` serves every `/v1/voice/*` route of qa-api: voice scenarios and their compile, run, replay and promote actions, the twoway route catalog, the artifact registry and route requests. The handlers sit over the engines in `pkg/lib/voice/*` through ports (`Synthesizer`, `Mixer`, `TwowayCompiler`, `ObjectStore`, `Runs`, `Approvals`), so the same code runs on the fakes in tests and on the real engines in a deployment.

Every route is behind a skill gate. A project that has not enabled the `twoway-voice-e2e` skill gets `403 {"code":"skill_disabled"}` on every voice route, so the console can hide the area.

## How it works

```mermaid
sequenceDiagram
  participant C as console / CLI
  participant G as skill gate
  participant H as voice handler
  participant S as Store
  participant E as engines (ports)
  C->>G: any /v1/voice/* request
  G->>G: Skills.Enabled(project, twoway-voice-e2e), cached 30 s
  alt skill off
    G-->>C: 403 skill_disabled
  else skill on
    G->>S: first request of the project: Seed(routes, sources) from voice.yaml
    G->>H: request
    H->>S: scenarios, routes, sources
    H->>E: compile: Synthesizer, Mixer, TwowayCompiler, ObjectStore
    H-->>C: response
  end
```

### Gate and seed

`Gate` asks `ports.Skills.Enabled` and keeps each answer for 30 seconds (`DefaultCacheTTL`). `Gate.HandleSkillChanged` is the bus handler for `com.forgeqa.skill.changed`: it drops the cached answer of the project in the event when `skillKey` is `twoway-voice-e2e`. `Mount` returns the gate so the composition root can subscribe it. With no `Skills` port the gate keeps every project disabled. A port error is `503 skills_unavailable` and is not cached.

The first request of an enabled project fills its catalog and registry from `voice.yaml` (`examples/.forge/qa/voice.yaml`, `e2e.twoway.routes` and `e2e.twoway.artifacts`). A route's `dest` is its twoway `user` (`12345-deepl`). Languages are reduced to their primary subtag, vendors to a sorted list, `ciEnabled` and `localEnabled` to `enabledIn`. A well-known path with a `valueType` also goes into the source's `fieldMap`. `Store.Seed` writes only when the project has neither routes nor sources, so a restart or a second replica never overwrites an edit. A seed file that cannot be read is logged as `voice_seed_unavailable` and leaves the catalog empty.

### Compile

`POST /v1/voice/scenarios/{id}/compile` runs four steps:

1. The route must be in the project's catalog (`422 unknown_route` otherwise) and the scenario must not be `needs_route` (`422 needs_route`).
2. Each turn with text is synthesized (`Synthesizer`, 8 kHz) and the clips are mixed into the call WAV (`Mixer`).
3. `TwowayCompiler` compiles and lints the template against the project's artifact registry. Any lint finding at level `error` is `422 lint_failed` with the findings in `lint`; nothing is stored.
4. The WAV and the template go to the object store under `voice/<projectId>/<scenarioId>/` and the scenario becomes `compiled`.

The response is `{wavKey, templateKey, lint[{level, rule, message}], audioLength, audioPackets}`. A finding the real compiler wrote as `rule: message` keeps its rule code (`no_numeric_not_equal`); a finding without a leading code is reported under the rule `lint`. Unexpressible expectations are warnings under the rule `unexpressible`.

### Run, replay, promote

- `POST …/run` needs a compiled scenario (`409 not_compiled`). It starts a fresh run with `Runs.Start` for the ticket `voice:<scenarioId>` and answers `202 {runId, scenarioId, ticketRef, status}`. The per-ticket lock makes a second run of the same scenario `409 run_locked`. A body `{"runId", "ticketRef"}` attaches the scenario to an existing run of that ticket (checked with `Runs.History`) instead of starting one.
- `GET …/replay` serves the page of the last run from the `ReplaySource`, with the content security policy and nonce the renderer chose (`replay.Output.Headers`): no inline script without the nonce.
- `POST …/promote` hands the compiled scenario to the `Promoter`, which opens the suite-promotion pull request, and answers `201 {prUrl}`. The scenario becomes `promoted`.

An engine that is not wired answers `501 {"code":"not_implemented"}`; scenario, route and registry CRUD keep working.

### Route requests

`POST /v1/voice/route-requests {dest, features, flags, languages, reason}` opens an approval of kind `route_request` through `ports.Approvals` (subject = `dest`, state `pending`) and returns `201 {approvalId, kind, state, markdown}`. The approval payload holds the request and the same markdown. The markdown is for the dev team: when the dest is already in the catalog it lists only the features and languages the route lacks. Free text is flattened to one line with backticks removed.

## Interfaces

| Kind | Name | Roles | Notes |
|---|---|---|---|
| HTTP | `GET /v1/voice/scenarios` | read | `{items, nextCursor}`, `limit`, `cursor` |
| HTTP | `POST /v1/voice/scenarios` | qa | 201; body checked against `schemas/voice-scenario.json`, then the scenario rules; 422 `invalid_scenario` (with `issues[]`) or `unknown_route` |
| HTTP | `GET`/`PUT`/`DELETE /v1/voice/scenarios/{id}` | read / qa | `PUT` replaces the timeline and returns the scenario to `draft` |
| HTTP | `POST …/{id}/compile` | qa | 200, 422 `lint_failed` / `unknown_route` / `needs_route`, 501 |
| HTTP | `POST …/{id}/run` | qa | 202, 409 `not_compiled` / `run_locked`, 404 `run_not_found`, 501 |
| HTTP | `GET …/{id}/replay` | read | HTML, 404 `no_replay`, 501 |
| HTTP | `POST …/{id}/promote` | approver | 201 `{prUrl}`, 409 `not_compiled`, 501 |
| HTTP | `GET`/`POST /v1/voice/routes`, `PUT …/{dest}` | read / project_admin | catalog; 409 on a duplicate dest, 404 on an unknown one |
| HTTP | `GET`/`POST /v1/voice/artifact-sources` | read / project_admin | registry; a new source is usable at once by the compiler |
| HTTP | `POST /v1/voice/route-requests` | qa | 201, 422 `invalid_request` |
| Go | `voice.Mount(r, Config) *Gate` | | registered in `cmd/qa-api/routes.go` |
| Go | `Store`, `Promoter`, `ReplaySource` | | `MemStore`, `GormStore`; the other two are injected |

Roles are listed in `pkg/lib/auth/routes.go`. Tenant and project come from the token and `X-Forge-Project`, never from the body.

## Data

| Table | Use |
|---|---|
| `qa_voice_scenarios` | `timeline` (`schemas/voice-scenario.json`), `route`, `status` (draft, compiled, run, promoted), `wav_key`, `template_key`, `last_run_id` |
| `qa_voice_routes` | the route catalog, unique per project and `dest` |
| `qa_voice_artifact_sources` | the artifact registry, unique per project and `source` |

`GormStore` runs every call in one `WithTenant` transaction, so row level security applies. There is no migration in this ticket. Without `DATABASE_URL` (a dev run) the handlers use `MemStore`.

## Configuration

| Key | Default | Scope | Secret |
|---|---|---|---|
| `voice.Config.SeedFile` | `examples/.forge/qa/voice.yaml` | process | no |
| `voice.Config.CacheTTL` | 30 s | process | no |

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| Skills port missing or answers `false` | 403 `skill_disabled` | nothing is logged |
| Skills port errors | 503 `skills_unavailable`, answer not cached | `voice_skill_check_failed` |
| Seed file unreadable | catalog stays empty, CRUD works | `voice_seed_unavailable` |
| Engine not wired | 501 `not_implemented` for the action | none |
| Lint error | 422 `lint_failed`, WAV and template are not stored | the findings in the response |
| Synthesis, mixing or storage fails | 500 `internal`, scenario unchanged | `handler_error` with the cause |
| A skill change arrives late | the gate follows after at most 30 s | none |

## Observability

Lines carry the request fields (`service`, `module`, `req_id`, `tenant_id`, `project_id`). Events: `voice_seeded` (counts only), `voice_seed_unavailable`, `voice_skill_check_failed`. Turn text, WAV bytes and templates are never logged.

## Run and test locally

```bash
go test ./cmd/qa-api/... -run Voice
make schema && DATABASE_URL=postgres://forgeqa:forgeqa@localhost:5432/forgeqa?sslmode=disable \
  go test -tags integration ./cmd/qa-api/handlers/voice -run Gorm
```
