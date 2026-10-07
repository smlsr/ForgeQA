---
ticket: A-018
status: coding
branch: warp/A-018-FQA-326
---
# A-018 Voice API: scenarios, compile/run/replay/promote, routes, artifacts, gating

## Goal
`/v1/voice/*` handlers in `cmd/qa-api/handlers/voice`, gated by the `twoway-voice-e2e` skill (403 `skill_disabled`),
over `pkg/lib/voice/*` through `pkg/lib/ports`.

## AC to test
| AC | Test |
|---|---|
| AC-1 | `TestVoice_AC1_disabledSkillIs403OnEveryRoute`, `TestVoice_AC1_enablingSeedsRoutesAndArtifactSources` |
| AC-2 | `TestVoice_AC2_createScenarioIsDraftOnRoute12345deepl` |
| AC-3 | `TestVoice_AC3_numericNotEqualIs422WithLintRule`, `TestVoice_AC3_unknownRouteIs422` |
| AC-4 | `TestVoice_AC4_routeRequestOpensPendingApprovalWithMarkdown` |
| AC-5 | `go test ./cmd/qa-api/... -run Voice` |

## Files (all inside the lock)
- `cmd/qa-api/handlers/voice/` handlers, store (memory + GORM), skill gate, seed, tests
- `docs/technical/api/voice-api.md`
- shared append-only: `cmd/qa-api/routes.go`, `pkg/lib/auth/routes.go`

## Steps
- [x] read ticket, specs, ports, V-tickets on main
- [ ] store + memory store + GORM store
- [ ] skill gate with 30 s cache
- [ ] scenarios CRUD, compile, run, replay, promote
- [ ] routes, artifact sources, route requests
- [ ] seed from voice.yaml
- [ ] tests per AC, lint, vet
- [ ] docs page, RESULT.json

## Decisions
See RESULT.json `assumptions`.

## Blockers
- `router.go` is outside the lock, so `routerOptions` does not yet carry a `voice.Config`; `routeDeps.Voice` is the hook.
