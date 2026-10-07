---
ticket: A-018
prompt: IMPLEMENT A-018
branch: cursor/a-018-voice-api-3feb
status: pr-open
updated: 2026-10-07T02:30
---
# A-018 — Voice API: scenarios, compile/run/replay/promote, routes, artifacts, gating

## Goal
Every `/v1/voice/*` route exists in `qa-api`, answers 403 `skill_disabled` unless the project has `twoway-voice-e2e` enabled, and over the landed `pkg/lib/voice/*` engines (fakes in tests) supports scenario CRUD, compile (422 on lint errors / unknown route), run, replay, promote, the route catalog, the artifact registry and route requests.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestVoice_AC1_SkillGateAndSeedOnEnable` | `go test ./cmd/qa-api/... -run Voice` | pass |
| AC-2 | `TestVoice_AC2_CreateScenarioFromExampleListsDraft` | same | pass |
| AC-3 | `TestVoice_AC3_CompileLint422AndUnknownRoute` | same | pass |
| AC-4 | `TestVoice_AC4_RouteRequestOpensPendingApproval` | same | pass |
| AC-5 | the whole `-run Voice` set (gating, CRUD, validation, compile 422, route request, fake engines) | same | pass |

## Files (all inside my lock units or the append-only list)
- `cmd/qa-api/handlers/voice/` — the handlers, gate, stores (memory + GORM), seed parser, tests
- `cmd/qa-api/routes.go` — one `voice.Mount` line plus `Ports`/`DB` on `routeDeps` (append-only shared file)
- `cmd/qa-api/router.go` — passes `Ports`/`DB` from `routerOptions` to `routeDeps` (needed so the line above has dependencies)
- `pkg/lib/auth/routes.go` — role rules for the 15 voice routes (append-only shared file)
- `docs/technical/api/voice-api.md` — technical page
- `tasks/A-018/` — this plan and `RESULT.json`

## Steps
- [x] 1. Read ticket, voice libs, ports, auth route table, debug handler pattern
- [x] 2. Domain types, `Store` interface, `MemStore`, `GormStore` (+ integration test)
- [x] 3. Gate (30 s cache, `skill.changed` invalidation) and voice.yaml seed parser
- [x] 4. Scenario CRUD + compile + run + replay + promote handlers
- [x] 5. Routes, artifact sources, route requests
- [x] 6. Mount in `routes.go`, role rules in `auth/routes.go`
- [x] 7. Tests per AC, `make check`
- [x] Docs: `docs/technical/api/voice-api.md`
- [x] RESULT.json filled; pushed

## Decisions
- Spec pack has no Jira/beam claim in this checkout (`.warp/` absent); the ticket JSON is the source of scope.
- The `RunOptions` struct in `pkg/common` has no `voiceScenarioId` and is outside this lock. `POST …/run` starts the run with `TicketRef = "voice:<scenarioId>"` (fresh mode, manual trigger) so the per-ticket lock and pass numbering apply per scenario. Attaching to an existing run takes `{"runId","ticketRef"}` and checks the run is in `Runs.History` of that ticket.
- The example `translation-refund-es-en.json` predates `schemas/voice-scenario.json` (personas, `expect` blocks, no `route`). The API validates against the schema, so the AC-2 test maps the example to the schema shape (party A/B → caller/agent, route `12345-deepl`).
- Route `dest` in the catalog is the twoway `user` of voice.yaml (`12345-deepl`), the same key `route-requests` and scenarios use.
- `GET /v1/approvals` belongs to A-011 (not on `Main`). This ticket opens the approval through `ports.Approvals` with kind `route_request`, subject = dest and a payload that carries the rendered markdown, and returns the markdown in its 201 response.
- `com.forgeqa.skill.changed` has `qa-worker` as its only subscriber in the bus catalog, and `pkg/lib/bus` is outside this lock. The gate exposes `Invalidate` and `HandleSkillChanged`; subscribing qa-api is a composition-root follow-up. Staleness is bounded by the 30 s TTL.
- Ports are not yet built in `main.go` (no composition root in qa-api); with no `Skills` port the gate fails closed (403 `skill_disabled`).

## Blockers
- `GET /v1/approvals` listing (A-011), `skill.changed` subscription for qa-api, a real `Promoter`/`ReplaySource` (V-005 driver, SCM file commit) are follow-ups; the handlers answer 501 `not_implemented` for compile/run/replay/promote when their engine is not wired.

## Re-plans

## Verification
- `go test ./cmd/qa-api/... -run Voice` ok (32 tests on fake synthesizer, mixer, object store, runs, approvals, skills; real V-004 compiler for the lint cases).
- `go test -tags integration ./cmd/qa-api/handlers/voice` against Postgres 16 with `db/migrations` applied: GormStore passes the same suite as MemStore, seeds once, isolates tenants; 91.1% coverage.
- `go test` over every package outside FORGEQA ok; `make fmt-check vet forbidden` ok; `go run ./cmd/docs-check` ok; golangci-lint clean on the touched trees; gitleaks no leaks.
- Not run: `pnpm turbo ...` (no front-end change).

## Review
Adds the voice package and three append-only lines in shared files (`routes.go`, `router.go` threading `Ports`/`DB`, `auth/routes.go` rules). Risks: the gate is fail-closed until the composition root passes a `Skills` port; compile spends TTS before lint (a lint failure wastes the synthesis). Follow-ups: A-011 approvals list, qa-api subscription to `skill.changed`, `ReplaySource` and `Promoter` implementations. No lessons: nothing was corrected.
