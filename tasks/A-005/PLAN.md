---
ticket: A-005
prompt: IMPLEMENT A-005 (Warp shuttle, Jira FQA-314)
branch: cursor/a-005-skills-api-f6dd
status: pr-open
updated: 2026-10-07T02:15
---
# A-005 — Skills API: catalog, project pins, import, selftest, manifest, delete guard

## Goal
`cmd/qa-api/handlers/skills` serves GET /v1/skills/catalog, GET /v1/skills, PATCH /v1/skills/{skillKey}, POST /v1/skills/import, POST+GET /v1/skills/{skillKey}/selftest (+ SSE events), GET /v1/skills/{skillKey}/manifest and DELETE /v1/skills/{skillKey}, plus the `Enabled` / `RequireSkill` gating helpers A-018 and the console use.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestSkills_AC1_FreshProjectListsBasePackWithoutVoice` | `go test ./cmd/qa-api/... -run Skills` | pass |
| AC-2 | `TestSkills_AC2_DisablingTwowayGatesVoiceAndPublishes` | same | pass |
| AC-3 | `TestSkills_AC3_ImportWithoutRunnerIs422AndStoresNothing` | same | pass |
| AC-4 | `TestSkills_AC4_DeleteGuardCountsReferences` | same | pass |
| AC-5 | `TestSkills_AC5_SelftestStoresOkAndStreamsCompletion` | same | pass |
| AC-6 | whole `-run Skills` run (catalog, list, patch, import-validate, selftest, delete-guard, bundled-guard) | same | pass |

## Files (lock units: cmd/qa-api/handlers/skills, tasks/A-005, docs/technical/api/skills-api.md; plus append-only shared files)
- `cmd/qa-api/handlers/skills/` — handlers, store (memory + GORM), importer, selftest hub
- `cmd/qa-api/routes.go` — one mount line (append-only shared)
- `pkg/lib/auth/routes.go` — route role rules (append-only shared)
- `db/migrations/009_skills.sql`, `db/migrations/README.md`, `docs/technical/contracts/SCHEMA-ADDENDUM-2.md`, `pkg/lib/db/schema_test.go` (version list, same edit P-008 made for 006)
- `api/openapi/forge-qa-ext.yaml`, `api/openapi/forge-qa.yaml` — my entries only
- `docs/technical/api/skills-api.md`

## Steps
- [x] 1. Plan
- [x] 2. Migration 009 + schema addendum
- [x] 3. Store interface, memory store, GORM store
- [x] 4. Handlers: catalog, list, patch, gating helpers
- [x] 5. Import (zip, git via sandbox), validate, delete guard
- [x] 6. Selftest, SSE, manifest
- [x] 7. Mount + auth rules + OpenAPI
- [x] 8. Tests per AC, docs page, RESULT.json, `make check`

## Decisions
- pkg/lib/skills (K-001) is not on main: handlers depend on `ports.Skills` (SelfTest, Enabled semantic) and a handler-local `Store`; validation uses `schemas/skill.json` through `pkg/util/jsonschema`.
- qa_skills has UNIQUE(skill_key): one version per key, so "version must exist in catalog" means it equals the catalog row's version, and an import of an existing key is 409 `duplicate` (same digest: message says identical).
- Enabling a costClass high skill when `skills.costCeiling` < high (unset counts as medium) enables it and records a `costly_skill` approval; the response carries `approvalId`.
- Reference counts in the delete guard: run cases, test assets, and ENABLED project pins; disabled pins are removed with the skill.
- `GET /v1/skills/{skillKey}/selftest` (latest row) is added as the poll endpoint for AC-5.
- Process wiring: `routeDeps.Skills` is nil until the composition root builds the service; routes mount only when set.

## Blockers
- Composition root (`cmd/qa-api/router.go`/`main.go`) is outside the lock and does not build `ports.Deps` yet, so the service is not constructed in the running process. Service + store are complete and tested.

## Verification
- `go test ./cmd/qa-api/... -run Skills -count=1`: all 22 TestSkills_* pass; `-race -count=5` on the selftest, import and AC2 tests: ok.
- `DATABASE_URL=postgres://forgeqa@localhost scripts/install-schema.sh` applied 009; `go test -tags integration ./cmd/qa-api/handlers/skills/ ./pkg/lib/db/...` ok (GORM store round trip, tenant isolation, schema twice, `--verify`, RLS on every table).
- `go test $(go list ./... | grep -v /FORGEQA/)` ok; `make fmt-check vet forbidden` ok; staticcheck clean on touched packages; `go run ./cmd/docs-check` ok.
- `pnpm turbo run lint typecheck test --filter='...@forge-qa/contracts'`: 15/15 tasks, contracts 41 tests and console 232 tests pass after regenerating `packages/contracts`.
- Not run here: `golangci-lint` and `gitleaks` (not installed on this runner); revive's exported-comment rule was followed by hand.

## Review
Changed: new handler package, migration 009 and its model, two route-table lines, OpenAPI entries, regenerated contracts, technical page.
Why outside the lock: a new table must have a model and be counted (models_test), schema_test lists versions, and an SSE operation must be on the contracts NON_JSON list; each is a one-line edit with the P-008 precedent. Lesson written.
Risks: the service is not constructed by the running qa-api until the composition root builds it (see Blockers). Imported-skill files are stored under `skills/<key>/<digest>/` for the runtime that will execute them (K-001).
Follow-ups: composition root wiring; K-001 registry loads bundled rows into qa_skills; A-018 wraps voice routes in `RequireSkill`.
