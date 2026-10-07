---
title: Voice API
ticket: A-018
audience: technical
related: [P-008, P-018, V-001, V-004, V-007]
updated: 2026-10-07
---
# Voice API

`cmd/qa-api/handlers/voice` serves every `/v1/voice/*` route of qa-api: voice scenarios and their compile, run, replay and promote actions, the route catalog, the artifact registry and route requests. The Voice Scenario Studio and the CLI call it. It is a thin layer over the voice packages in `pkg/lib/voice/*`, reached through the ports in `pkg/lib/ports`.

## How it works

```mermaid
sequenceDiagram
  participant C as Studio or CLI
  participant G as requireSkill gate
  participant H as voice handler
  participant S as Store
  participant P as ports
  C->>G: GET/POST /v1/voice/... (X-Forge-Project)
  G->>P: Skills.Enabled(project, twoway-voice-e2e), cached 30 s
  alt skill disabled
    G-->>C: 403 {code: skill_disabled}
  else enabled
    G->>S: SeedCatalog (first request only, no-op when rows exist)
    G->>H: next
    H->>S: scenarios, routes, artifact sources
    H->>P: Synthesizer, Mixer, TwowayCompiler, ObjectStore, Runs, Replay, Approvals
    H-->>C: response
  end
```

1. **Middleware.** The request has already passed `Bearer`, `Project` and `Require`, so the project is verified and the caller's role is checked against `auth.Routes` (`pkg/lib/auth/routes.go`). Every route needs `X-Forge-Project`; without it the answer is 400.
2. **Gate.** `requireSkill` asks `Skills.Enabled(project, "twoway-voice-e2e")`. The answer, enabled or not, is cached per project for 30 seconds (`Config.SkillTTL`). A disabled project gets `403 {"code":"skill_disabled"}` on every route, known or not, so the routes stay hidden. A skill lookup that fails is a 500, never an open gate.
3. **Cache invalidation.** `API.HandleSkillChanged` is the `bus.Handler` for `com.forgeqa.skill.changed`; an event for `twoway-voice-e2e` drops that project's cached answer. `API.InvalidateSkill(projectID)` does the same by hand. Until a process subscribes the handler, the 30 second TTL bounds how stale an answer can be.
4. **Seeding.** The first request that finds the skill enabled calls `Store.SeedCatalog` with the catalog read from `examples/.forge/qa/voice.yaml` (`Config.Catalog`, default `DefaultSeedPath`). The seed inserts only when the project has no route and no artifact source, so enabling the skill again never overwrites an edit. A route's `dest` is its `user` (`12345-deepl`), its languages are the primary subtags of the source and target language, and `enabledIn` lists `ci` and `local` from `ciEnabled` and `localEnabled`. A seed file that cannot be read is logged as `voice_seed_unavailable` and leaves the catalog empty.

### Routes

| Method and path | Role | Result |
|---|---|---|
| `GET /v1/voice/scenarios` | viewer | `200 {items, nextCursor}`, paged with `?limit` and `?cursor` |
| `POST /v1/voice/scenarios` | qa | `201` the scenario, status `draft`, `Location` header |
| `GET`, `PUT`, `DELETE /v1/voice/scenarios/{id}` | viewer, qa, qa | `200`, `200`, `204` |
| `POST /v1/voice/scenarios/{id}/compile` | qa | `200 {wavKey, templateKey, lint, audioLength, audioPackets}` or `422` |
| `POST /v1/voice/scenarios/{id}/run` | qa | `202 {runId, status, scenarioId}` |
| `GET /v1/voice/scenarios/{id}/replay` | viewer | `200` HTML with a strict CSP |
| `POST /v1/voice/scenarios/{id}/promote` | qa | `201 {prUrl}` |
| `GET`, `POST /v1/voice/routes` | viewer, project_admin | route catalog |
| `PUT /v1/voice/routes/{dest}` | project_admin | replaces features, languages, vendors, requiredSecrets, enabledIn, costClass, greetingLeadInMs |
| `GET`, `POST /v1/voice/artifact-sources` | viewer, project_admin | artifact registry |
| `POST /v1/voice/route-requests` | qa | `201 {id, kind, subject, state, markdown}` |

Every role also admits the roles above it (`auth.RolesRead`, `RolesRun`, `RolesProjectAdmin`).

### Scenarios

A body is validated in this order, and the first failure answers:

1. JSON shape (`httpx.DecodeJSON` strict, 1 MiB): 400 `bad_request`.
2. `schemas/voice-scenario.json` and the rules the schema cannot say (`scenario.ValidateTimeline`: language tags, DTMF digits, overlap needing `startMs`, the operation vocabulary of each source, no numeric `!=` against a number): `422 {"code":"invalid_scenario","issues":[{path,message}]}`.
3. The route is in the project's catalog: `422 {"code":"unknown_route"}`.

`id` is taken from the body (letters, digits, `.`, `_`, `-`) or generated as a ULID; a taken id is 409. A `PUT` replaces the scenario. A changed timeline resets `status` to `draft` and clears `wavKey` and `templateKey`; an identical timeline keeps them. The status moves `draft` → `compiled` → `run` → `promoted`.

### Compile

```mermaid
flowchart LR
  A[scenario] --> B[Synthesizer: one clip per turn]
  B --> C[Mixer: stereo WAV]
  C --> D[TwowayCompiler + artifact registry]
  D -->|lint errors| E[422 lint_failed]
  D -->|no errors| F[ObjectStore: wav and template]
  F --> G[status compiled, 200]
```

The route must still be in the catalog (`unknown_route` otherwise). The artifact registry passed to the compiler is the project's `qa_voice_artifact_sources` rows, so a new source registered through `POST /v1/voice/artifact-sources` compiles at once. The compiler's findings come back as `lint: [{level, rule, message}]`; the rule is the code before the first `: ` of the compiler's text (`no_numeric_not_equal`, `value_type_required`), `unexpressible` for an expectation no source can carry, and `lint` for text without a code. Any `error` finding makes the answer `422 {"code":"lint_failed","lint":[...]}`, stores nothing and leaves the scenario as it was. Warnings are returned with a 200.

Objects are written under `voice/<project>/<scenario>/`: `<scenario>.wav` and `<scenario>.template.json`. `audioLength` is the WAV duration in seconds and `audioPackets` is the number of 20 ms packets.

### Run, replay, promote

- **Run.** The scenario must be compiled (`409 not_compiled`). Without a body the handler calls `Runs.Start` with `mode: fresh`, `trigger: manual` and the ticket reference `voice:<scenario id>`. `common.RunOptions` has no `voiceScenarioId`, so the ticket reference carries the link; the pipeline reads the scenario from it. A body `{"runId": "..."}` attaches the scenario to that existing run instead and starts nothing. Either way `lastRunId` is stored. A run already active for the scenario answers `409`.
- **Replay.** The page comes from `Replay.Render` over the scenario's last call result, read from `voice/<project>/<scenario>/result.json` in the object store by `ObjectResults` (a `Config.Results` can supply another source). No result is `404 no_result`. The response carries `Content-Security-Policy: default-src 'none'; script-src 'nonce-N'; style-src 'nonce-N'; img-src data:; media-src https: blob:; connect-src 'none'; ...` with a fresh nonce per response, `X-Content-Type-Options: nosniff` and `Cache-Control: private, no-store`. A renderer that emits inline script or style reads the nonce with `voice.NonceFrom(ctx)`.
- **Promote.** `Config.Promoter` opens the suite-promotion pull request for a compiled scenario and returns its URL; the scenario becomes `promoted`. The pull request is limited to test paths by the promoter.

### Route requests

`POST /v1/voice/route-requests {dest, features, flags, languages, reason}` opens an approval of kind `route_request` through `ports.Approvals.Request`, with the dest as subject. The payload holds the request and `markdown`, a rendering for the dev team (`RenderRouteRequest`). Every caller-supplied value is flattened to one line and stripped of backticks, angle brackets and link syntax, so a request cannot inject markup. The approvals list shows the payload's markdown as the summary. A request must name a `dest` and at least one feature, flag or language.

## Interfaces

`voice.Mount(r, voice.Config)` registers the routes on a router that is already inside the auth group and returns the `*voice.API`. `Config` holds the `Store` and `Skills` it needs and optional ports; a missing port makes only the routes that need it answer `501 {"code":"not_implemented"}`:

| Port | Needed by |
|---|---|
| `Compiler`, `Synthesizer`, `Mixer`, `Objects` | compile |
| `Runs` | run |
| `Replay` and `Results` | replay |
| `Promoter` | promote |
| `Approvals` | route requests |

`cmd/qa-api/routes.go` mounts the package when `routeDeps.Voice` is set.

## Data

`Store` is implemented by `MemStore` (tests, dev without a database) and by `DBStore` (GORM over `qa_voice_scenarios`, `qa_voice_routes`, `qa_voice_artifact_sources`, each call in `db.WithTenant` with the caller's claims so row level security applies). No migration: the tables, `status`, `route`, `wav_key` and `template_key` exist since `004_full_pipeline.sql`. `qa_voice_scenarios.timeline` is validated against `schemas/voice-scenario.json` again by the model's `BeforeSave`.

## Config keys

None. `Config.SkillTTL` (default 30 s) and `Config.Catalog` (default `examples/.forge/qa/voice.yaml`) are code options of the composition root.

## Failure modes

| Symptom | Cause |
|---|---|
| 403 `skill_disabled` | the project has not enabled `twoway-voice-e2e`, or the cached answer is up to 30 s old |
| 422 `unknown_route` | the scenario's route is not in the catalog; add it or file a route request |
| 422 `lint_failed` | the compiled template has errors; fix the expectation named by `lint[].rule` |
| 409 `not_compiled` | run or promote before a successful compile |
| 404 `no_result` | the scenario has no call result to replay |
| 501 `not_implemented` | the port that route needs is not wired in this process |

## Observability

Log events (fields `service`, `module`, `req_id`, `tenant_id`, `project_id` plus the ones below; never a body or artifact bytes): `voice_catalog_seeded` (`routes`, `artifact_sources`), `voice_seed_unavailable`, `voice_scenario_created`, `voice_scenario_compiled` (`lint_findings`), `voice_run_started`, `voice_scenario_promoted`, `voice_route_requested`. Denials are logged by the auth middleware as `auth.denied`.

## How to run it

```bash
go test ./cmd/qa-api/... -run Voice                     # unit tests with the fake voice engines
go test -tags integration -run DBStore ./cmd/qa-api/handlers/voice/   # SQL store; needs make compose-up and make schema
```
