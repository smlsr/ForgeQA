---
ticket: A-018
status: review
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
- [x] store + memory store + GORM store
- [x] skill gate with 30 s cache
- [x] scenarios CRUD, compile, run, replay, promote
- [x] routes, artifact sources, route requests
- [x] seed from voice.yaml
- [x] tests per AC, lint, vet
- [x] docs page, RESULT.json

## Decisions
See RESULT.json `assumptions`.

## Blockers
- `router.go` is outside the lock, so `routerOptions` does not yet carry a `voice.Config`; `routeDeps.Voice` is the hook.

## Verification
- `go test ./cmd/qa-api/... -run Voice`: ok
- `go test -race -cover ./cmd/qa-api/handlers/voice/`: ok, 69%
- `go test -tags integration -run DBStore ./cmd/qa-api/handlers/voice/`: ok against compose Postgres
- `go test ./...` outside FORGEQA, `make fmt-check vet lint forbidden docs-check`, gitleaks: ok

## Review
Self-review: gate fails closed on a skill lookup error; seeding never overwrites; compile stores nothing on lint errors;
caller text is flattened before it reaches the approval markdown; replay CSP has no unsafe-inline.
